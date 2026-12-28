// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build !windows

package anywhere

// Manager does nothing outside Windows.
type Manager struct{ OnDictated func() }

// New returns nil outside Windows: there's nothing to turn on.
func New(Brain) *Manager { return nil }

// Apply does nothing outside Windows.
func (m *Manager) Apply(Settings) Problems { return Problems{} }

// Problems is always empty outside Windows.
func (m *Manager) Problems() Problems { return Problems{} }

// CopyLast does nothing outside Windows.
func (m *Manager) CopyLast() {}

// Stop does nothing outside Windows.
func (m *Manager) Stop() {}
