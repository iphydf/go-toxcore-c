package toxencryptsave

/*
#include <tox/toxencryptsave.h>
*/
import "C"

import (
	"runtime"
	"sync"
)

type PassKey struct {
	// mu keeps Close from freeing the key while it is in use.
	mu      sync.RWMutex
	ptr     *C.Tox_Pass_Key
	cleanup runtime.Cleanup
}

func newPassKey(ptr *C.Tox_Pass_Key, err C.Tox_Err_Key_Derivation) (*PassKey, error) {
	if ptr == nil {
		return nil, toError[KeyDerivationError](uint32(err))
	}
	pk := &PassKey{ptr: ptr}
	// A key nobody closed is freed when it is garbage.
	pk.cleanup = runtime.AddCleanup(pk, func(ptr *C.Tox_Pass_Key) { C.tox_pass_key_free(ptr) }, ptr)
	return pk, nil
}

func (pk *PassKey) Close() {
	pk.mu.Lock()
	defer pk.mu.Unlock()
	if pk.ptr == nil {
		return
	}
	pk.cleanup.Stop()
	C.tox_pass_key_free(pk.ptr)
	pk.ptr = nil
}

// lock returns the key. It stays usable until the caller calls pk.unlock.
func (pk *PassKey) lock() *C.Tox_Pass_Key {
	pk.mu.RLock()
	if pk.ptr == nil {
		pk.mu.RUnlock()
		panic("toxencryptsave: use of a closed PassKey")
	}
	return pk.ptr
}

func (pk *PassKey) unlock() {
	pk.mu.RUnlock()
}
