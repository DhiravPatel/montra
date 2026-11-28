import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/claims/application/claims_providers.dart';
import 'package:montra_mobile/features/claims/data/claims_api.dart';
import 'package:montra_mobile/features/claims/domain/claims_display.dart';
import 'package:montra_mobile/features/claims/presentation/claims_widgets.dart';

/// Claims by tab (open, submitted, paid, cancelled), what employers owe,
/// and the settings (net-of-reimbursements view, waiting reminder).
class ClaimsScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const ClaimsScreen({super.key});

  @override
  ConsumerState<ClaimsScreen> createState() => _ClaimsScreenState();
}

class _ClaimsScreenState extends ConsumerState<ClaimsScreen> {
  ClaimsView _view = ClaimsView.open;

  Future<void> _setting({bool? net, bool? reminders}) async {
    final ClaimSettingsDto? s = ref.read(claimSettingsProvider).value;
    if (s == null) {
      return;
    }
    try {
      await ref
          .read(claimsApiProvider)
          .updateSettings(
            ClaimSettingsPatch(
              version: s.version,
              netOfReimbursements: net,
              remindersEnabled: reminders,
            ),
          );
      ref.financeChanged();
    } on Object catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(claimsError(context.l10n, e))));
      }
      ref.invalidate(claimSettingsProvider);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<ClaimSummaryDto>> list = ref.watch(
      claimsListProvider(_view.json),
    );
    final AsyncValue<ClaimSettingsDto> settingsValue = ref.watch(
      claimSettingsProvider,
    );
    final ClaimSettingsDto? settings = settingsValue.value;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.claimsTitle)),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () => context.push(AppRoutes.claimsNew),
        icon: const Icon(Icons.add),
        label: Text(l10n.claimsNew),
      ),
      body: ListView(
        padding: const EdgeInsets.only(bottom: 96),
        children: <Widget>[
          const Padding(
            padding: EdgeInsets.fromLTRB(Insets.md, Insets.sm, Insets.md, 0),
            child: OwedByEmployersCard(),
          ),
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: SegmentedButton<ClaimsView>(
                segments: <ButtonSegment<ClaimsView>>[
                  for (final ClaimsView v in ClaimsView.values)
                    ButtonSegment<ClaimsView>(
                      value: v,
                      label: Text(v.label(l10n)),
                    ),
                ],
                selected: <ClaimsView>{_view},
                onSelectionChanged: (Set<ClaimsView> s) =>
                    setState(() => _view = s.first),
              ),
            ),
          ),
          AsyncValueView<List<ClaimSummaryDto>>(
            value: list,
            onRetry: () => ref.invalidate(claimsListProvider(_view.json)),
            isEmpty: (List<ClaimSummaryDto> l) => l.isEmpty,
            empty: MessageStateView(
              icon: Icons.receipt_long_outlined,
              title: _view == ClaimsView.open
                  ? l10n.claimsEmptyOpen
                  : l10n.claimsEmptyOther,
            ),
            data: (List<ClaimSummaryDto> claims) => Column(
              children: <Widget>[
                for (final ClaimSummaryDto c in claims)
                  ListTile(
                    title: Text(c.title),
                    subtitle: Text(
                      <String>[
                        c.payerName,
                        claimStatusLabel(l10n, c.status.json),
                        l10n.claimsItemsCount(c.itemCount),
                        if (c.waitingDays != null)
                          l10n.claimsWaitingDays(c.waitingDays!),
                      ].join(' · '),
                    ),
                    trailing: ConstrainedBox(
                      constraints: BoxConstraints(
                        maxWidth: MediaQuery.sizeOf(context).width * 0.4,
                      ),
                      child: MoneyText(
                        c.totals.claimed,
                        style: Theme.of(context).textTheme.titleMedium,
                        textAlign: TextAlign.end,
                      ),
                    ),
                    onTap: () => context.push(AppRoutes.claim(c.id)),
                  ),
              ],
            ),
          ),
          if (settings != null) ...<Widget>[
            SwitchListTile(
              title: Text(l10n.claimsSettingsNet),
              subtitle: Text(l10n.claimsSettingsNetHelp),
              value: settings.netOfReimbursements,
              onChanged: settingsValue.isLoading
                  ? null
                  : (bool v) => _setting(net: v),
            ),
            SwitchListTile(
              title: Text(l10n.claimsSettingsReminders),
              value: settings.remindersEnabled,
              onChanged: settingsValue.isLoading
                  ? null
                  : (bool v) => _setting(reminders: v),
            ),
          ] else if (settingsValue.hasError && !settingsValue.isLoading)
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Semantics(
                liveRegion: true,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(l10n.claimsSettingsError),
                    Text(describeError(l10n, settingsValue.error!)),
                    TextButton(
                      onPressed: () => ref.invalidate(claimSettingsProvider),
                      child: Text(l10n.actionRetry),
                    ),
                  ],
                ),
              ),
            )
          else
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Semantics(
                label: l10n.loadingLabel,
                child: const LinearProgressIndicator(),
              ),
            ),
        ],
      ),
    );
  }
}
