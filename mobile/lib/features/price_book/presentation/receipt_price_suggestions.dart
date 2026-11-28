import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/price_book/application/price_book_providers.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_codes.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_display.dart';
import 'package:montra_mobile/features/price_book/presentation/price_book_widgets.dart';

/// The matches of [line] that can be added from the receipt: a fuel product
/// linked to a vehicle (`fill_up_required`) must be recorded as a fill-up
/// on its page instead.
List<ReceiptSuggestedProduct> _addable(ReceiptSuggestionLine line) =>
    <ReceiptSuggestedProduct>[
      for (final ReceiptSuggestedProduct m in line.matches)
        if (!m.fillUpRequired) m,
    ];

/// Whether [error] means the receipt has no Price Book suggestions to
/// show: not reviewed yet, missing its date or currency, or not the
/// user's.
bool _quietSuggestionError(Object? error) =>
    error is ApiException &&
    (error.code == ErrorObjectCode.notFound ||
        error.details.any(
          (Detail d) =>
              d.code == 'receipt_not_reviewed' ||
              d.code == 'receipt_incomplete',
        ));

/// The Price Book on a receipt's page: "N tracked products found on this
/// receipt. Add prices?" (from the user's reviewed values and capture
/// rules), "Track products from this receipt" when lines match none, and
/// fuel lines for a vehicle that need a fill-up (`fill_up_required`, never
/// in found_count). Shows nothing for receipts that are not reviewed.
class ReceiptPriceSuggestionsCard extends ConsumerWidget {
  /// Creates the card for [receiptId].
  const ReceiptPriceSuggestionsCard({required this.receiptId, super.key});

  /// The receipt.
  final String receiptId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<PriceReceiptSuggestions> value = ref.watch(
      receiptPriceSuggestionsProvider(receiptId),
    );
    if (value.hasError && !value.isLoading) {
      if (_quietSuggestionError(value.error)) {
        return const SizedBox.shrink();
      }
      return Padding(
        padding: const EdgeInsets.only(top: Insets.md),
        child: NoticeBanner(
          tone: NoticeTone.error,
          title: l10n.pbTitle,
          message: priceBookError(l10n, value.error!),
          action: TextButton(
            onPressed: () =>
                ref.invalidate(receiptPriceSuggestionsProvider(receiptId)),
            child: Text(l10n.actionRetry),
          ),
        ),
      );
    }
    final PriceReceiptSuggestions? s = value.value;
    if (s == null) {
      return const SizedBox.shrink();
    }
    final int trackable = s.lines
        .where((ReceiptSuggestionLine l) => l.track != null)
        .length;
    final int fillUps = s.lines
        .where(
          (ReceiptSuggestionLine l) => l.matches.any(
            (ReceiptSuggestedProduct m) =>
                m.fillUpRequired && !m.alreadyAdded && !m.archived,
          ),
        )
        .length;
    if (s.foundCount == 0 &&
        s.addedCount == 0 &&
        trackable == 0 &&
        fillUps == 0) {
      return const SizedBox.shrink();
    }
    final String message = <String>[
      if (s.foundCount > 0) l10n.pbReceiptFound(s.foundCount),
      if (s.addedCount > 0) l10n.pbReceiptAdded(s.addedCount),
      if (fillUps > 0) l10n.pbReceiptFillUps(fillUps),
      if (s.foundCount == 0 && trackable > 0)
        l10n.pbReceiptTrackable(trackable),
    ].join('\n');
    return Padding(
      padding: const EdgeInsets.only(top: Insets.md),
      child: NoticeBanner(
        title: l10n.pbTitle,
        message: message,
        action: FilledButton.tonal(
          onPressed: () => context.push(AppRoutes.priceBookReceipt(receiptId)),
          child: Text(
            s.foundCount > 0 ? l10n.pbReceiptReview : l10n.pbReceiptOpen,
          ),
        ),
      ),
    );
  }
}

/// One line's draft: whether it is confirmed, which product, and the pack
/// size and quantity to confirm or edit.
class _LineDraft {
  _LineDraft(ReceiptSuggestedProduct m)
    : productId = m.productId,
      confirmed = !m.alreadyAdded && !m.archived,
      quantity = TextEditingController(text: m.quantity),
      packSize = TextEditingController(text: m.pack.size),
      packUnit = m.pack.unit.json;

  String productId;
  bool confirmed;
  final TextEditingController quantity;
  final TextEditingController packSize;
  String packUnit;
}

/// The tracked products found on a reviewed receipt: each matching line
/// with the suggested product, pack size and quantity to confirm or edit,
/// lines already added, and "Track this product" for lines that match
/// none. Confirmed lines become bought prices with the receipt's date,
/// store and currency; the answer shows each new price's hint.
class ReceiptPriceSuggestionsScreen extends ConsumerStatefulWidget {
  /// Creates the screen for [receiptId].
  const ReceiptPriceSuggestionsScreen({required this.receiptId, super.key});

