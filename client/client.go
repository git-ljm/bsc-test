package client

import (
	"context"
	"fmt"
	"github.com/ethereum/go-ethereum/rpc"
	"log"
	"sync"
	"time"
)

type Stat struct {
	Name        string `json:"name"`
	Height      uint64 `json:"height"`
	TraceCost   int64  `json:"traceCost"`
	BlockCost   int64  `json:"blockCost"`
	ReceiptCost int64  `json:"receiptCost"`
	Delay       int64  `json:"delay"`
	BlockTime   int64  `json:"blockTime"`
	Err         error  `json:"-"`
}

type SmartClient struct {
	baseCtx       context.Context
	providers     []*RpcProvider
	traceProvider *RpcProvider
	index         int
}

type ProviderMetadata struct {
	Name            string
	Endpoint        string
	Weight          float64
	EnableTraceCall bool
}

func NewSmartClient(ctx context.Context, providers []ProviderMetadata) (*SmartClient, error) {
	sc := &SmartClient{
		baseCtx:   ctx,
		index:     -1,
		providers: make([]*RpcProvider, 0, len(providers)),
	}
	for i, provider := range providers {
		n, err := NewRpcProvider(ctx, provider)
		if err != nil {
			fmt.Printf("new %s provider rpc failed: %s,please reset", provider.Name, err)
			continue
		}
		if sc.index == -1 {
			sc.index = i
		}
		if providers[i].EnableTraceCall {
			sc.traceProvider = n
		}
		sc.providers = append(sc.providers, n)
	}
	if len(sc.providers) == 0 {
		return nil, fmt.Errorf("no rpc provider available")
	}
	go sc.probe()
	return sc, nil
}

func (sc *SmartClient) probe() {
	// 定时检查，确定是否切换，默认使用 index=0
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-sc.baseCtx.Done():
			return
		case <-ticker.C:
			u := sc.providers[sc.index].probe()
			if u < 0 {
				// 此时初始化未完成
				continue
			}
			var index int
			for i, n := range sc.providers {
				if i == sc.index {
					continue
				}
				v := n.probe()
				if v > u {
					index = i
					u = v
				}
			}
			if index != sc.index {
				fmt.Println("provider switch from", sc.providers[sc.index].Name, " to ", sc.providers[index].Name)
				sc.index = index
			}
		}
	}
}

func (sc *SmartClient) GetAvailableProvider() (*RpcProvider, error) {
	if len(sc.providers) == 0 || sc.index < 0 {
		return nil, fmt.Errorf("no providers available")
	}
	fmt.Println("using: ", sc.providers[sc.index].Name)
	return sc.providers[sc.index], nil
}

type RpcProvider struct {
	mu              sync.Mutex
	baseCtx         context.Context
	weight          float64 // 权重，添加权重的意义是，同等条件下优先只用权重高的，也就是有主备之分 取值 [0.0,1.0]
	Name            string
	Endpoint        string
	history         []Time
	historyLen      int
	rpcDial         *rpc.Client
	enableTraceCall bool
}

func NewRpcProvider(ctx context.Context, metadata ProviderMetadata) (*RpcProvider, error) {
	c, err := rpc.Dial(metadata.Endpoint)
	if err != nil {
		return nil, err
	}
	node := &RpcProvider{
		baseCtx: ctx, Name: metadata.Name, Endpoint: metadata.Endpoint,
		history:         make([]Time, 0, 100),
		historyLen:      100,
		weight:          metadata.Weight,
		rpcDial:         c,
		enableTraceCall: metadata.EnableTraceCall,
	}
	//go node.monitor()
	return node, nil
}

type Time struct {
	LocalTime int64
	BlockTime int64
}

const d = 0.1

func (r *RpcProvider) probe() (v float64) {
	back, avgDelayTime := r.metrics()
	defer func() {
		v = v + d*float64(r.weight)
	}()
	// 第一个区块未获得
	if avgDelayTime == 0 {
		v = -1
		return
	}
	fmt.Printf("Probing %s avg delay: %7.2f ms \n", r.Name, avgDelayTime)
	now := time.Now().UnixMilli()
	// 已经 5s 没有获取到新区块，认为当前节点不可用
	if now-back.LocalTime > 5000 {
		v = 0
		return
	}
	// 有新区块获得，但是 平均延迟时间高
	if avgDelayTime > 2500 {
		v = 1
		return
	} else if avgDelayTime > 2000 {
		v = 2
		return
	} else if avgDelayTime > 1500 {
		v = 3
		return
	} else if avgDelayTime > 1000 {
		v = 4
		return
	} else {
		v = 5
		return
	}
}

func (r *RpcProvider) monitor() {
	ticker := time.NewTicker(350 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-r.baseCtx.Done():
			return
		case <-ticker.C:
			block, err := r.BlockByNumber(r.baseCtx, 0)
			if err != nil {
				log.Printf("fetch latest block error: %v", err)
				continue
			}
			r.addHistory(block.Timestamp.ToInt().Int64())
		}
	}
}

func (r *RpcProvider) addHistory(blockTime int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.history = append(r.history, Time{
		LocalTime: time.Now().UnixMilli(),
		BlockTime: blockTime * 1000, // s -> ms
	})

	if len(r.history) > r.historyLen {
		r.history = r.history[1:]
	}
}

func (r *RpcProvider) metrics() (back Time, avgDelayTime float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.history) == 0 {
		return
	}
	back = r.history[len(r.history)-1]

	// 计算平均，delayTime
	var delayTimeTotal int64
	for _, t := range r.history {
		delayTimeTotal += t.LocalTime - t.BlockTime
	}
	avgDelayTime = float64(delayTimeTotal) / float64(len(r.history))
	return
}
