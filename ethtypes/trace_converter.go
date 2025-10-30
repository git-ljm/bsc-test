package ethtypes

import (
	"strings"

	"github.com/ethereum/go-ethereum/common"
)

// ConvertDebugTraceToParityTrace 将 debug_traceBlockByNumber 格式转换为 trace_block 的 ParityTrace 格式
func ConvertDebugTraceToParityTrace(debugTraces []*DebugTraceBlockResult) []ParityTrace {
	var parityTraces = make([]ParityTrace, 0, len(debugTraces))

	for txPosition, debugTrace := range debugTraces {
		if debugTrace == nil || debugTrace.Result == nil {
			continue
		}

		// 递归转换每个交易的调用树
		traces := convertCallToTraces(
			debugTrace.Result,
			debugTrace.TxHash,
			txPosition,
			[]int{}, // 根调用的 traceAddress 为空数组
		)
		parityTraces = append(parityTraces, traces...)
	}

	return parityTraces
}

// convertCallToTraces 递归转换单个调用及其子调用
func convertCallToTraces(
	call *CallFrame,
	txHash string,
	txPosition int,
	traceAddress []int,
) []ParityTrace {
	var traces []ParityTrace

	// 跳过预编译合约调用（trace_block 不包含这些）
	if isPrecompiledContract(call.To) {
		return traces
	}

	// 转换当前调用
	trace := buildParityTrace(call, txHash, txPosition, traceAddress)
	traces = append(traces, trace)

	// 递归处理所有子调用
	if call.Calls != nil {
		subtraceIndex := 0
		for _, subCall := range call.Calls {
			// 跳过预编译合约调用
			if isPrecompiledContract(subCall.To) {
				continue
			}

			// 构建子调用的 traceAddress
			// 例如: [] -> [0], [0] -> [0,0], [0] -> [0,1]
			subTraceAddress := make([]int, len(traceAddress)+1)
			copy(subTraceAddress, traceAddress)
			subTraceAddress[len(traceAddress)] = subtraceIndex

			subTraces := convertCallToTraces(subCall, txHash, txPosition, subTraceAddress)
			traces = append(traces, subTraces...)
			subtraceIndex++
		}
	}

	return traces
}

// buildParityTrace 构建单个 ParityTrace 对象
func buildParityTrace(
	call *CallFrame,
	txHash string,
	txPosition int,
	traceAddress []int,
) ParityTrace {
	// normalizedType: 用于 trace.Type 字段（BSC 的 trace_block 将所有调用类型统一为 "call"）
	normalizedType := normalizeTraceType(call.Type)
	// actualCallType: 用于 action.CallType 字段（保持实际的调用类型）
	actualCallType := normalizeCallType(call.Type)

	// 计算子调用数量，排除预编译合约
	subtraces := 0
	if call.Calls != nil {
		for _, subCall := range call.Calls {
			if !isPrecompiledContract(subCall.To) {
				subtraces++
			}
		}
	}

	trace := ParityTrace{
		TransactionHash:     parseHash(txHash),
		TransactionPosition: uint64Ptr(uint64(txPosition)),
		TraceAddress:        traceAddress,
		Type:                ActionType(normalizedType),
		Subtraces:           subtraces,
	}

	// 根据不同的调用类型填充 action 和 result
	callTypeUpper := strings.ToUpper(call.Type)

	switch callTypeUpper {
	case "CALL", "STATICCALL", "DELEGATECALL", "CALLCODE":
		// 处理 value 字段：如果为空，设置为 "0x0"
		value := call.Value
		if value == "" {
			value = "0x0"
		}

		trace.Action = CallTraceAction{
			From:     parseAddress(call.From),
			To:       parseAddress(call.To),
			Value:    value,
			Gas:      call.Gas,
			Input:    call.Input,
			CallType: actualCallType,
		}
		trace.Result = Result{
			GasUsed: call.GasUsed,
			Output:  normalizeOutput(call.Output),
		}

	case "CREATE", "CREATE2":
		// 处理 value 字段
		value := call.Value
		if value == "" {
			value = "0x0"
		}

		trace.Action = CallTraceAction{
			From:     parseAddress(call.From),
			To:       parseAddress(call.To),
			Value:    value,
			Gas:      call.Gas,
			Input:    call.Input, // CREATE 的 input 是合约创建代码
			CallType: actualCallType,
		}
		trace.Result = Result{
			GasUsed: call.GasUsed,
			Address: call.To, // CREATE 的结果地址在 to 字段
			Output:  normalizeOutput(call.Output),
		}

	case "SELFDESTRUCT", "SUICIDE":
		// 处理 value 字段
		value := call.Value
		if value == "" {
			value = "0x0"
		}

		trace.Type = ActionTypeSuicide
		trace.Action = CallTraceAction{
			From:     parseAddress(call.From),
			To:       parseAddress(call.To),
			Value:    value,
			Gas:      call.Gas,
			Input:    call.Input,
			CallType: actualCallType,
		}
		trace.Result = Result{
			GasUsed: call.GasUsed,
			Output:  normalizeOutput(call.Output),
		}

	default:
		// 其他类型的默认处理
		// 处理 value 字段
		value := call.Value
		if value == "" {
			value = "0x0"
		}

		trace.Action = CallTraceAction{
			From:     parseAddress(call.From),
			To:       parseAddress(call.To),
			Value:    value,
			Gas:      call.Gas,
			Input:    call.Input,
			CallType: actualCallType,
		}
		trace.Result = Result{
			GasUsed: call.GasUsed,
			Output:  normalizeOutput(call.Output),
		}
	}

	// 设置错误信息
	if call.Error != "" {
		trace.Error = normalizeError(call.Error)
	}

	return trace
}

