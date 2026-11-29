package miner

import (
	"errors"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

var (
	errAuxPoWNoPendingWork = errors.New("miner: no pending auxpow work")
	errAuxPoWUnknownWork   = errors.New("miner: unknown auxpow work")
	errAuxPoWStaleWork     = errors.New("miner: stale auxpow work")
	errAuxPoWEmptyExtra    = errors.New("miner: empty auxpow extra")
	errAuxPoWImportTimeout = errors.New("miner: auxpow import timeout")
)

// AuxPoWPendingWork returns one currently pending sealing task for AuxPoW.
//
// The returned hash is the consensus engine SealHash for the pending task. This
// is the child work hash that an AuxPoW parent coinbase must commit to.
func (miner *Miner) AuxPoWPendingWork() (common.Hash, *types.Header, error) {
	if miner == nil || miner.worker == nil {
		return common.Hash{}, nil, errAuxPoWNoPendingWork
	}
	return miner.worker.auxPoWPendingWork()
}

func (w *worker) auxPoWPendingWork() (common.Hash, *types.Header, error) {
	if w == nil || w.chain == nil {
		return common.Hash{}, nil, errAuxPoWNoPendingWork
	}

	head := w.chain.CurrentBlock()
	if head == nil {
		return common.Hash{}, nil, errAuxPoWNoPendingWork
	}

	wantNumber := head.Number().Uint64() + 1
	wantParent := head.Hash()

	w.pendingMu.RLock()
	defer w.pendingMu.RUnlock()

	for sealHash, task := range w.pendingTasks {
		if task == nil || task.block == nil || task.block.Header() == nil {
			continue
		}

		header := task.block.Header()
		if header.Number == nil {
			continue
		}

		// AuxPoW work must be for the next canonical child only.
		// pendingTasks may contain older miner tasks after an AuxPoW block import;
		// returning those causes Yiimp submits to fail with non-canonical status.
		if header.Number.Uint64() != wantNumber {
			continue
		}
		if header.ParentHash != wantParent {
			continue
		}

		return sealHash, types.CopyHeader(header), nil
	}
	return common.Hash{}, nil, errAuxPoWNoPendingWork
}

// AuxPoWPendingHeader returns a copied header for a specific pending AuxPoW work
// seal hash.
func (miner *Miner) AuxPoWPendingHeader(sealHash common.Hash) (*types.Header, error) {
	if miner == nil || miner.worker == nil {
		return nil, errAuxPoWNoPendingWork
	}
	return miner.worker.auxPoWPendingHeader(sealHash)
}

func (w *worker) auxPoWPendingHeader(sealHash common.Hash) (*types.Header, error) {
	w.pendingMu.RLock()
	task := w.pendingTasks[sealHash]
	w.pendingMu.RUnlock()
	if task == nil || task.block == nil {
		return nil, errAuxPoWUnknownWork
	}
	return types.CopyHeader(task.block.Header()), nil
}

// SubmitAuxPoWSeal injects an AuxPoW-sealed block into the normal miner result
// path. The worker resultLoop will perform the canonical WriteBlockAndSetHead
// flow with the original pending task's receipts and state.
func (miner *Miner) SubmitAuxPoWSeal(sealHash common.Hash, extra []byte) error {
	if miner == nil || miner.worker == nil {
		return errAuxPoWNoPendingWork
	}
	return miner.worker.submitAuxPoWSeal(sealHash, extra)
}

func (w *worker) submitAuxPoWSeal(sealHash common.Hash, extra []byte) error {
	if len(extra) == 0 {
		return errAuxPoWEmptyExtra
	}

	w.pendingMu.RLock()
	task := w.pendingTasks[sealHash]
	w.pendingMu.RUnlock()
	if task == nil || task.block == nil {
		return errAuxPoWUnknownWork
	}

	header := types.CopyHeader(task.block.Header())
	if w.chain != nil {
		head := w.chain.CurrentBlock()
		if head == nil || header.Number == nil || header.Number.Uint64() != head.NumberU64()+1 || header.ParentHash != head.Hash() {
			return errAuxPoWStaleWork
		}
	}
	header.Extra = append([]byte(nil), extra...)

	// resultLoop looks up pending tasks by engine.SealHash(block.Header()).
	// Since AuxPoW extraData changes the submitted block header, register the
	// AuxPoW-sealed header's seal hash as an alias for the original task before
	// handing the block to resultLoop.
	sealedSealHash := w.engine.SealHash(header)
	w.pendingMu.Lock()
	w.pendingTasks[sealedSealHash] = task
	w.pendingMu.Unlock()

	sealed := task.block.WithSeal(header)
	ack := make(chan error, 1)
	w.registerAuxPoWImportAck(sealed.Hash(), ack)
	defer w.unregisterAuxPoWImportAck(sealed.Hash())

	select {
	case w.resultCh <- sealed:
	case <-w.exitCh:
		return errors.New("miner: closed")
	}

	select {
	case err := <-ack:
		return err
	case <-time.After(10 * time.Second):
		return errAuxPoWImportTimeout
	case <-w.exitCh:
		return errors.New("miner: closed")
	}
}

func (w *worker) registerAuxPoWImportAck(hash common.Hash, ack chan error) {
	w.pendingMu.Lock()
	if w.auxPoWImportAcks == nil {
		w.auxPoWImportAcks = make(map[common.Hash]chan error)
	}
	w.auxPoWImportAcks[hash] = ack
	w.pendingMu.Unlock()
}

func (w *worker) unregisterAuxPoWImportAck(hash common.Hash) {
	w.pendingMu.Lock()
	delete(w.auxPoWImportAcks, hash)
	w.pendingMu.Unlock()
}

func (w *worker) notifyAuxPoWImportAck(hash common.Hash, err error) {
	w.pendingMu.RLock()
	ack := w.auxPoWImportAcks[hash]
	w.pendingMu.RUnlock()
	if ack == nil {
		return
	}
	select {
	case ack <- err:
	default:
	}
}
