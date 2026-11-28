package app.montra.mobile

import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import android.view.WindowManager
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

class MainActivity : FlutterActivity() {
    /**
     * Text shared into Montra (Think Twice share target) that Dart has not
     * taken yet. Dart reads it once with "takeSharedText"; see
     * lib/core/share/share_intents.dart.
     */
    private var pendingSharedText: String? = null
    private var shareChannel: MethodChannel? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        // Before super.onCreate, which attaches the engine: the launch
        // intent's text is then ready when Dart first asks. A share is not
        // replayed when the activity is recreated or reopened from Recents.
        if (savedInstanceState == null) {
            pendingSharedText = sharedTextOf(intent)
        }
        super.onCreate(savedInstanceState)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        val text = sharedTextOf(intent) ?: return
        pendingSharedText = text
        shareChannel?.invokeMethod("sharedTextAvailable", null)
    }

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        // Think Twice share target: hands shared text to Dart, which keeps
        // only the first https link and never fetches it.
        shareChannel = MethodChannel(flutterEngine.dartExecutor.binaryMessenger, SHARE_CHANNEL).apply {
            setMethodCallHandler { call, result ->
                when (call.method) {
                    "takeSharedText" -> {
                        result.success(pendingSharedText)
                        pendingSharedText = null
                    }
                    else -> result.notImplemented()
                }
            }
        }
        createNotificationChannel()
        // Lets Dart mark screens that show secrets (two-step verification
        // setup key, recovery codes) as secure: no screenshots, no screen
        // recording, blank thumbnail in Recents. See lib/core/widgets/secure_window.dart.
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, SECURE_WINDOW_CHANNEL)
            .setMethodCallHandler { call, result ->
                when (call.method) {
                    "enable" -> {
                        window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
                        result.success(null)
                    }
                    "disable" -> {
                        window.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
                        result.success(null)
                    }
                    else -> result.notImplemented()
                }
            }
        // Phone notifications (MOB-005): opens this app's notification
        // settings when the person blocked them. See lib/core/push/system_settings.dart.
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, PUSH_SETTINGS_CHANNEL)
            .setMethodCallHandler { call, result ->
                when (call.method) {
                    "openNotificationSettings" -> result.success(openNotificationSettings())
                    else -> result.notImplemented()
                }
            }
    }

    /**
     * The channel push notifications are posted to (the server names it in
     * every message, and AndroidManifest.xml makes it the default). Created
     * every start: creating an existing channel is a no-op, and the person's
     * own importance/sound changes are kept.
     */
    private fun createNotificationChannel() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
        val manager = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        val channel = NotificationChannel(
            PUSH_CHANNEL_ID,
            getString(R.string.push_channel_name),
            NotificationManager.IMPORTANCE_DEFAULT,
        ).apply {
            description = getString(R.string.push_channel_description)
            setShowBadge(true)
        }
        manager.createNotificationChannel(channel)
    }

    /**
     * The text of an ACTION_SEND text/plain intent, or null. Capped so a
     * huge share cannot be passed across the channel; Dart reads only the
     * first https link out of it.
     */
    private fun sharedTextOf(intent: Intent?): String? {
        if (intent == null || intent.action != Intent.ACTION_SEND) return null
        if ((intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) != 0) return null
        val type = intent.type ?: return null
        if (!type.startsWith("text/")) return null
        val text = intent.getCharSequenceExtra(Intent.EXTRA_TEXT)?.toString() ?: return null
        if (text.isBlank()) return null
        return if (text.length > MAX_SHARED_TEXT) text.substring(0, MAX_SHARED_TEXT) else text
    }

    private fun openNotificationSettings(): Boolean {
        val intent = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS)
                .putExtra(Settings.EXTRA_APP_PACKAGE, packageName)
        } else {
            Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", packageName, null))
        }
        intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        return try {
            startActivity(intent)
            true
        } catch (e: android.content.ActivityNotFoundException) {
            false
        }
    }

    private companion object {
        const val SECURE_WINDOW_CHANNEL = "app.montra.mobile/secure_window"
        const val PUSH_SETTINGS_CHANNEL = "app.montra.mobile/push_settings"
        // Must match ChannelShareIntents.channelName in lib/core/share/share_intents.dart.
        const val SHARE_CHANNEL = "app.montra.mobile/share"
        const val MAX_SHARED_TEXT = 8192
        // Must match notifications.AndroidChannelID on the server and the
        // default_notification_channel_id meta-data in AndroidManifest.xml.
        const val PUSH_CHANNEL_ID = "montra_default"
    }
}
