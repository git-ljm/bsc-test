package ethtypes

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/ethereum/go-ethereum/common"
)

type ActionType string

const (
	ActionTypeCreate   ActionType = "create"
	ActionTypeSuicide  ActionType = "suicide"
	ActionTypeCall     ActionType = "call"
	ActionTypeReward   ActionType = "reward"
	ActionCallTypeCall            = "call"
)

type TraceAddressType []int

// ParityTrace A trace in the desired format (Parity/OpenEtherum) See: https://openethereum.github.io/wiki/JSONRPC-trace-module
type ParityTrace struct {
	// Do not change the ordering of these fields -- allows for easier comparison with other clients
	Action              CallTraceAction  `json:"action"` // Can be either CallTraceAction or CreateTraceAction
	BlockHash           *common.Hash     `json:"blockHash,omitempty"`
	BlockNumber         *uint64          `json:"blockNumber,omitempty"`
	Error               string           `json:"error,omitempty"`
	Result              interface{}      `json:"result"`
	Subtraces           int              `json:"subtraces"`
	TraceAddress        TraceAddressType `json:"traceAddress"`
	TransactionHash     *common.Hash     `json:"transactionHash,omitempty"`
	TransactionPosition *uint64          `json:"transactionPosition,omitempty"`
	Type                ActionType       `json:"type"`
}

// CheckIsChild Check ta is child of p or not
func (t TraceAddressType) CheckIsChild(ta TraceAddressType) bool {
	if len(ta) == 0 {
		return false
	}
	if len(t) == 0 {
		return true
	}
	if len(t) >= len(ta) {
		return false
	}
	for i, _ := range t {
		if t[i] != ta[i] {
			return false
		}
	}
	return true
}
func (t TraceAddressType) String() string {
	strs := make([]string, len(t))
	for i, v := range t {
		strs[i] = strconv.Itoa(v)
	}
	return strings.Join(strs, ".")
}

func (t TraceAddressType) ParentOf(v TraceAddressType) bool {
	if len(t) >= len(v) {
		return false
	}
	for i := range t {
		if t[i] != v[i] {
			return false
		}
	}
	return true
}

func (t TraceAddressType) Cmp(v TraceAddressType) int {
	if len(t) == 0 && len(v) == 0 {
		return 0
	} else if len(t) == 0 {
		return -1
	} else if len(v) == 0 {
		return 1
	}
	var length = 0
	if len(t) < len(v) {
		length = len(t)
	} else {
		length = len(v)
	}
	for i := range length {
		if t[i] < v[i] {
			return -1
		} else if t[i] > v[i] {
			return 1
		}
	}
	// If all elements are equal, compare lengths
	if len(t) < len(v) {
		return -1
	} else if len(t) > len(v) {
		return 1
	}
	// If lengths are also equal, they are considered equal
	return 0
}

// ParityTraces An array of parity traces
type ParityTraces []ParityTrace

type TraceTreeNode struct {
	Entry    ParityTrace      `json:"entry"`
	Children []*TraceTreeNode `json:"children"`
}

func (t ParityTraces) SplitByTxHash() (map[string]ParityTraces, error) {
	if len(t) == 0 {
		return nil, nil
	}
	result := map[string]ParityTraces{}
	var txHash string
	for i, trace := range t {
		if trace.Type == ActionTypeReward {
			continue
		}
		if trace.TransactionHash == nil {
			return nil, fmt.Errorf("traces[%d].TransactionHash is nil, trace: %+v", i, trace)
		}
		if txHash != trace.TransactionHash.String() {
			txHash = trace.TransactionHash.String()
		}
		result[txHash] = append(result[txHash], trace)
	}
	return result, nil
}

func (t ParityTraces) Convert2Tree() []*TraceTreeNode {
	traceMap := map[string]*TraceTreeNode{}
	var roots []*TraceTreeNode

	for _, trace := range t {
		traceMap[trace.TraceAddress.String()] = &TraceTreeNode{Entry: trace}
	}

	for key, node := range traceMap {
		if key == "" {
			roots = append(roots, node)
			continue
		}
		parentKey := parentTraceKey(key)
		parentNode, exists := traceMap[parentKey]
		if exists {
			parentNode.Children = append(parentNode.Children, node)
		}
	}

	return roots
}
func parentTraceKey(key string) string {
	idx := strings.LastIndex(key, ".")
	if idx == -1 {
		return ""
	}
	return key[:idx]
}

type CallTraceAction struct {
	From     common.Address `json:"from"`
	CallType string         `json:"callType"`
	Gas      string         `json:"gas"`
	Input    string         `json:"input"`
	To       common.Address `json:"to"`
	Value    string         `json:"value"`
}

type Result struct {
	GasUsed string `json:"gasUsed"`
	Address string `json:"address"`
	Output  string `json:"output"`
}
type CreateTraceAction struct {
	From  common.Address `json:"from"`
	Gas   *big.Int       `json:"gas"`
	Init  []byte         `json:"init"`
	Value *big.Int       `json:"value"`
}

type SuicideTraceAction struct {
	Address       common.Address `json:"address"`
	RefundAddress common.Address `json:"refundAddress"`
	Balance       *big.Int       `json:"balance"`
}

type RewardTraceAction struct {
	Author     common.Address `json:"author"`
	RewardType string         `json:"rewardType"`
	Value      *big.Int       `json:"value,omitempty"`
}

type CreateTraceResult struct {
	// Do not change the ordering of these fields -- allows for easier comparison with other clients
	Address *common.Address `json:"address,omitempty"`
	Code    []byte          `json:"code"`
	GasUsed *big.Int        `json:"gasUsed"`
}

// TraceResult A parity formatted trace result
type TraceResult struct {
	// Do not change the ordering of these fields -- allows for easier comparison with other clients
	GasUsed *big.Int `json:"gasUsed"`
	Output  []byte   `json:"output"`
}
