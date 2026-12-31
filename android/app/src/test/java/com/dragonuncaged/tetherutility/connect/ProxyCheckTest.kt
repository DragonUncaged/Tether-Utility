package com.dragonuncaged.tetherutility.connect

import com.dragonuncaged.tetherutility.pairing.PairingPayload.Auth
import com.dragonuncaged.tetherutility.proxy.Credentials
import com.dragonuncaged.tetherutility.proxy.Limits
import com.dragonuncaged.tetherutility.proxy.Socks5Server
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.ServerSocket
import java.net.Socket
import kotlin.concurrent.thread
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Test

/** Against the app's own proxy, so both halves of the app have to agree. */
class ProxyCheckTest {
    private val loopback = InetAddress.getByName("127.0.0.1")
    private val cleanup = ArrayDeque<() -> Unit>()

    @After
    fun tearDown() = cleanup.forEach { it() }

    private fun phone(limits: Limits = Limits()): Int {
        val server = Socks5Server(loopback, Credentials("user", "pass"), { true }, limits = limits)
        server.start(0)
        cleanup.addFirst(server::stop)
        return server.port
    }

    /** Something else that listens there, and does [talk] with everyone who connects. */
    private fun stranger(talk: (Socket) -> Unit): Int {
        val listener = ServerSocket(0, 5, loopback)
        cleanup.addFirst(listener::close)
        thread(isDaemon = true) { runCatching { while (true) listener.accept().use { runCatching { talk(it) } } } }
        return listener.localPort
    }

    private fun check(port: Int, user: String = "user", pass: String = "pass", timeout: Int = 5_000) =
        checkProxy(Socket(), InetSocketAddress(loopback, port), Auth(user, pass), timeout)

    @Test
    fun `is happy with a sharing phone`() {
        val port = phone()
        repeat(3) { assertEquals(null, check(port)) }
    }

    @Test
    fun `tells a wrong password from a wrong place`() {
        assertEquals(ConnectError.WRONG_PASSWORD, check(phone(), pass = "old"))
        assertEquals(ConnectError.WRONG_PASSWORD, check(phone(), user = "ß".repeat(127)))
        val closed = ServerSocket(0, 1, loopback).use { it.localPort }
        assertEquals(ConnectError.NO_ANSWER, check(closed))
    }

    @Test
    fun `does not hand the password to other servers`() {
        for (answer in listOf("HTTP/1.1 400 Bad Request\r\n\r\n".toByteArray(), byteArrayOf(5, 0), byteArrayOf())) {
            var heard = 0
            val port = stranger {
                it.getInputStream().read(ByteArray(3))
                it.getOutputStream().write(answer)
                it.shutdownOutput()
                heard = it.getInputStream().readBytes().size
            }
            assertEquals(ConnectError.NOT_A_PHONE, check(port))
            assertEquals(0, heard)
        }
    }

    @Test
    fun `connects without a login only if the phone has none`() {
        val open = stranger {
            it.getInputStream().read(ByteArray(3))
            it.getOutputStream().write(byteArrayOf(5, 0))
            it.getInputStream().read(ByteArray(10))
            it.getOutputStream().write(byteArrayOf(5, 0, 0, 1, 127, 0, 0, 1, 4, 56))
        }
        assertEquals(null, checkProxy(Socket(), InetSocketAddress(loopback, open), null, 5_000))
        assertEquals(ConnectError.OTHER_LOGIN, checkProxy(Socket(), InetSocketAddress(loopback, phone()), null, 5_000))
        val refuses = stranger {
            it.getInputStream().read(ByteArray(3))
            it.getOutputStream().write(byteArrayOf(5, -1))
        }
        assertEquals(ConnectError.OTHER_LOGIN, check(refuses))
    }

    @Test
    fun `gives up on a server that says nothing`() {
        val port = stranger { Thread.sleep(3_000) }
        assertEquals(ConnectError.NO_ANSWER, check(port, timeout = 200))
    }

    @Test
    fun `notices that the phone serves enough devices already`() {
        assertEquals(ConnectError.DEVICE_LIMIT, check(phone(Limits(devices = 0))))
    }
}
