package toxav

/*
#cgo pkg-config: toxcore
#include <stddef.h>
#include <stdint.h>
*/
import "C"

import "unsafe"

// cBytes points C at b's bytes for the duration of a call. toxav takes NULL for
// an empty array. A frame that is 1 pixel wide has empty chroma planes.
func cBytes(b []byte) *C.uint8_t {
	if len(b) == 0 {
		return nil
	}
	return (*C.uint8_t)(unsafe.Pointer(&b[0]))
}

// cInt16s points C at s's samples for the duration of a call. It gives NULL
// when there are none.
func cInt16s(s []int16) *C.int16_t {
	if len(s) == 0 {
		return nil
	}
	return (*C.int16_t)(unsafe.Pointer(&s[0]))
}

// countOf is how many whole runs of per there are in n things, as in
// pcm[sample_count * channels]. None for a per of 0.
func countOf(n, per int) int {
	if per <= 0 {
		return 0
	}
	return n / per
}
