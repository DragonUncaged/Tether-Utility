package com.dragonuncaged.tetherutility.proxy

import java.io.DataInputStream
import java.io.IOException
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.ServerSocket
import java.net.Socket
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import java.util.concurrent.CountDownLatch
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors
import java.util.concurrent.SynchronousQueue
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import kotlin.concurrent.thread
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

private val LOOPBACK: InetAddress = InetAddress.getByName("127.0.0.1")
private const val USER = "user"
private const val PASS = "pass"

class Socks5ServerTest {
    private val cleanup = ArrayDeque<() -> Unit>()

    @After
    fun tearDown() = cleanup.forEach { it() }

    private fun server(
        limits: Limits = Limits(),
        targets: TargetPolicy = TargetPolicy { true },
        peers: (InetAddress) -> Boolean = { true },
        resolve: (String) -> List<InetAddress> = { throw UnknownHostException(it) },
        threads: ExecutorService = Executors.newCachedThreadPool(),
        credentials: Credentials? = Credentials(USER, PASS),
        changed: () -> Unit = {},
    ): Socks5Server {
        val s = Socks5Server(LOOPBACK, credentials, targets, peers, resolve, limits, changed = changed, threads = threads)
        s.start(0)
        cleanup.addFirst(s::stop)
        return s
    }

    private fun connect(server: Socks5Server): Client {
        val c = Client(Socket(LOOPBACK, server.port))
        cleanup.addFirst { c.socket.close() }
        return c
    }

    /** A TCP server that hands each connection to [handle]. */
    private fun target(handle: (Socket) -> Unit): Int {
        val listener = ServerSocket(0, 50, LOOPBACK)
        cleanup.addFirst(listener::close)
        thread(isDaemon = true) {
            while (true) {
                val s = try {
                    listener.accept()
                } catch (_: IOException) {
                    return@thread
                }
                thread(isDaemon = true) { s.use { runCatching { handle(it) } } }
            }
        }
        return listener.localPort
    }

    private fun echo() = target { it.getInputStream().copyTo(it.getOutputStream()) }

    class Client(val socket: Socket) {
        val input = DataInputStream(socket.getInputStream())

        init {
            socket.soTimeout = 10_000
        }

        fun send(vararg bytes: Int) = send(ByteArray(bytes.size) { bytes[it].toByte() })

        fun send(bytes: ByteArray) = socket.getOutputStream().write(bytes)

        fun read(n: Int): List<Int> = ByteArray(n).also(input::readFully).map { it.toInt() and 0xFF }

        fun text(n: Int) = String(ByteArray(n).also(input::readFully))

        fun login(user: String = USER, pass: String = PASS): Int {
            send(5, 1, 2)
            assertEquals(listOf(5, 2), read(2))
            send(byteArrayOf(1, user.length.toByte()) + user.toByteArray() + pass.length.toByte() + pass.toByteArray())
            return read(2).also { assertEquals(1, it[0]) }[1]
        }

        fun ask(command: Int, address: InetAddress, port: Int): Int {
            send(byteArrayOf(5, command.toByte(), 0) + encodeAddress(address, port))
            return reply()
        }

        fun askName(name: String, port: Int): Int {
            send(byteArrayOf(5, 1, 0, 3, name.length.toByte()) + name.toByteArray() + (port shr 8).toByte() + port.toByte())
            return reply()
        }

        var boundPort = 0

        private fun reply(): Int {
            val head = read(4)
            assertEquals(5, head[0])
            read(if (head[3] == 1) 4 else 16)
            boundPort = input.readUnsignedShort()
            return head[1]
        }

        /** True when the other side has closed the connection. */
        fun isClosed() = try {
            input.read() < 0
        } catch (e: SocketTimeoutException) {
            throw e
        } catch (_: IOException) {
            true
        }
    }

    // ---- logging in

    @Test
    fun `refuses clients that offer no password`() {
        val s = server()
        for (methods in listOf(intArrayOf(5, 1, 0), intArrayOf(5, 2, 0, 1), intArrayOf(5, 0))) {
            val c = connect(s)
            c.send(*methods)
            assertEquals(listOf(5, 0xFF), c.read(2))
            assertTrue(c.isClosed())
        }
        assertEquals(0, s.stats().devices)
    }

