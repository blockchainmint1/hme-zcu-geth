package forkid

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/params"
	"math/big"
	"testing"
)

func TestZCUUpgradeForkIDIncludesConfiguredBlock(t *testing.T) {
	spacing := uint64(30)
	c := &params.ChainConfig{ChainID: big.NewInt(31273), Scrypt: &params.ScryptConfig{}, ZCUUpgradeBlock: big.NewInt(5), ZCUUpgradeCoinbase: params.ZCUMainnetUpgradeCoinbaseAddress, ZCUUpgradeReward: big.NewInt(7), ZCUUpgradeTargetSpacing: &spacing}
	forks := gatherForks(c)
	if len(forks) != 1 || forks[0] != 5 {
		t.Fatalf("forks=%v, want [5]", forks)
	}
	genesis := common.HexToHash("0x1234")
	before := NewID(c, genesis, 4)
	after := NewID(c, genesis, 5)
	if before.Next != 5 || after.Next != 0 || before.Hash == after.Hash {
		t.Fatalf("fork IDs before=%v after=%v", before, after)
	}
	otherReward := *c
	otherReward.ZCUUpgradeReward = big.NewInt(8)
	if got := NewID(&otherReward, genesis, 5); got.Hash == after.Hash {
		t.Fatal("same-height fork with a different reward has the same post-activation ID")
	}
	otherWallet := *c
	otherWallet.ZCUUpgradeCoinbase = common.HexToAddress("0x0000000000000000000000000000000000001234")
	if got := NewID(&otherWallet, genesis, 5); got.Hash == after.Hash {
		t.Fatal("same-height fork with a different wallet has the same post-activation ID")
	}
	c.ZCUUpgradeBlock = nil
	if got := NewID(c, genesis, 4); got.Next != 0 || got.Hash != before.Hash {
		t.Fatalf("unscheduled ID=%v", got)
	}
}
