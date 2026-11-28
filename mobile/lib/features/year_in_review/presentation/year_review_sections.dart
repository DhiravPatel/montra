import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/year_in_review/domain/year_in_review_display.dart';

/// The locales a recap is drawn in: [dates] (the app language, for month
/// and day names) and [numbers] (the account's number format, for money).
typedef YearReviewLocales = ({String dates, String numbers});

/// Opens the "How we counted" sheet for [figure]: the rule in the app
/// language (the server's English rule for a figure this app does not
/// know) and the screen whose figure it equals.
Future<void> showHowWeCounted(
  BuildContext context,
  YearReviewRecap recap,
  YearReviewExplanationFigure figure,
) {
  final AppLocalizations l10n = context.l10n;
  final YearReviewExplanation? e = yearReviewExplanation(recap, figure);
  final String name = yearReviewFigureName(l10n, figure);
  final String rule = yearReviewFigureRule(l10n, figure, e?.rule ?? '');
  return showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    showDragHandle: true,
    builder: (BuildContext context) {
      final ThemeData theme = Theme.of(context);
      return SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(
            Insets.md,
            0,
            Insets.md,
            Insets.lg,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              Semantics(
                header: true,
                child: Text(
                  l10n.yirHowWeCountedFor(name),
                  style: theme.textTheme.titleLarge,
                ),
              ),
              const SizedBox(height: Insets.sm),
              Text(rule),
              if (e != null && e.source.isNotEmpty) ...<Widget>[
                const SizedBox(height: Insets.sm),
                Text(
                  l10n.yirSource(e.source),
                  style: theme.textTheme.bodySmall,
                ),
              ],
              const SizedBox(height: Insets.md),
              Align(
                alignment: AlignmentDirectional.centerEnd,
                child: TextButton(
                  onPressed: () => Navigator.of(context).pop(),
                  child: Text(l10n.actionClose),
                ),
              ),
            ],
          ),
        ),
      );
    },
  );
}

/// The "How we counted" button of one figure; its label names the figure
/// for screen readers.
class HowWeCountedButton extends StatelessWidget {
  /// Creates the button.
  const HowWeCountedButton({
    required this.recap,
    required this.figure,
    super.key,
  });

  /// The recap the figure belongs to.
  final YearReviewRecap recap;

  /// The figure explained.
  final YearReviewExplanationFigure figure;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return IconButton(
      icon: const Icon(Icons.info_outline),
      tooltip: l10n.yirHowWeCountedFor(yearReviewFigureName(l10n, figure)),
      onPressed: () => showHowWeCounted(context, recap, figure),
    );
  }
}

/// One figure: its text lines and its "How we counted" button. Text
/// wraps, so it fits at 200 % text.
class YearReviewFigure extends StatelessWidget {
  /// Creates the figure.
  const YearReviewFigure({
    required this.recap,
    required this.figure,
    required this.lines,
    super.key,
  });

  /// The recap.
  final YearReviewRecap recap;

  /// The figure explained by the button.
  final YearReviewExplanationFigure figure;

  /// The main line first, then details.
  final List<String> lines;

  @override
  Widget build(BuildContext context) {
    final ThemeData theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: Insets.xs),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Expanded(
            child: Padding(
              padding: const EdgeInsets.only(top: Insets.sm),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  for (int i = 0; i < lines.length; i++)
                    Text(
                      lines[i],
                      style: i == 0
                          ? theme.textTheme.titleMedium
                          : theme.textTheme.bodyMedium?.copyWith(
                              color: theme.colorScheme.onSurfaceVariant,
                            ),
                    ),
                ],
              ),
            ),
          ),
          HowWeCountedButton(recap: recap, figure: figure),
        ],
      ),
    );
  }
}

/// A small heading inside a section (a currency).
class _SubHeading extends StatelessWidget {
  const _SubHeading(this.text);

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: Insets.sm),
    child: Text(text, style: Theme.of(context).textTheme.labelLarge),
  );
}

/// The heading of a section (a header for screen readers).
class YearReviewSectionHeading extends StatelessWidget {
  /// Creates the heading.
  const YearReviewSectionHeading(
    this.text, {
    this.large = false,
    this.focusNode,
    super.key,
  });

  /// The text.
  final String text;

  /// The story's larger style.
  final bool large;

  /// Lets the story move focus here when its screen is shown (skipped by
  /// Tab, like the web's `tabIndex=-1` heading).
  final FocusNode? focusNode;

  @override
  Widget build(BuildContext context) {
    final TextTheme t = Theme.of(context).textTheme;
    final Widget heading = Semantics(
      header: true,
      child: Text(text, style: large ? t.headlineSmall : t.titleLarge),
    );
    final FocusNode? node = focusNode;
    return node == null
        ? heading
        : Focus(focusNode: node, skipTraversal: true, child: heading);
  }
}

