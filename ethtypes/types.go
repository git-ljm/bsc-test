package ethtypes

import (
	"github.com/ethereum/go-ethereum/common/hexutil"
)

type Block struct {
	Height     hexutil.Big `json:"number"`
	Hash       string      `json:"hash"`
	ParentHash string      `json:"parentHash"`
	Timestamp  hexutil.Big `json:"timestamp"`
	List       []*Trx      `json:"transactions"`
}

type Trx struct {
	Height   hexutil.Big `json:"blockNumber"`
	Hash     string      `json:"hash"`
	From     string      `json:"from"`
	To       string      `json:"to,omitempty"`
	Value    hexutil.Big `json:"value"`
	GasLimit hexutil.Big `json:"gas"`
	GasPrice hexutil.Big `json:"gasPrice"`
	Input    string      `json:"input"`
}

type Header struct {
	Height     hexutil.Big `json:"number"`
	Hash       string      `json:"hash"`
	ParentHash string      `json:"parentHash"`
	Timestamp  hexutil.Big `json:"timestamp"`
}
