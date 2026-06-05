package scrypt

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/big"
	"testing"
)

func makeTestAuxPoWPayload(t *testing.T) []byte {
	t.Helper()

	payload := make([]byte, 0)
	payload = append(payload, auxPowMagic...)
	payload = append(payload, auxPowVersion1)

	parentHeader := make([]byte, litecoinHeaderSize)
	for i := range parentHeader {
		parentHeader[i] = byte(i)
	}
	payload = append(payload, parentHeader...)

	coinbaseTx := []byte{0x01, 0x02, 0x03, 0x04}
	var coinbaseLen [4]byte
	binary.LittleEndian.PutUint32(coinbaseLen[:], uint32(len(coinbaseTx)))
	payload = append(payload, coinbaseLen[:]...)
	payload = append(payload, coinbaseTx...)

	payload = append(payload, byte(1))
	payload = append(payload, make([]byte, auxPowHashSize)...)

	payload = append(payload, byte(1))
	payload = append(payload, make([]byte, auxPowHashSize)...)

	var idx [4]byte
	binary.LittleEndian.PutUint32(idx[:], 7)
	payload = append(payload, idx[:]...)

	binary.LittleEndian.PutUint32(idx[:], 11)
	payload = append(payload, idx[:]...)

	return payload
}

func TestParseAuxPoWValidPayload(t *testing.T) {
	payload := makeTestAuxPoWPayload(t)

	proof, err := parseAuxPoW(payload)
	if err != nil {
		t.Fatalf("parseAuxPoW error = %v, want nil", err)
	}
	if proof.Version != auxPowVersion1 {
		t.Fatalf("version = %d, want %d", proof.Version, auxPowVersion1)
	}
	if len(proof.ParentHeader) != litecoinHeaderSize {
		t.Fatalf("parent header length = %d, want %d", len(proof.ParentHeader), litecoinHeaderSize)
	}
	if len(proof.CoinbaseTx) != 4 {
		t.Fatalf("coinbase tx length = %d, want 4", len(proof.CoinbaseTx))
	}
	if len(proof.CoinbaseBranch) != 1 {
		t.Fatalf("coinbase branch length = %d, want 1", len(proof.CoinbaseBranch))
	}
	if len(proof.ChainBranch) != 1 {
		t.Fatalf("chain branch length = %d, want 1", len(proof.ChainBranch))
	}
	if proof.CoinbaseBranchIndex != 7 {
		t.Fatalf("coinbase branch index = %d, want 7", proof.CoinbaseBranchIndex)
	}
	if proof.ChainBranchIndex != 11 {
		t.Fatalf("chain branch index = %d, want 11", proof.ChainBranchIndex)
	}
}

func TestParseAuxPoWRejectsMissingPayload(t *testing.T) {
	if _, err := parseAuxPoW(nil); !errors.Is(err, errNoAuxPoW) {
		t.Fatalf("error = %v, want %v", err, errNoAuxPoW)
	}
}

func TestParseAuxPoWRejectsInvalidMagic(t *testing.T) {
	payload := []byte("NOTAUX1")
	if _, err := parseAuxPoW(payload); !errors.Is(err, errInvalidAuxPoWMagic) {
		t.Fatalf("error = %v, want %v", err, errInvalidAuxPoWMagic)
	}
}

func TestParseAuxPoWRejectsUnsupportedVersion(t *testing.T) {
	payload := makeTestAuxPoWPayload(t)
	payload[len(auxPowMagic)] = 99

	if _, err := parseAuxPoW(payload); !errors.Is(err, errUnsupportedAuxPoW) {
		t.Fatalf("error = %v, want %v", err, errUnsupportedAuxPoW)
	}
}

func TestParseAuxPoWRejectsTruncatedPayload(t *testing.T) {
	payload := makeTestAuxPoWPayload(t)
	payload = payload[:len(payload)-3]

	if _, err := parseAuxPoW(payload); err == nil {
		t.Fatalf("error = nil, want truncated payload rejection")
	}
}

func TestParseAuxPoWRejectsOversizedPayload(t *testing.T) {
	payload := make([]byte, maxAuxPoWExtraDataSize+1)
	copy(payload, auxPowMagic)

	if _, err := parseAuxPoW(payload); !errors.Is(err, errOversizedAuxPoW) {
		t.Fatalf("error = %v, want %v", err, errOversizedAuxPoW)
	}
}

