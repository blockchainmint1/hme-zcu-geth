// Copyright 2024 The go-ethereum Authors
// This file is part of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The go-ethereum library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the go-ethereum library. If not, see <http://www.gnu.org/licenses/>.

// Package scrypt implements the Scrypt proof-of-work consensus engine for the
// Zero Chill Units chain. It is structurally modeled on consensus/ethash but is dramatically
// simpler because Scrypt is a single-pass memory-hard hash with no DAG, no cache
// dataset, and no precomputed lookup tables.
//
// In Phase 3 the engine performs solo Scrypt mining (each node hashes locally).
// In Phase 4 it will be extended to verify AuxPoW proofs embedded in block
// extraData, with the actual Scrypt hashing performed by the parent Litecoin
// network and only the proof verified by Zero Chill Units nodes.
package scrypt

import (
	"math/big"
	"math/rand"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/log"
	"github.com/ethereum/go-ethereum/metrics"
	"github.com/ethereum/go-ethereum/rpc"
)

// Mode defines the type and amount of PoW verification a scrypt engine makes.
// Values are chosen to be numerically compatible with consensus/ethash.Mode so
// that ethconfig.CreateConsensusEngine can convert between them with a simple
// cast. Once the Phase 3-cleanup mini-phase removes ethash entirely, this Mode
// type stands on its own.
type Mode uint

const (
	// ModeNormal is full Scrypt PoW verification: the engine recomputes the
	// scrypt hash of every block header it verifies and checks it against the
	// header's difficulty target.
	ModeNormal Mode = iota

	// ModeShared is reserved for parity with consensus/ethash and is currently
	// equivalent to ModeNormal. Scrypt has no shared dataset to share between
	// engine instances, so the distinction does not matter for us.
	ModeShared

	// ModeTest is reserved for parity with consensus/ethash and is currently
	// equivalent to ModeNormal.
	ModeTest

	// ModeFake makes the engine accept any seal as valid without performing
	// scrypt hashing. Used by unit tests and the simulated backend so they can
	// produce blocks instantly.
	ModeFake

	// ModeFullFake makes the engine accept any block at all without performing
	// any consensus checks. Used by extreme test scenarios where the test
	// harness constructs blocks by hand and does not want consensus to interfere.
	ModeFullFake
)

// Config holds the configuration parameters of the scrypt engine.
//
// Unlike ethash.Config there are no cache or dataset directories, no in-memory
// or on-disk cache counts, and no notification URLs (those will live on the
// AuxPoW pool-facing RPC layer in Phase 4). The only field that matters for
// Phase 3 is PowMode.
type Config struct {
	PowMode Mode

	// Log is the logger to use. If nil, the package-level default logger is
	// used. Field present for parity with ethash.Config.
	Log log.Logger `toml:"-"`
}

// Scrypt is a consensus engine implementing the scrypt proof-of-work algorithm
// with parameters compatible with Litecoin (N=1024, r=1, p=1, keyLen=32).
//
// The struct is intentionally minimal compared to consensus/ethash.Ethash:
// no LRU caches, no datasets, no remote sealer, no shared instance, no
// memory-mapped files. Scrypt's memory-hardness is internal to each hash
// invocation and does not require persistent state across calls.
type Scrypt struct {
	config Config

	// Mining related fields
	rand     *rand.Rand    // Properly seeded random source for nonces
	threads  int           // Number of threads to mine on if mining
	update   chan struct{} // Notification channel to update mining parameters
	hashrate metrics.Meter // Meter tracking the average hashrate

	// AuxPoW pending work cache for Yiimp-compatible createAuxBlock/submitAuxBlock.
	auxWorks map[common.Hash]*types.Header
	auxLock  sync.Mutex

	// Test hooks (kept for parity with ethash, used by ModeFake* paths)
	fakeFail  uint64        // Block number which fails PoW check even in fake mode (0 means no failure)
	fakeDelay time.Duration // Time delay to sleep for before returning from verify

	lock      sync.Mutex // Ensures thread safety for the mining fields
	closeOnce sync.Once  // Ensures Close is only effective once
}

// New creates a Scrypt consensus engine with the given configuration. The
// notify and noverify parameters are accepted for parity with ethash.New so
// that ethconfig.CreateConsensusEngine can call our constructor with the same
// argument shape, but they are currently unused — Scrypt has no remote-sealer
// notification system in Phase 3.
func New(config Config, notify []string, noverify bool) *Scrypt {
	if config.Log == nil {
		config.Log = log.Root()
	}
	return &Scrypt{
		config:   config,
		update:   make(chan struct{}),
		hashrate: metrics.NewMeterForced(),
		auxWorks: make(map[common.Hash]*types.Header),
	}
}

