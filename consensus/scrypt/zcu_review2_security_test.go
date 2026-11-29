package scrypt

import (
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
)

func TestZCUUpgradeSinglePositionedChildCommitment(t *testing.T) {
	childA := make([]byte, 32)
	childB := make([]byte, 32)
	childA[0], childB[0] = 0xaa, 0xbb
	commitA, err := auxPowChildCommitment(childA)
	if err != nil {
		t.Fatal(err)
	}
	commitB, err := auxPowChildCommitment(childB)
	if err != nil {
		t.Fatal(err)
	}
	single := &AuxPoWProof{CoinbaseTx: append([]byte{1, 2}, commitA...)}
	if err := verifyAuxPoWChildCommitmentWithPolicy(single, childA, true); err != nil {
		t.Fatalf("single matching commitment rejected: %v", err)
	}
	double := &AuxPoWProof{CoinbaseTx: append(append([]byte{1, 2}, commitA...), commitB...)}
	if err := verifyAuxPoWChildCommitment(double, childA); err != nil {
		t.Fatalf("historical proof shape must remain valid before activation: %v", err)
	}
	if err := verifyAuxPoWChildCommitmentWithPolicy(double, childA, true); err == nil {
		t.Fatal("one parent coinbase committed to two children after activation")
	}
	wrong := &AuxPoWProof{CoinbaseTx: append([]byte{1, 2}, commitB...)}
	if err := verifyAuxPoWChildCommitmentWithPolicy(wrong, childA, true); err == nil {
		t.Fatal("sole commitment positioned on the wrong child hash was accepted")
	}
}

func TestZCUUpgradeMissingHistoryFailsClosed(t *testing.T) {
	config := mainnetUpgradeTestConfig()
	parent := testParentHeader()
	parent.Number = new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight)
	parent.Difficulty = big.NewInt(100)
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)
	if got := engine.CalcDifficulty(chain, parent.Time+30, parent); got.Sign() != 0 {
		t.Fatalf("missing activation ancestor returned silent difficulty %v, want invalid zero", got)
	}
}

func TestZCUUpgradeExtraDataLimitsAndHistoricalBoundary(t *testing.T) {
	newHeader := func(extra []byte, upgraded bool) (*params.ChainConfig, *types.Header, *types.Header) {
		config := mainnetUpgradeTestConfig()
		parent := testParentHeader()
		parent.Difficulty = big.NewInt(600)
		if upgraded {
			parent.Number = new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight - 1)
		} else {
			config.ZCUUpgradeBlock = nil
		}
		header := testChildHeader(config, parent)
		header.Difficulty = big.NewInt(1)
		header.Coinbase = config.Scrypt.RequiredCoinbaseAddress
		if upgraded {
			header.Difficulty = big.NewInt(100)
			header.Coinbase = config.ZCUUpgradeCoinbase
		}
		header.Extra = extra
		return config, parent, header
	}
	for _, test := range []struct {
		name     string
		extra    []byte
		upgraded bool
		wantErr  string
	}{
		{name: "legacy 64KiB remains valid", extra: make([]byte, maxAuxPoWExtraDataSize)},
		{name: "upgraded plain 32 bytes valid", extra: make([]byte, params.MaximumExtraDataSize), upgraded: true},
		{name: "upgraded plain 33 bytes rejected", extra: make([]byte, params.MaximumExtraDataSize+1), upgraded: true, wantErr: "non-auxpow extra-data too long"},
		{name: "upgraded 8KiB auxpow header allowed", extra: append([]byte(auxPowMagic), make([]byte, upgradedAuxPoWExtraDataSize-uint64(len(auxPowMagic)))...), upgraded: true},
		{name: "upgraded 8KiB plus one rejected", extra: append([]byte(auxPowMagic), make([]byte, upgradedAuxPoWExtraDataSize+1-uint64(len(auxPowMagic)))...), upgraded: true, wantErr: "extra-data too long"},
	} {
		t.Run(test.name, func(t *testing.T) {
			config, parent, header := newHeader(test.extra, test.upgraded)
			chain := newTestChain(config, parent)
			engine := New(Config{PowMode: ModeFake}, nil, false)
			err := engine.verifyHeader(chain, header, parent, false, false, time.Now().Unix())
			if test.wantErr == "" && err != nil {
				t.Fatalf("valid header rejected: %v", err)
			}
			if test.wantErr != "" && (err == nil || !strings.Contains(err.Error(), test.wantErr)) {
				t.Fatalf("error = %v, want containing %q", err, test.wantErr)
			}
		})
	}
}
