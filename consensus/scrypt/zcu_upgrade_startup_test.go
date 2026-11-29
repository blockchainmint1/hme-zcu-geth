package scrypt

import (
	"math"
	"math/big"
	"math/rand"
	"testing"
)

// TestZCUUpgradeLaggedStartupRegression uses the auditor's parent-arrival
// timestamp model, but adds exact assertions instead of a logging-only probe.
func TestZCUUpgradeLaggedStartupRegression(t *testing.T) {
	config := mainnetUpgradeTestConfig()
	engine := New(Config{PowMode: ModeFake}, nil, false)
	parent := testParentHeader()
	parent.Number = new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight - 1)
	parent.Time = 1000000
	parent.Difficulty = big.NewInt(600)
	chain := newTestChain(config, parent)
	arrival := float64(parent.Time) + 180
	for i, want := range []int64{100, 86, 86, 87} {
		diff := engine.CalcDifficulty(chain, parent.Time+30, parent)
		if diff.Cmp(big.NewInt(want)) != 0 {
			t.Fatalf("lagged startup step %d difficulty=%v, want %d", i, diff, want)
		}
		header := testChildHeader(config, parent)
		header.Difficulty = diff
		header.Time = uint64(math.Round(arrival))
		if header.Time <= parent.Time {
			header.Time = parent.Time + 1
		}
		chain.addHeader(header)
		parent = header
		arrival += float64(diff.Int64()) * 0.3
	}
}

func TestZCUUpgradePaddedWindowStochasticRehearsal(t *testing.T) {
	for _, lag := range []bool{false, true} {
		for _, seed := range []int64{1, 2, 3} {
			config := mainnetUpgradeTestConfig()
			engine := New(Config{PowMode: ModeFake}, nil, false)
			parent := testParentHeader()
			parent.Number = new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight - 1)
			parent.Time = 1000000
			parent.Difficulty = big.NewInt(600)
			chain := newTestChain(config, parent)
			arrival := float64(parent.Time)
			if lag {
				arrival += 180
			}
			rng := rand.New(rand.NewSource(seed))
			sum := float64(0)
			for i := 0; i < 240; i++ {
				diff := engine.CalcDifficulty(chain, parent.Time+30, parent)
				if diff.Sign() <= 0 {
					t.Fatalf("lag=%v seed=%d nonpositive difficulty", lag, seed)
				}
				solve := rng.ExpFloat64() * float64(diff.Int64()) * 0.3
				nextArrival := arrival + solve
				timestamp := nextArrival
				if lag {
					timestamp = arrival
				}
				header := testChildHeader(config, parent)
				header.Difficulty = diff
				header.Time = uint64(math.Round(timestamp))
				if header.Time <= parent.Time {
					header.Time = parent.Time + 1
				}
				chain.addHeader(header)
				parent = header
				arrival = nextArrival
				sum += solve
			}
			mean := sum / 240
			if mean < 20 || mean > 40 {
				t.Fatalf("lag=%v seed=%d 240-block mean %.2f outside rehearsal sanity bounds", lag, seed, mean)
			}
			t.Logf("lag=%v seed=%d simulated 240-block mean %.2fs", lag, seed, mean)
		}
	}
}
