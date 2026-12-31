package com.dragonuncaged.tetherutility.proxy

import java.io.Closeable
import java.io.EOFException
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import java.net.ConnectException
import java.net.Inet4Address
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.NoRouteToHostException
import java.net.ServerSocket
import java.net.Socket
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger

/** Limits of one [Socks5Server]. Times are in milliseconds. */
data class Limits(
    val connections: Int = 512,
    /** Connections that have not finished the greeting and login, so that these cannot use up [connections]. */
    val handshakes: Int = 128,
    val handshakeTimeout: Int = 10_000,
    val connectTimeout: Int = 10_000,
    val idleTimeout: Int = 300_000,
    val udpIdleTimeout: Int = 120_000,
    val deviceLinger: Long = 30_000,
    val devices: Int = Int.MAX_VALUE,
    /** Up and down together. When they are used up, nothing passes any more. */
    val bytes: Long = Long.MAX_VALUE,
)

data class ProxyStats(
    val devices: Int = 0,
    val connections: Int = 0,
    val bytesUp: Long = 0,
    val bytesDown: Long = 0,
)

/**
 * A SOCKS5 server (RFC 1928) with CONNECT and UDP ASSOCIATE. It asks for a username
 * and password (RFC 1929) if it has [credentials], and for nothing if they are null.
 *
 * It listens on [address] only, never on all interfaces. What clients ask for is
 * neither logged nor kept.
 */
