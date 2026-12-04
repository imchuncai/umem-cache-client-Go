// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2026, Shu De Zheng <imchuncai@gmail.com>. All Rights Reserved.

package client

import (
	"crypto/tls"
	"fmt"
	"sync"
	"time"

	"github.com/imchuncai/umem-cache-client-Go/proto"
)

type StatsClient struct {
	conns   []*proto.CacheConn
	address string
	timeout time.Duration
	config  *tls.Config
}

// WARN: StatsClient is not thread safe.
func NewStatsClient(address string, timeout time.Duration, config *tls.Config) (*StatsClient, error) {
	deadline := time.Now().Add(timeout)
	conf, err := AdminConfig(deadline, address, config)
	if err != nil {
		return nil, fmt.Errorf("request config failed: %w", err)
	}

	return &StatsClient{
		make([]*proto.CacheConn, conf.ThreadNR),
		address,
		timeout,
		config,
	}, nil
}

func (c *StatsClient) Close() {
	for i := range c.conns {
		if c.conns[i] != nil {
			c.conns[i].Close()
			c.conns[i] = nil
		}
	}
}

func (c *StatsClient) Stats() []proto.Stats {
	deadline := time.Now().Add(c.timeout)
	stats := make([]proto.Stats, len(c.conns))
	var wg sync.WaitGroup
	wg.Add(len(c.conns))
	for i := range c.conns {
		go func() {
			defer wg.Done()

			if c.conns[i] != nil {
				err := c.conns[i].SetDeadline(deadline)
				if err == nil {
					stats[i] = c.conns[i].Stats()
					if stats[i].Error == nil {
						return
					}
				}

				c.conns[i].Close()
			}

			var err error
			c.conns[i], err = proto.DialCache(deadline, c.address, uint32(i), c.config)
			if err != nil {
				stats[i].Error = fmt.Errorf("dial thread %d failed: %w", i, err)
				return
			}

			stats[i] = c.conns[i].Stats()
			if stats[i].Error != nil {
				c.conns[i].Close()
				c.conns[i] = nil
			}
		}()
	}
	wg.Wait()
	return stats
}
