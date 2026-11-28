import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/amount_input.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/forecast/application/forecast_providers.dart';
import 'package:montra_mobile/features/forecast/data/forecast_api.dart';
import 'package:montra_mobile/features/forecast/domain/forecast_display.dart';

/// Forecast settings (WAVE4 §1): horizon, pending transactions, and per
/// account whether it is a spending account, its buffer and whether items
/// that name no account use it (cards and loans are shown, disabled, with
/// the reason), plus the two optional alerts (off by default) with the
/// exact text they send.
class ForecastSettingsScreen extends ConsumerWidget {
  /// Creates the screen.
  const ForecastSettingsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.forecastSettingsTitle)),
      body: AsyncValueView<CashForecastSettings>(
        value: ref.watch(forecastSettingsProvider),
        onRetry: () => ref.invalidate(forecastSettingsProvider),
        data: (CashForecastSettings s) =>
            _SettingsForm(key: ValueKey<int>(s.version), settings: s),
      ),
    );
  }
}

class _AccountState {
  _AccountState(CashForecastAccountSetting a)
    : spending = a.spending,
      def = a.defaultForUnassigned,
      buffer = TextEditingController(
        text: a.buffer.amountMinor == 0 ? '' : a.buffer.amount,
      );

  bool spending;
  bool def;
  final TextEditingController buffer;
}

class _SettingsForm extends ConsumerStatefulWidget {
  const _SettingsForm({required this.settings, super.key});

  final CashForecastSettings settings;

  @override
  ConsumerState<_SettingsForm> createState() => _SettingsFormState();
}

