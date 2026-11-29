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
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	"github.com/ethereum/go-ethereum/consensus/misc"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/ethereum/go-ethereum/trie"
	"golang.org/x/crypto/sha3"
)

// BlockReward is the static block reward in wei (212 ZCU per block, Phase 3
// placeholder). The real reward schedule, halving curve, and any premine are
// mainnet parameters still TBD per PROJECT_CONTEXT Section 3.
var BlockReward = new(big.Int).Mul(big.NewInt(212), big.NewInt(1e18))

// PlaceholderDifficulty is retained for genesis/devnet compatibility. Phase 3e
// replaces fixed per-block difficulty with Iskander-style interval retargeting.
var PlaceholderDifficulty = big.NewInt(1)

const (
	allowedFutureBlockTimeSeconds = int64(15)

	// Historical blocks retain the original 64 KiB parser limit. The combined
	// upgrade reduces new AuxPoW proofs to 8 KiB and rejects non-AuxPoW payloads
	// above Ethereum's normal 32-byte limit. These rules activate only through
	// ZCUUpgradeBlock so historical sync remains valid.
	maxAuxPoWExtraDataSize      = uint64(64 * 1024)
	upgradedAuxPoWExtraDataSize = uint64(8 * 1024)

	// Iskander-style difficulty parameters ported from the uploaded Iskander
	// Litecoin fork: nPowTargetSpacing = 3 minutes, nPowTargetTimespan = 120
	// minutes, interval = 40 blocks, with 1/4x to 4x timespan clamping.
	scryptTargetSpacingSeconds         = uint64(3 * 60)
	scryptTargetTimespanSeconds        = uint64(120 * 60)
	scryptDifficultyAdjustmentInterval = uint64(scryptTargetTimespanSeconds / scryptTargetSpacingSeconds)
	scryptRetargetClampFactor          = uint64(4)

	// ZCU coinbase outputs mature after 20 blocks. Expose this from geth so
	// external pool software can treat the node as the chain-parameter source
	// of truth instead of relying on separate SQL-side configuration.
	zcuCoinbaseMaturity = uint64(20)

	// ZCU testnet hard-fork height for switching scrypt difficulty measurement
	// from Ethereum-scale 2^256/difficulty to Bitcoin-family powLimit/difficulty.
	// Current live height was 743 when this fork was planned; 800 is deliberately
	// future activation. All active ZCU nodes must run this before block 800.
	zcuScryptDifficultyScaleForkBlock = uint64(1)
)

// ZCUCoinbaseMaturity returns the node-defined coinbase maturity for ZCU.
func ZCUCoinbaseMaturity() uint64 {
	return zcuCoinbaseMaturity
}

var scryptPowLimitTarget = func() *big.Int {
	limit, ok := new(big.Int).SetString("00000fffffffffffffffffffffffffffffffffffffffffffffffffffffffffff", 16)
	if !ok {
		panic("invalid scrypt pow limit")
	}
	return limit
}()

var (
	errInvalidPoW        = errors.New("scrypt: invalid proof-of-work")
	errInvalidDifficulty = errors.New("scrypt: invalid difficulty")
	errOlderBlockTime    = errors.New("timestamp older than parent")
	errUnknownAncestor   = errors.New("scrypt: unknown ancestor")
)

type batchHeaderReader struct {
	consensus.ChainHeaderReader
	headersByHash   map[common.Hash]*types.Header
	headersByNumber map[uint64]*types.Header
}

func newBatchHeaderReader(chain consensus.ChainHeaderReader) *batchHeaderReader {
	return &batchHeaderReader{
		ChainHeaderReader: chain,
		headersByHash:     make(map[common.Hash]*types.Header),
		headersByNumber:   make(map[uint64]*types.Header),
	}
}

func (r *batchHeaderReader) addHeader(header *types.Header) {
	if header == nil || header.Number == nil {
		return
	}
	r.headersByHash[header.Hash()] = header
	r.headersByNumber[header.Number.Uint64()] = header
}

func (r *batchHeaderReader) GetHeader(hash common.Hash, number uint64) *types.Header {
	if header := r.headersByHash[hash]; header != nil && header.Number.Uint64() == number {
		return header
	}
	return r.ChainHeaderReader.GetHeader(hash, number)
}

func (r *batchHeaderReader) GetHeaderByHash(hash common.Hash) *types.Header {
	if header := r.headersByHash[hash]; header != nil {
		return header
	}
	return r.ChainHeaderReader.GetHeaderByHash(hash)
}

