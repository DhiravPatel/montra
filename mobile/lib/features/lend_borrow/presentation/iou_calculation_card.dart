import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/lend_borrow/domain/lend_borrow_display.dart';

/// The server's full calculation for an IOU, shown so both people can
/// check it: simple interest only (actual/365, never compounded) on the
/// remaining principal, one line per period, the exact and rounded
/// interest with the rounding difference, and how repayments and
/// forgiveness were split (interest first, then principal).
class IouCalculationCard extends ConsumerWidget {
  /// Creates the card.
  const IouCalculationCard({required this.iou, super.key});

  /// The IOU.
  final IouDetailDto iou;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final IouCalculationDto c = iou.calculation;
    final int exponent = exponentFor(iou.currency);
    String money(Money m) => formatMoney(context, ref, m);
    String exact(String minor) =>
        '${shiftDecimal(minor, exponent, minDecimals: exponent)} ${iou.currency}';
    final int? rate = c.rateBp;
    return SectionCard(
      title: l10n.lbCalcTitle,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, 0),
          child: Text(
            l10n.lbCalcAsOf(LocalDates.display(c.asOf, locale: locale)),
            style: theme.textTheme.bodySmall,
          ),
        ),
        DetailRow(label: l10n.lbPrincipalLabel, value: money(c.principal)),
        DetailRow(
          label: l10n.lbRateLabel,
          value: rate == null
              ? l10n.lbNoInterest
              : l10n.lbRateYearly(ratePercent(rate)),
        ),
        if (rate != null) ...<Widget>[
          DetailRow(label: l10n.lbDayCountLabel, value: l10n.lbDayCountActual),
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.xs,
            ),
            child: Text(
              c.compounding ? l10n.lbCompounding : l10n.lbSimpleOnly,
              style: theme.textTheme.bodySmall,
            ),
          ),
          if (c.segments.isNotEmpty)
            Padding(
              padding: const EdgeInsets.fromLTRB(
                Insets.md,
                Insets.sm,
                Insets.md,
                Insets.xs,
              ),
              child: Semantics(
                header: true,
                child: Text(
                  l10n.lbCalcPeriods,
                  style: theme.textTheme.titleSmall,
                ),
              ),
            ),
          for (final IouSegmentDto s in c.segments)
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: Insets.md,
                vertical: Insets.xs,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    LocalDates.displayRange(s.from, s.to, locale: locale),
                    style: theme.textTheme.bodySmall,
                  ),
                  Text(
                    l10n.lbCalcSegment(
                      money(s.principal),
                      ratePercent(s.rateBp),
                      s.days,
                      exact(s.interestExactMinor),
                    ),
                  ),
                ],
              ),
            ),
          DetailRow(
            label: l10n.lbInterestExact,
            value: exact(c.accruedInterestExactMinor),
          ),
          DetailRow(
            label: l10n.lbInterestRounded,
            value: money(c.accruedInterest),
          ),
          DetailRow(
            label: l10n.lbRoundingDifference,
            value: exact(c.roundingDifferenceMinor),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.xs,
            ),
            child: Text(l10n.lbRoundingHelp, style: theme.textTheme.bodySmall),
          ),
        ],
        DetailRow(label: l10n.lbRepaidLabel, value: money(c.repaid)),
        if (rate != null) ...<Widget>[
          DetailRow(label: l10n.lbInterestPaid, value: money(c.interestPaid)),
          DetailRow(label: l10n.lbPrincipalPaid, value: money(c.principalPaid)),
        ],
        DetailRow(label: l10n.lbForgivenLabel, value: money(c.forgiven)),
        if (rate != null) ...<Widget>[
          DetailRow(
            label: l10n.lbPrincipalRemaining,
            value: money(c.principalRemaining),
          ),
          DetailRow(
            label: l10n.lbInterestOutstanding,
            value: money(c.interestOutstanding),
          ),
        ],
        DetailRow(label: l10n.lbRemaining, value: money(c.remaining)),
        Padding(
          padding: const EdgeInsets.fromLTRB(
            Insets.md,
            Insets.xs,
            Insets.md,
            Insets.sm,
          ),
          child: Text(
            rate == null
                ? l10n.lbRemainingFormula
                : l10n.lbRemainingFormulaInterest,
            style: theme.textTheme.bodySmall,
          ),
        ),
      ],
    );
  }
}
