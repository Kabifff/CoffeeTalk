// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package remote

import (
	"net"
	"sort"
	"strings"
)

// lanAddr is one of this computer's private IPv4 addresses (like 192.168.1.20).
type lanAddr struct {
	ip    string
	iface string // the network adapter's name, like "Wi-Fi" or "vEthernet (WSL)"
	main  bool   // the address this computer uses to reach the internet
}

// lanAddrs lists the private addresses of the adapters that are up, the best one for a phone first.
func lanAddrs() []lanAddr {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	out := []lanAddr{}
	main := outboundIP()
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if ip := ipn.IP.To4(); ip != nil && ip.IsPrivate() {
				out = append(out, lanAddr{ip: ip.String(), iface: i.Name, main: ip.String() == main})
			}
		}
	}
	sortAddrs(out)
	return out
}

// outboundIP is the address this computer would use to reach the internet. Connecting a UDP socket
// only looks up the route; nothing is sent.
func outboundIP() string {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return ""
	}
	defer c.Close()
	if a, ok := c.LocalAddr().(*net.UDPAddr); ok {
		return a.IP.String()
	}
	return ""
}

// rank says how likely a phone on the same Wi-Fi can reach the address; lower is better.
func (a lanAddr) rank() int {
	name := strings.ToLower(a.iface)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(name, w) {
				return true
			}
		}
		return false
	}
	starts := func(words ...string) bool {
		for _, w := range words {
			if strings.HasPrefix(name, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("vpn", "nordlynx", "wireguard", "tailscale", "zerotier") || starts("tun", "tap", "wg", "utun", "ppp"):
		return 3 // a VPN, even when all traffic goes through it
	case a.main:
		return 0 // also a Hyper-V switch that shares the real network card
	case has("vethernet", "virtualbox", "vmware", "docker", "wsl") || starts("br-", "virbr", "veth", "vmnet", "vboxnet"):
		return 2 // only programs and virtual machines on this computer
	}
	return 1
}

func sortAddrs(l []lanAddr) {
	sort.Slice(l, func(i, j int) bool {
		if a, b := l[i].rank(), l[j].rank(); a != b {
			return a < b
		}
		return l[i].ip < l[j].ip
	})
}

// phoneAddrs keeps the addresses worth giving to a phone. CoffeeTalk still listens on the others
// (for programs in WSL or a virtual machine), and they're given out when there is nothing better.
func phoneAddrs(l []lanAddr) []lanAddr {
	out := []lanAddr{}
	for _, a := range l {
		if a.rank() < 2 {
			out = append(out, a)
		}
	}
	if len(out) == 0 {
		return l
	}
	return out
}

func addrIPs(l []lanAddr) []string {
	out := []string{}
	for _, a := range l {
		out = append(out, a.ip)
	}
	return out
}
