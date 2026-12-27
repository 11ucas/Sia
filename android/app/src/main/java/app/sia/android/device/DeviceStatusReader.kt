package app.sia.android.device

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.wifi.WifiManager
import android.os.Build
import android.provider.Settings
import androidx.core.content.ContextCompat

class DeviceStatusReader(private val context: Context) {
    fun read(): DeviceStatus {
        return DeviceStatus(
            wifiConnected = isWifiConnected(),
            wifiSsid = currentSsid(),
            developerOptionsEnabled = isDeveloperOptionsEnabled(),
            wirelessDebuggingEnabled = isWirelessDebuggingEnabled(),
            cameraHardwareAvailable = hasCameraHardware(),
            cameraPermissionGranted = hasCameraPermission(),
            manufacturer = Build.MANUFACTURER.orEmpty(),
            model = Build.MODEL.orEmpty(),
        )
    }

    private fun isWifiConnected(): Boolean {
        val connectivity = context.getSystemService(ConnectivityManager::class.java) ?: return false
        val network = connectivity.activeNetwork ?: return false
        val capabilities = connectivity.getNetworkCapabilities(network) ?: return false
        return capabilities.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)
    }

    @Suppress("DEPRECATION")
    private fun currentSsid(): String? {
        if (!isWifiConnected()) return null
        val wifi = context.applicationContext.getSystemService(WifiManager::class.java) ?: return null
        val raw = wifi.connectionInfo?.ssid ?: return null
        val ssid = raw.trim('"')
        if (ssid.isEmpty() || ssid == "<unknown ssid>" || ssid == "0x") return null
        return ssid
    }

    private fun isDeveloperOptionsEnabled(): Boolean {
        return Settings.Global.getInt(
            context.contentResolver,
            Settings.Global.DEVELOPMENT_SETTINGS_ENABLED,
            0,
        ) == 1
    }

    /**
     * Publicly readable on many devices. The app only reads this flag; it
     * never writes `adb_wifi_enabled` and cannot turn wireless debugging on.
     */
    private fun isWirelessDebuggingEnabled(): Boolean {
        return Settings.Global.getInt(
            context.contentResolver,
            WIRELESS_DEBUGGING_SETTING,
            0,
        ) == 1
    }

    private fun hasCameraHardware(): Boolean {
        val pm = context.packageManager
        return pm.hasSystemFeature(PackageManager.FEATURE_CAMERA_ANY) ||
            pm.hasSystemFeature(PackageManager.FEATURE_CAMERA)
    }

    private fun hasCameraPermission(): Boolean {
        return ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) ==
            PackageManager.PERMISSION_GRANTED
    }

    companion object {
        const val WIRELESS_DEBUGGING_SETTING = "adb_wifi_enabled"
    }
}
