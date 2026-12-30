package com.dragonuncaged.tetherutility.proxy

import java.io.Closeable
import java.io.IOException
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.InetSocketAddress
import java.util.Collections
import java.util.concurrent.atomic.AtomicLong

/**
 * One UDP association (RFC 1928, section 7): a socket towards the client on the
 * sharing address, and another one towards the internet.
 *
 * Only the client that opened the association may send, and only hosts it has
 * sent something to may answer.
 */
internal class UdpRelay(
    listen: InetAddress,
    private val clientAddress: InetAddress,
    /** The port the client announced, or 0 when it did not know yet. */
    clientPort: Int,
    /** Resolves and checks a target. Null means it is not allowed. */
    private val find: (address: InetAddress?, name: String?, port: Int) -> InetAddress?,
    private val bytesUp: AtomicLong,
    private val bytesDown: AtomicLong,
    private val now: () -> Long,
) : Closeable {
    private val inside = DatagramSocket(InetSocketAddress(listen, 0))
    private val outside = try {
        DatagramSocket()
    } catch (e: IOException) {
        inside.close()
        throw e
    }

    @Volatile
    private var clientPort = clientPort

    @Volatile
    var lastActive = now()
        private set

    val port: Int get() = inside.localPort

    private val names = lru<String, InetAddress>(64)
    private val contacted = Collections.synchronizedMap(lru<InetSocketAddress, Unit>(1024))

    override fun close() {
        inside.close()
        outside.close()
    }

    /** Forwards the client's datagrams until the relay is closed. */
    fun fromClient() = receive(inside) { packet ->
        if (packet.address != clientAddress) return@receive
        if (clientPort == 0) clientPort = packet.port
        if (packet.port != clientPort) return@receive

        val data = packet.data
        val end = packet.length
        // RSV RSV FRAG ATYP. Fragments are optional in the RFC and nobody sends them.
        if (end < 4 || data[2].toInt() != 0) return@receive
        var at = 4
        var address: InetAddress? = null
        var name: String? = null
        when (data[3].toInt()) {
            ATYP_IPV4, ATYP_IPV6 -> {
                val size = if (data[3].toInt() == ATYP_IPV4) 4 else 16
                if (end < at + size + 2) return@receive
                address = InetAddress.getByAddress(data.copyOfRange(at, at + size))
                at += size
            }
            ATYP_DOMAIN -> {
                if (end < at + 1) return@receive
                val size = data[at++].toInt() and 0xFF
                if (size == 0 || end < at + size + 2) return@receive
                name = String(data, at, size, Charsets.UTF_8)
                at += size
            }
            else -> return@receive
        }
        val port = ((data[at].toInt() and 0xFF) shl 8) or (data[at + 1].toInt() and 0xFF)
        at += 2
        if (port == 0) return@receive

        val target = name?.let { names[it] } ?: find(address, name, port) ?: return@receive
        if (name != null) names[name] = target
        val to = InetSocketAddress(target, port)
        contacted[to] = Unit
        outside.send(DatagramPacket(data, at, end - at, to))
        bytesUp.addAndGet((end - at).toLong())
        lastActive = now()
    }

    /** Forwards the answers until the relay is closed. */
    fun fromInternet() = receive(outside) { packet ->
        val from = packet.socketAddress as InetSocketAddress
        if (clientPort == 0 || !contacted.containsKey(from)) return@receive
        val head = byteArrayOf(0, 0, 0) + encodeAddress(from.address, from.port)
        val out = head + packet.data.copyOfRange(packet.offset, packet.offset + packet.length)
        inside.send(DatagramPacket(out, out.size, clientAddress, clientPort))
        bytesDown.addAndGet(packet.length.toLong())
        lastActive = now()
    }

    private inline fun receive(socket: DatagramSocket, handle: (DatagramPacket) -> Unit) {
        try {
            val buffer = ByteArray(65_535)
            while (!socket.isClosed) {
                try {
                    val packet = DatagramPacket(buffer, buffer.size)
                    socket.receive(packet)
                    handle(packet)
                } catch (_: IOException) {
                    // Closed, which ends the loop, or one datagram that did not make it.
                }
            }
        } catch (_: Throwable) { // out of memory; it must not end the whole app
            close()
        }
    }

    private fun <K, V> lru(size: Int) = object : LinkedHashMap<K, V>(16, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<K, V>?) = this.size > size
    }
}
