package com.dragonuncaged.tetherutility.proxy

import java.security.MessageDigest
import java.security.SecureRandom

/** The proxy's username and password (RFC 1929), made anew for every sharing session. */
class Credentials(val user: String, val pass: String) {

    /** Takes the same time wherever the first difference is. */
    fun matches(user: ByteArray, pass: ByteArray): Boolean {
        val userOk = MessageDigest.isEqual(user, this.user.toByteArray())
        val passOk = MessageDigest.isEqual(pass, this.pass.toByteArray())
        return userOk and passOk
    }

    companion object {
        // People may have to type these, so no 0/O, 1/l/I. 16 characters out of 56 are 92 bits.
        private const val ALPHABET = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

        fun generate(random: SecureRandom = SecureRandom()): Credentials {
            fun text(length: Int) = String(CharArray(length) { ALPHABET[random.nextInt(ALPHABET.length)] })
            return Credentials("tu-" + text(5), text(16))
        }
    }
}
