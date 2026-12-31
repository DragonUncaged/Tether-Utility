# The engine's own build file, then the few lines that connect it to the app.
# ENGINE_SOURCE is where the build has unpacked the engine.
JNI_PATH := $(call my-dir)

include $(ENGINE_SOURCE)/Android.mk

include $(CLEAR_VARS)
LOCAL_PATH := $(JNI_PATH)
LOCAL_MODULE := tether-engine
LOCAL_SRC_FILES := engine.c
LOCAL_C_INCLUDES := $(ENGINE_SOURCE)/src
LOCAL_CFLAGS := -Wall -Wextra -Werror
LOCAL_SHARED_LIBRARIES := hev-socks5-tunnel
include $(BUILD_SHARED_LIBRARY)
