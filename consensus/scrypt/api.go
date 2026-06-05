// Copyright 2024 The go-ethereum Authors
// This file is part of the go-ethereum library.

package scrypt

import (
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	"github.com/ethereum/go-ethereum/core/types"
)

var errAuxPoWRPCNotImplemented = errors.New("scrypt: auxpow rpc not implemented")

const zcuAuxPowChainID = uint64(21231273)

// API exposes Scrypt consensus RPC methods.
//
// These methods are registered under the "scrypt" namespace, so JSON-RPC calls
// are exposed as:
//   - scrypt_createAuxBlock
//   - scrypt_submitAuxBlock
//
// Yiimp's default custom AuxPoW code calls createauxblock/submitauxblock
// without a namespace. ZCU keeps geth's normal RPC namespace behavior and uses a
// ZCU-only Yiimp adapter so DOGE/ISK/TXC behavior remains unchanged.
type API struct {
	scrypt *Scrypt
	chain  consensus.ChainHeaderReader
}

// AuxBlockResult is the Yiimp-facing createAuxBlock response shape.
//
// Yiimp consumes result.chainid, result.hash, and result.target or result._target.
type AuxBlockResult struct {
	Hash    string `json:"hash"`
	Target  string `json:"target"`
	Target2 string `json:"_target"`
	ChainID uint64 `json:"chainid"`
}

// CreateAuxBlock creates a pending AuxPoW work item for Yiimp.
func (api *API) CreateAuxBlock(address string) (*AuxBlockResult, error) {
	if strings.TrimSpace(address) == "" {
		return nil, errors.New("scrypt: auxpow payout address is empty")
	}
	if api == nil || api.scrypt == nil || api.chain == nil {
		return nil, errors.New("scrypt: auxpow api not initialized")
	}

	parent := api.chain.CurrentHeader()
	if parent == nil {
		return nil, errors.New("scrypt: current header unavailable")
	}

	header := &types.Header{
		ParentHash: parent.Hash(),
		Number:     new(big.Int).Add(parent.Number, common.Big1),
		Time:       parent.Time + scryptTargetSpacingSeconds,
		Difficulty: api.scrypt.CalcDifficulty(api.chain, parent.Time+scryptTargetSpacingSeconds, parent),
		GasLimit:   parent.GasLimit,
		Coinbase:   common.Address{},
		Extra:      nil,
	}
	if want, ok := requiredCoinbase(api.chain.Config(), header.Number); ok {
		header.Coinbase = want
	}

	childHash := common.BytesToHash(api.scrypt.auxPowChildSealHash(header))
	target := DifficultyToTargetAt(header.Difficulty, header.Number.Uint64())
	targetHex := fmt.Sprintf("%064x", target)

	api.scrypt.auxLock.Lock()
	api.scrypt.auxWorks[childHash] = types.CopyHeader(header)
	api.scrypt.auxLock.Unlock()

	return &AuxBlockResult{
		Hash:    childHash.Hex()[2:],
		Target:  targetHex,
		Target2: targetHex,
		ChainID: zcuAuxPowChainID,
	}, nil
}

// SubmitAuxBlock verifies a Yiimp AuxPoW submission against pending work.
//
// Phase 4i-5 intentionally verifies only. It does not import the block yet.
// Returning true proves that the Yiimp auxpowHex parses, converts to the
// internal ZCUAUX1 format, and verifies against the pending child work.
func (api *API) SubmitAuxBlock(hash string, auxpowHex string) (bool, error) {
	if api == nil || api.scrypt == nil {
		return false, errors.New("scrypt: auxpow api not initialized")
	}

	hash = strings.TrimPrefix(strings.TrimSpace(hash), "0x")
	if len(hash) != 64 {
		return false, errors.New("scrypt: invalid auxpow work hash")
	}
	childHash := common.HexToHash(hash)

	api.scrypt.auxLock.Lock()
	pending := api.scrypt.auxWorks[childHash]
	api.scrypt.auxLock.Unlock()
	if pending == nil {
		return false, errors.New("scrypt: unknown auxpow work")
	}
	header := types.CopyHeader(pending)

	extra, err := YiimpAuxPoWToZCUExtraForChildHash(auxpowHex, childHash)
	if err != nil {
		return false, err
	}

	header.Extra = extra
	if err := verifyAuxPoWProof(header.Extra, api.scrypt.auxPowChildSealHash(header), header.Difficulty, header.Number.Uint64()); err != nil {
		return false, err
	}

	return true, nil
}
