package scrypt

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/common"
)

var (
	errInvalidYiimpAuxPoW   = errors.New("scrypt: invalid yiimp auxpow payload")
	errAmbiguousYiimpAuxPoW = errors.New("scrypt: ambiguous yiimp auxpow payload")
)

type yiimpAuxPoWProof struct {
	ParentHash []byte
	Proof      *AuxPoWProof
}

func collectYiimpAuxPoWMatches(auxpowHex string) ([]*yiimpAuxPoWProof, error) {
	auxpowHex = strings.TrimPrefix(strings.TrimSpace(auxpowHex), "0x")
	if auxpowHex == "" {
		return nil, errInvalidYiimpAuxPoW
	}
	raw, err := hex.DecodeString(auxpowHex)
	if err != nil {
		return nil, fmt.Errorf("%w: bad hex: %v", errInvalidYiimpAuxPoW, err)
	}
	if uint64(len(raw)) > maxAuxPoWExtraDataSize {
		return nil, errOversizedAuxPoW
	}
	if len(raw) < litecoinHeaderSize+4+1+4+1+32+1 {
		return nil, errInvalidYiimpAuxPoW
	}

	parentHeaderStart := len(raw) - litecoinHeaderSize
	parentHeader := append([]byte(nil), raw[parentHeaderStart:]...)

	chainIndexStart := parentHeaderStart - 4
	if chainIndexStart < 0 {
		return nil, errInvalidYiimpAuxPoW
	}
	chainBranchEnd := chainIndexStart
	chainIndex := binary.LittleEndian.Uint32(raw[chainIndexStart:parentHeaderStart])

	var matches []*yiimpAuxPoWProof
	for chainCount := 0; chainCount <= maxAuxPowBranchElements; chainCount++ {
		chainCountPos := chainBranchEnd - 1 - chainCount*auxPowHashSize
		if chainCountPos < 0 || raw[chainCountPos] != byte(chainCount) {
			continue
		}
		chainBranch, err := readFixedHashList(raw[chainCountPos+1:chainBranchEnd], chainCount)
		if err != nil {
			continue
		}

		parentPart := raw[:chainCountPos]
		parentMatches := parseYiimpParentPart(parentPart, parentHeader, chainBranch, chainIndex)
		matches = append(matches, parentMatches...)
	}

	return matches, nil
}

func parseYiimpAuxPoWHex(auxpowHex string) (*yiimpAuxPoWProof, error) {
	matches, err := collectYiimpAuxPoWMatches(auxpowHex)
	if err != nil {
		return nil, err
	}

	if len(matches) == 0 {
		return nil, errInvalidYiimpAuxPoW
	}
	if len(matches) > 1 {
		return nil, fmt.Errorf("%w: %d candidates", errAmbiguousYiimpAuxPoW, len(matches))
	}
	return matches[0], nil
}

func selectYiimpAuxPoWMatchForChildHash(matches []*yiimpAuxPoWProof, childHash common.Hash) (*yiimpAuxPoWProof, error) {
	if len(matches) == 0 {
		return nil, errInvalidYiimpAuxPoW
	}

	commitment, err := auxPowChildCommitment(childHash.Bytes())
	if err != nil {
		return nil, err
	}

	explicitMatches := make([]*yiimpAuxPoWProof, 0, len(matches))
	for _, match := range matches {
		if match != nil && match.Proof != nil && bytes.Contains(match.Proof.CoinbaseTx, commitment) {
			explicitMatches = append(explicitMatches, match)
		}
	}

	if len(explicitMatches) > 0 {
		matches = explicitMatches
	}

	if len(matches) == 0 {
		return nil, errInvalidYiimpAuxPoW
	}
	if len(matches) > 1 {
		return nil, fmt.Errorf("%w: %d candidates", errAmbiguousYiimpAuxPoW, len(matches))
	}
	return matches[0], nil
}

