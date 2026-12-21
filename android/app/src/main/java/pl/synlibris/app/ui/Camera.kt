package pl.synlibris.app.ui

import android.Manifest
import android.content.pm.PackageManager
import android.media.AudioManager
import android.media.ToneGenerator
import android.view.HapticFeedbackConstants
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.core.Camera
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageCapture
import androidx.camera.core.ImageCaptureException
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLifecycleOwner
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import kotlinx.coroutines.suspendCancellableCoroutine
import pl.synlibris.app.R
import zxingcpp.BarcodeReader
import java.util.concurrent.Executors
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/** Formats for media (ADD-040): EAN-13/ISBN, EAN-8, UPC-A/E with EAN-2/5 add-ons. */
val MEDIA_FORMATS = setOf(
    BarcodeReader.Format.EAN_13, BarcodeReader.Format.EAN_8, BarcodeReader.Format.UPC_A, BarcodeReader.Format.UPC_E,
)
val QR_FORMATS = setOf(BarcodeReader.Format.QR_CODE)

/** Takes a still photo; set by [CameraView] when [withCapture] is true. */
class PhotoTaker {
    internal var capture: ImageCapture? = null

    /** Returns JPEG bytes and the rotation to apply. */
    suspend fun take(context: android.content.Context): Pair<ByteArray, Int> = suspendCancellableCoroutine { cont ->
        val c = capture ?: return@suspendCancellableCoroutine cont.resumeWithException(IllegalStateException("camera not ready"))
        c.takePicture(ContextCompat.getMainExecutor(context), object : ImageCapture.OnImageCapturedCallback() {
            override fun onCaptureSuccess(image: ImageProxy) {
                val buf = image.planes[0].buffer
                val bytes = ByteArray(buf.remaining()).also { buf.get(it) }
                val rot = image.imageInfo.rotationDegrees
                image.close()
                if (cont.isActive) cont.resume(bytes to rot)
            }
            override fun onError(exception: ImageCaptureException) {
                if (cont.isActive) cont.resumeWithException(exception)
            }
        })
    }
}

/**
 * Camera preview with live decoding. Asks for CAMERA when first shown
 * (APP-050). [onCode] is called on the main thread, once per new code.
 */
@Composable
fun CameraView(
    formats: Set<BarcodeReader.Format>,
    paused: Boolean,
    modifier: Modifier = Modifier,
    photoTaker: PhotoTaker? = null,
    onCode: (String) -> Unit,
) {
    val context = LocalContext.current
    var granted by remember {
        mutableStateOf(ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED)
    }
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted = it }
    if (!granted) {
        Column(modifier.fillMaxWidth().padding(24.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Text(stringResource(R.string.camera_needed), textAlign = TextAlign.Center)
            Button(onClick = { ask.launch(Manifest.permission.CAMERA) }) { Text(stringResource(R.string.camera_allow)) }
        }
        androidx.compose.runtime.LaunchedEffect(Unit) { ask.launch(Manifest.permission.CAMERA) }
        return
    }
    val lifecycle = LocalLifecycleOwner.current
    val currentOnCode by rememberUpdatedState(onCode)
    val currentPaused by rememberUpdatedState(paused)
    // COMPATIBLE = TextureView: a SurfaceView ignores Compose clipping and
    // scrolling and was drawn over the text around it.
    val previewView = remember {
        PreviewView(context).apply {
            scaleType = PreviewView.ScaleType.FILL_CENTER
            implementationMode = PreviewView.ImplementationMode.COMPATIBLE
        }
    }
    // the flash LED as a steady light for dim rooms: off by
    // default, only on phones with a flash; it goes off when the camera closes
    var camera by remember { mutableStateOf<Camera?>(null) }
    var torch by rememberSaveable { mutableStateOf(false) }
    DisposableEffect(lifecycle, formats) {
        val executor = Executors.newSingleThreadExecutor()
        val reader = BarcodeReader().apply {
            options.formats = formats
            options.tryHarder = true
            options.tryRotate = true
            options.eanAddOnSymbol = BarcodeReader.EanAddOnSymbol.READ
        }
        var last = ""
        var lastAt = 0L
        val tone = runCatching { ToneGenerator(AudioManager.STREAM_NOTIFICATION, 60) }.getOrNull()
        val providerFuture = ProcessCameraProvider.getInstance(context)
        providerFuture.addListener({
            val provider = providerFuture.get()
            val preview = Preview.Builder().build().also { it.surfaceProvider = previewView.surfaceProvider }
            val analysis = ImageAnalysis.Builder()
                .setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST)
                .build()
            analysis.setAnalyzer(executor) { image ->
                image.use {
                    if (currentPaused) return@use
                    val text = runCatching { reader.read(it) }.getOrNull()?.firstOrNull { r -> r.text?.isNotBlank() == true }?.text
                    val now = System.currentTimeMillis()
                    if (text != null && (text != last || now - lastAt > 3000)) {
                        last = text
                        lastAt = now
                        previewView.post {
                            // APP-140: haptic tick and a short tone, no VIBRATE permission needed
                            previewView.performHapticFeedback(if (android.os.Build.VERSION.SDK_INT >= 30) HapticFeedbackConstants.CONFIRM else HapticFeedbackConstants.VIRTUAL_KEY)
                            tone?.startTone(ToneGenerator.TONE_PROP_BEEP, 120)
                            currentOnCode(text)
                        }
                    }
                }
            }
            val useCases = mutableListOf(preview, analysis)
            photoTaker?.let { pt ->
                val cap = ImageCapture.Builder().setCaptureMode(ImageCapture.CAPTURE_MODE_MINIMIZE_LATENCY).build()
                pt.capture = cap
                useCases += cap
            }
            provider.unbindAll()
            val cam = provider.bindToLifecycle(lifecycle, CameraSelector.DEFAULT_BACK_CAMERA, *useCases.toTypedArray())
            if (torch && cam.cameraInfo.hasFlashUnit()) cam.cameraControl.enableTorch(true)
            camera = cam
        }, ContextCompat.getMainExecutor(context))
        onDispose {
            camera = null
            runCatching { providerFuture.get().unbindAll() }
            photoTaker?.capture = null
            executor.shutdown()
            tone?.release()
        }
    }
    Box(modifier.clipToBounds()) {
        AndroidView(factory = { previewView }, modifier = Modifier.matchParentSize())
        val cam = camera
        if (cam != null && cam.cameraInfo.hasFlashUnit()) {
            val state = stringResource(if (torch) R.string.light_is_on else R.string.light_is_off)
            FilledTonalButton(
                onClick = {
                    torch = !torch
                    cam.cameraControl.enableTorch(torch)
                },
                modifier = Modifier.align(Alignment.TopEnd).padding(8.dp).semantics { stateDescription = state },
            ) { Text(stringResource(if (torch) R.string.light_off else R.string.light_on)) }
        }
    }
}
