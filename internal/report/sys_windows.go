// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build windows

package report

import (
	"fmt"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// SystemInfo describes the computer, like "Windows 11 Pro 24H2 (build 26100), windows/amd64, 16 CPU threads, 32 GB RAM".
func SystemInfo() string {
	v := windows.RtlGetVersion()
	name, display := "Windows", ""
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE); err == nil {
		if s, _, err := k.GetStringValue("ProductName"); err == nil {
			name = s
		}
		display, _, _ = k.GetStringValue("DisplayVersion")
		k.Close()
	}
	if v.BuildNumber >= 22000 { // Windows 11 still calls itself Windows 10 in the registry
		name = replaceFirst(name, "Windows 10", "Windows 11")
	}
	var mem struct {
		Length, MemoryLoad                                    uint32
		Total, Avail, TotalPage, AvailPage, TotalV, AvailV, X uint64
	}
	mem.Length = uint32(64)
	ram := ""
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
	if r, _, _ := proc.Call(uintptrOf(&mem)); r != 0 {
		ram = fmt.Sprintf(", %d GB RAM", (mem.Total+(1<<29))>>30)
	}
	return fmt.Sprintf("%s %s (build %d), %s%s", name, display, v.BuildNumber, goSystem(), ram)
}
