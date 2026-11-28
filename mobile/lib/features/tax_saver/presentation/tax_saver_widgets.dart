import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_codes.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_display.dart';

/// [AsyncValueView] for Tax Saver reads, with two states of its own: a
/// year Montra has no limits table for (`tax_year_not_supported`) and a
/// record that is not found (an unknown address, or someone else's: both
/// answer 404). Neither offers a retry that cannot help; both lead back to
/// the overview unless [showBack] is false.
class TaxAsyncView<T> extends StatelessWidget {
  /// Creates the view.
  const TaxAsyncView({
    required this.value,
    required this.data,
    required this.onRetry,
    this.loadingLabel,
    this.isEmpty,
    this.empty,
    this.showBack = true,
    super.key,
  });

  /// The value to render.
  final AsyncValue<T> value;

  /// Builds the data state.
  final Widget Function(T data) data;

  /// Retries after any other error.
  final VoidCallback onRetry;

  /// Loading label.
  final String? loadingLabel;

  /// Whether [data] counts as empty.
  final bool Function(T data)? isEmpty;

  /// The empty state.
  final Widget? empty;

  /// Whether the not-supported and not-found states offer "Back to Tax
  /// Saver".
  final bool showBack;

  @override
  Widget build(BuildContext context) {
    final AsyncValue<T> v = value;
    if (v is AsyncError<T> && !v.isLoading) {
      final AppLocalizations l10n = context.l10n;
      final Object e = v.error;
      final Widget? back = showBack
          ? OutlinedButton.icon(
              onPressed: () => context.go(AppRoutes.taxSaver),
              icon: const Icon(Icons.arrow_back),
              label: Text(l10n.taxBackToOverview),
            )
          : null;
      if (taxErrorCodeOf(e) == 'tax_year_not_supported') {
        return MessageStateView(
          icon: Icons.event_busy_outlined,
          title: l10n.taxUnsupportedTitle,
          body: l10n.taxUnsupportedBody,
          action: back,
        );
      }
      if (e is ApiException && e.code == ErrorObjectCode.notFound) {
        return MessageStateView(
          icon: Icons.search_off_outlined,
          title: l10n.taxNotFoundTitle,
          body: l10n.taxNotFoundBody,
          action: back,
        );
      }
    }
    return AsyncValueView<T>(
      value: v,
      data: data,
      onRetry: onRetry,
      loadingLabel: loadingLabel,
      isEmpty: isEmpty,
      empty: empty,
    );
  }
}

/// What every Tax Saver screen shows about the limits it uses: the
/// financial year, the Act of the limits table, a "Pending review" badge
/// while the table is not signed off, and the disclaimer (a tracker, not
/// tax advice; old regime only). One screen-reader container.
class TaxLimitsHeader extends StatelessWidget {
  /// Creates the header for [limits].
  const TaxLimitsHeader({required this.limits, super.key});

