package eth

import (
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func TestServiceContiguousBlockHeaderQueryZeroAmountCannotUnderflow(t *testing.T) {
	backend := newTestBackend(8)
	defer backend.close()
	for _, origin := range []HashOrNumber{
		{Hash: backend.chain.CurrentBlock().Hash()},
		{Number: backend.chain.CurrentBlock().NumberU64()},
		{Hash: common.HexToHash("0xdeadbeef")},
	} {
		query := &GetBlockHeadersPacket{Origin: origin, Amount: 0}
		if got := serviceContiguousBlockHeaderQuery(backend.chain, query); len(got) != 0 {
			t.Fatalf("zero-count request returned %d headers, want none", len(got))
		}
	}
}
