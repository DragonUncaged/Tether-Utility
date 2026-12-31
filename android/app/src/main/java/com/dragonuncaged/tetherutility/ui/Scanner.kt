package com.dragonuncaged.tetherutility.ui

import android.util.Size
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import androidx.camera.core.resolutionselector.ResolutionSelector
import androidx.camera.core.resolutionselector.ResolutionStrategy
import androidx.camera.view.CameraController
import androidx.camera.view.LifecycleCameraController
import androidx.camera.view.PreviewView
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.dragonuncaged.tetherutility.R
import com.dragonuncaged.tetherutility.pairing.PairingPayload
import com.dragonuncaged.tetherutility.pairing.readQr
import java.util.concurrent.ExecutionException
import java.util.concurrent.Executors

/** The camera picture. Calls [onFound] once, for the first code of a sharing phone. */
@Composable
fun Scanner(onFound: (PairingPayload) -> Unit, modifier: Modifier = Modifier) {
    val context = LocalContext.current
    val owner = LocalLifecycleOwner.current
    val found by rememberUpdatedState(onFound)
    var isOtherCode by remember { mutableStateOf(false) }
    var hasNoCamera by remember { mutableStateOf(false) }
    val camera = remember { LifecycleCameraController(context) }

    DisposableEffect(owner) {
        val worker = Executors.newSingleThreadExecutor()
        val main = ContextCompat.getMainExecutor(context)
        var done = false
        fun show(text: String) {
            if (done) return
            try {
                val pairing = PairingPayload.parse(text)
                done = true
                found(pairing)
            } catch (_: IllegalArgumentException) {
                isOtherCode = true
            }
        }
        camera.setEnabledUseCases(CameraController.IMAGE_ANALYSIS)
        // The default of 640x480 is too coarse for a code with this much in it.
        camera.imageAnalysisResolutionSelector = ResolutionSelector.Builder()
            .setResolutionStrategy(
                ResolutionStrategy(Size(1280, 720), ResolutionStrategy.FALLBACK_RULE_CLOSEST_HIGHER_THEN_LOWER),
            )
            .build()
        camera.imageAnalysisBackpressureStrategy = ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST
        camera.setImageAnalysisAnalyzer(worker) { image ->
            image.use { it.qrText() }?.let { text -> main.execute { show(text) } }
        }
        camera.initializationFuture.addListener({
            hasNoCamera = try {
                if (camera.hasCamera(CameraSelector.DEFAULT_BACK_CAMERA)) {
                    camera.initializationFuture.get()
                } else {
                    // A few devices only have a front camera.
                    camera.cameraSelector = CameraSelector.DEFAULT_FRONT_CAMERA
                }
                false
            } catch (_: ExecutionException) {
                true
            } catch (_: IllegalStateException) {
                true
            }
        }, main)
        camera.bindToLifecycle(owner)
        onDispose {
            done = true
            camera.unbind()
            worker.shutdown()
        }
    }

    Box(modifier.fillMaxSize()) {
        AndroidView({ PreviewView(it).apply { controller = camera } }, Modifier.fillMaxSize())
        Surface(Modifier.align(Alignment.BottomCenter).fillMaxWidth()) {
            val help = when {
                hasNoCamera -> R.string.camera_refused
                isOtherCode -> R.string.scan_other_code
                else -> R.string.scan_help
            }
            Text(stringResource(help), Modifier.padding(16.dp))
        }
    }
}

private fun ImageProxy.qrText(): String? {
    val plane = planes[0] // brightness; the colours are in the other two
    val gray = ByteArray(plane.buffer.remaining()).also(plane.buffer::get)
    // The last row may end before its padding.
    val rows = minOf(height, (gray.size + plane.rowStride - width) / plane.rowStride)
    return readQr(gray, plane.rowStride, width, rows)
}
