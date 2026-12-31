package com.dragonuncaged.tetherutility.proxy

import java.net.InetAddress

/**
 * Counts the distinct devices that use the proxy, and lets in no more than [limit].
 * A device stays in the count for [linger] ms after its last connection, because
 * browsers open and close them all the time.
 */
internal class Devices(private val linger: Long, private val limit: Int = Int.MAX_VALUE, private val now: () -> Long) {
    private class Entry(var open: Int, var lastSeen: Long)

    private val entries = HashMap<InetAddress, Entry>()

    /** Counts one more connection, or returns false if it is from a device too many. */
    @Synchronized
    fun opened(address: InetAddress): Boolean {
        if (address !in entries && count() >= limit) return false
        val e = entries.getOrPut(address) { Entry(0, 0) }
        e.open++
        e.lastSeen = now()
        return true
    }

    @Synchronized
    fun closed(address: InetAddress) {
        val e = entries[address] ?: return
        e.open--
        e.lastSeen = now()
    }

    @Synchronized
    fun count(): Int {
        val oldest = now() - linger
        entries.values.removeAll { it.open == 0 && it.lastSeen < oldest }
        return entries.size
    }
}
