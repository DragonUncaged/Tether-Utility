package com.dragonuncaged.tetherutility.share

import com.dragonuncaged.tetherutility.proxy.Credentials
import java.io.File
import java.io.FileNotFoundException
import java.io.IOException
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json

/** "Require a password", and the login for it. While it is off the login is only remembered. */
@Serializable
data class LoginSetting(val required: Boolean = false, val user: String = "", val pass: String = "") {

    /** Switches the setting. The first time on, it comes with a login that nobody can guess. */
    fun require(on: Boolean): LoginSetting {
        if (!on || user.isNotBlank() || pass.isNotBlank()) return copy(required = on)
        val made = Credentials.generate()
        return LoginSetting(true, made.user, made.pass)
    }

    val isUsable: Boolean get() = !required || (fits(user) && fits(pass))

    /** What the proxy asks for: nothing when the setting is off. */
    fun credentials(): Credentials? {
        check(isUsable)
        // The desktop command drops spaces around what is typed there.
        return if (required) Credentials(user.trim(), pass.trim()) else null
    }

    private fun fits(text: String) =
        text.trim().toByteArray().size in 1..MAX_BYTES && text.none { it.isISOControl() }

    companion object {
        /** SOCKS allows 255, but then the pairing text could get too long. */
        const val MAX_BYTES = 63
    }
}

/** Keeps the [LoginSetting] in [file], which belongs in a folder that is not backed up. */
class LoginStore(private val file: File) {

    fun load(): LoginSetting = try {
        Json.decodeFromString(LoginSetting.serializer(), file.readText())
    } catch (_: FileNotFoundException) {
        LoginSetting()
    } catch (e: Exception) {
        if (e !is IOException && e !is SerializationException) throw e
        // Whoever wanted a password must not lose it without noticing.
        LoginSetting().require(true)
    }

    /** Returns false, and keeps the old setting, when the phone's storage is full. */
    fun save(setting: LoginSetting): Boolean {
        val new = File(file.path + ".new")
        return try {
            new.writeText(Json.encodeToString(LoginSetting.serializer(), setting))
            new.renameTo(file)
        } catch (_: IOException) {
            false
        }
    }
}
