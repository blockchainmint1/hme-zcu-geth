package miner

import (
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/ethash"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
)

func TestSubmitAuxPoWSealRejectsStaleTaskBeforeSideBlockWrite(t *testing.T) {
	w, _ := newTestWorker(t, params.TestChainConfig, ethash.NewFaker(), rawdb.NewMemoryDatabase(), 0)
	defer w.close()
	head := w.chain.CurrentBlock()
	stale := types.NewBlockWithHeader(&types.Header{
		ParentHash: head.ParentHash(),
		Number:     new(big.Int).Set(head.Number()),
		Difficulty: big.NewInt(1),
	})
	sealHash := common.HexToHash("0x1234")
	w.pendingMu.Lock()
	w.pendingTasks[sealHash] = &task{block: stale, createdAt: time.Now()}
	w.pendingMu.Unlock()
	if err := w.submitAuxPoWSeal(sealHash, []byte("auxpow")); !errors.Is(err, errAuxPoWStaleWork) {
		t.Fatalf("stale submit error = %v, want %v", err, errAuxPoWStaleWork)
	}
}
