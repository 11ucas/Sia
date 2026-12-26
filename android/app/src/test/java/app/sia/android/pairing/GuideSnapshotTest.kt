package app.sia.android.pairing

import app.sia.android.device.DeviceStatus
import org.junit.Assert.assertEquals
import org.junit.Test

class GuideSnapshotTest {
    @Test
    fun reportsWifiAsBlockedFirst() {
        val snapshot = snapshot(wifi = false, developer = false, wireless = false)
        assertEquals(GuideStep.Wifi, snapshot.blockedStep)
    }

    @Test
    fun reportsScanWhenSystemStepsAreReady() {
        val snapshot = snapshot(wifi = true, developer = true, wireless = true)
        assertEquals(GuideStep.ScanGuideQr, snapshot.blockedStep)
    }

    @Test
    fun skipScanMovesToPairingCode() {
        val snapshot = snapshot(
            wifi = true,
            developer = true,
            wireless = true,
            scanSkipped = true,
        )
        assertEquals(GuideStep.PairingCode, snapshot.blockedStep)
    }

    @Test
    fun scannedGuideStillRequiresWirelessDebugging() {
        val snapshot = snapshot(
            wifi = true,
            developer = true,
            wireless = false,
            scanned = ScannedGuide("StudioMac", "AB12CD34EF", 1_700_000_120L),
        )
        assertEquals(GuideStep.WirelessDebugging, snapshot.blockedStep)
    }

    private fun snapshot(
        wifi: Boolean,
        developer: Boolean,
        wireless: Boolean,
        scanSkipped: Boolean = false,
        scanned: ScannedGuide? = null,
    ): GuideSnapshot {
        return GuideSnapshot(
            device = DeviceStatus(
                wifiConnected = wifi,
                wifiSsid = if (wifi) "lab" else null,
                developerOptionsEnabled = developer,
                wirelessDebuggingEnabled = wireless,
                cameraHardwareAvailable = true,
                cameraPermissionGranted = true,
                manufacturer = "Google",
                model = "Pixel",
            ),
            scanned = scanned,
            scanSkipped = scanSkipped,
            pairingPageOpened = false,
            lastScanError = null,
            systemAdbQrSeen = false,
        )
    }
}
