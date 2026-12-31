package com.dragonuncaged.tetherutility.share

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class LimitsFormTest {
    @Test
    fun `empty means no limit`() {
        assertEquals(ShareLimits(null), LimitsForm().limits())
        assertEquals(ShareLimits(null), LimitsForm(" ").limits())
        assertEquals(ShareLimits(2), LimitsForm(" 2 ").limits())
    }

    @Test
    fun `never takes a typing mistake for no limit`() {
        for (text in listOf("0", "65", "-1", "1.5", "x")) {
            assertTrue(text, LimitsForm(text).devicesAreWrong)
            assertNull(text, LimitsForm(text).limits())
        }
    }
}
