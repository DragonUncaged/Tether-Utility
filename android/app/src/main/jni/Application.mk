APP_OPTIM := release
APP_CFLAGS := -O2
# For every module: without these, the engine's error messages hold the full path of the
# source on the computer that built the app. scripts/check-apk.py looks for such paths.
APP_CFLAGS += -ffile-prefix-map=$(ENGINE_SOURCE)=engine
APP_CFLAGS += -ffile-prefix-map=$(patsubst %/,%,$(dir $(NDK_APPLICATION_MK)))=jni
APP_CFLAGS += -ffile-compilation-dir=build
APP_CFLAGS += -ffile-prefix-map=$(NDK_ROOT)=ndk
APP_MODULES := tether-engine
APP_SUPPORT_FLEXIBLE_PAGE_SIZES := true
