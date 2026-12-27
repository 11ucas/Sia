package app.sia.android.device

object OemGuide {
    fun developerOptionsPath(manufacturer: String): String {
        val brand = manufacturer.lowercase()
        return when {
            brand.contains("samsung") ->
                "打开「设置 → 关于手机 → 软件信息」，连续点击「编译编号」7 次。"
            brand.contains("xiaomi") || brand.contains("redmi") || brand.contains("poco") ->
                "打开「设置 → 我的设备 / 关于手机」，连续点击「OS 版本」或「MIUI 版本」7 次。"
            brand.contains("oppo") || brand.contains("realme") || brand.contains("oneplus") ->
                "打开「设置 → 关于手机 → 版本信息」，连续点击「版本号」7 次。"
            brand.contains("vivo") || brand.contains("iqoo") ->
                "打开「设置 → 关于手机 / 系统管理」，连续点击「软件版本号」7 次。"
            else ->
                "打开「设置 → 关于手机」，连续点击「版本号」7 次。"
        }
    }

    fun extraWirelessNotes(manufacturer: String): String? {
        val brand = manufacturer.lowercase()
        return when {
            brand.contains("samsung") ->
                "三星若开启了 Auto Blocker，无线调试可能被关掉。请先在设置里检查该项。"
            brand.contains("xiaomi") || brand.contains("redmi") || brand.contains("poco") ->
                "小米机型稍后若无法点击 Mac 窗口，可能还要打开「USB 调试（安全设置）」。这与无线调试不是同一个开关。"
            else -> null
        }
    }
}
