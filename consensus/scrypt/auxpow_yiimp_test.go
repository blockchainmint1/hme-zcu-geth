package scrypt

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func makeSyntheticYiimpAuxPoWHex(t *testing.T) (string, *yiimpAuxPoWProof) {
	t.Helper()

	coinbaseTx := []byte{0x01, 0x02, 0x03, 0x04, 0xfa, 0xbe, 0x6d, 0x6d}
	parentHash := bitcoinHash256([]byte("parent hash"))
	parentBranch := [][]byte{
		bitcoinHash256([]byte("parent branch 0")),
	}
	chainBranch := [][]byte{
		bitcoinHash256([]byte("chain branch 0")),
		bitcoinHash256([]byte("chain branch 1")),
	}
	parentHeader := make([]byte, litecoinHeaderSize)
	for i := range parentHeader {
		parentHeader[i] = byte(0xa0 + i%32)
	}

	var raw []byte
	raw = append(raw, coinbaseTx...)
	raw = append(raw, parentHash...)
	raw = append(raw, byte(len(parentBranch)))
	for _, h := range parentBranch {
		raw = append(raw, h...)
	}

	var idx [4]byte
	binary.LittleEndian.PutUint32(idx[:], 0)
	raw = append(raw, idx[:]...)

	raw = append(raw, byte(len(chainBranch)))
	for _, h := range chainBranch {
		raw = append(raw, h...)
	}
	binary.LittleEndian.PutUint32(idx[:], 3)
	raw = append(raw, idx[:]...)

	raw = append(raw, parentHeader...)

	want := &yiimpAuxPoWProof{
		ParentHash: parentHash,
		Proof: &AuxPoWProof{
			Version:             auxPowVersion1,
			ParentHeader:        parentHeader,
			CoinbaseTx:          coinbaseTx,
			CoinbaseBranch:      parentBranch,
			ChainBranch:         chainBranch,
			CoinbaseBranchIndex: 0,
			ChainBranchIndex:    3,
		},
	}
	return hex.EncodeToString(raw), want
}

func TestParseYiimpAuxPoWHexValid(t *testing.T) {
	auxpowHex, want := makeSyntheticYiimpAuxPoWHex(t)

	got, err := parseYiimpAuxPoWHex(auxpowHex)
	if err != nil {
		t.Fatalf("parseYiimpAuxPoWHex error = %v, want nil", err)
	}
	if !bytes.Equal(got.ParentHash, want.ParentHash) {
		t.Fatalf("parent hash mismatch")
	}
	if !bytes.Equal(got.Proof.ParentHeader, want.Proof.ParentHeader) {
		t.Fatalf("parent header mismatch")
	}
	if !bytes.Equal(got.Proof.CoinbaseTx, want.Proof.CoinbaseTx) {
		t.Fatalf("coinbase mismatch")
	}
	if got.Proof.CoinbaseBranchIndex != want.Proof.CoinbaseBranchIndex {
		t.Fatalf("coinbase branch index = %d, want %d", got.Proof.CoinbaseBranchIndex, want.Proof.CoinbaseBranchIndex)
	}
	if got.Proof.ChainBranchIndex != want.Proof.ChainBranchIndex {
		t.Fatalf("chain branch index = %d, want %d", got.Proof.ChainBranchIndex, want.Proof.ChainBranchIndex)
	}
	if len(got.Proof.CoinbaseBranch) != 1 {
		t.Fatalf("coinbase branch length = %d, want 1", len(got.Proof.CoinbaseBranch))
	}
	if len(got.Proof.ChainBranch) != 2 {
		t.Fatalf("chain branch length = %d, want 2", len(got.Proof.ChainBranch))
	}
}

func TestYiimpAuxPoWToZCUExtraRoundTripsThroughInternalParser(t *testing.T) {
	auxpowHex, want := makeSyntheticYiimpAuxPoWHex(t)

	extra, err := yiimpAuxPoWToZCUExtra(auxpowHex)
	if err != nil {
		t.Fatalf("yiimpAuxPoWToZCUExtra error = %v, want nil", err)
	}
	if !hasAuxPoWPayload(extra) {
		t.Fatalf("converted extra missing ZCU AuxPoW magic")
	}

	got, err := parseAuxPoW(extra)
	if err != nil {
		t.Fatalf("parseAuxPoW converted extra error = %v, want nil", err)
	}
	if !bytes.Equal(got.ParentHeader, want.Proof.ParentHeader) {
		t.Fatalf("converted parent header mismatch")
	}
	if !bytes.Equal(got.CoinbaseTx, want.Proof.CoinbaseTx) {
		t.Fatalf("converted coinbase mismatch")
	}
	if got.CoinbaseBranchIndex != want.Proof.CoinbaseBranchIndex {
		t.Fatalf("converted coinbase index = %d, want %d", got.CoinbaseBranchIndex, want.Proof.CoinbaseBranchIndex)
	}
	if got.ChainBranchIndex != want.Proof.ChainBranchIndex {
		t.Fatalf("converted chain index = %d, want %d", got.ChainBranchIndex, want.Proof.ChainBranchIndex)
	}
}

