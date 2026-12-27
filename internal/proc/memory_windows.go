// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package proc

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procGlobalMemoryStatusEx    = kernel32.NewProc("GlobalMemoryStatusEx")
	procK32GetProcessMemoryInfo = kernel32.NewProc("K32GetProcessMemoryInfo")
)

// memoryStatusEx is Windows' MEMORYSTATUSEX.
type memoryStatusEx struct {
	Length, MemoryLoad                                                             uint32
	TotalPhys, AvailPhys, TotalPageFile, AvailPageFile, TotalVirtual, AvailVirtual uint64
	AvailExtendedVirtual                                                           uint64
}

// Memory is how much memory the computer has, and how much of it programs can still get, in bytes.
func Memory() (total, free int64, ok bool) {
	var m memoryStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	if r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0, 0, false
	}
	// AvailPageFile is what's left of what Windows has promised in memory and page file together.
	// When that runs out, asking for memory fails even if some looks free.
	return int64(m.TotalPhys), int64(min(m.AvailPhys, m.AvailPageFile)), true
}

// processMemoryCounters is Windows' PROCESS_MEMORY_COUNTERS.
type processMemoryCounters struct {
	Size, PageFaultCount                                     uint32
	PeakWorkingSet, WorkingSet                               uintptr
	PeakPagedPool, PagedPool, PeakNonPagedPool, NonPagedPool uintptr
	PagefileUsage, PeakPagefileUsage                         uintptr
}

// MemoryOf is how much of the computer's memory a process holds, which comes free when it ends.
func MemoryOf(pid int) int64 {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	var c processMemoryCounters
	c.Size = uint32(unsafe.Sizeof(c))
	if r, _, _ := procK32GetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.Size)); r == 0 {
		return 0
	}
	return int64(c.WorkingSet)
}
