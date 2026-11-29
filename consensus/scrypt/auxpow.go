// Copyright 2024 The go-ethereum Authors
// This file is part of the go-ethereum library.

package scrypt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

var (
	auxPowMagic           = []byte("ZCUAUX1")
	auxPowCommitmentMagic = []byte("ZCUAUXCOMMIT")

	errNoAuxPoW              = errors.New("scrypt: no auxpow payload")
	errInvalidParentWork     = errors.New("scrypt: invalid auxpow parent work")
	errInvalidAuxPoWMagic    = errors.New("scrypt: invalid auxpow magic")
	errUnsupportedAuxPoW     = errors.New("scrypt: unsupported auxpow version")
	errTruncatedAuxPoW       = errors.New("scrypt: truncated auxpow payload")
	errOversizedAuxPoW       = errors.New("scrypt: oversized auxpow payload")
	errInvalidParentHeader   = errors.New("scrypt: invalid auxpow parent header")
	errInvalidCoinbaseTx     = errors.New("scrypt: invalid auxpow coinbase transaction")
	errInvalidCoinbaseBranch = errors.New("scrypt: invalid auxpow coinbase branch")
	errInvalidChainBranch    = errors.New("scrypt: invalid auxpow chain branch")
)

const (
	auxPowVersion1          = byte(1)
	litecoinHeaderSize      = 80
	auxPowHashSize          = 32
	maxAuxPowBranchElements = 64
)

// AuxPoWProof is the parsed Phase 4 merged-mining proof container.
//
// This is intentionally only a parser/data structure in Phase 4b. Consensus
// verification is added later after Yiimp compatibility requirements are
// inspected and commitment/branch rules are finalized.
type AuxPoWProof struct {
	Version byte

	ParentHeader []byte
	CoinbaseTx   []byte

	CoinbaseBranch [][]byte
	ChainBranch    [][]byte

	CoinbaseBranchIndex uint32
	ChainBranchIndex    uint32
}

// hasAuxPoWPayload returns true when header extraData begins with the ZCU AuxPoW
// magic marker. Plain Phase 3 solo-mined blocks have no marker and continue down
// the normal nonce-based Scrypt seal path.
func hasAuxPoWPayload(extra []byte) bool {
	return bytes.HasPrefix(extra, auxPowMagic)
}

// parseAuxPoW parses a ZCU AuxPoW payload from header extraData.
//
// Encoding v1:
//
//	magic:                  7 bytes, "ZCUAUX1"
//	version:                1 byte
//	parent header:          80 bytes
//	coinbase tx length:     uint32 little endian
//	coinbase tx:            variable
//	coinbase branch count:  uint8
//	coinbase branch hashes: count * 32 bytes
//	chain branch count:     uint8
//	chain branch hashes:    count * 32 bytes
//	coinbase branch index:  uint32 little endian
//	chain branch index:     uint32 little endian
func parseAuxPoW(extra []byte) (*AuxPoWProof, error) {
	if len(extra) == 0 {
		return nil, errNoAuxPoW
	}
	if uint64(len(extra)) > maxAuxPoWExtraDataSize {
		return nil, errOversizedAuxPoW
	}
	if !hasAuxPoWPayload(extra) {
		return nil, errInvalidAuxPoWMagic
	}

	r := bytes.NewReader(extra)

	magic := make([]byte, len(auxPowMagic))
	if _, err := r.Read(magic); err != nil {
		return nil, errTruncatedAuxPoW
	}
	if !bytes.Equal(magic, auxPowMagic) {
		return nil, errInvalidAuxPoWMagic
	}

	version, err := r.ReadByte()
	if err != nil {
		return nil, errTruncatedAuxPoW
	}
	if version != auxPowVersion1 {
		return nil, fmt.Errorf("%w: %d", errUnsupportedAuxPoW, version)
	}

	parentHeader := make([]byte, litecoinHeaderSize)
	if _, err := r.Read(parentHeader); err != nil {
		return nil, errInvalidParentHeader
	}

	var coinbaseLen uint32
	if err := binary.Read(r, binary.LittleEndian, &coinbaseLen); err != nil {
		return nil, errTruncatedAuxPoW
	}
	if coinbaseLen == 0 {
		return nil, errInvalidCoinbaseTx
	}
	if uint64(coinbaseLen) > uint64(r.Len()) {
		return nil, errInvalidCoinbaseTx
	}

	coinbaseTx := make([]byte, coinbaseLen)
	if _, err := r.Read(coinbaseTx); err != nil {
		return nil, errInvalidCoinbaseTx
	}

	coinbaseBranch, err := readAuxPoWBranch(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errInvalidCoinbaseBranch, err)
	}

	chainBranch, err := readAuxPoWBranch(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errInvalidChainBranch, err)
	}

	var coinbaseBranchIndex uint32
	if err := binary.Read(r, binary.LittleEndian, &coinbaseBranchIndex); err != nil {
		return nil, errTruncatedAuxPoW
	}

	var chainBranchIndex uint32
	if err := binary.Read(r, binary.LittleEndian, &chainBranchIndex); err != nil {
		return nil, errTruncatedAuxPoW
	}

	if r.Len() != 0 {
		return nil, fmt.Errorf("scrypt: trailing auxpow bytes: %d", r.Len())
	}

	return &AuxPoWProof{
		Version:             version,
		ParentHeader:        parentHeader,
		CoinbaseTx:          coinbaseTx,
		CoinbaseBranch:      coinbaseBranch,
		ChainBranch:         chainBranch,
		CoinbaseBranchIndex: coinbaseBranchIndex,
		ChainBranchIndex:    chainBranchIndex,
	}, nil
}

