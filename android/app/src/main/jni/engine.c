/*
 * Connects Engine.kt to hev-socks5-tunnel. The engine's own JNI code reads its
 * settings from a file. This one passes them in memory, because the proxy
 * password is in them.
 */
#include <jni.h>
#include <stdlib.h>
#include <string.h>

#include "hev-main.h"

/*
 * Android looks for this function in the libraries this one depends on as well,
 * and the engine has one that wants a Java class of its own.
 */
JNIEXPORT jint
JNI_OnLoad (JavaVM *vm, void *reserved)
{
    (void)vm;
    (void)reserved;
    return JNI_VERSION_1_6;
}

/* Runs until stop() is called or the engine fails. */
JNIEXPORT jint JNICALL
Java_com_dragonuncaged_tetherutility_connect_Engine_run (JNIEnv *env, jobject self, jbyteArray config, jint tun)
{
    (void)self;
    jsize length = (*env)->GetArrayLength (env, config);
    unsigned char *text = malloc (length);
    if (!text)
        return -1;
    (*env)->GetByteArrayRegion (env, config, 0, length, (jbyte *)text);
    int result = hev_socks5_tunnel_main_from_str (text, length, tun);
    free (text);
    return result;
}

JNIEXPORT void JNICALL
Java_com_dragonuncaged_tetherutility_connect_Engine_stop (JNIEnv *env, jobject self)
{
    (void)env;
    (void)self;
    hev_socks5_tunnel_quit ();
}

/* Bytes sent and received by this phone's apps. */
JNIEXPORT jlongArray JNICALL
Java_com_dragonuncaged_tetherutility_connect_Engine_traffic (JNIEnv *env, jobject self)
{
    (void)self;
    size_t sent = 0, received = 0;
    hev_socks5_tunnel_stats (NULL, &sent, NULL, &received);
    jlong values[] = { (jlong)sent, (jlong)received };
    jlongArray result = (*env)->NewLongArray (env, 2);
    if (result)
        (*env)->SetLongArrayRegion (env, result, 0, 2, values);
    return result;
}
