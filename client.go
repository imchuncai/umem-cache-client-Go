// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2025-2026, Shu De Zheng <imchuncai@gmail.com>. All Rights Reserved.

package client

import (
	"errors"
	"fmt"
	"math/bits"
	"sync"
	"time"

	"github.com/imchuncai/umem-cache-client-Go/proto"
)

type Client interface {
	GetOrSet(key []byte, get proto.FallbackGetFunc) ([]byte, error)
	Del(key []byte) error
	Cluster() (Cluster, error)
	Close()
}

// Note: Client is thread safe.
func New(config Config, addresses ...string) (Client, error) {
	err := config.check()
	if err != nil {
		return nil, err
	}

	if len(addresses) == 0 {
		return nil, errors.New("empty addresses")
	}

	if len(addresses) > 1 {
		return newCluster(addresses, config)
	}

	deadline := time.Now().Add(config.Timeout)
	conf, err := AdminConfig(deadline, addresses[0], config.TLSConfig)
	if err != nil {
		return nil, fmt.Errorf("request config failed: %w", err)
	}
	if conf.Raft {
		return newCluster(addresses, config)
	}

	return &_Client{
		timeout: config.Timeout,
		threads: newThreads(addresses[0], conf.ThreadNR, config),
	}, nil
}

type _Client struct {
	timeout time.Duration

	threads []thread
}

func (c *_Client) dispatch(key []byte) *thread {
	h1, _ := murmurHash3_x64_128(key, 74)
	hi, _ := bits.Mul64(h1, uint64(len(c.threads)))
	return &c.threads[hi]
}

func (c *_Client) deadline() time.Time {
	return time.Now().Add(c.timeout)
}

// Note: get is guaranteed called at most once
func (c *_Client) GetOrSet(key []byte, get proto.FallbackGetFunc) ([]byte, error) {
	return c.dispatch(key).GetOrSet(c.deadline(), key, get)
}

func (c *_Client) Del(key []byte) error {
	return c.dispatch(key).Del(c.deadline(), key)
}

func (c *_Client) Stats() []proto.Stats {
	deadline := c.deadline()
	stats := make([]proto.Stats, len(c.threads))
	var wg sync.WaitGroup
	wg.Add(len(c.threads))
	for i := range c.threads {
		go func() {
			stats[i] = c.threads[i].Stats(deadline)
			wg.Done()
		}()
	}
	wg.Wait()
	return stats
}

func (c *_Client) Cluster() (Cluster, error) {
	return Cluster{}, errors.New("not built with RAFT")
}

func (c *_Client) Close() {
	for i := range c.threads {
		c.threads[i].Close()
	}
}