func (r *batchHeaderReader) GetHeaderByNumber(number uint64) *types.Header {
	if header := r.headersByNumber[number]; header != nil {
		return header
	}
	return r.ChainHeaderReader.GetHeaderByNumber(number)
}

func requiredCoinbase(config *params.ChainConfig, number *big.Int) (common.Address, bool) {
	if isZCUMainnetUpgradeActive(config, number) {
		return config.ZCUUpgradeCoinbase, true
	}
	if config == nil {
		return common.Address{}, false
	}
	return config.RequiredCoinbase(number)
}

// Author implements consensus.Engine, returning the header's coinbase.
func (s *Scrypt) Author(header *types.Header) (common.Address, error) {
	return header.Coinbase, nil
}

// VerifyHeader checks whether a header conforms to the Scrypt consensus rules.
func (s *Scrypt) VerifyHeader(chain consensus.ChainHeaderReader, header *types.Header, seal bool) error {
	if s.config.PowMode == ModeFullFake {
		return nil
	}
	if header.Number == nil {
		return errors.New("scrypt: nil block number in header")
	}
	number := header.Number.Uint64()
	if chain.GetHeader(header.Hash(), number) != nil {
		return nil
	}
	parent := chain.GetHeader(header.ParentHash, number-1)
	if parent == nil {
		return consensus.ErrUnknownAncestor
	}
	return s.verifyHeader(chain, header, parent, false, seal, time.Now().Unix())
}

// VerifyHeaders is the batch version of VerifyHeader.
func (s *Scrypt) VerifyHeaders(chain consensus.ChainHeaderReader, headers []*types.Header, seals []bool) (chan<- struct{}, <-chan error) {
	abort := make(chan struct{})
	results := make(chan error, len(headers))
	go func() {
		unixNow := time.Now().Unix()
		batchChain := newBatchHeaderReader(chain)
		for i, header := range headers {
			var err error
			if s.config.PowMode != ModeFullFake {
				if header.Number == nil {
					err = errors.New("scrypt: nil block number in header")
				} else {
					var parent *types.Header
					if i > 0 && headers[i-1].Hash() == header.ParentHash {
						parent = headers[i-1]
						batchChain.addHeader(parent)
					} else {
						parent = batchChain.GetHeader(header.ParentHash, header.Number.Uint64()-1)
					}
					if parent == nil {
						err = consensus.ErrUnknownAncestor
					} else {
						err = s.verifyHeader(batchChain, header, parent, false, seals[i], unixNow)
					}
				}
			}
			select {
			case <-abort:
				return
			case results <- err:
			}
		}
	}()
	return abort, results
}

// verifyHeader checks whether a header conforms to the Scrypt consensus rules.
func (s *Scrypt) verifyHeader(chain consensus.ChainHeaderReader, header, parent *types.Header, uncle bool, seal bool, unixNow int64) error {
	if want, ok := requiredCoinbase(chain.Config(), header.Number); ok && header.Coinbase != want {
		return fmt.Errorf("wrong coinbase: have %s want %s", header.Coinbase.Hex(), want.Hex())
	}
	upgraded := isZCUMainnetUpgradeActive(chain.Config(), header.Number)
	extraLimit := maxAuxPoWExtraDataSize
	if upgraded {
		extraLimit = upgradedAuxPoWExtraDataSize
	}
	if uint64(len(header.Extra)) > extraLimit {
		return fmt.Errorf("extra-data too long: %d > %d", len(header.Extra), extraLimit)
	}
	if upgraded && uint64(len(header.Extra)) > params.MaximumExtraDataSize && !hasAuxPoWPayload(header.Extra) {
		return fmt.Errorf("non-auxpow extra-data too long after upgrade: %d > %d", len(header.Extra), params.MaximumExtraDataSize)
	}
	if !uncle {
		if header.Time > uint64(unixNow+allowedFutureBlockTimeSeconds) {
			return consensus.ErrFutureBlock
		}
	}
	if header.Time <= parent.Time {
		return errOlderBlockTime
	}
	expected := s.CalcDifficulty(chain, header.Time, parent)
	if expected.Cmp(header.Difficulty) != 0 {
		return fmt.Errorf("invalid difficulty: have %v, want %v", header.Difficulty, expected)
	}
	if header.GasLimit > params.MaxGasLimit {
		return fmt.Errorf("invalid gasLimit: have %v, max %v", header.GasLimit, params.MaxGasLimit)
	}
	if header.GasUsed > header.GasLimit {
		return fmt.Errorf("invalid gasUsed: have %d, gasLimit %d", header.GasUsed, header.GasLimit)
	}
	if !chain.Config().IsLondon(header.Number) {
		if header.BaseFee != nil {
			return fmt.Errorf("invalid baseFee before fork: have %d, expected 'nil'", header.BaseFee)
		}
		if err := misc.VerifyGaslimit(parent.GasLimit, header.GasLimit); err != nil {
			return err
		}
	} else if err := misc.VerifyEip1559Header(chain.Config(), parent, header); err != nil {
		return err
	}
	if diff := new(big.Int).Sub(header.Number, parent.Number); diff.Cmp(big.NewInt(1)) != 0 {
		return consensus.ErrInvalidNumber
	}
	if seal {
		if err := s.verifySealWithPolicy(header, upgraded); err != nil {
			return err
		}
	}
	if err := misc.VerifyDAOHeaderExtraData(chain.Config(), header); err != nil {
		return err
	}
	if err := misc.VerifyForkHashes(chain.Config(), header, uncle); err != nil {
		return err
	}
	return nil
}

