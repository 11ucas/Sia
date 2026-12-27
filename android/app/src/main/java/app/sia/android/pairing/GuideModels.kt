package app.sia.android.pairing

import app.sia.android.device.DeviceStatus

enum class GuideStep {
    Wifi,
    DeveloperOptions,
    WirelessDebugging,
    ScanGuideQr,
    PairingCode,
    WaitForMac,
}

data class ScannedGuide(
    val macName: String,
    val sessionId: String,
    val expiryUnixSeconds: Long,
)

data class GuideSnapshot(
    val device: DeviceStatus,
    val scanned: ScannedGuide?,
    val scanSkipped: Boolean,
    val pairingPageOpened: Boolean,
    val lastScanError: String?,
    val systemAdbQrSeen: Boolean,
) {
    val blockedStep: GuideStep
        get() = when {
            !device.wifiConnected -> GuideStep.Wifi
            !device.developerOptionsEnabled -> GuideStep.DeveloperOptions
            !device.wirelessDebuggingEnabled -> GuideStep.WirelessDebugging
            scanned == null && !scanSkipped -> GuideStep.ScanGuideQr
            !pairingPageOpened -> GuideStep.PairingCode
            else -> GuideStep.WaitForMac
        }

    val scanSatisfied: Boolean
        get() = scanned != null || scanSkipped
}
