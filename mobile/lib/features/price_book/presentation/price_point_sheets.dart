import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selection_sheet.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/labels/presentation/label_pickers.dart';
import 'package:montra_mobile/features/price_book/application/price_book_providers.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_codes.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_display.dart';
import 'package:montra_mobile/features/price_book/presentation/price_book_widgets.dart';

/// Opens [child] as a scrollable bottom sheet.
Future<T?> showPriceBookSheet<T>(BuildContext context, Widget child) =>
    showModalBottomSheet<T>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (BuildContext sheetContext) => Padding(
        padding: EdgeInsets.only(
          bottom: MediaQuery.viewInsetsOf(sheetContext).bottom,
        ),
        child: child,
      ),
    );

/// Adds a price to [product] by hand ([seen] starts as a price check), or
/// changes [point]. After saving, the sheet shows what the server
/// computed: the per-unit price with its rounding and formula, and the
/// usual-price hint with the earlier points it used. Fuel linked to a
/// vehicle is bought only as a fill-up, so by hand it takes a price check;
/// [onRecordFill] (called after this sheet closes) opens the fill-up form.
Future<void> showPricePointSheet(
  BuildContext context, {
  required TrackedProductDetail product,
  bool seen = false,
  PricePoint? point,
  VoidCallback? onRecordFill,
}) => showPriceBookSheet<void>(
  context,
  _PricePointSheet(
    product: product,
    seen: seen,
    point: point,
    onRecordFill: onRecordFill,
  ),
);

/// The base currency of the signed-in user, if known.
String? baseCurrencyOf(WidgetRef ref) {
  final AuthState auth = ref.read(authControllerProvider);
  return auth is SignedIn ? auth.user.baseCurrency : null;
}

/// The product's latest currency, else the user's base currency.
String defaultCurrencyFor(WidgetRef ref, TrackedProductDetail product) =>
    product.latest?.perUnit.rounded.currency ??
    baseCurrencyOf(ref) ??
    (product.currencies.isEmpty ? 'INR' : product.currencies.first);

class _PricePointSheet extends ConsumerStatefulWidget {
  const _PricePointSheet({
    required this.product,
    required this.seen,
    this.point,
    this.onRecordFill,
  });

  final TrackedProductDetail product;
  final bool seen;
  final PricePoint? point;
  final VoidCallback? onRecordFill;

  @override
  ConsumerState<_PricePointSheet> createState() => _PricePointSheetState();
}

