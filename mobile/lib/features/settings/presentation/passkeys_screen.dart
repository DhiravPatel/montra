import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/formatting/relative_time.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/settings/application/passkeys_controller.dart';
import 'package:montra_mobile/features/settings/presentation/reauth_sheet.dart';

/// Settings → Security → Passkeys (AUTH-014): the passkeys registered on
/// the web, with rename and remove. Registering a passkey from this app
/// waits on the owner's domain (assetlinks.json / apple-app-site-association
/// and the Android app origin), so the screen says where to add one.
class PasskeysScreen extends ConsumerStatefulWidget {
  /// Creates the screen; [now] is injectable for tests.
  const PasskeysScreen({this.now, super.key});

  /// Clock used for "last used" labels.
  final DateTime Function()? now;

  @override
  ConsumerState<PasskeysScreen> createState() => _PasskeysScreenState();
}

class _PasskeysScreenState extends ConsumerState<PasskeysScreen> {
  String? _busyId;

  Future<void> _rename(PasskeyDto passkey) async {
    final AppLocalizations l10n = context.l10n;
    final String? name = await _PasskeyNameDialog.show(
      context,
      initial: passkey.nickname,
    );
    if (name == null || name == passkey.nickname || !mounted) {
      return;
    }
    setState(() => _busyId = passkey.id);
    try {
      await ref.read(passkeysControllerProvider.notifier).rename(passkey, name);
      if (mounted) {
        showSnack(context, l10n.passkeyRenamed);
      }
    } on ApiException catch (error) {
      if (mounted) {
        showSnack(context, describeError(l10n, error));
      }
    } finally {
      if (mounted) {
        setState(() => _busyId = null);
      }
    }
  }