    @Test
    fun `refuses a wrong password and closes`() {
        val s = server()
        for ((user, pass) in listOf(USER to "wrong", "wrong" to PASS, USER to "", USER to PASS + "x")) {
            val c = connect(s)
            assertEquals(1, c.login(user, pass))
            assertTrue(c.isClosed())
        }
        assertEquals(0, s.stats().devices)
    }

    @Test
    fun `needs no login when it has none`() {
        val s = server(credentials = null)
        val port = echo()
        for (methods in listOf(intArrayOf(5, 1, 0), intArrayOf(5, 2, 2, 0))) {
            val c = connect(s)
            c.send(*methods)
            assertEquals(listOf(5, 0), c.read(2))
            assertEquals(REP_SUCCEEDED, c.ask(1, LOOPBACK, port))
            c.send("hello".toByteArray())
            assertEquals("hello", c.text(5))
        }
        // This one insists on logging in.
        val c = connect(s)
        c.send(5, 1, 2)
        assertEquals(listOf(5, 0xFF), c.read(2))
        assertTrue(c.isClosed())
    }

    @Test
    fun `keeps its limits without a login`() {
        val s = server(Limits(handshakeTimeout = 300), targets = { false }, credentials = null)
        val refused = connect(s)
        refused.send(5, 1, 0)
        assertEquals(listOf(5, 0), refused.read(2))
        assertEquals(REP_NOT_ALLOWED, refused.ask(1, LOOPBACK, 80))
        val silent = connect(s)
        silent.send(5, 1, 0)
        assertEquals(listOf(5, 0), silent.read(2))
        assertTrue(silent.isClosed())
        val stranger = connect(server(peers = { false }, credentials = null))
        assertTrue(stranger.isClosed())
    }

    @Test
    fun `closes on nonsense`() {
        val s = server()
        connect(s).run { send("GET / HTTP/1.1\r\n\r\n".toByteArray()); assertTrue(isClosed()) }
        connect(s).run { send(4, 1, 0, 80, 1, 2, 3, 4, 0); assertTrue(isClosed()) }
    }

    // ---- CONNECT

    @Test
    fun `connects to IPv4 addresses and names`() {
        val port = echo()
        val s = server(resolve = { if (it == "echo.test") listOf(LOOPBACK) else throw UnknownHostException(it) })
        for (byName in listOf(false, true)) {
            val c = connect(s)
            assertEquals(0, c.login())
            assertEquals(0, if (byName) c.askName("echo.test", port) else c.ask(1, LOOPBACK, port))
            c.send("ping".toByteArray())
            assertEquals("ping", c.text(4))
        }
        val c = connect(s)
        c.login()
        assertEquals(REP_HOST_UNREACHABLE, c.askName("missing.test", port))
    }

    @Test
    fun `connects to IPv6 addresses`() {
        val six = InetAddress.getByName("::1")
        val listener = try {
            ServerSocket(0, 1, six)
        } catch (_: IOException) {
            return org.junit.Assume.assumeTrue("no IPv6 on this computer", false)
        }
        cleanup.addFirst(listener::close)
        thread(isDaemon = true) { listener.accept().use { it.getOutputStream().write("six".toByteArray()) } }
        val c = connect(server())
        c.login()
        assertEquals(0, c.ask(1, six, listener.localPort))
        assertEquals("six", c.text(3))
    }

    @Test
    fun `passes on half-closed connections both ways`() {
        // Answers only after it has seen the end of the question.
        val port = target { s ->
            val question = s.getInputStream().readBytes()
            s.getOutputStream().write(question.reversedArray())
        }
        val c = connect(server())
        c.login()
        c.ask(1, LOOPBACK, port)
        c.send("abc".toByteArray())
        c.socket.shutdownOutput()
        assertEquals("cba", String(c.input.readBytes()))
    }

    @Test
    fun `reports refused connections and unknown requests`() {
        val s = server()
        val free = ServerSocket(0, 1, LOOPBACK).use { it.localPort }
        assertEquals(REP_REFUSED, connect(s).run { login(); ask(1, LOOPBACK, free) })
        assertEquals(REP_COMMAND_NOT_SUPPORTED, connect(s).run { login(); ask(2, LOOPBACK, 80) })
        connect(s).run {
            login()
            send(5, 1, 0, 9, 0, 0)
            assertEquals(REP_ADDRESS_NOT_SUPPORTED, read(10)[1])
        }
    }