// normalizeTraceType 将调用类型转换为 trace_block 的 Type 字段格式
// BSC 的 trace_block 实现在 Type 字段中不区分 call/staticcall/delegatecall/callcode，统一标记为 call
func normalizeTraceType(callType string) string {
	callTypeUpper := strings.ToUpper(callType)
	switch callTypeUpper {
	case "CALL", "STATICCALL", "DELEGATECALL", "CALLCODE":
		return "call"
	default:
		return strings.ToLower(callType)
	}
}

// normalizeCallType 将调用类型转换为小写，用于 action.CallType 字段
// 保持原始的调用类型（call, staticcall, delegatecall 等）
func normalizeCallType(callType string) string {
	return strings.ToLower(callType)
}

// parseAddress 解析地址字符串为 common.Address
func parseAddress(addr string) common.Address {
	if addr == "" {
		return common.Address{}
	}
	return common.HexToAddress(addr)
}

// parseHash 解析哈希字符串为 *common.Hash
func parseHash(hash string) *common.Hash {
	if hash == "" {
		return nil
	}
	h := common.HexToHash(hash)
	return &h
}

// uint64Ptr 返回 uint64 的指针
func uint64Ptr(v uint64) *uint64 {
	return &v
}

// normalizeOutput 规范化 output 字段，空值返回 "0x"
func normalizeOutput(output string) string {
	if output == "" {
		return "0x"
	}
	return output
}

// normalizeError 规范化 error 字段，匹配 trace_block 的格式
func normalizeError(err string) string {
	// debug_trace 返回 "execution reverted"，trace_block 返回 "Reverted"
	if strings.Contains(strings.ToLower(err), "execution reverted") ||
		strings.Contains(strings.ToLower(err), "reverted") {
		return "Reverted"
	}
	return err
}

// isPrecompiledContract 判断地址是否是预编译合约
// 预编译合约地址范围：0x0000000000000000000000000000000000000001 到 0x0000000000000000000000000000000000000009
// BSC 等链可能有额外的预编译合约（0x64 到 0x68, 0x100 到 0x102）
func isPrecompiledContract(addr string) bool {
	if addr == "" {
		return false
	}

	address := common.HexToAddress(addr)

	// 检查前19个字节是否全为0
	for i := 0; i < 19; i++ {
		if address[i] != 0 {
			return false
		}
	}

	// 检查最后一个字节是否在预编译合约范围内
	lastByte := address[19]

	// 标准 EVM 预编译合约：0x01-0x09
	if lastByte >= 0x01 && lastByte <= 0x09 {
		return true
	}

	// BSC 额外的预编译合约：0x64-0x68, 0x100-0x102
	if lastByte >= 0x64 && lastByte <= 0x68 {
		return true
	}

	// 检查 0x100-0x102 (需要检查倒数第二个字节)
	if address[18] == 0x01 && lastByte <= 0x02 {
		return true
	}

	return false
}