  /// The year's limits information.
  final TaxLimitsInfo limits;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String? note = limits.reviewNote;
    return Semantics(
      container: true,
      // A filled tile: it also sits inside cards (the Home widget).
      child: Container(
        margin: const EdgeInsets.fromLTRB(
          Insets.md,
          Insets.sm,
          Insets.md,
          Insets.xs,
        ),
        padding: const EdgeInsets.all(Insets.md),
        decoration: BoxDecoration(
          color: theme.colorScheme.surfaceContainerHigh,
          borderRadius: BorderRadius.circular(16),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.xs,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: <Widget>[
                Text(l10n.taxFy(limits.fy), style: theme.textTheme.titleMedium),
                if (limits.pendingReview)
                  StatusLabel(
                    text: l10n.taxPendingReview,
                    tone: StatusTone.caution,
                    icon: Icons.rule_outlined,
                  ),
              ],
            ),
            const SizedBox(height: Insets.xs),
            Text(l10n.taxActIs(taxActLabel(l10n, limits))),
            if (limits.pendingReview) ...<Widget>[
              const SizedBox(height: Insets.xs),
              Text(l10n.taxPendingReviewBody, style: theme.textTheme.bodySmall),
              if (note != null && note.isNotEmpty)
                Text(note, style: theme.textTheme.bodySmall),
            ],
            const SizedBox(height: Insets.sm),
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                ExcludeSemantics(
                  child: Icon(
                    Icons.info_outline,
                    size: 20,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(width: Insets.sm),
                Expanded(
                  child: Text(
                    taxDisclaimer(l10n, limits),
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

/// A locked year's note: the snapshot badge and what can still change.
class TaxLockedNotice extends StatelessWidget {
  /// Creates the notice.
  const TaxLockedNotice({super.key});

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.xs,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          StatusLabel(text: l10n.taxSnapshotBadge, icon: Icons.lock_outline),
          const SizedBox(height: Insets.xs),
          Text(l10n.taxLockedBody),
        ],
      ),
    );
  }
}

/// A category's bar: `counted` against the limit (never past it), the
/// remaining room (never negative) and, separately, any excess. A category
/// without a limit is "tracked". Expands to show its calculation. Every
/// part is text (no color-only meaning) and nothing animates.
class TaxCategoryCard extends ConsumerStatefulWidget {
  /// Creates the card.
  const TaxCategoryCard({required this.row, this.onTap, super.key});

  /// The category's row of the overview.
  final TaxCategoryRow row;

  /// Opens the category's entries.
  final VoidCallback? onTap;

  @override
  ConsumerState<TaxCategoryCard> createState() => _TaxCategoryCardState();
}

class _TaxCategoryCardState extends ConsumerState<TaxCategoryCard> {
  bool _open = false;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = numberLocaleOf(context, ref);
    final TaxCategoryRow row = widget.row;
    final String name = taxCategoryLabel(l10n, row.category.json);
    final double? fraction = taxBarFraction(row);
    final Money? limit = row.limit;
    final Money? remaining = row.remaining;
    final String counted = formatMoneyText(row.counted, locale);
    final String barText = limit == null
        ? l10n.taxTrackedTotal(formatMoneyText(row.total, locale))
        : l10n.taxCountedOfLimit(counted, formatMoneyText(limit, locale));
    final String? within = row.within?.json;
    return SectionCard(
      children: <Widget>[
        Semantics(
          button: widget.onTap != null,
          label: name,
          child: InkWell(
            onTap: widget.onTap,
            child: Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: Insets.md,
                vertical: Insets.xs,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: <Widget>[
                  Row(
                    children: <Widget>[
                      ExcludeSemantics(
                        child: CircleAvatar(
                          backgroundColor:
                              theme.colorScheme.surfaceContainerHigh,
                          foregroundColor: theme.colorScheme.onSurfaceVariant,
                          child: Icon(taxCategoryIcon(row.category.json)),
                        ),
                      ),
                      const SizedBox(width: Insets.sm + Insets.xs),
                      Expanded(
                        child: Text(name, style: theme.textTheme.titleMedium),
                      ),
                      if (widget.onTap != null)
                        const ExcludeSemantics(
                          child: Icon(Icons.chevron_right),
                        ),
                    ],
                  ),
                  const SizedBox(height: Insets.xs),
                  Text(row.sectionLabel, style: theme.textTheme.bodySmall),
                  if ((row.formerSection ?? '').isNotEmpty)
                    Text(
                      l10n.taxFormerly(row.formerSection!),
                      style: theme.textTheme.bodySmall,
                    ),
                  if ((row.note ?? '').isNotEmpty)
                    Text(row.note!, style: theme.textTheme.bodySmall),
                ],
              ),
            ),
          ),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: Insets.md,
            vertical: Insets.xs,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              if (fraction != null)
                Semantics(
                  // The bar's values as words, the excess included (never
                  // color alone).
                  label: <String>[
                    l10n.taxBarSemantics(
                      name,
                      counted,
                      formatMoneyText(limit!, locale),
                      remaining == null
                          ? formatMoneyText(limit, locale)
                          : formatMoneyText(remaining, locale),
                    ),
                    if (taxPositive(row.excess))
                      l10n.taxExcessIs(formatMoneyText(row.excess, locale)),
                  ].join('. '),
                  excludeSemantics: true,
                  child: ClipRRect(
                    borderRadius: BorderRadius.circular(999),
                    child: LinearProgressIndicator(
                      value: fraction,
                      minHeight: 10,
                      backgroundColor:
                          theme.colorScheme.surfaceContainerHighest,
                    ),
                  ),
                ),
              const SizedBox(height: Insets.xs),
              Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: <Widget>[
                  Text(barText, style: theme.textTheme.titleSmall),
                  if (limit == null)
                    StatusLabel(text: l10n.taxTracked, icon: Icons.list_alt),
                  if (row.seniorVariant)
                    StatusLabel(
                      text: l10n.taxSeniorLimitApplies,
                      icon: Icons.elderly_outlined,
                    ),
                ],
              ),
              if (remaining != null)
                Text(l10n.taxRemainingIs(formatMoneyText(remaining, locale))),
              if (taxPositive(row.excess))
                Padding(
                  padding: const EdgeInsets.only(top: Insets.xs),
                  child: StatusLabel(
                    text: l10n.taxExcessIs(formatMoneyText(row.excess, locale)),
                    tone: StatusTone.caution,
                    icon: Icons.unfold_more,
                  ),
                ),
              if (within != null)
                Text(
                  l10n.taxWithin(taxCategoryLabel(l10n, within)),
                  style: theme.textTheme.bodySmall,
                ),
              if (row.donation50 != null ||
                  row.donation100 != null) ...<Widget>[
                if (row.donation100 != null)
                  Text(
                    l10n.taxDonation100Is(
                      formatMoneyText(row.donation100!, locale),
                    ),
                  ),
                if (row.donation50 != null)
                  Text(
                    l10n.taxDonation50Is(
                      formatMoneyText(row.donation50!, locale),
                    ),
                  ),
                Text(l10n.taxDonationNote, style: theme.textTheme.bodySmall),
              ],
              if (row.checkupSelfFamily != null)
                Text(
                  l10n.taxCheckupSelfIs(
                    formatMoneyText(row.checkupSelfFamily!, locale),
                  ),
                ),
              if (row.checkupParents != null)
                Text(
                  l10n.taxCheckupParentsIs(
                    formatMoneyText(row.checkupParents!, locale),
                  ),
                ),
              Text(
                l10n.taxEntryCount(row.entryCount),
                style: theme.textTheme.bodySmall,
              ),
            ],
          ),
        ),
        Semantics(
          button: true,
          expanded: _open,
          label: _open ? l10n.taxExplainHide : l10n.taxExplainShow,
          excludeSemantics: true,
          child: InkWell(
            onTap: () => setState(() => _open = !_open),
            child: ConstrainedBox(
              constraints: const BoxConstraints(minHeight: 48),
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Row(
                  children: <Widget>[
                    Icon(_open ? Icons.expand_less : Icons.calculate_outlined),
                    const SizedBox(width: Insets.sm),
                    Expanded(
                      child: Text(
                        _open ? l10n.taxExplainHide : l10n.taxExplainShow,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
        if (_open) TaxExplanationPanel(row: row),
      ],
    );
  }
}

/// How a category's figures are calculated: the formula, the inputs, the
/// result and the rounding, as the API sent them.
class TaxExplanationPanel extends ConsumerWidget {
  /// Creates the panel for [row].
  const TaxExplanationPanel({required this.row, super.key});

  /// The category row.
  final TaxCategoryRow row;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final TextStyle? label = theme.textTheme.labelLarge;
    final TaxExplanation e = row.explanation;
    return Container(
      margin: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.sm),
      padding: const EdgeInsets.all(Insets.md),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(16),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(l10n.taxExplainFormula, style: label),
          SelectableText(e.formula),
          if (e.inputs.isNotEmpty) ...<Widget>[
            const SizedBox(height: Insets.sm),
            Text(l10n.taxExplainInputs, style: label),
            for (final TaxExplainInput i in e.inputs)
              Padding(
                padding: const EdgeInsets.only(top: Insets.xs),
                child: Text(
                  l10n.taxExplainInputLine(
                    taxExplainInputLabel(l10n, i.name),
                    i.value,
                  ),
                ),
              ),
          ],
          const SizedBox(height: Insets.sm),
          Text(l10n.taxExplainResult, style: label),
          SelectableText(e.result),
          const SizedBox(height: Insets.sm),
          Text(l10n.taxExplainRounding, style: label),
          Text(taxRoundingLabel(l10n, e.rounding)),
        ],
      ),
    );
  }
}

