package params

import (
	"crypto/sha256"
	"encoding/binary"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
)

const ZCUMainnetChainID = uint64(90031273)

var (
	// Proposed mainnet values are available for explicitly constructing mainnet
	// configuration, but are never used as fallbacks by consensus.
	ZCUMainnetUpgradeCoinbaseAddress = common.HexToAddress("0xa17442a688d38875063f46fd3ae2ba2f2e4a8c82")
	ZCUMainnetUpgradeReward          = new(big.Int).Mul(big.NewInt(3533333333), big.NewInt(1e10))
	ZCUMainnetUpgradeTargetSpacing   = uint64(30)
)

// IsZCUMainnetUpgradeActive retains its candidate API name but is explicitly
// scheduled per Scrypt chain, including private rehearsal chains. Incomplete
// parameters disable activation and are rejected by CheckConfigForkOrder.
func (c *ChainConfig) IsZCUMainnetUpgradeActive(num *big.Int) bool {
	return c != nil && c.Scrypt != nil && c.Ethash == nil && c.Clique == nil &&
		c.ZCUUpgradeBlock != nil && c.ZCUUpgradeBlock.IsUint64() && c.ZCUUpgradeBlock.Sign() > 0 &&
		c.ZCUUpgradeCoinbase != (common.Address{}) && c.ZCUUpgradeReward != nil && c.ZCUUpgradeReward.Sign() > 0 &&
		c.ZCUUpgradeTargetSpacing != nil && *c.ZCUUpgradeTargetSpacing > 0 &&
		num != nil && num.IsUint64() && num.Cmp(c.ZCUUpgradeBlock) >= 0
}

// ZCUUpgradeParametersChecksum binds all configured economics into the peer
// fork checksum at activation. Before activation EIP-2124 future-fork behavior
// remains unchanged; afterwards same-height/different-parameter peers separate.
func (c *ChainConfig) ZCUUpgradeParametersChecksum() uint64 {
	if c == nil || c.ZCUUpgradeBlock == nil || c.ZCUUpgradeReward == nil || c.ZCUUpgradeTargetSpacing == nil {
		return 0
	}
	payload := make([]byte, 0, 20+len(c.ZCUUpgradeReward.Bytes())+8)
	payload = append(payload, c.ZCUUpgradeCoinbase.Bytes()...)
	payload = append(payload, c.ZCUUpgradeReward.Bytes()...)
	var spacing [8]byte
	binary.BigEndian.PutUint64(spacing[:], *c.ZCUUpgradeTargetSpacing)
	payload = append(payload, spacing[:]...)
	digest := sha256.Sum256(payload)
	return binary.BigEndian.Uint64(digest[:8])
}

func zcuUpgradeParametersEqual(a, b *ChainConfig) bool {
	if a == nil || b == nil || a.ZCUUpgradeCoinbase != b.ZCUUpgradeCoinbase {
		return false
	}
	if !configNumEqual(a.ZCUUpgradeReward, b.ZCUUpgradeReward) {
		return false
	}
	if a.ZCUUpgradeTargetSpacing == nil || b.ZCUUpgradeTargetSpacing == nil {
		return a.ZCUUpgradeTargetSpacing == nil && b.ZCUUpgradeTargetSpacing == nil
	}
	return *a.ZCUUpgradeTargetSpacing == *b.ZCUUpgradeTargetSpacing
}
