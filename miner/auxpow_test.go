package miner

import (
	"bytes"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/ethash"
	zcuscrypt "github.com/ethereum/go-ethereum/consensus/scrypt"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
)

func TestAuxPoWPendingWorkReturnsPendingTask(t *testing.T) {
	w, _ := newTestWorker(t, params.TestChainConfig, ethash.NewFaker(), rawdb.NewMemoryDatabase(), 0)
	if w.pendingTasks == nil {
		w.pendingTasks = make(map[common.Hash]*task)
	}

	head := w.chain.CurrentBlock()
	header := &types.Header{
		ParentHash: head.Hash(),
		Number:     new(big.Int).SetUint64(head.NumberU64() + 1),
		Difficulty: big.NewInt(1),
	}
	block := types.NewBlockWithHeader(header)
	sealHash := common.HexToHash("0x1234")

	w.pendingTasks[sealHash] = &task{
		block:     block,
		createdAt: time.Now(),
	}

	gotHash, gotHeader, err := w.auxPoWPendingWork()
	if err != nil {
		t.Fatalf("auxPoWPendingWork error = %v, want nil", err)
	}
	if gotHash != sealHash {
		t.Fatalf("seal hash = %v, want %v", gotHash, sealHash)
	}
	if gotHeader == nil {
		t.Fatalf("header = nil, want header")
	}
	if gotHeader == header {
		t.Fatalf("header was not copied")
	}
	if gotHeader.Number.Cmp(header.Number) != 0 {
		t.Fatalf("header number = %v, want %v", gotHeader.Number, header.Number)
	}
}

func TestAuxPoWPendingWorkRejectsEmpty(t *testing.T) {
	w := &worker{
		pendingTasks: make(map[common.Hash]*task),
	}

	if _, _, err := w.auxPoWPendingWork(); !errors.Is(err, errAuxPoWNoPendingWork) {
		t.Fatalf("error = %v, want %v", err, errAuxPoWNoPendingWork)
	}
}

func TestSubmitAuxPoWSealInjectsResult(t *testing.T) {
	w := &worker{
		engine:       ethash.NewFaker(),
		pendingTasks: make(map[common.Hash]*task),
		resultCh:     make(chan *types.Block, 1),
		exitCh:       make(chan struct{}),
	}

	header := &types.Header{
		Number:     big.NewInt(1),
		Difficulty: big.NewInt(1),
	}
	block := types.NewBlockWithHeader(header)
	sealHash := common.HexToHash("0xabcd")
	extra := []byte("zcu auxpow extra")

	w.pendingTasks[sealHash] = &task{
		block:     block,
		createdAt: time.Now(),
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- w.submitAuxPoWSeal(sealHash, extra)
	}()

	var sealed *types.Block
	select {
	case sealed = <-w.resultCh:
		if sealed == nil {
			t.Fatalf("sealed block = nil")
		}
		if !bytes.Equal(sealed.Header().Extra, extra) {
			t.Fatalf("sealed extra = %x, want %x", sealed.Header().Extra, extra)
		}
		if len(block.Header().Extra) != 0 {
			t.Fatalf("original block header mutated")
		}
	case <-time.After(time.Second):
		t.Fatalf("no sealed block injected into resultCh")
	}

	w.notifyAuxPoWImportAck(sealed.Hash(), nil)

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("submitAuxPoWSeal error = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatalf("submitAuxPoWSeal did not receive import ack")
	}
}

func TestSubmitAuxPoWSealRejectsUnknownWork(t *testing.T) {
	w := &worker{
		pendingTasks: make(map[common.Hash]*task),
		resultCh:     make(chan *types.Block, 1),
		exitCh:       make(chan struct{}),
	}

	err := w.submitAuxPoWSeal(common.HexToHash("0x01"), []byte("extra"))
	if !errors.Is(err, errAuxPoWUnknownWork) {
		t.Fatalf("error = %v, want %v", err, errAuxPoWUnknownWork)
	}
}

func TestSubmitAuxPoWSealRejectsEmptyExtra(t *testing.T) {
	w := &worker{
		pendingTasks: make(map[common.Hash]*task),
		resultCh:     make(chan *types.Block, 1),
		exitCh:       make(chan struct{}),
	}

	err := w.submitAuxPoWSeal(common.HexToHash("0x01"), nil)
	if !errors.Is(err, errAuxPoWEmptyExtra) {
		t.Fatalf("error = %v, want %v", err, errAuxPoWEmptyExtra)
	}
}

