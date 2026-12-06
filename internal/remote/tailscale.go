// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

//go:build !notailscale

package remote

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"

	"tailscale.com/tsnet"
)

const tailscaleAvailable = true

type tsnetRunner struct {
	srv *tsnet.Server
	ln  net.Listener
	hs  *http.Server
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
	hs := &http.Server{Handler: handler}
	go func() { _ = hs.Serve(ln) }()
	return &tsnetRunner{srv: srv, ln: ln, hs: hs}, nil
}

func (r *tsnetRunner) Close() {
	_ = r.hs.Close()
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
		out.URL = "http://" + strings.TrimSuffix(st.Self.DNSName, ".")
	}
	if len(st.TailscaleIPs) > 0 {
		out.IP = st.TailscaleIPs[0].String()
	}
	if out.State == "" {
		return out, errors.New("Tailscale is still starting")
	}
	return out, nil
}
