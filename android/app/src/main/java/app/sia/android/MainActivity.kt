package app.sia.android

import android.Manifest
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import app.sia.android.ui.GuideApp
import app.sia.android.ui.theme.SiaTheme

class MainActivity : ComponentActivity() {
    private val viewModel: GuideViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            val snapshot by viewModel.snapshot.collectAsStateWithLifecycle()
            val scanning by viewModel.scanning.collectAsStateWithLifecycle()
            val permissionLauncher = rememberLauncherForActivityResult(
                ActivityResultContracts.RequestPermission(),
            ) {
                viewModel.refresh()
                if (viewModel.snapshot.value.device.cameraUsable) {
                    viewModel.startScan()
                }
            }

            LifecycleResumeEffect(Unit) {
                viewModel.refresh()
                onPauseOrDispose { }
            }

            LaunchedEffect(Unit) {
                viewModel.refresh()
            }

            SiaTheme {
                GuideApp(
                    snapshot = snapshot,
                    scanning = scanning,
                    onRefresh = viewModel::refresh,
                    onOpenSystemPage = { viewModel.openCurrentSystemPage() },
                    onOpenWifi = { viewModel.navigator.openWifiSettings() },
                    onOpenAbout = { viewModel.navigator.openAboutPhone() },
                    onOpenWirelessDebugging = { viewModel.navigator.openWirelessDebugging() },
                    onRequestScan = {
                        viewModel.refresh()
                        val device = viewModel.snapshot.value.device
                        when {
                            !device.cameraHardwareAvailable -> viewModel.skipScan()
                            !device.cameraPermissionGranted ->
                                permissionLauncher.launch(Manifest.permission.CAMERA)
                            else -> viewModel.startScan()
                        }
                    },
                    onSkipScan = viewModel::skipScan,
                    onStopScan = viewModel::stopScan,
                    onQrText = viewModel::onQrText,
                    onPairingPageOpened = {
                        viewModel.markPairingPageOpened()
                        viewModel.navigator.openWirelessDebugging()
                    },
                    onOpenAppSettings = { viewModel.navigator.openAppSettings() },
                )
            }
        }
    }
}
