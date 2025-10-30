package client

import (
	"bscdelaymonitor/ethtypes"
	"context"
	"errors"
	"fmt"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/goccy/go-json"
	"github.com/sirupsen/logrus"
	"golang.org/x/sync/errgroup"
	"math/big"
	"strconv"
	"time"
)

func Int64Hex(i int64) string {
	return "0x" + strconv.FormatInt(i, 16)
}

func (r *RpcProvider) BlockNumber(ctx context.Context) (uint64, error) {
	var result hexutil.Uint64
	if err := r.rpcDial.CallContext(ctx, &result, "eth_blockNumber"); err != nil {
		return 0, err
	}
	return uint64(result), nil
}

func (r *RpcProvider) BlockByNumber(ctx context.Context, height int64) (*ethtypes.Block, error) {
	var block *ethtypes.Block
	var number string
	if height == 0 {
		number = "latest"
	} else {
		number = Int64Hex(height)
	}
	err := r.rpcDial.CallContext(ctx, &block, "eth_getBlockByNumber", number, true)
	if err != nil {
		return nil, fmt.Errorf("GetBlock: %w", err)
	}
	return block, nil
}

func (r *RpcProvider) GetBlockReceipts(ctx context.Context, height int64) ([]*types.Receipt, error) {
	var receipt []*types.Receipt
	if err := r.rpcDial.CallContext(ctx, &receipt, "eth_getBlockReceipts", Int64Hex(height)); err != nil {
		return nil, fmt.Errorf("GetReceipts: %w", err)
	}
	return receipt, nil
}

func (r *RpcProvider) GetBlockTraces(ctx context.Context, height int64) (ethtypes.ParityTraces, error) {
	var traces ethtypes.ParityTraces
	if err := r.rpcDial.CallContext(ctx, &traces, "trace_block", Int64Hex(height)); err != nil {
		return nil, fmt.Errorf("GetBlockTraces: %w", err)
	}
	return traces, nil
}

func (r *RpcProvider) GetDebugBlockTraces(ctx context.Context, height int64) ([]*ethtypes.DebugTraceBlockResult, error) {
	var traces []*ethtypes.DebugTraceBlockResult
	blockHex := hexutil.EncodeBig(new(big.Int).SetInt64(height))
	err := r.rpcDial.CallContext(ctx, &traces, "debug_traceBlockByNumber", blockHex, map[string]interface{}{"tracer": "callTracer"})
	if err != nil {
		return nil, fmt.Errorf("debug_traceBlockByNumber: %w", err)
	}
	return traces, nil
}

func (r *RpcProvider) Retrieve(header *types.Header) (block *ethtypes.Block, receipts []*types.Receipt, traces ethtypes.ParityTraces, stat *Stat) {
	startTime := time.Now()
	stat = &Stat{BlockTime: int64(header.Time), Height: header.Number.Uint64(), Name: r.Name}
	defer func() {
		bz, err := json.Marshal(stat)
		if err != nil {
			return
		}
		fmt.Println(string(bz))
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	eg, ctx := errgroup.WithContext(ctx)
	var err error
	//var (
	//	blockTime          time.Duration
	//	receiptsTime       time.Duration
	//	tracesTime         time.Duration
	//	blockRetryTimes    int
	//	receiptsRetryTimes int
	//	tracesRetryTimes   int
	//)
	// fetch block
	eg.Go(func() error {
		block, _, err = WithRetry[*ethtypes.Block](ctx, 30, 50*time.Millisecond,
			func() (*ethtypes.Block, error) {
				return r.BlockByNumber(ctx, header.Number.Int64())
			},
			isRetryableGeneralError,
			func(block *ethtypes.Block) bool {
				return block != nil
			},
		)
		if err != nil {
			return fmt.Errorf("block error: %w", err)
		}
		if block == nil {
			return errors.New("block is nil")
		}
		stat.BlockCost = time.Since(startTime).Milliseconds()
		return nil
	})

	// fetch receipts
	eg.Go(func() error {
		receipts, _, err = WithRetry[[]*types.Receipt](ctx, 30, 50*time.Millisecond,
			func() ([]*types.Receipt, error) {
				return r.GetBlockReceipts(ctx, header.Number.Int64())
			},
			isRetryableGeneralError,
			func(receipts []*types.Receipt) bool {
				return receipts != nil
			},
		)
		if err != nil {
			return fmt.Errorf("receipt error: %w", err)
		}
		if receipts == nil {
			return errors.New("receipts is nil")
		}
		stat.ReceiptCost = time.Since(startTime).Milliseconds()
		return nil
	})

	// fetch traces
	eg.Go(func() error {
		traces, _, err = WithRetry[ethtypes.ParityTraces](ctx, 30, 50*time.Millisecond,
			func() (ethtypes.ParityTraces, error) {
				debugBlockTraces, err := r.GetDebugBlockTraces(ctx, header.Number.Int64())
				if err != nil {
					return nil, err
				}
				return ethtypes.ConvertDebugTraceToParityTrace(debugBlockTraces), nil
			},
			isRetryableTraceError,
			func(traces ethtypes.ParityTraces) bool {
				return traces != nil
			},
		)
		if err != nil {
			return fmt.Errorf("trace error: %w", err)
		}
		if traces == nil {
			return errors.New("trace is nil")
		}
		stat.TraceCost = time.Since(startTime).Milliseconds()
		return nil
	})
	if err = eg.Wait(); err != nil {
		logrus.Errorf("GetBlockTraces: provider: %s error: %v", r.Name, err)
		stat.Err = err
		return
	}
	stat.Delay = time.Now().UnixMilli() - int64(header.Time*1000)
	return
}

func WithRetry[T any](
	ctx context.Context,
	times int,
	sleep time.Duration,
	fn func() (T, error),
	isRetryable func(error) bool,
	isValid func(T) bool,
) (T, int, error) {
	var zero T
	var lastErr error
	for i := 0; i < times; i++ {
		select {
		case <-ctx.Done():
			return zero, i, ctx.Err()
		default:
		}

		res, err := fn()
		if err == nil && isValid(res) {
			return res, i, nil
		}
		if err != nil && !isRetryable(err) {
			return zero, i, err
		}
		lastErr = err
		time.Sleep(sleep)
	}
	return zero, 0, fmt.Errorf("after %d retries: %w", times, lastErr)
}

type jsonErr interface {
	Error() string  // returns the message
	ErrorCode() int // returns the code
}

func isRetryableTraceError(err error) bool {
	var rpcErr jsonErr
	return errors.As(err, &rpcErr) && rpcErr.ErrorCode() == -32000
}

func isRetryableGeneralError(err error) bool {
	return true
}
