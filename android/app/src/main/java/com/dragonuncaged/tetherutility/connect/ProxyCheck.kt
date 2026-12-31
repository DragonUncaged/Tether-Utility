package com.dragonuncaged.tetherutility.connect

import com.dragonuncaged.tetherutility.pairing.PairingPayload
import com.dragonuncaged.tetherutility.proxy.ATYP_IPV4
import com.dragonuncaged.tetherutility.proxy.ATYP_IPV6
import com.dragonuncaged.tetherutility.proxy.AUTH_NONE
import com.dragonuncaged.tetherutility.proxy.AUTH_NOT_ACCEPTABLE
import com.dragonuncaged.tetherutility.proxy.AUTH_PASSWORD
import com.dragonuncaged.tetherutility.proxy.AUTH_VERSION
import com.dragonuncaged.tetherutility.proxy.CMD_UDP_ASSOCIATE
import com.dragonuncaged.tetherutility.proxy.REP_NOT_ALLOWED
import com.dragonuncaged.tetherutility.proxy.REP_SUCCEEDED
import com.dragonuncaged.tetherutility.proxy.VERSION
import java.io.DataInputStream
import java.io.EOFException
import java.io.IOException
import java.net.InetSocketAddress
import java.net.Socket

/**
 * Whether a sharing phone is at [address] and lets us in: null, or what is wrong.
 * It logs in and asks for a UDP association, which is given back at once. That
 * shows everything the tunnel needs without reaching for any website.
 */
fun checkProxy(socket: Socket, address: InetSocketAddress, auth: PairingPayload.Auth?, timeout: Int): ConnectError? = try {
    socket.use {
        it.connect(address, timeout)
        it.soTimeout = timeout
        talk(it, auth)
    }
} catch (_: EOFException) { // it hung up in the middle, as other kinds of servers do
    ConnectError.NOT_A_PHONE
} catch (_: IOException) {
    ConnectError.NO_ANSWER
}

private fun talk(socket: Socket, auth: PairingPayload.Auth?): ConnectError? {
    val input = DataInputStream(socket.getInputStream())
    val output = socket.getOutputStream()

    // Offers one way only, the way the engine will use.
    val method = if (auth != null) AUTH_PASSWORD else AUTH_NONE
    output.write(byteArrayOf(VERSION.toByte(), 1, method.toByte()))
    if (input.readUnsignedByte() != VERSION) return ConnectError.NOT_A_PHONE
    when (input.readUnsignedByte()) {
        method -> {}
        AUTH_NOT_ACCEPTABLE -> return if (auth == null) ConnectError.LOGIN_WANTED else ConnectError.LOGIN_NOT_WANTED
        else -> return ConnectError.NOT_A_PHONE
    }

    if (auth != null) {
        val user = auth.user.toByteArray()
        val pass = auth.pass.toByteArray()
        output.write(byteArrayOf(AUTH_VERSION.toByte(), user.size.toByte()) + user + pass.size.toByte() + pass)
        if (input.readUnsignedByte() != AUTH_VERSION) return ConnectError.NOT_A_PHONE
        if (input.readUnsignedByte() != 0) return ConnectError.WRONG_PASSWORD
    }

    output.write(byteArrayOf(VERSION.toByte(), CMD_UDP_ASSOCIATE.toByte(), 0, ATYP_IPV4.toByte(), 0, 0, 0, 0, 0, 0))
    if (input.readUnsignedByte() != VERSION) return ConnectError.NOT_A_PHONE
    val reply = input.readUnsignedByte()
    input.readUnsignedByte()
    val type = input.readUnsignedByte()
    if (type == ATYP_IPV4 || type == ATYP_IPV6) input.readFully(ByteArray(if (type == ATYP_IPV4) 6 else 18))
    return when (reply) {
        REP_SUCCEEDED -> null
        REP_NOT_ALLOWED -> ConnectError.DEVICE_LIMIT
        else -> ConnectError.NO_ANSWER
    }
}
