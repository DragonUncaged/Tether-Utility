package com.dragonuncaged.tetherutility.share

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class LimitsFormTest {
    @Test
    fun `empty means no limit`() {
        assertEquals(ShareLimits(null, null), LimitsForm().limits())
        assertEquals(ShareLimits(null, null), LimitsForm(" ", " ").limits())
    }

    @Test
    fun `reads whole numbers and both kinds of decimals`() {
        assertEquals(ShareLimits(2, 1_000_000_000), LimitsForm(" 2 ", "1").limits())
        assertEquals(500_000_000L, LimitsForm(gigabytes = "0.5").limits()?.bytes)
        assertEquals(1_500_000_000L, LimitsForm(gigabytes = "1,5").limits()?.bytes)
        assertEquals(1_000_000L, LimitsForm(gigabytes = "0.001").limits()?.bytes)
    }

    @Test
    fun `never takes a typing mistake for no limit`() {
        for (text in listOf("0", "65", "-1", "1.5", "x")) {
            assertTrue(text, LimitsForm(devices = text).devicesAreWrong)
            assertNull(text, LimitsForm(devices = text).limits())
        }
        for (text in listOf("0", "0.0001", "-1", "1.2.3", "x", "1e99")) {
            assertTrue(text, LimitsForm(gigabytes = text).gigabytesAreWrong)
            assertNull(text, LimitsForm(gigabytes = text).limits())
        }
        assertFalse(LimitsForm("1", "x").devicesAreWrong)
    }
}
