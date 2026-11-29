package scrypt

import (
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
)

const zcuMainnetUpgradeActivationHeight = uint64(68920) // historical unit fixture only; never a production schedule

func mainnetUpgradeTestConfig() *params.ChainConfig {
	config := testConfig()
	config.ChainID = new(big.Int).SetUint64(zcuMainnetChainID)
	config.Scrypt.RequiredCoinbaseAddress = common.HexToAddress("0xe3Aa1b921b0865E4092EB2CE2672Fcac3990Bdfe")
	config.Scrypt.RequiredCoinbaseActivationHeight = big.NewInt(1)
	config.ZCUUpgradeBlock = new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight)
	config.ZCUUpgradeCoinbase = params.ZCUMainnetUpgradeCoinbaseAddress
	config.ZCUUpgradeReward = new(big.Int).Set(params.ZCUMainnetUpgradeReward)
	config.ZCUUpgradeTargetSpacing = new(uint64)
	*config.ZCUUpgradeTargetSpacing = params.ZCUMainnetUpgradeTargetSpacing
	return config
}

func TestZCUMainnetUpgradeCoinbaseBoundary(t *testing.T) {
	config := mainnetUpgradeTestConfig()
	legacy := config.Scrypt.RequiredCoinbaseAddress
	for _, test := range []struct {
		height uint64
		want   common.Address
	}{
		{zcuMainnetUpgradeActivationHeight - 1, legacy},
		{zcuMainnetUpgradeActivationHeight, config.ZCUUpgradeCoinbase},
		{zcuMainnetUpgradeActivationHeight + 1, config.ZCUUpgradeCoinbase},
	} {
		got, ok := requiredCoinbase(config, new(big.Int).SetUint64(test.height))
		if !ok || got != test.want {
			t.Fatalf("height %d coinbase = %s, %v; want %s, true", test.height, got.Hex(), ok, test.want.Hex())
		}
	}
}

func TestZCUMainnetUpgradeRejectsOldCoinbase(t *testing.T) {
	config := mainnetUpgradeTestConfig()
	parent := testParentHeader()
	parent.Number = new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight - 1)
	parent.Difficulty = big.NewInt(600)
	header := testChildHeader(config, parent)
	header.Coinbase = config.Scrypt.RequiredCoinbaseAddress
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)
	err := engine.verifyHeader(chain, header, parent, false, false, time.Now().Unix())
	if err == nil || !strings.Contains(err.Error(), "wrong coinbase") {
		t.Fatalf("error = %v, want old coinbase rejection", err)
	}
}

func TestZCUMainnetUpgradeRewardBoundary(t *testing.T) {
	config := mainnetUpgradeTestConfig()
	legacyWant := new(big.Int).Mul(big.NewInt(212), big.NewInt(1e18))
	upgradeWant := new(big.Int).Mul(big.NewInt(3533333333), big.NewInt(1e10))
	if got := blockRewardAt(config, new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight-1)); got.Cmp(legacyWant) != 0 {
		t.Fatalf("legacy reward = %s, want %s", got, legacyWant)
	}
	if got := blockRewardAt(config, new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight)); got.Cmp(upgradeWant) != 0 {
		t.Fatalf("upgrade reward = %s, want %s (35.33333333 ZCU)", got, upgradeWant)
	}
	legacyDaily := new(big.Int).Mul(legacyWant, big.NewInt(480))
	upgradeDaily := new(big.Int).Mul(upgradeWant, big.NewInt(2880))
	if upgradeDaily.Cmp(legacyDaily) >= 0 {
		t.Fatalf("upgrade daily issuance %s must be slightly below legacy %s", upgradeDaily, legacyDaily)
	}
	wantReduction := big.NewInt(9600000000000) // 0.0000096 ZCU in wei
	if got := new(big.Int).Sub(legacyDaily, upgradeDaily); got.Cmp(wantReduction) != 0 {
		t.Fatalf("daily issuance reduction = %s wei, want %s", got, wantReduction)
	}
}