func readAuxPoWBranch(r *bytes.Reader) ([][]byte, error) {
	count, err := r.ReadByte()
	if err != nil {
		return nil, errTruncatedAuxPoW
	}
	if int(count) > maxAuxPowBranchElements {
		return nil, fmt.Errorf("too many branch hashes: %d > %d", count, maxAuxPowBranchElements)
	}

	branch := make([][]byte, int(count))
	for i := range branch {
		hash := make([]byte, auxPowHashSize)
		if _, err := r.Read(hash); err != nil {
			return nil, errTruncatedAuxPoW
		}
		branch[i] = hash
	}
	return branch, nil
}

// verifyAuxPoWParentWork verifies that the Litecoin-style parent header carries
// enough Scrypt work for the ZCU child difficulty.
//
// Phase 4c only verifies parent-header work. It does not yet verify coinbase
// commitments or merkle branches.
func verifyAuxPoWParentWork(parentHeader []byte, zcuDifficulty *big.Int, blockNumber uint64) error {
	if len(parentHeader) != litecoinHeaderSize {
		return errInvalidParentHeader
	}
	if zcuDifficulty == nil || zcuDifficulty.Sign() <= 0 {
		return errInvalidDifficulty
	}

	parentHash, err := scryptHash(parentHeader)
	if err != nil {
		return err
	}

	// Litecoin/Yiimp display and target comparisons treat the scrypt PoW hash
	// as the byte-reversed form of the raw scrypt output. Convert to that
	// big-endian display/numeric form before comparing with the ZCU target.
	parentHashBE := make([]byte, len(parentHash))
	for i := range parentHash {
		parentHashBE[i] = parentHash[len(parentHash)-1-i]
	}

	target := proofTargetAt(zcuDifficulty, blockNumber)
	if new(big.Int).SetBytes(parentHashBE).Cmp(target) > 0 {
		return errInvalidParentWork
	}
	return nil
}

// bitcoinHash256 returns Bitcoin/Litecoin-style double SHA-256.
func bitcoinHash256(data []byte) []byte {
	first := sha256.Sum256(data)
	second := sha256.Sum256(first[:])
	out := make([]byte, auxPowHashSize)
	copy(out, second[:])
	return out
}

// calculateMerkleRootFromBranch applies a Bitcoin/Litecoin-style merkle branch.
//
// The index bits define whether the running hash is the left or right child at
// each level. If bit i is 0, running hash is left and branch[i] is right. If bit
// i is 1, branch[i] is left and running hash is right.
func calculateMerkleRootFromBranch(leaf []byte, branch [][]byte, index uint32) ([]byte, error) {
	if len(leaf) != auxPowHashSize {
		return nil, fmt.Errorf("invalid leaf hash length: %d", len(leaf))
	}
	if len(branch) > maxAuxPowBranchElements {
		return nil, fmt.Errorf("too many branch hashes: %d > %d", len(branch), maxAuxPowBranchElements)
	}

	root := append([]byte(nil), leaf...)
	for i, sibling := range branch {
		if len(sibling) != auxPowHashSize {
			return nil, fmt.Errorf("invalid branch hash length at %d: %d", i, len(sibling))
		}

		pair := make([]byte, 0, auxPowHashSize*2)
		if ((index >> uint(i)) & 1) == 0 {
			pair = append(pair, root...)
			pair = append(pair, sibling...)
		} else {
			pair = append(pair, sibling...)
			pair = append(pair, root...)
		}
		root = bitcoinHash256(pair)
	}
	return root, nil
}

