// Socks5Server.kt — a minimal, readable SOCKS5 server (RFC 1928) for the share
// mode. It is deliberately simple: no-auth, CONNECT only, blocking threads.
//
// This is a working reference, not production: see TODO(agent) at the bottom
// for everything the plan requires that this file does not do yet.
package com.example.tlu.socks

import java.io.DataInputStream
import java.io.InputStream
import java.io.OutputStream
import java.net.InetAddress
import java.net.Socket
import java.net.ServerSocket
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import kotlin.concurrent.thread

class Socks5Server(
    private val port: Int,
    private val onTraffic: (up: Long, down: Long) -> Unit = { _, _ -> },
    private val onClients: (Int) -> Unit = {},
) {
    companion object {
        const val DEFAULT_PORT = 1080

        const val VER = 0x05
        const val AUTH_NONE = 0x00
        const val AUTH_NO_ACCEPTABLE = 0xFF

        const val CMD_CONNECT = 0x01
        const val CMD_BIND = 0x02
        const val CMD_UDP_ASSOCIATE = 0x03

        const val ATYP_IPV4 = 0x01
        const val ATYP_DOMAIN = 0x03
        const val ATYP_IPV6 = 0x04

        const val REP_SUCCEEDED = 0x00
        const val REP_GENERAL_FAILURE = 0x01
        const val REP_NOT_ALLOWED = 0x02
        const val REP_NETWORK_UNREACHABLE = 0x03
        const val REP_HOST_UNREACHABLE = 0x04
        const val REP_CONNECTION_REFUSED = 0x05
        const val REP_COMMAND_NOT_SUPPORTED = 0x07
        const val REP_ADDR_TYPE_NOT_SUPPORTED = 0x08
    }

    @Volatile
    private var running = false
    private var listen: ServerSocket? = null
    private val clients = AtomicInteger(0)
    private val upBytes = AtomicLong(0)
    private val downBytes = AtomicLong(0)

    /** Starts accepting; blocks until [stop]. Call from an IO thread. */
    fun start() {
        val ss = ServerSocket(port) // binds 0.0.0.0:port
        listen = ss
        running = true
        try {
            while (running) {
                val c = try {
                    ss.accept()
                } catch (e: Exception) {
                    break
                }
                val n = clients.incrementAndGet()
                onClients(n)
                thread(name = "socks5-client-$n") { handle(c) }
            }
        } finally {
            ss.close()
        }
    }

    fun stop() {
        running = false
        try { listen?.close() } catch (_: Exception) {}
        onClients(0)
    }

    fun activeClients(): Int = clients.get()

    // ------------------------------------------------------------ per client

    private fun handle(client: Socket) {
        try {
            client.soTimeout = 30_000 // handshake timeout; cleared after CONNECT
            val inp = client.getInputStream()
            val out = client.getOutputStream()
            val din = DataInputStream(inp)

            if (!greet(din, out)) return

            val hdr = ByteArray(4)
            if (!readFully(din, hdr)) return
            if (hdr[0].toInt() != VER) return
            val cmd = hdr[1].toInt()
            val atyp = hdr[3].toInt()

            val host: String
            val port: Int
            when (atyp) {
                ATYP_IPV4 -> {
                    val b = ByteArray(4); if (!readFully(din, b)) return
                    host = InetAddress.getByAddress(b).hostAddress!!
                    port = readPort(din) ?: return
                }
                ATYP_IPV6 -> {
                    val b = ByteArray(16); if (!readFully(din, b)) return
                    host = InetAddress.getByAddress(b).hostAddress!!
                    port = readPort(din) ?: return
                }
                ATYP_DOMAIN -> {
                    val len = din.read(); if (len <= 0) return
                    val b = ByteArray(len); if (!readFully(din, b)) return
                    host = String(b, Charsets.UTF_8)
                    port = readPort(din) ?: return
                }
                else -> { reply(out, REP_ADDR_TYPE_NOT_SUPPORTED); return }
            }

            if (cmd != CMD_CONNECT) {
                // BIND and UDP ASSOCIATE are TODO(agent) — see below.
                reply(out, REP_COMMAND_NOT_SUPPORTED)
                return
            }

            // TODO(agent): enforce the plan limit here: count distinct client
            // IPs; if over the limit reply REP_NOT_ALLOWED (0x02) and close.
            // TODO(agent): accept the target only if it is a public address —
            // refuse the phone's own LAN (SSRF into the hotspot) if desired.

            val target = Socket()
            try {
                // connect on the phone's default (mobile data) network. Android
                // routes app sockets by the default network; do NOT bind to the
                // hotspot interface (there is no internet on it anyway).
                target.connect(java.net.InetSocketAddress(host, port), 10_000)
                target.tcpNoDelay = true
                client.tcpNoDelay = true
                client.soTimeout = 0
                reply(out, REP_SUCCEEDED)
                relay(client, target)
            } catch (e: Exception) {
                reply(out, REP_HOST_UNREACHABLE)
            } finally {
                try { target.close() } catch (_: Exception) {}
            }
        } catch (_: Exception) {
            // client went away mid-handshake
        } finally {
            try { client.close() } catch (_: Exception) {}
            onClients(clients.decrementAndGet())
        }
    }

    private fun greet(din: DataInputStream, out: OutputStream): Boolean {
        val ver = din.read()
        if (ver != VER) return false
        val nmethods = din.read()
        if (nmethods <= 0) return false
        val methods = ByteArray(nmethods)
        if (!readFully(din, methods)) return false
        val noAuth = methods.any { it.toInt() and 0xFF == AUTH_NONE }
        if (!noAuth) {
            out.write(byteArrayOf(VER.toByte(), AUTH_NO_ACCEPTABLE.toByte()))
            out.flush()
            return false
        }
        out.write(byteArrayOf(VER.toByte(), AUTH_NONE.toByte()))
        out.flush()
        return true
    }

    private fun reply(out: OutputStream, rep: Int) {
        // BND.ADDR/BND.PORT are 0.0.0.0:0 — clients ignore them for CONNECT.
        out.write(byteArrayOf(VER.toByte(), rep.toByte(), 0x00, ATYP_IPV4.toByte(), 0, 0, 0, 0, 0, 0))
        out.flush()
    }

    private fun readPort(din: DataInputStream): Int? {
        val hi = din.read(); val lo = din.read()
        if (hi < 0 || lo < 0) return null
        return (hi shl 8) or lo
    }

    private fun readFully(din: DataInputStream, buf: ByteArray): Boolean {
        var off = 0
        while (off < buf.size) {
            val n = din.read(buf, off, buf.size - off)
            if (n < 0) return false
            off += n
        }
        return true
    }

    private fun relay(a: Socket, b: Socket) {
        val t = thread(name = "socks5-relay") {
            try {
                pipe(a.getInputStream(), b.getOutputStream(), upBytes)
            } catch (_: Exception) {
            } finally {
                try { b.shutdownOutput() } catch (_: Exception) {}
            }
        }
        try {
            pipe(b.getInputStream(), a.getOutputStream(), downBytes)
        } catch (_: Exception) {
        } finally {
            try { t.join(1000) } catch (_: Exception) {}
            try { a.close() } catch (_: Exception) {}
            try { b.close() } catch (_: Exception) {}
        }
    }

    private fun pipe(inp: InputStream, out: OutputStream, counter: AtomicLong) {
        val buf = ByteArray(16 * 1024)
        while (true) {
            val n = inp.read(buf)
            if (n < 0) break
            out.write(buf, 0, n)
            out.flush()
            counter.addAndGet(n.toLong())
            onTraffic(upBytes.get(), downBytes.get())
        }
    }
}

/*
 TODO(agent) — what a shippable server needs on top of this file:
   1. UDP ASSOCIATE (0x03): reply with the relay address, keep the TCP control
      connection open, and forward UDP datagrams from a DatagramSocket that is
      protected/app-owned. This is required for QUIC (HTTP/3) and some games;
      without it sing-box simply falls back to TCP. The vendor's own desktop
      config rejects IPv6 and keeps QUIC optional, so UDP is a "nice to have"
      for MVP, required for parity.
   2. Per-session auth (RFC 1929) when the QR carries a token: greeting reply
      0x02 then read user/pass; this is what HotShare does and the vendor lacks.
   3. Device limit + quota: distinct client IPs are already counted per socket;
      move the counter to a set of source addresses, and add the
      "desktop_client_connected" / "device_limit" phone events.
   4. Idle timeout 300 s, max concurrent connections, half-close handling.
   5. Bind the listener to the hotspot interface only (WifiManager's hotspot
      AP interface) instead of 0.0.0.0 if the phone is also on Wi-Fi, and
      protect() the outbound sockets from the VPN (share mode has no VPN).
   6. Observability: counters per client for the UI device list.
*/
