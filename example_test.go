// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2025-2026, Shu De Zheng <imchuncai@gmail.com>. All Rights Reserved.

package client

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log"
	"os"
	"sync"
	"time"
)

var exampleMu sync.RWMutex

func exampleClient() (Client, error) {
	cert, err := tls.LoadX509KeyPair("cert.pem", "key.pem")
	if err != nil {
		return nil, fmt.Errorf("load cert.pem and key.pem failed: %w", err)
	}

	caCert, err := os.ReadFile("ca-cert.pem")
	if err != nil {
		return nil, fmt.Errorf("read ca-cert.pem failed: %w", err)
	}
	caCertPool := x509.NewCertPool()
	caCertPool.AppendCertsFromPEM(caCert)

	// Note: set TLSConfig to nil if tls is not enabled
	config := Config{
		Timeout:           3 * time.Second,
		MaxConnsPerThread: 2,
		TLSConfig: &tls.Config{
			Certificates: []tls.Certificate{cert},
			RootCAs:      caCertPool,
		},
	}

	// Note: if you are running a umem-cache cluster, you can add more
	// addresses to improve fault tolerance.
	client, err := New(config, "[::1]:10047")
	if err != nil {
		return nil, fmt.Errorf("new umem-cache client failed: %v", err)
	}
	return client, nil
}

func ExampleClient_GetOrSet() {
	client, err := exampleClient()
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	fallbackGet := func(key []byte) ([]byte, error) {
		exampleMu.RLock()
		defer exampleMu.RUnlock()

		return []byte("umem-cache"), nil
	}

	val, err := client.GetOrSet([]byte("hello"), fallbackGet)
	fmt.Println(string(val), err)
	// Output: umem-cache <nil>
}

func ExampleClient_Del() {
	client, err := exampleClient()
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	// make sure the key will not be cached during the deletion
	exampleMu.Lock()
	defer exampleMu.Unlock()

	// you can now update or delete the key.

	// Note: it is recommended to delete the key as late as possible,
	// because if the key is in the cache, it can still serve the clients
	// during the updating.
	err = client.Del([]byte("hello"))
	fmt.Printf("%v\n", err)

	// Note: you have no reason to re-cache the key now, because if it is a
	// cold key, it may never be fetched, and if it is a hot key, it may
	// already have someone waiting on the lock to set it. If you insist to
	// do that, don't forget release the lock first.

	// Output:
	// <nil>
}