// VerifyUncles checks uncle headers. Zero Chill Units disallows uncles in Phase 3.
func (s *Scrypt) VerifyUncles(chain consensus.ChainReader, block *types.Block) error {
	if s.config.PowMode == ModeFullFake {
		return nil
	}
	if len(block.Uncles()) > 0 {
		return errors.New("scrypt: uncles not allowed")
	}
	return nil
}

// verifySeal recomputes the scrypt hash of (sealHash ‖ nonce) and compares
// the result against the difficulty target derived from header.Difficulty.
// Modeled on consensus/ethash/consensus.go:580-584 (the target check at the
// end of ethash.verifySeal).
func (s *Scrypt) verifySeal(header *types.Header) error {
	return s.verifySealWithPolicy(header, false)
}

func (s *Scrypt) verifySealWithPolicy(header *types.Header, enforceSingleCommitment bool) error {
	if s.config.PowMode == ModeFake || s.config.PowMode == ModeFullFake {
		if s.fakeFail == header.Number.Uint64() {
			return errInvalidPoW
		}
		return nil
	}
	if header.Difficulty.Sign() <= 0 {
		return errInvalidDifficulty
	}

	if hasAuxPoWPayload(header.Extra) {
		return verifyAuxPoWProofWithPolicy(header.Extra, s.auxPowChildSealHash(header), header.Difficulty, header.Number.Uint64(), enforceSingleCommitment)
	}

	hash := s.SealHash(header).Bytes()
	input := make([]byte, len(hash)+8)
	copy(input, hash)
	binary.LittleEndian.PutUint64(input[len(hash):], header.Nonce.Uint64())
	result, err := scryptHash(input)
	if err != nil {
		return err
	}
	target := proofTargetAt(header.Difficulty, header.Number.Uint64())
	if new(big.Int).SetBytes(result).Cmp(target) > 0 {
		return errInvalidPoW
	}
	return nil
}

// Prepare initializes the difficulty field of a header.
// Modeled on consensus/ethash/consensus.go:589-596.
func (s *Scrypt) Prepare(chain consensus.ChainHeaderReader, header *types.Header) error {
	parent := chain.GetHeader(header.ParentHash, header.Number.Uint64()-1)
	if parent == nil {
		return errUnknownAncestor
	}
	if want, ok := requiredCoinbase(chain.Config(), header.Number); ok {
		header.Coinbase = want
	}
	header.Difficulty = s.CalcDifficulty(chain, header.Time, parent)
	return nil
}

// Finalize accumulates the block reward and commits the final state root.
// Zero Chill Units does not pay uncle rewards and does not allow uncle headers.
func (s *Scrypt) Finalize(chain consensus.ChainHeaderReader, header *types.Header, state *state.StateDB, txs []*types.Transaction, uncles []*types.Header) {
	accumulateRewards(chain.Config(), state, header)
	header.Root = state.IntermediateRoot(chain.Config().IsEIP158(header.Number))
}

// FinalizeAndAssemble finalizes the block and assembles it.
// Zero Chill Units disallows uncles, so block production must also force an
// empty uncle list. VerifyUncles rejects imported blocks that contain uncles.
func (s *Scrypt) FinalizeAndAssemble(chain consensus.ChainHeaderReader, header *types.Header, state *state.StateDB, txs []*types.Transaction, uncles []*types.Header, receipts []*types.Receipt) (*types.Block, error) {
	s.Finalize(chain, header, state, txs, nil)
	return types.NewBlock(header, txs, nil, receipts, trie.NewStackTrie(nil)), nil
}