    @Test
    fun `asks the policy about every address a name resolves to`() {
        val touched = AtomicInteger()
        val port = target { touched.incrementAndGet() }
        val s = server(targets = { !it.isLoopbackAddress }, resolve = { listOf(LOOPBACK) })
        assertEquals(REP_NOT_ALLOWED, connect(s).run { login(); ask(1, LOOPBACK, port) })
        assertEquals(REP_NOT_ALLOWED, connect(s).run { login(); askName("rebind.test", port) })
        assertEquals(0, touched.get())
    }

    @Test
    fun `carries a lot of data intact on many connections at once`() {
        val port = echo()
        val s = server()
        val data = ByteArray(200_000) { (it * 31 shr 3).toByte() }
        val failures = AtomicInteger()
        val clients = List(40) {
            thread {
                try {
                    val c = Client(Socket(LOOPBACK, s.port))
                    c.socket.use {
                        c.login()
                        c.ask(1, LOOPBACK, port)
                        thread { c.send(data); c.socket.shutdownOutput() }
                        assertArrayEquals(data, c.input.readBytes())
                    }
                } catch (_: Throwable) {
                    failures.incrementAndGet()
                }
            }
        }
        clients.forEach { it.join(30_000) }
        assertEquals(0, failures.get())
        assertEquals(1, s.stats().devices)
        eventually { s.stats().connections == 0 }
    }

    // ---- limits

    @Test
    fun `gives a slow handshake one deadline, not one per byte`() {
        val s = server(Limits(handshakeTimeout = 400))
        val c = connect(s)
        val start = System.nanoTime()
        val dripping = thread {
            runCatching {
                c.send(5, 200)
                repeat(100) { Thread.sleep(100); c.send(0) }
            }
        }
        assertTrue(c.isClosed())
        val ms = (System.nanoTime() - start) / 1_000_000
        assertTrue("took $ms ms", ms in 300..3000)
        c.socket.close()
        dripping.join()
    }

    @Test
    fun `closes idle connections but not ones busy in one direction`() {
        val quiet = target { Thread.sleep(20_000) }
        val chatty = target { s -> repeat(12) { s.getOutputStream().write('x'.code); Thread.sleep(100) } }
        val s = server(Limits(idleTimeout = 400))
        val idle = connect(s).apply { login(); ask(1, LOOPBACK, quiet) }
        val busy = connect(s).apply { login(); ask(1, LOOPBACK, chatty) }
        assertEquals("xxxxxxxxxxxx", busy.text(12))
        assertTrue(idle.isClosed())
    }

    @Test
    fun `closes a connection whose client stops reading`() {
        val endless = target { s ->
            val block = ByteArray(64 * 1024)
            while (true) s.getOutputStream().write(block)
        }
        val s = server(Limits(idleTimeout = 400))
        val c = connect(s).apply { login(); ask(1, LOOPBACK, endless) }
        c.socket.shutdownOutput()
        eventually { s.stats().connections == 0 }
    }

    @Test
    fun `caps connections and strangers separately`() {
        val s = server(Limits(connections = 3, handshakes = 2))
        val hold = target { it.getInputStream().read() }
        val first = connect(s).apply { login(); ask(1, LOOPBACK, hold) }
        connect(s)
        connect(s)
        eventually { s.stats().connections == 3 }
        assertTrue(connect(s).isClosed())
        first.socket.close()
        eventually { s.stats().connections == 2 }
        assertTrue("two strangers are the limit", connect(s).isClosed())
    }

    @Test
    fun `turns away devices from other networks`() {
        assertTrue(connect(server(peers = { false })).isClosed())
    }

    @Test
    fun `counts devices, not connections`() {
        var time = 0L
        val d = Devices(linger = 100) { time }
        val a = InetAddress.getByName("192.168.43.10")
        val b = InetAddress.getByName("192.168.43.11")
        d.opened(a); d.opened(a); d.opened(b)
        assertEquals(0, d.count()) // nobody has asked for anything yet
        d.requested(a); d.requested(b)
        assertEquals(2, d.count())
        d.closed(a); d.closed(b)
        assertEquals("b leaves first", 100L, d.nextToLeave())
        time = 100
        assertEquals(1, d.count()) // a still has a connection
        assertEquals(null, d.nextToLeave())
        d.closed(a)
        assertEquals(1, d.count()) // and lingers after its last one
        assertEquals(200L, d.nextToLeave())
        time = 200
        assertEquals(0, d.count())
        assertEquals(null, d.nextToLeave())
    }

