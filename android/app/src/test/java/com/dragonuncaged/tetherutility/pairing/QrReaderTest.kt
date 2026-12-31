package com.dragonuncaged.tetherutility.pairing

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class QrReaderTest {
    private val text = File(System.getProperty("fixtures"), "from-phone.json").readText().trim()

    /** A camera picture with the code in the middle of a grey wall. [turn] rotates it by quarters. */
    private fun picture(scale: Int, turn: Int = 0, padding: Int = 0): Triple<ByteArray, Int, Int> {
        val code = qrModules(text)
        val size = code.width * scale + 120
        val stride = size + padding
        val gray = ByteArray(stride * size) { 170.toByte() }
        for (y in 0 until size) for (x in 0 until size) {
            val (a, b) = when (turn) {
                0 -> x to y
                1 -> y to size - 1 - x
                2 -> size - 1 - x to size - 1 - y
                else -> size - 1 - y to x
            }
            val i = Math.floorDiv(a - 60, scale)
            val j = Math.floorDiv(b - 60, scale)
            if (i in 0 until code.width && j in 0 until code.height && code[i, j]) gray[y * stride + x] = 40
        }
        return Triple(gray, stride, size)
    }

    @Test
    fun `reads the app's own code at any size and angle`() {
        for (scale in listOf(3, 5, 9)) for (turn in 0..3) {
            val (gray, stride, size) = picture(scale, turn)
            assertEquals("$scale, $turn", text, readQr(gray, stride, size, size))
        }
    }

    @Test
    fun `copes with the padding cameras put after each row`() {
        val (gray, stride, size) = picture(4, padding = 48)
        assertEquals(text, readQr(gray, stride, size, size))
    }

    @Test
    fun `finds nothing where there is nothing`() {
        assertNull(readQr(ByteArray(640 * 480) { 90 }, 640, 640, 480))
    }
}