func TestParseYiimpAuxPoWHexRejectsBadHex(t *testing.T) {
	if _, err := parseYiimpAuxPoWHex("not-hex"); !errors.Is(err, errInvalidYiimpAuxPoW) {
		t.Fatalf("error = %v, want %v", err, errInvalidYiimpAuxPoW)
	}
}

func TestParseYiimpAuxPoWHexRejectsTruncatedPayload(t *testing.T) {
	if _, err := parseYiimpAuxPoWHex("00"); !errors.Is(err, errInvalidYiimpAuxPoW) {
		t.Fatalf("error = %v, want %v", err, errInvalidYiimpAuxPoW)
	}
}

func TestEncodeAuxPoWExtraRejectsBadBranchHashLength(t *testing.T) {
	_, want := makeSyntheticYiimpAuxPoWHex(t)
	want.Proof.ChainBranch = [][]byte{{0x01, 0x02}}

	if _, err := encodeAuxPoWExtra(want.Proof); !errors.Is(err, errInvalidChainBranch) {
		t.Fatalf("error = %v, want %v", err, errInvalidChainBranch)
	}
}

func makeAmbiguousYiimpAuxPoWHexWithExplicitCommitment(t *testing.T, childHash common.Hash) string {
	t.Helper()

	commitment, err := auxPowChildCommitment(childHash.Bytes())
	if err != nil {
		t.Fatalf("auxPowChildCommitment error = %v", err)
	}
	if len(commitment) != 44 {
		t.Fatalf("commitment length = %d, want 44", len(commitment))
	}

	coinbaseBase := []byte("coinbase-prefix-")
	coinbaseBase = append(coinbaseBase, commitment[:len(auxPowCommitmentMagic)]...)

	parentHash0 := make([]byte, 32)
	branch1Hash := make([]byte, 32)

	copy(parentHash0, childHash.Bytes())
	copy(branch1Hash, bitcoinHash256([]byte("ambiguous parent branch 1")))
	branch1Hash[len(branch1Hash)-1] = 0

	candidate0Coinbase := append([]byte{}, coinbaseBase...)
	candidate0Coinbase = append(candidate0Coinbase, parentHash0...)

	parentHeader := makeParentHeaderWithMerkleRoot(bitcoinHash256(candidate0Coinbase))

	var raw []byte
	raw = append(raw, coinbaseBase...)
	raw = append(raw, parentHash0...)
	raw = append(raw, byte(1))
	raw = append(raw, branch1Hash...)

	var idx [4]byte
	binary.LittleEndian.PutUint32(idx[:], 0)
	raw = append(raw, idx[:]...)

	raw = append(raw, byte(0))
	binary.LittleEndian.PutUint32(idx[:], 0)
	raw = append(raw, idx[:]...)

	raw = append(raw, parentHeader...)
	return hex.EncodeToString(raw)
}

func TestYiimpAuxPoWToZCUExtraForChildHashPrefersExplicitCommitment(t *testing.T) {
	childHash := common.BytesToHash(bytes.Repeat([]byte{0x11}, auxPowHashSize))
	auxpowHex := makeAmbiguousYiimpAuxPoWHexWithExplicitCommitment(t, childHash)

	extra, err := YiimpAuxPoWToZCUExtraForChildHash(auxpowHex, childHash)
	if err != nil {
		t.Fatalf("YiimpAuxPoWToZCUExtraForChildHash error = %v, want nil", err)
	}

	proof, err := parseAuxPoW(extra)
	if err != nil {
		t.Fatalf("parseAuxPoW error = %v, want nil", err)
	}

	commitment, err := auxPowChildCommitment(childHash.Bytes())
	if err != nil {
		t.Fatalf("auxPowChildCommitment error = %v", err)
	}
	if !bytes.Contains(proof.CoinbaseTx, commitment) {
		t.Fatalf("selected coinbase missing explicit ZCU commitment")
	}
}

func TestYiimpAuxPoWToZCUExtraForChildHashRejectsMismatchedCommitment(t *testing.T) {
	explicitHash := common.BytesToHash(bytes.Repeat([]byte{0x11}, auxPowHashSize))
	auxpowHex := makeAmbiguousYiimpAuxPoWHexWithExplicitCommitment(t, explicitHash)

	wrongHash := common.BytesToHash(bytes.Repeat([]byte{0x22}, auxPowHashSize))

	_, err := YiimpAuxPoWToZCUExtraForChildHash(auxpowHex, wrongHash)
	if !errors.Is(err, errAmbiguousYiimpAuxPoW) {
		t.Fatalf("error = %v, want %v", err, errAmbiguousYiimpAuxPoW)
	}
}

func TestParseYiimpAuxPoWHexRemainsAmbiguousWithoutChildHashHint(t *testing.T) {
	childHash := common.BytesToHash(bytes.Repeat([]byte{0x11}, auxPowHashSize))
	auxpowHex := makeAmbiguousYiimpAuxPoWHexWithExplicitCommitment(t, childHash)

	_, err := parseYiimpAuxPoWHex(auxpowHex)
	if !errors.Is(err, errAmbiguousYiimpAuxPoW) {
		t.Fatalf("error = %v, want %v", err, errAmbiguousYiimpAuxPoW)
	}
}
