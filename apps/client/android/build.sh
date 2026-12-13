#!/usr/bin/env bash
# Build the Go Tox APK without Gradle. gogio packages the Go code and Gio Java
# classes into an AAR, and this script adds the app manifest, Java sources, and
# resources.
#
#   android/build.sh ARCH OUT.apk
#
# ARCH is a gogio architecture (arm64, amd64, ...). Needs Go, a JDK, zip,
# ANDROID_HOME with platform 35, build-tools 35.0.0 and an NDK,
# TOXCORE_ANDROID and SQLCIPHER_ANDROID with the libraries for each ABI, plus
# curl and fonttools for the emoji font on the first run.
# Signs with KEYSTORE (password KEYSTORE_PASS), defaulting to the Android debug
# key (same as gogio). The APK is debuggable.
set -euo pipefail

arch=$1
out=$(realpath "$2")
here=$(cd "$(dirname "$0")" && pwd)
app=$(dirname "$here")
versionName=0.0.1
versionCode=2
sdk=35
# startForeground with a service type needs 29.
minSdk=29
platform=$ANDROID_HOME/platforms/android-$sdk
tools=$ANDROID_HOME/build-tools/35.0.0

case $arch in
arm64) abi=arm64-v8a ;;
amd64) abi=x86_64 ;;
arm) abi=armeabi-v7a ;;
386) abi=x86 ;;
*)
  echo "unknown ARCH $arch" >&2
  exit 1
  ;;
esac
export PKG_CONFIG_PATH=$TOXCORE_ANDROID/$abi/lib/pkgconfig
# go-sqlite3 uses SQLCipher instead of its own SQLite.
export CGO_CFLAGS="-O2 -g -DUSE_LIBSQLITE3 -I$SQLCIPHER_ANDROID/include"
export CGO_LDFLAGS="-L$SQLCIPHER_ANDROID/$abi -lsqlcipher"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# The emoji font isn't in the repository.
[ -f "$app/fonts/emoji.ttf" ] || "$app/fonts/emoji.sh"

(cd "$app" && go tool gogio -target android -buildmode archive \
  -arch "$arch" -minsdk "$minSdk" -appid chat.tox.gotox \
  -ldflags "-X main.version=$versionName" -o "$tmp/gio.aar" .)
mkdir "$tmp/aar"
(cd "$tmp/aar" && unzip -q ../gio.aar)

# Package app resources, Gio theme and launcher icon.
cp -r "$here/res" "$tmp/res"
cp -r "$tmp/aar/res/." "$tmp/res/"
mkdir -p "$tmp/res/drawable-nodpi"
cp "$app/appicon.png" "$tmp/res/drawable-nodpi/ic_launcher_layer.png"
"$tools/aapt2" compile --dir "$tmp/res" -o "$tmp/res.zip"
"$tools/aapt2" link -I "$platform/android.jar" \
  --manifest "$here/AndroidManifest.xml" --debug-mode \
  --min-sdk-version "$minSdk" --target-sdk-version "$sdk" \
  --version-code "$versionCode" --version-name "$versionName" \
  --java "$tmp/gen" -o "$tmp/app.apk" "$tmp/res.zip"

# Compile app Java, Gio Java, and any jars bundled with Go dependencies (gogio
# omits those from AARs).
mapfile -t sources < <(find "$here/java" "$tmp/gen" -name '*.java')
javac -source 17 -target 17 -classpath "$platform/android.jar:$tmp/aar/classes.jar" \
  -d "$tmp/classes" "${sources[@]}"
mapfile -t jars < <(cd "$app" && GOOS=android GOARCH="$arch" CGO_ENABLED=1 go list -deps -f '{{.Dir}}' . |
  while read -r dir; do find "$dir" -maxdepth 1 -name '*.jar'; done)
mapfile -t classes < <(find "$tmp/classes" -name '*.class')
# This d8 knows API levels up to 34: 26 has all the Java the code uses.
"$tools/d8" --lib "$platform/android.jar" --min-api 26 --output "$tmp" \
  "${classes[@]}" "$tmp/aar/classes.jar" "${jars[@]}"

# Package the compiled Go native libraries.
mv "$tmp/aar/jni" "$tmp/lib"
cp "$SQLCIPHER_ANDROID/$abi/libsqlcipher.so" "$tmp/lib/$abi/"
(cd "$tmp" && zip -q app.apk classes.dex && zip -qr app.apk lib)

"$tools/zipalign" -f 4 "$tmp/app.apk" "$tmp/aligned.apk"
"$tools/apksigner" sign \
  --ks "${KEYSTORE:-$HOME/.android/debug.keystore}" \
  --ks-pass "pass:${KEYSTORE_PASS:-android}" \
  --out "$out" "$tmp/aligned.apk"
