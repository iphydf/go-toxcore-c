# Go Tox

A Tox chat client for desktops and phones, built with
[Gio](https://gioui.org) on the binding in this repository. A wide window shows
the chat list and chat side by side; a narrow window (like a phone) shows one
page at a time.

It has chats with friends, files and avatars, groups (NGC) and old-style
conferences, and calls with friends, with video from a camera.

Profiles live in the app data directory (`~/.config/go-tox/profiles` on Linux),
or in a single directory passed via `-profile`. Every unlocked profile goes
online immediately and can be switched from the menu; password-protected
profiles connect once unlocked. Each profile stores `profile.tox` (encrypted
when a password is set) alongside `chats.db`, encrypted with SQLCipher using a
key derived from the profile secret key so chat history is as safe as the
profile.

## Desktop

The binding needs c-toxcore built with experimental headers
(`-DEXPERIMENTAL_API=ON`), and Gio needs the standard
[Linux dependencies](https://gioui.org/doc/install/linux). Calls require
libpulse (or PipeWire's PulseAudio server), and video requires a V4L2 webcam
with YUYV output. Notifications use the desktop notification server (clicking
opens the chat), and received files open with `xdg-open`.

go-sqlite3 contains plain SQLite, which can't encrypt the chats. Make it use
SQLCipher instead (`shell.nix` does this):

    export CGO_CFLAGS="-O2 -g -DUSE_LIBSQLITE3 $(pkg-config --cflags sqlcipher)"
    export CGO_LDFLAGS="$(pkg-config --libs sqlcipher)"
    go run . -profile /tmp/alice

## Android

`android/build.sh` builds the APK. gogio builds the Go code into an AAR, and the
script adds the app's manifest, Java and resources: a service that keeps Tox
connected while the app is closed, notifications for messages, friend requests
and calls, and the sound and camera for calls. The build tools and toxcore for
Android come from c-toxcore's Nix shell in `android/shell.nix`:

    nix-shell android/shell.nix --run 'android/build.sh arm64 go-tox.apk'

It signs with the Android debug key, or with `KEYSTORE` and `KEYSTORE_PASS`.
CI (`.github/workflows/android.yml`) builds the APK, signed with a debug key of
its own.

Use `appicon.png` as the app icon (`logo.svg` at 512×512, full-bleed for
Android adaptive icons).

## Emoji

Emoji rendering uses `fonts/emoji.ttf`, which `fonts/emoji.sh` builds from Noto
Color Emoji (licence in `fonts/LICENSE`), because system emoji fonts (such as
on Android) can be in formats Gio cannot render. Building the font requires
curl and fonttools. `android/build.sh` runs the script automatically if the
font is missing; for desktop builds, run it beforehand.

## Bootstrap nodes

The client starts from the nodes in `nodes.go`. Run `tools/update-nodes` before
a release to write the list again from nodes.tox.chat.
