package main

import (
	"errors"
	"log"
	"sync/atomic"

	"gioui.org/app"
	"git.wow.st/gmp/jni"
)

// platform bridges into the Android Java code in android/java.
type platform struct {
	// Current Android view pointer (0 when detached).
	view atomic.Uintptr
}

// newPlatform creates the Android platform bridge. Notification taps launch the
// activity and deliver the URI as a URL event.
func newPlatform(func(uri string)) *platform { return &platform{} }

func (*platform) openFile(string) error { return errors.ErrUnsupported }

func (p *platform) notify(tag, title, text, uri string) {
	p.call("notify", "(Landroid/content/Context;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)V",
		func(env jni.Env, ctx jni.Object) []jni.Value {
			return []jni.Value{jni.Value(ctx), str(env, tag), str(env, title), str(env, text), str(env, uri)}
		})
}

func (p *platform) cancel(tag string) {
	p.call("cancel", "(Landroid/content/Context;Ljava/lang/String;)V",
		func(env jni.Env, ctx jni.Object) []jni.Value {
			return []jni.Value{jni.Value(ctx), str(env, tag)}
		})
}

// stayConnected keeps the app running while it's closed, or lets Android stop
// it.
func (p *platform) stayConnected(on bool) {
	p.call("stayConnected", "(Landroid/content/Context;Z)V",
		func(env jni.Env, ctx jni.Object) []jni.Value { return []jni.Value{jni.Value(ctx), jbool(on)} })
}

// viewEvent requests notification permission once the Android window is ready.
func (p *platform) viewEvent(e app.ViewEvent) {
	view := e.(app.AndroidViewEvent).View
	p.view.Store(view)
	if view == 0 {
		return
	}
	p.call("askForNotifications", "(Landroid/view/View;)V",
		func(jni.Env, jni.Object) []jni.Value { return []jni.Value{jni.Value(view)} })
}

// askForCall asks the user to let the app record sound, and with video use
// the camera.
func (p *platform) askForCall(video bool) {
	view := p.view.Load()
	if view == 0 {
		return
	}
	p.call("askForCall", "(Landroid/view/View;Z)V",
		func(jni.Env, jni.Object) []jni.Value { return []jni.Value{jni.Value(view), jbool(video)} })
}

// call calls a static method of chat.tox.gotox.Platform.
func (p *platform) call(method, signature string, args func(env jni.Env, ctx jni.Object) []jni.Value) {
	if err := callJava("Platform", method, signature, args); err != nil {
		log.Printf("Platform.%s: %v", method, err)
	}
}

// callJava calls a static void method of one of the app's Java classes.
func callJava(class, method, signature string, args func(env jni.Env, ctx jni.Object) []jni.Value) error {
	return jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		c, err := javaClass(env, class)
		if err != nil {
			return err
		}
		ctx := jni.Object(app.AppContext())
		return jni.CallStaticVoidMethod(env, c, jni.GetStaticMethodID(env, c, method, signature), args(env, ctx)...)
	})
}

// javaClass loads an app Java class from any thread (FindClass fails on native
// threads).
func javaClass(env jni.Env, name string) (jni.Class, error) {
	ctx := jni.Object(app.AppContext())
	return jni.LoadClass(env, jni.ClassLoaderFor(env, ctx), "chat.tox.gotox."+name)
}

func jbool(b bool) jni.Value {
	if b {
		return jni.TRUE
	}
	return jni.FALSE
}

func str(env jni.Env, s string) jni.Value { return jni.Value(jni.JavaString(env, s)) }
