package com.dragonuncaged.tetherutility.connect

import com.dragonuncaged.tetherutility.proxy.Limits
import org.junit.Assert.assertTrue
import org.junit.Test

class ConnectStateTest {
    @Test
    fun `looks at the other phone rarely while all is well, but before that one forgets this phone`() {
        assertTrue(pauseAfter(null) >= 60_000)
        assertTrue(pauseAfter(null) + 15_000 < Limits().deviceLinger)
        for (missing in listOf(ConnectError.NO_ANSWER, ConnectError.NOT_FOUND)) {
            assertTrue(pauseAfter(missing) <= 5_000)
        }
    }
}
