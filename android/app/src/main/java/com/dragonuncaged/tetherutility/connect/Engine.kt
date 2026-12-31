package com.dragonuncaged.tetherutility.connect

import com.dragonuncaged.tetherutility.pairing.PairingPayload
import java.net.InetAddress
import java.util.concurrent.locks.ReentrantLock
import kotlin.concurrent.withLock

/** hev-socks5-tunnel, which turns the VPN's packets into connections to the proxy. See jni/engine.c. */
private object Engine {
    init {
        System.loadLibrary("tether-engine")
    }

    external fun run(config: ByteArray, tun: Int): Int

    external fun stop()

    external fun traffic(): LongArray
}

/**
 * One run of the engine on the VPN's file descriptor, which stays the caller's:
 * it must stay open until [close] has returned.
 */
class EngineRun(config: String, tun: Int) {
    @Volatile
    private var closed = false

    private val thread = Thread({
        // The engine keeps its state in global variables, so there can only be one.
        ONE.withLock { if (!closed) Engine.run(config.toByteArray(), tun) }
    }, "engine").apply { start() }

    val isRunning: Boolean get() = thread.isAlive

    /** Bytes sent and received by the phone's apps. */
    fun traffic(): Pair<Long, Long> = Engine.traffic().let { (sent, received) -> sent to received }

    /** Takes a moment, so do not call it on the main thread. */
    fun close() {
        closed = true
        if (thread.isAlive) Engine.stop()
        thread.join(5_000)
    }

    private companion object {
        val ONE = ReentrantLock()
    }
}

/** The engine's settings, as YAML. They may contain a password: do not log or store them. */
fun engineConfig(phone: InetAddress, port: Int, auth: PairingPayload.Auth?, mtu: Int): String {
    val address = quoted(phone.hostAddress.orEmpty())
    return listOfNotNull(
        "tunnel:",
        "  mtu: $mtu",
        "socks5:",
        "  address: $address",
        "  port: $port",
        auth?.let { "  username: ${quoted(it.user)}" },
        auth?.let { "  password: ${quoted(it.pass)}" },
        "  udp: udp",
        "  udp-address: $address",
        "misc:",
        "  log-file: 'null'",
        "  max-session-count: 256",
    ).joinToString("\n")
}

/** A double-quoted YAML string. Everything unusual is written as an escape. */
private fun quoted(text: String): String = buildString {
    append('"')
    text.codePoints().forEach { c ->
        when (c) {
            '"'.code, '\\'.code -> append('\\').appendCodePoint(c)
            in 0x20..0x7E -> appendCodePoint(c)
            else -> append("\\U%08X".format(c))
        }
    }
    append('"')
}