// verifyMerkleBranch verifies that leaf plus branch/index reconstructs expectedRoot.
func verifyMerkleBranch(leaf []byte, branch [][]byte, index uint32, expectedRoot []byte) error {
	if len(expectedRoot) != auxPowHashSize {
		return fmt.Errorf("invalid expected merkle root length: %d", len(expectedRoot))
	}

	root, err := calculateMerkleRootFromBranch(leaf, branch, index)
	if err != nil {
		return err
	}
	if !bytes.Equal(root, expectedRoot) {
		return errors.New("scrypt: auxpow merkle root mismatch")
	}
	return nil
}

// parentHeaderMerkleRoot extracts the 32-byte merkle root from a Bitcoin/Litecoin
// 80-byte block header.
//
// Bitcoin/Litecoin header layout:
//
//	version:       4 bytes
//	prev block:    32 bytes
//	merkle root:   32 bytes
//	time:          4 bytes
//	bits:          4 bytes
//	nonce:         4 bytes
func parentHeaderMerkleRoot(parentHeader []byte) ([]byte, error) {
	if len(parentHeader) != litecoinHeaderSize {
		return nil, errInvalidParentHeader
	}
	root := make([]byte, auxPowHashSize)
	copy(root, parentHeader[36:68])
	return root, nil
}

// verifyAuxPoWCoinbaseMerkleBranch verifies that the AuxPoW coinbase transaction
// is included in the parent Litecoin-style block by reconstructing the parent
// header merkle root from coinbase tx hash plus the coinbase branch.
func verifyAuxPoWCoinbaseMerkleBranch(proof *AuxPoWProof) error {
	if proof == nil {
		return errNoAuxPoW
	}
	if len(proof.CoinbaseTx) == 0 {
		return errInvalidCoinbaseTx
	}

	parentRoot, err := parentHeaderMerkleRoot(proof.ParentHeader)
	if err != nil {
		return err
	}

	coinbaseHash := bitcoinHash256(proof.CoinbaseTx)
	if err := verifyMerkleBranch(coinbaseHash, proof.CoinbaseBranch, proof.CoinbaseBranchIndex, parentRoot); err != nil {
		return err
	}
	return nil
}

// auxPowChildCommitment returns the byte sequence that must appear in the
// parent coinbase transaction to bind parent work to the ZCU child block.
func auxPowChildCommitment(childHash []byte) ([]byte, error) {
	if len(childHash) != auxPowHashSize {
		return nil, fmt.Errorf("invalid child hash length: %d", len(childHash))
	}

	commitment := make([]byte, 0, len(auxPowCommitmentMagic)+auxPowHashSize)
	commitment = append(commitment, auxPowCommitmentMagic...)
	commitment = append(commitment, childHash...)
	return commitment, nil
}

// verifyAuxPoWChildCommitment retains the historical presence-only rule for
// blocks before the explicitly configured combined upgrade.
func verifyAuxPoWChildCommitment(proof *AuxPoWProof, childHash []byte) error {
	return verifyAuxPoWChildCommitmentWithPolicy(proof, childHash, false)
}

// verifyAuxPoWChildCommitmentWithPolicy binds parent work to exactly one child
// after activation. The sole magic marker must be immediately followed by the
// expected child hash. Historical blocks retain the old substring rule so a
// sync from genesis does not retroactively reject accepted pool payloads.
func verifyAuxPoWChildCommitmentWithPolicy(proof *AuxPoWProof, childHash []byte, enforceSingleCommitment bool) error {
	if proof == nil {
		return errNoAuxPoW
	}
	if len(proof.CoinbaseTx) == 0 {
		return errInvalidCoinbaseTx
	}

	commitment, err := auxPowChildCommitment(childHash)
	if err != nil {
		return err
	}
	if !enforceSingleCommitment {
		if !bytes.Contains(proof.CoinbaseTx, commitment) {
			return errors.New("scrypt: auxpow child commitment missing")
		}
		return nil
	}
	if count := bytes.Count(proof.CoinbaseTx, auxPowCommitmentMagic); count != 1 {
		return fmt.Errorf("scrypt: auxpow commitment count %d, want exactly one", count)
	}
	position := bytes.Index(proof.CoinbaseTx, auxPowCommitmentMagic)
	if position < 0 || !bytes.HasPrefix(proof.CoinbaseTx[position:], commitment) {
		return errors.New("scrypt: auxpow child commitment missing at sole commitment position")
	}
	return nil
}

