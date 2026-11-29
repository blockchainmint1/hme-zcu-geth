package forkid

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/params"
	"math/big"
	"testing"
)

func TestZCUUpgradePeerScheduleFiltering(t *testing.T) {
	genesis := common.HexToHash("0x1234")
	spacing := uint64(30)
	current := &params.ChainConfig{ZCUUpgradeBlock: big.NewInt(5), ZCUUpgradeCoinbase: params.ZCUMainnetUpgradeCoinbaseAddress, ZCUUpgradeReward: big.NewInt(7), ZCUUpgradeTargetSpacing: &spacing}
	old := &params.ChainConfig{}
	different := &params.ChainConfig{ZCUUpgradeBlock: big.NewInt(6), ZCUUpgradeCoinbase: params.ZCUMainnetUpgradeCoinbaseAddress, ZCUUpgradeReward: big.NewInt(7), ZCUUpgradeTargetSpacing: &spacing}
	before := newFilter(current, genesis, func() uint64 { return 4 })
	// Future schedule differences are intentionally tolerated by EIP-2124.
	if err := before(NewID(old, genesis, 4)); err != nil {
		t.Fatal(err)
	}
	if err := before(NewID(different, genesis, 4)); err != nil {
		t.Fatal(err)
	}
	after := newFilter(current, genesis, func() uint64 { return 5 })
	if err := after(NewID(old, genesis, 5)); err == nil {
		t.Fatal("accepted unscheduled old peer after fork")
	}
	if err := after(NewID(different, genesis, 5)); err == nil {
		t.Fatal("accepted conflicting schedule after fork")
	}
	if err := after(NewID(current, genesis, 5)); err != nil {
		t.Fatalf("same schedule: %v", err)
	}
}
