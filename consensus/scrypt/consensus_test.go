package scrypt

import (
	"encoding/binary"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	"github.com/ethereum/go-ethereum/consensus/misc"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
)

type testChain struct {
	config  *params.ChainConfig
	headers map[common.Hash]*types.Header
}

func newTestChain(config *params.ChainConfig, headers ...*types.Header) *testChain {
	tc := &testChain{
		config:  config,
		headers: make(map[common.Hash]*types.Header),
	}
	for _, header := range headers {
		tc.addHeader(header)
	}
	return tc
}

func (tc *testChain) addHeader(header *types.Header) {
	if header == nil {
		return
	}
	tc.headers[header.Hash()] = header
}

func (tc *testChain) Config() *params.ChainConfig { return tc.config }

func (tc *testChain) CurrentHeader() *types.Header {
	for _, header := range tc.headers {
		return header
	}
	return nil
}

func (tc *testChain) GetHeader(hash common.Hash, number uint64) *types.Header {
	header := tc.headers[hash]
	if header == nil || header.Number.Uint64() != number {
		return nil
	}
	return header
}

func (tc *testChain) GetHeaderByHash(hash common.Hash) *types.Header {
	return tc.headers[hash]
}

func (tc *testChain) GetHeaderByNumber(number uint64) *types.Header {
	for _, header := range tc.headers {
		if header.Number.Uint64() == number {
			return header
		}
	}
	return nil
}

func (tc *testChain) GetTd(hash common.Hash, number uint64) *big.Int {
	return big.NewInt(1)
}

func testConfig() *params.ChainConfig {
	return &params.ChainConfig{
		ChainID:             big.NewInt(31273),
		HomesteadBlock:      big.NewInt(0),
		EIP150Block:         big.NewInt(0),
		EIP155Block:         big.NewInt(0),
		EIP158Block:         big.NewInt(0),
		ByzantiumBlock:      big.NewInt(0),
		ConstantinopleBlock: big.NewInt(0),
		PetersburgBlock:     big.NewInt(0),
		IstanbulBlock:       big.NewInt(0),
		BerlinBlock:         big.NewInt(0),
		LondonBlock:         big.NewInt(0),
		Scrypt:              &params.ScryptConfig{},
	}
}

func testConfigWithRequiredCoinbase(addr common.Address, activation uint64) *params.ChainConfig {
	config := testConfig()
	config.Scrypt = &params.ScryptConfig{
		RequiredCoinbaseAddress:          addr,
		RequiredCoinbaseActivationHeight: new(big.Int).SetUint64(activation),
	}
	return config
}

func testParentHeader() *types.Header {
	return &types.Header{
		Number:     big.NewInt(0),
		Time:       10,
		Difficulty: big.NewInt(1),
		GasLimit:   30000000,
		GasUsed:    0,
		BaseFee:    big.NewInt(params.InitialBaseFee),
	}
}

func testChildHeader(config *params.ChainConfig, parent *types.Header) *types.Header {
	return &types.Header{
		ParentHash: parent.Hash(),
		Number:     new(big.Int).Add(parent.Number, big.NewInt(1)),
		Time:       parent.Time + 1,
		Difficulty: new(big.Int).Set(PlaceholderDifficulty),
		GasLimit:   parent.GasLimit,
		GasUsed:    0,
		BaseFee:    misc.CalcBaseFee(config, parent),
	}
}

func TestVerifyHeaderPhase3dAcceptsValidHeader(t *testing.T) {
	config := testConfig()
	parent := testParentHeader()
	header := testChildHeader(config, parent)
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	if err := engine.VerifyHeader(chain, header, false); err != nil {
		t.Fatalf("valid header rejected: %v", err)
	}
}

