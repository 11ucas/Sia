package app.sia.android.pairing

/**
 * Parses the Mac Sia guide QR. This payload only identifies the Mac and
 * pairing session. It is not a wireless-debugging secret and cannot complete
 * the adb pairing handshake.
 */
object PairingQrParser {
    const val PREFIX = "SIA1:PAIR"
    const val SYSTEM_ADB_PREFIX = "WIFI:T:ADB"

    fun parse(raw: String, nowUnixSeconds: Long = System.currentTimeMillis() / 1000): QrParseResult {
        val text = raw.trim()
        if (text.isEmpty()) {
            return QrParseResult.Invalid(InvalidReason.Empty)
        }
        if (text.startsWith(SYSTEM_ADB_PREFIX)) {
            return QrParseResult.SystemAdbQr
        }
        if (text.startsWith("WIFI:")) {
            return QrParseResult.Invalid(InvalidReason.NotSiaGuide)
        }
        if (!text.startsWith("SIA")) {
            return QrParseResult.Invalid(InvalidReason.NotSiaGuide)
        }
        if (!text.startsWith("$PREFIX;") && text != PREFIX) {
            return QrParseResult.Invalid(InvalidReason.UnknownVersion)
        }

        val fields = linkedMapOf<String, String>()
        val body = text.removePrefix(PREFIX).trimStart(';')
        for (part in body.split(';')) {
            if (part.isEmpty()) continue
            val colon = part.indexOf(':')
            if (colon <= 0 || colon == part.lastIndex) {
                return QrParseResult.Invalid(InvalidReason.Malformed)
            }
            val key = part.substring(0, colon)
            val value = part.substring(colon + 1)
            if (fields.containsKey(key)) {
                return QrParseResult.Invalid(InvalidReason.Malformed)
            }
            fields[key] = value
        }

        val macName = fields["N"] ?: return QrParseResult.Invalid(InvalidReason.Malformed)
        val sessionId = fields["I"] ?: return QrParseResult.Invalid(InvalidReason.Malformed)
        val expiryRaw = fields["E"] ?: return QrParseResult.Invalid(InvalidReason.Malformed)

        if (!isSafeMacName(macName) || !isSafeSessionId(sessionId)) {
            return QrParseResult.Invalid(InvalidReason.Malformed)
        }
        val expiry = expiryRaw.toLongOrNull()
            ?: return QrParseResult.Invalid(InvalidReason.Malformed)
        if (expiry <= nowUnixSeconds) {
            return QrParseResult.Invalid(InvalidReason.Expired)
        }
        return QrParseResult.SiaPair(
            macName = macName,
            sessionId = sessionId,
            expiryUnixSeconds = expiry,
        )
    }

    private fun isSafeMacName(value: String): Boolean {
        if (value.isEmpty() || value.length > 64) return false
        return value.none { it == ';' || it == ':' || it.isWhitespace() }
    }

    private fun isSafeSessionId(value: String): Boolean {
        if (value.length !in 6..32) return false
        return value.all { it.isLetterOrDigit() }
    }
}

sealed class QrParseResult {
    data class SiaPair(
        val macName: String,
        val sessionId: String,
        val expiryUnixSeconds: Long,
    ) : QrParseResult()

    data object SystemAdbQr : QrParseResult()

    data class Invalid(val reason: InvalidReason) : QrParseResult()
}

enum class InvalidReason {
    Empty,
    NotSiaGuide,
    UnknownVersion,
    Malformed,
    Expired,
}
