// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package remote

import (
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

func TestPhoneGetsTheRealWiFiAddress(t *testing.T) {
	for _, c := range []struct {
		name  string
		addrs []lanAddr
		want  []string
	}{
		{"Windows with WSL, Hyper-V and a VPN", []lanAddr{
			{ip: "10.5.0.2", iface: "NordLynx"},
			{ip: "172.18.64.1", iface: "vEthernet (Default Switch)"},
			{ip: "172.27.32.1", iface: "vEthernet (WSL (Hyper-V firewall))"},
			{ip: "192.168.1.150", iface: "Wi-Fi", main: true},
		}, []string{"192.168.1.150"}},
		{"all traffic through a VPN", []lanAddr{
			{ip: "10.5.0.2", iface: "NordLynx", main: true},
			{ip: "192.168.1.150", iface: "Wi-Fi"},
		}, []string{"192.168.1.150"}},
		{"cable and Wi-Fi", []lanAddr{
			{ip: "192.168.1.20", iface: "Wi-Fi"},
			{ip: "192.168.1.30", iface: "Ethernet", main: true},
		}, []string{"192.168.1.30", "192.168.1.20"}},
		{"Hyper-V switch on the real network card", []lanAddr{
			{ip: "172.18.64.1", iface: "vEthernet (Default Switch)"},
			{ip: "192.168.1.150", iface: "vEthernet (External)", main: true},
		}, []string{"192.168.1.150"}},
		{"nothing better", []lanAddr{{ip: "172.18.64.1", iface: "vEthernet (Default Switch)"}}, []string{"172.18.64.1"}},
	} {
		sortAddrs(c.addrs)
		if got := addrIPs(phoneAddrs(c.addrs)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// CoffeeTalk starting in the tray before the Wi-Fi is connected must still end up listening on it.
func TestListensWhenTheNetworkComesUpLater(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetSetting("remote.lan.enabled", "1"); err != nil {
		t.Fatal(err)
	}
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	probe.Close()

	m := New(st, t.TempDir(), t.TempDir(), http.NotFoundHandler(), port)
	var mu sync.Mutex
	var now []lanAddr
	m.addrs = func() []lanAddr { mu.Lock(); defer mu.Unlock(); return slices.Clone(now) }
	m.ApplyLAN()
	m.watchLAN(10 * time.Millisecond)
	mu.Lock()
	now = []lanAddr{{ip: "127.0.0.1", iface: "Wi-Fi", main: true}}
	mu.Unlock()

	listening := func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return len(m.lan) == 1
	}
	for end := time.Now().Add(5 * time.Second); !listening() && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	if !listening() {
		t.Fatal("never listened on the network that came up later")
	}
	if s := m.Status().LAN; len(s.URLs) != 1 || s.Error != "" {
		t.Fatalf("status: %+v", s)
	}
	m.Stop()
	m.ApplyLAN()
	if listening() {
		t.Fatal("listening again after Stop")
	}
}