// verifyAuxPoWProof retains historical verification for unscheduled chains and
// pre-activation blocks. New callers should select the policy explicitly.
func verifyAuxPoWProof(extra []byte, childHash []byte, zcuDifficulty *big.Int, blockNumber uint64) error {
	return verifyAuxPoWProofWithPolicy(extra, childHash, zcuDifficulty, blockNumber, false)
}

func verifyAuxPoWProofWithPolicy(extra []byte, childHash []byte, zcuDifficulty *big.Int, blockNumber uint64, enforceSingleCommitment bool) error {
	if enforceSingleCommitment && uint64(len(extra)) > upgradedAuxPoWExtraDataSize {
		return errOversizedAuxPoW
	}
	proof, err := parseAuxPoW(extra)
	if err != nil {
		return err
	}
	if err := verifyAuxPoWParentWork(proof.ParentHeader, zcuDifficulty, blockNumber); err != nil {
		return err
	}
	if err := verifyAuxPoWCoinbaseMerkleBranch(proof); err != nil {
		return err
	}
	if err := verifyAuxPoWChildCommitmentWithPolicy(proof, childHash, enforceSingleCommitment); err != nil {
		return err
	}
	return nil
}

// auxPowChildSealHash computes the ZCU child block hash committed by the
// parent coinbase transaction.
//
// The AuxPoW proof itself lives in header.Extra, so hashing the header with the
// proof included creates a circular commitment. For AuxPoW verification, the
// child commitment hash is the seal hash of the same header with Extra cleared.
func (s *Scrypt) auxPowChildSealHash(header *types.Header) []byte {
	cpy := types.CopyHeader(header)
	cpy.Extra = nil
	return s.SealHash(cpy).Bytes()
}

// VerifyAuxPoWExtra verifies an AuxPoW extraData payload against the provided
// child header. The child commitment hash is computed from the header with
// Extra cleared, matching the consensus verifySeal path.
func (s *Scrypt) VerifyAuxPoWExtra(header *types.Header, extra []byte) error {
	return s.VerifyAuxPoWExtraWithPolicy(header, extra, false)
}

// VerifyAuxPoWExtraWithPolicy applies the selected historical or upgraded proof rules.
func (s *Scrypt) VerifyAuxPoWExtraWithPolicy(header *types.Header, extra []byte, enforceSingleCommitment bool) error {
	if s == nil {
		return errors.New("scrypt: nil engine")
	}
	if header == nil {
		return errors.New("scrypt: nil auxpow header")
	}
	return verifyAuxPoWProofWithPolicy(extra, s.auxPowChildSealHash(header), header.Difficulty, header.Number.Uint64(), enforceSingleCommitment)
}

// YiimpAuxPoWToZCUExtra converts Yiimp/DOGE-style auxpowHex into ZCUAUX1
// extraData.
func YiimpAuxPoWToZCUExtra(auxpowHex string) ([]byte, error) {
	return yiimpAuxPoWToZCUExtra(auxpowHex)
}

// VerifyAuxPoWExtraForHeader verifies an AuxPoW extraData payload against the
// provided child header without requiring callers to type-assert the active
// consensus engine. This is useful for RPC layers where the engine may be
// wrapped by another consensus.Engine implementation.
func VerifyAuxPoWExtraForHeader(header *types.Header, extra []byte) error {
	return VerifyAuxPoWExtraForHeaderWithPolicy(header, extra, false)
}

// VerifyAuxPoWExtraForHeaderWithPolicy lets RPC verification use the same
// activation-gated rules as consensus without requiring a concrete engine.
func VerifyAuxPoWExtraForHeaderWithPolicy(header *types.Header, extra []byte, enforceSingleCommitment bool) error {
	if header == nil {
		return errors.New("scrypt: nil auxpow header")
	}
	var s Scrypt
	return verifyAuxPoWProofWithPolicy(extra, s.auxPowChildSealHash(header), header.Difficulty, header.Number.Uint64(), enforceSingleCommitment)
}

// AuxPoWChildHashForHeader returns the child hash that AuxPoW parent coinbase
// commitments must include for the given pending child header.
func AuxPoWChildHashForHeader(header *types.Header) (common.Hash, error) {
	if header == nil {
		return common.Hash{}, errors.New("scrypt: nil auxpow header")
	}
	var s Scrypt
	return common.BytesToHash(s.auxPowChildSealHash(header)), nil
}
