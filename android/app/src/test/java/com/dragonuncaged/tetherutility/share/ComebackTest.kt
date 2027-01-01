package com.dragonuncaged.tetherutility.share

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test

class ComebackTest {
    private val now = 1_800_000_000_000
    private val minute = 60_000L

    @Test
    fun `comes back three times in an hour and no more`() {
        var times = ""
        repeat(3) { times = nextComeback(times, now + it * minute)!! }
        assertNull(nextComeback(times, now + 3 * minute))
        assertNull(nextComeback(times, now + 59 * minute))
    }

    @Test
    fun `an hour later it counts again`() {
        val times = "$now ${now + minute} ${now + 2 * minute}"
        assertEquals("${now + minute} ${now + 2 * minute} ${now + 61 * minute}", nextComeback(times, now + 61 * minute))
    }

    @Test
    fun `a clock that was set back and a broken file do not count`() {
        val later = now + 600 * minute
        assertEquals("$now", nextComeback("$later $later $later", now))
        assertNotNull(nextComeback("x  1 -5", now))
    }
}
