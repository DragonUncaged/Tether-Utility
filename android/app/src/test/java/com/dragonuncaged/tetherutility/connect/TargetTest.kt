package com.dragonuncaged.tetherutility.connect

import com.dragonuncaged.tetherutility.pairing.PairingPayload
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class TargetTest {
    @Test
    fun `finds the port that a phone answers on`() {
        val nobody = Target.PORTS.associateWith { ConnectError.NO_ANSWER }
        assertNull(findPhone(nobody))
        assertNull("a router's own page", findPhone(nobody + (1080 to ConnectError.NOT_A_PHONE)))
        assertEquals(1081 to null, findPhone(nobody + (1080 to ConnectError.NOT_A_PHONE) + (1081 to null)))
        assertEquals("one that lets us in comes first", 1083 to null, findPhone(nobody + (1080 to ConnectError.LOGIN_WANTED) + (1083 to null)))
        assertEquals(1080 to ConnectError.LOGIN_WANTED, findPhone(nobody + (1084 to ConnectError.DEVICE_LIMIT) + (1080 to ConnectError.LOGIN_WANTED)))
    }

    @Test
    fun `survives while Android asks a question`() {
        val full = Target("h", 1, PairingPayload.Auth("u", "p"), "n", PairingPayload.Wifi("s", "w"))
        for (target in listOf(Target(), full)) assertEquals(target, Json.decodeFromString<Target>(Json.encodeToString(target)))
    }
}
