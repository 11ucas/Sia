package app.sia.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.sia.android.camera.QrCameraPreview
import app.sia.android.device.OemGuide
import app.sia.android.pairing.GuideSnapshot
import app.sia.android.pairing.GuideStep

@Composable
fun GuideApp(
    snapshot: GuideSnapshot,
    scanning: Boolean,
    onRefresh: () -> Unit,
    onOpenSystemPage: () -> Unit,
    onOpenWifi: () -> Unit,
    onOpenAbout: () -> Unit,
    onOpenWirelessDebugging: () -> Unit,
    onRequestScan: () -> Unit,
    onSkipScan: () -> Unit,
    onStopScan: () -> Unit,
    onQrText: (String) -> Unit,
    onPairingPageOpened: () -> Unit,
    onOpenAppSettings: () -> Unit,
    scanPreview: (@Composable (onQrText: (String) -> Unit) -> Unit)? = null,
) {
    if (scanning) {
        ScanScreen(
            snapshot = snapshot,
            onQrText = onQrText,
            onStopScan = onStopScan,
            onSkipScan = onSkipScan,
            scanPreview = scanPreview,
        )
        return
    }

    val step = snapshot.blockedStep
    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .padding(horizontal = 32.dp, vertical = 28.dp),
    ) {
        Text(
            "Sia",
            style = MaterialTheme.typography.titleMedium,
            color = MaterialTheme.colorScheme.onBackground,
        )
        Spacer(Modifier.height(8.dp))
        Text(
            stepLabel(step),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.secondary,
        )
        Spacer(Modifier.height(48.dp))

        Column(
            modifier = Modifier
                .weight(1f)
                .verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            Text(
                stepTitle(step),
                style = MaterialTheme.typography.headlineMedium.copy(
                    fontWeight = FontWeight.Normal,
                    lineHeight = 40.sp,
                ),
            )
            stepBody(snapshot).forEach { line ->
                Text(
                    line,
                    style = MaterialTheme.typography.bodyLarge,
                    color = MaterialTheme.colorScheme.onBackground,
                    lineHeight = 26.sp,
                )
            }
            snapshot.scanned?.takeIf {
                step == GuideStep.PairingCode || step == GuideStep.WaitForMac
            }?.let { scanned ->
                Spacer(Modifier.height(8.dp))
                Text("Mac  ${scanned.macName}", style = MaterialTheme.typography.bodyLarge)
                Text("会话  ${scanned.sessionId}", style = MaterialTheme.typography.bodyLarge)
            }
            snapshot.lastScanError?.takeIf { step == GuideStep.ScanGuideQr }?.let { error ->
                Text(error, color = MaterialTheme.colorScheme.error, lineHeight = 24.sp)
            }
        }

        Spacer(Modifier.height(24.dp))
        StepActions(
            snapshot = snapshot,
            onRefresh = onRefresh,
            onOpenWifi = onOpenWifi,
            onOpenAbout = onOpenAbout,
            onOpenWirelessDebugging = onOpenWirelessDebugging,
            onRequestScan = onRequestScan,
            onSkipScan = onSkipScan,
            onPairingPageOpened = onPairingPageOpened,
            onOpenAppSettings = onOpenAppSettings,
        )
    }
}

@Composable
private fun StepActions(
    snapshot: GuideSnapshot,
    onRefresh: () -> Unit,
    onOpenWifi: () -> Unit,
    onOpenAbout: () -> Unit,
    onOpenWirelessDebugging: () -> Unit,
    onRequestScan: () -> Unit,
    onSkipScan: () -> Unit,
    onPairingPageOpened: () -> Unit,
    onOpenAppSettings: () -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        when (snapshot.blockedStep) {
            GuideStep.Wifi -> FlatButton("打开 Wi-Fi 设置", onOpenWifi)
            GuideStep.DeveloperOptions -> FlatButton("打开关于手机", onOpenAbout)
            GuideStep.WirelessDebugging -> FlatButton("打开无线调试", onOpenWirelessDebugging)
            GuideStep.ScanGuideQr -> {
                if (!snapshot.device.cameraHardwareAvailable) {
                    FlatButton("跳过扫码", onSkipScan)
                } else {
                    FlatButton("扫描引导码", onRequestScan)
                    QuietButton("跳过扫码", onSkipScan)
                    if (!snapshot.device.cameraPermissionGranted) {
                        QuietButton("打开权限设置", onOpenAppSettings)
                    }
                }
            }
            GuideStep.PairingCode -> {
                FlatButton("打开配对码页面", onPairingPageOpened)
                QuietButton("打开无线调试", onOpenWirelessDebugging)
            }
            GuideStep.WaitForMac -> FlatButton("再次打开无线调试", onOpenWirelessDebugging)
        }
        if (snapshot.blockedStep != GuideStep.ScanGuideQr) {
            QuietButton("刷新", onRefresh)
        }
    }
}

