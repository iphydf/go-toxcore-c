package toxencryptsave

/*
#cgo pkg-config: toxcore
#include <stdint.h>
*/
import "C"

import "unsafe"

// Non-null dummy byte for empty slices, because toxencryptsave rejects NULL
// unless a parameter is marked _Nullable.
var empty C.uint8_t

// cBytes returns a C pointer into b during a cgo call.
func cBytes(b []byte) *C.uint8_t {
	if len(b) == 0 {
		return &empty
	}
	return (*C.uint8_t)(unsafe.Pointer(&b[0]))
}

// cOut points C at b as an output buffer.
func cOut(b []byte) *C.uint8_t {
	return (*C.uint8_t)(unsafe.Pointer(&b[0]))
}
