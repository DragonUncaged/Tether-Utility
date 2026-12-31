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

    private fun phone(limits: Limits = Limits(), login: Credentials? = Credentials("user", "pass")): Int {
        val server = Socks5Server(loopback, login, { true }, limits = limits)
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

    private fun check(port: Int, auth: Auth? = Auth("user", "pass"), timeout: Int = 5_000) =
        checkProxy(Socket(), InetSocketAddress(loopback, port), auth, timeout)

    @Test
    fun `is happy with a sharing phone`() {
        val port = phone()
        repeat(3) { assertEquals(null, check(port)) }
    }

    @Test
    fun `tells a wrong password from a wrong place`() {
        assertEquals(ConnectError.WRONG_PASSWORD, check(phone(), Auth("user", "old")))
        assertEquals(ConnectError.WRONG_PASSWORD, check(phone(), Auth("ß".repeat(127), "pass")))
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
    fun `needs a login exactly if the phone does`() {
        val open = phone(login = null)
        assertEquals(null, check(open, null))
        assertEquals(ConnectError.LOGIN_WANTED, check(phone(), null))
        assertEquals(ConnectError.LOGIN_NOT_WANTED, check(open))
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
