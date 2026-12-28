plugins {
    // Android 平台辅助程序从 AGP 的类路径加载 D8，不构建 APK。
    alias(libs.plugins.android.kmp.library) apply false
    alias(libs.plugins.compose.multiplatform) apply false
    alias(libs.plugins.kotlin.multiplatform) apply false
    alias(libs.plugins.kotlin.compose) apply false
    alias(libs.plugins.kotlin.serialization) apply false
}

extra["netproxyClientVersion"] = providers.fileContents(layout.projectDirectory.file("../../VERSION")).asText.get().trim()
