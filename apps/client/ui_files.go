package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"gioui.org/x/explorer"
	"golang.org/x/image/draw"

	tox "github.com/TokTok/go-toxcore-c"
)

// maxThumbnail sets the maximum chat image dimension in pixels.
const maxThumbnail = 480

// A fileButton is a button of a file in a chat.
type fileButton struct {
	msg    int64
	action fileAction
}

// UI-only file actions for completed files (not sent to core).
const (
	fileSave fileAction = -1 - iota
	fileOpen
)

// A thumbnail is a picture in a chat, small.
type thumbnail struct {
	img paint.ImageOp
	// ok is unset while the picture loads, and when it isn't one.
	ok bool
}

// post schedules f on the UI goroutine before the next frame.
func (u *ui) post(f func()) {
	u.postMu.Lock()
	u.posted = append(u.posted, f)
	u.postMu.Unlock()
	u.invalidate()
}

// runPosted runs the functions that goroutines posted.
func (u *ui) runPosted() {
	u.postMu.Lock()
	posted := u.posted
	u.posted = nil
	u.postMu.Unlock()
	for _, f := range posted {
		f()
	}
}

// report tells the user about an error from a goroutine.
func (u *ui) report(err error) {
	if err == nil || err == explorer.ErrUserDecline {
		return
	}
	log.Print(err)
	u.post(func() { u.notice = err.Error() })
}

// fileName extracts the base filename from r when available.
func fileName(r io.Reader) string {
	if f, ok := r.(interface{ Name() string }); ok && f.Name() != "" {
		return filepath.Base(f.Name())
	}
	return "file"
}

// choose asks the user for a file with one of the extensions, or any, and
// gives it to use on a goroutine.
func (u *ui) choose(use func(name string, r io.Reader) error, extensions ...string) {
	ex := u.explorer
	if ex == nil {
		return
	}
	go func() {
		r, err := ex.ChooseFile(extensions...)
		if err != nil {
			u.report(err)
			return
		}
		defer r.Close()
		u.report(use(fileName(r), r))
	}()
}

// attach asks the user for a file and sends it to the friend.
func (u *ui) attach(id chatID) {
	c := u.core
	u.choose(func(name string, r io.Reader) error { return c.sendFile(id, name, r) })
}

// save prompts for a destination and copies the file there.
func (u *ui) save(m message) {
	ex := u.explorer
	if ex == nil {
		return
	}
	path := u.core.filePath(m.id)
	go func() {
		in, err := os.Open(path)
		if err != nil {
			u.report(err)
			return
		}
		defer in.Close()
		out, err := ex.CreateFile(m.file.name)
		if err != nil {
			u.report(err)
			return
		}
		_, err = io.Copy(out, in)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		u.report(err)
	}()
}

// openFile opens a received file with the default system app.
func (u *ui) openFile(m message) {
	c := u.core
	go func() {
		path, err := c.namedFile(m.id, m.file.name)
		if err == nil {
			err = u.home.plat.openFile(path)
		}
		u.report(err)
	}()
}

// chooseAvatar lets the user pick an image and sets it as the avatar.
func (u *ui) chooseAvatar() {
	c := u.core
	u.choose(func(_ string, r io.Reader) error {
		data, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		return c.setAvatar(data)
	}, pictureExtensions...)
}

// Supported image file extensions for inline display.
var pictureExtensions = []string{".png", ".jpg", ".jpeg", ".gif"}

// isPicture reports whether name has a supported image extension.
func isPicture(name string) bool {
	return slices.Contains(pictureExtensions, strings.ToLower(filepath.Ext(name)))
}

// thumbnail returns the cached thumbnail for an image message, loading it
// lazily.
func (u *ui) thumbnail(m message) thumbnail {
	if t := u.thumbnails[m.id]; t != nil {
		return *t
	}
	t := new(thumbnail)
	u.thumbnails[m.id] = t
	path := u.core.filePath(m.id)
	go func() {
		data, err := os.ReadFile(path)
		if err != nil {
			return
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return
		}
		op := paint.NewImageOp(shrink(img, maxThumbnail))
		u.post(func() { t.img, t.ok = op, true })
	}()
	return *t
}

// shrink scales a picture down to fit in a square.
func shrink(img image.Image, side int) image.Image {
	b := img.Bounds()
	if b.Dx() <= side && b.Dy() <= side {
		return img
	}
	w, h := side, b.Dy()*side/b.Dx()
	if b.Dy() > b.Dx() {
		w, h = b.Dx()*side/b.Dy(), side
	}
	small := image.NewNRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	draw.ApproxBiLinear.Scale(small, small.Bounds(), img, b, draw.Src, nil)
	return small
}

// fileStatus says how a file is doing.
func fileStatus(m message) string {
	f := m.file
	size := byteSize(f.size)
	switch f.state {
	case fileOffered:
		return size
	case fileActive:
		if f.done == 0 && !m.outgoing {
			return size + ", waiting for them"
		}
		if f.done == 0 {
			return size + ", waiting"
		}
		if f.size == tox.FileSizeUnknown || f.size == 0 {
			return byteSize(f.done)
		}
		return fmt.Sprintf("%s of %s", byteSize(f.done), size)
	case filePaused:
		return size + ", paused"
	case fileCancelled:
		return size + ", cancelled"
	}
	return size
}

