package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"log"
	"math/big"

	"github.com/ethereum/go-ethereum/ethclient"
)

// PoSA ExtraData:
// Last 2 bytes = turnIndex(倒数第2) + round(倒数第1)

// ParseTurnAndRound extracts turnIndex and round from PoSA extraData.
func ParseTurnAndRound(extra []byte) (turnIndex, round uint8) {
	l := len(extra)
	if l < 2 {
		return 0, 0
	}
	turnIndex = extra[l-2]
	round = extra[l-1]
	return
}

func main() {
	rpc := ""
	client, err := ethclient.Dial(rpc)
	if err != nil {
		log.Fatal("RPC error:", err)
	}
	defer client.Close()

	ctx := context.Background()

	// 测试区块
	blockNumber := big.NewInt(66212637)

	block, err := client.BlockByNumber(ctx, blockNumber)
	if err != nil {
		log.Fatal("get block error:", err)
	}

	prevBlock, err := client.BlockByNumber(ctx, new(big.Int).Sub(blockNumber, big.NewInt(1)))
	if err != nil {
		log.Fatal("get prev block error:", err)
	}

	header := block.Header()

	turn, round := ParseTurnAndRound(header.Extra)

	intervalSec := block.Time() - prevBlock.Time()
	intervalMS := intervalSec * 1000

	fmt.Println("================================")
	fmt.Println("Block:", block.Number())
	fmt.Printf("ExtraData: %s\n", hex.EncodeToString(header.Extra))
	fmt.Printf("TurnIndex: %d\n", turn)
	fmt.Printf("Round    : %d\n", round)
	fmt.Printf("Time Interval(ms): %d\n", intervalMS)
	fmt.Printf("Block Time: %d\n", block.Time())
	fmt.Println("================================")

	switch round {
	case 0:
		fmt.Println("Round=0 ✅ 正常出块周期 ~250-300ms")
	case 1:
		fmt.Println("Round=1 ⚠️ 出块一次失败，延迟增加 ~500ms")
	case 2:
		fmt.Println("Round=2 ⚠️ 多次失败，延迟 ~750ms")
	default:
		fmt.Println("Round≥3 🚨 区块延迟严重")
	}
}