    @Test
    fun `lets in no more devices than the limit`() {
        var time = 0L
        val d = Devices(linger = 100, limit = 1) { time }
        val a = InetAddress.getByName("192.168.43.10")
        val b = InetAddress.getByName("192.168.43.11")
        fun use(address: InetAddress): Boolean {
            d.opened(address)
            return d.requested(address)
        }
        d.opened(b); d.closed(b) // only looking, which takes no place
        assertTrue(use(a))
        assertTrue("the same device again", use(a))
        assertFalse(use(b))
        d.closed(b)
        assertEquals("a refused device does not count", 1, d.count())
        d.closed(a); d.closed(a)
        assertFalse("the first one may be back in a moment", use(b))
        d.closed(b)
        time = 200
        assertTrue(use(b))
        assertFalse(use(a))
    }

    @Test
    fun `tells a device too many that it is not allowed`() {
        val s = server(Limits(devices = 0))
        val port = echo()
        for (command in listOf(1, 3)) {
            val c = connect(s)
            assertEquals("the password was right", 0, c.login())
            assertEquals(REP_NOT_ALLOWED, c.ask(command, LOOPBACK, port))
            assertTrue(c.isClosed())
        }
        assertEquals(0, s.stats().devices)
        eventually { s.stats().connections == 0 }
    }

    @Test
    fun `a device that only looks for the phone does not count, one that checks on it stays`() {
        val s = server(Limits(deviceLinger = 400), credentials = null)
        fun greet() {
            val c = connect(s)
            c.send(5, 1, 0)
            assertEquals(listOf(5, 0), c.read(2))
            c.socket.close()
        }
        greet()
        eventually { s.stats().connections == 0 }
        assertEquals(0, s.stats().devices)

        val used = connect(s)
        used.send(5, 1, 0)
        used.read(2)
        used.ask(1, LOOPBACK, echo())
        assertEquals(1, s.stats().devices)
        used.socket.close()
        // The desktop command says hello every few seconds, also when nothing is loaded.
        repeat(8) {
            Thread.sleep(100)
            greet()
            assertEquals(1, s.stats().devices)
        }
        eventually { s.stats().devices == 0 }
    }

    @Test
    fun `says when a device comes or goes, and nothing in between`() {
        val calls = AtomicInteger()
        val s = server(Limits(deviceLinger = 300), credentials = null, changed = { calls.incrementAndGet() })
        val port = echo()
        fun use() = connect(s).apply {
            send(5, 1, 0)
            read(2)
            ask(1, LOOPBACK, port)
        }
        assertEquals(0, calls.get())
        val first = use()
        assertEquals("it came", 1, calls.get())
        val more = List(3) { use() }
        first.send("hello".toByteArray())
        first.text(5)
        assertEquals("the same device", 1, calls.get())
        (more + first).forEach { it.socket.close() }
        // Nobody asks for the count here, as nobody does while the app shares.
        eventually { calls.get() == 2 }
        assertEquals(0, s.stats().devices)
        use()
        assertEquals("it is back", 3, calls.get())
    }

    @Test
    fun `a device leaves on time while the connection of another one is quiet`() {
        val now = AtomicLong(0)
        val left = CountDownLatch(1)
        val alarm = Alarm(now::get) { left.countDown(); null }
        thread(isDaemon = true, block = alarm::run)
        cleanup.addFirst(alarm::close)
        alarm.by(300_000) // a quiet connection may stay for five minutes
        alarm.by(null)
        alarm.by(50)
        Thread.sleep(20)
        assertEquals("not before it is due", 1, left.count)
        now.set(50)
        assertTrue(left.await(3, TimeUnit.SECONDS))
    }

