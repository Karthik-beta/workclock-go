# workclock for Go

A Go binding for [workclock](https://github.com/Karthik-beta/workclock):
business-time arithmetic over working hours, breaks, holidays and time zones.
It needs Go 1.26 or later and has no Go dependencies.

**Not released yet.** No version is tagged, and the native library is not in
this repository, so `go get` fetches the source but the build stops at the
missing library file. Until the first release, [build it yourself](#develop).

```go
package main

import (
	"fmt"
	"log"
	"time"

	workclock "github.com/Karthik-beta/workclock-go"
)

func main() {
	schedule, err := workclock.ParseSchedule([]byte(`{"spec":1,"schedule":{"type":"rules","zone":"Europe/London",
		"workdays":[{"start":"09:00","end":"17:00","days":["mon","tue","wed","thu","fri"]}]}}`))
	if err != nil {
		log.Fatal(err)
	}
	defer schedule.Close()

	friday := time.Date(2026, 1, 9, 16, 0, 0, 0, time.UTC)
	due, err := schedule.Add(friday, 4*time.Hour)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(due) // 2026-01-12 12:00:00 +0000 UTC
}
```

Write the import path with the capital `K`. Go module paths are
case-sensitive.

Schedules are documents in
[schedule format v1](https://github.com/Karthik-beta/workclock/blob/v0.5.0/spec/schedule-v1.md),
including combined schedules. `ExpandHolidays` takes one recurring holiday
group.

**A group's `years` is an inclusive `[first, last]` range, not a list of
years.** `"years":[2026,2030]` means 2026, 2027, 2028, 2029 and 2030, and a
single year is `[2026,2026]`. The same holds for groups inside a schedule
document. The Python and JavaScript packages' `expand` takes individual years.

A `Schedule` can be shared between goroutines. `Close` waits for running
calls, and a schedule that is never closed is freed after it becomes
unreachable.

## Errors

Each error code of the
[C ABI](https://github.com/Karthik-beta/workclock/blob/v0.5.0/spec/contract-v1.md#errors)
is a constant of type `workclock.Error`, such as `workclock.ErrOutOfRange`, for
`errors.Is`. `errors.As` with a `workclock.Error` gives the code. A closed
schedule returns `workclock.ErrClosed`.

## Precision and range

- The C library counts amounts of time in seconds, and the pinned version does
  not support fractions of a second.
- `Between` returns whole seconds, truncated toward zero.
- `Add` and `Sub` take whole seconds. Any other duration returns
  `ErrInvalidValue` instead of being rounded.
- The last instant is within the second `9999-12-30T22:00:00Z`, fractions
  included.
- A `time.Duration` holds about 292 years. A longer `Between` returns
  `ErrOutOfRange`, and a longer `Add` or `Sub` takes more than one call.
- Go has no calendar date type, so dates are `workclock.Date`, which has no
  time zone.

## Platforms

| Platform | How the library is used | Needs |
| --- | --- | --- |
| Linux x86_64 and arm64, glibc 2.35 or later | linked statically through cgo | a C compiler to build, `libgcc_s.so.1` to run |
| macOS arm64 | linked statically through cgo | Xcode command line tools to build |
| Windows x86_64 | DLL embedded in the program, loaded through `syscall` | the Visual C++ runtime to run |

Other platforms, such as Intel Macs and Windows on Arm, do not build, and
neither does Linux or macOS with `CGO_ENABLED=0`, which is Go's default when
cross-compiling or when it finds no C compiler. The compiler then reports an
undefined name starting with `workclock_needs_`. Alpine Linux and other musl
systems are not supported either, and fail when linking.

The library is never looked up in the current folder or `PATH`. Its ABI version
is checked before the first call.

Why it works this way:

- On Linux and macOS, loading a shared library needs cgo anyway. A static one
  adds no file to ship with the program. The system libraries it needs are
  listed in `native_cgo.go`.
- On Windows, cgo uses a MinGW toolchain, but the static library is built with
  MSVC. The DLL avoids mixing them, and Windows builds need no C compiler.
- Windows loads DLLs only from files, so the first use writes the embedded DLL
  to `%LocalAppData%\workclock-go`, under a name that contains its SHA-256 hash.
  An existing file is compared with the embedded copy before it is loaded, and
  the DLL's own imports come only from the program's folder and the system's.
  Policies that block DLLs in user folders block this too.
- The library files belong next to the Go files, not in a subfolder, because
  `go mod vendor` leaves out folders without Go files.

A program that links another Rust static library may fail to link on Linux or
macOS because both contain the Rust runtime.

## Develop

The tests use a library built from a workclock checkout. Copy it here under the
name for your platform, which Git ignores:

| Platform | Built file | Name here |
| --- | --- | --- |
| Linux x86_64 | `libworkclock_ffi.a` | `libworkclock_ffi_linux_amd64.a` |
| Linux arm64 | `libworkclock_ffi.a` | `libworkclock_ffi_linux_arm64.a` |
| macOS arm64 | `libworkclock_ffi.a` | `libworkclock_ffi_darwin_arm64.a` |
| Windows x86_64 | `workclock_ffi.dll` | `workclock_ffi_windows_amd64.dll` |

```sh
git clone --branch v0.5.0 https://github.com/Karthik-beta/workclock
(cd workclock && cargo build -p workclock-ffi --locked)
cp workclock/target/debug/libworkclock_ffi.a libworkclock_ffi_linux_amd64.a
python3 workclock/tests/fixtures/conformance.py flatten conformance
CONFORMANCE_DIR="$PWD/conformance" go test -race -count=1 .
python3 workclock/tests/fixtures/conformance.py check \
  conformance/workclock-conformance.jsonl conformance/workclock-conformance.jsonl.transcript
```

Without `CONFORMANCE_DIR`, the replay is skipped. Go does not notice a changed
static library, so run `go clean -cache` after replacing one.

## Package

A release is a tag on this repository. The tagged commit has to contain the four
library files, which no commit does yet.

## Author

Made by [Karthik Parameshwara](https://github.com/Karthik-beta) ([karthik.nz](https://karthik.nz)). [Follow on GitHub](https://github.com/Karthik-beta) for more tools like this.
