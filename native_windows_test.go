// SPDX-FileCopyrightText: 2026 Karthik P
// SPDX-License-Identifier: MIT

//go:build amd64

package workclock

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestImportsNotLoadedFromCurrentFolder(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc is not installed")
	}
	current, elsewhere := t.TempDir(), t.TempDir()
	build := func(output, source string, libraries ...string) {
		file := output + ".c"
		if err := os.WriteFile(file, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
		args := append([]string{"-shared", "-o", output, file}, libraries...)
		if out, err := exec.Command(gcc, args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	planted := filepath.Join(current, "planted.dll")
	library := filepath.Join(elsewhere, "library.dll")
	build(planted, "__declspec(dllexport) int planted(void) { return 1; }")
	build(library, "int planted(void); __declspec(dllexport) int call(void) { return planted(); }", planted)
	t.Chdir(current)

	// The standard search finds the planted DLL, so the setup is sound.
	control, err := syscall.LoadDLL(library)
	if err != nil {
		t.Fatal(err)
	}
	control.Release()

	if dll, err := loadDLL(library); err == nil {
		dll.Release()
		t.Error("an imported DLL was loaded from the current folder")
	}
}

func TestRelativeCacheFolder(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("LocalAppData", "relative")
	if path, err := extractLibrary(); err == nil {
		t.Errorf("extracted to %s", path)
	}
}
