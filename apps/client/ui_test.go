package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"slices"
	"testing"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/TokTok/go-toxcore-c/internal/toxtest"
)

// twoProfiles launches profiles a and b and returns a UI on a plus both cores.
func twoProfiles(t *testing.T) (u *ui, a, b *core) {
	h := &home{base: t.TempDir(), plat: &platform{}, invalidate: func() {}, nodes: network(t)}
	t.Cleanup(h.close)
	for _, name := range []string{"b", "a"} {
		if err := h.open(name, ""); err != nil {
			t.Fatal(err)
		}
	}
	return newUI(h), h.sessions["a"].core, h.sessions["b"].core
}

// writePicture writes a small picture of one colour.
func writePicture(t *testing.T, path string, c color.Color) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for i := range 4 {
		img.Set(i%2, i/2, c)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// File actions stay in their profile when the user switches to another
// profile. The race detector checks the goroutines.
func TestFilesStayInTheirProfile(t *testing.T) {
	u, a, b := twoProfiles(t)
	u.openFile(message{id: 1, file: &file{name: "gone.txt"}})
	u.setCore(b)
	u.setCore(a)

	writePicture(t, a.filePath(1), color.White)
	writePicture(t, b.filePath(1), color.Black)
	m := message{id: 1, file: &file{name: "picture.png", state: fileDone}}
	loaded := func() bool {
		u.runPosted()
		return u.thumbnail(m).ok
	}
	toxtest.Until(t, loaded)
	inA := u.thumbnail(m).img
	u.setCore(b)
	toxtest.Until(t, loaded)
	if u.thumbnail(m).img == inA {
		t.Error("profile b shows profile a's picture")
	}
}

func TestPeopleText(t *testing.T) {
	if got := peopleText(100); got != "100 people" {
		t.Errorf("got %q", got)
	}
}

func TestScreenReadersGetMessages(t *testing.T) {
	var r input.Router
	gtx := layout.Context{
		Ops:         new(op.Ops),
		Source:      r.Source(),
		Constraints: layout.Exact(image.Pt(400, 800)),
	}
	newUI(&home{}).layoutMessage(gtx, chatView{}, message{text: "hello"}, false)
	r.Frame(gtx.Ops)
	if !slices.ContainsFunc(r.AppendSemantics(nil), func(n input.SemanticNode) bool {
		return n.Desc.Label == "hello"
	}) {
		t.Error("nothing says hello")
	}
}

// Open the chat with b, then the chat with c: b must see that the user
// stopped typing.
func TestTypingStopsWhenTheChatChanges(t *testing.T) {
	nodes := network(t)
	h := &home{base: t.TempDir(), plat: &platform{}, invalidate: func() {}, nodes: nodes}
	t.Cleanup(h.close)
	if err := h.open("a", ""); err != nil {
		t.Fatal(err)
	}
	a := &client{core: h.core()}
	b, c := start(t, t.TempDir(), nodes), start(t, t.TempDir(), nodes)
	befriend(t, a, b)
	befriend(t, a, c)
	typing := func() bool {
		f, _ := b.friend(a.tox.PublicKey())
		return f.friend.typing
	}

	u := newUI(h)
	u.openChat(friendChat(b.tox.PublicKey()))
	// Type in the chat with b.
	u.typing = true
	u.core.setTyping(u.chat, true)
	toxtest.Until(t, typing)
	u.openChat(friendChat(c.tox.PublicKey()))
	toxtest.Until(t, func() bool { return !typing() })
}
