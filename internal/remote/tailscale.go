// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build !notailscale

package remote

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"tailscale.com/tsnet"
)

const tailscaleAvailable = true

type tsnetRunner struct {
	srv    *tsnet.Server
	ln     net.Listener
	hs     *http.Server
	tlsLn  net.Listener
	tlsHS  *http.Server
	warmed sync.Once
}

func startTailscale(dir, hostname, authKey string, handler http.Handler) (tsRunner, error) {
	// Don't send Tailscale's debug logs to their servers.
	_ = os.Setenv("TS_NO_LOGS_NO_SUPPORT", "true")
	srv := &tsnet.Server{Dir: dir, Hostname: hostname, AuthKey: authKey, UserLogf: func(string, ...any) {}}
	if err := srv.Start(); err != nil {
		return nil, err
	}
	ln, err := srv.Listen("tcp", ":80")
	if err != nil {
		srv.Close()
		return nil, err
	}
	hs := &http.Server{Handler: handler, ReadHeaderTimeout: 20 * time.Second}
	go func() { _ = hs.Serve(ln) }()
	r := &tsnetRunner{srv: srv, ln: ln, hs: hs}
	// HTTPS too, with a real certificate Tailscale gets for this computer's .ts.net name. It only
	// works once HTTPS certificates are turned on for the tailnet (Tailscale admin console → DNS);
	// until then the plain http address keeps working on its own.
	if tln, err := srv.ListenTLS("tcp", ":443"); err == nil {
		r.tlsLn = tln
		r.tlsHS = &http.Server{Handler: handler, ReadHeaderTimeout: 20 * time.Second}
		go func() { _ = r.tlsHS.Serve(tln) }()
	}
	return r, nil
}

func (r *tsnetRunner) Close() {
	_ = r.hs.Close()
	if r.tlsHS != nil {
		_ = r.tlsHS.Close()
	}
	_ = r.srv.Close()
}

func (r *tsnetRunner) Status(ctx context.Context) (TSStatus, error) {
	lc, err := r.srv.LocalClient()
	if err != nil {
		return TSStatus{}, err
	}
	st, err := lc.StatusWithoutPeers(ctx)
	if err != nil {
		return TSStatus{}, err
	}
	out := TSStatus{State: st.BackendState, LoginURL: st.AuthURL}
	if st.BackendState == "NeedsLogin" && st.AuthURL == "" {
		_ = lc.StartLoginInteractive(ctx)
	}
	if st.Self != nil && st.Self.DNSName != "" {
		name := strings.TrimSuffix(st.Self.DNSName, ".")
		out.URL = "http://" + name
		if r.tlsLn != nil && hasCert(st.CertDomains, name) {
			out.HTTPS = true
			out.URL = "https://" + name
			out.PlainURL = "http://" + name
			// Get the certificate now, so the first visit doesn't wait for it.
			r.warmed.Do(func() {
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
					defer cancel()
					_, _, _ = lc.CertPair(ctx, name)
				}()
			})
		} else if st.BackendState == "Running" {
			out.HTTPSHint = "Turn on HTTPS certificates for your tailnet to get an https address: Tailscale admin console → DNS → HTTPS Certificates → Enable."
		}
	}
	if len(st.TailscaleIPs) > 0 {
		out.IP = st.TailscaleIPs[0].String()
	}
	if out.State == "" {
		return out, errors.New("Tailscale is still starting")
	}
	return out, nil
}

// hasCert reports whether Tailscale can get a certificate for name (HTTPS is on for the tailnet).
func hasCert(domains []string, name string) bool {
	for _, d := range domains {
		if strings.EqualFold(strings.TrimSuffix(d, "."), name) {
			return true
		}
	}
	return false
}
