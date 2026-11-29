package scrypt

import (
	"math/big"

	"github.com/ethereum/go-ethereum/consensus"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
)

const (
	zcuMainnetChainID = params.ZCUMainnetChainID

	zcuMainnetUpgradeLWMAWindow = uint64(60)
)

func isZCUMainnetUpgradeActive(config *params.ChainConfig, number *big.Int) bool {
	return config.IsZCUMainnetUpgradeActive(number)
}

// ScryptTargetSpacingSecondsAt returns the target spacing for a block. The
// no-argument ScryptTargetSpacingSeconds function retains the legacy value for
// compatibility; mining RPCs must use this height-aware form.
func ScryptTargetSpacingSecondsAt(config *params.ChainConfig, number *big.Int) uint64 {
	if isZCUMainnetUpgradeActive(config, number) {
		return *config.ZCUUpgradeTargetSpacing
	}
	return scryptTargetSpacingSeconds
}

// ScryptRetargetIntervalAt reports one block once LWMA activates, or the
// legacy 40-block interval before activation.
func ScryptRetargetIntervalAt(config *params.ChainConfig, number *big.Int) uint64 {
	if isZCUMainnetUpgradeActive(config, number) {
		return 1
	}
	return scryptDifficultyAdjustmentInterval
}

func blockRewardAt(config *params.ChainConfig, number *big.Int) *big.Int {
	if isZCUMainnetUpgradeActive(config, number) {
		return new(big.Int).Set(config.ZCUUpgradeReward)
	}
	return new(big.Int).Set(BlockReward)
}

// calculateNextZCUMainnetLWMA activates 30-second LWMA-1 difficulty without
// mixing 180-second historical intervals into the new averaging window.
// At activation, difficulty is divided by six to approximate the same hashrate
// at the sixfold-faster target. Every later calculation uses 60 samples. Missing
// startup samples are virtual 30-second solves at the activation difficulty;
// real post-activation samples replace them oldest first. Legacy solve times
// and difficulty never enter the virtual window.
func calculateNextZCUMainnetLWMA(chain consensus.ChainHeaderReader, parent *types.Header, nextNumber uint64) *big.Int {
	if parent == nil || parent.Number == nil || parent.Difficulty == nil || parent.Difficulty.Sign() <= 0 {
		return new(big.Int).Set(PlaceholderDifficulty)
	}
	config := chain.Config()
	if config == nil || !config.IsZCUMainnetUpgradeActive(new(big.Int).SetUint64(nextNumber)) {
		return new(big.Int).Set(parent.Difficulty)
	}
	activation := config.ZCUUpgradeBlock.Uint64()
	if nextNumber == activation {
		divisor := scryptTargetSpacingSeconds / *config.ZCUUpgradeTargetSpacing
		if divisor == 0 {
			divisor = 1
		}
		difficulty := new(big.Int).Div(new(big.Int).Set(parent.Difficulty), new(big.Int).SetUint64(divisor))
		if difficulty.Sign() <= 0 {
			return new(big.Int).Set(PlaceholderDifficulty)
		}
		return difficulty
	}
	if nextNumber <= activation || !parent.Number.IsUint64() || parent.Number.Uint64() != nextNumber-1 {
		return new(big.Int).Set(parent.Difficulty)
	}

	// Collect newest-to-oldest, stopping at activation so old 180-second
	// intervals can never leak into the new 30-second LWMA.
	headers := make([]*types.Header, 0, zcuMainnetUpgradeLWMAWindow)
	for header := parent; header != nil && header.Number != nil && header.Number.IsUint64() && header.Number.Uint64() >= activation && uint64(len(headers)) < zcuMainnetUpgradeLWMAWindow; {
		headers = append(headers, header)
		if header.Number.Uint64() == activation {
			break
		}
		header = chain.GetHeader(header.ParentHash, header.Number.Uint64()-1)
	}
	expected := nextNumber - activation
	if expected > zcuMainnetUpgradeLWMAWindow {
		expected = zcuMainnetUpgradeLWMAWindow
	}
	if uint64(len(headers)) != expected {
		// CalcDifficulty cannot return an error. Zero can never be a valid seal,
		// so missing history fails closed instead of silently matching a node
		// with incomplete headers.
		return new(big.Int)
	}
	for left, right := 0, len(headers)-1; left < right; left, right = left+1, right-1 {
		headers[left], headers[right] = headers[right], headers[left]
	}
	first := headers[0]
	beforeFirst := chain.GetHeader(first.ParentHash, first.Number.Uint64()-1)
	if beforeFirst == nil {
		return new(big.Int)
	}

	realSamples := uint64(len(headers))
	n := zcuMainnetUpgradeLWMAWindow
	padding := n - realSamples
	targetSpacing := *config.ZCUUpgradeTargetSpacing
	k := n * (n + 1) * targetSpacing / 2
	sumTarget := new(big.Int)
	weightedTime := uint64(0)
	if padding > 0 {
		if first.Difficulty == nil || first.Difficulty.Sign() <= 0 {
			return new(big.Int)
		}
		anchorTarget := difficultyToTargetAt(first.Difficulty, first.Number.Uint64())
		sumTarget.Mul(anchorTarget, new(big.Int).SetUint64(padding))
		weightedTime = targetSpacing * padding * (padding + 1) / 2
	}
	previousTimestamp := beforeFirst.Time
	for i, header := range headers {
		if header.Difficulty == nil || header.Difficulty.Sign() <= 0 {
			return new(big.Int)
		}
		thisTimestamp := header.Time
		if thisTimestamp <= previousTimestamp {
			thisTimestamp = previousTimestamp + 1
		}
		solveTime := thisTimestamp - previousTimestamp
		if solveTime > 6*targetSpacing {
			solveTime = 6 * targetSpacing
		}
		weightedTime += solveTime * (padding + uint64(i+1))
		sumTarget.Add(sumTarget, difficultyToTargetAt(header.Difficulty, header.Number.Uint64()))
		previousTimestamp = thisTimestamp
	}

	// nextTarget = average(target) * weightedTime / k. Delay division until
	// after multiplication to avoid the precision loss of dividing each target.
	nextTarget := new(big.Int).Mul(sumTarget, new(big.Int).SetUint64(weightedTime))
	denominator := new(big.Int).SetUint64(k * n)
	nextTarget.Div(nextTarget, denominator)
	if nextTarget.Sign() <= 0 {
		nextTarget = big.NewInt(1)
	}
	if nextTarget.Cmp(scryptPowLimitTarget) > 0 {
		nextTarget = new(big.Int).Set(scryptPowLimitTarget)
	}
	return targetToDifficultyAt(nextTarget, nextNumber)
}
