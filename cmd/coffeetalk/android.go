// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package main

import (
	"context"
	"net"
	"os"
	"runtime"
	"time"
)

// fixAndroidNetwork: on Android this program runs as a plain Linux program, which has no
// /etc/resolv.conf to find a DNS server. Without one, model downloads can't look up
// huggingface.co. Fall back to public DNS (Cloudflare, then Google) in that case.
func fixAndroidNetwork() {
	if runtime.GOOS != "linux" && runtime.GOOS != "android" {
		return
	}
	if _, err := os.Stat("/etc/resolv.conf"); err == nil {
		return
	}
	servers := []string{"1.1.1.1:53", "8.8.8.8:53", "[2606:4700:4700::1111]:53"}
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 4 * time.Second}
			var last error
			for _, s := range servers {
				c, err := d.DialContext(ctx, network, s)
				if err == nil {
					return c, nil
				}
				last = err
			}
			return nil, last
		},
	}
	if os.Getenv("SSL_CERT_DIR") == "" {
		_ = os.Setenv("SSL_CERT_DIR", "/system/etc/security/cacerts")
	}
}
