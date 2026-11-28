import 'dart:math' as math;
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/charts.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/things_i_own/application/things_i_own_providers.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_codes.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_display.dart';

/// Renders an item [value] with a not-found state of its own (an item the
/// user may not see answers `NOT_FOUND`, never "forbidden").
class OwnedValueView<T> extends StatelessWidget {
  /// Creates the view.
  const OwnedValueView({
    required this.value,
    required this.data,
    required this.onRetry,
    this.loadingLabel,
    super.key,
  });

  /// The value.
  final AsyncValue<T> value;

  /// Builds the data state.
  final Widget Function(T data) data;

  /// Retries after an error.
  final VoidCallback onRetry;

  /// Loading label.
  final String? loadingLabel;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final Object? error = value.error;
    if (value.hasError &&
        !value.isLoading &&
        error is ApiException &&
        error.code == ErrorObjectCode.notFound) {
      return MessageStateView(
        icon: Icons.search_off_outlined,
        title: l10n.tioNotFoundTitle,
        body: l10n.tioNotFoundBody,
      );
    }
    return AsyncValueView<T>(
      value: value,
      data: data,
      onRetry: onRetry,
      loadingLabel: loadingLabel,
    );
  }
}

/// Runs a change of item [itemId] and says how it went: [message] on
/// success; a version conflict reloads the item and says so; anything else
/// is shown in words. Returns whether it succeeded.
Future<bool> runOwnedAction(
  BuildContext context,
  WidgetRef ref,
  String itemId,
  Future<Object?> Function() action, {
  String? message,
}) async {
  final AppLocalizations l10n = context.l10n;
  try {
    await action();
    if (context.mounted && message != null) {
      showSnack(context, message);
    }
    return true;
  } on ApiException catch (error) {
    if (!context.mounted) {
      return false;
    }
    if (error.code == ErrorObjectCode.versionConflict) {
      ref.invalidate(ownedItemProvider(itemId));
      showSnack(context, l10n.versionConflictReloaded);
    } else {
      showSnack(context, thingsIOwnError(l10n, error));
    }
    return false;
  }
}

/// A status chip for an item status.
class OwnedStatusChip extends StatelessWidget {
  /// Creates the chip.
  const OwnedStatusChip(this.status, {super.key});

  /// Wire status.
  final String status;

  @override
  Widget build(BuildContext context) => StatusLabel(
    text: ownedStatusWord(context.l10n, status),
    tone: ownedStatusTone(status),
    icon: ownedStatusIcon(status),
  );
}

/// "estimated" next to an estimated figure (never color alone).
class EstimatedTag extends StatelessWidget {
  /// Creates the tag.
  const EstimatedTag({super.key});

  @override
  Widget build(BuildContext context) => StatusLabel(
    text: context.l10n.tioEstimated,
    icon: Icons.calculate_outlined,
    semanticsLabel: context.l10n.tioEstimatedSemantics,
  );
}

/// An amount with "estimated" next to it when [estimated].
class MaybeEstimatedMoney extends StatelessWidget {
  /// Creates the text.
  const MaybeEstimatedMoney(
    this.money, {
    required this.estimated,
    this.label,
    this.style,
    super.key,
  });

  /// The amount.
  final Money money;

  /// Whether it is estimated.
  final bool estimated;

  /// Screen-reader prefix.
  final String? label;

  /// Text style.
  final TextStyle? style;

  @override
  Widget build(BuildContext context) => Wrap(
    spacing: Insets.sm,
    runSpacing: Insets.xs,
    crossAxisAlignment: WrapCrossAlignment.center,
    children: <Widget>[
      MoneyText(money, label: label, style: style),
      if (estimated) const EstimatedTag(),
    ],
  );
}

/// An item's photo thumbnail, or a neutral icon.
class OwnedPhoto extends ConsumerWidget {
  /// Creates the photo.
  const OwnedPhoto({required this.fileId, this.size = 56, super.key});

  /// The photo file, or null.
  final String? fileId;

