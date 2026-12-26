package app.sia.android.device

data class DeviceStatus(
    val wifiConnected: Boolean,
    val wifiSsid: String?,
    val developerOptionsEnabled: Boolean,
    val wirelessDebuggingEnabled: Boolean,
    val cameraHardwareAvailable: Boolean,
    val cameraPermissionGranted: Boolean,
    val manufacturer: String,
    val model: String,
) {
    val cameraUsable: Boolean
        get() = cameraHardwareAvailable && cameraPermissionGranted
}