    @Test
    fun `sleeps while there is nothing to wait for`() {
        val checks = AtomicInteger()
        val asked = AtomicInteger()
        val alarm = Alarm({ asked.incrementAndGet(); System.nanoTime() / 1_000_000 }) {
            if (checks.incrementAndGet() == 1) throw OutOfMemoryError("the first time")
            null
        }
        val runs = thread(isDaemon = true, block = alarm::run)
        alarm.by(0)
        eventually { checks.get() == 2 } // it tried again
        val before = asked.get()
        Thread.sleep(300)
        assertEquals(before, asked.get())
        alarm.close()
        runs.join(3_000)
        assertFalse(runs.isAlive)
    }

    // ---- UDP

    private fun udpEcho(): DatagramSocket {
        val socket = DatagramSocket(InetSocketAddress(LOOPBACK, 0))
        cleanup.addFirst(socket::close)
        thread(isDaemon = true) {
            val p = DatagramPacket(ByteArray(2000), 2000)
            runCatching { while (true) { p.length = 2000; socket.receive(p); socket.send(p) } }
        }
        return socket
    }

    private fun DatagramSocket.exchange(relay: Int, message: ByteArray, wait: Int = 5000): ByteArray? {
        soTimeout = wait
        send(DatagramPacket(message, message.size, LOOPBACK, relay))
        val p = DatagramPacket(ByteArray(2000), 2000)
        return try {
            receive(p)
            p.data.copyOf(p.length)
        } catch (_: SocketTimeoutException) {
            null
        }
    }

    private fun udpSocket() = DatagramSocket(InetSocketAddress(LOOPBACK, 0)).also { cleanup.addFirst(it::close) }

    @Test
    fun `relays UDP for the client that asked, and nobody else`() {
        val echo = udpEcho()
        val s = server(resolve = { listOf(LOOPBACK) })
        val c = connect(s)
        c.login()
        assertEquals(0, c.ask(3, InetAddress.getByName("0.0.0.0"), 0))
        val mine = udpSocket()
        val header = byteArrayOf(0, 0, 0) + encodeAddress(LOOPBACK, echo.localPort)

        assertArrayEquals(header + "hi".toByteArray(), mine.exchange(c.boundPort, header + "hi".toByteArray()))
        val port = echo.localPort
        val named = byteArrayOf(0, 0, 0, 3, 4) + "echo".toByteArray() + (port shr 8).toByte() + port.toByte()
        assertArrayEquals(header + "yo".toByteArray(), mine.exchange(c.boundPort, named + "yo".toByteArray()))

        assertEquals("another socket", null, udpSocket().exchange(c.boundPort, header + "no".toByteArray(), 300))
        val fragment = header.copyOf().also { it[2] = 1 }
        assertEquals("a fragment", null, mine.exchange(c.boundPort, fragment + "no".toByteArray(), 300))
        for (length in 0 until header.size) mine.exchange(c.boundPort, header.copyOf(length), 1) // must not break it
        assertArrayEquals(header + "ok".toByteArray(), mine.exchange(c.boundPort, header + "ok".toByteArray()))

        c.socket.close()
        eventually { mine.exchange(c.boundPort, header + "x".toByteArray(), 100) == null }
    }

    @Test
    fun `applies the policy to UDP`() {
        val echo = udpEcho()
        val c = connect(server(targets = { false }))
        c.login()
        assertEquals(0, c.ask(3, LOOPBACK, 0))
        val message = byteArrayOf(0, 0, 0) + encodeAddress(LOOPBACK, echo.localPort) + 1
        assertEquals(null, udpSocket().exchange(c.boundPort, message, 300))
    }

    @Test
    fun `asks the policy about a name again for every datagram`() {
        val echo = udpEcho()
        var local = false // the phone moves to a network that has this address
        val lookups = AtomicInteger()
        val c = connect(server(targets = { !local }, resolve = { lookups.incrementAndGet(); listOf(LOOPBACK) }))
        c.login()
        c.ask(3, LOOPBACK, 0)
        val port = echo.localPort
        val message = byteArrayOf(0, 0, 0, 3, 4) + "echo".toByteArray() + (port shr 8).toByte() + port.toByte() + 7
        val mine = udpSocket()
        repeat(2) { assertEquals(7.toByte(), mine.exchange(c.boundPort, message)?.last()) }
        assertEquals("the name is looked up once", 1, lookups.get())
        local = true
        assertEquals(null, mine.exchange(c.boundPort, message, 300))
        local = false
        assertEquals(7.toByte(), mine.exchange(c.boundPort, message)?.last())
    }

