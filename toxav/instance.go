package toxav

/*
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <tox/toxav.h>

extern void goToxavCall(uintptr_t av, uint32_t friend_number, bool audio_enabled, bool video_enabled);
extern void goToxavCallState(uintptr_t av, uint32_t friend_number, uint32_t state);
extern void goToxavAudioBitRate(uintptr_t av, uint32_t friend_number, uint32_t audio_bit_rate);
extern void goToxavVideoBitRate(uintptr_t av, uint32_t friend_number, uint32_t video_bit_rate);
extern void goToxavAudioReceiveFrame(uintptr_t av, uint32_t friend_number, int16_t *pcm, size_t sample_count,
                                     uint8_t channels, uint32_t sampling_rate);
extern void goToxavVideoReceiveFrame(uintptr_t av, uint32_t friend_number, uint16_t width, uint16_t height,
                                     uint8_t *y, uint8_t *u, uint8_t *v, int32_t ystride, int32_t ustride,
                                     int32_t vstride);

static void toxav_go_call(ToxAV *av, Tox_Friend_Number friend_number, bool audio_enabled, bool video_enabled,
                          void *user_data)
{
    goToxavCall((uintptr_t)user_data, friend_number, audio_enabled, video_enabled);
}

static void toxav_go_call_state(ToxAV *av, Tox_Friend_Number friend_number, uint32_t state, void *user_data)
{
    goToxavCallState((uintptr_t)user_data, friend_number, state);
}

static void toxav_go_audio_bit_rate(ToxAV *av, Tox_Friend_Number friend_number, uint32_t audio_bit_rate,
                                    void *user_data)
{
    goToxavAudioBitRate((uintptr_t)user_data, friend_number, audio_bit_rate);
}

static void toxav_go_video_bit_rate(ToxAV *av, Tox_Friend_Number friend_number, uint32_t video_bit_rate,
                                    void *user_data)
{
    goToxavVideoBitRate((uintptr_t)user_data, friend_number, video_bit_rate);
}

static void toxav_go_audio_receive_frame(ToxAV *av, Tox_Friend_Number friend_number, const int16_t pcm[],
                                         size_t sample_count, uint8_t channels, uint32_t sampling_rate,
                                         void *user_data)
{
    goToxavAudioReceiveFrame((uintptr_t)user_data, friend_number, (int16_t *)pcm, sample_count, channels,
                             sampling_rate);
}

static void toxav_go_video_receive_frame(ToxAV *av, Tox_Friend_Number friend_number, uint16_t width,
                                         uint16_t height, const uint8_t y[], const uint8_t u[], const uint8_t v[],
                                         int32_t ystride, int32_t ustride, int32_t vstride, void *user_data)
{
    goToxavVideoReceiveFrame((uintptr_t)user_data, friend_number, width, height, (uint8_t *)y, (uint8_t *)u,
                             (uint8_t *)v, ystride, ustride, vstride);
}

// Callbacks enqueue events for Iterate to return.
static void toxav_go_register(ToxAV *av, uintptr_t handle)
{
    void *user_data = (void *)handle;
    toxav_callback_call(av, toxav_go_call, user_data);
    toxav_callback_call_state(av, toxav_go_call_state, user_data);
    toxav_callback_audio_bit_rate(av, toxav_go_audio_bit_rate, user_data);
    toxav_callback_video_bit_rate(av, toxav_go_video_bit_rate, user_data);
    toxav_callback_audio_receive_frame(av, toxav_go_audio_receive_frame, user_data);
    toxav_callback_video_receive_frame(av, toxav_go_video_receive_frame, user_data);
}
*/
import "C"

import (
	"runtime/cgo"

	tox "github.com/TokTok/go-toxcore-c"
	"github.com/TokTok/go-toxcore-c/internal/handle"
)

type Av struct {
	tox *tox.Tox
	// Shared handle with Tox, because toxav calls into Tox and needs the same
	// mutex.
	h *handle.Handle
	// self is the cgo handle passed to C callbacks.
	self cgo.Handle

	// These are guarded by h.
	ptr    *C.ToxAV
	cancel func()
	// events buffers callback events collected during AV or Tox iteration.
	events []Event
}

func New(t *tox.Tox) (*Av, error) {
	h := handle.Of(t)
	p := (*C.Tox)(h.Lock())
	defer h.Unlock()
	var err C.Toxav_Err_New
	ptr := C.toxav_new(p, &err)
	if ptr == nil {
		return nil, toError[NewError](uint32(err))
	}
	av := &Av{tox: t, h: h, ptr: ptr}
	av.self = cgo.NewHandle(av)
	C.toxav_go_register(ptr, C.uintptr_t(av.self))
	av.cancel = h.BeforeClose(av.kill)
	return av, nil
}

// kill frees the AV. The caller holds the mutex.
func (av *Av) kill() {
	C.toxav_kill(av.ptr)
	av.ptr = nil
	av.self.Delete()
}

func (av *Av) Close() {
	av.h.LockOrNil()
	defer av.h.Unlock()
	if av.ptr == nil {
		return
	}
	av.cancel()
	av.kill()
}

// lock takes the Tox's mutex and returns the AV. The caller calls av.unlock.
func (av *Av) lock() *C.ToxAV {
	av.h.LockOrNil()
	if av.ptr == nil {
		av.h.Unlock()
		panic("toxav: use of a closed AV")
	}
	return av.ptr
}

func (av *Av) unlock() {
	av.h.Unlock()
}

// holds checks that a handle such as a tox.Friend belongs to the Tox of the
// AV, and that C hasn't given its number to something else. The caller holds
// the lock.
func (av *Av) holds(v any) bool {
	return handle.Holds(av.h, v)
}

func (av *Av) Tox() *tox.Tox {
	return av.tox
}

func (av *Av) Iterate() []Event {
	p := av.lock()
	defer av.unlock()
	C.toxav_iterate(p)
	events := av.events
	av.events = nil
	return events
}
