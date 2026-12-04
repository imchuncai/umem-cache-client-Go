// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2025-2026, Shu De Zheng <imchuncai@gmail.com>. All Rights Reserved.

package client

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/imchuncai/umem-cache-client-Go/proto"
)

func verifyLeader(deadline time.Time, addrs []netip.AddrPort, config *tls.Config) error {
	for i := 0; i < len(addrs); i++ {
		addr := addrs[i]
		leader, err := AdminLeader(deadline, addr.String(), config)
		if err != nil {
			if deadlineExceeded(deadline) {
				return fmt.Errorf("request leader failed: %w", err)
			}

			i--
			continue
		}
		if leader != addrs[0] {
			return errors.New("cluster is not stable")
		}
	}
	return nil
}

func checkNewNodes(deadline time.Time, addresses []string, config *tls.Config, threadNR *uint32) error {
	for _, address := range addresses {
		conn, conf, err := proto.DialCache2(deadline, address, 0, config)
		if err != nil {
			return fmt.Errorf("dial %s thread 0 failed: %w", address, err)
		}
		defer conn.Close()

		if !conf.Raft {
			return fmt.Errorf("%s not built with RAFT", address)
		}
		if conf.JoinedCluster {
			return fmt.Errorf("%s has joined a cluster before", address)
		}
		if !conf.Admin {
			return fmt.Errorf("%s not using admin port", address)
		}
		if threadNR == nil {
			threadNR = &conf.ThreadNR
		} else if conf.ThreadNR != *threadNR {
			return fmt.Errorf("%s thread: %d want: %d", address, conf.ThreadNR, *threadNR)
		}

		stats := conn.Stats()
		if stats.Error != nil {
			return fmt.Errorf("request stats from %s thread 0 failed: %w", address, stats.Error)
		}
		if stats.Misses != 0 {
			return fmt.Errorf("%s is in using", address)
		}
		if stats.Connects-stats.Disconnects != 1 {
			return fmt.Errorf("%s is duplicate", address)
		}
	}
	return nil
}

func initCluster(deadline time.Time, leader string, addrs []netip.AddrPort, config *tls.Config) error {
	conn, err := proto.Dial(deadline, leader, config)
	if err != nil {
		return fmt.Errorf("dial initial leader failed: %w", err)
	}
	defer conn.Close()

	err = conn.InitCluster(deadline, addrs)
	if err != nil {
		return fmt.Errorf("proto init cluster failed: %w", err)
	}
	return nil
}

func AdminInitCluster(deadline time.Time, addresses []string, config *tls.Config) error {
	addrs, err := proto.ResolveAddresses(addresses)
	if err != nil {
		return fmt.Errorf("resolve addresses failed: %w", err)
	}

	err = checkNewNodes(deadline, addresses, config, nil)
	if err != nil {
		return err
	}

	const wrapper = "init cluster failed: %w, you should restart all machines before retry"

	err = initCluster(deadline, addresses[0], addrs, config)
	if err != nil {
		return fmt.Errorf(wrapper, err)
	}

	err = verifyLeader(deadline, addrs, config)
	if err != nil {
		return fmt.Errorf(wrapper, fmt.Errorf("verify leader failed: %w", err))
	}
	return nil
}

func adjustMachines(deadline time.Time, cluster Cluster, to []netip.AddrPort, config *tls.Config) ([]proto.Machine, error) {
	old := make(map[netip.AddrPort]proto.Machine)
	for i := range cluster.Machines {
		old[cluster.Machines[i].Addr] = cluster.Machines[i]
	}

	n := len(cluster.Machines)
	machines := make([]proto.Machine, n)
	var newAdded []string
	keep := 0
	for i := range n {
		if cluster.Machines[i].Addr.Compare(to[i]) == 0 {
			keep++
		}
		if m, ok := old[to[i]]; ok {
			machines[i] = m
			delete(old, to[i])
			continue
		}

		machines[i] = proto.NewInitialMachine(to[i])
		newAdded = append(newAdded, to[i].String())
	}
	if keep == n {
		return nil, errors.New("the cluster is already the requested")
	}
	if keep < n/2 {
		return nil, errors.New("change majority members is not allowed")
	}

	err := cluster.checkNewNodes(deadline, newAdded, config)
	if err != nil {
		return nil, err
	}
	return machines, nil
}

