package com.dragonuncaged.tetherutility.proxy

import java.util.concurrent.atomic.AtomicLong

/** Counts what passes through the proxy, up to [limit] bytes in both directions together. */
internal class Traffic(private val limit: Long = Long.MAX_VALUE) {
    private val sent = AtomicLong()
    private val received = AtomicLong()

    val up: Long get() = sent.get()
    val down: Long get() = received.get()

    /** Set by the first data that would have gone over the limit. Nothing passes any more. */
    @Volatile
    var isUsedUp = false
        private set

    /** Asks to pass on [bytes] to the internet. False means no. */
    fun up(bytes: Int) = add(sent, bytes)

    /** Asks to pass on [bytes] from the internet. False means no. */
    fun down(bytes: Int) = add(received, bytes)

    private fun add(counter: AtomicLong, bytes: Int): Boolean {
        if (isUsedUp) return false
        if (up + down + bytes > limit) {
            isUsedUp = true
            return false
        }
        counter.addAndGet(bytes.toLong())
        return true
    }
}
