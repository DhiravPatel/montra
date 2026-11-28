import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/budgets/presentation/budget_alert_actions.dart';
import 'package:montra_mobile/features/gift_register/application/gift_register_providers.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_widgets.dart';

/// Gifting seasons ("Wedding season Nov–Feb"): a date range with a budget
/// per currency; planned and given gifts in the range count against it,
/// with alerts at 80 % and 100 %.
class GiftSeasonsScreen extends ConsumerWidget {
  /// Creates the screen.
  const GiftSeasonsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.giftSeasonsTitle)),
      floatingActionButton: FloatingActionButton.extended(
        heroTag: null,
        onPressed: () => showGiftSeasonForm(context),
        icon: const Icon(Icons.add),
        label: Text(l10n.giftSeasonAdd),
      ),
      body: GiftValueView<List<GiftSeason>>(
        value: ref.watch(giftSeasonsProvider),
        onRetry: () => ref.invalidate(giftSeasonsProvider),
        data: (List<GiftSeason> list) => list.isEmpty
            ? MessageStateView(
                icon: Icons.date_range_outlined,
                title: l10n.giftSeasonsEmpty,
                body: l10n.giftSeasonsEmptyBody,
                action: FilledButton.icon(
                  onPressed: () => showGiftSeasonForm(context),
                  icon: const Icon(Icons.add),
                  label: Text(l10n.giftSeasonAdd),
                ),
              )
            : ListView(
                padding: const EdgeInsets.fromLTRB(
                  Insets.md,
                  Insets.sm,
                  Insets.md,
                  96,
                ),
                children: <Widget>[
                  for (final GiftSeason s in list)
                    Card(
                      margin: const EdgeInsets.symmetric(vertical: Insets.xs),
                      child: GiftSeasonProgress(
                        season: s,
                        onTap: () => context.push(AppRoutes.giftSeason(s.id)),
                      ),
                    ),
                ],
              ),
      ),
    );
  }
}

/// One season: usage per currency, the alerts raised (budget alerts: each
/// shows whether it is active, snoozed or dismissed, with the same snooze
/// and dismiss as on Budget alerts) and edit / delete.
class GiftSeasonScreen extends ConsumerWidget {
  /// Creates the screen for [seasonId].
  const GiftSeasonScreen({required this.seasonId, super.key});

  /// The season.
  final String seasonId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<GiftSeason> value = ref.watch(
      giftSeasonProvider(seasonId),
    );
    final GiftSeason? season = value.value;
    return Scaffold(
      appBar: AppBar(
        title: Text(season?.name ?? l10n.giftSeasonTitle),
        actions: <Widget>[
          if (season != null) ...<Widget>[
            IconButton(
              tooltip: l10n.actionEdit,
              icon: const Icon(Icons.edit_outlined),
              onPressed: () => showGiftSeasonForm(context, existing: season),
            ),
            IconButton(
              tooltip: l10n.actionDelete,
              icon: const Icon(Icons.delete_outline),
              onPressed: () async {
                final bool ok = await showConfirmDialog(
                  context,
                  title: l10n.giftSeasonDeleteTitle,
                  body: l10n.giftSeasonDeleteBody,
                  confirmLabel: l10n.actionDelete,
                  destructive: true,
                );
                if (!ok || !context.mounted) {
                  return;
                }
                try {
                  await ref
                      .read(giftActionsProvider)
                      .deleteSeason(season.id, season.version);
                  if (context.mounted) {
                    context.pop();
                  }
                } on Object catch (error) {
                  if (context.mounted) {
                    showSnack(context, giftError(l10n, error));
                  }
                }
              },
            ),
          ],
        ],
      ),
      body: GiftValueView<GiftSeason>(
        value: value,
        onRetry: () => ref.invalidate(giftSeasonProvider(seasonId)),
        data: (GiftSeason s) {
          final String locale = giftLocale(context);
          return ListView(
            padding: const EdgeInsets.all(Insets.md),
            children: <Widget>[
              Card(child: GiftSeasonProgress(season: s)),
              const SizedBox(height: Insets.md),
              SectionCard(
                title: l10n.giftSeasonAlertsTitle,
                children: <Widget>[
                  if (s.alerts.isEmpty)
                    Padding(
                      padding: const EdgeInsets.all(Insets.md),
                      child: Text(
                        l10n.giftSeasonNoAlerts,
                        style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                          color: Theme.of(context).colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ),
                  for (final GiftSeasonAlert a in s.alerts)
                    _SeasonAlertRow(season: s, alert: a, locale: locale),
                ],
              ),
              const SizedBox(height: Insets.sm),
              Text(
                l10n.giftSeasonExplain,
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ],
          );
        },
      ),
    );
  }
}

/// One season alert: the level reached in a currency, when, and whether it
/// is active, snoozed or dismissed, with snooze, dismiss and show again
/// (`PATCH /budget-alerts/{id}`: season alerts are budget alerts).
class _SeasonAlertRow extends ConsumerStatefulWidget {
  const _SeasonAlertRow({
    required this.season,
    required this.alert,
    required this.locale,
  });