  /// Edge length.
  final double size;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final String? id = fileId;
    final ColorScheme scheme = Theme.of(context).colorScheme;
    final Widget placeholder = ExcludeSemantics(
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: scheme.surfaceContainerHigh,
          borderRadius: BorderRadius.circular(14),
        ),
        child: Center(
          child: Icon(
            Icons.inventory_2_outlined,
            size: size * 0.45,
            color: scheme.onSurfaceVariant,
          ),
        ),
      ),
    );
    if (id == null) {
      return SizedBox.square(dimension: size, child: placeholder);
    }
    final AsyncValue<Uint8List> bytes = ref.watch(ownedPhotoProvider(id));
    return SizedBox.square(
      dimension: size,
      child: bytes.when(
        data: (Uint8List b) => Semantics(
          image: true,
          label: context.l10n.tioPhotoLabel,
          child: ClipRRect(
            borderRadius: BorderRadius.circular(14),
            child: Image.memory(b, fit: BoxFit.cover),
          ),
        ),
        loading: () => placeholder,
        error: (Object _, StackTrace _) => placeholder,
      ),
    );
  }
}

/// One item in a list: photo, name, model, status, badges and price.
class OwnedItemTile extends StatelessWidget {
  /// Creates the tile.
  const OwnedItemTile({required this.item, required this.onTap, super.key});

  /// The item.
  final OwnedItem item;

  /// Opens it.
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final String status = item.status.json;
    final List<String> facts = <String>[
      ?item.model,
      ?item.room,
      l10n.tioBoughtOn(LocalDates.display(item.purchasedOn, locale: locale)),
    ];
    return Card(
      margin: const EdgeInsets.symmetric(vertical: Insets.xs),
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              OwnedPhoto(fileId: item.photoFileId),
              const SizedBox(width: Insets.md),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(item.name, style: theme.textTheme.titleMedium),
                    const SizedBox(height: 2),
                    Text(
                      facts.join(' · '),
                      style: theme.textTheme.bodyMedium?.copyWith(
                        color: theme.colorScheme.onSurfaceVariant,
                      ),
                    ),
                    const SizedBox(height: Insets.sm),
                    MaybeEstimatedMoney(
                      item.value.amount,
                      estimated: item.value.estimated,
                      label: l10n.tioValueLabel,
                      style: theme.textTheme.titleMedium,
                    ),
                    const SizedBox(height: Insets.xs),
                    Wrap(
                      spacing: Insets.xs,
                      runSpacing: Insets.xs,
                      children: <Widget>[
                        if (status != 'owned') OwnedStatusChip(status),
                        ...badgeChips(l10n, <String>[
                          for (final OwnedItemBadgesItem b in item.badges)
                            b.json,
                        ]),
                        if (item.serviceDue)
                          StatusLabel(
                            text: l10n.tioServiceDueBadge,
                            tone: StatusTone.caution,
                            icon: Icons.build_circle_outlined,
                          ),
                        if (item.warnings.isNotEmpty)
                          StatusLabel(
                            text: l10n.tioWarningVoidedShort,
                            tone: StatusTone.caution,
                            icon: Icons.warning_amber_outlined,
                          ),
                      ],
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Cost per use as a falling curve, with a text summary ("₹38 per use,
/// down from ₹2,400 in month one"), a table alternative and "estimated"
/// whenever uses are estimated. Nothing is animated.
class CostPerUseView extends ConsumerWidget {
  /// Creates the view.
  const CostPerUseView({required this.cost, super.key});

  /// The figures.
  final OwnedCostPerUse cost;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final String unit = perUnitLabel(l10n, cost.unit.json);
    final Money? perUse = cost.perUse;
    final OwnedCurvePoint? first = cost.firstMonth;
    final String estimated = cost.estimated ? ' (${l10n.tioEstimated})' : '';
    final String headline = perUse == null
        ? l10n.tioCostPerUseNone
        : first == null || first.perUse.amountMinor == perUse.amountMinor
        ? l10n.tioCostPerUseNow(formatMoney(context, ref, perUse), unit)
        : l10n.tioCostPerUseDownFrom(
            formatMoney(context, ref, perUse),
            unit,
            formatMoney(context, ref, first.perUse),
          );
    final List<OwnedCurvePoint> points = cost.curve;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: <Widget>[
              Text(headline, style: theme.textTheme.titleMedium),
              if (cost.estimated) const EstimatedTag(),
            ],
          ),
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(
            Insets.md,
            Insets.xs,
            Insets.md,
            Insets.sm,
          ),
          child: Text(
            cost.method.json == 'readings'
                ? l10n.tioUsesDistance('${cost.uses}', unit)
                : cost.estimated
                ? l10n.tioUsesEstimated(cost.uses)
                : l10n.tioUsesCheckIns(cost.uses),
            style: theme.textTheme.bodySmall,
          ),
        ),
        if (points.length > 1)
          AccessibleChart(
            summary: l10n.tioCurveSummary(points.length) + estimated,
            chart: SizedBox(
              height: 140,
              child: CustomPaint(
                size: Size.infinite,
                painter: _CurvePainter(
                  <double>[
                    for (final OwnedCurvePoint p in points)
                      p.perUse.amountMinor.toDouble(),
                  ],
                  theme.colorScheme.primary,
                  theme.colorScheme.outlineVariant,
                ),
              ),
            ),
            table: Column(
              children: <Widget>[
                for (final OwnedCurvePoint p in points)
                  MergeSemantics(
                    child: ListTile(
                      dense: true,
                      title: Text(
                        LocalDates.displayMonth(
                          '${p.month}-01',
                          locale: locale,
                        ),
                      ),
                      subtitle: Text(l10n.tioCurveRowUses(p.uses)),
                      trailing: Text(
                        '${formatMoney(context, ref, p.perUse)} $unit'
                        '$estimated',
                      ),
                    ),
                  ),
              ],
            ),
          ),
        if (cost.excludedCurrencies.isNotEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.sm,
            ),
            child: Text(
              l10n.tioCostPerUseExcluded(cost.excludedCurrencies.join(', ')),
              style: theme.textTheme.bodySmall,
            ),
          ),
      ],
    );
  }
}