  /// The receipt.
  final String receiptId;

  @override
  ConsumerState<ReceiptPriceSuggestionsScreen> createState() =>
      _ReceiptPriceSuggestionsScreenState();
}

class _ReceiptPriceSuggestionsScreenState
    extends ConsumerState<ReceiptPriceSuggestionsScreen> {
  final Map<String, _LineDraft> _drafts = <String, _LineDraft>{};
  final IdempotentSubmission _submission = IdempotentSubmission();
  String? _error;
  List<PricePoint>? _added;

  @override
  void dispose() {
    for (final _LineDraft d in _drafts.values) {
      d.quantity.dispose();
      d.packSize.dispose();
    }
    super.dispose();
  }

  _LineDraft? _draftFor(ReceiptSuggestionLine line) {
    final ReceiptSuggestedProduct? first = _addable(line).firstOrNull;
    if (first == null || line.paid == null) {
      return null;
    }
    return _drafts.putIfAbsent(line.lineItemId, () => _LineDraft(first));
  }

  ReceiptSuggestedProduct? _match(ReceiptSuggestionLine line, String id) =>
      _addable(line)
          .where((ReceiptSuggestedProduct m) => m.productId == id)
          .firstOrNull;

  Future<void> _submit(PriceReceiptSuggestions s) async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _error = null);
    final List<ReceiptPricePointInput> items = <ReceiptPricePointInput>[];
    for (final ReceiptSuggestionLine line in s.lines) {
      final _LineDraft? d = _drafts[line.lineItemId];
      final ReceiptSuggestedProduct? m = d == null
          ? null
          : _match(line, d.productId);
      if (d == null || !d.confirmed || m == null || m.alreadyAdded) {
        continue;
      }
      if (!isPositiveQuantity(d.quantity.text) ||
          !isPositiveQuantity(d.packSize.text)) {
        setState(() => _error = l10n.pbQuantityInvalid);
        return;
      }
      items.add(
        ReceiptPricePointInput(
          lineItemId: line.lineItemId,
          productId: d.productId,
          quantity: d.quantity.text.trim(),
          packSize: d.packSize.text.trim(),
          packUnit: ReceiptPricePointInputPackUnit.fromJson(d.packUnit),
        ),
      );
    }
    if (items.isEmpty) {
      setState(() => _error = l10n.pbReceiptNothingChosen);
      return;
    }
    final Map<String, Object?> body = ReceiptPricePointsInput(items: items)
        .toJson();
    try {
      final ReceiptPricePointsResult result = await ref
          .read(priceBookActionsProvider)
          .addReceiptPoints(
            widget.receiptId,
            items,
            key: _submission.keyFor(body),
          );
      _submission.reset();
      if (mounted) {
        setState(() => _added = result.points);
        showSnack(context, l10n.pbReceiptPricesAdded(result.points.length));
      }
    } on ApiException catch (error) {
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (mounted) {
        setState(() => _error = priceBookError(l10n, error));
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<PriceReceiptSuggestions> value = ref.watch(
      receiptPriceSuggestionsProvider(widget.receiptId),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.pbReceiptTitle)),
      body: PriceBookValueView<PriceReceiptSuggestions>(
        value: value,
        loadingLabel: l10n.pbLoadingSuggestions,
        onRetry: () =>
            ref.invalidate(receiptPriceSuggestionsProvider(widget.receiptId)),
        data: (PriceReceiptSuggestions s) {
          final List<PricePoint>? added = _added;
          if (added != null) {
            return _Added(
              points: added,
              unitOf: (String productId) {
                for (final ReceiptSuggestionLine l in s.lines) {
                  for (final ReceiptSuggestedProduct m in l.matches) {
                    if (m.productId == productId) {
                      return (name: m.name, unit: m.unit.json);
                    }
                  }
                }
                return (name: '', unit: '');
              },
            );
          }
          return _lines(s);
        },
      ),
    );
  }

  Widget _lines(PriceReceiptSuggestions s) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = numberLocaleOf(context, ref);
    final String? error = _error;
    final bool anyConfirmable = s.lines.any(
      (ReceiptSuggestionLine l) =>
          l.paid != null &&
          _addable(
            l,
          ).any((ReceiptSuggestedProduct m) => !m.alreadyAdded && !m.archived),
    );
    return ListView(
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.md, Insets.md, 96),
      children: <Widget>[
        Text(
          <String>[
            LocalDates.display(
              s.receiptDate,
              locale: Localizations.localeOf(context).toString(),
            ),
            if (s.store != null) s.store!.name,
            s.currency,
          ].join(' · '),
          style: theme.textTheme.titleSmall,
        ),
        const SizedBox(height: Insets.xs),
        Text(l10n.pbReceiptHelp, style: theme.textTheme.bodySmall),
        const SizedBox(height: Insets.md),
        if (s.lines.isEmpty)
          Text(
            l10n.pbReceiptNoLines,
            style: Theme.of(context).textTheme.bodyMedium?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        for (final ReceiptSuggestionLine line in s.lines)
          Card(
            child: Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: <Widget>[
                  Text(
                    line.description ??
                        l10n.pbReceiptLineUntitled(line.position),
                    style: theme.textTheme.titleSmall,
                  ),
                  Text(
                    <String>[
                      if (line.paid != null)
                        formatMoneyText(line.paid!, locale)
                      else
                        l10n.pbReceiptNoPrice,
                      if (line.quantity != null)
                        l10n.pbReceiptLineQty(line.quantity!),
                    ].join(' · '),
                    style: theme.textTheme.bodySmall,
                  ),
                  ..._lineBody(line),
                ],
              ),
            ),
          ),
        if (error != null) ...<Widget>[
          const SizedBox(height: Insets.md),
          NoticeBanner(tone: NoticeTone.error, message: error),
        ],
        if (anyConfirmable) ...<Widget>[
          const SizedBox(height: Insets.md),
          SubmitButton(
            label: l10n.pbReceiptAddPrices,
            onPressed: () => _submit(s),
          ),
        ],
      ],
    );
  }

  List<Widget> _lineBody(ReceiptSuggestionLine line) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final ReceiptTrackPrefill? track = line.track;
    if (line.matches.isEmpty) {
      if (track == null) {
        return <Widget>[];
      }
      return <Widget>[
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: TextButton.icon(
            // IDs only: the form reads the line's prefill itself.
            onPressed: () => context.push(
              AppRoutes.priceBookNewFromReceipt(
                receiptId: widget.receiptId,
                lineItemId: line.lineItemId,
              ),
            ),
            icon: const Icon(Icons.add),
            label: Text(l10n.pbTrackThisProduct),
          ),
        ),
      ];
    }
    // Fuel linked to a vehicle: only a fill-up (on the product's page)
    // counts it, so it can't be added here.
    final List<Widget> fillUps = <Widget>[
      for (final ReceiptSuggestedProduct m in line.matches)
        if (m.fillUpRequired && !m.alreadyAdded && !m.archived)
          Padding(
            padding: const EdgeInsets.only(top: Insets.xs),
            child: NoticeBanner(
              message: l10n.pbReceiptFillUpRequired,
              action: TextButton(
                // IDs only: the product's page opens its fill-up form.
                onPressed: () =>
                    context.push(AppRoutes.priceBookFill(m.productId)),
                child: Text(l10n.pbReceiptFillUpLink(m.name)),
              ),
            ),
          ),
    ];
    final List<ReceiptSuggestedProduct> addable = _addable(line);
    if (addable.isEmpty) {
      return fillUps;
    }
    final _LineDraft? d = _draftFor(line);
    final ReceiptSuggestedProduct? chosen = d == null
        ? addable.first
        : _match(line, d.productId);
    if (chosen == null) {
      return fillUps;
    }
    if (chosen.alreadyAdded) {
      return <Widget>[
        ...fillUps,
        const SizedBox(height: Insets.xs),
        ListTile(
          contentPadding: EdgeInsets.zero,
          leading: const Icon(Icons.check_circle_outline),
          title: Text(chosen.name),
          subtitle: Text(l10n.pbReceiptAlreadyAdded),
          onTap: () =>
              context.push(AppRoutes.priceBookProduct(chosen.productId)),
        ),
      ];
    }
    if (d == null) {
      return <Widget>[
        ...fillUps,
        Text(l10n.pbReceiptNoPriceHelp, style: theme.textTheme.bodySmall),
      ];
    }
    final List<String> packUnits = packUnitsFor(chosen.unit.json);
    final PriceExactAmount? preview = chosen.previewPerUnit;
    final bool suggestedValues =
        d.quantity.text.trim() == chosen.quantity &&
        d.packSize.text.trim() == chosen.pack.size &&
        d.packUnit == chosen.pack.unit.json;
    return <Widget>[
      ...fillUps,
      CheckboxListTile(
        contentPadding: EdgeInsets.zero,
        value: d.confirmed && !chosen.archived,
        onChanged: chosen.archived
            ? null
            : (bool? v) => setState(() => d.confirmed = v ?? false),
        title: Text(chosen.name),
        subtitle: Text(
          chosen.archived
              ? l10n.pbReceiptArchived
              : l10n.pbReceiptMatched(
                  matchTypeWord(l10n, chosen.matchType.json),
                  chosen.pattern,
                ),
        ),
      ),
      if (addable.length > 1)
        DropdownButtonFormField<String>(
          initialValue: d.productId,
          isExpanded: true,
          decoration: InputDecoration(labelText: l10n.pbReceiptProduct),
          items: <DropdownMenuItem<String>>[
            for (final ReceiptSuggestedProduct m in addable)
              DropdownMenuItem<String>(value: m.productId, child: Text(m.name)),
          ],
          onChanged: (String? id) {
            final ReceiptSuggestedProduct? m = id == null
                ? null
                : _match(line, id);
            if (m != null) {
              setState(() {
                d
                  ..productId = m.productId
                  ..confirmed = !m.alreadyAdded && !m.archived
                  ..packUnit = m.pack.unit.json;
                d.quantity.text = m.quantity;
                d.packSize.text = m.pack.size;
              });
            }
          },
        ),
      if (d.confirmed) ...<Widget>[
        const SizedBox(height: Insets.sm),
        Wrap(
          spacing: Insets.md,
          runSpacing: Insets.sm,
          children: <Widget>[
            ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 140),
              child: TextField(
                controller: d.quantity,
                keyboardType: const TextInputType.numberWithOptions(
                  decimal: true,
                ),
                onChanged: (_) => setState(() {}),
                decoration: InputDecoration(labelText: l10n.pbQuantityLabel),
              ),
            ),
            ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 160),
              child: TextField(
                controller: d.packSize,
                keyboardType: const TextInputType.numberWithOptions(
                  decimal: true,
                ),
                onChanged: (_) => setState(() {}),
                decoration: InputDecoration(labelText: l10n.pbPackSizeLabel),
              ),
            ),
            ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 160),
              child: DropdownButtonFormField<String>(
                key: ValueKey<String>('${line.lineItemId}-${d.productId}'),
                initialValue: d.packUnit,
                isExpanded: true,
                decoration: InputDecoration(labelText: l10n.pbPackUnitLabel),
                items: <DropdownMenuItem<String>>[
                  for (final String u in packUnits)
                    DropdownMenuItem<String>(
                      value: u,
                      child: Text(priceUnitWord(l10n, u)),
                    ),
                ],
                onChanged: packUnits.length < 2
                    ? null
                    : (String? u) =>
                          setState(() => d.packUnit = u ?? d.packUnit),
              ),
            ),
          ],
        ),
        if (preview != null && suggestedValues) ...<Widget>[
          const SizedBox(height: Insets.sm),
          Text(l10n.pbReceiptPreview, style: theme.textTheme.bodySmall),
          PerUnitPriceText(amount: preview, unit: chosen.unit.json),
        ] else
          Padding(
            padding: const EdgeInsets.only(top: Insets.sm),
            child: Text(
              l10n.pbReceiptPreviewAfterSave,
              style: theme.textTheme.bodySmall,
            ),
          ),
      ],
    ];
  }
}

