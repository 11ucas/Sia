package app.sia.android

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import app.sia.android.device.DeviceStatusReader
import app.sia.android.device.SettingsNavigator
import app.sia.android.pairing.GuideSnapshot
import app.sia.android.pairing.GuideStep
import app.sia.android.pairing.InvalidReason
import app.sia.android.pairing.PairingQrParser
import app.sia.android.pairing.QrParseResult
import app.sia.android.pairing.ScannedGuide
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

class GuideViewModel(application: Application) : AndroidViewModel(application) {
    private val statusReader = DeviceStatusReader(application)
    val navigator = SettingsNavigator(application)

    private val _snapshot = MutableStateFlow(freshSnapshot())
    val snapshot: StateFlow<GuideSnapshot> = _snapshot.asStateFlow()

    private val _scanning = MutableStateFlow(false)
    val scanning: StateFlow<Boolean> = _scanning.asStateFlow()

    fun refresh() {
        _snapshot.update { current ->
            current.copy(device = statusReader.read())
        }
    }

    fun startScan() {
        refresh()
        _scanning.value = true
    }

    fun stopScan() {
        _scanning.value = false
    }

    fun skipScan() {
        _scanning.value = false
        _snapshot.update {
            it.copy(
                scanSkipped = true,
                lastScanError = null,
                systemAdbQrSeen = false,
                device = statusReader.read(),
            )
        }
    }

    fun onQrText(raw: String) {
        when (val parsed = PairingQrParser.parse(raw)) {
            is QrParseResult.SiaPair -> {
                _scanning.value = false
                _snapshot.update {
                    it.copy(
                        scanned = ScannedGuide(
                            macName = parsed.macName,
                            sessionId = parsed.sessionId,
                            expiryUnixSeconds = parsed.expiryUnixSeconds,
                        ),
                        scanSkipped = false,
                        lastScanError = null,
                        systemAdbQrSeen = false,
                        device = statusReader.read(),
                    )
                }
            }
            QrParseResult.SystemAdbQr -> {
                _snapshot.update {
                    it.copy(
                        lastScanError = SYSTEM_ADB_MESSAGE,
                        systemAdbQrSeen = true,
                    )
                }
            }
            is QrParseResult.Invalid -> {
                _snapshot.update {
                    it.copy(
                        lastScanError = invalidMessage(parsed.reason),
                        systemAdbQrSeen = false,
                    )
                }
            }
        }
    }

    fun markPairingPageOpened() {
        _snapshot.update { it.copy(pairingPageOpened = true, device = statusReader.read()) }
    }

    fun openCurrentSystemPage(): Boolean {
        refresh()
        return when (_snapshot.value.blockedStep) {
            GuideStep.Wifi -> navigator.openWifiSettings()
            GuideStep.DeveloperOptions -> navigator.openAboutPhone()
            GuideStep.WirelessDebugging,
            GuideStep.PairingCode,
            GuideStep.WaitForMac,
            -> navigator.openWirelessDebugging()
            GuideStep.ScanGuideQr -> false
        }
    }

    private fun freshSnapshot(): GuideSnapshot {
        return GuideSnapshot(
            device = statusReader.read(),
            scanned = null,
            scanSkipped = false,
            pairingPageOpened = false,
            lastScanError = null,
            systemAdbQrSeen = false,
        )
    }

    companion object {
        const val SYSTEM_ADB_MESSAGE =
            "这是系统无线调试码。Sia 读得出这段文字，但不能用它启动配对，也不能完成握手。请让 Mac 重新显示 Sia 引导码。"

        fun invalidMessage(reason: InvalidReason): String = when (reason) {
            InvalidReason.Empty -> "没有读到二维码内容。请重新扫描 Mac 上的 Sia 引导码。"
            InvalidReason.NotSiaGuide -> "这不是 Sia 引导码。请扫描 Mac 上以 SIA1:PAIR 开头的二维码。"
            InvalidReason.UnknownVersion -> "引导码版本无法识别。请在 Mac 上重新生成 Sia 引导码。"
            InvalidReason.Malformed -> "引导码格式不对。请在 Mac 上重新生成。"
            InvalidReason.Expired -> "引导码已过期。请在 Mac 上重新打开配对页生成新码。"
        }
    }
}