func TestVerifyHeaderNoRequiredCoinbaseConfigPreservesOldBehavior(t *testing.T) {
	config := testConfig()
	parent := testParentHeader()
	header := testChildHeader(config, parent)
	header.Coinbase = common.HexToAddress("0x00000000000000000000000000000000000000aa")
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	if err := engine.VerifyHeader(chain, header, false); err != nil {
		t.Fatalf("header rejected without required coinbase config: %v", err)
	}
}

func TestVerifyHeaderRequiredCoinbaseAcceptedAtHeightOne(t *testing.T) {
	required := common.HexToAddress("0xe3Aa1b921b0865E4092EB2CE2672Fcac3990Bdfe")
	config := testConfigWithRequiredCoinbase(required, 1)
	parent := testParentHeader()
	header := testChildHeader(config, parent)
	header.Coinbase = required
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	if err := engine.VerifyHeader(chain, header, false); err != nil {
		t.Fatalf("valid required coinbase rejected: %v", err)
	}
}

func TestVerifyHeaderRequiredCoinbaseRejectsWrongAddressAtHeightOne(t *testing.T) {
	required := common.HexToAddress("0xe3Aa1b921b0865E4092EB2CE2672Fcac3990Bdfe")
	config := testConfigWithRequiredCoinbase(required, 1)
	parent := testParentHeader()
	header := testChildHeader(config, parent)
	header.Coinbase = common.HexToAddress("0x00000000000000000000000000000000000000bb")
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	err := engine.VerifyHeader(chain, header, false)
	if err == nil || !strings.Contains(err.Error(), "wrong coinbase") {
		t.Fatalf("error = %v, want wrong coinbase rejection", err)
	}
}

func TestRequiredCoinbaseInactiveAtGenesisHeightZero(t *testing.T) {
	required := common.HexToAddress("0xe3Aa1b921b0865E4092EB2CE2672Fcac3990Bdfe")
	config := testConfigWithRequiredCoinbase(required, 1)

	if got, ok := requiredCoinbase(config, big.NewInt(0)); ok {
		t.Fatalf("required coinbase active at genesis: %s", got.Hex())
	}
}

func TestPrepareForcesRequiredCoinbaseAtHeightOne(t *testing.T) {
	required := common.HexToAddress("0xe3Aa1b921b0865E4092EB2CE2672Fcac3990Bdfe")
	config := testConfigWithRequiredCoinbase(required, 1)
	parent := testParentHeader()
	header := testChildHeader(config, parent)
	header.Coinbase = common.HexToAddress("0x00000000000000000000000000000000000000dd")
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	if err := engine.Prepare(chain, header); err != nil {
		t.Fatalf("Prepare error = %v", err)
	}
	if header.Coinbase != required {
		t.Fatalf("coinbase = %s, want %s", header.Coinbase.Hex(), required.Hex())
	}
}

func TestVerifyHeaderPhase3dRejectsUnknownAncestor(t *testing.T) {
	config := testConfig()
	parent := testParentHeader()
	header := testChildHeader(config, parent)
	chain := newTestChain(config)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	if err := engine.VerifyHeader(chain, header, false); err != consensus.ErrUnknownAncestor {
		t.Fatalf("error = %v, want %v", err, consensus.ErrUnknownAncestor)
	}
}

func TestVerifyHeaderPhase3dRejectsInvalidNumber(t *testing.T) {
	config := testConfig()
	parent := testParentHeader()
	header := testChildHeader(config, parent)
	header.Number = big.NewInt(2)
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	if err := engine.verifyHeader(chain, header, parent, false, false, time.Now().Unix()); err != consensus.ErrInvalidNumber {
		t.Fatalf("error = %v, want %v", err, consensus.ErrInvalidNumber)
	}
}

func TestVerifyHeaderPhase3dRejectsOldTimestamp(t *testing.T) {
	config := testConfig()
	parent := testParentHeader()
	header := testChildHeader(config, parent)
	header.Time = parent.Time
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	if err := engine.VerifyHeader(chain, header, false); err != errOlderBlockTime {
		t.Fatalf("error = %v, want %v", err, errOlderBlockTime)
	}
}

