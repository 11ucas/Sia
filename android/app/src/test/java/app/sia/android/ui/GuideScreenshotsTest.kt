package app.sia.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import app.cash.paparazzi.DeviceConfig
import app.cash.paparazzi.Paparazzi
import app.sia.android.device.DeviceStatus
import app.sia.android.pairing.GuideSnapshot
import app.sia.android.pairing.ScannedGuide
import app.sia.android.ui.theme.SiaTheme
import org.junit.Rule
import org.junit.Test

class GuideScreenshotsTest {
    @get:Rule
    val paparazzi = Paparazzi(
        deviceConfig = DeviceConfig.PIXEL_6,
        theme = "android:Theme.Material.Light.NoActionBar",
    )

    @Test
    fun wifiStep() {
        snapshot("wifi", guide(wifi = false))
    }

    @Test
    fun developerStep() {
        snapshot("developer", guide(wifi = true, developer = false))
    }

    @Test
    fun wirelessStep() {
        snapshot("wireless", guide(wifi = true, developer = true, wireless = false))
    }

    @Test
    fun scanStep() {
        snapshot("scan", guide(wifi = true, developer = true, wireless = true))
    }

    @Test
    fun scanStepWithoutCamera() {
        snapshot(
            "scan-no-camera",
            guide(
                wifi = true,
                developer = true,
                wireless = true,
                cameraHardware = false,
                cameraPermission = false,
            ),
        )
    }

    @Test
    fun pairingStepAfterScan() {
        snapshot(
            "pairing",
            guide(
                wifi = true,
                developer = true,
                wireless = true,
                scanned = ScannedGuide("StudioMac", "AB12CD34EF", 1_700_000_120L),
            ),
        )
    }

    @Test
    fun pairingStepAfterSkip() {
        snapshot(
            "pairing-skip",
            guide(
                wifi = true,
                developer = true,
                wireless = true,
                scanSkipped = true,
            ),
        )
    }

    @Test
    fun waitForMac() {
        snapshot(
            "wait-mac",
            guide(
                wifi = true,
                developer = true,
                wireless = true,
                scanned = ScannedGuide("StudioMac", "AB12CD34EF", 1_700_000_120L),
                pairingPageOpened = true,
            ),
        )
    }

    private fun snapshot(name: String, guide: GuideSnapshot) {
        paparazzi.snapshot(name) {
            SiaTheme {
                GuidePreview(guide)
            }
        }
    }

    private fun guide(
        wifi: Boolean,
        developer: Boolean = false,
        wireless: Boolean = false,
        cameraHardware: Boolean = true,
        cameraPermission: Boolean = true,
        scanSkipped: Boolean = false,
        scanned: ScannedGuide? = null,
        pairingPageOpened: Boolean = false,
    ): GuideSnapshot {
        return GuideSnapshot(
            device = DeviceStatus(
                wifiConnected = wifi,
                wifiSsid = if (wifi) "Studio" else null,
                developerOptionsEnabled = developer,
                wirelessDebuggingEnabled = wireless,
                cameraHardwareAvailable = cameraHardware,
                cameraPermissionGranted = cameraPermission,
                manufacturer = "Google",
                model = "Pixel",
            ),
            scanned = scanned,
            scanSkipped = scanSkipped,
            pairingPageOpened = pairingPageOpened,
            lastScanError = null,
            systemAdbQrSeen = false,
        )
    }
}

@Composable
private fun GuidePreview(snapshot: GuideSnapshot, scanning: Boolean = false) {
    GuideApp(
        snapshot = snapshot,
        scanning = scanning,
        onRefresh = {},
        onOpenSystemPage = {},
        onOpenWifi = {},
        onOpenAbout = {},
        onOpenWirelessDebugging = {},
        onRequestScan = {},
        onSkipScan = {},
        onStopScan = {},
        onQrText = {},
        onPairingPageOpened = {},
        onOpenAppSettings = {},
        scanPreview = {
            Box(Modifier.fillMaxSize().background(Color(0xFF111111)))
        },
    )
}
