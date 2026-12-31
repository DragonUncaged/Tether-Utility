package com.dragonuncaged.tetherutility.proxy

import java.util.concurrent.TimeUnit
import java.util.concurrent.locks.ReentrantLock
import kotlin.concurrent.withLock

/**
 * Runs [check] when it is due, on a thread that sleeps until then: with nothing to wait
 * for, it does not wake at all. [check] returns when it wants to run next, or null.
 */
internal class Alarm(private val now: () -> Long, private val check: () -> Long?) {
    private val lock = ReentrantLock()
    private val news = lock.newCondition()
    private var due = NEVER
    private var closed = false

    /** Makes sure that [check] runs at [time] or before. */
    fun by(time: Long?) = lock.withLock {
        if (time != null && time < due) {
            due = time
            news.signal()
        }
    }

    fun close() = lock.withLock {
        closed = true
        news.signal()
    }

    /** Returns after [close]. */
    fun run() {
        while (awaitDue()) {
            val next = try {
                check()
            } catch (_: Throwable) { // out of memory; it must not end the whole app
                now() + 1_000
            }
            by(next)
        }
    }

    private fun awaitDue(): Boolean = lock.withLock {
        while (!closed) {
            if (due == NEVER) {
                news.await()
                continue
            }
            val left = due - now()
            if (left <= 0) {
                due = NEVER
                return true
            }
            news.await(left, TimeUnit.MILLISECONDS)
        }
        false
    }

    private companion object {
        const val NEVER = Long.MAX_VALUE
    }
}
