package tox

/*
#include <stdint.h>
#include <tox/tox.h>
#include <tox/tox_events.h>

extern void goToxLog(uintptr_t handle, Tox_Log_Level level, char *file, uint32_t line, char *func, char *message);

static void tox_go_log(Tox *tox, Tox_Log_Level level, const char *file, uint32_t line, const char *func,
                       const char *message, void *user_data)
{
    goToxLog((uintptr_t)user_data, level, (char *)file, line, (char *)func, (char *)message);
}

static void tox_go_set_log(Tox_Options *options, uintptr_t handle)
{
    tox_options_set_log_callback(options, tox_go_log);
    tox_options_set_log_user_data(options, (void *)handle);
}
*/
import "C"

import (
	"runtime/cgo"
	"unsafe"

	"github.com/TokTok/go-toxcore-c/internal/handle"
)

type Tox struct {
	// h guards every call into toxcore, which isn't thread-safe.
	h *handle.Handle
	// log holds Options.LogCallback while toxcore can call it.
	log cgo.Handle
}

func init() {
	handle.Of = func(tox any) *handle.Handle { return tox.(*Tox).h }
	handle.Holds = func(h *handle.Handle, v any) bool {
		x, ok := v.(interface {
			root() *Tox
			valid(p *C.Tox) bool
		})
		return ok && x.root().h == h && x.valid((*C.Tox)(h.Pointer()))
	}
	handle.FriendAt = func(tox any, number uint32) any {
		t := tox.(*Tox)
		return t.friendAt((*C.Tox)(t.h.Pointer()), FriendNumber(number))
	}
}

func New(opts *Options) (*Tox, error) {
	if opts == nil {
		opts = DefaultOptions()
	}
	o, err := opts.toC()
	if err != nil {
		return nil, err
	}
	defer C.tox_options_free(o)
	var log cgo.Handle
	if opts.LogCallback != nil {
		log = cgo.NewHandle(opts.LogCallback)
		C.tox_go_set_log(o, C.uintptr_t(log))
	}

	var cerr C.Tox_Err_New
	p := C.tox_new(o, &cerr)
	if p == nil {
		deleteHandle(log)
		return nil, toError[NewError](uint32(cerr))
	}
	C.tox_events_init(p)
	return &Tox{h: handle.New(unsafe.Pointer(p)), log: log}, nil
}

func deleteHandle(h cgo.Handle) {
	if h != 0 {
		h.Delete()
	}
}

func (t *Tox) Close() {
	if t.h.Close(func(p unsafe.Pointer) { C.tox_kill((*C.Tox)(p)) }) {
		deleteHandle(t.log)
	}
}

// lock takes the mutex and returns the instance. The caller calls t.h.Unlock.
func (t *Tox) lock() *C.Tox {
	return (*C.Tox)(t.h.Lock())
}
