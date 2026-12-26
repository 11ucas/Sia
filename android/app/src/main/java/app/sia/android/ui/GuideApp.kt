package app.sia.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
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
) {
    if (scanning) {
        ScanScreen(
            snapshot = snapshot,
            onQrText = onQrText,
            onStopScan = onStopScan,
            onSkipScan = onSkipScan,
        )
        return
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .verticalScroll(rememberScrollState())
            .padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Text("Sia", style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold)
        Text(
            "首次配对引导。Sia 只能带你打开系统页，不能自己打开无线调试，也不能完成配对握手。",
            style = MaterialTheme.typography.bodyMedium,
        )

        BlockedBanner(snapshot)

        StatusRow(snapshot)

        StepCard(
            index = 1,
            title = "连接同一 Wi-Fi",
            blocked = snapshot.blockedStep == GuideStep.Wifi,
            done = snapshot.device.wifiConnected,
            body = wifiBody(snapshot),
            actionLabel = if (snapshot.device.wifiConnected) "重新检查" else "打开 Wi-Fi 设置",
            onAction = {
                if (snapshot.device.wifiConnected) onRefresh() else onOpenWifi()
            },
        )

        StepCard(
            index = 2,
            title = "显示开发者选项",
            blocked = snapshot.blockedStep == GuideStep.DeveloperOptions,
            done = snapshot.device.developerOptionsEnabled,
            body = if (snapshot.device.developerOptionsEnabled) {
                "开发者选项已显示。"
            } else {
                OemGuide.developerOptionsPath(snapshot.device.manufacturer) +
                    " 这一步只能在系统页完成。"
            },
            actionLabel = if (snapshot.device.developerOptionsEnabled) "已完成" else "打开关于手机",
            onAction = onOpenAbout,
            actionEnabled = !snapshot.device.developerOptionsEnabled,
        )

        StepCard(
            index = 3,
            title = "打开无线调试",
            blocked = snapshot.blockedStep == GuideStep.WirelessDebugging,
            done = snapshot.device.wirelessDebuggingEnabled,
            body = wirelessBody(snapshot),
            actionLabel = "打开无线调试页",
            onAction = onOpenWirelessDebugging,
        )

        ScanStepCard(
            snapshot = snapshot,
            onRequestScan = onRequestScan,
            onSkipScan = onSkipScan,
            onOpenAppSettings = onOpenAppSettings,
        )

        PairingCodeCard(
            snapshot = snapshot,
            onOpenWirelessDebugging = onOpenWirelessDebugging,
            onPairingPageOpened = onPairingPageOpened,
        )

        if (snapshot.blockedStep == GuideStep.WaitForMac) {
            Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface)) {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("请在 Mac 上查看是否已配对", fontWeight = FontWeight.SemiBold)
                    Text("Sia 看不到系统配对结果，也不会读取或发送 6 位配对码。配对是否成功以 Mac 为准。")
                    Text("配对码对话框关掉后，需要重新打开并使用新码。")
                    OutlinedButton(onClick = onOpenWirelessDebugging, modifier = Modifier.fillMaxWidth()) {
                        Text("再次打开无线调试")
                    }
                }
            }
        }

        TextButton(onClick = onRefresh, modifier = Modifier.align(Alignment.CenterHorizontally)) {
            Text("刷新状态")
        }
        if (snapshot.blockedStep != GuideStep.ScanGuideQr &&
            snapshot.blockedStep != GuideStep.WaitForMac
        ) {
            Button(onClick = onOpenSystemPage, modifier = Modifier.fillMaxWidth()) {
                Text("去完成当前卡住的步骤")
            }
        }
        Spacer(Modifier.height(12.dp))
    }
}

@Composable
private fun ScanScreen(
    snapshot: GuideSnapshot,
    onQrText: (String) -> Unit,
    onStopScan: () -> Unit,
    onSkipScan: () -> Unit,
) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(Color.Black),
    ) {
        Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
            QrCameraPreview(onQrText = onQrText, modifier = Modifier.fillMaxSize())
            Text(
                "对准 Mac 上的 Sia 引导码",
                color = Color.White,
                modifier = Modifier
                    .align(Alignment.TopCenter)
                    .padding(24.dp),
            )
        }
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .background(MaterialTheme.colorScheme.surface)
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            snapshot.lastScanError?.let {
                Text(it, color = MaterialTheme.colorScheme.error)
            }
            Text("扫码只确认这台 Mac 和本次会话号，不会完成配对。")
            OutlinedButton(onClick = onStopScan, modifier = Modifier.fillMaxWidth()) {
                Text("取消扫描")
            }
            TextButton(onClick = onSkipScan, modifier = Modifier.fillMaxWidth()) {
                Text("跳过扫码，改用配对码")
            }
        }
    }
}

