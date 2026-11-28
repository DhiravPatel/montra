import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/investments/application/investments_providers.dart';
import 'package:montra_mobile/features/investments/domain/investments_display.dart';
import 'package:montra_mobile/features/investments/presentation/investments_widgets.dart';

/// Net-worth timeline (WAVE3 §3.2): per currency, never added together;
/// every date's total equals its listed parts; the no-double-counting rule
/// is shown; Lend & Borrow and claims are labelled as recorded.
class NetWorthScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const NetWorthScreen({super.key});

  @override
  ConsumerState<NetWorthScreen> createState() => _NetWorthScreenState();
}

/// The ranges offered, in days.
const List<int> _ranges = <int>[30, 90, 180, 365, 730];

class _NetWorthScreenState extends ConsumerState<NetWorthScreen> {
  String _date = '';
  int _days = 90;
  String _display = '';

  NetWorthQuery get _query => (days: _days, display: _display);

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<NetWorthTimeline> timeline = ref.watch(
      netWorthProvider(_query),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.invNetWorthTitle)),
      body: AsyncValueView<NetWorthTimeline>(
        value: timeline,
        onRetry: () => ref.invalidate(netWorthProvider(_query)),
        data: (NetWorthTimeline t) => _body(context, t),
      ),
    );
  }

  Widget _body(BuildContext context, NetWorthTimeline t) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final Set<String> currencies = <String>{
      for (final NetWorthPoint p in t.points)
        for (final NetWorthParts part in p.currencies) part.currency,
    };
    final ThemeData theme = Theme.of(context);
    final TextStyle? note = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    return ScrollableContent(
      children: <Widget>[
        SectionCard(
          title: l10n.invNoDoubleCountingTitle,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.fromLTRB(
                Insets.md,
                0,
                Insets.md,
                Insets.sm,
              ),
              child: Text(l10n.invNoDoubleCountingRule, style: note),
            ),
          ],
        ),
        Padding(
          padding: const EdgeInsets.only(top: Insets.md),
          child: DropdownButtonFormField<int>(
            initialValue: _days,
            decoration: InputDecoration(labelText: l10n.invRange),
            items: <DropdownMenuItem<int>>[
              for (final int d in _ranges)
                DropdownMenuItem<int>(value: d, child: Text(l10n.invDays(d))),
            ],
            onChanged: (int? d) => setState(() {
              _days = d ?? _days;
              _date = '';
            }),
          ),
        ),
        DisplayCurrencyTile(
          display: _display,
          onChanged: (String code) => setState(() => _display = code),
        ),
        if (t.current.currencies.isEmpty)
          MessageStateView(
            icon: Icons.show_chart,
            title: l10n.invNetWorthEmpty,
          ),
        if (t.current.converted != null)
          ConvertedView(converted: t.current.converted!),
        for (final String cur in currencies.toList()..sort()) ...<Widget>[
          const SizedBox(height: Insets.md),
          SectionCard(
            title: l10n.invInCurrency(cur),
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: ValueLine(
                  label: chartSummary(l10n, <String>[
                    for (final NetWorthPoint p in t.points)
                      for (final NetWorthParts part in p.currencies)
                        if (part.currency == cur) p.date,
                  ], locale: locale),
                  points: <int>[
                    for (final NetWorthPoint p in t.points)
                      for (final NetWorthParts part in p.currencies)
                        if (part.currency == cur) part.total.amountMinor,
                  ],
                ),
              ),
              for (final NetWorthPoint p in t.points.reversed)
                for (final NetWorthParts part in p.currencies)
                  if (part.currency == cur)
                    ListTile(
                      title: Text(
                        p.live
                            ? l10n.invToday
                            : LocalDates.display(p.date, locale: locale),
                      ),
                      trailing: ConstrainedBox(
                        constraints: BoxConstraints(
                          maxWidth: MediaQuery.sizeOf(context).width * 0.4,
                        ),
                        child: MoneyText(
                          part.total,
                          style: theme.textTheme.titleMedium,
                          textAlign: TextAlign.end,
                        ),
                      ),
                      selected: (p.live ? '' : p.date) == _date,
                      onTap: () => setState(() => _date = p.live ? '' : p.date),
                    ),
            ],
          ),
        ],
        const SizedBox(height: Insets.md),
        _Breakdown(query: (date: _date, display: _display)),
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Text(l10n.invRecordedNote, style: note),
        ),
      ],
    );
  }
}

class _Breakdown extends ConsumerWidget {
  const _Breakdown({required this.query});

  final NetWorthDateQuery query;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final AsyncValue<NetWorthBreakdown> b = ref.watch(
      netWorthBreakdownProvider(query),
    );
    return AsyncValueView<NetWorthBreakdown>(
      value: b,
      onRetry: () => ref.invalidate(netWorthBreakdownProvider(query)),
      data: (NetWorthBreakdown d) => SectionCard(
        title: l10n.invBreakdownOn(LocalDates.display(d.date, locale: locale)),
        children: <Widget>[
          for (final NetWorthParts p in d.currencies) ...<Widget>[
            Padding(
              padding: const EdgeInsets.fromLTRB(
                Insets.md,
                Insets.sm,
                Insets.md,
                0,
              ),
              child: SectionHeading(p.currency),
            ),
            DetailRow(
              label: l10n.invNwAssets,
              child: MoneyText(p.accountsAssets),
            ),
            DetailRow(
              label: l10n.invNwLiabilities,
              child: MoneyText(p.accountsLiabilities),
            ),
            DetailRow(label: l10n.invNwHoldings, child: MoneyText(p.holdings)),
            DetailRow(
              label: l10n.invNwOwedToMe,
              child: MoneyText(p.recordedOwedToMe),
            ),
            DetailRow(label: l10n.invNwIOwe, child: MoneyText(p.recordedIOwe)),
            DetailRow(
              label: l10n.invNwClaims,
              child: MoneyText(p.claimsReceivable),
            ),
            DetailRow(
              label: l10n.invNwTotal,
              child: MoneyText(
                p.total,
                style: Theme.of(context).textTheme.titleMedium,
              ),
            ),
          ],
          for (final NetWorthHolding h in d.holdings)
            DetailRow(
              label:
                  '${h.label} · ${holdingTypeLabel(l10n, h.holdingType.json)}'
                  '${h.countedInAccount ? ' · ${l10n.invCountedInAccount}' : ''}',
              child: MoneyText(h.value),
            ),
          if (d.converted != null) ConvertedView(converted: d.converted!),
        ],
      ),
    );
  }
}
