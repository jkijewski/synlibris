plugins {
    alias(libs.plugins.android.application) apply false
    // AGP 9 compiles Kotlin itself; these plugins pin the Kotlin version and add Compose and serialization.
    alias(libs.plugins.kotlin.compose) apply false
    alias(libs.plugins.kotlin.serialization) apply false
}