  final GiftSeason season;
  final GiftSeasonAlert alert;
  final String locale;

  @override
  ConsumerState<_SeasonAlertRow> createState() => _SeasonAlertRowState();
}

class _SeasonAlertRowState extends ConsumerState<_SeasonAlertRow> {
  bool _busy = false;

  /// The season alert as the budget alert it is.
  AlertDto get _asBudgetAlert => AlertDto(
    id: widget.alert.id,
    budgetName: widget.season.name,
    kind: AlertDtoKind.threshold,
    threshold: widget.alert.threshold,
    periodStart: widget.season.startsOn,
    source: AlertDtoSource.giftSeason,
    giftSeasonId: widget.season.id,
    currency: widget.alert.currency,
    status: AlertDtoStatus.fromJson(widget.alert.status.json),
    snoozedUntil: widget.alert.snoozedUntil,
    triggeredAt: widget.alert.reachedAt,
  );

  Future<void> _change(BudgetAlertsUpdateRequestStatus status) async {
    if (_busy) {
      return;
    }
    final GiftRevision revision = ref.read(giftRevisionProvider.notifier);
    try {
      if (await changeBudgetAlert(
        context,
        ref,
        _asBudgetAlert,
        status,
        onSending: () => setState(() => _busy = true),
      )) {
        // The season (and its alerts) are read again.
        revision.bumpIfAlive();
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
    final ThemeData theme = Theme.of(context);
    final GiftSeasonAlert a = widget.alert;
    final String level = a.threshold >= 100
        ? l10n.giftSeasonAlert100
        : l10n.giftSeasonPercent(a.threshold);
    final bool active =
        a.status == GiftSeasonAlertStatus.active ||
        a.status == GiftSeasonAlertStatus.unrecognized;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: Insets.md),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          MergeSemantics(
            child: Padding(
              padding: const EdgeInsets.only(top: Insets.sm),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    l10n.giftSeasonAlertIn(level, a.currency),
                    style: theme.textTheme.titleSmall,
                  ),
                  Text(
                    <String>[
                      l10n.giftSeasonAlertReached(
                        LocalDates.displayDay(
                          a.reachedAt.toLocal(),
                          locale: widget.locale,
                        ),
                      ),
                      giftSeasonAlertStatusText(l10n, a, widget.locale),
                    ].join(' · '),
                    style: theme.textTheme.bodySmall,
                  ),
                ],
              ),
            ),
          ),
          Wrap(
            alignment: WrapAlignment.end,
            spacing: Insets.xs,
            children: <Widget>[
              if (active)
                TextButton(
                  onPressed: _busy
                      ? null
                      : () => _change(BudgetAlertsUpdateRequestStatus.snoozed),
                  child: Text(l10n.budgetAlertSnooze),
                )
              else
                TextButton(
                  onPressed: _busy
                      ? null
                      : () => _change(BudgetAlertsUpdateRequestStatus.active),
                  child: Text(l10n.budgetAlertReactivate),
                ),
              if (a.status != GiftSeasonAlertStatus.dismissed)
                TextButton(
                  onPressed: _busy
                      ? null
                      : () =>
                            _change(BudgetAlertsUpdateRequestStatus.dismissed),
                  child: Text(l10n.budgetAlertDismiss),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

/// Opens the season form (new, or an edit of [existing]).
Future<void> showGiftSeasonForm(BuildContext context, {GiftSeason? existing}) =>
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (BuildContext context) => _SeasonForm(existing: existing),
    );

class _Budget {
  _Budget(this.currency, String amount)
    : amount = TextEditingController(text: amount);

  String currency;
  final TextEditingController amount;
}

class _SeasonForm extends ConsumerStatefulWidget {
  const _SeasonForm({this.existing});

  final GiftSeason? existing;

  @override
  ConsumerState<_SeasonForm> createState() => _SeasonFormState();
}

class _SeasonFormState extends ConsumerState<_SeasonForm> {
  late final GiftSeason? _e = widget.existing;
  late final TextEditingController _name = TextEditingController(
    text: _e?.name,
  );
  late String? _start = _e?.startsOn;
  late String? _end = _e?.endsOn;
  late final List<_Budget> _budgets = <_Budget>[
    for (final Money b in _e?.budgets ?? <Money>[])
      _Budget(b.currency, b.amount),
  ];
  late final String _key = ref.read(giftActionsProvider).newKey();
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    if (_budgets.isEmpty) {
      _budgets.add(
        _Budget(
          ref.read(giftSettingsProvider).value?.defaultCurrency ?? 'INR',
          '',
        ),
      );
    }
  }

  @override
  void dispose() {
    _name.dispose();
    for (final _Budget b in _budgets) {
      b.amount.dispose();
    }
    super.dispose();
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final String? start = _start;
    final String? end = _end;
    if (_name.text.trim().isEmpty || start == null || end == null) {
      setState(() => _error = l10n.giftSeasonRequired);
      return;
    }
    final List<GiftSeasonBudgetInput> budgets = <GiftSeasonBudgetInput>[];
    for (final _Budget b in _budgets) {
      if (b.amount.text.trim().isEmpty) {
        continue;
      }
      final String? v = readAmount(
        context,
        ref,
        b.amount.text,
        currency: b.currency,
      ).value;
      if (v == null) {
        setState(() => _error = l10n.amountInvalid);
        return;
      }
      budgets.add(GiftSeasonBudgetInput(currency: b.currency, amount: v));
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final GiftActions a = ref.read(giftActionsProvider);
      final GiftSeason? e = _e;
      if (e == null) {
        await a.createSeason(
          GiftSeasonInput(
            registerId: ref.read(giftRegisterSelectionProvider),
            name: _name.text.trim(),
            startsOn: start,
            endsOn: end,
            budgets: budgets,
          ),
          _key,
        );
      } else {
        await a.updateSeason(
          e.id,
          GiftSeasonPatch(
            version: e.version,
            name: _name.text.trim(),
            startsOn: start,
            endsOn: end,
            budgets: budgets,
          ),
        );
      }
      if (mounted) {
        Navigator.of(context).pop();
      }
    } on Object catch (error) {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = giftError(l10n, error);
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Padding(
      padding: EdgeInsets.only(
        left: Insets.md,
        right: Insets.md,
        bottom: MediaQuery.viewInsetsOf(context).bottom + Insets.md,
      ),
      child: SingleChildScrollView(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Semantics(
              header: true,
              child: Text(
                _e == null ? l10n.giftSeasonAdd : l10n.giftSeasonEdit,
                style: Theme.of(context).textTheme.titleLarge,
              ),
            ),
            const SizedBox(height: Insets.md),
            TextField(
              controller: _name,
              maxLength: 80,
              decoration: InputDecoration(
                labelText: l10n.giftSeasonName,
                hintText: l10n.giftSeasonNameHint,
              ),
            ),
            DateSelectorField(
              label: l10n.giftSeasonStart,
              value: _start,
              firstDate: DateTime(2000),
              lastDate: DateTime(LocalDates.today().year + 5),
              onChanged: (String? v) => setState(() => _start = v),
            ),
            const SizedBox(height: Insets.sm),
            DateSelectorField(
              label: l10n.giftSeasonEnd,
              value: _end,
              firstDate: DateTime(2000),
              lastDate: DateTime(LocalDates.today().year + 7),
              onChanged: (String? v) => setState(() => _end = v),
            ),
            const SizedBox(height: Insets.sm),
            Text(l10n.giftSeasonBudgets),
            for (final _Budget b in _budgets)
              Row(
                children: <Widget>[
                  Expanded(
                    child: AmountField(
                      controller: b.amount,
                      label: l10n.giftSeasonBudget,
                      currency: b.currency,
                      isRequired: false,
                    ),
                  ),
                  TextButton(
                    onPressed: () async {
                      final String? c = await showCurrencyPicker(
                        context,
                        selected: b.currency,
                      );
                      if (c != null && mounted) {
                        setState(() => b.currency = c);
                      }
                    },
                    child: Text(b.currency, semanticsLabel: l10n.giftCurrency),
                  ),
                ],
              ),
            TextButton.icon(
              onPressed: _budgets.length >= 10
                  ? null
                  : () => setState(
                      () => _budgets.add(_Budget(_budgets.last.currency, '')),
                    ),
              icon: const Icon(Icons.add),
              label: Text(l10n.giftSeasonAddCurrency),
            ),
            if (_error != null)
              Padding(
                padding: const EdgeInsets.only(bottom: Insets.sm),
                child: Text(
                  _error!,
                  style: TextStyle(color: Theme.of(context).colorScheme.error),
                ),
              ),
            FilledButton(
              onPressed: _busy ? null : _save,
              child: Text(l10n.actionSave),
            ),
          ],
        ),
      ),
    );
  }
}