class _CurvePainter extends CustomPainter {
  _CurvePainter(this.values, this.line, this.grid);

  final List<double> values;
  final Color line;
  final Color grid;

  @override
  void paint(Canvas canvas, Size size) {
    if (values.length < 2) {
      return;
    }
    final double top = values.reduce(math.max);
    final double max = top <= 0 ? 1 : top;
    final Paint axis = Paint()
      ..color = grid
      ..strokeWidth = 1;
    canvas.drawLine(
      Offset(0, size.height - 1),
      Offset(size.width, size.height - 1),
      axis,
    );
    final Path path = Path();
    for (int i = 0; i < values.length; i++) {
      final double x = size.width * i / (values.length - 1);
      final double y = size.height - 4 - (size.height - 8) * values[i] / max;
      if (i == 0) {
        path.moveTo(x, y);
      } else {
        path.lineTo(x, y);
      }
      canvas.drawCircle(Offset(x, y), 3, Paint()..color = line);
    }
    canvas.drawPath(
      path,
      Paint()
        ..color = line
        ..strokeWidth = 2.5
        ..style = PaintingStyle.stroke,
    );
  }

  @override
  bool shouldRepaint(_CurvePainter old) =>
      old.values != values || old.line != line || old.grid != grid;
}

/// Itemized total cost of ownership for one currency: every part, then the
/// total (exactly the sum of its parts; never added across currencies).
class CostOfOwnershipView extends StatelessWidget {
  /// Creates the view.
  const CostOfOwnershipView({required this.total, super.key});

  /// One currency's total.
  final OwnedCostTotal total;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        for (final OwnedCostPart part in total.parts)
          _CostRow(
            label: <String>[
              costPartLabel(l10n, part.kind.json),
              ?part.detail,
            ].join(' · '),
            money: part.amount,
          ),
        const Divider(height: 1),
        _CostRow(
          label: l10n.tioCostTotal(total.currency),
          money: total.total,
          style: theme.textTheme.titleMedium,
        ),
      ],
    );
  }
}

class _CostRow extends ConsumerWidget {
  const _CostRow({required this.label, required this.money, this.style});

  final String label;
  final Money money;
  final TextStyle? style;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return MergeSemantics(
      child: Semantics(
        label: '$label: ${moneySemantics(l10n, money, locale)}',
        excludeSemantics: true,
        child: Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: Insets.md,
            vertical: Insets.sm,
          ),
          child: Wrap(
            alignment: WrapAlignment.spaceBetween,
            spacing: Insets.md,
            runSpacing: Insets.xs,
            children: <Widget>[
              Text(label, style: style),
              Text(formatMoney(context, ref, money), style: style),
            ],
          ),
        ),
      ),
    );
  }
}
