import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/push/push_endpoints_api.dart';
import 'package:montra_mobile/core/push/push_service.dart';
import 'package:montra_mobile/core/push/system_settings.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';

/// Phone notifications on this device (MOB-005), at the top of the
/// notification settings:
///
/// * **not available in this build** (no push plugin, placeholder Firebase
///   files, or a server without FCM credentials): an honest notice;
/// * **off**: what is sent and a "Turn on push" button, which explains
///   before the phone asks for permission;
/// * **blocked**: the phone refused; a link to the system settings and a
///   re-check;
/// * **on**: a way to turn it off here, and the account's registered
///   phones and browsers (`GET /me/push-endpoints`) with "this phone"
///   marked and the others removable.
class PushCard extends ConsumerStatefulWidget {
  /// Creates the card.
  const PushCard({super.key});

  @override
  ConsumerState<PushCard> createState() => _PushCardState();
}

class _PushCardState extends ConsumerState<PushCard> {
  bool _busy = false;

  Future<void> _turnOn() async {
    final AppLocalizations l10n = context.l10n;
    final bool continued = await showConfirmDialog(
      context,
      title: l10n.notifPushExplainTitle,
      body: l10n.notifPushExplainBody,
      confirmLabel: l10n.notifPushExplainContinue,
    );
    if (!continued || !mounted) {
      return;
    }
    setState(() => _busy = true);
    try {
      final bool on = await ref.read(pushServiceProvider.notifier).turnOn();
      if (mounted) {
        showSnack(
          context,
          on ? l10n.notifPushTurnedOn : l10n.notifPushDeniedSnack,
        );
        if (on) {
          ref.invalidate(pushEndpointsProvider);
        }
      }
    } on PushTokenUnavailableException {
      if (mounted) {
        showSnack(context, l10n.notifPushTokenUnavailable);
      }
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, describeError(l10n, error));
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  Future<void> _turnOff() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _busy = true);
    try {
      await ref.read(pushServiceProvider.notifier).turnOff();
      if (mounted) {
        showSnack(context, l10n.notifPushTurnedOff);
        ref.invalidate(pushEndpointsProvider);
      }
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, describeError(l10n, error));
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  Future<void> _openSettings() async {
    final AppLocalizations l10n = context.l10n;
    final bool opened = await ref
        .read(systemSettingsLauncherProvider)
        .openNotificationSettings();
    if (!opened && mounted) {
      showSnack(context, l10n.notifPushSettingsUnavailable);
    }
  }

