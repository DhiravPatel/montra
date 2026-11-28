import java.util.Properties

plugins {
    id("com.android.application")
    // The Flutter Gradle Plugin must be applied after the Android and Kotlin Gradle plugins.
    id("dev.flutter.flutter-gradle-plugin")
    // Firebase Cloud Messaging (mobile push, MOB-005): generates the Firebase
    // resources from google-services.json.
    id("com.google.gms.google-services")
}

// Push without the owner's credentials: google-services.json is git-ignored
// (it is the owner's; see google-services.json.README.md). When it is absent,
// the committed placeholder (project "montra-placeholder") is copied in so
// the build succeeds; the app recognises the placeholder project at runtime
// and does not initialise push.
val googleServicesFile = file("google-services.json")
if (!googleServicesFile.exists()) {
    file("google-services.placeholder.json").copyTo(googleServicesFile, overwrite = true)
    logger.lifecycle("montra: using the placeholder google-services.json (push disabled in this build)")
}

// Release signing is owner-controlled (see README "Release signing"). When
// android/key.properties is absent, release builds fall back to the debug key
// so `flutter run --release` works locally; such builds must never be
// distributed.
val keystoreProperties = Properties().apply {
    val file = rootProject.file("key.properties")
    if (file.exists()) {
        file.inputStream().use { load(it) }
    }
}
val hasReleaseKeystore = keystoreProperties.getProperty("storeFile") != null

// Web domain whose https links (/verify-email, /reset-password) open the app.
// Placeholder until the owner confirms the production domain:
//   flutter build apk -Pmontra.linkHost=app.example.com
val montraLinkHost: String =
    (project.findProperty("montra.linkHost") as String?) ?: "montra.example"

android {
    // OWNER: confirm the final application ID before the first store upload;
    // it cannot change afterwards.
    namespace = "app.montra.mobile"
    compileSdk = flutter.compileSdkVersion
    ndkVersion = flutter.ndkVersion

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    defaultConfig {
        applicationId = "app.montra.mobile"
        // flutter_secure_storage 11 requires API 24+, which is also Flutter's default.
        minSdk = flutter.minSdkVersion
        targetSdk = flutter.targetSdkVersion
        // Uses the version code from pubspec.yaml. When using split APKs, 1000 * ABI_VERSION
        // is added automatically by Flutter. (https://developer.android.com/studio/build/configure-apk-splits#configure-APK-versions)
        // You can force using the value of versionCode by specifying the `-P force-version-code-ignoring-abi=true`
        // flag during build.
        versionCode = flutter.versionCode
        versionName = flutter.versionName
        manifestPlaceholders["montraLinkHost"] = montraLinkHost
    }

    signingConfigs {
        if (hasReleaseKeystore) {
            create("release") {
                keyAlias = keystoreProperties.getProperty("keyAlias")
                keyPassword = keystoreProperties.getProperty("keyPassword")
                storeFile = file(keystoreProperties.getProperty("storeFile"))
                storePassword = keystoreProperties.getProperty("storePassword")
            }
        }
    }

    buildTypes {
        release {
            signingConfig = if (hasReleaseKeystore) {
                signingConfigs.getByName("release")
            } else {
                signingConfigs.getByName("debug")
            }
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17
    }
}

flutter {
    source = "../.."
}