class Socks5Server(
    private val address: InetAddress,
    private val credentials: Credentials?,
    private val targets: TargetPolicy,
    /** Which devices may connect at all. */
    private val peers: (InetAddress) -> Boolean = { true },
    private val resolve: (String) -> List<InetAddress> = { InetAddress.getAllByName(it).toList() },
    private val limits: Limits = Limits(),
    private val now: () -> Long = { System.nanoTime() / 1_000_000 },
    private val threads: ExecutorService = Executors.newCachedThreadPool { work ->
        Thread(null, work, "proxy", STACK_SIZE).apply { isDaemon = true }
    },
) {
    @Volatile
    private var listener: ServerSocket? = null

    @Volatile
    private var stopped = false

    private val open: MutableSet<Closeable> = ConcurrentHashMap.newKeySet()
    private val relays: MutableSet<Relay> = ConcurrentHashMap.newKeySet()
    private val connections = AtomicInteger()
    private val handshakes = AtomicInteger()
    private val traffic = Traffic(limits.bytes)
    private val devices = Devices(limits.deviceLinger, limits.devices, now)

    /** Port the server listens on, once [start] has returned. */
    val port: Int get() = listener?.localPort ?: 0

    val isRunning: Boolean get() = !stopped && listener?.isClosed == false

    fun stats() = ProxyStats(devices.count(), connections.get(), traffic.up, traffic.down)

    /** True once [Limits.bytes] is used up. */
    val isUsedUp: Boolean get() = traffic.isUsedUp

    /** Starts listening on [port], or on a free port for 0. Returns at once. */
    @Throws(IOException::class)
    fun start(port: Int) {
        check(listener == null) { "already started" }
        val socket = ServerSocket()
        try {
            socket.reuseAddress = true
            socket.bind(InetSocketAddress(address, port), BACKLOG)
        } catch (e: IOException) {
            socket.close()
            throw e
        }
        listener = socket
        try {
            // stop() may have run just before the line above and missed the socket.
            if (stopped) throw IOException("stopped")
            threads.execute { accept(socket) }
        } catch (e: Throwable) { // no memory for a thread, or stopped just now
            listener = null
            socket.quietClose()
            throw if (e is IOException) e else IOException(e)
        }
    }

    /** Closes the port and every connection. The server cannot be started again. */
    fun stop() {
        stopped = true
        listener?.quietClose()
        open.forEach { it.quietClose() }
        threads.shutdown()
        threads.awaitTermination(2, TimeUnit.SECONDS)
    }

    private fun accept(socket: ServerSocket) {
        val pause = (limits.idleTimeout / 4).coerceAtLeast(1)
        var lastCheck = now()
        while (!stopped) {
            if (now() - lastCheck >= pause) {
                lastCheck = now()
                relays.forEach { it.closeIfIdle() }
            }
            val client = try {
                socket.soTimeout = pause
                socket.accept()
            } catch (_: SocketTimeoutException) {
                continue
            } catch (_: IOException) {
                if (socket.isClosed) return
                Thread.sleep(50) // for example out of file descriptors; let some go
                continue
            }
            if (!peers(client.inetAddress) || connections.get() >= limits.connections ||
                handshakes.get() >= limits.handshakes
            ) {
                client.quietClose()
                continue
            }
            connections.incrementAndGet()
            handshakes.incrementAndGet()
            try {
                threads.execute { serve(client) }
            } catch (_: Throwable) { // shutting down, or no memory for another thread
                handshakes.decrementAndGet()
                connections.decrementAndGet()
                client.quietClose()
            }
        }
    }

    private fun serve(client: Socket) {
        var handshaking = true
        var device: InetAddress? = null
        fun handshakeDone() {
            if (handshaking) {
                handshaking = false
                handshakes.decrementAndGet()
            }
        }
        try {
            tracked(client) {
                client.tcpNoDelay = true
                val input = DeadlineReader(client, limits.handshakeTimeout, now)
                val output = client.getOutputStream()
                if (!login(input, output)) return
                handshakeDone()
                devices.opened(client.inetAddress)
                device = client.inetAddress
                request(client, input, output)
            }
        } catch (_: Throwable) {
            // The client went away or did not keep to the protocol. Or the phone has
            // no memory for another thread, which must cost this connection only: an
            // error that leaves a thread ends the whole app.
        } finally {
            handshakeDone()
            device?.let(devices::closed)
            connections.decrementAndGet()
        }
    }

    private fun login(input: DeadlineReader, output: OutputStream): Boolean {
        if (input.byte() != VERSION) return false
        val methods = input.bytes(input.byte())
        val method = if (credentials == null) AUTH_NONE else AUTH_PASSWORD
        if (methods.none { it.toInt() == method }) {
            output.write(byteArrayOf(VERSION.toByte(), AUTH_NOT_ACCEPTABLE.toByte()))
            return false
        }
        output.write(byteArrayOf(VERSION.toByte(), method.toByte()))
        if (credentials == null) return true
        if (input.byte() != AUTH_VERSION) return false
        val user = input.bytes(input.byte())
        val pass = input.bytes(input.byte())
        val ok = credentials.matches(user, pass)
        output.write(byteArrayOf(AUTH_VERSION.toByte(), if (ok) 0 else 1))
        return ok
    }

    private fun request(client: Socket, input: DeadlineReader, output: OutputStream) {
        val head = input.bytes(4)
        if (head[0].toInt() != VERSION) return
        val welcome = devices.requested(client.inetAddress)
        val target = when (head[3].toInt()) {
            ATYP_IPV4 -> Target(InetAddress.getByAddress(input.bytes(4)), null, input.port())
            ATYP_IPV6 -> Target(InetAddress.getByAddress(input.bytes(16)), null, input.port())
            ATYP_DOMAIN -> Target(null, String(input.bytes(input.byte()), Charsets.UTF_8), input.port())
            else -> return output.write(reply(REP_ADDRESS_NOT_SUPPORTED))
        }
        if (!welcome) return output.write(reply(REP_NOT_ALLOWED)) // one device too many
        when (head[1].toInt()) {
            CMD_CONNECT -> connect(client, output, target)
            CMD_UDP_ASSOCIATE -> associate(client, output, target.port)
            else -> output.write(reply(REP_COMMAND_NOT_SUPPORTED))
        }
    }

    private class Target(val address: InetAddress?, val name: String?, val port: Int)

    /** Resolves [target] and keeps the addresses that are allowed. */
    private fun addresses(target: Target): List<InetAddress> {
        val all = target.address?.let(::listOf) ?: resolve(target.name.orEmpty().ifEmpty { throw UnknownHostException() })
        return all.filter(targets::allows)
    }

    private fun connect(client: Socket, output: OutputStream, target: Target) {
        // Connect to the very addresses that were checked. Resolving the name a
        // second time could give a different, forbidden answer.
        val candidates = try {
            addresses(target)
        } catch (_: UnknownHostException) {
            return output.write(reply(REP_HOST_UNREACHABLE))
        }
        if (candidates.isEmpty()) return output.write(reply(REP_NOT_ALLOWED))

        var failure = REP_GENERAL_FAILURE
        val deadline = now() + limits.connectTimeout
        for ((i, candidate) in candidates.withIndex()) {
            // An address that never answers must leave time for the others.
            val left = (deadline - now()).toInt() / (candidates.size - i)
            if (left <= 0) break
            val server = Socket()
            tracked(server) {
                try {
                    server.connect(InetSocketAddress(candidate, target.port), left)
                } catch (e: IOException) {
                    failure = replyFor(e)
                    return@tracked
                }
                server.tcpNoDelay = true
                output.write(reply(REP_SUCCEEDED, server.localAddress, server.localPort))
                relay(client, server)
                return
            }
        }
        output.write(reply(failure))
    }

    /**
     * A connection that passes data on. The accept thread closes it when nothing has
     * moved for too long, whether its threads wait for data or for somebody to take
     * it: a socket's own timeout covers reading only.
     */
    private inner class Relay(val client: Socket, val server: Socket) {
        @Volatile
        var lastActive = now()

        fun closeIfIdle() {
            if (now() - lastActive >= limits.idleTimeout) close()
        }

        fun close() {
            client.quietClose()
            server.quietClose()
        }
    }

    private fun relay(client: Socket, server: Socket) {
        client.soTimeout = 0
        val relay = Relay(client, server)
        relays.add(relay)
        try {
            val upload = threads.submit { pump(client, server, traffic::up, relay) }
            pump(server, client, traffic::down, relay)
            upload.get()
        } finally {
            relays.remove(relay)
        }
    }

    /**
     * Copies one direction. At the end of the data it closes only the sending half
     * of [to], so the other direction can finish. Any error ends both.
     */
    private fun pump(from: Socket, to: Socket, mayPass: (Int) -> Boolean, relay: Relay) {
        try {
            val input = from.getInputStream()
            val output = to.getOutputStream()
            val buffer = ByteArray(BUFFER_SIZE)
            while (true) {
                val n = input.read(buffer)
                if (n < 0) break
                if (!mayPass(n)) throw IOException("the data limit is used up")
                output.write(buffer, 0, n)
                relay.lastActive = now()
            }
            to.shutdownOutput()
        } catch (_: Throwable) { // see serve()
            relay.close()
        }
    }

    private fun associate(client: Socket, output: OutputStream, clientPort: Int) {
        val relay = try {
            UdpRelay(
                address, client.inetAddress, clientPort,
                resolve, targets, traffic, now,
            )
        } catch (_: IOException) {
            return output.write(reply(REP_GENERAL_FAILURE))
        }
        tracked(relay) {
            output.write(reply(REP_SUCCEEDED, address, relay.port))
            threads.execute(relay::fromClient)
            threads.execute(relay::fromInternet)
            // The association lasts as long as this TCP connection.
            client.soTimeout = (limits.udpIdleTimeout / 4).coerceAtLeast(1)
            val input = client.getInputStream()
            while (true) {
                try {
                    if (input.read() < 0) return
                } catch (_: SocketTimeoutException) {
                    if (now() - relay.lastActive >= limits.udpIdleTimeout) return
                }
            }
        }
    }

    /** Makes sure [stop] closes [resource], even when it is called right now. */
    private inline fun <T : Closeable> tracked(resource: T, block: () -> Unit) {
        open.add(resource)
        try {
            if (!stopped) block()
        } finally {
            open.remove(resource)
            resource.quietClose()
        }
    }

    private companion object {
        const val STACK_SIZE = 256L * 1024
        const val BACKLOG = 128
        const val BUFFER_SIZE = 16 * 1024
    }
}

