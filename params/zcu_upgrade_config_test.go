package params

import (
	"encoding/json"
	"math/big"
	"testing"
)

func TestZCUUpgradeScheduleDisabledByDefault(t *testing.T) {
	c := &ChainConfig{ChainID: big.NewInt(90031273), Scrypt: &ScryptConfig{}}
	for _, height := range []int64{68919, 68920, 999999999} {
		if c.IsZCUMainnetUpgradeActive(big.NewInt(height)) {
			t.Fatalf("unscheduled upgrade active at %d", height)
		}
	}
}

func TestZCUUpgradePrivateScheduleBoundaryAndJSON(t *testing.T) {
	spacing := uint64(30)
	c := &ChainConfig{ChainID: big.NewInt(31273), Scrypt: &ScryptConfig{}, ZCUUpgradeBlock: big.NewInt(5), ZCUUpgradeCoinbase: ZCUMainnetUpgradeCoinbaseAddress, ZCUUpgradeReward: big.NewInt(7), ZCUUpgradeTargetSpacing: &spacing}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var decoded ChainConfig
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		height int64
		active bool
	}{{4, false}, {5, true}, {6, true}} {
		if got := decoded.IsZCUMainnetUpgradeActive(big.NewInt(tc.height)); got != tc.active {
			t.Fatalf("height %d active=%v", tc.height, got)
		}
	}
	if got, ok := decoded.RequiredCoinbase(big.NewInt(5)); !ok || got != ZCUMainnetUpgradeCoinbaseAddress {
		t.Fatalf("private reward destination %s, %v", got, ok)
	}

}

func TestZCUUpgradeScheduleCompatibility(t *testing.T) {
	for _, tc := range []struct {
		old, next *big.Int
		head      uint64
		conflict  bool
		rewind    uint64
	}{
		{nil, big.NewInt(5), 4, false, 0}, {big.NewInt(5), big.NewInt(6), 4, false, 0},
		{nil, big.NewInt(5), 5, true, 4}, {big.NewInt(5), nil, 5, true, 4},
		{big.NewInt(5), big.NewInt(6), 6, true, 4}, {big.NewInt(5), big.NewInt(5), 6, false, 0},
	} {
		old := &ChainConfig{ZCUUpgradeBlock: tc.old}
		next := &ChainConfig{ZCUUpgradeBlock: tc.next}
		err := old.CheckCompatible(next, tc.head)
		if (err != nil) != tc.conflict {
			t.Fatalf("schedule %v -> %v at %d: %v", tc.old, tc.next, tc.head, err)
		}
		if err != nil && (err.What != "ZCU upgrade fork block" || err.RewindTo != tc.rewind) {
			t.Fatalf("wrong conflict: %v", err)
		}
	}
}

func TestZCUUpgradeParameterCompatibility(t *testing.T) {
	spacing := uint64(30)
	base := &ChainConfig{ZCUUpgradeBlock: big.NewInt(5), ZCUUpgradeCoinbase: ZCUMainnetUpgradeCoinbaseAddress, ZCUUpgradeReward: big.NewInt(7), ZCUUpgradeTargetSpacing: &spacing}
	changed := *base
	changed.ZCUUpgradeReward = big.NewInt(8)
	if err := base.CheckCompatible(&changed, 4); err != nil {
		t.Fatalf("future parameter change rejected before activation: %v", err)
	}
	if err := base.CheckCompatible(&changed, 5); err == nil || err.What != "ZCU upgrade parameters" {
		t.Fatalf("active parameter conflict = %v", err)
	}
}

func TestZCUUpgradeRequiresCompletePerChainParameters(t *testing.T) {
	spacing := uint64(30)
	for _, c := range []*ChainConfig{
		{Scrypt: &ScryptConfig{}, ZCUUpgradeBlock: big.NewInt(5)},
		{Scrypt: &ScryptConfig{}, ZCUUpgradeBlock: big.NewInt(5), ZCUUpgradeCoinbase: ZCUMainnetUpgradeCoinbaseAddress},
		{Scrypt: &ScryptConfig{}, ZCUUpgradeBlock: big.NewInt(5), ZCUUpgradeCoinbase: ZCUMainnetUpgradeCoinbaseAddress, ZCUUpgradeReward: big.NewInt(7)},
		{Scrypt: &ScryptConfig{}, ZCUUpgradeCoinbase: ZCUMainnetUpgradeCoinbaseAddress, ZCUUpgradeReward: big.NewInt(7), ZCUUpgradeTargetSpacing: &spacing},
	} {
		if err := c.CheckConfigForkOrder(); err == nil {
			t.Fatalf("accepted incomplete ZCU upgrade config: %+v", c)
		}
		if c.IsZCUMainnetUpgradeActive(big.NewInt(5)) {
			t.Fatal("incomplete config activated with a mainnet fallback")
		}
	}
}

func TestZCUUpgradeInvalidScheduleRejected(t *testing.T) {
	for _, height := range []*big.Int{big.NewInt(-1), big.NewInt(0), new(big.Int).Lsh(big.NewInt(1), 64)} {
		c := &ChainConfig{Scrypt: &ScryptConfig{}, ZCUUpgradeBlock: height}
		if c.CheckConfigForkOrder() == nil {
			t.Fatalf("accepted invalid height %v", height)
		}
	}
	c := *AllEthashProtocolChanges
	c.ZCUUpgradeBlock = big.NewInt(5)
	if c.CheckConfigForkOrder() == nil {
		t.Fatal("accepted ZCU fork on non-Scrypt chain")
	}
}
