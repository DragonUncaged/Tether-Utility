package com.dragonuncaged.tetherutility.pairing

import com.google.zxing.BinaryBitmap
import com.google.zxing.RGBLuminanceSource
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.qrcode.QRCodeReader
import java.io.File
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class PairingPayloadTest {
    private val fixtures = File(System.getProperty("fixtures")!!)

    /** The same values as sample() in the desktop's qrpayload_test.go. */
    private val sample = PairingPayload.create(
        name = "Zoë's \"phone\" <&> 📱",
        wifi = PairingPayload.Wifi("Share\\1234;\"x\"", "p/w:<&>'\"\\"),
        socks = PairingPayload.Socks("192.168.43.1", 1080, PairingPayload.Auth("tu-example", "Ex4mple/+\"\\<&>")),
    )

    private val noLogin = sample.copy(socks = sample.socks.copy(auth = null))

    @Test
    fun `writes what the fixture holds`() {
        for ((name, payload) in mapOf("from-phone.json" to sample, "from-phone-no-login.json" to noLogin)) {
            val file = File(fixtures, name)
            if (System.getProperty("updateFixtures") == "true") file.writeText(payload.encode() + "\n")
            assertEquals(file.readText().trim(), payload.encode())
        }
    }

    @Test
    fun `reads what both sides write`() {
        for (side in listOf("phone", "desktop")) {
            assertEquals(side, sample, PairingPayload.parse(File(fixtures, "from-$side.json").readText()))
            assertEquals(side, noLogin, PairingPayload.parse(File(fixtures, "from-$side-no-login.json").readText()))
        }
    }

    @Test
    fun `reads the example in the schema`() {
        val schema = Json.parseToJsonElement(File(fixtures, "../../schemas/qr-payload.v1.json").readText())
        val examples = schema.jsonObject.getValue("examples").jsonArray
        assertTrue(examples.isNotEmpty())
        examples.forEach { PairingPayload.parse(it.toString()) }
    }

    @Test
    fun `refuses everything the desktop refuses`() {
        val cases = Json.parseToJsonElement(File(fixtures, "invalid.json").readText()).jsonArray
        assertTrue(cases.size >= 20)
        for (case in cases) {
            val name = case.jsonObject.getValue("name").jsonPrimitive.content
            val text = case.jsonObject.getValue("text").jsonPrimitive.content
            assertThrows(name, IllegalArgumentException::class.java) { PairingPayload.parse(text) }
        }
    }

    @Test
    fun `does not write what it would refuse to read`() {
        val noPassword = sample.copy(socks = sample.socks.copy(auth = PairingPayload.Auth("u", "")))
        assertThrows(IllegalArgumentException::class.java) { noPassword.encode() }
    }

    @Test
    fun `the QR code can be read back`() {
        val modules = qrModules(sample.encode())
        val scale = 4
        val margin = 4 * scale
        val side = modules.width * scale + 2 * margin
        val pixels = IntArray(side * side) { i ->
            val x = (i % side - margin).floorDiv(scale)
            val y = (i / side - margin).floorDiv(scale)
            val dark = x in 0 until modules.width && y in 0 until modules.height && modules[x, y]
            if (dark) 0 else 0xFFFFFF
        }
        val bitmap = BinaryBitmap(HybridBinarizer(RGBLuminanceSource(side, side, pixels)))
        assertEquals(sample, PairingPayload.parse(QRCodeReader().decode(bitmap).text))
    }
}
