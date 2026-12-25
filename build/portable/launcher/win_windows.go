//go:build windows

// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package main

import (
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	modUser32                    = syscall.NewLazyDLL("user32.dll")
	procMsgBoxW                  = modUser32.NewProc("MessageBoxW")
	modKernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procCreateToolhelp32Snapshot = modKernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW          = modKernel32.NewProc("Process32FirstW")
	procProcess32NextW           = modKernel32.NewProc("Process32NextW")
	procOpenProcess              = modKernel32.NewProc("OpenProcess")
	procQueryFullProcessImageW   = modKernel32.NewProc("QueryFullProcessImageNameW")
	procCloseHandle              = modKernel32.NewProc("CloseHandle")
)

const (
	mbOK                           = 0x00000000
	mbIconErr                      = 0x00000010
	th32csSnapProcess              = 0x00000002
	processQueryLimitedInformation = 0x00001000
	invalidHandleValue             = ^uintptr(0)
)

type processEntry32W struct {
	Size            uint32
	CntUsage        uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	CntThreads      uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [syscall.MAX_PATH]uint16
}

func showError(msg string) {
	title, _ := syscall.UTF16PtrFromString("Zen Browser Portable")
	text, _ := syscall.UTF16PtrFromString(msg)
	procMsgBoxW.Call(
		0,
		uintptr(unsafe.Pointer(text)),
		uintptr(unsafe.Pointer(title)),
		mbIconErr|mbOK,
	)
}

// waitForExeExit pauses briefly so a browser restarted by Backup Restore has
// time to spawn, then waits until no process is running from exePath.
func waitForExeExit(exePath string) {
	target := strings.ToLower(filepath.Clean(exePath))
	time.Sleep(2 * time.Second)
	for isExeRunning(target) {
		time.Sleep(1 * time.Second)
	}
}

func isExeRunning(targetLower string) bool {
	snap, _, _ := procCreateToolhelp32Snapshot.Call(th32csSnapProcess, 0)
	if snap == 0 || snap == invalidHandleValue {
		return false
	}
	defer procCloseHandle.Call(snap)

	var entry processEntry32W
	entry.Size = uint32(unsafe.Sizeof(entry))

	ret, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&entry)))
	for ret != 0 {
		if path := queryProcessPath(entry.ProcessID); path != "" {
			if strings.ToLower(filepath.Clean(path)) == targetLower {
				return true
			}
		}
		entry.Size = uint32(unsafe.Sizeof(entry))
		ret, _, _ = procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&entry)))
	}
	return false
}

func queryProcessPath(pid uint32) string {
	h, _, _ := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer procCloseHandle.Call(h)

	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	ret, _, _ := procQueryFullProcessImageW.Call(
		h,
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if ret == 0 || size == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:size])
}