// SealHash returns the hash of a block prior to it being sealed.
// Verbatim port of consensus/ethash/consensus.go:617-641.
func (s *Scrypt) SealHash(header *types.Header) (hash common.Hash) {
	hasher := sha3.NewLegacyKeccak256()

	enc := []interface{}{
		header.ParentHash,
		header.UncleHash,
		header.Coinbase,
		header.Root,
		header.TxHash,
		header.ReceiptHash,
		header.Bloom,
		header.Difficulty,
		header.Number,
		header.GasLimit,
		header.GasUsed,
		header.Time,
		header.Extra,
	}
	if header.BaseFee != nil {
		enc = append(enc, header.BaseFee)
	}
	rlp.Encode(hasher, enc)
	hasher.Sum(hash[:0])
	return hash
}

// CalcDifficulty returns the difficulty a new block should have.
//
// Phase 3e implements Iskander-style classic interval retargeting translated to
// Ethereum-style difficulty. Between retarget boundaries, the child inherits the
// parent difficulty. At each 40-block boundary, the target is scaled by the
// actual timespan over the 7200-second target timespan, clamped to 1/4x..4x.
func (s *Scrypt) CalcDifficulty(chain consensus.ChainHeaderReader, time uint64, parent *types.Header) *big.Int {
	if parent == nil || parent.Number == nil || parent.Difficulty == nil || parent.Difficulty.Sign() <= 0 {
		return new(big.Int).Set(PlaceholderDifficulty)
	}

	nextNumber := parent.Number.Uint64() + 1

	// At the hard-fork block, reset from the previous Ethereum-scale difficulty
	// value into the ISK/TXC-style scrypt difficulty scale.
	if isZCUScryptDifficultyScaleForkBlock(nextNumber) {
		return new(big.Int).Set(PlaceholderDifficulty)
	}

	if isZCUMainnetUpgradeActive(chain.Config(), new(big.Int).SetUint64(nextNumber)) {
		return calculateNextZCUMainnetLWMA(chain, parent, nextNumber)
	}

	if nextNumber == 0 || nextNumber%scryptDifficultyAdjustmentInterval != 0 {
		return new(big.Int).Set(parent.Difficulty)
	}

	blockstogoback := scryptDifficultyAdjustmentInterval - 1
	if nextNumber == scryptDifficultyAdjustmentInterval && isZCUScryptDifficultyScaleForkBlock(1) {
		// ZCU resets its scrypt difficulty scale at block 1, so the first
		// post-reset retarget must use block 1 as the window start and exclude
		// block 0's pre-reset/genesis timestamp.
		blockstogoback = scryptDifficultyAdjustmentInterval - 2
	} else if nextNumber != scryptDifficultyAdjustmentInterval {
		blockstogoback = scryptDifficultyAdjustmentInterval
	}
	first := parent
	for i := uint64(0); i < blockstogoback; i++ {
		if first == nil || first.Number == nil || first.Number.Uint64() == 0 {
			return new(big.Int).Set(parent.Difficulty)
		}
		first = chain.GetHeader(first.ParentHash, first.Number.Uint64()-1)
	}
	if first == nil {
		return new(big.Int).Set(parent.Difficulty)
	}
	return calculateNextScryptDifficultyAt(parent.Difficulty, parent.Time, first.Time, nextNumber)
}

func calculateNextScryptDifficulty(parentDifficulty *big.Int, lastBlockTime, firstBlockTime uint64) *big.Int {
	return calculateNextScryptDifficultyAt(parentDifficulty, lastBlockTime, firstBlockTime, 0)
}

func calculateNextScryptDifficultyAt(parentDifficulty *big.Int, lastBlockTime, firstBlockTime, blockNumber uint64) *big.Int {
	if parentDifficulty == nil || parentDifficulty.Sign() <= 0 {
		return new(big.Int).Set(PlaceholderDifficulty)
	}

	actualTimespan := int64(lastBlockTime) - int64(firstBlockTime)
	minTimespan := int64(scryptTargetTimespanSeconds / scryptRetargetClampFactor)
	maxTimespan := int64(scryptTargetTimespanSeconds * scryptRetargetClampFactor)
	if actualTimespan < minTimespan {
		actualTimespan = minTimespan
	}
	if actualTimespan > maxTimespan {
		actualTimespan = maxTimespan
	}

	newTarget := difficultyToTargetAt(parentDifficulty, blockNumber)
	newTarget.Mul(newTarget, big.NewInt(actualTimespan))
	newTarget.Div(newTarget, new(big.Int).SetUint64(scryptTargetTimespanSeconds))
	if newTarget.Cmp(scryptPowLimitTarget) > 0 {
		newTarget = new(big.Int).Set(scryptPowLimitTarget)
	}
	return targetToDifficultyAt(newTarget, blockNumber)
}