// NewFaker creates a Scrypt consensus engine in ModeFake. Returned blocks are
// considered to have a valid seal regardless of their actual scrypt hash. This
// is the entry point that the simulated backend and unit tests will use once
// the Phase 3-cleanup mini-phase migrates them off ethash.NewFaker.
func NewFaker() *Scrypt {
	return New(Config{PowMode: ModeFake}, nil, false)
}

// NewFakeFailer creates a Scrypt consensus engine that accepts all blocks as
// valid except for the single block at the specified number, which it always
// rejects. Used by tests that want to inject a deliberate failure at a known
// height.
func NewFakeFailer(fail uint64) *Scrypt {
	s := New(Config{PowMode: ModeFake}, nil, false)
	s.fakeFail = fail
	return s
}

// NewFakeDelayer creates a Scrypt consensus engine that accepts all blocks as
// valid but pauses for the specified duration during verification. Used by
// tests that want to simulate slow verification.
func NewFakeDelayer(delay time.Duration) *Scrypt {
	s := New(Config{PowMode: ModeFake}, nil, false)
	s.fakeDelay = delay
	return s
}

// NewFullFaker creates a Scrypt consensus engine in ModeFullFake. It accepts
// any block as valid without checking any consensus rules whatsoever. Used by
// the most permissive test scenarios.
func NewFullFaker() *Scrypt {
	return New(Config{PowMode: ModeFullFake}, nil, false)
}

// Close terminates any background threads maintained by the consensus engine.
// Currently a no-op because Phase 3 has no background threads, but the method
// is required by the consensus.Engine interface and Phase 4 will likely add
// goroutines that need clean shutdown.
func (s *Scrypt) Close() error {
	s.closeOnce.Do(func() {
		// Phase 4 cleanup hooks go here.
	})
	return nil
}

// Threads returns the number of mining threads currently configured. A value
// of zero means the miner has not started yet; a value of -1 means local CPU
// mining is disabled (the chain validates blocks but does not produce them).
func (s *Scrypt) Threads() int {
	s.lock.Lock()
	defer s.lock.Unlock()
	return s.threads
}

// SetThreads updates the number of mining threads. Setting threads to zero
// causes the miner to use one goroutine per CPU core. Setting to a negative
// value disables local mining entirely. The miner is notified via the update
// channel so that an in-progress sealing operation can restart with the new
// thread count.
func (s *Scrypt) SetThreads(threads int) {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.threads = threads

	// Notify any running miner of the change. Non-blocking send: if no one is
	// listening, the update will be picked up the next time Seal is called.
	select {
	case s.update <- struct{}{}:
	default:
	}
}

// Hashrate returns the current measured mining hashrate in hashes per second.
//
// In Phase 3 this returns the locally-measured hashrate from the internal
// metrics meter. In Phase 4, when mining moves entirely to the external pool
// via AuxPoW, this will become essentially meaningless from our node's
// perspective and will return 0 — the pool reports its own hashrate via its
// own monitoring channels, not ours.
func (s *Scrypt) Hashrate() float64 {
	return s.hashrate.Rate1()
}

// APIs returns the JSON-RPC APIs this consensus engine provides. Phase 3
// returns an empty list because we have no consensus-engine-specific RPC
// methods yet. Phase 4 will return a non-empty list including getauxblock,
// submitauxblock, and the Bitcoin-RPC payout shim methods.
func (s *Scrypt) APIs(chain consensus.ChainHeaderReader) []rpc.API {
	return []rpc.API{}
}

// SealHash is implemented in consensus.go alongside the other consensus.Engine
// methods. Author, VerifyHeader, VerifyHeaders, VerifyUncles, Prepare, Finalize,
// FinalizeAndAssemble, CalcDifficulty, and Seal are also implemented in their
// respective files (consensus.go, sealer.go) per the Phase 3 plan in
// PROJECT_CONTEXT.md Section 14.

// two256 is 2^256, used in target calculation. Defined here so that both
// sealer.go and consensus.go can reference it without duplication.
var two256 = new(big.Int).Exp(big.NewInt(2), big.NewInt(256), nil)