class _Added extends ConsumerWidget {
  const _Added({required this.points, required this.unitOf});

  final List<PricePoint> points;
  final ({String name, String unit}) Function(String productId) unitOf;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = numberLocaleOf(context, ref);
    return ListView(
      padding: const EdgeInsets.all(Insets.md),
      children: <Widget>[
        Semantics(
          header: true,
          liveRegion: true,
          child: Text(
            l10n.pbReceiptPricesAdded(points.length),
            style: theme.textTheme.titleLarge,
          ),
        ),
        const SizedBox(height: Insets.md),
        for (final PricePoint p in points) ...<Widget>[
          Card(
            child: Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    unitOf(p.productId).name,
                    style: theme.textTheme.titleSmall,
                  ),
                  PerUnitPriceText(
                    amount: p.perUnit,
                    unit: unitOf(p.productId).unit,
                    style: theme.textTheme.titleMedium,
                  ),
                  Text(
                    perUnitFormula(
                      l10n,
                      p,
                      unitOf(p.productId).unit,
                      locale: locale,
                    ),
                    style: theme.textTheme.bodySmall,
                  ),
                  if (p.usual case final UsualPrice u) ...<Widget>[
                    const SizedBox(height: Insets.sm),
                    UsualPriceHint(
                      usual: u,
                      perUnit: p.perUnit,
                      unit: unitOf(p.productId).unit,
                    ),
                  ],
                  if (p.packChange case final PricePackChange c) ...<Widget>[
                    const SizedBox(height: Insets.sm),
                    PackChangeText(change: c),
                  ],
                  TextButton(
                    onPressed: () =>
                        context.push(AppRoutes.priceBookProduct(p.productId)),
                    child: Text(l10n.pbOpenProduct),
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: Insets.sm),
        ],
        FilledButton(
          onPressed: () => context.canPop()
              ? context.pop()
              : context.go(AppRoutes.priceBook),
          child: Text(l10n.pbDone),
        ),
      ],
    );
  }
}
