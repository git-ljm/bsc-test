package ethtypes

// DebugTraceBlockResult debug_traceBlockByNumber 的返回结果
type DebugTraceBlockResult struct {
	TxHash string     `json:"txHash"`
	Result *CallFrame `json:"result"`
}

// CallFrame debug trace 的调用帧结构
type CallFrame struct {
	Type    string       `json:"type"`    // CALL, STATICCALL, DELEGATECALL, CREATE, CREATE2, SELFDESTRUCT
	From    string       `json:"from"`    // 调用发起者
	To      string       `json:"to"`      // 调用目标
	Value   string       `json:"value"`   // 转账金额 (hex)
	Gas     string       `json:"gas"`     // gas 限制 (hex)
	GasUsed string       `json:"gasUsed"` // 实际消耗的 gas (hex)
	Input   string       `json:"input"`   // 输入数据
	Output  string       `json:"output"`  // 输出数据
	Error   string       `json:"error"`   // 错误信息
	Calls   []*CallFrame `json:"calls"`   // 子调用
}
