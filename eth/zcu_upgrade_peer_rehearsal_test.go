package eth

import (
	"errors"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/eth/downloader"
	"github.com/ethereum/go-ethereum/eth/ethconfig"
	"github.com/ethereum/go-ethereum/log"
	"github.com/ethereum/go-ethereum/node"
	"github.com/ethereum/go-ethereum/p2p"
	"github.com/ethereum/go-ethereum/params"
)

// TestZCUUpgradeOpenPeerSyncRehearsal proves the open-public peering decision
// end to end: two independent nodes, each with its own data directory and real
// TCP listener, connect and synchronize over the wire with no authentication
// certificate configured on either side. It then mines across the scheduled
// activation and requires the follower to reproduce the wallet and reward
// switch through the production downloader, not an in-process InsertChain
// shortcut.
//
// Opt-in only: set ZCU_PEER_REHEARSAL=1. No production node, pool, file or
// credential is touched.
func TestZCUUpgradeOpenPeerSyncRehearsal(t *testing.T) {
	if os.Getenv("ZCU_PEER_REHEARSAL") != "1" {
		t.Skip("opt-in open-peer sync rehearsal; set ZCU_PEER_REHEARSAL=1")
	}
	if os.Getenv("ZCU_PEER_DEBUG") == "1" {
		log.Root().SetHandler(log.LvlFilterHandler(log.LvlTrace, log.StreamHandler(os.Stderr, log.TerminalFormat(false))))
	}

	cfg := *params.AllEthashProtocolChanges
	cfg.ChainID = big.NewInt(31273)
	cfg.Ethash = nil
	cfg.Scrypt = &params.ScryptConfig{
		RequiredCoinbaseAddress:          common.HexToAddress("0xe3Aa1b921b0865E4092EB2CE2672Fcac3990Bdfe"),
		RequiredCoinbaseActivationHeight: big.NewInt(1),
	}
	cfg.ZCUUpgradeBlock = big.NewInt(2)
	cfg.ZCUUpgradeCoinbase = common.HexToAddress("0x0000000000000000000000000000000000001234")
	cfg.ZCUUpgradeReward = new(big.Int).Mul(big.NewInt(7), big.NewInt(1e18))
	cfg.ZCUUpgradeTargetSpacing = new(uint64)
	*cfg.ZCUUpgradeTargetSpacing = 30

	genesis := &core.Genesis{
		Config:     &cfg,
		Timestamp:  uint64(time.Now().Unix() - 3600),
		Difficulty: big.NewInt(1),
		GasLimit:   30000000,
		Alloc:      core.GenesisAlloc{},
	}

	// Neither side configures ZCURootKey or ZCUAuthKey: this is the open-public
	// peering arrangement Bobby selected, so a certificate gate still present
	// anywhere in the handshake would fail the peer-count assertion below.
	minerStack, err := node.New(&node.Config{
		Name:    "zcu-peer-miner",
		DataDir: t.TempDir(),
		P2P: p2p.Config{
			ListenAddr:  "127.0.0.1:0",
			MaxPeers:    2,
			DialRatio:   2,
			NoDiscovery: true,
		},
	})
	if err != nil {
		t.Fatalf("miner stack: %v", err)
	}
	defer minerStack.Close()

	followerStack, err := node.New(&node.Config{
		Name:    "zcu-peer-follower",
		DataDir: t.TempDir(),
		P2P: p2p.Config{
			ListenAddr:  "127.0.0.1:0",
			MaxPeers:    2,
			DialRatio:   2,
			NoDiscovery: true,
		},
	})
	if err != nil {
		t.Fatalf("follower stack: %v", err)
	}
	defer followerStack.Close()

	serviceCfg := func() ethconfig.Config {
		sc := ethconfig.Defaults
		sc.Genesis = genesis
		sc.NetworkId = 31273
		sc.SyncMode = downloader.FullSync
		sc.EthDiscoveryURLs = nil
		sc.SnapDiscoveryURLs = nil
		sc.TxPool.Journal = ""
		sc.Miner.Recommit = time.Hour
		sc.DatabaseCache = 64
		sc.TrieCleanCache = 32
		sc.TrieDirtyCache = 32
		sc.SnapshotCache = 0
		return sc
	}

	minerServiceCfg := serviceCfg()
	minerService, err := New(minerStack, &minerServiceCfg)
	if err != nil {
		t.Fatalf("miner service: %v", err)
	}
	followerServiceCfg := serviceCfg()
	followerService, err := New(followerStack, &followerServiceCfg)
	if err != nil {
		t.Fatalf("follower service: %v", err)
	}
	if err := minerStack.Start(); err != nil {
		t.Fatalf("miner start: %v", err)
	}
	if err := followerStack.Start(); err != nil {
		t.Fatalf("follower start: %v", err)
	}

	// Connect the follower to the miner over a real socket using the miner's own
	// published identity. No certificate, no allow-list, no boot node.
	minerNode := minerStack.Server().Self()
	if minerNode == nil {
		t.Fatal("miner has no published node identity")
	}
	followerStack.Server().AddPeer(minerNode)

	if err := waitForPeers(minerStack, followerStack, 30*time.Second); err != nil {
		t.Fatalf("open peering failed: %v", err)
	}
	t.Logf("peered without certificates: miner=%d follower=%d",
		minerStack.Server().PeerCount(), followerStack.Server().PeerCount())

	// Mine three real Scrypt blocks across activation on the miner side only.
	api := NewScryptAuxPoWAPI(minerService)
	minerService.Miner().Start(cfg.Scrypt.RequiredCoinbaseAddress)
	defer minerService.Miner().Stop()

	for height := uint64(1); height <= 3; height++ {
		work := awaitAuxWork(t, api, cfg.Scrypt.RequiredCoinbaseAddress.Hex())
		child := common.HexToHash("0x" + work.Hash)
		api.auxMu.Lock()
		seal := api.auxWorks[child]
		api.auxMu.Unlock()
		header, err := minerService.Miner().AuxPoWPendingHeader(seal)
		if err != nil {
			t.Fatalf("height %d pending header: %v", height, err)
		}
		if header.Number.Uint64() != height {
			t.Fatalf("height %d work metadata says %d", height, header.Number.Uint64())
		}
		proof := mineZCURehearsalYiimpProof(t, child, header)
		if ok, err := api.SubmitAuxBlock(work.Hash, proof); err != nil || !ok {
			t.Fatalf("height %d submit: ok=%v err=%v", height, ok, err)
		}
		if imported := minerService.BlockChain().CurrentBlock(); imported.NumberU64() != height {
			t.Fatalf("height %d miner readback %d", height, imported.NumberU64())
		}
		t.Logf("mined height %d with a real Scrypt parent proof", height)
	}

	// The follower must reach the same tip through the production downloader.
	if err := waitForSync(minerService, followerService, 3, 5*time.Minute); err != nil {
		t.Fatalf("follower sync failed: %v", err)
	}

	minerTip := minerService.BlockChain().CurrentBlock()
	followerTip := followerService.BlockChain().CurrentBlock()
	if followerTip.Hash() != minerTip.Hash() {
		t.Fatalf("tip mismatch: miner=%s follower=%s", minerTip.Hash().Hex(), followerTip.Hash().Hex())
	}
	if minerStack.Server().PeerCount() < 1 || followerStack.Server().PeerCount() < 1 {
		t.Fatal("peers dropped across activation; parameter checksums disagree")
	}

	// Verify the wallet and reward switch as observed by the follower, which
	// imported every block through independent consensus verification.
	wantOld := cfg.Scrypt.RequiredCoinbaseAddress
	wantNew := cfg.ZCUUpgradeCoinbase
	for height := uint64(1); height <= 3; height++ {
		block := followerService.BlockChain().GetBlockByNumber(height)
		if block == nil {
			t.Fatalf("follower missing block %d", height)
		}
		want := wantOld
		if height >= 2 {
			want = wantNew
		}
		if block.Coinbase() != want {
			t.Fatalf("follower block %d coinbase %s, want %s", height, block.Coinbase().Hex(), want.Hex())
		}
	}

	state, err := followerService.BlockChain().State()
	if err != nil {
		t.Fatalf("follower state: %v", err)
	}
	newBalance := state.GetBalance(wantNew)
	twoBlocks := new(big.Int).Mul(cfg.ZCUUpgradeReward, big.NewInt(2))
	if newBalance.Cmp(twoBlocks) != 0 {
		t.Fatalf("upgrade wallet balance %s, want %s", newBalance.String(), twoBlocks.String())
	}
	if state.GetBalance(wantOld).Sign() <= 0 {
		t.Fatal("legacy wallet received nothing before activation")
	}
	t.Logf("follower confirms switch: blocks 2-3 paid %s ZCU each to %s",
		new(big.Float).Quo(new(big.Float).SetInt(twoBlocks), big.NewFloat(1e18)).Text('f', 8), wantNew.Hex())

	t.Log("OPEN-PEER SYNC REHEARSAL COMPLETE: certificate-free handshake, downloader sync, activation switch verified. Nothing deployed.")
}

// awaitAuxWork retries work creation because the miner needs a moment to build
// the first pending block after start.
func awaitAuxWork(t *testing.T, api *ScryptAuxPoWAPI, address string) *ScryptAuxBlockResult {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		work, err := api.CreateAuxBlock(address)
		if err == nil && work != nil {
			return work
		}
		lastErr = err
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("no auxpow work: %v", lastErr)
	return nil
}

func waitForPeers(minerStack, followerStack *node.Node, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if minerStack.Server().PeerCount() >= 1 && followerStack.Server().PeerCount() >= 1 {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("peers never established")
}

func waitForSync(minerService, followerService *Ethereum, height uint64, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if followerService.BlockChain().CurrentBlock().NumberU64() >= height {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("follower did not reach the target height")
}
