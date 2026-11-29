package eth

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	zcuscrypt "github.com/ethereum/go-ethereum/consensus/scrypt"
	"github.com/ethereum/go-ethereum/core/types"
)

const (
	auxWorkRetention = 10 * time.Minute
	auxWorkLimit     = 256
)

type ScryptAuxPoWAPI struct {
	e *Ethereum

	auxMu        sync.Mutex
	auxWorks     map[common.Hash]common.Hash // child hash -> miner task seal hash
	auxWorkTimes map[common.Hash]time.Time
}

type ScryptAuxBlockResult struct {
	Hash             string `json:"hash"`
	Target           string `json:"target"`
	Target2          string `json:"_target"`
	ChainID          uint64 `json:"chainid"`
	Difficulty       string `json:"difficulty"`
	CoinbaseMaturity uint64 `json:"coinbaseMaturity"`
	TargetSpacing    uint64 `json:"targetSpacing"`
	RetargetInterval uint64 `json:"retargetInterval"`
}

func NewScryptAuxPoWAPI(e *Ethereum) *ScryptAuxPoWAPI {
	e.Miner().SetAuxPoWOnly(true)
	return &ScryptAuxPoWAPI{
		e:            e,
		auxWorks:     make(map[common.Hash]common.Hash),
		auxWorkTimes: make(map[common.Hash]time.Time),
	}
}

// rememberAuxWork retains recent work for duplicate-submit idempotency while
// bounding both its lifetime and total entries. Oldest entries are evicted first.
func (api *ScryptAuxPoWAPI) rememberAuxWork(childHash, sealHash common.Hash, now time.Time) {
	api.auxMu.Lock()
	defer api.auxMu.Unlock()
	if api.auxWorks == nil {
		api.auxWorks = make(map[common.Hash]common.Hash)
	}
	if api.auxWorkTimes == nil {
		api.auxWorkTimes = make(map[common.Hash]time.Time)
	}
	for hash, created := range api.auxWorkTimes {
		if now.Sub(created) > auxWorkRetention {
			delete(api.auxWorks, hash)
			delete(api.auxWorkTimes, hash)
		}
	}
	for len(api.auxWorks) >= auxWorkLimit {
		var oldestHash common.Hash
		var oldestTime time.Time
		first := true
		for hash, created := range api.auxWorkTimes {
			if first || created.Before(oldestTime) {
				oldestHash, oldestTime, first = hash, created, false
			}
		}
		if first {
			// Defensive repair for a map assembled without timestamps.
			for hash := range api.auxWorks {
				oldestHash = hash
				break
			}
		}
		delete(api.auxWorks, oldestHash)
		delete(api.auxWorkTimes, oldestHash)
	}
	api.auxWorks[childHash] = sealHash
	api.auxWorkTimes[childHash] = now
}

func (api *ScryptAuxPoWAPI) CreateAuxBlock(address string) (*ScryptAuxBlockResult, error) {
	if api == nil || api.e == nil || api.e.Miner() == nil {
		return nil, errors.New("scrypt: auxpow api not initialized")
	}
	if strings.TrimSpace(address) == "" {
		return nil, errors.New("scrypt: auxpow payout address is empty")
	}

	sealHash, header, err := api.e.Miner().AuxPoWPendingWork()
	if err != nil {
		return nil, err
	}
	childHash, err := zcuscrypt.AuxPoWChildHashForHeader(header)
	if err != nil {
		return nil, err
	}
	api.rememberAuxWork(childHash, sealHash, time.Now())
	if header == nil || header.Difficulty == nil || header.Difficulty.Sign() <= 0 {
		return nil, errors.New("scrypt: invalid auxpow pending difficulty")
	}

	target := zcuscrypt.DifficultyToTargetAt(header.Difficulty, header.Number.Uint64())
	targetHex := fmt.Sprintf("%064x", target)

	chainID := uint64(0)
	if cfg := api.e.BlockChain().Config(); cfg != nil && cfg.ChainID != nil {
		chainID = cfg.ChainID.Uint64()
	}

	return &ScryptAuxBlockResult{
		Hash:             childHash.Hex()[2:],
		Target:           targetHex,
		Target2:          targetHex,
		ChainID:          chainID,
		Difficulty:       header.Difficulty.String(),
		CoinbaseMaturity: zcuscrypt.ZCUCoinbaseMaturity(),
		TargetSpacing:    zcuscrypt.ScryptTargetSpacingSecondsAt(api.e.BlockChain().Config(), header.Number),
		RetargetInterval: zcuscrypt.ScryptRetargetIntervalAt(api.e.BlockChain().Config(), header.Number),
	}, nil
}

func (api *ScryptAuxPoWAPI) SubmitAuxBlock(hash string, auxpowHex string) (bool, error) {
	if api == nil || api.e == nil || api.e.Miner() == nil {
		return false, errors.New("scrypt: auxpow api not initialized")
	}

	hash = strings.TrimPrefix(strings.TrimSpace(hash), "0x")
	if len(hash) != 64 {
		return false, errors.New("scrypt: invalid auxpow work hash")
	}
	childHash := common.HexToHash(hash)

	api.auxMu.Lock()
	sealHash, ok := api.auxWorks[childHash]
	api.auxMu.Unlock()
	if !ok {
		return false, errors.New("scrypt: unknown auxpow work")
	}

	header, err := api.e.Miner().AuxPoWPendingHeader(sealHash)
	if err != nil {
		return false, err
	}

	extra, err := zcuscrypt.YiimpAuxPoWToZCUExtraForChildHash(auxpowHex, childHash)
	if err != nil {
		return false, err
	}

	strict := api.e.BlockChain().Config().IsZCUMainnetUpgradeActive(header.Number)
	if err := zcuscrypt.VerifyAuxPoWExtraForHeaderWithPolicy(header, extra, strict); err != nil {
		return false, err
	}
	sealedHeader := types.CopyHeader(header)
	sealedHeader.Extra = append([]byte(nil), extra...)
	if api.e.BlockChain().HasBlock(sealedHeader.Hash(), sealedHeader.Number.Uint64()) {
		// Re-submitting the exact imported block is an idempotent pool success.
		return true, nil
	}

	if err := api.e.Miner().SubmitAuxPoWSeal(sealHash, extra); err != nil {
		return false, err
	}
	return true, nil
}
