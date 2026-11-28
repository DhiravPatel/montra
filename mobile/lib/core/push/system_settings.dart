import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:url_launcher/url_launcher.dart';

/// Opens the phone's notification settings for Montra, for when the
/// person blocked notifications and wants them back.
abstract interface class SystemSettingsLauncher {
  /// Opens the system notification settings of this app. Returns false
  /// when the platform could not.
  Future<bool> openNotificationSettings();
}

/// The platform launcher: Android through a method channel handled in
/// `MainActivity.kt` (`ACTION_APP_NOTIFICATION_SETTINGS`), iOS through the
/// `app-settings:` URL.
final class PlatformSettingsLauncher implements SystemSettingsLauncher {
  /// Creates the launcher.
  const PlatformSettingsLauncher();

  static const MethodChannel _channel = MethodChannel(
    'app.montra.mobile/push_settings',
  );

  @override
  Future<bool> openNotificationSettings() async {
    if (kIsWeb) {
      return false;
    }
    switch (defaultTargetPlatform) {
      case TargetPlatform.android:
        try {
          return await _channel.invokeMethod<bool>(
                'openNotificationSettings',
              ) ??
              false;
        } on MissingPluginException {
          return false;
        } on PlatformException {
          return false;
        }
      case TargetPlatform.iOS:
        try {
          return await launchUrl(Uri.parse('app-settings:'));
        } on PlatformException {
          return false;
        }
      default:
        return false;
    }
  }
}

/// The settings launcher. Overridden in tests.
final Provider<SystemSettingsLauncher> systemSettingsLauncherProvider =
    Provider<SystemSettingsLauncher>(
      (Ref ref) => const PlatformSettingsLauncher(),
    );