class _PricePointSheetState extends ConsumerState<_PricePointSheet> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _paid = TextEditingController();
  final TextEditingController _quantity = TextEditingController(text: '1');
  final TextEditingController _packSize = TextEditingController();
  final TextEditingController _mrp = TextEditingController();
  final TextEditingController _note = TextEditingController();
  final TextEditingController _odometer = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  late bool _seen =
      widget.point?.kind == PricePointKind.seen ||
      widget.seen ||
      (widget.point == null && takesFillsOnly(widget.product));
  late String _packUnit;
  late String _currency;
  MerchantChoice? _store;
  bool _storeCleared = false;
  String? _on;
  bool _fullTank = true;
  ServerFormErrors _errors = ServerFormErrors.none;
  bool _conflict = false;
  bool _busy = false;
  PricePoint? _saved;
  TrackedProductDetail? _savedProduct;

  static const Map<String, String> _fields = <String, String>{
    'paid': 'paid',
    'currency': 'paid',
    'quantity': 'quantity',
    'pack_size': 'packSize',
    'pack_unit': 'packSize',
    'store': 'store',
    'merchant_id': 'store',
    'observed_on': 'date',
    'mrp': 'mrp',
    'note': 'note',
    'kind': 'kind',
    'odometer_km': 'odometer',
    'full_tank': 'odometer',
  };

  bool get _editing => widget.point != null;

  bool get _fromTransaction => widget.point?.transactionId != null;

  bool get _isFill => widget.point?.fuel != null;

  /// Fuel linked to a vehicle: a new price, or a price check, stays a price
  /// check (a purchase is a fill-up).
  bool get _seenFuel =>
      takesFillsOnly(widget.product) &&
      (widget.point == null || widget.point!.kind == PricePointKind.seen);

  /// Only a price typed by hand switches between bought and a price check.
  bool get _kindFixed =>
      _isFill ||
      _seenFuel ||
      (widget.point != null && widget.point!.source != PricePointSource.manual);

  String get _unit => widget.product.unit.json;

  @override
  void initState() {
    super.initState();
    final PricePoint? p = widget.point;
    final TrackedProductDetail product = widget.product;
    if (p != null) {
      _paid.text = p.paid.amount;
      _currency = p.paid.currency;
      _quantity.text = p.quantity;
      _packSize.text = p.pack.size;
      _packUnit = p.pack.unit.json;
      _mrp.text = p.mrp?.amount ?? '';
      _note.text = p.note ?? '';
      _on = p.observedOn;
      if (p.store case final PriceStore s) {
        _store = MerchantChoice(id: s.merchantId, name: s.name);
      }
      if (p.fuel case final FuelDetails f) {
        _odometer.text = '${f.odometerKm}';
        _fullTank = f.fullTank;
      }
    } else {
      _packSize.text = product.defaultPack.size;
      _packUnit = product.defaultPack.unit.json;
      _currency = defaultCurrencyFor(ref, product);
    }
  }

  @override
  void dispose() {
    for (final TextEditingController c in <TextEditingController>[
      _paid,
      _quantity,
      _packSize,
      _mrp,
      _note,
      _odometer,
    ]) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _pickStore() async {
    final Picked<MerchantChoice>? picked = await showMerchantPicker(
      context,
      selectedId: _store?.id,
    );
    if (picked != null && mounted) {
      setState(() {
        _store = picked.value;
        _storeCleared = picked.value == null;
      });
    }
  }

  Future<void> _pickCurrency() async {
    final String? code = await showCurrencyPicker(context, selected: _currency);
    if (code != null && mounted) {
      setState(() => _currency = code);
    }
  }

  String? _money(TextEditingController c, {required bool required}) {
    if (!required && c.text.trim().isEmpty) {
      return '';
    }
    return readAmount(context, ref, c.text, currency: _currency).value;
  }

  Future<void> _submit() async {
    setState(() {
      _errors = ServerFormErrors.none;
      _conflict = false;
    });
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final String? paid = _fromTransaction ? '' : _money(_paid, required: true);
    final String? mrp = _money(_mrp, required: false);
    if (paid == null || mrp == null) {
      return;
    }
    setState(() => _busy = true);
    try {
      final PricePoint? p = widget.point;
      if (p == null) {
        await _add(paid, mrp);
      } else {
        await _update(p, paid, mrp);
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  Future<void> _add(String paid, String mrp) async {
    final AppLocalizations l10n = context.l10n;
    final MerchantChoice? store = _store;
    final PricePointInput input = PricePointInput(
      kind: _seen ? PricePointInputKind.seen : PricePointInputKind.bought,
      paid: paid,
      currency: _currency,
      quantity: _quantity.text.trim(),
      packSize: _packSize.text.trim(),
      packUnit: PricePointInputPackUnit.fromJson(_packUnit),
      merchantId: store?.id,
      store: store != null && store.id == null ? store.name : null,
      observedOn: _on,
      mrp: mrp.isEmpty ? null : mrp,
      note: _note.text.trim().isEmpty ? null : _note.text.trim(),
    );
    try {
      final PricePointResult result = await ref
          .read(trackedProductProvider(widget.product.id).notifier)
          .addPoint(input, key: _submission.keyFor(input.toJson()));
      _submission.reset();
      if (mounted) {
        setState(() {
          _saved = result.point;
          _savedProduct = result.product;
        });
      }
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      setState(
        () => _errors = priceBookFormErrors(l10n, error, fieldMap: _fields),
      );
    }
  }

  Future<void> _update(PricePoint p, String paid, String mrp) async {
    final AppLocalizations l10n = context.l10n;
    String? changed(String now, String was) => now != was ? now : null;
    final MerchantChoice? store = _store;
    final String? storeName = store == null
        ? (_storeCleared && p.store != null ? '' : null)
        : (store.name != p.store?.name ? store.name : null);
    final int? odometer = int.tryParse(_odometer.text.trim());
    final PricePointUpdate input = PricePointUpdate(
      version: p.version,
      kind: _seen != (p.kind == PricePointKind.seen)
          ? (_seen ? PricePointUpdateKind.seen : PricePointUpdateKind.bought)
          : null,
      paid: _fromTransaction ? null : changed(paid, p.paid.amount),
      quantity: changed(_quantity.text.trim(), p.quantity),
      packSize: changed(_packSize.text.trim(), p.pack.size),
      packUnit: _packUnit != p.pack.unit.json
          ? PricePointUpdatePackUnit.fromJson(_packUnit)
          : null,
      store: storeName,
      observedOn: _fromTransaction || _on == null
          ? null
          : changed(_on!, p.observedOn),
      mrp: changed(mrp, p.mrp?.amount ?? ''),
      note: changed(_note.text.trim(), p.note ?? ''),
      odometerKm: _isFill && odometer != p.fuel!.odometerKm ? odometer : null,
      fullTank: _isFill && _fullTank != p.fuel!.fullTank ? _fullTank : null,
    );
    final Map<String, Object?> json = input.toJson()..remove('version');
    if (json.isEmpty) {
      Navigator.of(context).pop();
      return;
    }
    try {
      final PricePointResult result = await ref
          .read(trackedProductProvider(widget.product.id).notifier)
          .updatePoint(p.id, input);
      if (mounted) {
        setState(() {
          _saved = result.point;
          _savedProduct = result.product;
        });
      }
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        ref.invalidate(trackedProductProvider(widget.product.id));
        setState(() => _conflict = true);
        return;
      }
      setState(
        () => _errors = priceBookFormErrors(l10n, error, fieldMap: _fields),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final PricePoint? saved = _saved;
    if (saved != null) {
      return PricePointResultView(
        point: saved,
        product: _savedProduct ?? widget.product,
        title: _editing ? l10n.pbPointSaved : l10n.pbPointAdded,
      );
    }
    final String? general = _errors.general;
    final List<String> packUnits = packUnitsFor(_unit);
    final String title = _editing
        ? l10n.pbEditPointTitle
        : _seen
        ? l10n.pbPriceCheckTitle
        : l10n.pbAddPriceTitle;
    return Form(
      key: _form,
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.lg),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Semantics(
              header: true,
              child: Text(title, style: Theme.of(context).textTheme.titleLarge),
            ),
            Text(widget.product.name),
            const SizedBox(height: Insets.md),
            if (_conflict) ...<Widget>[
              NoticeBanner(
                tone: NoticeTone.warning,
                message: l10n.pbPointConflict,
              ),
              const SizedBox(height: Insets.md),
            ],
            if (_fromTransaction) ...<Widget>[
              NoticeBanner(message: l10n.pbFromTransactionLocked),
              const SizedBox(height: Insets.md),
            ],
            if (_seenFuel && !_editing) ...<Widget>[
              NoticeBanner(
                title: l10n.pbFillsOnlyTitle,
                message: l10n.pbFillsOnlyBody(
                  widget.product.vehicleName ?? l10n.pbVehicleMissing,
                ),
                action: widget.onRecordFill == null
                    ? null
                    : TextButton(
                        onPressed: () {
                          Navigator.of(context).pop();
                          widget.onRecordFill!();
                        },
                        child: Text(l10n.pbRecordFillInstead),
                      ),
              ),
              const SizedBox(height: Insets.md),
            ],
            if (_seenFuel && _editing) ...<Widget>[
              Text(
                l10n.pbSeenFuelNote,
                style: Theme.of(context).textTheme.bodySmall,
              ),
              const SizedBox(height: Insets.sm),
            ],
            if (!_kindFixed)
              Semantics(
                container: true,
                label: l10n.pbKindLabel,
                child: SegmentedButton<bool>(
                  segments: <ButtonSegment<bool>>[
                    ButtonSegment<bool>(
                      value: false,
                      label: Text(l10n.pbKindBought),
                      icon: const Icon(Icons.circle, size: 14),
                    ),
                    ButtonSegment<bool>(
                      value: true,
                      label: Text(l10n.pbKindSeenShort),
                      icon: const Icon(Icons.radio_button_unchecked, size: 14),
                    ),
                  ],
                  selected: <bool>{_seen},
                  onSelectionChanged: (Set<bool> v) =>
                      setState(() => _seen = v.first),
                ),
              ),
            if (_seen) ...<Widget>[
              const SizedBox(height: Insets.sm),
              Text(
                l10n.pbSeenHelp,
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ],
            const SizedBox(height: Insets.md),
            AmountField(
              controller: _paid,
              label: _seen ? l10n.pbPaidSeenLabel : l10n.pbPaidLabel,
              currency: _currency,
              enabled: !_fromTransaction,
              helperText: _seen ? null : l10n.pbPaidHelp,
              errorText: _errors['paid'],
            ),
            if (!_editing)
              SelectorField(
                label: l10n.pbCurrencyLabel,
                icon: Icons.currency_exchange,
                value: _currency,
                helperText: l10n.pbCurrencyHelp,
                onTap: _pickCurrency,
              ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _quantity,
              keyboardType: const TextInputType.numberWithOptions(
                decimal: true,
              ),
              decoration: InputDecoration(
                labelText: l10n.pbQuantityLabel,
                helperText: l10n.pbQuantityHelp,
                errorText: _errors['quantity'],
              ),
              validator: (String? v) =>
                  isPositiveQuantity(v ?? '') ? null : l10n.pbQuantityInvalid,
            ),
            const SizedBox(height: Insets.md),
            Wrap(
              spacing: Insets.md,
              runSpacing: Insets.sm,
              children: <Widget>[
                ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 220),
                  child: TextFormField(
                    controller: _packSize,
                    keyboardType: const TextInputType.numberWithOptions(
                      decimal: true,
                    ),
                    decoration: InputDecoration(
                      labelText: _isFill
                          ? l10n.pbLitresLabel
                          : l10n.pbPackSizeLabel,
                      errorText: _errors['packSize'],
                    ),
                    validator: (String? v) => isPositiveQuantity(v ?? '')
                        ? null
                        : l10n.pbQuantityInvalid,
                  ),
                ),
                ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 200),
                  child: DropdownButtonFormField<String>(
                    initialValue: _packUnit,
                    isExpanded: true,
                    decoration: InputDecoration(
                      labelText: l10n.pbPackUnitLabel,
                    ),
                    items: <DropdownMenuItem<String>>[
                      for (final String u in packUnits)
                        DropdownMenuItem<String>(
                          value: u,
                          child: Text(priceUnitWord(l10n, u)),
                        ),
                    ],
                    onChanged: packUnits.length < 2 || _isFill
                        ? null
                        : (String? u) =>
                              setState(() => _packUnit = u ?? _packUnit),
                  ),
                ),
              ],
            ),
            const SizedBox(height: Insets.md),
            SelectorField(
              label: l10n.pbStoreLabel,
              icon: Icons.storefront_outlined,
              value: _store?.name,
              placeholder: l10n.pbStoreNone,
              errorText: _errors['store'],
              enabled: !_fromTransaction,
              onTap: _pickStore,
              onClear: _store == null
                  ? null
                  : () => setState(() {
                      _store = null;
                      _storeCleared = true;
                    }),
            ),
            const SizedBox(height: Insets.md),
            DateSelectorField(
              label: l10n.pbDateLabel,
              value: _on,
              emptyLabel: l10n.dateToday,
              errorText: _errors['date'],
              enabled: !_fromTransaction,
              lastDate: DateTime.now(),
              onChanged: (String? d) => setState(() => _on = d),
            ),
            if (_isFill) ...<Widget>[
              const SizedBox(height: Insets.md),
              TextFormField(
                controller: _odometer,
                keyboardType: TextInputType.number,
                decoration: InputDecoration(
                  labelText: l10n.pbOdometerLabel,
                  errorText: _errors['odometer'],
                ),
                validator: (String? v) {
                  final int? n = int.tryParse((v ?? '').trim());
                  return n == null || n < 0 ? l10n.pbWholeKm : null;
                },
              ),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                value: _fullTank,
                onChanged: (bool v) => setState(() => _fullTank = v),
                title: Text(l10n.pbFullTank),
                subtitle: Text(l10n.pbFullTankHelp),
              ),
            ],
            const SizedBox(height: Insets.md),
            AmountField(
              controller: _mrp,
              label: l10n.pbMrpLabel,
              currency: _currency,
              isRequired: false,
              helperText: l10n.pbMrpHelp,
              errorText: _errors['mrp'],
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _note,
              maxLength: 300,
              decoration: InputDecoration(
                labelText: l10n.pbNoteLabel,
                errorText: _errors['note'],
              ),
            ),
            if (general != null) ...<Widget>[
              const SizedBox(height: Insets.md),
              NoticeBanner(
                tone: NoticeTone.error,
                message: general,
                requestId: _errors.requestId,
              ),
            ],
            const SizedBox(height: Insets.md),
            SubmitButton(
              label: _editing ? l10n.pbSave : l10n.pbSavePrice,
              busy: _busy,
              onPressed: _submit,
            ),
            TextButton(
              onPressed: () => Navigator.of(context).pop(),
              child: Text(l10n.actionCancel),
            ),
          ],
        ),
      ),
    );
  }
}

