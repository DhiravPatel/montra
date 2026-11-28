import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/google_flow.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/auth/domain/google_link.dart';
import 'package:url_launcher/url_launcher.dart';

/// "Continue with Google" (AUTH-014), shown only when `GET /auth/providers`
/// says Google is configured. Starts the flow on the API, opens Google's
/// consent page in the system browser and waits for the callback link: an
/// App Link when the owner's domain is set up, otherwise the link pasted
/// from the browser page that asks to finish in the app.
class GoogleSignInButton extends ConsumerStatefulWidget {
  /// Creates the button.
  const GoogleSignInButton({
    required this.intent,
    required this.request,
    required this.onProblem,
    super.key,
  });

  /// Widget key used by tests.
  static const Key buttonKey = Key('google.continue');

  /// Why the flow is started.
  final GoogleIntent intent;

  /// Builds the start request; null (after reporting why) stops.
  final GoogleStartBody? Function() request;

  /// Reports a problem to show above the form (null clears it).
  final ValueChanged<String?> onProblem;

  @override
  ConsumerState<GoogleSignInButton> createState() => _GoogleSignInButtonState();
}

class _GoogleSignInButtonState extends ConsumerState<GoogleSignInButton> {
  bool _busy = false;

  Future<void> _start() async {
    final AppLocalizations l10n = context.l10n;
    if (_busy) {
      return;
    }
    widget.onProblem(null);
    final GoogleStartBody? body = widget.request();
    if (body == null) {
      return;
    }
    setState(() => _busy = true);
    try {
      final GoogleStart start = await ref
          .read(authApiProvider)
          .googleStart(body);
      if (!mounted) {
        return;
      }
      ref
          .read(googleFlowProvider.notifier)
          .begin(
            GoogleFlow(
              state: start.state,
              intent: widget.intent,
              expiresAt: start.expiresAt,
            ),
          );
      bool opened = false;
      try {
        opened = await launchUrl(
          Uri.parse(start.authorizationUrl),
          mode: LaunchMode.externalApplication,
        );
      } on PlatformException {
        opened = false;
      }
      if (!mounted) {
        return;
      }
      if (!opened) {
        ref.read(googleFlowProvider.notifier).clear();
        widget.onProblem(l10n.googleBrowserFailed);
        return;
      }
      await GoogleWaitingSheet.show(context, state: start.state);
    } on ApiException catch (error) {
      if (mounted) {
        widget.onProblem(
          error.code == ErrorObjectCode.notFound
              ? l10n.googleUnavailable
              : describeError(l10n, error),
        );
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AsyncValue<ProvidersDto> providers = ref.watch(authProvidersProvider);
    if (providers.value?.google != true) {
      return const SizedBox.shrink();
    }
    final AppLocalizations l10n = context.l10n;
    return OutlinedButton.icon(
      key: GoogleSignInButton.buttonKey,
      onPressed: _busy ? null : _start,
      icon: _busy
          ? const SizedBox.square(
              dimension: 18,
              child: CircularProgressIndicator(strokeWidth: 2),
            )
          : const Icon(Icons.account_circle_outlined),
      label: Text(l10n.googleContinue),
    );
  }
}

/// Bottom sheet shown while the browser is open: explains what to do and
/// accepts the callback link pasted from the browser.
class GoogleWaitingSheet extends StatefulWidget {
  /// Creates the sheet for the flow with [state].
  const GoogleWaitingSheet({required this.state, super.key});

  /// The flow state the pasted link must carry.
  final String state;

  /// Widget key of the paste field.
  static const Key linkKey = Key('google.link');

  /// Shows the sheet; it closes when a valid link is handed to the router or
  /// the person cancels.
  static Future<void> show(BuildContext context, {required String state}) =>
      showModalBottomSheet<void>(
        context: context,
        isScrollControlled: true,
        useSafeArea: true,
        showDragHandle: true,
        builder: (BuildContext context) => GoogleWaitingSheet(state: state),
      );

  @override
  State<GoogleWaitingSheet> createState() => _GoogleWaitingSheetState();
}

class _GoogleWaitingSheetState extends State<GoogleWaitingSheet> {
  final TextEditingController _link = TextEditingController();
  String? _error;

  @override
  void dispose() {
    _link.dispose();
    super.dispose();
  }

  void _submit() {
    final AppLocalizations l10n = context.l10n;
    final GoogleCallbackLink? link = GoogleCallbackLink.parse(_link.text);
    if (link == null) {
      setState(() => _error = l10n.googleLinkInvalid);
      return;
    }
    if (link.state != widget.state) {
      setState(() => _error = l10n.googleLinkStale);
      return;
    }
    final String location = Uri(
      path: AppRoutes.googleCallback,
      queryParameters: <String, String>{'code': link.code, 'state': link.state},
    ).toString();
    Navigator.of(context).pop();
    GoRouter.of(context).go(location);
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    return Padding(
      padding: EdgeInsets.fromLTRB(
        Insets.lg,
        Insets.sm,
        Insets.lg,
        Insets.lg + MediaQuery.viewInsetsOf(context).bottom,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Text(l10n.googleWaitingTitle, style: theme.textTheme.titleLarge),
          const SizedBox(height: Insets.sm),
          Text(l10n.googleWaitingBody, style: theme.textTheme.bodyMedium),
          const SizedBox(height: Insets.lg),
          TextField(
            key: GoogleWaitingSheet.linkKey,
            controller: _link,
            keyboardType: TextInputType.url,
            textInputAction: TextInputAction.done,
            autocorrect: false,
            enableSuggestions: false,
            enableIMEPersonalizedLearning: false,
            minLines: 1,
            maxLines: 4,
            decoration: InputDecoration(
              labelText: l10n.googlePasteLinkLabel,
              errorText: _error,
              suffixIcon: IconButton(
                tooltip: l10n.pasteFromClipboard,
                icon: const Icon(Icons.content_paste),
                onPressed: () async {
                  final ClipboardData? data = await Clipboard.getData(
                    Clipboard.kTextPlain,
                  );
                  final String? text = data?.text;
                  if (text != null) {
                    _link.text = text.trim();
                  }
                },
              ),
            ),
            onSubmitted: (_) => _submit(),
          ),
          const SizedBox(height: Insets.md),
          FilledButton(
            key: const Key('google.linkContinue'),
            onPressed: _submit,
            child: Text(l10n.actionContinue),
          ),
          TextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: Text(l10n.actionCancel),
          ),
        ],
      ),
    );
  }
}