/** Reads the handshake. The deadline covers all of it, not each single byte. */
private class DeadlineReader(private val socket: Socket, timeout: Int, private val now: () -> Long) {
    private val input: InputStream = socket.getInputStream()
    private val deadline = now() + timeout

    fun bytes(count: Int): ByteArray {
        val out = ByteArray(count)
        var filled = 0
        while (filled < count) {
            val left = (deadline - now()).toInt()
            if (left <= 0) throw SocketTimeoutException()
            socket.soTimeout = left
            val n = input.read(out, filled, count - filled)
            if (n < 0) throw EOFException()
            filled += n
        }
        return out
    }

    fun byte(): Int = bytes(1)[0].toInt() and 0xFF

    fun port(): Int = (byte() shl 8) or byte()
}

internal const val VERSION = 5
internal const val AUTH_VERSION = 1
internal const val AUTH_NONE = 0
internal const val AUTH_PASSWORD = 2
internal const val AUTH_NOT_ACCEPTABLE = 0xFF
internal const val CMD_CONNECT = 1
internal const val CMD_UDP_ASSOCIATE = 3
internal const val ATYP_IPV4 = 1
internal const val ATYP_DOMAIN = 3
internal const val ATYP_IPV6 = 4
internal const val REP_SUCCEEDED = 0
internal const val REP_GENERAL_FAILURE = 1
internal const val REP_NOT_ALLOWED = 2
internal const val REP_NETWORK_UNREACHABLE = 3
internal const val REP_HOST_UNREACHABLE = 4
internal const val REP_REFUSED = 5
internal const val REP_COMMAND_NOT_SUPPORTED = 7
internal const val REP_ADDRESS_NOT_SUPPORTED = 8

private fun replyFor(e: IOException): Int = when {
    e is SocketTimeoutException || e is NoRouteToHostException -> REP_HOST_UNREACHABLE
    e.message?.contains("ENETUNREACH") == true || e.message?.contains("Network is unreachable") == true ->
        REP_NETWORK_UNREACHABLE
    e is ConnectException -> REP_REFUSED
    else -> REP_GENERAL_FAILURE
}

private val UNSPECIFIED: InetAddress = InetAddress.getByAddress(ByteArray(4))

private fun reply(code: Int, address: InetAddress = UNSPECIFIED, port: Int = 0): ByteArray =
    byteArrayOf(VERSION.toByte(), code.toByte(), 0) + encodeAddress(address, port)

/** ATYP, address and port as they appear in replies and in UDP headers. */
internal fun encodeAddress(address: InetAddress, port: Int): ByteArray {
    val type = if (address is Inet4Address) ATYP_IPV4 else ATYP_IPV6
    return byteArrayOf(type.toByte()) + address.address + byteArrayOf((port shr 8).toByte(), port.toByte())
}

internal fun Closeable.quietClose() {
    try {
        close()
    } catch (_: IOException) {
        // It is gone either way.
    }
}