/// What the server computed for a saved point: per-unit price (rounding
/// shown), the formula from the stored values, the usual-price hint and a
/// pack-size change at the same store.
class PricePointResultView extends ConsumerWidget {
  /// Creates the view.
  const PricePointResultView({
    required this.point,
    required this.product,
    required this.title,
    this.totalExact,
    super.key,
  });

  /// The saved point.
  final PricePoint point;

  /// The product it belongs to.
  final TrackedProductDetail product;

  /// Heading ("Price added").
  final String title;

  /// For a fill-up entered with a price per litre: litres × price before
  /// rounding.
  final PriceExactAmount? totalExact;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = numberLocaleOf(context, ref);
    final String unit = product.unit.json;
    final UsualPrice? usual = point.usual;
    final PricePackChange? pack = point.packChange;
    final PriceExactAmount? total = totalExact;
    final Money? perLitre = point.fuel?.pricePerLitre;
    return SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.lg),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Semantics(
            header: true,
            liveRegion: true,
            child: Text(title, style: theme.textTheme.titleLarge),
          ),
          Text(product.name),
          const SizedBox(height: Insets.md),
          if (point.kind == PricePointKind.seen) ...<Widget>[
            const PointKindLabel(seen: true),
            const SizedBox(height: Insets.sm),
          ],
          PerUnitPriceText(
            amount: point.perUnit,
            unit: unit,
            style: theme.textTheme.headlineSmall,
          ),
          const SizedBox(height: Insets.xs),
          Text(
            perUnitFormula(l10n, point, unit, locale: locale),
            style: theme.textTheme.bodySmall,
          ),
          if (total != null && perLitre != null) ...<Widget>[
            const SizedBox(height: Insets.sm),
            Text(
              l10n.pbFillTotalFormula(
                point.pack.size,
                formatMoneyText(perLitre, locale),
                total.decimal,
                formatMoneyText(point.paid, locale),
              ),
              style: theme.textTheme.bodySmall,
            ),
          ],
          const SizedBox(height: Insets.md),
          if (usual != null)
            UsualPriceHint(usual: usual, perUnit: point.perUnit, unit: unit)
          else if (point.kind == PricePointKind.bought)
            Text(l10n.pbHintNotYet, style: theme.textTheme.bodySmall),
          if (pack != null) ...<Widget>[
            const SizedBox(height: Insets.md),
            PackChangeText(change: pack),
          ],
          const SizedBox(height: Insets.lg),
          FilledButton(
            onPressed: () => Navigator.of(context).pop(),
            child: Text(l10n.pbDone),
          ),
        ],
      ),
    );
  }
}

