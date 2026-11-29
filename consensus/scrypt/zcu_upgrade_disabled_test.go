package scrypt

import (
	"github.com/ethereum/go-ethereum/core/types"
	"math/big"
	"testing"
)

func TestZCUUpgradeUnscheduledMainnetPreservesHistoricalRules(t *testing.T) {
	config := mainnetUpgradeTestConfig()
	config.ZCUUpgradeBlock = nil
	first := testParentHeader()
	first.Number = big.NewInt(68879)
	first.Time = 1000000
	first.Difficulty = big.NewInt(600)
	chain := newTestChain(config, first)
	parent := first
	for height := uint64(68880); height <= 68919; height++ {
		header := types.CopyHeader(parent)
		header.ParentHash = parent.Hash()
		header.Number = new(big.Int).SetUint64(height)
		header.Time = parent.Time + 180
		chain.addHeader(header)
		parent = header
	}
	engine := New(Config{PowMode: ModeFake}, nil, false)
	if got := engine.CalcDifficulty(chain, parent.Time+180, parent); got.Cmp(big.NewInt(600)) != 0 {
		t.Fatalf("unscheduled legacy retarget %v, want 600", got)
	}
	height := big.NewInt(68920)
	if got := ScryptTargetSpacingSecondsAt(config, height); got != 180 {
		t.Fatalf("unscheduled spacing %d", got)
	}
	if got := ScryptRetargetIntervalAt(config, height); got != 40 {
		t.Fatalf("unscheduled retarget %d", got)
	}
	wantReward := new(big.Int).Mul(big.NewInt(212), big.NewInt(1e18))
	if got := blockRewardAt(config, height); got.Cmp(wantReward) != 0 {
		t.Fatalf("unscheduled reward %v", got)
	}
	if got, ok := config.RequiredCoinbase(height); !ok || got != config.Scrypt.RequiredCoinbaseAddress {
		t.Fatalf("unscheduled reward destination %s %v", got, ok)
	}
}