@Composable
private fun BlockedBanner(snapshot: GuideSnapshot) {
    val (title, detail) = blockedCopy(snapshot)
    Card(
        colors = CardDefaults.cardColors(
            containerColor = if (snapshot.blockedStep == GuideStep.WaitForMac) {
                Color(0xFF1E3A2F)
            } else {
                Color(0xFF3A2A1E)
            },
        ),
        shape = RoundedCornerShape(16.dp),
    ) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text("当前卡在", style = MaterialTheme.typography.labelLarge)
            Text(title, style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
            Text(detail)
            Text("请在系统页完成。Sia 不能代开这些开关。", style = MaterialTheme.typography.bodySmall)
        }
    }
}

@Composable
private fun StatusRow(snapshot: GuideSnapshot) {
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
        StatusChip("Wi-Fi", snapshot.device.wifiConnected)
        StatusChip("开发者", snapshot.device.developerOptionsEnabled)
        StatusChip("无线调试", snapshot.device.wirelessDebuggingEnabled)
        StatusChip("引导码", snapshot.scanSatisfied)
    }
}

@Composable
private fun StatusChip(label: String, ok: Boolean) {
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        Box(
            modifier = Modifier
                .size(12.dp)
                .clip(CircleShape)
                .background(if (ok) Color(0xFF81C995) else Color(0xFFF2B8B5)),
        )
        Text(label, style = MaterialTheme.typography.labelSmall)
    }
}

@Composable
private fun StepCard(
    index: Int,
    title: String,
    blocked: Boolean,
    done: Boolean,
    body: String,
    actionLabel: String,
    onAction: () -> Unit,
    actionEnabled: Boolean = true,
) {
    Card(
        colors = CardDefaults.cardColors(
            containerColor = if (blocked) Color(0xFF2A241C) else MaterialTheme.colorScheme.surface,
        ),
    ) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(
                "$index. $title" + when {
                    done -> " · 已就绪"
                    blocked -> " · 卡住"
                    else -> ""
                },
                fontWeight = FontWeight.SemiBold,
            )
            Text(body)
            OutlinedButton(
                onClick = onAction,
                enabled = actionEnabled,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(actionLabel)
            }
        }
    }
}

@Composable
private fun ScanStepCard(
    snapshot: GuideSnapshot,
    onRequestScan: () -> Unit,
    onSkipScan: () -> Unit,
    onOpenAppSettings: () -> Unit,
) {
    val blocked = snapshot.blockedStep == GuideStep.ScanGuideQr
    val cameraBlocked = !snapshot.device.cameraHardwareAvailable ||
        !snapshot.device.cameraPermissionGranted
    Card(
        colors = CardDefaults.cardColors(
            containerColor = if (blocked) Color(0xFF2A241C) else MaterialTheme.colorScheme.surface,
        ),
    ) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(
                "4. 扫描 Mac 上的 Sia 引导码" + when {
                    snapshot.scanned != null -> " · 已扫到"
                    snapshot.scanSkipped -> " · 已跳过"
                    blocked -> " · 卡住"
                    else -> ""
                },
                fontWeight = FontWeight.SemiBold,
            )
            Text("请扫描 Mac 显示的 SIA1:PAIR 引导码。扫码成功只表示引导码有效，不表示已经配对。")
            snapshot.scanned?.let { scanned ->
                Text("Mac 名称：${scanned.macName}", fontWeight = FontWeight.Medium)
                Text("会话号：${scanned.sessionId}", fontWeight = FontWeight.Medium)
                Text("请与 Mac 屏幕上的名称和会话号核对。")
            }
            if (snapshot.scanSkipped) {
                Text("已跳过扫码。接下来仍须在系统页使用配对码。")
            }
            snapshot.lastScanError?.let {
                Text(it, color = MaterialTheme.colorScheme.error)
            }
            if (!snapshot.device.cameraHardwareAvailable) {
                Text("这台设备没有可用相机。可以跳过扫码，继续配对码步骤。")
            } else if (!snapshot.device.cameraPermissionGranted) {
                Text("尚未获得相机权限。拒绝后可以跳过扫码。")
            }
            Button(onClick = onRequestScan, modifier = Modifier.fillMaxWidth()) {
                Text(if (snapshot.scanned != null) "重新扫描" else "扫描引导码")
            }
            if (cameraBlocked || snapshot.lastScanError != null || blocked) {
                OutlinedButton(onClick = onSkipScan, modifier = Modifier.fillMaxWidth()) {
                    Text("跳过扫码，继续配对码")
                }
            }
            if (!snapshot.device.cameraPermissionGranted && snapshot.device.cameraHardwareAvailable) {
                TextButton(onClick = onOpenAppSettings, modifier = Modifier.fillMaxWidth()) {
                    Text("打开应用权限设置")
                }
            }
        }
    }
}