/// Records a fuel fill-up of [product]: litres, the price per litre or the
/// total, the odometer reading and whether the tank was filled to full.
/// After saving it shows the per-litre price, the hint and how the total
/// was rounded.
Future<void> showFuelFillSheet(
  BuildContext context, {
  required TrackedProductDetail product,
}) => showPriceBookSheet<void>(context, _FuelFillSheet(product: product));

class _FuelFillSheet extends ConsumerStatefulWidget {
  const _FuelFillSheet({required this.product});

  final TrackedProductDetail product;

  @override
  ConsumerState<_FuelFillSheet> createState() => _FuelFillSheetState();
}

class _FuelFillSheetState extends ConsumerState<_FuelFillSheet> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _litres = TextEditingController();
  final TextEditingController _amount = TextEditingController();
  final TextEditingController _odometer = TextEditingController();
  final TextEditingController _note = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  bool _perLitre = true;
  bool _fullTank = true;
  late String _currency = defaultCurrencyFor(ref, widget.product);
  MerchantChoice? _store;
  String? _on;
  ServerFormErrors _errors = ServerFormErrors.none;
  bool _busy = false;
  FuelFillResult? _result;

  static const Map<String, String> _fields = <String, String>{
    'litres': 'litres',
    'price_per_litre': 'amount',
    'total': 'amount',
    'currency': 'amount',
    'odometer_km': 'odometer',
    'full_tank': 'odometer',
    'observed_on': 'date',
    'store': 'store',
    'merchant_id': 'store',
    'note': 'note',
  };

  @override
  void dispose() {
    for (final TextEditingController c in <TextEditingController>[
      _litres,
      _amount,
      _odometer,
      _note,
    ]) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _pickStore() async {
    final Picked<MerchantChoice>? picked = await showMerchantPicker(
      context,
      selectedId: _store?.id,
    );
    if (picked != null && mounted) {
      setState(() => _store = picked.value);
    }
  }

  Future<void> _pickCurrency() async {
    final String? code = await showCurrencyPicker(context, selected: _currency);
    if (code != null && mounted) {
      setState(() => _currency = code);
    }
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _errors = ServerFormErrors.none);
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final String? amount = readAmount(
      context,
      ref,
      _amount.text,
      currency: _currency,
    ).value;
    if (amount == null) {
      return;
    }
    final MerchantChoice? store = _store;
    final FuelFillInput input = FuelFillInput(
      litres: _litres.text.trim(),
      pricePerLitre: _perLitre ? amount : null,
      total: _perLitre ? null : amount,
      currency: _currency,
      odometerKm: int.parse(_odometer.text.trim()),
      fullTank: _fullTank,
      observedOn: _on,
      merchantId: store?.id,
      store: store != null && store.id == null ? store.name : null,
      note: _note.text.trim().isEmpty ? null : _note.text.trim(),
    );
    setState(() => _busy = true);
    try {
      final FuelFillResult result = await ref
          .read(trackedProductProvider(widget.product.id).notifier)
          .addFill(input, key: _submission.keyFor(input.toJson()));
      _submission.reset();
      if (mounted) {
        setState(() => _result = result);
      }
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      setState(
        () => _errors = priceBookFormErrors(l10n, error, fieldMap: _fields),
      );
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final FuelFillResult? result = _result;
    if (result != null) {
      return PricePointResultView(
        point: result.point,
        product: result.product,
        title: l10n.pbFillAdded,
        totalExact: result.totalExact,
      );
    }
    final String? general = _errors.general;
    return Form(
      key: _form,
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.lg),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Semantics(
              header: true,
              child: Text(
                l10n.pbAddFillTitle,
                style: Theme.of(context).textTheme.titleLarge,
              ),
            ),
            Text(
              <String>[
                widget.product.name,
                if (widget.product.vehicleName != null)
                  widget.product.vehicleName!,
              ].join(' · '),
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _litres,
              autofocus: true,
              keyboardType: const TextInputType.numberWithOptions(
                decimal: true,
              ),
              decoration: InputDecoration(
                labelText: l10n.pbLitresLabel,
                errorText: _errors['litres'],
              ),
              validator: (String? v) =>
                  isPositiveQuantity(v ?? '') ? null : l10n.pbQuantityInvalid,
            ),
            const SizedBox(height: Insets.md),
            Semantics(
              container: true,
              label: l10n.pbFillPriceMode,
              child: SegmentedButton<bool>(
                segments: <ButtonSegment<bool>>[
                  ButtonSegment<bool>(
                    value: true,
                    label: Text(l10n.pbFillPerLitre),
                  ),
                  ButtonSegment<bool>(
                    value: false,
                    label: Text(l10n.pbFillTotal),
                  ),
                ],
                selected: <bool>{_perLitre},
                onSelectionChanged: (Set<bool> v) =>
                    setState(() => _perLitre = v.first),
              ),
            ),
            const SizedBox(height: Insets.md),
            AmountField(
              controller: _amount,
              label: _perLitre ? l10n.pbFillPerLitre : l10n.pbFillTotal,
              currency: _currency,
              helperText: _perLitre ? l10n.pbFillPerLitreHelp : null,
              errorText: _errors['amount'],
            ),
            SelectorField(
              label: l10n.pbCurrencyLabel,
              icon: Icons.currency_exchange,
              value: _currency,
              onTap: _pickCurrency,
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _odometer,
              keyboardType: TextInputType.number,
              decoration: InputDecoration(
                labelText: l10n.pbOdometerLabel,
                helperText: l10n.pbOdometerHelp,
                helperMaxLines: 3,
                errorText: _errors['odometer'],
              ),
              validator: (String? v) {
                final int? n = int.tryParse((v ?? '').trim());
                return n == null || n < 0 ? l10n.pbWholeKm : null;
              },
            ),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              value: _fullTank,
              onChanged: (bool v) => setState(() => _fullTank = v),
              title: Text(l10n.pbFullTank),
              subtitle: Text(l10n.pbFullTankHelp),
            ),
            DateSelectorField(
              label: l10n.pbDateLabel,
              value: _on,
              emptyLabel: l10n.dateToday,
              errorText: _errors['date'],
              lastDate: DateTime.now(),
              onChanged: (String? d) => setState(() => _on = d),
            ),
            const SizedBox(height: Insets.md),
            SelectorField(
              label: l10n.pbStoreLabel,
              icon: Icons.local_gas_station_outlined,
              value: _store?.name,
              placeholder: l10n.pbStoreNone,
              errorText: _errors['store'],
              onTap: _pickStore,
              onClear: _store == null
                  ? null
                  : () => setState(() => _store = null),
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _note,
              maxLength: 300,
              decoration: InputDecoration(
                labelText: l10n.pbNoteLabel,
                errorText: _errors['note'],
              ),
            ),
            if (general != null) ...<Widget>[
              const SizedBox(height: Insets.md),
              NoticeBanner(
                tone: NoticeTone.error,
                message: general,
                requestId: _errors.requestId,
              ),
            ],
            const SizedBox(height: Insets.md),
            SubmitButton(
              label: l10n.pbSaveFill,
              busy: _busy,
              onPressed: _submit,
            ),
            TextButton(
              onPressed: () => Navigator.of(context).pop(),
              child: Text(l10n.actionCancel),
            ),
          ],
        ),
      ),
    );
  }
}
