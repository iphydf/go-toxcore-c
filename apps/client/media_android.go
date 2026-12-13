package main

/*
#include <jni.h>

static jsize array_length(JNIEnv *env, jarray a) {
	return (*env)->GetArrayLength(env, a);
}

static void get_bytes(JNIEnv *env, jbyteArray a, jsize n, void *buf) {
	(*env)->GetByteArrayRegion(env, a, 0, n, buf);
}
*/
import "C"

import (
	"errors"
	"io"
	"log"
	"slices"
	"sync"
	"unsafe"

	"gioui.org/app"
	"git.wow.st/gmp/jni"
)

// androidMedia is the sound and camera of android/java/.../Media.java.
type androidMedia struct{}

func newMedia() media { return androidMedia{} }

// Audio and camera callbacks invoked from Java threads.
var (
	mediaMu  sync.Mutex
	recorder func([]int16)
	camera   func(width, height int, y, u, v []byte)
)

// The camera thread reuses these buffers for the planes of each picture.
var planeBufs [3][]byte

//export Java_chat_tox_gotox_Media_recorded
func Java_chat_tox_gotox_Media_recorded(env *C.JNIEnv, class C.jclass, pcm C.jbyteArray) {
	n := int(C.array_length(env, C.jarray(pcm))) / 2
	if n == 0 {
		return
	}
	buf := make([]int16, n)
	C.get_bytes(env, pcm, C.jsize(n*2), unsafe.Pointer(&buf[0]))
	mediaMu.Lock()
	record := recorder
	mediaMu.Unlock()
	if record != nil {
		record(buf)
	}
}

//export Java_chat_tox_gotox_Media_captured
func Java_chat_tox_gotox_Media_captured(env *C.JNIEnv, class C.jclass, width, height C.jint, y, u, v C.jbyteArray) {
	for i, a := range []C.jbyteArray{y, u, v} {
		n := C.array_length(env, C.jarray(a))
		planeBufs[i] = grow(planeBufs[i], int(n))
		if n != 0 {
			C.get_bytes(env, a, n, unsafe.Pointer(&planeBufs[i][0]))
		}
	}
	mediaMu.Lock()
	frame := camera
	mediaMu.Unlock()
	if frame != nil {
		frame(int(width), int(height), planeBufs[0], planeBufs[1], planeBufs[2])
	}
}

// androidAudio plays on a goroutine that stays attached to Java for the
// call: attaching for each frame would cost more than playing it.
type androidAudio struct {
	frames  chan pcmFrame
	done    chan struct{}
	stopped chan struct{}
}

type pcmFrame struct {
	pcm            []int16
	channels, rate int
}

func (androidMedia) openAudio(record func([]int16)) (audioIO, error) {
	mediaMu.Lock()
	recorder = record
	mediaMu.Unlock()
	err := callJava("Media", "startAudio", "(Landroid/content/Context;)V",
		func(env jni.Env, ctx jni.Object) []jni.Value { return []jni.Value{jni.Value(ctx)} })
	if err != nil {
		stopRecording()
		return nil, err
	}
	a := &androidAudio{
		frames:  make(chan pcmFrame, 4),
		done:    make(chan struct{}),
		stopped: make(chan struct{}),
	}
	go a.player()
	return a, nil
}

// play copies the audio frame to the player or drops the frame if playback
// falls behind.
func (a *androidAudio) play(pcm []int16, channels, rate int) {
	if len(pcm) == 0 {
		return
	}
	f := pcmFrame{slices.Clone(pcm), channels, rate}
	select {
	case a.frames <- f:
	default:
	}
}

func (a *androidAudio) player() {
	defer close(a.stopped)
	err := jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		class, err := javaClass(env, "Media")
		if err != nil {
			return err
		}
		play := jni.GetStaticMethodID(env, class, "play", "([BII)V")
		for {
			var f pcmFrame
			select {
			case <-a.done:
				return nil
			case f = <-a.frames:
			}
			data := unsafe.Slice((*byte)(unsafe.Pointer(&f.pcm[0])), len(f.pcm)*2)
			arr := jni.NewByteArray(env, data)
			err := jni.CallStaticVoidMethod(env, class, play, jni.Value(arr), jni.Value(f.channels), jni.Value(f.rate))
			// Delete local JNI refs explicitly because this thread stays attached.
			jni.DeleteLocalRef(env, jni.Object(arr))
			if err != nil {
				return err
			}
		}
	})
	if err != nil {
		log.Printf("playing sound: %v", err)
	}
}

func (a *androidAudio) Close() error {
	close(a.done)
	<-a.stopped
	stopRecording()
	return callJava("Media", "stopAudio", "(Landroid/content/Context;)V",
		func(env jni.Env, ctx jni.Object) []jni.Value { return []jni.Value{jni.Value(ctx)} })
}

func stopRecording() {
	mediaMu.Lock()
	recorder = nil
	mediaMu.Unlock()
}

type androidCamera struct{}

func (androidMedia) openCamera(frame func(int, int, []byte, []byte, []byte)) (io.Closer, error) {
	mediaMu.Lock()
	camera = frame
	mediaMu.Unlock()
	var started bool
	err := jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		class, err := javaClass(env, "Media")
		if err != nil {
			return err
		}
		m := jni.GetStaticMethodID(env, class, "startCamera", "(Landroid/content/Context;)Z")
		started, err = jni.CallStaticBooleanMethod(env, class, m, jni.Value(app.AppContext()))
		return err
	})
	if err == nil && !started {
		err = errors.New("there's no camera, or the app may not use it")
	}
	if err != nil {
		androidCamera{}.Close()
		return nil, err
	}
	return androidCamera{}, nil
}

func (androidCamera) Close() error {
	mediaMu.Lock()
	camera = nil
	mediaMu.Unlock()
	return callJava("Media", "stopCamera", "()V", func(jni.Env, jni.Object) []jni.Value { return nil })
}
