import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/push/push_messaging.dart';
import 'package:montra_mobile/core/push/push_service.dart';
import 'package:montra_mobile/features/notifications/application/unread_count.dart';
import 'package:montra_mobile/features/notifications/data/notifications_api.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';

/// Reacts to push notifications (MOB-005).
///
/// * A tapped notification (background or terminated app) is re-read from
///   the API (`PATCH /notifications/{id}` with `read: true`, which also
///   marks it read) and opened through the same route mapping as the
///   notification centre, so the payload's text is never trusted. Without
///   a session, only the payload's app path is used; the router then asks
///   for sign-in and returns to it afterwards.
/// * A message that arrives while the app is open refreshes the unread
///   badge and the centre, and shows a short banner with the server's
///   title and a "View" action.
/// * When the app returns to the foreground, the device permission and
///   registration are re-checked (the person may have allowed
///   notifications in the system settings meanwhile).
class PushHandlers extends ConsumerStatefulWidget {
  /// Creates the handlers around [child].
  const PushHandlers({required this.router, required this.child, super.key});

  /// The app router.
  final GoRouter router;

  /// The app.
  final Widget child;

  @override
  ConsumerState<PushHandlers> createState() => _PushHandlersState();
}

class _PushHandlersState extends ConsumerState<PushHandlers>
    with WidgetsBindingObserver {
  StreamSubscription<PushMessage>? _opened;
  StreamSubscription<PushMessage>? _received;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    final PushService service = ref.read(pushServiceProvider.notifier);
    _opened = service.opened.listen((PushMessage m) => unawaited(_open(m)));
    _received = service.received.listen(
      (PushMessage m) => unawaited(_announce(m)),
    );
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    unawaited(_opened?.cancel());
    unawaited(_received?.cancel());
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      unawaited(ref.read(pushServiceProvider.notifier).sync());
    }
  }

  bool get _signedIn => ref.read(authControllerProvider) is SignedIn;

  /// The route for a message: the server's notification when signed in,
  /// else the payload's app path (allow-listed), else the centre.
  Future<String> _routeFor(PushMessage m, {required bool markRead}) async {
    final String? id = m.notificationId;
    if (id != null && _signedIn) {
      try {
        final NotificationsApi api = ref.read(notificationsApiProvider);
        final NotificationDto n = markRead
            ? await api.update(id, read: true)
            : await _find(api, id) ?? await api.update(id, read: true);
        ref.read(notificationsRevisionProvider.notifier).bump();
        return notificationRoute(n) ?? AppRoutes.notifications;
      } on Object {
        // Offline or already gone: fall back to the link.
      }
    }
    final String? link = m.deepLink;
    return (link == null ? null : appRouteForDeepLink(link)) ??
        AppRoutes.notifications;
  }

  Future<void> _open(PushMessage m) async {
    final String route = await _routeFor(m, markRead: true);
    if (mounted) {
      await widget.router.push(route);
    }
  }

  Future<void> _announce(PushMessage m) async {
    ref.read(notificationsRevisionProvider.notifier).bump();
    final String? id = m.notificationId;
    NotificationDto? n;
    if (id != null && _signedIn) {
      try {
        n = await _find(ref.read(notificationsApiProvider), id);
      } on Object {
        // Shown without the title.
      }
    }
    if (!mounted) {
      return;
    }
    final AppLocalizations l10n = context.l10n;
    final String route =
        (n == null ? null : notificationRoute(n)) ??
        (m.deepLink == null ? null : appRouteForDeepLink(m.deepLink!)) ??
        AppRoutes.notifications;
    ScaffoldMessenger.maybeOf(context)
      ?..hideCurrentSnackBar()
      ..showSnackBar(
        SnackBar(
          content: Text(n?.title ?? l10n.notifPushNewNotification),
          duration: const Duration(seconds: 6),
          action: SnackBarAction(
            label: l10n.notifPushView,
            onPressed: () {
              if (n != null && n.readAt == null) {
                unawaited(_markRead(n.id));
              }
              unawaited(widget.router.push(route));
            },
          ),
        ),
      );
  }

  Future<void> _markRead(String id) async {
    try {
      await ref.read(notificationsApiProvider).update(id, read: true);
      ref.read(notificationsRevisionProvider.notifier).bump();
    } on Object {
      // The centre shows it unread; fine.
    }
  }

  /// The notification among the newest unread ones, or null.
  static Future<NotificationDto?> _find(NotificationsApi api, String id) async {
    final List<NotificationDto> page = (await api.list(unread: true)).items;
    for (final NotificationDto n in page) {
      if (n.id == id) {
        return n;
      }
    }
    return null;
  }

  @override
  Widget build(BuildContext context) => widget.child;
}
