package pl.synlibris.app.data

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Matrix
import java.io.ByteArrayOutputStream

/** Photo preparation (ADD-070): about 2000 px on the long side, JPEG quality 85, no EXIF. */
object Photos {
    fun prepare(jpegOrPng: ByteArray, rotationDegrees: Int = 0, maxSide: Int = 2000): ByteArray {
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeByteArray(jpegOrPng, 0, jpegOrPng.size, bounds)
        var sample = 1
        while (maxOf(bounds.outWidth, bounds.outHeight) / (sample * 2) >= maxSide) sample *= 2
        var bmp = BitmapFactory.decodeByteArray(jpegOrPng, 0, jpegOrPng.size, BitmapFactory.Options().apply { inSampleSize = sample })
            ?: error("not an image")
        val scale = maxSide.toFloat() / maxOf(bmp.width, bmp.height)
        if (scale < 1f || rotationDegrees != 0) {
            val m = Matrix().apply {
                if (scale < 1f) postScale(scale, scale)
                if (rotationDegrees != 0) postRotate(rotationDegrees.toFloat())
            }
            bmp = Bitmap.createBitmap(bmp, 0, 0, bmp.width, bmp.height, m, true)
        }
        // re-encoding drops every EXIF field, GPS included
        return ByteArrayOutputStream().use { bmp.compress(Bitmap.CompressFormat.JPEG, 85, it); it.toByteArray() }
    }
}