func TestVerifyHeaderPhase3dRejectsFutureTimestamp(t *testing.T) {
	config := testConfig()
	parent := testParentHeader()
	header := testChildHeader(config, parent)
	header.Time = uint64(time.Now().Unix() + allowedFutureBlockTimeSeconds + 60)
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	if err := engine.VerifyHeader(chain, header, false); err != consensus.ErrFutureBlock {
		t.Fatalf("error = %v, want %v", err, consensus.ErrFutureBlock)
	}
}

func TestVerifyHeaderPhase3dRejectsInvalidGasUsed(t *testing.T) {
	config := testConfig()
	parent := testParentHeader()
	header := testChildHeader(config, parent)
	header.GasUsed = header.GasLimit + 1
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	err := engine.VerifyHeader(chain, header, false)
	if err == nil || !strings.Contains(err.Error(), "invalid gasUsed") {
		t.Fatalf("error = %v, want invalid gasUsed", err)
	}
}

func TestVerifyHeaderPhase3dRejectsInvalidDifficulty(t *testing.T) {
	config := testConfig()
	parent := testParentHeader()
	header := testChildHeader(config, parent)
	header.Difficulty = big.NewInt(2)
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	err := engine.VerifyHeader(chain, header, false)
	if err == nil || !strings.Contains(err.Error(), "invalid difficulty") {
		t.Fatalf("error = %v, want invalid difficulty", err)
	}
}

func TestCalcDifficultyPhase3eKeepsParentDifficultyBetweenRetargets(t *testing.T) {
	config := testConfig()
	parent := testParentHeader()
	parent.Number = big.NewInt(1)
	parent.Difficulty = big.NewInt(777)
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	got := engine.CalcDifficulty(chain, parent.Time+scryptTargetSpacingSeconds, parent)
	if got.Cmp(parent.Difficulty) != 0 {
		t.Fatalf("difficulty = %v, want parent difficulty %v", got, parent.Difficulty)
	}
}

func TestCalcDifficultyPhase3eUsesIskanderInterval(t *testing.T) {
	if scryptTargetSpacingSeconds != 180 {
		t.Fatalf("target spacing = %d, want 180", scryptTargetSpacingSeconds)
	}
	if scryptTargetTimespanSeconds != 7200 {
		t.Fatalf("target timespan = %d, want 7200", scryptTargetTimespanSeconds)
	}
	if scryptDifficultyAdjustmentInterval != 40 {
		t.Fatalf("adjustment interval = %d, want 40", scryptDifficultyAdjustmentInterval)
	}
}

func TestCalcDifficultyPhase3eRetargetsAtFortyBlocks(t *testing.T) {
	config := testConfig()
	headers := make([]*types.Header, 40)
	headers[0] = testParentHeader()
	headers[0].Number = big.NewInt(0)
	headers[0].Time = 1
	headers[0].Difficulty = targetToDifficulty(scryptPowLimitTarget)

	for i := 1; i < len(headers); i++ {
		headers[i] = &types.Header{
			ParentHash: headers[i-1].Hash(),
			Number:     big.NewInt(int64(i)),
			Time:       headers[i-1].Time + scryptTargetSpacingSeconds,
			Difficulty: new(big.Int).Set(headers[0].Difficulty),
			GasLimit:   headers[0].GasLimit,
			GasUsed:    0,
			BaseFee:    big.NewInt(params.InitialBaseFee),
		}
	}
	chain := newTestChain(config, headers...)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	got := engine.CalcDifficulty(chain, headers[39].Time+scryptTargetSpacingSeconds, headers[39])
	want := calculateNextScryptDifficultyAt(headers[39].Difficulty, headers[39].Time, headers[1].Time, 40)
	if got.Cmp(want) != 0 {
		t.Fatalf("difficulty = %v, want Iskander-style retarget difficulty %v", got, want)
	}
	if got.Cmp(headers[39].Difficulty) <= 0 {
		t.Fatalf("difficulty = %v, want harder than parent difficulty %v because 39 intervals are below 7200s target", got, headers[39].Difficulty)
	}
}