class _SettingsFormState extends ConsumerState<_SettingsForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late int _horizon = widget.settings.horizonDays;
  late bool _pending = widget.settings.includePending;
  late bool _alertLow = widget.settings.alertLowBalance;
  late bool _alertPlanned = widget.settings.alertPlannedOverdue;
  late final Map<String, _AccountState> _accounts = <String, _AccountState>{
    for (final CashForecastAccountSetting a in widget.settings.accounts)
      a.accountId: _AccountState(a),
  };
  String? _error;

  @override
  void dispose() {
    for (final _AccountState a in _accounts.values) {
      a.buffer.dispose();
    }
    super.dispose();
  }

  /// One default account per currency: choosing one clears the others.
  void _setDefault(CashForecastAccountSetting a, bool value) {
    setState(() {
      if (value) {
        for (final CashForecastAccountSetting o in widget.settings.accounts) {
          if (o.currency == a.currency) {
            _accounts[o.accountId]!.def = false;
          }
        }
      }
      _accounts[a.accountId]!.def = value;
    });
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _error = null);
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final List<CashForecastAccountSettingInput> rows =
        <CashForecastAccountSettingInput>[];
    for (final CashForecastAccountSetting a in widget.settings.accounts) {
      if (a.isLiability) {
        continue;
      }
      final _AccountState st = _accounts[a.accountId]!;
      String? buffer;
      if (st.buffer.text.trim().isNotEmpty) {
        final AmountParseResult r = readAmount(
          context,
          ref,
          st.buffer.text,
          currency: a.currency,
          allowZero: true,
        );
        if (!r.isValid) {
          return;
        }
        buffer = r.value;
      }
      rows.add(
        CashForecastAccountSettingInput(
          accountId: a.accountId,
          spending: st.spending,
          buffer: buffer,
          defaultForUnassigned: st.def,
        ),
      );
    }
    try {
      await ref
          .read(forecastApiProvider)
          .saveSettings(
            CashForecastSettingsInput(
              horizonDays: _horizon,
              includePending: _pending,
              alertLowBalance: _alertLow,
              alertPlannedOverdue: _alertPlanned,
              accounts: rows,
              version: widget.settings.version,
            ),
          );
      ref.read(forecastRevisionProvider.notifier).bump();
      if (mounted) {
        ScaffoldMessenger.of(context)
            .showSnackBar(SnackBar(content: Text(l10n.forecastSettingsSaved)));
      }
    } on Object catch (error) {
      if (!mounted) {
        return;
      }
      if (isStaleForecastError(error)) {
        ref.read(forecastRevisionProvider.notifier).bump();
      }
      setState(() => _error = forecastErrorText(l10n, error));
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final String? error = _error;
    const Widget gap = SizedBox(height: Insets.md);
    return Form(
      key: _form,
      child: ScrollableContent(
        children: <Widget>[
          if (error != null) ...<Widget>[
            NoticeBanner(tone: NoticeTone.error, message: error),
            gap,
          ],
          SectionCard(
            title: l10n.forecastHorizonLabel,
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: SegmentedButton<int>(
                  showSelectedIcon: false,
                  segments: <ButtonSegment<int>>[
                    for (final int d in const <int>[30, 60, 90])
                      ButtonSegment<int>(
                        value: d,
                        label: Text(l10n.forecastDays(d)),
                      ),
                  ],
                  selected: <int>{_horizon},
                  onSelectionChanged: (Set<int> s) =>
                      setState(() => _horizon = s.first),
                ),
              ),
              SwitchListTile(
                title: Text(l10n.forecastIncludePending),
                subtitle: Text(l10n.forecastIncludePendingHelp),
                value: _pending,
                onChanged: (bool v) => setState(() => _pending = v),
              ),
            ],
          ),
          gap,
          SectionCard(
            title: l10n.forecastSettingsAccounts,
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Text(
                  widget.settings.spendingSource ==
                          CashForecastSettingsSpendingSource.defaultValue
                      ? l10n.forecastSettingsDefaultSpending
                      : l10n.forecastSettingsAccountsHelp,
                  style: muted,
                ),
              ),
              if (widget.settings.accounts.isEmpty)
                Padding(
                  padding: const EdgeInsets.all(Insets.md),
                  child: Text(l10n.forecastSettingsNoAccounts),
                ),
              for (final CashForecastAccountSetting a
                  in widget.settings.accounts) ...<Widget>[
                const Divider(),
                _AccountSettings(
                  account: a,
                  state: _accounts[a.accountId]!,
                  onSpending: (bool v) =>
                      setState(() => _accounts[a.accountId]!.spending = v),
                  onDefault: (bool v) => _setDefault(a, v),
                ),
              ],
            ],
          ),
          gap,
          SectionCard(
            title: l10n.forecastAlertsTitle,
            children: <Widget>[
              SwitchListTile(
                title: Text(l10n.forecastAlertLowTitle),
                subtitle: Text(l10n.forecastAlertLowBody),
                isThreeLine: true,
                value: _alertLow,
                onChanged: (bool v) => setState(() => _alertLow = v),
              ),
              SwitchListTile(
                title: Text(l10n.forecastAlertPlannedTitle),
                subtitle: Text(l10n.forecastAlertPlannedBody),
                isThreeLine: true,
                value: _alertPlanned,
                onChanged: (bool v) => setState(() => _alertPlanned = v),
              ),
            ],
          ),
          gap,
          SubmitButton(label: l10n.actionSave, onPressed: _save),
          gap,
        ],
      ),
    );
  }
}

class _AccountSettings extends StatelessWidget {
  const _AccountSettings({
    required this.account,
    required this.state,
    required this.onSpending,
    required this.onDefault,
  });

  final CashForecastAccountSetting account;
  final _AccountState state;
  final ValueChanged<bool> onSpending;
  final ValueChanged<bool> onDefault;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final CashForecastAccountSetting a = account;
    final bool liability = a.isLiability;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Semantics(
            header: true,
            child: Text(
              '${a.name} · ${a.currency}',
              style: theme.textTheme.titleSmall,
            ),
          ),
        ),
        if (liability)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(
              l10n.forecastLiabilityDisabled,
              style: theme.textTheme.bodyMedium?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        SwitchListTile(
          title: Text(l10n.forecastSpendingAccount),
          subtitle: Text(l10n.forecastSpendingAccountHelp),
          value: !liability && state.spending,
          onChanged: liability ? null : onSpending,
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: AmountField(
            controller: state.buffer,
            label: l10n.forecastBufferField(a.name),
            currency: a.currency,
            isRequired: false,
            allowZero: true,
            enabled: !liability,
            helperText: l10n.forecastBufferHelp,
          ),
        ),
        SwitchListTile(
          title: Text(l10n.forecastDefaultAccount),
          subtitle: Text(l10n.forecastDefaultAccountHelp(a.currency)),
          value: !liability && state.def,
          onChanged: liability ? null : onDefault,
        ),
      ],
    );
  }
}