func TestZCUMainnetUpgradeCadenceBoundary(t *testing.T) {
	config := mainnetUpgradeTestConfig()
	before := new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight - 1)
	at := new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight)
	if got := ScryptTargetSpacingSecondsAt(config, before); got != 180 {
		t.Fatalf("legacy target = %d, want 180", got)
	}
	if got := ScryptTargetSpacingSecondsAt(config, at); got != 30 {
		t.Fatalf("upgrade target = %d, want 30", got)
	}
	if got := ScryptRetargetIntervalAt(config, before); got != 40 {
		t.Fatalf("legacy retarget interval = %d, want 40", got)
	}
	if got := ScryptRetargetIntervalAt(config, at); got != 1 {
		t.Fatalf("LWMA retarget interval = %d, want 1", got)
	}
}

func TestZCUMainnetUpgradeActivationDividesDifficultyBySix(t *testing.T) {
	for _, test := range []struct{ parent, want int64 }{{600, 100}, {601, 100}, {5, 1}} {
		config := mainnetUpgradeTestConfig()
		parent := testParentHeader()
		parent.Number = new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight - 1)
		parent.Difficulty = big.NewInt(test.parent)
		chain := newTestChain(config, parent)
		engine := New(Config{PowMode: ModeFake}, nil, false)
		if got := engine.CalcDifficulty(chain, parent.Time+30, parent); got.Cmp(big.NewInt(test.want)) != 0 {
			t.Fatalf("parent difficulty %d: activation difficulty = %v, want %d", test.parent, got, test.want)
		}
	}
}

func TestZCUMainnetUpgradeLWMAExcludesLegacyHistory(t *testing.T) {
	config := mainnetUpgradeTestConfig()
	legacy := testParentHeader()
	legacy.Number = new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight - 1)
	legacy.Time = 1000000
	legacy.Difficulty = big.NewInt(999999)
	activation := testChildHeader(config, legacy)
	activation.Time = legacy.Time + 30
	activation.Difficulty = big.NewInt(100)
	chain := newTestChain(config, legacy, activation)
	engine := New(Config{PowMode: ModeFake}, nil, false)
	if got := engine.CalcDifficulty(chain, activation.Time+30, activation); got.Cmp(big.NewInt(100)) != 0 {
		t.Fatalf("first post-activation difficulty = %v, want 100; legacy history leaked into LWMA", got)
	}
}

func TestZCUMainnetUpgradeLWMAUniformAndFastBlocks(t *testing.T) {
	for _, test := range []struct {
		name      string
		solveTime uint64
		want      *big.Int
	}{
		{"one-second startup is padded", 1, big.NewInt(104)},
		{"15-second startup is padded", 15, big.NewInt(102)},
		{"30-second blocks retain difficulty", 30, big.NewInt(100)},
		{"180-second lag is padded", 180, big.NewInt(86)},
		{"1000-second interval uses same cap and padding", 1000, big.NewInt(86)},
	} {
		t.Run(test.name, func(t *testing.T) {
			config := mainnetUpgradeTestConfig()
			legacy := testParentHeader()
			legacy.Number = new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight - 1)
			legacy.Time = 1000000
			legacy.Difficulty = big.NewInt(999999)
			activation := testChildHeader(config, legacy)
			activation.Time = legacy.Time + test.solveTime
			activation.Difficulty = big.NewInt(100)
			chain := newTestChain(config, legacy, activation)
			engine := New(Config{PowMode: ModeFake}, nil, false)
			if got := engine.CalcDifficulty(chain, activation.Time+test.solveTime, activation); got.Cmp(test.want) != 0 {
				t.Fatalf("difficulty = %v, want %v", got, test.want)
			}
		})
	}
}

func TestZCUMainnetUpgradeLWMAFullWindow(t *testing.T) {
	config := mainnetUpgradeTestConfig()
	legacy := testParentHeader()
	legacy.Number = new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight - 1)
	legacy.Time = 1000000
	legacy.Difficulty = big.NewInt(600)
	headers := []*types.Header{legacy}
	parent := legacy
	for i := uint64(0); i < zcuMainnetUpgradeLWMAWindow; i++ {
		header := testChildHeader(config, parent)
		header.Time = parent.Time + 30
		header.Difficulty = big.NewInt(100)
		headers = append(headers, header)
		parent = header
	}
	chain := newTestChain(config, headers...)
	engine := New(Config{PowMode: ModeFake}, nil, false)
	if got := engine.CalcDifficulty(chain, parent.Time+30, parent); got.Cmp(big.NewInt(100)) != 0 {
		t.Fatalf("full-window difficulty = %v, want 100", got)
	}
}

