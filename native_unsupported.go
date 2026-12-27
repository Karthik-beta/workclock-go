// SPDX-FileCopyrightText: 2026 Karthik P
// SPDX-License-Identifier: MIT

//go:build !((windows && amd64) || (cgo && ((linux && !android && (amd64 || arm64)) || (darwin && !ios && arm64))))

package workclock

import "unsafe"

// Stops the build with a name that says why. See Platforms in README.md.
var _ = workclock_needs_windows_amd64_or_cgo_on_linux_amd64_linux_arm64_or_darwin_arm64

func loadLibrary() (uint32, error) { return 0, nil }

func newSchedule([]byte) (unsafe.Pointer, string) { return nil, "" }

func callLibrary(unsafe.Pointer, []byte) string { return "" }

func freeSchedule(unsafe.Pointer) {}
