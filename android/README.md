# Sia Android 引导应用

最低系统 Android 11（API 30）。这个应用只做首次配对引导：

1. 检查并引导同一 Wi-Fi、开发者选项、无线调试。
2. 扫描 Mac 上的 Sia 引导码 `SIA1:PAIR;N:<mac-name>;I:<session-id>;E:<unix-expiry>;;`。
3. 显示 Mac 名称和会话号，再引导用户打开「无线调试 → 使用配对码配对设备」。

应用不能打开无线调试，不能读取或代填 6 位配对码，也不能完成 adb 配对握手。相机不可用或权限被拒绝时，可以跳过扫码，继续配对码步骤。界面会标出当前卡住的步骤。

## 构建

需要 JDK 17+ 和 Android SDK（compileSdk 35）。

```bash
cd android
./gradlew :app:assembleDebug :app:testDebugUnitTest
```

安装到已连接设备或模拟器：

```bash
./gradlew :app:installDebug
```

真机无线调试配对需要 Android 11+ 手机和同一局域网里的 Mac。模拟器只能检查引导界面，不能当作配对通过。
