package com.dragonuncaged.tetherutility.pairing

import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.ReaderException
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.qrcode.QRCodeReader

/**
 * The text of the QR code in a camera picture, or null if there is none. [gray] has
 * one byte of brightness per pixel, in rows of [rowStride] bytes.
 */
fun readQr(gray: ByteArray, rowStride: Int, width: Int, height: Int): String? = try {
    val picture = PlanarYUVLuminanceSource(gray, rowStride, height, 0, 0, width, height, false)
    QRCodeReader().decode(
        BinaryBitmap(HybridBinarizer(picture)),
        mapOf(DecodeHintType.TRY_HARDER to true, DecodeHintType.CHARACTER_SET to "UTF-8"),
    ).text
} catch (_: ReaderException) {
    null
}
