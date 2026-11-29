package eth

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math/big"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	zcuscrypt "github.com/ethereum/go-ethereum/consensus/scrypt"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/eth/downloader"
	"github.com/ethereum/go-ethereum/eth/ethconfig"
	"github.com/ethereum/go-ethereum/node"
	"github.com/ethereum/go-ethereum/p2p"
	"github.com/ethereum/go-ethereum/params"
	xscrypt "golang.org/x/crypto/scrypt"
)

// This opt-in CPU rehearsal mines real Scrypt parent proofs and exercises the
// production CreateAuxBlock -> SubmitAuxBlock -> worker import-ack path. It uses
// a temporary private chain and no public peer, production file or credential.
func TestZCUUpgradePrivateImportRehearsal(t *testing.T) {
	if os.Getenv("ZCU_PRIVATE_REHEARSAL") != "1" {
		t.Skip("opt-in real Scrypt proof rehearsal; set ZCU_PRIVATE_REHEARSAL=1")
	}
	cfg := *params.AllEthashProtocolChanges
	cfg.ChainID = big.NewInt(31273)
	cfg.Ethash = nil
	cfg.Scrypt = &params.ScryptConfig{
		RequiredCoinbaseAddress: common.HexToAddress("0xe3Aa1b921b0865E4092EB2CE2672Fcac3990Bdfe"), RequiredCoinbaseActivationHeight: big.NewInt(1),
	}
	cfg.ZCUUpgradeBlock = big.NewInt(2)
	cfg.ZCUUpgradeCoinbase = common.HexToAddress("0x0000000000000000000000000000000000001234")
	cfg.ZCUUpgradeReward = new(big.Int).Mul(big.NewInt(7), big.NewInt(1e18))
	cfg.ZCUUpgradeTargetSpacing = new(uint64)
	*cfg.ZCUUpgradeTargetSpacing = 30
	genesis := &core.Genesis{Config: &cfg, Timestamp: uint64(time.Now().Unix() - 3600), Difficulty: big.NewInt(1), GasLimit: 30000000, Alloc: core.GenesisAlloc{}}
	stack, err := node.New(&node.Config{Name: "zcu-private-rehearsal", DataDir: t.TempDir(), P2P: p2p.Config{ListenAddr: "127.0.0.1:0", MaxPeers: 0, NoDiscovery: true, NoDial: true}})
	if err != nil {
		t.Fatal(err)
	}
	defer stack.Close()
	serviceCfg := ethconfig.Defaults
	serviceCfg.Genesis = genesis
	serviceCfg.NetworkId = 31273
	serviceCfg.SyncMode = downloader.FullSync
	serviceCfg.EthDiscoveryURLs = nil
	serviceCfg.SnapDiscoveryURLs = nil
	serviceCfg.TxPool.Journal = ""
	serviceCfg.Miner.Recommit = time.Hour
	serviceCfg.DatabaseCache = 16
	serviceCfg.TrieCleanCache = 16
	serviceCfg.TrieDirtyCache = 16
	serviceCfg.SnapshotCache = 0
	service, err := New(stack, &serviceCfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := stack.Start(); err != nil {
		t.Fatal(err)
	}
	api := NewScryptAuxPoWAPI(service)
	service.Miner().Start(cfg.Scrypt.RequiredCoinbaseAddress)

	// A second independent chain imports the submitted blocks through InsertChain
	// with real consensus verification, not the miner's trusted-state write path.
	observerDB := rawdb.NewMemoryDatabase()
	defer observerDB.Close()
	genesis.MustCommit(observerDB)
	observer, err := core.NewBlockChain(observerDB, &core.CacheConfig{TrieDirtyDisabled: true}, &cfg, zcuscrypt.New(zcuscrypt.Config{}, nil, false), vm.Config{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer observer.Stop()
	for height := uint64(1); height <= 3; height++ {
		deadline := time.Now().Add(20 * time.Second)
		var work *ScryptAuxBlockResult
		for time.Now().Before(deadline) {
			work, err = api.CreateAuxBlock(cfg.Scrypt.RequiredCoinbaseAddress.Hex())
			if err == nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if err != nil || work == nil {
			t.Fatalf("height %d no work: %v", height, err)
		}
		child := common.HexToHash("0x" + work.Hash)
		api.auxMu.Lock()
		seal := api.auxWorks[child]
		api.auxMu.Unlock()
		header, err := service.Miner().AuxPoWPendingHeader(seal)
		if err != nil {
			t.Fatal(err)
		}
		if header.Number.Uint64() != height {
			t.Fatalf("work height %d, want %d", header.Number.Uint64(), height)
		}
		wantWallet := cfg.Scrypt.RequiredCoinbaseAddress
		wantSpacing, wantInterval := uint64(180), uint64(40)
		if height >= 2 {
			wantWallet = cfg.ZCUUpgradeCoinbase
			wantSpacing = 30
			wantInterval = 1
		}
		if header.Coinbase != wantWallet || work.TargetSpacing != wantSpacing || work.RetargetInterval != wantInterval || work.ChainID != 31273 {
			t.Fatalf("height %d wrong work metadata: %+v coinbase=%s", height, work, header.Coinbase)
		}
		if ok, err := api.SubmitAuxBlock(work.Hash, "not-hex"); ok || err == nil {
			t.Fatal("invalid proof accepted")
		}
		proof := mineZCURehearsalYiimpProof(t, child, header)
		if ok, err := api.SubmitAuxBlock(work.Hash, proof); err != nil || !ok {
			t.Fatalf("height %d pool submit: ok=%v err=%v", height, ok, err)
		}
		if ok, err := api.SubmitAuxBlock(work.Hash, proof); err != nil || !ok {
			t.Fatalf("height %d exact duplicate must be idempotent: ok=%v err=%v", height, ok, err)
		}
		imported := service.BlockChain().CurrentBlock()
		if imported.NumberU64() != height || imported.Coinbase() != wantWallet {
			t.Fatalf("height %d canonical readback mismatch", height)
		}
		if _, err := observer.InsertChain([]*types.Block{imported}); err != nil {
			t.Fatalf("observer import height %d: %v", height, err)
		}
		if observer.CurrentBlock().Hash() != imported.Hash() {
			t.Fatal("two-node tip mismatch")
		}
		st, err := observer.State()
		if err != nil {
			t.Fatal(err)
		}
		if height == 1 {
			want := new(big.Int).Mul(big.NewInt(212), big.NewInt(1e18))
			if st.GetBalance(wantWallet).Cmp(want) != 0 {
				t.Fatalf("legacy reward balance=%v", st.GetBalance(wantWallet))
			}
		}
		if height >= 2 {
			want := new(big.Int).Mul(new(big.Int).Set(cfg.ZCUUpgradeReward), new(big.Int).SetUint64(height-1))
			if st.GetBalance(wantWallet).Cmp(want) != 0 {
				t.Fatalf("new reward balance=%v want %v", st.GetBalance(wantWallet), want)
			}
		}
		t.Logf("REAL IMPORT height=%d spacing=%d difficulty=%s wallet=%s hash=%s observer matched", height, work.TargetSpacing, work.Difficulty, wantWallet, imported.Hash())
	}
}

func mineZCURehearsalYiimpProof(t *testing.T, child common.Hash, header *types.Header) string {
	t.Helper()
	// One parent coinbase transaction, no merkle siblings, one ZCU commitment.
	script := append([]byte("ZCUAUXCOMMIT"), child.Bytes()...)
	coinbase := []byte{1, 0, 0, 0, 1}
	coinbase = append(coinbase, make([]byte, 32)...)
	coinbase = append(coinbase, 255, 255, 255, 255, byte(len(script)))
	coinbase = append(coinbase, script...)
	coinbase = append(coinbase, 255, 255, 255, 255, 1)
	coinbase = append(coinbase, make([]byte, 8)...)
	coinbase = append(coinbase, 1, 81, 0, 0, 0, 0)
	first := sha256.Sum256(coinbase)
	root := sha256.Sum256(first[:])
	base := make([]byte, 80)
	binary.LittleEndian.PutUint32(base, 1)
	copy(base[36:68], root[:])
	binary.LittleEndian.PutUint32(base[68:72], uint32(header.Time))
	target := zcuscrypt.DifficultyToTargetAt(header.Difficulty, header.Number.Uint64())
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Minute)
	defer cancel()
	found := make(chan []byte, 1)
	var wg sync.WaitGroup
	for worker := uint32(0); worker < 4; worker++ {
		wg.Add(1)
		go func(start uint32) {
			defer wg.Done()
			parent := append([]byte(nil), base...)
			for nonce := start; nonce < 50000000; nonce += 4 {
				if nonce%4096 < 4 {
					select {
					case <-ctx.Done():
						return
					default:
					}
				}
				binary.LittleEndian.PutUint32(parent[76:], nonce)
				hash, err := xscrypt.Key(parent, parent, 1024, 1, 1, 32)
				if err != nil {
					cancel()
					return
				}
				for i, j := 0, len(hash)-1; i < j; i, j = i+1, j-1 {
					hash[i], hash[j] = hash[j], hash[i]
				}
				if new(big.Int).SetBytes(hash).Cmp(target) <= 0 {
					select {
					case found <- append([]byte(nil), parent...):
					default:
					}
					cancel()
					return
				}
			}
		}(worker)
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	<-done
	var parent []byte
	select {
	case parent = <-found:
	default:
		t.Fatal("no real Scrypt proof within CPU budget")
	}
	p1 := sha256.Sum256(parent)
	p2 := sha256.Sum256(p1[:])
	raw := append(append([]byte(nil), coinbase...), p2[:]...)
	raw = append(raw, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) // branch lengths and indexes, both zero
	raw = append(raw, parent...)
	return hex.EncodeToString(raw)
}
