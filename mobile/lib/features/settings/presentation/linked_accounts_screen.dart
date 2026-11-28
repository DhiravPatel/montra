import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/auth/google_flow.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/settings/application/passkeys_controller.dart';
import 'package:montra_mobile/features/settings/data/account_security_api.dart';
import 'package:montra_mobile/features/settings/presentation/reauth_sheet.dart';
import 'package:url_launcher/url_launcher.dart';

/// Settings → Security → Connected accounts (AUTH-014): link Google (recent
/// re-authentication, then Google's consent page in the system browser; the
/// callback link returns to the app) and disconnect it while a password or
/// passkey remains.
class LinkedAccountsScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const LinkedAccountsScreen({super.key});

  @override
  ConsumerState<LinkedAccountsScreen> createState() =>
      _LinkedAccountsScreenState();
}

class _LinkedAccountsScreenState extends ConsumerState<LinkedAccountsScreen> {
  bool _busy = false;
  String? _error;

  Future<void> _connect() async {
    final AppLocalizations l10n = context.l10n;
    if (_busy) {
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final GoogleStart? start = await runWithReauth<GoogleStart>(
        context,
        ref.read(accountSecurityApiProvider).googleLinkStart,
      );
      if (!mounted || start == null) {
        return;
      }
      ref
          .read(googleFlowProvider.notifier)
          .begin(
            GoogleFlow(
              state: start.state,
              intent: GoogleIntent.link,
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
      if (!opened && mounted) {
        ref.read(googleFlowProvider.notifier).clear();
        setState(() => _error = l10n.googleBrowserFailed);
      }
    } on ApiException catch (error) {
      if (mounted) {
        setState(
          () => _error = error.code == ErrorObjectCode.notFound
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

  Future<void> _disconnect() async {
    final AppLocalizations l10n = context.l10n;
    if (_busy) {
      return;
    }
    final bool confirmed = await showConfirmDialog(
      context,
      title: l10n.linkedDisconnectConfirmTitle,
      body: l10n.linkedDisconnectConfirmBody,
      confirmLabel: l10n.linkedDisconnect,
      destructive: true,
    );
    if (!confirmed || !mounted) {
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final bool? done = await runWithReauth<bool>(context, () async {
        await ref.read(identitiesControllerProvider.notifier).unlinkGoogle();
        return true;
      });
      if (mounted && done == true) {
        showSnack(context, l10n.linkedDisconnected);
      }
    } on ApiException catch (error) {
      if (mounted) {
        final bool last = error.details.any(
          (Detail d) => d.code == 'last_sign_in_method',
        );
        setState(
          () => _error = last
              ? l10n.linkedLastMethod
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
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<IdentityDto>> identities = ref.watch(
      identitiesControllerProvider,
    );
    final bool googleOffered =
        ref.watch(authProvidersProvider).value?.google ?? false;
    final AuthState auth = ref.watch(authControllerProvider);
    final bool hasPassword = auth is SignedIn ? auth.user.hasPassword : true;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.linkedAccountsTitle)),
      body: AsyncValueView<List<IdentityDto>>(
        value: identities,
        onRetry: () => ref.invalidate(identitiesControllerProvider),
        data: (List<IdentityDto> list) {
          final IdentityDto? google = list.isEmpty ? null : list.first;
          return RefreshIndicator(
            onRefresh: () =>
                ref.read(identitiesControllerProvider.notifier).reload(),
            child: ListView(
              physics: const AlwaysScrollableScrollPhysics(),
              children: <Widget>[
                if (_error != null)
                  ContentFrame(
                    child: NoticeBanner(
                      tone: NoticeTone.error,
                      message: _error!,
                    ),
                  ),
                if (!hasPassword)
                  ContentFrame(
                    child: NoticeBanner(message: l10n.linkedNoPassword),
                  ),
                ListTile(
                  leading: const CircleAvatar(
                    child: Icon(Icons.account_circle_outlined, size: 20),
                  ),
                  title: Text(l10n.linkedGoogle),
                  subtitle: Padding(
                    padding: const EdgeInsets.only(top: Insets.xs),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        StatusLabel(
                          text: google == null
                              ? l10n.linkedNotConnected
                              : l10n.linkedConnected,
                          tone: google == null
                              ? StatusTone.neutral
                              : StatusTone.positive,
                        ),
                        if (google?.email != null) ...<Widget>[
                          const SizedBox(height: Insets.xs),
                          Text(l10n.linkedConnectedAs(google!.email!)),
                        ],
                      ],
                    ),
                  ),
                  isThreeLine: google?.email != null,
                ),
                ContentFrame(
                  child: google != null
                      ? SubmitButton(
                          key: const Key('linked.disconnect'),
                          kind: SubmitButtonKind.outlined,
                          label: l10n.linkedDisconnect,
                          busy: _busy,
                          onPressed: _busy ? null : _disconnect,
                        )
                      : googleOffered
                      ? SubmitButton(
                          key: const Key('linked.connect'),
                          label: l10n.linkedConnect,
                          busy: _busy,
                          onPressed: _busy ? null : _connect,
                        )
                      : Text(
                          l10n.googleUnavailable,
                          style: Theme.of(context).textTheme.bodyMedium,
                        ),
                ),
              ],
            ),
          );
        },
      ),
    );
  }
}