    @Test
    fun `closes an idle UDP association`() {
        val c = connect(server(Limits(udpIdleTimeout = 300)))
        c.login()
        c.ask(3, LOOPBACK, 0)
        assertTrue(c.isClosed())
    }

    // ---- start and stop

    @Test
    fun `cleans up without a new thread`() {
        var full = false
        val s = server()
        val waiting = connect(s)
        val close = Reserved("test", { work ->
            if (full) throw OutOfMemoryError("pthread_create failed")
            Thread(work)
        }) { s.stop() }
        assertTrue(s.isRunning)
        full = true
        close.run()
        assertTrue(waiting.isClosed())
        eventually { !s.isRunning }
    }

    @Test
    fun `running out of threads costs one connection, not the app`() {
        val escaped = AtomicInteger()
        val full = AtomicInteger() // how many more threads there is no memory for
        val pool = object : ThreadPoolExecutor(0, 100, 1, TimeUnit.SECONDS, SynchronousQueue(), { work ->
            Thread(work).apply { setUncaughtExceptionHandler { _, _ -> escaped.incrementAndGet() } }
        }) {
            override fun execute(command: Runnable) {
                if (full.getAndUpdate { maxOf(it - 1, 0) } > 0) throw OutOfMemoryError("pthread_create failed")
                super.execute(command)
            }
        }
        val s = server(threads = pool)
        val port = echo()
        for (command in listOf(1, 3)) {
            val c = connect(s)
            assertEquals(0, c.login())
            full.set(1)
            assertEquals(0, c.ask(command, LOOPBACK, if (command == 1) port else 0))
            assertTrue(c.isClosed())
        }
        val c = connect(s)
        c.login()
        assertEquals(0, c.ask(1, LOOPBACK, port))
        c.send(7)
        assertEquals(listOf(7), c.read(1))
        assertEquals(0, escaped.get())
    }

    @Test
    fun `a dead address leaves time for the next one`() {
        val dead = InetAddress.getByName("192.0.2.1") // reserved for documentation
        val s = server(Limits(connectTimeout = 2_000), resolve = { listOf(dead, LOOPBACK) })
        val c = connect(s)
        c.login()
        assertEquals(0, c.askName("two.test", echo()))
    }

    @Test
    fun `stop during start leaves no open port`() {
        val s = Socks5Server(LOOPBACK, Credentials(USER, PASS), { true })
        s.stop()
        for (attempt in 1..2) assertThrows(IOException::class.java) { s.start(0) }
        assertFalse(s.isRunning)
        assertEquals(0, s.port)
    }

    @Test
    fun `stop closes everything at once`() {
        val end = CountDownLatch(1)
        val s = server(changed = { end.countDown() })
        val waiting = connect(s)
        val active = connect(s).apply { login(); ask(1, LOOPBACK, target { Thread.sleep(20_000) }) }
        val port = s.port
        val stopped = CountDownLatch(1)
        thread { s.stop(); stopped.countDown() }
        assertTrue(stopped.await(3, TimeUnit.SECONDS))
        assertTrue(waiting.isClosed())
        assertTrue(active.isClosed())
        assertTrue("it says that it has ended", end.await(3, TimeUnit.SECONDS))
        assertFalse(s.isRunning)
        assertEquals(0, s.stats().connections)
        assertThrows(IOException::class.java) { Socket(LOOPBACK, port).close() }
        ServerSocket(port, 1, LOOPBACK).close() // the port is free again
    }

    @Test
    fun `can try the next port when one is taken`() {
        val taken = ServerSocket(0, 1, LOOPBACK)
        cleanup.addFirst(taken::close)
        val s = Socks5Server(LOOPBACK, Credentials(USER, PASS), { true })
        cleanup.addFirst(s::stop)
        assertThrows(IOException::class.java) { s.start(taken.localPort) }
        s.start(0)
        assertEquals(0, connect(s).login())
    }

    private fun eventually(condition: () -> Boolean) {
        repeat(100) {
            if (condition()) return
            Thread.sleep(50)
        }
        throw AssertionError("it did not happen within 5 seconds")
    }
}
