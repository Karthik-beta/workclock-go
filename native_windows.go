// SPDX-FileCopyrightText: 2026 Karthik P
// SPDX-License-Identifier: MIT

//go:build amd64

package workclock

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

//go:embed workclock_ffi_windows_amd64.dll
var library []byte

var procNew, procCall, procFree, procBufferFree *syscall.Proc

func loadLibrary() (uint32, error) {
	path, err := extractLibrary()
	if err != nil {
		return 0, fmt.Errorf("workclock: extract the native library: %w", err)
	}
	dll, err := loadDLL(path)
	if err != nil {
		return 0, fmt.Errorf("workclock: %w", err)
	}
	var procVersion *syscall.Proc
	for _, symbol := range []struct {
		name string
		proc **syscall.Proc
	}{
		{"workclock_abi_version", &procVersion},
		{"workclock_schedule_new", &procNew},
		{"workclock_call", &procCall},
		{"workclock_schedule_free", &procFree},
		{"workclock_buffer_free", &procBufferFree},
	} {
		if *symbol.proc, err = dll.FindProc(symbol.name); err != nil {
			return 0, fmt.Errorf("workclock: %w", err)
		}
	}
	version, _, _ := procVersion.Call()
	return uint32(version), nil
}

var loadLibraryEx = syscall.NewLazyDLL("kernel32.dll").NewProc("LoadLibraryExW")

// loadDLL looks for what the DLL imports only in the program's folder and the
// system's. syscall.LoadDLL would also search the current folder and PATH.
func loadDLL(path string) (*syscall.DLL, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	const searchDefaultDirs = 0x1000 // LOAD_LIBRARY_SEARCH_DEFAULT_DIRS
	handle, _, err := loadLibraryEx.Call(uintptr(unsafe.Pointer(name)), 0, searchDefaultDirs)
	if handle == 0 {
		return nil, fmt.Errorf("load %s: %w", path, err)
	}
	return &syscall.DLL{Name: path, Handle: syscall.Handle(handle)}, nil
}

// extractLibrary writes the DLL to the user's cache, because Windows loads
// libraries only from files. The name holds the hash, so versions do not clash.
func extractLibrary() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	// A relative path would be read from the current folder.
	if !filepath.IsAbs(cache) {
		return "", fmt.Errorf("the cache folder %q is not an absolute path", cache)
	}
	directory := filepath.Join(cache, "workclock-go")
	path := filepath.Join(directory, fmt.Sprintf("workclock_ffi-%x.dll", sha256.Sum256(library)))
	extracted := func() bool {
		data, err := os.ReadFile(path)
		return err == nil && bytes.Equal(data, library)
	}
	if extracted() {
		return path, nil
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(directory, "*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(library)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	// The rename fails if another process has already extracted and loaded the file.
	if err := os.Rename(file.Name(), path); err != nil && !extracted() {
		return "", err
	}
	return path, nil
}

func newSchedule(document []byte) (unsafe.Pointer, string) {
	var handle unsafe.Pointer
	address, _, _ := procNew.Call(
		uintptr(unsafe.Pointer(&document[0])), uintptr(len(document)), uintptr(unsafe.Pointer(&handle)))
	return handle, takeText(address)
}

func callLibrary(handle unsafe.Pointer, request []byte) string {
	address, _, _ := procCall.Call(
		uintptr(handle), uintptr(unsafe.Pointer(&request[0])), uintptr(len(request)))
	return takeText(address)
}

func freeSchedule(handle unsafe.Pointer) {
	procFree.Call(uintptr(handle))
}

func takeText(address uintptr) string {
	if address == 0 {
		return ""
	}
	defer procBufferFree.Call(address)
	// go vet rejects unsafe.Pointer(address), which is only wrong for Go memory.
	start := *(*unsafe.Pointer)(unsafe.Pointer(&address))
	length := 0
	for *(*byte)(unsafe.Add(start, length)) != 0 {
		length++
	}
	return string(unsafe.Slice((*byte)(start), length))
}
