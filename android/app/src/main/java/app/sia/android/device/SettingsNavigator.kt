package app.sia.android.device

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.os.Bundle
import android.provider.Settings

/**
 * Opens system pages the user must complete. These intents cannot toggle
 * wireless debugging or finish adb pairing.
 */
class SettingsNavigator(private val context: Context) {
    fun openWifiSettings(): Boolean = start(Intent(Settings.ACTION_WIFI_SETTINGS))

    fun openAboutPhone(): Boolean {
        return start(Intent(Settings.ACTION_DEVICE_INFO_SETTINGS)) ||
            start(Intent(Settings.ACTION_SETTINGS))
    }

    fun openWirelessDebugging(): Boolean {
        val focused = Intent(Settings.ACTION_APPLICATION_DEVELOPMENT_SETTINGS).apply {
            putExtra(FRAGMENT_ARGS_KEY, WIRELESS_DEBUGGING_PREF)
            putExtra(
                SHOW_FRAGMENT_ARGS,
                Bundle().apply { putString(FRAGMENT_ARGS_KEY, WIRELESS_DEBUGGING_PREF) },
            )
        }
        if (start(focused)) return true
        if (start(Intent(Settings.ACTION_APPLICATION_DEVELOPMENT_SETTINGS))) return true
        return start(Intent(Settings.ACTION_SETTINGS))
    }

    fun openAppSettings(): Boolean {
        val intent = Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS).apply {
            data = android.net.Uri.fromParts("package", context.packageName, null)
        }
        return start(intent)
    }

    private fun start(intent: Intent): Boolean {
        return try {
            intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            context.startActivity(intent)
            true
        } catch (_: ActivityNotFoundException) {
            false
        } catch (_: SecurityException) {
            false
        }
    }

    companion object {
        const val FRAGMENT_ARGS_KEY = ":settings:fragment_args_key"
        const val SHOW_FRAGMENT_ARGS = ":settings:show_fragment_args"
        const val WIRELESS_DEBUGGING_PREF = "toggle_adb_wireless"
    }
}