func TestZCUScryptDifficultyScaleStartsBlockOneAtDifficultyOne(t *testing.T) {
	config := testConfig()
	parent := testParentHeader()
	parent.Number = big.NewInt(0)
	parent.Difficulty = big.NewInt(4366483890501)
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	got := engine.CalcDifficulty(chain, parent.Time+scryptTargetSpacingSeconds, parent)
	if got.Cmp(PlaceholderDifficulty) != 0 {
		t.Fatalf("block 1 difficulty = %v, want reset difficulty %v", got, PlaceholderDifficulty)
	}
}

func TestZCUFirstPostResetRetargetUsesPostResetBlocksOnly(t *testing.T) {
	config := testConfig()
	headers := make([]*types.Header, 40)
	headers[0] = testParentHeader()
	headers[0].Number = big.NewInt(0)
	headers[0].Time = 0
	headers[0].Difficulty = big.NewInt(999999)

	for i := 1; i < len(headers); i++ {
		headers[i] = &types.Header{
			ParentHash: headers[i-1].Hash(),
			Number:     big.NewInt(int64(i)),
			Time:       headers[i-1].Time + 22,
			Difficulty: big.NewInt(1),
			GasLimit:   headers[0].GasLimit,
			GasUsed:    0,
			BaseFee:    big.NewInt(params.InitialBaseFee),
		}
	}
	chain := newTestChain(config, headers...)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	got := engine.CalcDifficulty(chain, headers[39].Time+scryptTargetSpacingSeconds, headers[39])
	if got.Cmp(big.NewInt(4)) != 0 {
		t.Fatalf("block 40 difficulty = %v, want 4 from 4x clamp over fast post-reset window", got)
	}

	want := calculateNextScryptDifficultyAt(headers[39].Difficulty, headers[39].Time, headers[1].Time, 40)
	if got.Cmp(want) != 0 {
		t.Fatalf("block 40 difficulty = %v, want post-reset retarget difficulty %v", got, want)
	}
}

func TestZCUBlockFortyOneInheritsRetargetDifficulty(t *testing.T) {
	config := testConfig()
	parent := testParentHeader()
	parent.Number = big.NewInt(40)
	parent.Difficulty = big.NewInt(4)
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	got := engine.CalcDifficulty(chain, parent.Time+scryptTargetSpacingSeconds, parent)
	if got.Cmp(parent.Difficulty) != 0 {
		t.Fatalf("block 41 difficulty = %v, want inherited parent difficulty %v", got, parent.Difficulty)
	}
}

func TestVerifyHeadersBatchRetargetWindowUsesInFlightAncestors(t *testing.T) {
	config := testConfig()
	engine := New(Config{PowMode: ModeFake}, nil, false)

	productionChain := newTestChain(config)
	genesis := testParentHeader()
	genesis.Number = big.NewInt(0)
	genesis.Time = 0
	genesis.Difficulty = big.NewInt(999999)
	productionChain.addHeader(genesis)

	headers := make([]*types.Header, 41)
	parent := genesis
	for i := range headers {
		header := &types.Header{
			ParentHash: parent.Hash(),
			Number:     new(big.Int).Add(parent.Number, big.NewInt(1)),
			Time:       parent.Time + 22,
			GasLimit:   parent.GasLimit,
			GasUsed:    0,
			BaseFee:    misc.CalcBaseFee(config, parent),
		}
		if err := engine.Prepare(productionChain, header); err != nil {
			t.Fatalf("prepare header %d failed: %v", i+1, err)
		}
		headers[i] = header
		productionChain.addHeader(header)
		parent = header
	}
	if got := headers[39].Difficulty; got.Cmp(big.NewInt(4)) != 0 {
		t.Fatalf("produced block 40 difficulty = %v, want 4", got)
	}
	if got := headers[40].Difficulty; got.Cmp(big.NewInt(4)) != 0 {
		t.Fatalf("produced block 41 difficulty = %v, want 4", got)
	}

	validationChain := newTestChain(config, genesis)
	seals := make([]bool, len(headers))
	abort, results := engine.VerifyHeaders(validationChain, headers, seals)
	defer close(abort)

	for i := range headers {
		if err := <-results; err != nil {
			t.Fatalf("verify header %d failed: %v", i+1, err)
		}
	}
}

