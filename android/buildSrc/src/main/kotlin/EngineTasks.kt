import java.io.File
import java.net.URI
import java.security.MessageDigest
import javax.inject.Inject
import org.gradle.api.DefaultTask
import org.gradle.api.GradleException
import org.gradle.api.file.ArchiveOperations
import org.gradle.api.file.DirectoryProperty
import org.gradle.api.file.FileSystemOperations
import org.gradle.api.provider.ListProperty
import org.gradle.api.provider.Property
import org.gradle.api.tasks.CacheableTask
import org.gradle.api.tasks.Input
import org.gradle.api.tasks.InputDirectory
import org.gradle.api.tasks.Internal
import org.gradle.api.tasks.OutputDirectory
import org.gradle.api.tasks.PathSensitive
import org.gradle.api.tasks.PathSensitivity
import org.gradle.api.tasks.TaskAction
import org.gradle.process.ExecOperations
import org.tukaani.xz.XZInputStream

/** Downloads the engine's source code, checks its hash and unpacks it. */
@CacheableTask
abstract class FetchEngine : DefaultTask() {
    @get:Input abstract val url: Property<String>
    @get:Input abstract val sha256: Property<String>
    @get:OutputDirectory abstract val source: DirectoryProperty

    @get:Inject abstract val files: FileSystemOperations
    @get:Inject abstract val archives: ArchiveOperations

    @TaskAction
    fun fetch() {
        val packed = File(temporaryDir, "engine.tar.xz")
        URI(url.get()).toURL().openConnection().run {
            connectTimeout = 30_000
            readTimeout = 60_000
            getInputStream().use { input -> packed.outputStream().use(input::copyTo) }
        }
        val found = MessageDigest.getInstance("SHA-256").digest(packed.readBytes()).joinToString("") { "%02x".format(it) }
        if (found != sha256.get()) {
            packed.delete()
            throw GradleException("${url.get()} has the SHA-256 hash $found, expected ${sha256.get()}")
        }
        val tar = File(temporaryDir, "engine.tar")
        XZInputStream(packed.inputStream().buffered()).use { input -> tar.outputStream().use(input::copyTo) }
        files.sync {
            from(archives.tarTree(tar))
            into(source)
            includeEmptyDirs = false
            exclude("*/third-part/wintun/**") // ready-made programs for Windows
            eachFile { path = path.substringAfter('/') } // drop the folder with the version in its name
        }
        packed.delete()
        tar.delete()
    }
}

/** Compiles the engine and app/src/main/jni with ndk-build. */
@CacheableTask
abstract class BuildEngine : DefaultTask() {
    @get:InputDirectory @get:PathSensitive(PathSensitivity.RELATIVE) abstract val source: DirectoryProperty
    @get:InputDirectory @get:PathSensitive(PathSensitivity.RELATIVE) abstract val jni: DirectoryProperty
    @get:Input abstract val abis: ListProperty<String>
    @get:Input abstract val minSdk: Property<Int>
    @get:Input abstract val ndkVersion: Property<String>
    @get:Internal abstract val ndk: DirectoryProperty
    @get:OutputDirectory abstract val libraries: DirectoryProperty

    @get:Inject abstract val files: FileSystemOperations
    @get:Inject abstract val processes: ExecOperations

    @TaskAction
    fun build() {
        val windows = System.getProperty("os.name").startsWith("Windows")
        val jniDir = jni.get().asFile
        if (jniDir.path.contains(' ')) {
            throw GradleException("ndk-build cannot work in a folder with a space in its path: $jniDir")
        }
        files.delete { delete(libraries, temporaryDir) }
        processes.exec {
            commandLine(
                ndk.get().file(if (windows) "ndk-build.cmd" else "ndk-build").asFile.path,
                "-j${Runtime.getRuntime().availableProcessors().coerceAtMost(4)}",
                "NDK_PROJECT_PATH=${temporaryDir.path}",
                "NDK_OUT=${temporaryDir.resolve("obj").path}",
                "NDK_LIBS_OUT=${libraries.get().asFile.path}",
                "APP_BUILD_SCRIPT=${jniDir.resolve("Android.mk").path}",
                "NDK_APPLICATION_MK=${jniDir.resolve("Application.mk").path}",
                "APP_ABI=${abis.get().joinToString(" ")}",
                "APP_PLATFORM=android-${minSdk.get()}",
                "ENGINE_SOURCE=${source.get().asFile.path}",
            )
        }
    }
}

/** Collects the licence texts that have to go with the app, as the asset licences.txt. */
@CacheableTask
abstract class CollectLicences : DefaultTask() {
    @get:InputDirectory @get:PathSensitive(PathSensitivity.RELATIVE) abstract val source: DirectoryProperty
    @get:InputDirectory @get:PathSensitive(PathSensitivity.RELATIVE) abstract val others: DirectoryProperty
    @get:OutputDirectory abstract val assets: DirectoryProperty

    @TaskAction
    fun collect() {
        val texts = listOf(
            "hev-socks5-tunnel" to source.file("LICENSE"),
            "hev-socks5-core" to source.file("src/core/LICENSE"),
            "hev-task-system" to source.file("third-part/hev-task-system/LICENSE"),
            "lwIP" to source.file("third-part/lwip/LICENSE"),
            "LibYAML" to source.file("third-part/yaml/LICENSE"),
            "AndroidX, Jetpack Compose, CameraX, Kotlin, ZXing" to others.file("Apache-2.0.txt"),
        )
        assets.file("licences.txt").get().asFile.writeText(
            texts.joinToString("\n\n\n") { (name, file) -> "$name\n\n${file.get().asFile.readText().trim()}" } + "\n",
        )
    }
}
