package app.sia.android.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

private val Ink = Color(0xFF1C1C1C)
private val Paper = Color(0xFFF7F6F3)
private val Mute = Color(0xFF6F6F6F)

private val SiaColors = lightColorScheme(
    primary = Ink,
    onPrimary = Color.White,
    secondary = Mute,
    background = Paper,
    surface = Paper,
    onBackground = Ink,
    onSurface = Ink,
    error = Color(0xFF8C3A32),
    onError = Color.White,
    outline = Color(0xFFD8D6D1),
)

@Composable
fun SiaTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = SiaColors,
        content = content,
    )
}