func TestHasAuxPoWPayload(t *testing.T) {
	if !hasAuxPoWPayload(makeTestAuxPoWPayload(t)) {
		t.Fatalf("hasAuxPoWPayload = false, want true")
	}
	if hasAuxPoWPayload([]byte("plain-extra-data")) {
		t.Fatalf("hasAuxPoWPayload = true, want false")
	}
}

func findAuxPoWParentHeaderForDifficulty(t *testing.T, difficulty *big.Int) []byte {
	t.Helper()

	header := make([]byte, litecoinHeaderSize)
	target := new(big.Int).Div(two256, difficulty)

	for nonce := uint64(0); nonce < 1000000; nonce++ {
		binary.LittleEndian.PutUint64(header[litecoinHeaderSize-8:], nonce)
		hash, err := scryptHash(header)
		if err != nil {
			t.Fatalf("scryptHash error = %v", err)
		}
		if new(big.Int).SetBytes(hash).Cmp(target) <= 0 {
			return append([]byte(nil), header...)
		}
	}

	t.Fatalf("failed to find parent header for difficulty %v", difficulty)
	return nil
}

func TestVerifyAuxPoWParentWorkAcceptsValidWork(t *testing.T) {
	difficulty := big.NewInt(1)
	parentHeader := findAuxPoWParentHeaderForDifficulty(t, difficulty)

	if err := verifyAuxPoWParentWork(parentHeader, difficulty, 0); err != nil {
		t.Fatalf("verifyAuxPoWParentWork error = %v, want nil", err)
	}
}

func TestVerifyAuxPoWParentWorkRejectsBadHeaderLength(t *testing.T) {
	if err := verifyAuxPoWParentWork(make([]byte, litecoinHeaderSize-1), big.NewInt(1), 1); !errors.Is(err, errInvalidParentHeader) {
		t.Fatalf("error = %v, want %v", err, errInvalidParentHeader)
	}
}

func TestVerifyAuxPoWParentWorkRejectsInvalidDifficulty(t *testing.T) {
	if err := verifyAuxPoWParentWork(make([]byte, litecoinHeaderSize), big.NewInt(0), 1); !errors.Is(err, errInvalidDifficulty) {
		t.Fatalf("error = %v, want %v", err, errInvalidDifficulty)
	}
}

func TestVerifyAuxPoWParentWorkRejectsInsufficientWork(t *testing.T) {
	parentHeader := make([]byte, litecoinHeaderSize)
	impossibleDifficulty := new(big.Int).Set(two256)

	if err := verifyAuxPoWParentWork(parentHeader, impossibleDifficulty, 1); !errors.Is(err, errInvalidParentWork) {
		t.Fatalf("error = %v, want %v", err, errInvalidParentWork)
	}
}

func TestBitcoinHash256Deterministic(t *testing.T) {
	got1 := bitcoinHash256([]byte("zcu auxpow"))
	got2 := bitcoinHash256([]byte("zcu auxpow"))

	if len(got1) != auxPowHashSize {
		t.Fatalf("hash length = %d, want %d", len(got1), auxPowHashSize)
	}
	if !bytes.Equal(got1, got2) {
		t.Fatalf("bitcoinHash256 not deterministic")
	}
}

func TestCalculateMerkleRootFromBranchLeftRightOrdering(t *testing.T) {
	leaf := bitcoinHash256([]byte("leaf"))
	sibling := bitcoinHash256([]byte("sibling"))

	leftPair := append(append([]byte{}, leaf...), sibling...)
	wantLeft := bitcoinHash256(leftPair)

	gotLeft, err := calculateMerkleRootFromBranch(leaf, [][]byte{sibling}, 0)
	if err != nil {
		t.Fatalf("calculateMerkleRootFromBranch left error = %v", err)
	}
	if !bytes.Equal(gotLeft, wantLeft) {
		t.Fatalf("left root mismatch")
	}

	rightPair := append(append([]byte{}, sibling...), leaf...)
	wantRight := bitcoinHash256(rightPair)

	gotRight, err := calculateMerkleRootFromBranch(leaf, [][]byte{sibling}, 1)
	if err != nil {
		t.Fatalf("calculateMerkleRootFromBranch right error = %v", err)
	}
	if !bytes.Equal(gotRight, wantRight) {
		t.Fatalf("right root mismatch")
	}
}

