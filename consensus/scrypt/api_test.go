package scrypt

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
)

func makeYiimpAuxPoWHexFromInternalPayload(t *testing.T, payload []byte) string {
	t.Helper()

	proof, err := parseAuxPoW(payload)
	if err != nil {
		t.Fatalf("parseAuxPoW error = %v", err)
	}

	parentHash := bitcoinHash256([]byte("synthetic yiimp parent hash"))

	var raw []byte
	raw = append(raw, proof.CoinbaseTx...)
	raw = append(raw, parentHash...)

	raw = append(raw, byte(len(proof.CoinbaseBranch)))
	for _, h := range proof.CoinbaseBranch {
		raw = append(raw, h...)
	}

	var idx [4]byte
	binary.LittleEndian.PutUint32(idx[:], proof.CoinbaseBranchIndex)
	raw = append(raw, idx[:]...)

	raw = append(raw, byte(len(proof.ChainBranch)))
	for _, h := range proof.ChainBranch {
		raw = append(raw, h...)
	}

	binary.LittleEndian.PutUint32(idx[:], proof.ChainBranchIndex)
	raw = append(raw, idx[:]...)

	raw = append(raw, proof.ParentHeader...)

	return hex.EncodeToString(raw)
}

func makeSubmitAuxBlockTestAPI(t *testing.T) (*API, common.Hash, string) {
	t.Helper()

	engine := New(Config{}, nil, false)

	header := &types.Header{
		Number:     big.NewInt(0),
		Time:       180,
		Difficulty: big.NewInt(1),
		GasLimit:   30000000,
		Extra:      nil,
	}

	childHashBytes := engine.auxPowChildSealHash(header)
	childHash := common.BytesToHash(childHashBytes)

	payload := makeFullTestAuxPoWPayload(t, childHashBytes, header.Difficulty)
	auxpowHex := makeYiimpAuxPoWHexFromInternalPayload(t, payload)

	engine.auxLock.Lock()
	engine.auxWorks[childHash] = types.CopyHeader(header)
	engine.auxLock.Unlock()

	return &API{scrypt: engine}, childHash, auxpowHex
}

func TestCreateAuxBlockUsesRequiredCoinbaseWhenConfigured(t *testing.T) {
	required := common.HexToAddress("0xe3Aa1b921b0865E4092EB2CE2672Fcac3990Bdfe")
	engine := New(Config{}, nil, false)
	parent := &types.Header{
		Number:     big.NewInt(0),
		Time:       180,
		Difficulty: big.NewInt(1),
		GasLimit:   30000000,
	}
	chain := newTestChain(&params.ChainConfig{
		ChainID: big.NewInt(31273),
		Scrypt: &params.ScryptConfig{
			RequiredCoinbaseAddress:          required,
			RequiredCoinbaseActivationHeight: big.NewInt(1),
		},
	}, parent)

	api := &API{scrypt: engine, chain: chain}
	result, err := api.CreateAuxBlock("0x000000000000000000000000000000000000dead")
	if err != nil {
		t.Fatalf("CreateAuxBlock error = %v", err)
	}
	childHash := common.HexToHash("0x" + result.Hash)

	engine.auxLock.Lock()
	header := engine.auxWorks[childHash]
	engine.auxLock.Unlock()
	if header == nil {
		t.Fatalf("pending auxpow header not stored")
	}
	if header.Coinbase != required {
		t.Fatalf("coinbase = %s, want %s", header.Coinbase.Hex(), required.Hex())
	}
}

func TestSubmitAuxBlockRejectsBadWorkHash(t *testing.T) {
	api, _, auxpowHex := makeSubmitAuxBlockTestAPI(t)

	ok, err := api.SubmitAuxBlock("bad", auxpowHex)
	if err == nil {
		t.Fatalf("error = nil, want invalid work hash")
	}
	if ok {
		t.Fatalf("ok = true, want false")
	}
	if !strings.Contains(err.Error(), "invalid auxpow work hash") {
		t.Fatalf("error = %v, want invalid auxpow work hash", err)
	}
}

func TestSubmitAuxBlockRejectsUnknownWork(t *testing.T) {
	api, _, auxpowHex := makeSubmitAuxBlockTestAPI(t)

	unknown := common.HexToHash("0x1111111111111111111111111111111111111111111111111111111111111111")
	ok, err := api.SubmitAuxBlock(unknown.Hex()[2:], auxpowHex)
	if err == nil {
		t.Fatalf("error = nil, want unknown work")
	}
	if ok {
		t.Fatalf("ok = true, want false")
	}
	if !strings.Contains(err.Error(), "unknown auxpow work") {
		t.Fatalf("error = %v, want unknown auxpow work", err)
	}
}

func TestSubmitAuxBlockRejectsBadYiimpAuxPoW(t *testing.T) {
	api, childHash, _ := makeSubmitAuxBlockTestAPI(t)

	ok, err := api.SubmitAuxBlock(childHash.Hex()[2:], "not-hex")
	if !errors.Is(err, errInvalidYiimpAuxPoW) {
		t.Fatalf("error = %v, want %v", err, errInvalidYiimpAuxPoW)
	}
	if ok {
		t.Fatalf("ok = true, want false")
	}
}

func TestSubmitAuxBlockVerifiesValidYiimpAuxPoW(t *testing.T) {
	api, childHash, auxpowHex := makeSubmitAuxBlockTestAPI(t)

	ok, err := api.SubmitAuxBlock(childHash.Hex()[2:], auxpowHex)
	if err != nil {
		t.Fatalf("SubmitAuxBlock error = %v, want nil", err)
	}
	if !ok {
		t.Fatalf("ok = false, want true")
	}
}

func TestSubmitAuxBlockPrefersExplicitZCUCommitmentWhenYiimpPayloadIsAmbiguous(t *testing.T) {
	engine := New(Config{}, nil, false)

	header := &types.Header{
		Number:     big.NewInt(0),
		Time:       180,
		Difficulty: big.NewInt(1),
		GasLimit:   30000000,
		Extra:      nil,
	}

	childHash := common.BytesToHash(engine.auxPowChildSealHash(header))
	auxpowHex := makeAmbiguousYiimpAuxPoWHexWithExplicitCommitment(t, childHash)

	engine.auxLock.Lock()
	engine.auxWorks[childHash] = types.CopyHeader(header)
	engine.auxLock.Unlock()

	api := &API{scrypt: engine}
	ok, err := api.SubmitAuxBlock(childHash.Hex()[2:], auxpowHex)
	if err != nil {
		t.Fatalf("SubmitAuxBlock error = %v, want nil", err)
	}
	if !ok {
		t.Fatalf("ok = false, want true")
	}
}
