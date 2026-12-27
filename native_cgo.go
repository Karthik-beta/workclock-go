// SPDX-FileCopyrightText: 2026 Karthik P
// SPDX-License-Identifier: MIT

//go:build (linux && !android && (amd64 || arm64)) || (darwin && !ios && arm64)

package workclock

/*
#cgo linux,amd64 LDFLAGS: ${SRCDIR}/libworkclock_ffi_linux_amd64.a
#cgo linux,arm64 LDFLAGS: ${SRCDIR}/libworkclock_ffi_linux_arm64.a
#cgo darwin,arm64 LDFLAGS: ${SRCDIR}/libworkclock_ffi_darwin_arm64.a
#cgo linux LDFLAGS: -lgcc_s -lutil -lrt -lpthread -lm -ldl -lc

#include <stddef.h>
#include <stdint.h>

typedef struct WorkclockSchedule WorkclockSchedule;
uint32_t workclock_abi_version(void);
char *workclock_schedule_new(const uint8_t *data, size_t len, WorkclockSchedule **out);
char *workclock_call(const WorkclockSchedule *handle, const uint8_t *data, size_t len);
void workclock_schedule_free(WorkclockSchedule *handle);
void workclock_buffer_free(char *buffer);
*/
import "C"

import "unsafe"

func loadLibrary() (uint32, error) {
	return uint32(C.workclock_abi_version()), nil
}

func newSchedule(document []byte) (unsafe.Pointer, string) {
	var handle *C.WorkclockSchedule
	text := takeText(C.workclock_schedule_new((*C.uint8_t)(&document[0]), C.size_t(len(document)), &handle))
	return unsafe.Pointer(handle), text
}

func callLibrary(handle unsafe.Pointer, request []byte) string {
	return takeText(C.workclock_call((*C.WorkclockSchedule)(handle), (*C.uint8_t)(&request[0]), C.size_t(len(request))))
}

func freeSchedule(handle unsafe.Pointer) {
	C.workclock_schedule_free((*C.WorkclockSchedule)(handle))
}

func takeText(buffer *C.char) string {
	defer C.workclock_buffer_free(buffer)
	return C.GoString(buffer)
}