func TestZCUScryptDifficultyScaleHasNoArtificialMinimumFloor(t *testing.T) {
	if got := targetToDifficultyAt(new(big.Int).Set(scryptPowLimitTarget), zcuScryptDifficultyScaleForkBlock); got.Cmp(PlaceholderDifficulty) != 0 {
		t.Fatalf("pow-limit difficulty = %v, want placeholder difficulty %v with no artificial floor", got, PlaceholderDifficulty)
	}

	if got := targetToDifficultyAt(difficultyToTargetAt(big.NewInt(4), zcuScryptDifficultyScaleForkBlock), zcuScryptDifficultyScaleForkBlock); got.Cmp(big.NewInt(4)) != 0 {
		t.Fatalf("difficulty round-trip = %v, want 4 with no artificial floor or extra clamp", got)
	}
}

func TestCalcDifficultyPhase3eClampsSlowRetargetToPowLimit(t *testing.T) {
	parentDifficulty := targetToDifficulty(scryptPowLimitTarget)
	got := calculateNextScryptDifficulty(parentDifficulty, scryptTargetTimespanSeconds*10, 0)
	want := targetToDifficulty(scryptPowLimitTarget)
	if got.Cmp(want) != 0 {
		t.Fatalf("difficulty = %v, want pow-limit difficulty %v", got, want)
	}
}

func TestCalcDifficultyPhase3eFastBlocksIncreaseDifficulty(t *testing.T) {
	parentDifficulty := targetToDifficulty(scryptPowLimitTarget)
	got := calculateNextScryptDifficulty(parentDifficulty, scryptTargetTimespanSeconds/4, 0)
	if got.Cmp(parentDifficulty) <= 0 {
		t.Fatalf("difficulty = %v, want greater than parent difficulty %v", got, parentDifficulty)
	}
}

func TestVerifyHeaderPhase4AllowsAuxPoWExtraDataAboveEthereumLimit(t *testing.T) {
	config := testConfig()
	parent := testParentHeader()
	header := testChildHeader(config, parent)
	header.Extra = make([]byte, params.MaximumExtraDataSize+1)
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	if err := engine.verifyHeader(chain, header, parent, false, false, time.Now().Unix()); err != nil {
		t.Fatalf("error = %v, want nil for Scrypt AuxPoW-sized extraData", err)
	}
}

func TestVerifyHeaderPhase4RejectsOversizedAuxPoWExtraData(t *testing.T) {
	config := testConfig()
	parent := testParentHeader()
	header := testChildHeader(config, parent)
	header.Extra = make([]byte, maxAuxPoWExtraDataSize+1)
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	if err := engine.verifyHeader(chain, header, parent, false, false, time.Now().Unix()); err == nil {
		t.Fatalf("error = nil, want oversized extraData rejection")
	}
}

func TestVerifySealPhase4hAcceptsValidAuxPoWProof(t *testing.T) {
	engine := New(Config{PowMode: ModeNormal}, nil, false)
	header := testParentHeader()
	// This fixture is generated against the pre-fork ETH-scale proof target.
	// With fork block 1, block 0 is the only pre-fork block.
	header.Number = big.NewInt(0)
	header.Difficulty = big.NewInt(1)

	childHash := engine.auxPowChildSealHash(header)
	header.Extra = makeFullTestAuxPoWPayload(t, childHash, header.Difficulty)

	if err := engine.verifySeal(header); err != nil {
		t.Fatalf("verifySeal error = %v, want nil for valid AuxPoW proof", err)
	}
}

