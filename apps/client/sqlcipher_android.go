package main

/*
#include <jni.h>

// Define our own function, because Android would otherwise call the one in
// SQLCipher, which needs Java classes.
JNIEXPORT jint JNICALL JNI_OnLoad(JavaVM *vm, void *reserved) {
  return JNI_VERSION_1_6;
}
*/
import "C"
