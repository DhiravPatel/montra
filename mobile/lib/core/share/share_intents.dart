import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/share/shared_link.dart';

/// Text shared into Montra from another app (Android "Share" →
/// Montra), handed over by `MainActivity.kt` on the
/// `app.montra.mobile/share` channel.
///
/// Android only. The activity keeps the text of an `ACTION_SEND`
/// `text/plain` intent (the launch intent, or a new one while the app
/// runs) until Dart takes it ([take]) and says when a new one arrived
/// ([arrivals]); taking clears it, so each share is handled once.
///
/// iOS has no share target yet: receiving shares there needs a separate
/// Share Extension target with an App Group, its own entitlements and
/// provisioning, which this app does not ship. On iOS, people paste the
/// link into Think Twice → Add.
abstract class ShareIntents {
  /// Takes the pending shared text, if any (it is cleared).
  Future<String?> take();

  /// Fires when new shared text is waiting while the app runs.
  Stream<void> get arrivals;
}

/// [ShareIntents] over the platform channel.
class ChannelShareIntents implements ShareIntents {
  /// Creates the bridge; [channel] is injectable for tests.
  ChannelShareIntents({MethodChannel? channel})
    : _channel = channel ?? const MethodChannel(channelName) {
    _channel.setMethodCallHandler((MethodCall call) async {
      if (call.method == 'sharedTextAvailable') {
        _arrivals.add(null);
      }
      return null;
    });
  }

  /// The channel name (`MainActivity.SHARE_CHANNEL`).
  static const String channelName = 'app.montra.mobile/share';

  final MethodChannel _channel;
  final StreamController<void> _arrivals = StreamController<void>.broadcast();

  @override
  Future<String?> take() async {
    try {
      return await _channel.invokeMethod<String>('takeSharedText');
    } on MissingPluginException {
      return null;
    } on PlatformException {
      return null;
    }
  }

  @override
  Stream<void> get arrivals => _arrivals.stream;

  /// Stops listening.
  void dispose() {
    _channel.setMethodCallHandler(null);
    unawaited(_arrivals.close());
  }
}

/// No share target on this platform.
class NoShareIntents implements ShareIntents {
  /// Creates the no-op source.
  const NoShareIntents();

  @override
  Future<String?> take() async => null;

  @override
  Stream<void> get arrivals => const Stream<void>.empty();
}

/// The share source: the channel on Android, nothing elsewhere.
/// Overridden in tests.
final Provider<ShareIntents> shareIntentsProvider = Provider<ShareIntents>((
  Ref ref,
) {
  if (kIsWeb || defaultTargetPlatform != TargetPlatform.android) {
    return const NoShareIntents();
  }
  final ChannelShareIntents intents = ChannelShareIntents();
  ref.onDispose(intents.dispose);
  return intents;
});

/// Where shared [text] opens: Think Twice → Add with the first https link
/// in it filled in, or null when it holds no https link. The link is
/// never opened or fetched.
String? sharedTextRoute(String? text) {
  final String? link = firstHttpsLink(text);
  return link == null ? null : AppRoutes.thinkTwiceNewWithLink(link);
}
