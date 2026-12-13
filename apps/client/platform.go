package main

import "runtime"

// closesApps is set on platforms that close apps the user isn't using.
const closesApps = runtime.GOOS == "android"

// opensFiles is set on platforms where the app opens files in other apps.
const opensFiles = runtime.GOOS == "linux"