func TestVerifyMerkleBranchAcceptsExpectedRoot(t *testing.T) {
	leaf := bitcoinHash256([]byte("coinbase tx"))
	sibling := bitcoinHash256([]byte("other tx"))

	root, err := calculateMerkleRootFromBranch(leaf, [][]byte{sibling}, 0)
	if err != nil {
		t.Fatalf("calculateMerkleRootFromBranch error = %v", err)
	}

	if err := verifyMerkleBranch(leaf, [][]byte{sibling}, 0, root); err != nil {
		t.Fatalf("verifyMerkleBranch error = %v, want nil", err)
	}
}

func TestVerifyMerkleBranchRejectsWrongRoot(t *testing.T) {
	leaf := bitcoinHash256([]byte("coinbase tx"))
	sibling := bitcoinHash256([]byte("other tx"))
	wrongRoot := bitcoinHash256([]byte("wrong root"))

	if err := verifyMerkleBranch(leaf, [][]byte{sibling}, 0, wrongRoot); err == nil {
		t.Fatalf("error = nil, want merkle root mismatch")
	}
}

func TestCalculateMerkleRootFromBranchRejectsBadLengths(t *testing.T) {
	leaf := []byte{1, 2, 3}
	if _, err := calculateMerkleRootFromBranch(leaf, nil, 0); err == nil {
		t.Fatalf("error = nil, want invalid leaf length")
	}

	goodLeaf := bitcoinHash256([]byte("leaf"))
	badSibling := []byte{1, 2, 3}
	if _, err := calculateMerkleRootFromBranch(goodLeaf, [][]byte{badSibling}, 0); err == nil {
		t.Fatalf("error = nil, want invalid branch hash length")
	}
}

func makeParentHeaderWithMerkleRoot(root []byte) []byte {
	header := make([]byte, litecoinHeaderSize)
	copy(header[36:68], root)
	return header
}

