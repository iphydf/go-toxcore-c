package toxav_test

import (
	"fmt"
	"testing"

	tox "github.com/TokTok/go-toxcore-c"
	"github.com/TokTok/go-toxcore-c/internal/toxtest"
	"github.com/TokTok/go-toxcore-c/toxav"
)

func newAV(t *testing.T, x *tox.Tox) *toxav.Av {
	av, err := toxav.New(x)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(av.Close)
	return av
}

// iterate iterates the instances and their AVs once, giving each AV event to
// handle.
func iterate(t *testing.T, toxes []*tox.Tox, avs []*toxav.Av, handle func(av *toxav.Av, ev toxav.Event)) {
	toxtest.Iterate(t, toxes, func(*tox.Tox, tox.Event) bool { return false })
	for _, av := range avs {
		for _, ev := range av.Iterate() {
			handle(av, ev)
		}
	}
}

func TestCall(t *testing.T) {
	a, b, fa, fb := toxtest.Friends(t)
	avA, avB := newAV(t, a), newAV(t, b)
	toxes, avs := []*tox.Tox{a, b}, []*toxav.Av{avA, avB}

	if err := avA.Call(fa, 48, 1000); err != nil {
		t.Fatal(err)
	}
	answered := false
	toxtest.Until(t, func() bool {
		iterate(t, toxes, avs, func(av *toxav.Av, ev toxav.Event) {
			switch ev := ev.(type) {
			case *toxav.EventCall:
				if av != avB || ev.Friend != fb || !ev.AudioEnabled || !ev.VideoEnabled {
					t.Errorf("call %+v", ev)
				}
				if err := avB.Answer(ev.Friend, 48, 1000); err != nil {
					t.Fatal(err)
				}
			case *toxav.EventCallState:
				answered = av == avA && ev.Friend == fa && ev.State&toxav.FriendCallStateAcceptingA != 0
			}
		})
		return answered
	})

	pcm := make([]int16, 960) // 20 ms of mono at 48 kHz
	y, u, v := make([]byte, 64*48), make([]byte, 32*24), make([]byte, 32*24)
	gotAudio, gotVideo := false, false
	toxtest.Until(t, func() bool {
		if err := avA.AudioSendFrame(fa, pcm, 1, 48000); err != nil {
			t.Fatal(err)
		}
		if err := avA.VideoSendFrame(fa, 64, 48, y, u, v); err != nil {
			t.Fatal(err)
		}
		iterate(t, toxes, avs, func(av *toxav.Av, ev toxav.Event) {
			switch ev := ev.(type) {
			case *toxav.EventAudioReceiveFrame:
				gotAudio = av == avB && ev.Friend == fb && ev.Channels == 1 && ev.SamplingRate == 48000 && len(ev.Pcm) > 0
			case *toxav.EventVideoReceiveFrame:
				gotVideo = av == avB && ev.Width == 64 && ev.Height == 48 && len(ev.Y) == 64*48 && len(ev.U) == 32*24
			}
		})
		return gotAudio && gotVideo
	})

	if err := avA.AudioSetBitRate(fa, 64); err != nil {
		t.Fatal(err)
	}
	if err := avA.VideoSetBitRate(fa, 2000); err != nil {
		t.Fatal(err)
	}
	if err := avA.CallControl(fa, toxav.CallControlCancel); err != nil {
		t.Fatal(err)
	}
	if err := avA.AudioSendFrame(fa, pcm, 1, 48000); err != toxav.ErrSendFrameFriendNotInCall {
		t.Errorf("sending after hanging up: %v", err)
	}
	if err := avA.VideoSetBitRate(fa, 1000); err != toxav.ErrBitRateSetFriendNotInCall {
		t.Errorf("bit rate after hanging up: %v", err)
	}
}

func TestLifecycle(t *testing.T) {
	x := toxtest.New(t, nil)
	av := newAV(t, x)
	if _, err := toxav.New(x); err != toxav.ErrNewMultiple {
		t.Errorf("second AV: %v", err)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("short planes didn't panic")
			}
		}()
		av.VideoSendFrame(x.Friend(0), 64, 48, make([]byte, 10), nil, nil)
	}()

	x.Close()
	av.Close()
	defer func() {
		if recover() == nil {
			t.Error("an AV of a closed Tox didn't panic")
		}
	}()
	av.Iterate()
}

// Friend 0 of another instance is not friend 0 of a.
func TestFriendOfAnotherTox(t *testing.T) {
	a, b, fa, _ := toxtest.Friends(t)
	x := toxtest.New(t, nil)
	other, err := x.FriendAddNorequest(b.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	if other.Number() != fa.Number() {
		t.Fatalf("C gave number %v, not %v", other.Number(), fa.Number())
	}
	av := newAV(t, a)

	err = func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("panic: %v", r)
			}
		}()
		return av.Call(other, 48, 0)
	}()
	if err == nil {
		t.Error("called another instance's friend")
	}
}