@Composable
private fun PairingCodeCard(
    snapshot: GuideSnapshot,
    onOpenWirelessDebugging: () -> Unit,
    onPairingPageOpened: () -> Unit,
) {
    val readyForPairing = snapshot.device.wifiConnected &&
        snapshot.device.wirelessDebuggingEnabled &&
        snapshot.scanSatisfied
    val blocked = snapshot.blockedStep == GuideStep.PairingCode
    Card(
        colors = CardDefaults.cardColors(
            containerColor = if (blocked) Color(0xFF2A241C) else MaterialTheme.colorScheme.surface,
        ),
    ) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(
                "5. 使用配对码配对设备" + if (blocked) " · 卡住" else "",
                fontWeight = FontWeight.SemiBold,
            )
            Text("打开「无线调试」→「使用配对码配对设备」，并保持该对话框开着。")
            Text("把手机上显示的 6 位码输入 Mac。Sia 读不到这个对话框，也不能代填 6 位码，更不能完成 adb 配对握手。")
            if (!readyForPairing) {
                Text("请先完成上面卡住的步骤。无线调试关闭时，配对码对话框无法完成后续连接。")
            }
            Button(
                onClick = onPairingPageOpened,
                enabled = readyForPairing,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text("打开无线调试，去配对码页面")
            }
            OutlinedButton(onClick = onOpenWirelessDebugging, modifier = Modifier.fillMaxWidth()) {
                Text("仅打开无线调试页")
            }
        }
    }
}

private fun wifiBody(snapshot: GuideSnapshot): String {
    return if (snapshot.device.wifiConnected) {
        val ssid = snapshot.device.wifiSsid
        if (ssid != null) {
            "已连接 Wi-Fi：$ssid。请确认 Mac 也在同一可互通局域网，并关闭访客网络和 AP 隔离。"
        } else {
            "已连接 Wi-Fi。请确认 Mac 也在同一可互通局域网，并关闭访客网络和 AP 隔离。"
        }
    } else {
        "手机还没连上 Wi-Fi。请先连上与 Mac 相同的网络。Sia 不能替你打开 Wi-Fi。"
    }
}

private fun wirelessBody(snapshot: GuideSnapshot): String {
    val extra = OemGuide.extraWirelessNotes(snapshot.device.manufacturer)
    val base = if (snapshot.device.wirelessDebuggingEnabled) {
        "无线调试已开启。若系统询问，请允许当前网络，并建议勾选一律允许。"
    } else {
        "请在开发者选项里打开「无线调试」，并在系统对话框中允许当前网络。Sia 不能写入这个开关。"
    }
    return if (extra != null) "$base $extra" else base
}

private fun blockedCopy(snapshot: GuideSnapshot): Pair<String, String> {
    return when (snapshot.blockedStep) {
        GuideStep.Wifi -> "Wi-Fi" to "手机尚未连接 Wi-Fi。先连上与 Mac 相同的局域网。"
        GuideStep.DeveloperOptions -> "开发者选项" to "开发者选项尚未显示。需要在关于手机里连续点击版本号。"
        GuideStep.WirelessDebugging -> "无线调试" to "无线调试尚未开启。请在系统页打开，并允许当前网络。"
        GuideStep.ScanGuideQr -> "扫描引导码" to "还没有扫到有效的 Sia 引导码。相机不可用时可以跳过。"
        GuideStep.PairingCode -> "系统配对码" to "请打开无线调试里的「使用配对码配对设备」，并把 6 位码输入 Mac。"
        GuideStep.WaitForMac -> "等待 Mac 确认" to "请在 Mac 上查看是否已配对。Sia 不能报告系统配对已经成功。"
    }
}
