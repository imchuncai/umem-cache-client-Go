// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2025-2026, Shu De Zheng <imchuncai@gmail.com>. All Rights Reserved.

package client

import (
	"context"
	"crypto/tls"
	"errors"
	"net/netip"
	"sync/atomic"
	"time"

	"github.com/imchuncai/umem-cache-client-Go/proto"
)

func deadlineExceeded(deadline time.Time) bool {
	return time.Now().After(deadline)
}

type Cluster struct {
	proto.Cluster
	Leader netip.AddrPort
}

func (cluster *Cluster) threadNR(deadline time.Time, config *tls.Config) (n uint32, err error) {
	for _, m := range cluster.Machines {
		conf, err := AdminConfig(deadline, m.Addr.String(), config)
		if err == nil || deadlineExceeded(deadline) {
			return conf.ThreadNR, err
		}
	}
	return 0, errors.New("request threadNR failed")
}

func (cluster *Cluster) checkNewNodes(deadline time.Time, addresses []string, config *tls.Config) error {
	threadNR, err := cluster.threadNR(deadline, config)
	if err != nil {
		return err
	}

	return checkNewNodes(deadline, addresses, config, &threadNR)
}

type __ClusterClient struct {
	threadNR uint32
	config   Config

	curr atomic.Pointer[_ClusterClient]
	next atomic.Pointer[_ClusterClient]
}

func newCluster(addresses []string, config Config) (*__ClusterClient, error) {
	if len(addresses) == 0 {
		return nil, errors.New("empty addresses")
	}

	err := config.check()
	if err != nil {
		return nil, err
	}

	deadline := config.deadline()
	cluster, authority, err := clusterAuthority(deadline, addresses, config.TLSConfig)
	if err != nil {
		return nil, err
	}

	threadNR, err := cluster.threadNR(deadline, config.TLSConfig)
	if err != nil {
		return nil, err
	}

	curr := &_ClusterClient{
		nil,
		newAuthority(authority),
		cluster,
		newMembers(cluster.Machines, threadNR, config),
	}
	c := &__ClusterClient{threadNR: threadNR, config: config}
	c.curr.Store(curr)
	c.next.Store(curr)
	return c, nil
}

func (c *__ClusterClient) rebuild(client *_ClusterClient) <-chan struct{} {
	ch := make(chan struct{})
	next := &_ClusterClient{updating: ch}
	if !c.next.CompareAndSwap(client, next) {
		return c.next.Load().updating
	}

	go func() {
		next.Init(client, c.threadNR, c.config)
		if !c.curr.CompareAndSwap(client, next) {
			next.Close()
		}
		close(ch)
	}()
	return ch
}

func (c *__ClusterClient) do(f func(ctx context.Context, deadline time.Time, client *_ClusterClient) error) error {
	deadline := c.config.deadline()
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()

	for {
		client := c.curr.Load()
		if client == nil {
			return errors.New("cluster is closed")
		}

		err := f(ctx, deadline, client)
		if err == nil || errors.Is(err, proto.ErrClientSide) {
			return err
		}

		select {
		case <-ctx.Done():
			return err
		case <-c.rebuild(client):
		}
	}
}

// Note: get is guaranteed called at most once
func (c *__ClusterClient) GetOrSet(key []byte, get proto.FallbackGetFunc) (val []byte, err error) {
	h1, h2 := murmurHash3_x64_128(key, 74)
	err = c.do(func(ctx context.Context, deadline time.Time, client *_ClusterClient) error {
		val, err = client.GetOrSet(ctx, deadline, c.threadNR, key, h1, h2, get)
		return err
	})
	return
}

func (c *__ClusterClient) Del(key []byte) error {
	h1, h2 := murmurHash3_x64_128(key, 74)
	return c.do(func(ctx context.Context, deadline time.Time, client *_ClusterClient) error {
		return client.Del(ctx, deadline, c.threadNR, key, h1, h2)
	})
}

func (c *__ClusterClient) Cluster() (cluster Cluster, err error) {
	err = c.do(func(ctx context.Context, deadline time.Time, client *_ClusterClient) error {
		cluster, err = client.Cluster(ctx, deadline)
		return err
	})
	return
}

func (c *__ClusterClient) Close() {
	client := c.curr.Swap(nil)
	if client != nil {
		client.Close()
	}
}