func TestZCUMainnetUpgradeCoinbaseDoesNotDependOnLegacyConfig(t *testing.T) {
	config := mainnetUpgradeTestConfig()
	config.Scrypt = &params.ScryptConfig{}
	at := new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight)
	got, ok := config.RequiredCoinbase(at)
	if !ok || got != config.ZCUUpgradeCoinbase {
		t.Fatalf("worker-visible coinbase = %s, %v; want %s, true", got.Hex(), ok, config.ZCUUpgradeCoinbase.Hex())
	}
}

func TestZCUMainnetUpgradeOtherChainIDUnchanged(t *testing.T) {
	config := mainnetUpgradeTestConfig()
	config.ChainID = big.NewInt(90031274)
	config.ZCUUpgradeBlock = nil
	at := new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight)
	if got := ScryptTargetSpacingSecondsAt(config, at); got != 180 {
		t.Fatalf("other chain target = %d, want 180", got)
	}
	if got := blockRewardAt(config, at); got.Cmp(BlockReward) != 0 {
		t.Fatalf("other chain reward = %v, want %v", got, BlockReward)
	}
	got, ok := requiredCoinbase(config, at)
	if !ok || got != config.Scrypt.RequiredCoinbaseAddress {
		t.Fatalf("other chain coinbase = %s, %v; want legacy configured wallet", got.Hex(), ok)
	}
}

func TestZCUMainnetUpgradeLWMAMixedExactVector(t *testing.T) {
	config := mainnetUpgradeTestConfig()
	legacy := testParentHeader()
	legacy.Number = new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight - 1)
	legacy.Time = 1000000
	legacy.Difficulty = big.NewInt(600)
	headers := []*types.Header{legacy}
	parent := legacy
	for _, step := range []struct {
		solveTime  uint64
		difficulty int64
	}{{30, 100}, {45, 200}, {60, 400}} {
		header := testChildHeader(config, parent)
		header.Time = parent.Time + step.solveTime
		header.Difficulty = big.NewInt(step.difficulty)
		headers = append(headers, header)
		parent = header
	}
	chain := newTestChain(config, headers...)
	engine := New(Config{PowMode: ModeFake}, nil, false)
	// Independently calculated using 57 virtual samples at difficulty 100
	// followed by the real 30/45/60-second samples at difficulty 100/200/400.
	if got := engine.CalcDifficulty(chain, parent.Time+30, parent); got.Cmp(big.NewInt(98)) != 0 {
		t.Fatalf("mixed three-sample LWMA difficulty = %v, want padded exact vector 98", got)
	}
}

func TestZCUMainnetUpgradeLWMAFirstWindowEviction(t *testing.T) {
	config := mainnetUpgradeTestConfig()
	legacy := testParentHeader()
	legacy.Number = new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight - 1)
	legacy.Time = 1000000
	legacy.Difficulty = big.NewInt(600)
	headers := []*types.Header{legacy}
	parent := legacy
	for i := uint64(0); i <= zcuMainnetUpgradeLWMAWindow; i++ {
		header := testChildHeader(config, parent)
		header.Time = parent.Time + 30
		header.Difficulty = big.NewInt(100)
		if i == 0 {
			header.Time = parent.Time + 180
			header.Difficulty = big.NewInt(999999)
		}
		headers = append(headers, header)
		parent = header
	}
	chain := newTestChain(config, headers...)
	engine := New(Config{PowMode: ModeFake}, nil, false)
	firstFullParent := headers[zcuMainnetUpgradeLWMAWindow]
	if firstFullParent.Number.Uint64() != 68979 {
		t.Fatalf("first full-window parent = %d, want 68979", firstFullParent.Number.Uint64())
	}
	firstFull := engine.CalcDifficulty(chain, firstFullParent.Time+30, firstFullParent)
	if firstFull.Cmp(big.NewInt(100)) == 0 {
		t.Fatal("activation outlier unexpectedly had no effect at block 68980")
	}
	if parent.Number.Uint64() != 68980 {
		t.Fatalf("eviction parent = %d, want 68980", parent.Number.Uint64())
	}
	if got := engine.CalcDifficulty(chain, parent.Time+30, parent); got.Cmp(big.NewInt(100)) != 0 {
		t.Fatalf("block 68981 difficulty = %v, want 100 after activation sample eviction", got)
	}
}

