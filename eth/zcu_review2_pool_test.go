package eth

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
)

func TestZCUAuxWorkCacheBoundedAndExpires(t *testing.T) {
	api := &ScryptAuxPoWAPI{}
	now := time.Unix(1000000, 0)
	for i := 0; i < auxWorkLimit+17; i++ {
		var child, seal common.Hash
		binary.BigEndian.PutUint64(child[:8], uint64(i))
		binary.BigEndian.PutUint64(seal[:8], uint64(i+1000))
		api.rememberAuxWork(child, seal, now.Add(time.Duration(i)*time.Second))
	}
	if got := len(api.auxWorks); got != auxWorkLimit {
		t.Fatalf("work entries = %d, want cap %d", got, auxWorkLimit)
	}
	var oldest common.Hash
	if _, ok := api.auxWorks[oldest]; ok {
		t.Fatal("oldest work was not evicted at the cap")
	}
	var newest common.Hash
	binary.BigEndian.PutUint64(newest[:8], uint64(auxWorkLimit+16))
	if _, ok := api.auxWorks[newest]; !ok {
		t.Fatal("newest work missing")
	}
	api.rememberAuxWork(common.Hash{0xff}, common.Hash{0xee}, now.Add(auxWorkRetention+time.Hour))
	if _, ok := api.auxWorks[newest]; ok {
		t.Fatal("expired work was not pruned")
	}
	if got := len(api.auxWorks); got != 1 {
		t.Fatalf("expired cache left %d entries, want only the new one", got)
	}
}
