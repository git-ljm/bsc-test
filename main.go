package main

import (
	"bscdelaymonitor/client"
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"golang.org/x/sync/errgroup"
)

const TotalBlockCount = 300

type Provider struct {
	Name         string
	HttpEndpoint string
	WsEndpoint   string
}

var providers = []Provider{
	{
		Name:         "blockpi",
		HttpEndpoint: "",
		WsEndpoint:   "",
	},
	{
		Name:         "quicknode",
		HttpEndpoint: "",
		WsEndpoint:   "",
	},
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		stats []*client.Stat
		mutex sync.Mutex
	)
	eg, ctx := errgroup.WithContext(ctx)

	for _, p := range providers {
		provider := p
		eg.Go(func() error {
			ss, err := p.run(ctx)
			if err != nil {
				return fmt.Errorf("%s: %w", provider.Name, err)
			}
			mutex.Lock()
			stats = append(stats, ss...)
			mutex.Unlock()
			return nil
		})
	}

	if err := eg.Wait(); err != nil {
		log.Printf("some providers failed: %v\n", err)
	}
	draw(stats)
}

func (p *Provider) run(ctx context.Context) ([]*client.Stat, error) {
	httpEndpoint := p.HttpEndpoint
	wsEndpoint := p.WsEndpoint

	fmt.Printf("[%s] HTTP: %s\n", p.Name, httpEndpoint)
	fmt.Printf("[%s] WS  : %s\n", p.Name, wsEndpoint)

	cs, err := client.NewRpcProvider(ctx, client.ProviderMetadata{
		Name:     p.Name,
		Endpoint: httpEndpoint,
	})
	if err != nil {
		return nil, fmt.Errorf("new rpc provider: %w", err)
	}

	return subscribeAndMeasure(ctx, cs, wsEndpoint)
}

func subscribeAndMeasure(ctx context.Context, cs *client.RpcProvider, wsURL string) ([]*client.Stat, error) {
	dial, err := ethclient.Dial(wsURL)
	if err != nil {
		return nil, fmt.Errorf("dial failed: %w", err)
	}
	defer dial.Close()

	headers := make(chan *types.Header)
	sub, err := dial.SubscribeNewHead(ctx, headers)
	if err != nil {
		return nil, fmt.Errorf("subscribe failed: %w", err)
	}
	defer sub.Unsubscribe()

	var (
		stats []*client.Stat
		mutex sync.Mutex
		wg    sync.WaitGroup
		count int
	)

	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			return nil, ctx.Err()
		case err := <-sub.Err():
			wg.Wait()
			return nil, err
		case header := <-headers:
			count++
			wg.Add(1)
			go func(h *types.Header) {
				defer wg.Done()
				_, _, _, stat := cs.Retrieve(h)
				mutex.Lock()
				stats = append(stats, stat)
				mutex.Unlock()
			}(header)
			if count >= TotalBlockCount {
				wg.Wait()
				return stats, nil
			}
		}
	}
}

func fetchAndMeasure(ctx context.Context, cs *client.RpcProvider, rpcURL string) ([]*client.Stat, error) {
	dial, err := ethclient.Dial(rpcURL)
	if err != nil {
		return nil, fmt.Errorf("dial failed: %w", err)
	}
	defer dial.Close()

	var (
		stats []*client.Stat
		mutex sync.Mutex
		wg    sync.WaitGroup
		count int
	)

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var latest int64
	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			return nil, ctx.Err()
		case <-ticker.C:
			// 获取最新区块
			header, err := dial.HeaderByNumber(ctx, nil) // nil = latest
			if err != nil {
				continue
			}
			if latest == header.Number.Int64() {
				continue
			}
			latest = header.Number.Int64()

			count++
			wg.Add(1)
			go func(h *types.Header) {
				defer wg.Done()

				// 通过 BlockByNumber 获取完整区块
				block, err := dial.BlockByNumber(ctx, h.Number)
				if err != nil {
					return
				}

				_, _, _, stat := cs.Retrieve(block.Header())
				mutex.Lock()
				stats = append(stats, stat)
				mutex.Unlock()
			}(header)

			if count >= 200 {
				wg.Wait()
				return stats, nil
			}
		}
	}
}
