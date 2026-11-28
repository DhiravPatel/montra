import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/share/share_intents.dart';

/// Opens text shared into Montra from another app (Android share target):
/// the first https link in it goes to Think Twice → Add, filled in and
/// never fetched. Text without an https link is ignored with a short
/// note.
///
/// Signed in, Add is pushed over the current screen. Otherwise the router
/// is sent there and its auth guard keeps it as `next`: the person signs
/// in (or the session is restored) and lands on Add with the link.
class ShareHandlers extends ConsumerStatefulWidget {
  /// Creates the handlers around [child].
  const ShareHandlers({required this.router, required this.child, super.key});

  /// The app router.
  final GoRouter router;

  /// The app.
  final Widget child;

  @override
  ConsumerState<ShareHandlers> createState() => _ShareHandlersState();
}

class _ShareHandlersState extends ConsumerState<ShareHandlers> {
  StreamSubscription<void>? _arrivals;

  @override
  void initState() {
    super.initState();
    final ShareIntents intents = ref.read(shareIntentsProvider);
    _arrivals = intents.arrivals.listen((_) => unawaited(_take()));
    // The text that launched the app, if any.
    unawaited(_take());
  }

  @override
  void dispose() {
    unawaited(_arrivals?.cancel());
    super.dispose();
  }

  Future<void> _take() async {
    final String? text = await ref.read(shareIntentsProvider).take();
    if (text == null || !mounted) {
      return;
    }
    final String? route = sharedTextRoute(text);
    if (route == null) {
      ScaffoldMessenger.maybeOf(context)
        ?..hideCurrentSnackBar()
        ..showSnackBar(SnackBar(content: Text(context.l10n.ttShareNoLink)));
      return;
    }
    if (ref.read(authControllerProvider) is SignedIn) {
      unawaited(widget.router.push(route));
    } else {
      widget.router.go(route);
    }
  }

  @override
  Widget build(BuildContext context) => widget.child;
}