func TestVerifySealPhase4hRejectsInvalidAuxPoWProof(t *testing.T) {
	engine := New(Config{PowMode: ModeNormal}, nil, false)
	header := testParentHeader()
	header.Number = big.NewInt(1)
	header.Difficulty = big.NewInt(1)

	childHash := bitcoinHash256([]byte("wrong child"))
	header.Extra = makeFullTestAuxPoWPayload(t, childHash, header.Difficulty)

	if err := engine.verifySeal(header); err == nil {
		t.Fatalf("verifySeal error = nil, want invalid AuxPoW proof rejection")
	}
}

func TestVerifySealPhase4hKeepsSoloScryptPath(t *testing.T) {
	engine := New(Config{PowMode: ModeNormal}, nil, false)
	header := testParentHeader()
	header.Number = big.NewInt(0)
	header.Difficulty = big.NewInt(1)
	header.Extra = []byte("plain non-auxpow extra")

	sealHash := engine.SealHash(header).Bytes()
	input := make([]byte, len(sealHash)+8)
	copy(input, sealHash)

	for nonce := uint64(0); nonce < 1000000; nonce++ {
		binary.LittleEndian.PutUint64(input[len(sealHash):], nonce)
		result, err := scryptHash(input)
		if err != nil {
			t.Fatalf("scryptHash error = %v", err)
		}
		target := proofTargetAt(header.Difficulty, header.Number.Uint64())
		if new(big.Int).SetBytes(result).Cmp(target) <= 0 {
			header.Nonce = types.EncodeNonce(nonce)
			if err := engine.verifySeal(header); err != nil {
				t.Fatalf("verifySeal solo path error = %v, want nil", err)
			}
			return
		}
	}

	t.Fatalf("failed to find solo nonce for test")
}

func TestZCUScryptDifficultyScaleForkUsesPowLimitTarget(t *testing.T) {
	diff := big.NewInt(1)

	preForkProof := proofTargetAt(diff, zcuScryptDifficultyScaleForkBlock-1)
	postForkProof := proofTargetAt(diff, zcuScryptDifficultyScaleForkBlock)

	if preForkProof.Cmp(two256) != 0 {
		t.Fatalf("pre-fork proof target = %064x, want old 2^256 target %064x", preForkProof, two256)
	}
	if postForkProof.Cmp(scryptPowLimitTarget) != 0 {
		t.Fatalf("post-fork proof target = %064x, want pow limit %064x", postForkProof, scryptPowLimitTarget)
	}

	diff100 := big.NewInt(100)
	got := proofTargetAt(diff100, zcuScryptDifficultyScaleForkBlock)
	want := new(big.Int).Div(new(big.Int).Set(scryptPowLimitTarget), diff100)
	if got.Cmp(want) != 0 {
		t.Fatalf("post-fork difficulty=100 proof target = %064x, want powlimit/100 %064x", got, want)
	}
}

func TestZCUScryptDifficultyScaleForkResetsDifficulty(t *testing.T) {
	config := testConfig()
	parent := testParentHeader()
	parent.Number = new(big.Int).SetUint64(zcuScryptDifficultyScaleForkBlock - 1)
	parent.Difficulty = big.NewInt(4366483890501)
	chain := newTestChain(config, parent)
	engine := New(Config{PowMode: ModeFake}, nil, false)

	got := engine.CalcDifficulty(chain, parent.Time+scryptTargetSpacingSeconds, parent)
	if got.Cmp(PlaceholderDifficulty) != 0 {
		t.Fatalf("fork difficulty = %v, want reset to %v", got, PlaceholderDifficulty)
	}
}