@Composable
private fun ScanScreen(
    snapshot: GuideSnapshot,
    onQrText: (String) -> Unit,
    onStopScan: () -> Unit,
    onSkipScan: () -> Unit,
    scanPreview: (@Composable (onQrText: (String) -> Unit) -> Unit)?,
) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background),
    ) {
        Box(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth()
                .background(Color(0xFF111111)),
        ) {
            if (scanPreview != null) {
                scanPreview(onQrText)
            } else {
                QrCameraPreview(onQrText = onQrText, modifier = Modifier.fillMaxSize())
            }
            Text(
                "对准 Mac 上的引导码",
                color = Color.White,
                modifier = Modifier
                    .align(Alignment.TopCenter)
                    .padding(top = 36.dp),
            )
        }
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 32.dp, vertical = 28.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            snapshot.lastScanError?.let {
                Text(it, color = MaterialTheme.colorScheme.error, lineHeight = 24.sp)
            }
            Text(
                "扫码只确认 Mac 和会话号。",
                color = MaterialTheme.colorScheme.secondary,
            )
            QuietButton("取消", onStopScan)
            QuietButton("跳过扫码", onSkipScan)
        }
    }
}

@Composable
private fun FlatButton(label: String, onClick: () -> Unit) {
    Button(
        onClick = onClick,
        modifier = Modifier
            .fillMaxWidth()
            .height(52.dp),
        shape = RectangleShape,
        elevation = ButtonDefaults.buttonElevation(
            defaultElevation = 0.dp,
            pressedElevation = 0.dp,
            focusedElevation = 0.dp,
            hoveredElevation = 0.dp,
            disabledElevation = 0.dp,
        ),
        colors = ButtonDefaults.buttonColors(
            containerColor = MaterialTheme.colorScheme.primary,
            contentColor = MaterialTheme.colorScheme.onPrimary,
        ),
    ) {
        Text(label, style = MaterialTheme.typography.bodyLarge)
    }
}

@Composable
private fun QuietButton(label: String, onClick: () -> Unit) {
    TextButton(
        onClick = onClick,
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(0.dp),
    ) {
        Text(label, color = MaterialTheme.colorScheme.onBackground)
    }
}

private fun stepLabel(step: GuideStep): String = when (step) {
    GuideStep.Wifi -> "1  /  5"
    GuideStep.DeveloperOptions -> "2  /  5"
    GuideStep.WirelessDebugging -> "3  /  5"
    GuideStep.ScanGuideQr -> "4  /  5"
    GuideStep.PairingCode, GuideStep.WaitForMac -> "5  /  5"
}

private fun stepTitle(step: GuideStep): String = when (step) {
    GuideStep.Wifi -> "连接 Wi-Fi"
    GuideStep.DeveloperOptions -> "开发者选项"
    GuideStep.WirelessDebugging -> "无线调试"
    GuideStep.ScanGuideQr -> "扫描引导码"
    GuideStep.PairingCode -> "输入配对码"
    GuideStep.WaitForMac -> "在 Mac 上确认"
}

private fun stepBody(snapshot: GuideSnapshot): List<String> {
    return when (snapshot.blockedStep) {
        GuideStep.Wifi -> listOf(
            "请连上与 Mac 相同的网络。",
            "Sia 不能代开 Wi-Fi。",
        )
        GuideStep.DeveloperOptions -> listOf(
            OemGuide.developerOptionsPath(snapshot.device.manufacturer),
            "这一步只能在系统页完成。",
        )
        GuideStep.WirelessDebugging -> buildList {
            add("在系统页打开无线调试，并允许当前网络。")
            add("Sia 不能打开这个开关。")
            OemGuide.extraWirelessNotes(snapshot.device.manufacturer)?.let(::add)
            snapshot.scanned?.let {
                add("已扫到 ${it.macName}，会话 ${it.sessionId}。")
            }
        }
        GuideStep.ScanGuideQr -> buildList {
            add("扫描 Mac 上的 Sia 引导码。")
            add("扫码成功还不等于已经配对。")
            if (!snapshot.device.cameraHardwareAvailable) {
                add("这台设备没有相机，可以跳过。")
            } else if (!snapshot.device.cameraPermissionGranted) {
                add("需要相机权限。拒绝后可以跳过。")
            }
        }
        GuideStep.PairingCode -> buildList {
            if (snapshot.scanSkipped) add("已跳过扫码。")
            add("打开「使用配对码配对设备」。")
            add("把手机上的 6 位码输入 Mac。")
            add("Sia 读不到这个码。")
        }
        GuideStep.WaitForMac -> listOf(
            "请在 Mac 上查看是否已配对。",
            "Sia 看不到系统配对结果。",
        )
    }
}
