#pragma once
#include <jni.h>

// Each Android audio driver has its own translation-unit-local binding.
static JavaVM *audioVM;
static jclass audioClass;
static jmethodID audioMethod;

static void initAudio(JNIEnv *e, jclass cls, const char *name) {
    (*e)->GetJavaVM(e, &audioVM);
    audioClass = (*e)->NewGlobalRef(e, cls);
    audioMethod = (*e)->GetStaticMethodID(e, cls, name, "(IIIILjava/nio/ByteBuffer;)I");
}

static int audioCall(int op, int id, int rate, int channels, void *data, int size) {
    if (!audioVM || !audioMethod) return -5;
    JNIEnv *e;
    int status = (*audioVM)->GetEnv(audioVM, (void **)&e, JNI_VERSION_1_6);
    if (status == JNI_EDETACHED) {
        if ((*audioVM)->AttachCurrentThread(audioVM, &e, NULL) != JNI_OK) return -1;
    } else if (status != JNI_OK) return -1;
    jobject buf = data ? (*e)->NewDirectByteBuffer(e, data, size) : NULL;
    int result = -1;
    if (!data || buf) result = (*e)->CallStaticIntMethod(e, audioClass, audioMethod, op, id, rate, channels, buf);
    if ((*e)->ExceptionCheck(e)) {
        (*e)->ExceptionClear(e);
        result = -1;
    }
    if (buf) (*e)->DeleteLocalRef(e, buf);
    if (status == JNI_EDETACHED) (*audioVM)->DetachCurrentThread(audioVM);
    return result;
}