func TestZCUMainnetUpgradeLWMAOneSecondAndPowLimit(t *testing.T) {
	config := mainnetUpgradeTestConfig()
	legacy := testParentHeader()
	legacy.Number = new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight - 1)
	legacy.Time = 1000000
	activation := testChildHeader(config, legacy)
	activation.Time = legacy.Time + 1000
	activation.Difficulty = big.NewInt(1)
	chain := newTestChain(config, legacy, activation)
	engine := New(Config{PowMode: ModeFake}, nil, false)
	if got := engine.CalcDifficulty(chain, activation.Time+30, activation); got.Cmp(big.NewInt(1)) != 0 {
		t.Fatalf("pow-limit clamp difficulty = %v, want 1", got)
	}
}

func TestZCUMainnetUpgradeFinalizeCreditsExactReward(t *testing.T) {
	for _, test := range []struct {
		height   uint64
		coinbase common.Address
		want     *big.Int
	}{
		{zcuMainnetUpgradeActivationHeight - 1, common.HexToAddress("0xe3Aa1b921b0865E4092EB2CE2672Fcac3990Bdfe"), new(big.Int).Mul(big.NewInt(212), big.NewInt(1e18))},
		{zcuMainnetUpgradeActivationHeight, params.ZCUMainnetUpgradeCoinbaseAddress, new(big.Int).Mul(big.NewInt(3533333333), big.NewInt(1e10))},
	} {
		config := mainnetUpgradeTestConfig()
		parent := testParentHeader()
		parent.Number = new(big.Int).SetUint64(test.height - 1)
		header := testChildHeader(config, parent)
		header.Coinbase = test.coinbase
		chain := newTestChain(config, parent)
		engine := New(Config{PowMode: ModeFake}, nil, false)
		statedb, err := state.New(common.Hash{}, state.NewDatabase(rawdb.NewMemoryDatabase()), nil)
		if err != nil {
			t.Fatal(err)
		}
		engine.Finalize(chain, header, statedb, nil, nil)
		if got := statedb.GetBalance(test.coinbase); got.Cmp(test.want) != 0 {
			t.Fatalf("height %d finalized balance = %v, want %v", test.height, got, test.want)
		}
	}
}

func TestZCUMainnetUpgradeBatchVerificationAcrossActivation(t *testing.T) {
	config := mainnetUpgradeTestConfig()
	parent := testParentHeader()
	parent.Number = new(big.Int).SetUint64(zcuMainnetUpgradeActivationHeight - 1)
	parent.Time = uint64(time.Now().Unix() - 300)
	parent.Difficulty = big.NewInt(600)
	parent.Coinbase = config.Scrypt.RequiredCoinbaseAddress
	production := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)
	activation := testChildHeader(config, parent)
	activation.Time = parent.Time + 30
	if err := engine.Prepare(production, activation); err != nil {
		t.Fatal(err)
	}
	production.addHeader(activation)
	next := testChildHeader(config, activation)
	next.Time = activation.Time + 30
	if err := engine.Prepare(production, next); err != nil {
		t.Fatal(err)
	}
	validation := newTestChain(config, parent)
	abort, results := engine.VerifyHeaders(validation, []*types.Header{activation, next}, []bool{false, false})
	defer close(abort)
	for height := zcuMainnetUpgradeActivationHeight; height <= zcuMainnetUpgradeActivationHeight+1; height++ {
		if err := <-results; err != nil {
			t.Fatalf("batch header %d rejected: %v", height, err)
		}
	}
}