func shrinkMachines(cluster Cluster, to []netip.AddrPort) ([]proto.Machine, error) {
	n := len(to)
	for i := 0; i < n; i++ {
		if cluster.Machines[i].Addr != to[i] {
			return nil, errors.New("bad addresses")
		}
	}
	return cluster.Machines[:n], nil
}

func growMachines(deadline time.Time, cluster Cluster, to []netip.AddrPort, config *tls.Config) ([]proto.Machine, error) {
	n := len(cluster.Machines)
	machines := make([]proto.Machine, n*2)
	copy(machines, cluster.Machines)
	newAdded := make([]string, n)
	for i := 0; i < n; i++ {
		machines[n+i] = proto.NewInitialMachine(to[n+i])
		newAdded[i] = to[n+i].String()
		if cluster.Machines[i].Addr != to[i] {
			return nil, errors.New("bad addresses")
		}
	}

	err := cluster.checkNewNodes(deadline, newAdded, config)
	if err != nil {
		return nil, err
	}
	return machines, nil
}

// Note: we don't know wether the change is happened or not, caller should always check it.
func AdminChangeCluster(deadline time.Time, toAddresses []string, config *tls.Config) error {
	toAddrs, err := proto.ResolveAddresses(toAddresses)
	if err != nil {
		return fmt.Errorf("resolve to addresses failed: %w", err)
	}

	cluster, err := cluster(deadline, toAddresses, config)
	if err != nil {
		return err
	}

	var machines []proto.Machine
	switch len(toAddresses) {
	case len(cluster.Machines):
		machines, err = adjustMachines(deadline, cluster, toAddrs, config)
	case len(cluster.Machines) / 2:
		machines, err = shrinkMachines(cluster, toAddrs)
	case len(cluster.Machines) * 2:
		machines, err = growMachines(deadline, cluster, toAddrs, config)
	default:
		err = errors.New("bad addresses")
	}
	if err != nil {
		return err
	}

	conn, err := proto.Dial(deadline, cluster.Leader.String(), config)
	if err != nil {
		return fmt.Errorf("dial leader failed: %w", err)
	}
	defer conn.Close()

	err = conn.ChangeCluster(deadline, machines)
	if err != nil {
		return fmt.Errorf("change cluster failed: %w", err)
	}
	return nil
}

func AdminConfig(deadline time.Time, address string, config *tls.Config) (proto.Config, error) {
	conn, err := proto.Dial(deadline, address, config)
	if err != nil {
		return proto.Config{}, fmt.Errorf("dial failed: %w", err)
	}
	defer conn.Close()

	return conn.Config(deadline)
}

func AdminLeader(deadline time.Time, address string, config *tls.Config) (netip.AddrPort, error) {
	conn, err := proto.Dial(deadline, address, config)
	if err != nil {
		return netip.AddrPort{}, fmt.Errorf("dial failed: %w", err)
	}
	defer conn.Close()

	return conn.Leader(deadline)
}

func AdminCluster(deadline time.Time, address string, config *tls.Config) (proto.Cluster, error) {
	conn, err := proto.Dial(deadline, address, config)
	if err != nil {
		return proto.Cluster{}, fmt.Errorf("dial:%s failed: %w", address, err)
	}
	defer conn.Close()

	cluster, err := conn.Cluster(deadline)
	if err != nil {
		return proto.Cluster{}, fmt.Errorf("request cluster failed: %w", err)
	}
	return cluster, nil
}
