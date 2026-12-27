package app.sia.android.pairing

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class PairingQrParserTest {
    private val now = 1_700_000_000L

    @Test
    fun parsesValidSiaGuideQr() {
        val result = PairingQrParser.parse(
            "SIA1:PAIR;N:StudioMac;I:AB12CD34EF;E:1700000120;;",
            nowUnixSeconds = now,
        )
        assertTrue(result is QrParseResult.SiaPair)
        val pair = result as QrParseResult.SiaPair
        assertEquals("StudioMac", pair.macName)
        assertEquals("AB12CD34EF", pair.sessionId)
        assertEquals(1_700_000_120L, pair.expiryUnixSeconds)
    }

    @Test
    fun rejectsExpiredGuideQr() {
        val result = PairingQrParser.parse(
            "SIA1:PAIR;N:StudioMac;I:AB12CD34EF;E:1699999999;;",
            nowUnixSeconds = now,
        )
        assertEquals(QrParseResult.Invalid(InvalidReason.Expired), result)
    }

    @Test
    fun detectsSystemWirelessDebuggingQr() {
        val result = PairingQrParser.parse(
            "WIFI:T:ADB;S:studio-abcd;P:secret;;",
            nowUnixSeconds = now,
        )
        assertEquals(QrParseResult.SystemAdbQr, result)
    }

    @Test
    fun rejectsUnknownSiaVersion() {
        val result = PairingQrParser.parse(
            "SIA2:PAIR;N:StudioMac;I:AB12CD34EF;E:1700000120;;",
            nowUnixSeconds = now,
        )
        assertEquals(QrParseResult.Invalid(InvalidReason.UnknownVersion), result)
    }

    @Test
    fun rejectsMalformedMacName() {
        val result = PairingQrParser.parse(
            "SIA1:PAIR;N:Studio Mac;I:AB12CD34EF;E:1700000120;;",
            nowUnixSeconds = now,
        )
        assertEquals(QrParseResult.Invalid(InvalidReason.Malformed), result)
    }
}