// byteSize is a size for people to read.
func byteSize(n uint64) string {
	if n == tox.FileSizeUnknown {
		return "size not known"
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// layoutFile renders a file message along with its available action buttons.
func (u *ui) layoutFile(gtx layout.Context, id chatID, m message) layout.Dimensions {
	f := m.file
	var actions []fileAction
	switch f.state {
	case fileOffered:
		actions = []fileAction{fileAccept, fileCancel}
	case fileActive:
		actions = []fileAction{filePause, fileCancel}
	case filePaused:
		actions = []fileAction{fileResume, fileCancel}
	case fileDone:
		if opensFiles && !isLauncher(f.name) {
			actions = append(actions, fileOpen)
		}
		actions = append(actions, fileSave)
	}
	for _, a := range actions {
		if state(u.fileButtons, fileButton{m.id, a}).Clicked(gtx) {
			switch a {
			case fileSave:
				u.save(m)
			case fileOpen:
				u.openFile(m)
			default:
				u.core.fileDo(id, m.id, a)
			}
		}
	}

	children := []layout.FlexChild{}
	if f.state == fileDone && isPicture(f.name) {
		if t := u.thumbnail(m); t.ok {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					size := t.img.Size()
					w := min(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(size.X)), gtx.Dp(240))
					gtx.Constraints = layout.Exact(image.Pt(w, w*size.Y/max(size.X, 1)))
					return widget.Image{Src: t.img, Fit: widget.Contain}.Layout(gtx)
				})
			}))
		}
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := material.Body1(u.th, f.name)
			l.WrapPolicy = text.WrapGraphemes
			return l.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.caption(fileStatus(m)).Layout(gtx)
		}),
	)
	if f.state == fileActive && f.size != 0 && f.size != tox.FileSizeUnknown && f.done != 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(200)
				return material.ProgressBar(u.th, float32(f.done)/float32(f.size)).Layout(gtx)
			})
		}))
	}
	if len(actions) != 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			buttons := []layout.FlexChild{}
			for i, a := range actions {
				if i != 0 {
					buttons = append(buttons, layout.Rigid(layout.Spacer{Width: 8}.Layout))
				}
				buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					b := material.Button(u.th, state(u.fileButtons, fileButton{m.id, a}), fileActionLabel(a, m))
					b.TextSize = u.th.TextSize * 0.85
					b.Inset = layout.Inset{Top: 6, Bottom: 6, Left: 10, Right: 10}
					return b.Layout(gtx)
				}))
			}
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx, buttons...)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func fileActionLabel(a fileAction, m message) string {
	switch a {
	case fileAccept:
		return "Accept"
	case filePause:
		return "Pause"
	case fileResume:
		return "Resume"
	case fileCancel:
		if m.file.state == fileOffered {
			return "Decline"
		}
		return "Cancel"
	case fileOpen:
		return "Open"
	}
	return "Save"
}

// isLauncher detects desktop launcher files (.desktop) so we never execute them
// on click.
func isLauncher(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".desktop")
}

// layoutAvatar draws a circular avatar, falling back to an initial on a
// key-derived colour.
func (u *ui) layoutAvatar(gtx layout.Context, a *avatar, name, key string, size unit.Dp) layout.Dimensions {
	px := gtx.Dp(size)
	dims := image.Pt(px, px)
	defer clip.Ellipse{Max: dims}.Push(gtx.Ops).Pop()
	if a != nil {
		img := u.avatarImage(a)
		gtx.Constraints = layout.Exact(dims)
		return widget.Image{Src: img, Fit: widget.Cover}.Layout(gtx)
	}
	paint.Fill(gtx.Ops, avatarColor(key))
	r, _ := utf8.DecodeRuneInString(name)
	gtx.Constraints = layout.Exact(dims)
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		l := material.Label(u.th, unit.Sp(float32(size)*0.45), string(unicode.ToUpper(r)))
		l.Color = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
		return l.Layout(gtx)
	})
}

// avatarImage returns the image to paint an avatar with, made once.
func (u *ui) avatarImage(a *avatar) paint.ImageOp {
	if img, ok := u.avatars[a]; ok {
		return img
	}
	img := paint.NewImageOp(a.image)
	u.avatars[a] = img
	return img
}

// avatarColor picks a deterministic colour for key.
func avatarColor(key string) color.NRGBA {
	colors := []color.NRGBA{
		{R: 0x5c, G: 0x6b, B: 0xc0, A: 0xff},
		{R: 0x26, G: 0xa6, B: 0x9a, A: 0xff},
		{R: 0xef, G: 0x6c, B: 0x00, A: 0xff},
		{R: 0x8e, G: 0x24, B: 0xaa, A: 0xff},
		{R: 0x00, G: 0x89, B: 0x7b, A: 0xff},
		{R: 0xd8, G: 0x1b, B: 0x60, A: 0xff},
	}
	h := 0
	for _, r := range key {
		h = h*31 + int(r)
	}
	return colors[(h%len(colors)+len(colors))%len(colors)]
}

// withDot draws a status dot over the corner of w.
func withDot(gtx layout.Context, c color.NRGBA, w layout.Widget) layout.Dimensions {
	dims := w(gtx)
	d, ring := gtx.Dp(14), gtx.Dp(2)
	at := dims.Size.Sub(image.Pt(d, d))
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff},
		clip.Ellipse{Min: at.Sub(image.Pt(ring, ring)), Max: at.Add(image.Pt(d+ring, d+ring))}.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, c, clip.Ellipse{Min: at, Max: at.Add(image.Pt(d, d))}.Op(gtx.Ops))
	return dims
}
