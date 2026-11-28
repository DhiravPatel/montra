import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/auth/google_flow.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/auth/domain/google_link.dart';
import 'package:montra_mobile/features/auth/presentation/sign_in_screen.dart';
import 'package:montra_mobile/features/auth/presentation/widgets/auth_scaffold.dart';

enum _Phase { working, done }

/// `/auth/google/callback?code=…&state=…` (AUTH-014): opened as an App Link
/// or from the pasted link. Only a flow this app started (same state, not
/// expired) is finished; the code is posted exactly once.
class GoogleCallbackScreen extends ConsumerStatefulWidget {
  /// Creates the screen for the callback [link] (null when the URL lacked
  /// code or state).
  const GoogleCallbackScreen({required this.link, super.key});

  /// Code and state from the URL.
  final GoogleCallbackLink? link;

  @override
  ConsumerState<GoogleCallbackScreen> createState() =>
      _GoogleCallbackScreenState();
}

class _GoogleCallbackScreenState extends ConsumerState<GoogleCallbackScreen> {
  _Phase _phase = _Phase.working;
  Widget? _result;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _run());
  }

  Future<void> _run() async {
    final AppLocalizations l10n = context.l10n;
    final GoogleCallbackLink? link = widget.link;
    final GoogleFlow? flow = ref.read(googleFlowProvider);
    if (link == null || flow == null || !flow.matches(link.state)) {
      _finish(_message(l10n.googleNoFlow, tone: NoticeTone.warning));
      return;
    }
    ref.read(googleFlowProvider.notifier).clear();
    try {
      final GoogleOutcome outcome = await ref
          .read(authControllerProvider.notifier)
          .finishGoogle(code: link.code, state: link.state);
      if (!mounted) {
        return;
      }
      switch (outcome) {
        case GoogleSignedIn():
          // The root redirect sends a signed-in user to Home (or the
          // optional setup for a new account).
          context.go(AppRoutes.root);
        case GoogleNeedsMfa(:final String mfaToken):
          context.go(
            AppRoutes.signIn,
            extra: SignInHandoff(mfaToken: mfaToken),
          );
        case GoogleLinkRequired(:final String email):
          _finish(
            _message(
              l10n.googleLinkRequiredBody(email),
              title: l10n.googleLinkRequiredTitle,
              action: SubmitButton(
                label: l10n.backToSignIn,
                onPressed: () async => context.go(
                  AppRoutes.signIn,
                  extra: SignInHandoff(email: email),
                ),
              ),
            ),
          );
        case GoogleRegistrationRequired():
          _finish(
            _message(
              l10n.googleRegistrationRequiredBody,
              title: l10n.googleRegistrationRequiredTitle,
              action: SubmitButton(
                label: l10n.goToSignUpButton,
                onPressed: () async => context.go(AppRoutes.signUp),
              ),
            ),
          );
        case GoogleLinked():
          showSnackAfterNavigation(context, l10n.googleLinkedNotice);
          context.go(AppRoutes.linkedAccounts);
      }
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      _finish(_message(_describe(l10n, error), tone: NoticeTone.error));
    }
  }

  String _describe(AppLocalizations l10n, ApiException error) {
    switch (error.code) {
      case ErrorObjectCode.gone:
        return l10n.googleExpired;
      case ErrorObjectCode.unauthenticated:
        return l10n.googleRejected;
      case ErrorObjectCode.notFound:
        return l10n.googleUnavailable;
      case ErrorObjectCode.domainRuleViolation:
        if (error.details.any(
          (Detail d) => d.code == 'provider_email_unverified',
        )) {
          return l10n.googleUnverified;
        }
      case ErrorObjectCode.conflict:
        if (error.details.any(
          (Detail d) => d.code == 'oauth_client_mismatch',
        )) {
          return l10n.googleFinishedElsewhere;
        }
      default:
        break;
    }
    return describeError(l10n, error);
  }

  Widget _message(
    String body, {
    String? title,
    NoticeTone tone = NoticeTone.info,
    Widget? action,
  }) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: <Widget>[
      NoticeBanner(tone: tone, title: title, message: body),
      const SizedBox(height: Insets.lg),
      action ??
          SubmitButton(
            kind: SubmitButtonKind.outlined,
            label: context.l10n.backToSignIn,
            onPressed: () async => context.go(AppRoutes.signIn),
          ),
    ],
  );

  void _finish(Widget result) {
    if (mounted) {
      setState(() {
        _phase = _Phase.done;
        _result = result;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return AuthScaffold(
      title: l10n.googleCallbackTitle,
      children: <Widget>[
        if (_phase == _Phase.working)
          LoadingStateView(label: l10n.googleCallbackPending)
        else
          _result!,
      ],
    );
  }
}

/// Shows [message] once the current frame's navigation has happened.
void showSnackAfterNavigation(BuildContext context, String message) {
  final ScaffoldMessengerState? messenger = ScaffoldMessenger.maybeOf(context);
  WidgetsBinding.instance.addPostFrameCallback((_) {
    messenger
      ?..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(message)));
  });
}