func TestParentHeaderMerkleRootExtractsRoot(t *testing.T) {
	want := bitcoinHash256([]byte("parent merkle root"))
	header := makeParentHeaderWithMerkleRoot(want)

	got, err := parentHeaderMerkleRoot(header)
	if err != nil {
		t.Fatalf("parentHeaderMerkleRoot error = %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("merkle root mismatch")
	}
}

func TestParentHeaderMerkleRootRejectsBadLength(t *testing.T) {
	if _, err := parentHeaderMerkleRoot(make([]byte, litecoinHeaderSize-1)); !errors.Is(err, errInvalidParentHeader) {
		t.Fatalf("error = %v, want %v", err, errInvalidParentHeader)
	}
}

func TestVerifyAuxPoWCoinbaseMerkleBranchAcceptsValidBranch(t *testing.T) {
	coinbaseTx := []byte("coinbase transaction")
	coinbaseHash := bitcoinHash256(coinbaseTx)
	sibling := bitcoinHash256([]byte("sibling transaction"))

	parentRoot, err := calculateMerkleRootFromBranch(coinbaseHash, [][]byte{sibling}, 0)
	if err != nil {
		t.Fatalf("calculateMerkleRootFromBranch error = %v", err)
	}

	proof := &AuxPoWProof{
		ParentHeader:        makeParentHeaderWithMerkleRoot(parentRoot),
		CoinbaseTx:          coinbaseTx,
		CoinbaseBranch:      [][]byte{sibling},
		CoinbaseBranchIndex: 0,
	}

	if err := verifyAuxPoWCoinbaseMerkleBranch(proof); err != nil {
		t.Fatalf("verifyAuxPoWCoinbaseMerkleBranch error = %v", err)
	}
}

func TestVerifyAuxPoWCoinbaseMerkleBranchRejectsWrongBranch(t *testing.T) {
	coinbaseTx := []byte("coinbase transaction")
	coinbaseHash := bitcoinHash256(coinbaseTx)
	sibling := bitcoinHash256([]byte("sibling transaction"))

	parentRoot, err := calculateMerkleRootFromBranch(coinbaseHash, [][]byte{sibling}, 0)
	if err != nil {
		t.Fatalf("calculateMerkleRootFromBranch error = %v", err)
	}

	wrongSibling := bitcoinHash256([]byte("wrong sibling transaction"))
	proof := &AuxPoWProof{
		ParentHeader:        makeParentHeaderWithMerkleRoot(parentRoot),
		CoinbaseTx:          coinbaseTx,
		CoinbaseBranch:      [][]byte{wrongSibling},
		CoinbaseBranchIndex: 0,
	}

	if err := verifyAuxPoWCoinbaseMerkleBranch(proof); err == nil {
		t.Fatalf("error = nil, want coinbase merkle branch rejection")
	}
}

func TestVerifyAuxPoWCoinbaseMerkleBranchRejectsNilProof(t *testing.T) {
	if err := verifyAuxPoWCoinbaseMerkleBranch(nil); !errors.Is(err, errNoAuxPoW) {
		t.Fatalf("error = %v, want %v", err, errNoAuxPoW)
	}
}

func TestAuxPoWChildCommitmentBuildsExpectedBytes(t *testing.T) {
	childHash := bitcoinHash256([]byte("zcu child hash"))

	commitment, err := auxPowChildCommitment(childHash)
	if err != nil {
		t.Fatalf("auxPowChildCommitment error = %v", err)
	}

	if !bytes.HasPrefix(commitment, auxPowCommitmentMagic) {
		t.Fatalf("commitment missing magic prefix")
	}
	if !bytes.Equal(commitment[len(auxPowCommitmentMagic):], childHash) {
		t.Fatalf("commitment child hash mismatch")
	}
}

func TestAuxPoWChildCommitmentRejectsBadHashLength(t *testing.T) {
	if _, err := auxPowChildCommitment([]byte{1, 2, 3}); err == nil {
		t.Fatalf("error = nil, want invalid child hash length")
	}
}

func TestVerifyAuxPoWChildCommitmentAcceptsPresentCommitment(t *testing.T) {
	childHash := bitcoinHash256([]byte("zcu child hash"))
	commitment, err := auxPowChildCommitment(childHash)
	if err != nil {
		t.Fatalf("auxPowChildCommitment error = %v", err)
	}

	coinbaseTx := append([]byte("prefix"), commitment...)
	coinbaseTx = append(coinbaseTx, []byte("suffix")...)

	proof := &AuxPoWProof{CoinbaseTx: coinbaseTx}
	if err := verifyAuxPoWChildCommitment(proof, childHash); err != nil {
		t.Fatalf("verifyAuxPoWChildCommitment error = %v", err)
	}
}

func TestVerifyAuxPoWChildCommitmentRejectsMissingCommitment(t *testing.T) {
	childHash := bitcoinHash256([]byte("zcu child hash"))
	proof := &AuxPoWProof{CoinbaseTx: []byte("coinbase without commitment")}

	if err := verifyAuxPoWChildCommitment(proof, childHash); err == nil {
		t.Fatalf("error = nil, want missing child commitment rejection")
	}
}

func TestVerifyAuxPoWChildCommitmentRejectsNilProof(t *testing.T) {
	childHash := bitcoinHash256([]byte("zcu child hash"))

	if err := verifyAuxPoWChildCommitment(nil, childHash); !errors.Is(err, errNoAuxPoW) {
		t.Fatalf("error = %v, want %v", err, errNoAuxPoW)
	}
}

func makeFullTestAuxPoWPayload(t *testing.T, childHash []byte, difficulty *big.Int) []byte {
	t.Helper()

	parentHeader := findAuxPoWParentHeaderForDifficulty(t, difficulty)

	commitment, err := auxPowChildCommitment(childHash)
	if err != nil {
		t.Fatalf("auxPowChildCommitment error = %v", err)
	}

	coinbaseTx := append([]byte("coinbase-prefix"), commitment...)
	coinbaseTx = append(coinbaseTx, []byte("coinbase-suffix")...)
	coinbaseHash := bitcoinHash256(coinbaseTx)

	sibling := bitcoinHash256([]byte("sibling transaction"))
	parentRoot, err := calculateMerkleRootFromBranch(coinbaseHash, [][]byte{sibling}, 0)
	if err != nil {
		t.Fatalf("calculateMerkleRootFromBranch error = %v", err)
	}
	copy(parentHeader[36:68], parentRoot)

	payload := make([]byte, 0)
	payload = append(payload, auxPowMagic...)
	payload = append(payload, auxPowVersion1)
	payload = append(payload, parentHeader...)

	var coinbaseLen [4]byte
	binary.LittleEndian.PutUint32(coinbaseLen[:], uint32(len(coinbaseTx)))
	payload = append(payload, coinbaseLen[:]...)
	payload = append(payload, coinbaseTx...)

	payload = append(payload, byte(1))
	payload = append(payload, sibling...)

	payload = append(payload, byte(0))

	var idx [4]byte
	binary.LittleEndian.PutUint32(idx[:], 0)
	payload = append(payload, idx[:]...)
	binary.LittleEndian.PutUint32(idx[:], 0)
	payload = append(payload, idx[:]...)

	return payload
}

func TestVerifyAuxPoWProofAcceptsValidProof(t *testing.T) {
	difficulty := big.NewInt(1)
	childHash := bitcoinHash256([]byte("zcu child block"))
	payload := makeFullTestAuxPoWPayload(t, childHash, difficulty)

	if err := verifyAuxPoWProof(payload, childHash, difficulty, 0); err != nil {
		t.Fatalf("verifyAuxPoWProof error = %v, want nil", err)
	}
}

func TestVerifyAuxPoWProofRejectsWrongChildCommitment(t *testing.T) {
	difficulty := big.NewInt(1)
	childHash := bitcoinHash256([]byte("zcu child block"))
	payload := makeFullTestAuxPoWPayload(t, childHash, difficulty)

	wrongChildHash := bitcoinHash256([]byte("wrong child block"))
	if err := verifyAuxPoWProof(payload, wrongChildHash, difficulty, 0); err == nil {
		t.Fatalf("error = nil, want wrong child commitment rejection")
	}
}

func TestVerifyAuxPoWProofRejectsWrongParentMerkleRoot(t *testing.T) {
	difficulty := big.NewInt(1)
	childHash := bitcoinHash256([]byte("zcu child block"))
	payload := makeFullTestAuxPoWPayload(t, childHash, difficulty)

	proof, err := parseAuxPoW(payload)
	if err != nil {
		t.Fatalf("parseAuxPoW error = %v", err)
	}
	copy(proof.ParentHeader[36:68], bitcoinHash256([]byte("wrong parent root")))

	rebuilt := make([]byte, 0)
	rebuilt = append(rebuilt, auxPowMagic...)
	rebuilt = append(rebuilt, auxPowVersion1)
	rebuilt = append(rebuilt, proof.ParentHeader...)

	var coinbaseLen [4]byte
	binary.LittleEndian.PutUint32(coinbaseLen[:], uint32(len(proof.CoinbaseTx)))
	rebuilt = append(rebuilt, coinbaseLen[:]...)
	rebuilt = append(rebuilt, proof.CoinbaseTx...)

	rebuilt = append(rebuilt, byte(len(proof.CoinbaseBranch)))
	for _, h := range proof.CoinbaseBranch {
		rebuilt = append(rebuilt, h...)
	}

	rebuilt = append(rebuilt, byte(len(proof.ChainBranch)))
	for _, h := range proof.ChainBranch {
		rebuilt = append(rebuilt, h...)
	}

	var idx [4]byte
	binary.LittleEndian.PutUint32(idx[:], proof.CoinbaseBranchIndex)
	rebuilt = append(rebuilt, idx[:]...)
	binary.LittleEndian.PutUint32(idx[:], proof.ChainBranchIndex)
	rebuilt = append(rebuilt, idx[:]...)

	if err := verifyAuxPoWProof(rebuilt, childHash, difficulty, 0); err == nil {
		t.Fatalf("error = nil, want wrong parent merkle root rejection")
	}
}

func TestVerifyAuxPoWProofRejectsInvalidParentWork(t *testing.T) {
	difficulty := big.NewInt(1)
	childHash := bitcoinHash256([]byte("zcu child block"))
	payload := makeFullTestAuxPoWPayload(t, childHash, difficulty)

	impossibleDifficulty := new(big.Int).Set(two256)
	if err := verifyAuxPoWProof(payload, childHash, impossibleDifficulty, 1); !errors.Is(err, errInvalidParentWork) {
		t.Fatalf("error = %v, want %v", err, errInvalidParentWork)
	}
}