func TestSubmitAuxPoWSealRegistersSealedSealHashAlias(t *testing.T) {
	w := &worker{
		engine:       ethash.NewFaker(),
		pendingTasks: make(map[common.Hash]*task),
		resultCh:     make(chan *types.Block, 1),
		exitCh:       make(chan struct{}),
	}

	header := &types.Header{
		Number:     big.NewInt(1),
		Difficulty: big.NewInt(1),
	}
	block := types.NewBlockWithHeader(header)
	originalSealHash := w.engine.SealHash(block.Header())
	extra := []byte("zcu auxpow extra")

	w.pendingTasks[originalSealHash] = &task{
		block:     block,
		createdAt: time.Now(),
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- w.submitAuxPoWSeal(originalSealHash, extra)
	}()

	var sealed *types.Block
	select {
	case sealed = <-w.resultCh:
	case <-time.After(time.Second):
		t.Fatalf("no sealed block injected into resultCh")
	}

	sealedSealHash := w.engine.SealHash(sealed.Header())

	w.pendingMu.RLock()
	_, exists := w.pendingTasks[sealedSealHash]
	w.pendingMu.RUnlock()
	if !exists {
		t.Fatalf("sealed seal hash alias was not registered")
	}

	w.notifyAuxPoWImportAck(sealed.Hash(), nil)

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("submitAuxPoWSeal error = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatalf("submitAuxPoWSeal did not receive import ack")
	}
}

func TestAuxPoWPendingHeaderReturnsSpecificPendingTask(t *testing.T) {
	w := &worker{
		pendingTasks: make(map[common.Hash]*task),
	}

	header := &types.Header{
		Number:     big.NewInt(7),
		Difficulty: big.NewInt(1),
	}
	block := types.NewBlockWithHeader(header)
	sealHash := common.HexToHash("0x7777")

	w.pendingTasks[sealHash] = &task{
		block:     block,
		createdAt: time.Now(),
	}

	got, err := w.auxPoWPendingHeader(sealHash)
	if err != nil {
		t.Fatalf("auxPoWPendingHeader error = %v, want nil", err)
	}
	if got == nil {
		t.Fatalf("header = nil, want header")
	}
	if got == header {
		t.Fatalf("header was not copied")
	}
	if got.Number.Cmp(header.Number) != 0 {
		t.Fatalf("header number = %v, want %v", got.Number, header.Number)
	}
}

func TestAuxPoWPendingWorkUsesRequiredCoinbaseFromPreparedScryptHeader(t *testing.T) {
	required := common.HexToAddress("0xe3Aa1b921b0865E4092EB2CE2672Fcac3990Bdfe")
	config := &params.ChainConfig{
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
		Scrypt: &params.ScryptConfig{
			RequiredCoinbaseAddress:          required,
			RequiredCoinbaseActivationHeight: big.NewInt(1),
		},
	}
	engine := zcuscrypt.New(zcuscrypt.Config{PowMode: zcuscrypt.ModeFake}, nil, false)
	w, _ := newTestWorker(t, config, engine, rawdb.NewMemoryDatabase(), 0)
	defer w.close()

	w.setEtherbase(common.HexToAddress("0x000000000000000000000000000000000000dead"))

	work, err := w.prepareWork(&generateParams{
		timestamp: uint64(time.Now().Unix()),
		coinbase:  common.HexToAddress("0x000000000000000000000000000000000000beef"),
	})
	if err != nil {
		t.Fatalf("prepareWork error = %v", err)
	}
	block, err := w.engine.FinalizeAndAssemble(w.chain, work.header, work.state, work.txs, work.unclelist(), work.receipts)
	if err != nil {
		t.Fatalf("FinalizeAndAssemble error = %v", err)
	}
	sealHash := w.engine.SealHash(block.Header())

	w.pendingMu.Lock()
	if w.pendingTasks == nil {
		w.pendingTasks = make(map[common.Hash]*task)
	}
	w.pendingTasks[sealHash] = &task{block: block, createdAt: time.Now()}
	w.pendingMu.Unlock()

	_, header, err := w.auxPoWPendingWork()
	if err != nil {
		t.Fatalf("auxPoWPendingWork error = %v", err)
	}
	if header.Coinbase != required {
		t.Fatalf("coinbase = %s, want %s", header.Coinbase.Hex(), required.Hex())
	}
}

func TestAuxPoWPendingHeaderRejectsUnknownWork(t *testing.T) {
	w := &worker{
		pendingTasks: make(map[common.Hash]*task),
	}

	_, err := w.auxPoWPendingHeader(common.HexToHash("0x8888"))
	if !errors.Is(err, errAuxPoWUnknownWork) {
		t.Fatalf("error = %v, want %v", err, errAuxPoWUnknownWork)
	}
}