func parseYiimpParentPart(parentPart []byte, parentHeader []byte, chainBranch [][]byte, chainIndex uint32) []*yiimpAuxPoWProof {
	if len(parentPart) < 32+1+4 {
		return nil
	}

	parentIndexStart := len(parentPart) - 4
	parentBranchEnd := parentIndexStart
	parentBranchIndex := binary.LittleEndian.Uint32(parentPart[parentIndexStart:])

	var matches []*yiimpAuxPoWProof
	for parentCount := 0; parentCount <= maxAuxPowBranchElements; parentCount++ {
		parentCountPos := parentBranchEnd - 1 - parentCount*auxPowHashSize
		if parentCountPos < 0 || parentPart[parentCountPos] != byte(parentCount) {
			continue
		}
		parentBranch, err := readFixedHashList(parentPart[parentCountPos+1:parentBranchEnd], parentCount)
		if err != nil {
			continue
		}

		prefix := parentPart[:parentCountPos]
		if len(prefix) <= auxPowHashSize {
			continue
		}

		coinbaseTx := append([]byte(nil), prefix[:len(prefix)-auxPowHashSize]...)
		parentHash := append([]byte(nil), prefix[len(prefix)-auxPowHashSize:]...)
		if len(coinbaseTx) == 0 {
			continue
		}

		matches = append(matches, &yiimpAuxPoWProof{
			ParentHash: parentHash,
			Proof: &AuxPoWProof{
				Version:             auxPowVersion1,
				ParentHeader:        append([]byte(nil), parentHeader...),
				CoinbaseTx:          coinbaseTx,
				CoinbaseBranch:      cloneHashList(parentBranch),
				ChainBranch:         cloneHashList(chainBranch),
				CoinbaseBranchIndex: parentBranchIndex,
				ChainBranchIndex:    chainIndex,
			},
		})
	}
	return matches
}

func readFixedHashList(raw []byte, count int) ([][]byte, error) {
	if count < 0 || count > maxAuxPowBranchElements {
		return nil, errInvalidYiimpAuxPoW
	}
	if len(raw) != count*auxPowHashSize {
		return nil, errInvalidYiimpAuxPoW
	}

	out := make([][]byte, count)
	for i := 0; i < count; i++ {
		start := i * auxPowHashSize
		out[i] = append([]byte(nil), raw[start:start+auxPowHashSize]...)
	}
	return out, nil
}

func cloneHashList(in [][]byte) [][]byte {
	out := make([][]byte, len(in))
	for i := range in {
		out[i] = append([]byte(nil), in[i]...)
	}
	return out
}

func encodeAuxPoWExtra(proof *AuxPoWProof) ([]byte, error) {
	if proof == nil {
		return nil, errNoAuxPoW
	}
	if proof.Version != auxPowVersion1 {
		return nil, fmt.Errorf("%w: %d", errUnsupportedAuxPoW, proof.Version)
	}
	if len(proof.ParentHeader) != litecoinHeaderSize {
		return nil, errInvalidParentHeader
	}
	if len(proof.CoinbaseTx) == 0 {
		return nil, errInvalidCoinbaseTx
	}
	if len(proof.CoinbaseBranch) > maxAuxPowBranchElements || len(proof.ChainBranch) > maxAuxPowBranchElements {
		return nil, errInvalidYiimpAuxPoW
	}

	var out bytes.Buffer
	out.Write(auxPowMagic)
	out.WriteByte(proof.Version)
	out.Write(proof.ParentHeader)

	var coinbaseLen [4]byte
	binary.LittleEndian.PutUint32(coinbaseLen[:], uint32(len(proof.CoinbaseTx)))
	out.Write(coinbaseLen[:])
	out.Write(proof.CoinbaseTx)

	if err := writeAuxPoWBranch(&out, proof.CoinbaseBranch); err != nil {
		return nil, fmt.Errorf("%w: %v", errInvalidCoinbaseBranch, err)
	}
	if err := writeAuxPoWBranch(&out, proof.ChainBranch); err != nil {
		return nil, fmt.Errorf("%w: %v", errInvalidChainBranch, err)
	}

	var index [4]byte
	binary.LittleEndian.PutUint32(index[:], proof.CoinbaseBranchIndex)
	out.Write(index[:])
	binary.LittleEndian.PutUint32(index[:], proof.ChainBranchIndex)
	out.Write(index[:])

	if uint64(out.Len()) > maxAuxPoWExtraDataSize {
		return nil, errOversizedAuxPoW
	}
	return out.Bytes(), nil
}

func writeAuxPoWBranch(out *bytes.Buffer, branch [][]byte) error {
	if len(branch) > maxAuxPowBranchElements {
		return errInvalidYiimpAuxPoW
	}
	out.WriteByte(byte(len(branch)))
	for _, hash := range branch {
		if len(hash) != auxPowHashSize {
			return errInvalidYiimpAuxPoW
		}
		out.Write(hash)
	}
	return nil
}

func yiimpAuxPoWToZCUExtra(auxpowHex string) ([]byte, error) {
	yiimp, err := parseYiimpAuxPoWHex(auxpowHex)
	if err != nil {
		return nil, err
	}
	return encodeAuxPoWExtra(yiimp.Proof)
}

func YiimpAuxPoWToZCUExtraForChildHash(auxpowHex string, childHash common.Hash) ([]byte, error) {
	matches, err := collectYiimpAuxPoWMatches(auxpowHex)
	if err != nil {
		return nil, err
	}
	yiimp, err := selectYiimpAuxPoWMatchForChildHash(matches, childHash)
	if err != nil {
		return nil, err
	}
	return encodeAuxPoWExtra(yiimp.Proof)
}