func isZCUScryptDifficultyScaleForkBlock(number uint64) bool {
	return number == zcuScryptDifficultyScaleForkBlock
}

func isZCUScryptDifficultyScaleForkActive(number uint64) bool {
	return number >= zcuScryptDifficultyScaleForkBlock
}

func proofTargetAt(difficulty *big.Int, blockNumber uint64) *big.Int {
	if difficulty == nil || difficulty.Sign() <= 0 {
		return new(big.Int).Set(scryptPowLimitTarget)
	}
	if isZCUScryptDifficultyScaleForkActive(blockNumber) {
		target := new(big.Int).Div(new(big.Int).Set(scryptPowLimitTarget), difficulty)
		if target.Sign() <= 0 {
			return big.NewInt(1)
		}
		return target
	}

	// Pre-fork consensus/RPC compatibility: old ZCU proof checks used raw
	// Ethereum-scale 2^256/difficulty without pow-limit clamping.
	target := new(big.Int).Div(new(big.Int).Set(two256), difficulty)
	if target.Sign() <= 0 {
		return big.NewInt(1)
	}
	return target
}

func difficultyToTarget(difficulty *big.Int) *big.Int {
	return difficultyToTargetAt(difficulty, 0)
}

func difficultyToTargetAt(difficulty *big.Int, blockNumber uint64) *big.Int {
	if difficulty == nil || difficulty.Sign() <= 0 {
		return new(big.Int).Set(scryptPowLimitTarget)
	}

	var target *big.Int
	if isZCUScryptDifficultyScaleForkActive(blockNumber) {
		// ZCU scrypt post-fork uses Bitcoin-family difficulty scaling:
		//   target = powLimitTarget / difficulty
		// This matches ISK/TXC-style scrypt measurement while storing the value in
		// Ethereum's header Difficulty field.
		target = new(big.Int).Div(new(big.Int).Set(scryptPowLimitTarget), difficulty)
	} else {
		// Pre-fork compatibility for already-mined testnet blocks.
		target = new(big.Int).Div(new(big.Int).Set(two256), difficulty)
	}

	if target.Sign() <= 0 {
		return big.NewInt(1)
	}
	if target.Cmp(scryptPowLimitTarget) > 0 {
		return new(big.Int).Set(scryptPowLimitTarget)
	}
	return target
}

func targetToDifficulty(target *big.Int) *big.Int {
	return targetToDifficultyAt(target, 0)
}

// DifficultyToTargetAt returns the ZCU scrypt target for an external API caller.
// It is fork-height aware so Yiimp-facing RPC target output matches consensus.
func DifficultyToTargetAt(difficulty *big.Int, blockNumber uint64) *big.Int {
	return proofTargetAt(difficulty, blockNumber)
}

func targetToDifficultyAt(target *big.Int, blockNumber uint64) *big.Int {
	if target == nil || target.Sign() <= 0 {
		return new(big.Int).Set(PlaceholderDifficulty)
	}
	if target.Cmp(scryptPowLimitTarget) >= 0 {
		return new(big.Int).Set(PlaceholderDifficulty)
	}

	// Ceiling division so that the verification target derived from integer
	// difficulty is never easier than the requested retarget target.
	if isZCUScryptDifficultyScaleForkActive(blockNumber) {
		// Post-fork proof targets use integer floor(powLimit / difficulty), so the
		// inverse must return the smallest difficulty whose proof target does not
		// exceed the requested target.
		numerator := new(big.Int).Set(scryptPowLimitTarget)
		denominator := new(big.Int).Add(new(big.Int).Set(target), big.NewInt(1))
		numerator.Div(numerator, denominator)
		numerator.Add(numerator, big.NewInt(1))
		if numerator.Sign() <= 0 {
			return new(big.Int).Set(PlaceholderDifficulty)
		}
		return numerator
	}

	numerator := new(big.Int).Sub(new(big.Int).Set(two256), big.NewInt(1))
	numerator.Div(numerator, target)
	numerator.Add(numerator, big.NewInt(1))
	if numerator.Sign() <= 0 {
		return new(big.Int).Set(PlaceholderDifficulty)
	}
	return numerator
}

// accumulateRewards credits the coinbase of the given block with the static
// block reward. No uncle rewards: Zero Chill Units disallows uncles in Phase 3.
func accumulateRewards(config *params.ChainConfig, state *state.StateDB, header *types.Header) {
	state.AddBalance(header.Coinbase, blockRewardAt(config, header.Number))
}