  Future<void> _remove(PushEndpointDto endpoint) async {
    final AppLocalizations l10n = context.l10n;
    final String name = _endpointName(l10n, endpoint);
    final bool confirmed = await showConfirmDialog(
      context,
      title: l10n.notifPushRemoveDeviceTitle,
      body: l10n.notifPushRemoveDeviceBody(name),
      confirmLabel: l10n.notifPushRemoveDevice,
      destructive: true,
    );
    if (!confirmed || !mounted) {
      return;
    }
    try {
      await ref.read(pushEndpointsApiProvider).remove(endpoint.id);
      if (mounted) {
        showSnack(context, l10n.notifPushDeviceRemoved);
      }
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, describeError(l10n, error));
      }
    } finally {
      ref.invalidate(pushEndpointsProvider);
    }
  }

  static String _endpointName(AppLocalizations l10n, PushEndpointDto e) {
    final String label = e.deviceLabel?.trim() ?? '';
    if (label.isNotEmpty) {
      return label;
    }
    return e.kind == PushEndpointDtoKind.webpush
        ? l10n.notifPushDeviceKindWebPush
        : l10n.notifPushDeviceKindFcm;
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final PushState state = ref.watch(pushServiceProvider);
    return switch (state) {
      PushUnavailable(:final PushUnavailableReason reason) => Padding(
        padding: const EdgeInsets.fromLTRB(Insets.md, Insets.md, Insets.md, 0),
        child: NoticeBanner(
          title: l10n.notifPushTitle,
          message: reason == PushUnavailableReason.serverNotConfigured
              ? l10n.notifPushServerNotConfigured
              : l10n.notifPushNotConfigured,
        ),
      ),
      PushOff() => SectionCard(
        title: l10n.notifPushCardTitle,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(l10n.notifPushOffBody),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.sm,
              Insets.md,
              Insets.xs,
            ),
            // Not a SubmitButton: the explanation dialog must not look like
            // a submission in progress. Busy only while the phone is asked
            // and the token registered.
            child: FilledButton.icon(
              key: const Key('push.turnOn'),
              onPressed: _busy ? null : () => unawaited(_turnOn()),
              icon: _busy
                  ? const SizedBox.square(
                      dimension: 16,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.notifications_active_outlined),
              label: Text(l10n.notifPushTurnOn),
            ),
          ),
        ],
      ),
      PushDenied() => SectionCard(
        title: l10n.notifPushDeniedTitle,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(l10n.notifPushDeniedBody),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.sm,
              Insets.md,
              Insets.xs,
            ),
            child: Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.xs,
              children: <Widget>[
                FilledButton.tonalIcon(
                  key: const Key('push.openSettings'),
                  onPressed: _openSettings,
                  icon: const Icon(Icons.settings_outlined),
                  label: Text(l10n.notifPushOpenSettings),
                ),
                TextButton(
                  key: const Key('push.recheck'),
                  onPressed: () =>
                      unawaited(ref.read(pushServiceProvider.notifier).sync()),
                  child: Text(l10n.notifPushRecheck),
                ),
              ],
            ),
          ),
        ],
      ),
      PushOn(:final String endpointId) => SectionCard(
        title: l10n.notifPushCardTitle,
        children: <Widget>[
          SwitchListTile(
            key: const Key('push.switch'),
            title: Text(l10n.notifPushOnTitle),
            subtitle: Text(l10n.notifPushOnBody),
            value: true,
            onChanged: _busy ? null : (_) => unawaited(_turnOff()),
          ),
          const Divider(height: 1),
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.sm,
              Insets.md,
              Insets.xs,
            ),
            child: Text(
              l10n.notifPushDevicesTitle,
              style: Theme.of(context).textTheme.titleSmall,
            ),
          ),
          _Devices(currentEndpointId: endpointId, onRemove: _remove),
        ],
      ),
    };
  }
}

class _Devices extends ConsumerWidget {
  const _Devices({required this.currentEndpointId, required this.onRemove});

  final String currentEndpointId;
  final Future<void> Function(PushEndpointDto endpoint) onRemove;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<PushEndpointDto>> endpoints = ref.watch(
      pushEndpointsProvider,
    );
    final String locale = Localizations.localeOf(context).toString();
    return switch (endpoints) {
      AsyncData<List<PushEndpointDto>>(:final List<PushEndpointDto> value) =>
        value.isEmpty
            ? Padding(
                padding: const EdgeInsets.fromLTRB(
                  Insets.md,
                  0,
                  Insets.md,
                  Insets.sm,
                ),
                child: Text(
                  l10n.notifPushDevicesEmpty,
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              )
            : Column(
                children: <Widget>[
                  for (final PushEndpointDto e in value)
                    _deviceTile(context, l10n, locale, e),
                ],
              ),
      AsyncError<List<PushEndpointDto>>(:final Object error) => ListTile(
        title: Text(describeError(l10n, error)),
        trailing: TextButton(
          onPressed: () => ref.invalidate(pushEndpointsProvider),
          child: Text(l10n.actionRetry),
        ),
      ),
      _ => const LoadingStateView(),
    };
  }

  Widget _deviceTile(
    BuildContext context,
    AppLocalizations l10n,
    String locale,
    PushEndpointDto e,
  ) {
    final bool thisDevice = e.id == currentEndpointId || e.currentSession;
    final String name = _PushCardState._endpointName(l10n, e);
    final String detail = e.disabledAt != null
        ? l10n.notifPushDeviceStopped
        : thisDevice
        ? l10n.notifPushThisDevice
        : l10n.notifPushDeviceAdded(
            formatDateTime(e.createdAt, locale: locale),
          );
    return ListTile(
      leading: Icon(
        e.kind == PushEndpointDtoKind.webpush
            ? Icons.laptop_outlined
            : Icons.smartphone_outlined,
      ),
      title: Text(name),
      subtitle: Text(detail),
      trailing: thisDevice
          ? null
          : IconButton(
              key: Key('push.remove.${e.id}'),
              tooltip: l10n.notifPushRemoveDevice,
              icon: const Icon(Icons.delete_outline),
              onPressed: () => unawaited(onRemove(e)),
            ),
    );
  }
}