  Future<void> _remove(PasskeyDto passkey) async {
    final AppLocalizations l10n = context.l10n;
    if (_busyId != null) {
      return;
    }
    final bool confirmed = await showConfirmDialog(
      context,
      title: l10n.passkeyRemoveConfirmTitle,
      body: l10n.passkeyRemoveConfirmBody(passkey.nickname),
      confirmLabel: l10n.passkeyRemoveConfirm,
      destructive: true,
    );
    if (!confirmed || !mounted) {
      return;
    }
    setState(() => _busyId = passkey.id);
    try {
      final bool? removed = await runWithReauth<bool>(
        context,
        () => ref.read(passkeysControllerProvider.notifier).remove(passkey),
      );
      if (!mounted || removed == null) {
        return;
      }
      showSnack(
        context,
        removed ? l10n.passkeyRemoved : l10n.passkeyAlreadyRemoved,
      );
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      final bool last = error.details.any(
        (Detail d) => d.code == 'last_sign_in_method',
      );
      showSnack(
        context,
        last ? l10n.passkeyRemoveLast : describeError(l10n, error),
      );
    } finally {
      if (mounted) {
        setState(() => _busyId = null);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<PasskeyDto>> passkeys = ref.watch(
      passkeysControllerProvider,
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.passkeysTitle)),
      body: AsyncValueView<List<PasskeyDto>>(
        value: passkeys,
        onRetry: () => ref.invalidate(passkeysControllerProvider),
        isEmpty: (List<PasskeyDto> list) => list.isEmpty,
        empty: MessageStateView(
          icon: Icons.key_outlined,
          title: l10n.passkeysEmpty,
          body: l10n.passkeysIntro,
        ),
        data: (List<PasskeyDto> list) => RefreshIndicator(
          onRefresh: () =>
              ref.read(passkeysControllerProvider.notifier).reload(),
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.symmetric(vertical: Insets.sm),
            children: <Widget>[
              ContentFrame(
                padding: const EdgeInsets.fromLTRB(
                  Insets.md,
                  Insets.xs,
                  Insets.md,
                  Insets.sm,
                ),
                child: Text(
                  l10n.passkeysIntro,
                  style: Theme.of(context).textTheme.bodyMedium,
                ),
              ),
              for (final PasskeyDto passkey in list) ...<Widget>[
                const Divider(),
                _PasskeyTile(
                  passkey: passkey,
                  now: (widget.now ?? DateTime.now)(),
                  busy: _busyId == passkey.id,
                  onRename: _busyId == null ? () => _rename(passkey) : null,
                  onRemove: _busyId == null ? () => _remove(passkey) : null,
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _PasskeyTile extends StatelessWidget {
  const _PasskeyTile({
    required this.passkey,
    required this.now,
    required this.busy,
    required this.onRename,
    required this.onRemove,
  });

  final PasskeyDto passkey;
  final DateTime now;
  final bool busy;
  final VoidCallback? onRename;
  final VoidCallback? onRemove;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toLanguageTag();
    final DateTime? lastUsed = passkey.lastUsedAt;
    final String usage = lastUsed == null
        ? l10n.passkeyNeverUsed
        : l10n.passkeyLastUsed(
            formatRelativeTime(l10n, lastUsed, now: now, locale: locale),
          );
    return ListTile(
      leading: const CircleAvatar(child: Icon(Icons.key_outlined, size: 20)),
      title: Text(passkey.nickname),
      subtitle: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          const SizedBox(height: Insets.xs),
          StatusLabel(
            text: passkey.backupEligible
                ? l10n.passkeySynced
                : l10n.passkeyDeviceBound,
            tone: passkey.backupEligible
                ? StatusTone.positive
                : StatusTone.neutral,
          ),
          const SizedBox(height: Insets.xs),
          Text(
            '${l10n.passkeyAdded(formatDateTime(passkey.createdAt, locale: locale))} · $usage',
          ),
        ],
      ),
      isThreeLine: true,
      trailing: busy
          ? const SizedBox.square(
              dimension: 24,
              child: CircularProgressIndicator(strokeWidth: 2),
            )
          : MenuAnchor(
              builder:
                  (
                    BuildContext context,
                    MenuController controller,
                    Widget? child,
                  ) => IconButton(
                    tooltip: MaterialLocalizations.of(context).showMenuTooltip,
                    icon: const Icon(Icons.more_vert),
                    onPressed: () => controller.isOpen
                        ? controller.close()
                        : controller.open(),
                  ),
              menuChildren: <Widget>[
                MenuItemButton(
                  key: Key('passkey.rename.${passkey.id}'),
                  leadingIcon: const Icon(Icons.edit_outlined),
                  onPressed: onRename,
                  child: Text(l10n.passkeyRename),
                ),
                MenuItemButton(
                  key: Key('passkey.remove.${passkey.id}'),
                  leadingIcon: const Icon(Icons.delete_outline),
                  onPressed: onRemove,
                  child: Text(l10n.passkeyRemove),
                ),
              ],
            ),
    );
  }
}

/// Asks for a passkey name; resolves to the trimmed name or null.
class _PasskeyNameDialog extends StatefulWidget {
  const _PasskeyNameDialog({required this.initial});

  final String initial;

  static Future<String?> show(
    BuildContext context, {
    required String initial,
  }) => showDialog<String>(
    context: context,
    builder: (BuildContext context) => _PasskeyNameDialog(initial: initial),
  );

  @override
  State<_PasskeyNameDialog> createState() => _PasskeyNameDialogState();
}

class _PasskeyNameDialogState extends State<_PasskeyNameDialog> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late final TextEditingController _name = TextEditingController(
    text: widget.initial,
  );

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  void _submit() {
    if (_form.currentState?.validate() ?? false) {
      Navigator.of(context).pop(_name.text.trim());
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return AlertDialog(
      title: Text(l10n.passkeyRenameTitle),
      content: Form(
        key: _form,
        child: TextFormField(
          key: const Key('passkey.name'),
          controller: _name,
          autofocus: true,
          maxLength: PasskeyRenameBody.nicknameMaxLength,
          textInputAction: TextInputAction.done,
          decoration: InputDecoration(
            labelText: l10n.passkeyNameLabel,
            helperText: l10n.passkeyNameHelp,
            helperMaxLines: 2,
          ),
          validator: (String? v) =>
              (v ?? '').trim().isEmpty ? l10n.passkeyNameRequired : null,
          onFieldSubmitted: (_) => _submit(),
        ),
      ),
      actions: <Widget>[
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(l10n.actionCancel),
        ),
        FilledButton(onPressed: _submit, child: Text(l10n.passkeyRename)),
      ],
    );
  }
}
