package com.dragonuncaged.tetherutility.proxy

import java.net.InetAddress

/**
 * Counts the distinct devices that use the proxy, and lets in no more than [limit]. A
 * device counts from its first request on: a computer that is only looking for the phone
 * connects too, but asks for nothing. It stays in the count for [linger] ms after its
 * last connection of any kind, because browsers open and close them all the time.
 */
internal class Devices(private val linger: Long, private val limit: Int = Int.MAX_VALUE, private val now: () -> Long) {
    private class Entry(var open: Int, var lastSeen: Long, var used: Boolean = false)

    private val entries = HashMap<InetAddress, Entry>()

    @Synchronized
    fun opened(address: InetAddress) {
        val e = entries.getOrPut(address) { Entry(0, 0) }
        e.open++
        e.lastSeen = now()
    }

    /** Comes between [opened] and [closed]. Returns false for a device too many. */
    @Synchronized
    fun requested(address: InetAddress): Boolean {
        val e = entries[address] ?: return false
        if (!e.used && count() >= limit) return false
        e.used = true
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
        entries.values.removeAll { it.open == 0 && it.lastSeen <= oldest }
        return entries.values.count { it.used }
    }

    /** When the next device leaves the count if it does not come back, or null. */
    @Synchronized
    fun nextToLeave(): Long? = entries.values.filter { it.used && it.open == 0 }.minOfOrNull { it.lastSeen + linger }
}