/// Every figure of one visible [section] of [recap], as plain text (each
/// figure is its own text equivalent) with a "How we counted" button. A
/// figure without data inside a visible section is left out, never shown
/// as zero.
List<Widget> yearReviewSectionBody(
  BuildContext context,
  YearReviewRecap recap,
  YearReviewRecapSectionsItem section,
  YearReviewLocales locales,
) {
  final AppLocalizations l10n = context.l10n;
  String money(Money m) => formatMoneyText(m, locales.numbers);
  String pct(int bp) => yearReviewPercent(bp, locales.dates);
  String day(String d) => LocalDates.display(d, locale: locales.dates);
  YearReviewFigure fig(YearReviewExplanationFigure f, List<String> lines) =>
      YearReviewFigure(recap: recap, figure: f, lines: lines);
  List<String> perCurrency(List<Money> list, String Function(String) line) =>
      <String>[for (final Money m in list) line(money(m))];

  List<Widget> ranked(
    List<YearReviewRanked> rows,
    YearReviewExplanationFigure figure,
  ) {
    final Map<String, List<String>> byCurrency = <String, List<String>>{};
    for (final YearReviewRanked r in rows) {
      final int? share = r.shareBp;
      byCurrency
          .putIfAbsent(r.currency, () => <String>[])
          .add(
            <String>[
              l10n.yirRankedRow(r.rank, r.name),
              money(r.amount),
              if (share != null) l10n.yirShareOfSpending(pct(share)),
              l10n.yirTransactions(r.count),
            ].join(' · '),
          );
    }
    final bool multi = byCurrency.length > 1;
    return <Widget>[
      for (final MapEntry<String, List<String>> e
          in byCurrency.entries) ...<Widget>[
        if (multi) _SubHeading(l10n.yirInCurrency(e.key)),
        fig(figure, e.value),
      ],
    ];
  }

  switch (section) {
    case YearReviewRecapSectionsItem.money:
      final bool multi = recap.money.length > 1;
      return <Widget>[
        for (final YearReviewMoney m in recap.money) ...<Widget>[
          if (multi) _SubHeading(l10n.yirInCurrency(m.currency)),
          // A currency with no income (or no spending) leaves that figure
          // out rather than show it as zero.
          if (m.moneyIn.amountMinor != 0)
            fig(YearReviewExplanationFigure.moneyIn, <String>[
              l10n.yirMoneyIn(money(m.moneyIn)),
              l10n.yirTransactions(m.transactionCount),
            ]),
          if (m.moneyOut.amountMinor != 0)
            fig(YearReviewExplanationFigure.moneyOut, <String>[
              l10n.yirMoneyOut(money(m.moneyOut)),
              if (m.moneyIn.amountMinor == 0)
                l10n.yirTransactions(m.transactionCount),
              l10n.yirNet(money(m.net)),
            ]),
          if (m.savingsRateBp case final int bp)
            fig(YearReviewExplanationFigure.savingsRate, <String>[
              l10n.yirSavingsRate(pct(bp)),
            ]),
        ],
      ];
    case YearReviewRecapSectionsItem.topCategories:
      return ranked(
        recap.topCategories,
        YearReviewExplanationFigure.topCategories,
      );
    case YearReviewRecapSectionsItem.topMerchants:
      return ranked(
        recap.topMerchants,
        YearReviewExplanationFigure.topMerchants,
      );
    case YearReviewRecapSectionsItem.months:
      final bool multi = recap.months.length > 1;
      return <Widget>[
        for (final YearReviewMonths m in recap.months) ...<Widget>[
          if (multi) _SubHeading(l10n.yirInCurrency(m.currency)),
          fig(YearReviewExplanationFigure.biggestMonth, <String>[
            l10n.yirBiggestMonth(
              yearReviewMonthLabel(m.biggest.month, locales.dates),
              money(m.biggest.amount),
            ),
          ]),
          fig(YearReviewExplanationFigure.quietestMonth, <String>[
            l10n.yirQuietestMonth(
              yearReviewMonthLabel(m.quietest.month, locales.dates),
              money(m.quietest.amount),
            ),
          ]),
        ],
      ];
    case YearReviewRecapSectionsItem.noSpend:
      final YearReviewNoSpend? n = recap.noSpend;
      if (n == null) {
        return const <Widget>[];
      }
      return <Widget>[
        fig(YearReviewExplanationFigure.noSpendDays, <String>[
          l10n.yirNoSpendDays(n.days),
          l10n.yirNoSpendShare(pct(n.noSpendBp), n.trackedDays),
          l10n.yirRange(day(n.countedFrom), day(n.countedTo)),
        ]),
        if (n.longestStreak > 0)
          fig(YearReviewExplanationFigure.longestStreak, <String>[
            l10n.yirLongestStreak(n.longestStreak),
            l10n.yirRange(day(n.streakFrom), day(n.streakTo)),
          ]),
      ];
    case YearReviewRecapSectionsItem.subscriptions:
      final YearReviewSubscriptions? s = recap.subscriptions;
      if (s == null) {
        return const <Widget>[];
      }
      return <Widget>[
        if (s.cost.isNotEmpty)
          fig(YearReviewExplanationFigure.subscriptionCost, <String>[
            ...perCurrency(s.cost, l10n.yirSubscriptionCost),
            l10n.yirSubscriptionPayments(s.payments),
          ]),
        if (s.cancelled > 0)
          fig(YearReviewExplanationFigure.subscriptionsCancelled, <String>[
            l10n.yirSubscriptionsCancelled(s.cancelled),
          ]),
      ];
    case YearReviewRecapSectionsItem.goals:
      final YearReviewCount? g = recap.goals;
      return <Widget>[
        if (g != null && g.count > 0)
          fig(YearReviewExplanationFigure.goalsReached, <String>[
            l10n.yirGoalsReached(g.count),
          ]),
      ];
    case YearReviewRecapSectionsItem.thinkTwice:
      final YearReviewKept? k = recap.thinkTwice;
      if (k == null) {
        return const <Widget>[];
      }
      return <Widget>[
        fig(YearReviewExplanationFigure.kept, <String>[
          l10n.yirItemsSkipped(k.items),
          ...perCurrency(k.kept, l10n.yirKept),
        ]),
      ];
    case YearReviewRecapSectionsItem.groups:
      final YearReviewGroups? g = recap.groups;
      if (g == null) {
        return const <Widget>[];
      }
      return <Widget>[
        if (g.expensesSplit > 0)
          fig(YearReviewExplanationFigure.groupExpenses, <String>[
            l10n.yirGroupExpenses(g.expensesSplit),
          ]),
        if (g.settleUps > 0)
          fig(YearReviewExplanationFigure.settleUps, <String>[
            l10n.yirSettleUps(g.settleUps),
          ]),
      ];
    case YearReviewRecapSectionsItem.cashDrawer:
      final YearReviewCash? c = recap.cashDrawer;
      return <Widget>[
        if (c != null && c.unexplained.isNotEmpty)
          fig(
            YearReviewExplanationFigure.unexplainedCash,
            perCurrency(c.unexplained, l10n.yirUnexplainedCash),
          ),
      ];
    case YearReviewRecapSectionsItem.loanInterest:
    case YearReviewRecapSectionsItem.cardInterest:
      final bool loan = section == YearReviewRecapSectionsItem.loanInterest;
      final YearReviewInterest? i = loan
          ? recap.loanInterest
          : recap.cardInterest;
      return <Widget>[
        if (i != null && i.paid.isNotEmpty)
          fig(
            loan
                ? YearReviewExplanationFigure.loanInterest
                : YearReviewExplanationFigure.cardInterest,
            <String>[
              ...perCurrency(
                i.paid,
                loan ? l10n.yirLoanInterest : l10n.yirCardInterest,
              ),
              l10n.yirRecordsCounted(i.count),
            ],
          ),
      ];
    case YearReviewRecapSectionsItem.netWorth:
      final YearReviewNetWorth? w = recap.netWorth;
      if (w == null) {
        return const <Widget>[];
      }
      final bool multi = w.currencies.length > 1;
      return <Widget>[
        for (final YearReviewNetWorthChange c in w.currencies) ...<Widget>[
          if (multi) _SubHeading(l10n.yirInCurrency(c.currency)),
          fig(YearReviewExplanationFigure.netWorthChange, <String>[
            if (c.changeBp case final int bp)
              l10n.yirNetWorthChangePercent(money(c.change), pct(bp))
            else
              l10n.yirNetWorthChange(money(c.change)),
            l10n.yirNetWorthFromTo(money(c.start), money(c.end)),
          ]),
        ],
        Text(l10n.yirRange(day(w.startDate), day(w.endDate))),
        if (w.endLive) Text(l10n.yirNetWorthLive),
      ];
    case YearReviewRecapSectionsItem.reimbursements:
      final YearReviewRecovered? r = recap.reimbursements;
      if (r == null) {
        return const <Widget>[];
      }
      return <Widget>[
        fig(YearReviewExplanationFigure.reimbursementsRecovered, <String>[
          ...perCurrency(r.recovered, l10n.yirRecovered),
          l10n.yirClaims(r.claims),
        ]),
      ];
    case YearReviewRecapSectionsItem.unrecognized:
      return const <Widget>[];
  }
}