/// A pulled loan or holding: its lines per category, its decision and,
/// unless the year is locked, confirm and ignore (NPS chooses the category
/// its contributions count in). A source in another currency cannot count.
class TaxSourceTile extends ConsumerStatefulWidget {
  /// Creates the tile.
  const TaxSourceTile({
    required this.source,
    required this.onDecide,
    this.enabled = true,
    super.key,
  });

  /// The source.
  final TaxSource source;

  /// Confirms (true) or ignores (false), with the NPS category.
  final Future<void> Function(bool confirm, TaxSourceDecisionCategory? category)
  onDecide;

  /// Whether decisions can change (not while the year is locked).
  final bool enabled;

  @override
  ConsumerState<TaxSourceTile> createState() => _TaxSourceTileState();
}

class _TaxSourceTileState extends ConsumerState<TaxSourceTile> {
  late TaxSourceDecisionCategory? _category = _initialCategory();
  bool _busy = false;

  TaxSourceDecisionCategory? _initialCategory() {
    final List<String>? options = widget.source.categoryOptions;
    if (options == null || options.isEmpty) {
      return null;
    }
    final String wanted = widget.source.category?.json ?? options.first;
    return TaxSourceDecisionCategory.fromJson(wanted);
  }

  Future<void> _decide(bool confirm) async {
    setState(() => _busy = true);
    try {
      await widget.onDecide(confirm, confirm ? _category : null);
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
    final TaxSource s = widget.source;
    final (String status, StatusTone tone, IconData icon) =
        taxSourceStatusLabel(l10n, s.status);
    final bool notInr = s.reason == TaxSourceReason.currencyNotInr;
    // A mutual fund offered as a possible ELSS: never labelled ELSS
    // without the caveat.
    final bool elssHint = s.hint == TaxSourceHint.confirmOnlyIfElss;
    final List<String> options = s.categoryOptions ?? const <String>[];
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.sm,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: <Widget>[
              Text(s.label, style: theme.textTheme.titleSmall),
              StatusLabel(text: status, tone: tone, icon: icon),
            ],
          ),
          Text(
            <String>[
              if (elssHint)
                l10n.taxSourceMutualFund
              else
                taxSourceDetailLabel(l10n, s.detail),
              s.currency,
            ].join(' · '),
            style: theme.textTheme.bodySmall,
          ),
          if (elssHint)
            Padding(
              padding: const EdgeInsets.only(top: Insets.xs),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  const ExcludeSemantics(
                    child: Icon(Icons.help_outline, size: 20),
                  ),
                  const SizedBox(width: Insets.sm),
                  Expanded(child: Text(l10n.taxSourceHintElss)),
                ],
              ),
            ),
          if (s.lines.isEmpty)
            Padding(
              padding: const EdgeInsets.only(top: Insets.xs),
              child: Text(l10n.taxSourceNoLines),
            ),
          for (final TaxSourceLine line in s.lines)
            Padding(
              padding: const EdgeInsets.only(top: Insets.xs),
              child: Wrap(
                spacing: Insets.sm,
                children: <Widget>[
                  Text(
                    l10n.taxSourceLine(
                      taxSourcePartLabel(l10n, line.partValue),
                      taxCategoryLabel(l10n, line.category.json),
                    ),
                  ),
                  MoneyText(line.amount),
                ],
              ),
            ),
          if (notInr)
            Padding(
              padding: const EdgeInsets.only(top: Insets.xs),
              child: Text(l10n.taxSourceNotInr(s.currency)),
            ),
          if (widget.enabled && !notInr) ...<Widget>[
            if (options.length > 1)
              Padding(
                padding: const EdgeInsets.only(top: Insets.sm),
                child: DropdownButtonFormField<TaxSourceDecisionCategory>(
                  initialValue: _category,
                  isExpanded: true,
                  decoration: InputDecoration(
                    labelText: l10n.taxSourceCountsIn,
                  ),
                  items: <DropdownMenuItem<TaxSourceDecisionCategory>>[
                    for (final String o in options)
                      DropdownMenuItem<TaxSourceDecisionCategory>(
                        value: TaxSourceDecisionCategory.fromJson(o),
                        child: Text(taxCategoryLabel(l10n, o)),
                      ),
                  ],
                  onChanged: (TaxSourceDecisionCategory? v) =>
                      setState(() => _category = v),
                ),
              ),
            Wrap(
              spacing: Insets.sm,
              children: <Widget>[
                if (s.status != TaxSourceStatus.confirmed || options.length > 1)
                  FilledButton.tonal(
                    onPressed: _busy ? null : () => _decide(true),
                    child: Text(
                      l10n.taxSourceConfirm,
                      semanticsLabel: l10n.taxSourceConfirmNamed(s.label),
                    ),
                  ),
                if (s.status != TaxSourceStatus.ignored)
                  TextButton(
                    onPressed: _busy ? null : () => _decide(false),
                    child: Text(
                      l10n.taxSourceIgnore,
                      semanticsLabel: l10n.taxSourceIgnoreNamed(s.label),
                    ),
                  ),
              ],
            ),
          ],
        ],
      ),
    );
  }
}
