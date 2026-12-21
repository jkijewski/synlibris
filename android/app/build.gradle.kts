import java.util.Properties

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

// Release signing (see docs/development/release.md): the key never enters the
// repository. android/keystore.properties (ignored by git) or environment
// variables name the keystore; without them the release APK stays unsigned.
val signing = Properties().apply {
    rootProject.file("keystore.properties").takeIf { it.exists() }?.inputStream()?.use { load(it) }
}
fun signingValue(key: String, env: String): String? = signing.getProperty(key) ?: System.getenv(env)

// One version for the whole release: the VERSION and BUILD files at the
// repository root, shared with the DSM package (1.0.0-121 = VERSION-BUILD).
// versionCode = major * 10,000,000 + minor * 100,000 + patch * 1,000 + build,
// so 1.0.0 build 121 is 10000121 and every new build installs over the last.
val release: String = rootProject.file("../VERSION").readText().trim()
val build: Int = rootProject.file("../BUILD").readText().trim().toInt()
val releaseCode: Int = release.split(".").map { it.toInt() }
    .let { (major, minor, patch) ->
        require(minor < 100 && patch < 100 && build < 1000) { "version $release-$build does not fit the versionCode scheme" }
        major * 10_000_000 + minor * 100_000 + patch * 1_000 + build
    }

android {
    namespace = "pl.synlibris.app"
    compileSdk {
        version = release(37) { minorApiLevel = 1 }
    }

    defaultConfig {
        applicationId = "pl.synlibris.app"
        minSdk = 26 // APP-090
        targetSdk = 37
        versionCode = releaseCode
        versionName = "$release-$build" // as the DSM package: 1.0.0-121
        // the oldest NAS API this app works with (APP-080, NFR-130): a NAS
        // below it asks to be updated; newer minor versions are fine
        buildConfigField("String", "API_VERSION", "\"1.12\"")
    }

    // English is the only UI language (APP-100): drop library translations too.
    androidResources {
        localeFilters += "en"
    }

    signingConfigs {
        val store = signingValue("storeFile", "SYNLIBRIS_KEYSTORE")
        if (store != null) {
            create("release") {
                storeFile = file(store)
                storePassword = signingValue("storePassword", "SYNLIBRIS_KEYSTORE_PASSWORD")
                keyAlias = signingValue("keyAlias", "SYNLIBRIS_KEY_ALIAS") ?: "synlibris"
                keyPassword = signingValue("keyPassword", "SYNLIBRIS_KEY_PASSWORD") ?: storePassword
            }
        }
    }

    buildTypes {
        release {
            signingConfig = signingConfigs.findByName("release")
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    buildFeatures {
        compose = true
        buildConfig = true
    }
    dependenciesInfo {
        // no signed dependency blob for Google Play (F-Droid friendly, APP-060)
        includeInApk = false
        includeInBundle = false
    }
    testOptions {
        // Robolectric renders the real screens for the README pictures
        unitTests.isIncludeAndroidResources = true
        unitTests.all { test ->
            // scripts/screenshots/run.sh: -Pscreenshots.nas=http://127.0.0.1:18787 -Pscreenshots.token=… -Pscreenshots.out=…
            listOf("nas", "token", "out").forEach { k ->
                project.findProperty("screenshots.$k")?.let { test.systemProperty("screenshots.$k", it) }
            }
            if (project.hasProperty("screenshots.out")) test.systemProperty("roborazzi.test.record", "true")
            test.testLogging.showStandardStreams = project.hasProperty("screenshots.out")
        }
    }
    lint {
        abortOnError = true
        warningsAsErrors = false
    }
    packaging {
        resources.excludes += setOf("META-INF/*.kotlin_module", "DebugProbesKt.bin", "kotlin-tooling-metadata.json")
    }
}

kotlin {
    compilerOptions {
        jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17)
    }
}

dependencies {
    implementation(platform(libs.compose.bom))
    implementation(libs.compose.ui)
    implementation(libs.compose.material3)
    implementation(libs.compose.icons.core)
    implementation(libs.activity.compose)
    implementation(libs.lifecycle.runtime.compose)
    implementation(libs.core.ktx)
    implementation(libs.exifinterface)
    implementation(libs.camera.camera2)
    implementation(libs.camera.lifecycle)
    implementation(libs.camera.view)
    // barcode and QR decoding on the phone, Apache 2.0, no network (APP-060)
    implementation(libs.zxing.cpp)
    implementation(libs.okhttp)
    implementation(libs.serialization.json)

    testImplementation(libs.junit)
    testImplementation(libs.okhttp.mockwebserver)
    testImplementation(libs.okhttp.tls)
    testImplementation(libs.snakeyaml)
    testImplementation(libs.coroutines.test)
    testImplementation(libs.robolectric)
    testImplementation(libs.roborazzi)
}

// The licence texts of the third-party libraries travel inside the APK
// (assets/THIRD_PARTY_NOTICES.txt, NFR-170), copied from the repository root
// so there is only one copy of the file.
abstract class CopyNotices : DefaultTask() {
    @get:InputFile abstract val source: RegularFileProperty
    @get:OutputDirectory abstract val outputDir: DirectoryProperty
    @TaskAction fun copy() {
        val out = outputDir.get().asFile
        out.mkdirs()
        source.get().asFile.copyTo(out.resolve("THIRD_PARTY_NOTICES.txt"), overwrite = true)
    }
}
val copyNotices = tasks.register<CopyNotices>("copyThirdPartyNotices") {
    source.set(rootProject.layout.projectDirectory.file("../THIRD_PARTY_NOTICES.txt"))
}
androidComponents {
    onVariants { variant ->
        variant.sources.assets?.addGeneratedSourceDirectory(copyNotices, CopyNotices::outputDir)
    }
}
