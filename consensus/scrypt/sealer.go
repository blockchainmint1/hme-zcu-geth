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

package scrypt

import (
	crand "crypto/rand"
	"encoding/binary"
	"math"
	"math/big"
	"math/rand"
	"runtime"
	"sync"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	"github.com/ethereum/go-ethereum/core/types"
)

// Seal implements consensus.Engine, attempting to find a nonce that satisfies
// the block's difficulty requirements.
//
// Structurally ported from consensus/ethash/sealer.go:51-128. Differences:
//   - No shared engine path (Scrypt has no shared instance).
//   - No remote sealer path (Phase 4 introduces an AuxPoW pool channel
//     instead of ethash's HTTP-notify remote sealer).
//   - mine() calls scryptHash from algorithm.go in this package, not
//     hashimotoFull, and therefore needs no dataset.
func (s *Scrypt) Seal(chain consensus.ChainHeaderReader, block *types.Block, results chan<- *types.Block, stop <-chan struct{}) error {
	// If we're running a fake PoW, simply return a 0 nonce immediately
	if s.config.PowMode == ModeFake || s.config.PowMode == ModeFullFake {
		header := block.Header()
		header.Nonce, header.MixDigest = types.BlockNonce{}, common.Hash{}
		select {
		case results <- block.WithSeal(header):
		default:
			s.config.Log.Warn("Sealing result is not read by miner", "mode", "fake", "sealhash", s.SealHash(block.Header()))
		}
		return nil
	}
	// Create a runner and the multiple search threads it directs
	abort := make(chan struct{})

	s.lock.Lock()
	threads := s.threads
	if s.rand == nil {
		seed, err := crand.Int(crand.Reader, big.NewInt(math.MaxInt64))
		if err != nil {
			s.lock.Unlock()
			return err
		}
		s.rand = rand.New(rand.NewSource(seed.Int64()))
	}
	s.lock.Unlock()
	if threads == 0 {
		threads = runtime.NumCPU()
	}
	if threads < 0 {
		threads = 0
	}
	var (
		pend   sync.WaitGroup
		locals = make(chan *types.Block)
	)
	for i := 0; i < threads; i++ {
		pend.Add(1)
		go func(id int, nonce uint64) {
			defer pend.Done()
			s.mine(block, id, nonce, abort, locals)
		}(i, uint64(s.rand.Int63()))
	}
	// Wait until sealing is terminated or a nonce is found
	go func() {
		var result *types.Block
		select {
		case <-stop:
			close(abort)
		case result = <-locals:
			select {
			case results <- result:
			default:
				s.config.Log.Warn("Sealing result is not read by miner", "mode", "local", "sealhash", s.SealHash(block.Header()))
			}
			close(abort)
		case <-s.update:
			close(abort)
			if err := s.Seal(chain, block, results, stop); err != nil {
				s.config.Log.Error("Failed to restart sealing after update", "err", err)
			}
		}
		pend.Wait()
	}()
	return nil
}

// mine is the actual proof-of-work miner that searches for a nonce starting
// from seed that produces a scrypt hash below the block's difficulty target.
//
// Ported from consensus/ethash/sealer.go:132-188. The hashimotoFull call is
// replaced with scryptHash over (sealHashBytes ‖ 8-byte little-endian nonce).
// There is no MixDigest in Scrypt, so MixDigest is left as the zero hash.
func (s *Scrypt) mine(block *types.Block, id int, seed uint64, abort chan struct{}, found chan *types.Block) {
	var (
		header = block.Header()
		hash   = s.SealHash(header).Bytes()
		target = proofTargetAt(header.Difficulty, header.Number.Uint64())
	)
	var (
		attempts  = int64(0)
		nonce     = seed
		powBuffer = new(big.Int)
	)
	logger := s.config.Log.New("miner", id)
	logger.Trace("Started scrypt search for new nonces", "seed", seed)

	// Reusable input buffer: 32-byte sealhash followed by 8-byte nonce.
	input := make([]byte, len(hash)+8)
	copy(input, hash)

search:
	for {
		select {
		case <-abort:
			logger.Trace("Scrypt nonce search aborted", "attempts", nonce-seed)
			s.hashrate.Mark(attempts)
			break search

		default:
			attempts++
			if (attempts % (1 << 15)) == 0 {
				s.hashrate.Mark(attempts)
				attempts = 0
			}
			binary.LittleEndian.PutUint64(input[len(hash):], nonce)
			result, err := scryptHash(input)
			if err != nil {
				logger.Error("Scrypt hash failed", "err", err)
				break search
			}
			if powBuffer.SetBytes(result).Cmp(target) <= 0 {
				header = types.CopyHeader(header)
				header.Nonce = types.EncodeNonce(nonce)
				header.MixDigest = common.Hash{}
				select {
				case found <- block.WithSeal(header):
					logger.Trace("Scrypt nonce found and reported", "attempts", nonce-seed, "nonce", nonce)
				case <-abort:
					logger.Trace("Scrypt nonce found but discarded", "attempts", nonce-seed, "nonce", nonce)
				}
				break search
			}
			nonce++
		}
	}
}
