// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build windows

package report

import (
	"strings"
	"unsafe"
)

func uintptrOf[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }

func replaceFirst(s, old, new string) string { return strings.Replace(s, old, new, 1) }
