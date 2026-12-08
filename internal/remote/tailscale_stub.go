// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build notailscale

package remote

import (
	"errors"
	"net/http"
)

const tailscaleAvailable = false

func startTailscale(dir, hostname, authKey string, handler http.Handler) (tsRunner, error) {
	return nil, errors.New("this build doesn't include Tailscale")
}
