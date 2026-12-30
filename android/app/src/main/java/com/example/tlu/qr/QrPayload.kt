// QrPayload.kt — the phone side of the QR schema (must stay byte-compatible
// with research/templates/desktop/internal/qrpayload/qrpayload.go and
// schemas/qr-payload.v1.json).
//
// v1: {"v":1,"t":"tlu","name":"...","wifi":{"s":"..","p":"..","sec":"WPA"},
//      "socks":{"h":"192.168.43.1","p":1080,"auth":null},"quota":{"devices":5}}
package com.example.tlu.qr

import org.json.JSONObject

data class QrWifi(val ssid: String, val password: String, val sec: String = "WPA")
data class QrSocks(val host: String, val port: Int, val user: String? = null, val pass: String? = null)
data class QrQuota(val devices: Int)

data class QrPayload(
    val name: String? = null,
    val wifi: QrWifi? = null,
    val socks: QrSocks,
    val quota: QrQuota? = null,
) {
    companion object {
        const val VERSION = 1
        const val TYPE = "tlu"

        /** Encode as the strict v1 JSON. wifi is omitted when null. */
        fun encode(p: QrPayload): String {
            val root = JSONObject()
            root.put("v", VERSION)
            root.put("t", TYPE)
            p.name?.let { root.put("name", it) }
            p.wifi?.let { w ->
                root.put("wifi", JSONObject().apply {
                    put("s", w.ssid)
                    put("p", w.password)
                    put("sec", w.sec)
                })
            }
            root.put("socks", JSONObject().apply {
                put("h", p.socks.host)
                put("p", p.socks.port)
                if (p.socks.user != null && p.socks.pass != null) {
                    put("auth", JSONObject().apply {
                        put("user", p.socks.user)
                        put("pass", p.socks.pass)
                    })
                } else {
                    put("auth", JSONObject.NULL)
                }
            })
            p.quota?.let { q -> root.put("quota", JSONObject().apply { put("devices", q.devices) }) }
            return root.toString() // compact
        }

        /**
         * Decode the QR text. Accepts the v1 JSON, a plain "host:port", and the
         * ZXing WIFI:T:WPA;S:..;P:..;; string (no socks -> the caller must then
         * discover the phone with the desktop-style probe sweep).
         */
        fun parse(text: String): ParseResult {
            val t = text.trim()
            if (t.startsWith("{")) {
                val o = try { JSONObject(t) } catch (e: Exception) { return ParseResult.Failure("not JSON") }
                if (o.optInt("v", -1) != VERSION) return ParseResult.Failure("unsupported version")
                if (o.optString("t") != TYPE) return ParseResult.Failure("unexpected type")
                val s = o.optJSONObject("socks") ?: return ParseResult.Failure("missing socks")
                val port = s.optInt("p", 0)
                if (port !in 1..65535) return ParseResult.Failure("bad port")
                val auth = s.optJSONObject("auth")
                val wifi = o.optJSONObject("wifi")?.let {
                    QrWifi(it.optString("s"), it.optString("p"), it.optString("sec", "WPA"))
                }
                val quota = o.optJSONObject("quota")?.let { QrQuota(it.optInt("devices", 0)) }
                return ParseResult.Success(
                    QrPayload(
                        name = o.optString("name").ifEmpty { null },
                        wifi = wifi,
                        socks = QrSocks(s.optString("h"), port, auth?.optString("user"), auth?.optString("pass")),
                        quota = quota,
                    )
                )
            }
            if (t.startsWith("WIFI:", ignoreCase = true)) {
                return parseWifiString(t)?.let { ParseResult.Success(it) } ?: ParseResult.Failure("bad WIFI string")
            }
            return parseHostPort(t)?.let { ParseResult.Success(it) } ?: ParseResult.Failure("unrecognised QR")
        }

        private fun parseHostPort(t: String): QrPayload? {
            val i = t.lastIndexOf(':')
            if (i <= 0) return null
            val port = t.substring(i + 1).toIntOrNull() ?: return null
            if (port !in 1..65535) return null
            return QrPayload(socks = QrSocks(t.substring(0, i), port))
        }

        private fun parseWifiString(t: String): QrPayload? {
            var ssid: String? = null
            var pass = ""
            var sec = "WPA"
            val body = t.substring(5)
            var i = 0
            while (i < body.length) {
                val semi = body.indexOf(';', i)
                val part = if (semi < 0) body.substring(i) else body.substring(i, semi)
                val c = part.indexOf(':')
                if (c > 0) {
                    when (part.substring(0, c).uppercase()) {
                        "S" -> ssid = part.substring(c + 1)
                        "P" -> pass = part.substring(c + 1)
                        "T" -> if (part.length > c + 1) sec = part.substring(c + 1)
                    }
                }
                if (semi < 0) break
                i = semi + 1
            }
            val s = ssid ?: return null
            // No socks in a WIFI: string: host is empty and the caller must scan.
            return QrPayload(wifi = QrWifi(s, pass, sec), socks = QrSocks("", 1080))
        }
    }
}

sealed class ParseResult {
    data class Success(val payload: QrPayload) : ParseResult()
    data class Failure(val reason: String) : ParseResult()
}
