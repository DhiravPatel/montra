import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selection_sheet.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/labels/presentation/label_pickers.dart';
import 'package:montra_mobile/features/price_book/application/price_book_providers.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_codes.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_display.dart';
import 'package:montra_mobile/features/price_book/presentation/price_book_widgets.dart';

/// What "Track this product" on a receipt line fills in: the line's text
/// as the name and an `equals` capture rule at the receipt's store.
typedef ProductPrefill = ({
  String? name,
  String? pattern,
  String? matchType,
  String? merchantId,
  String? merchantName,
});

/// The "Track this product" values of [track] (a receipt line with no
/// match): its name and capture rule, the rule's merchant named after the
/// receipt's [store] when it is that store.
ProductPrefill productPrefillOf(ReceiptTrackPrefill track, PriceStore? store) {
  final String? merchantId = track.captureRule.merchantIds?.firstOrNull;
  return (
    name: track.name,
    pattern: track.captureRule.pattern,
    matchType: track.captureRule.matchType.json,
    merchantId: merchantId,
    merchantName: merchantId != null && store?.merchantId == merchantId
        ? store?.name
        : null,
  );
}

/// Adds a tracked product (with an `Idempotency-Key`), optionally
/// pre-filled from a receipt line ([receiptId] and [lineItemId]: the line's
/// `track` prefill from the receipt's suggestions), or edits one when
/// [productId] is given (the whole product is replaced, with its
/// `version`). The unit is locked once the product has prices; fuel mode
/// needs the unit L and a vehicle from Things I Own measured in km.
class ProductFormScreen extends ConsumerWidget {
  /// Creates the form.
  const ProductFormScreen({
    this.productId,
    this.receiptId,
    this.lineItemId,
    super.key,
  });

  /// The product to edit, or null to add one.
  final String? productId;

  /// "Track this product": the reviewed receipt of [lineItemId].
  final String? receiptId;

  /// The line of [receiptId] whose name and capture rule fill in the form.
  final String? lineItemId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String? id = productId;
    if (id == null) {
      final String? receipt = receiptId;
      final String? line = lineItemId;
      if (receipt == null || line == null) {
        return const _ProductForm();
      }
      return _FromReceiptLine(receiptId: receipt, lineItemId: line);
    }
    final AsyncValue<TrackedProductDetail> product = ref.watch(
      trackedProductProvider(id),
    );
    final TrackedProductDetail? d = product.value;
    if (d != null) {
      return _ProductForm(original: d);
    }
    return Scaffold(
      appBar: AppBar(title: Text(l10n.pbEditTitle)),
      body: PriceBookValueView<TrackedProductDetail>(
        value: product,
        onRetry: () => ref.invalidate(trackedProductProvider(id)),
        data: (_) => const SizedBox.shrink(),
      ),
    );
  }
}

/// Loads the receipt's suggestions, then the form filled in from the line's
/// `track` prefill (or by hand, saying so, when the line can't start a
/// product). An unreviewed or unknown receipt says it can't fill in a
/// product and offers the form by hand.
class _FromReceiptLine extends ConsumerWidget {
  const _FromReceiptLine({required this.receiptId, required this.lineItemId});

  final String receiptId;
  final String lineItemId;

  static bool _unusable(Object? error) =>
      error is ApiException &&
      (error.code == ErrorObjectCode.notFound ||
          error.code == ErrorObjectCode.domainRuleViolation ||
          error.details.any(
            (Detail d) =>
                d.code == 'receipt_not_reviewed' ||
                d.code == 'receipt_incomplete',
          ));

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<PriceReceiptSuggestions> value = ref.watch(
      receiptPriceSuggestionsProvider(receiptId),
    );
    final PriceReceiptSuggestions? s = value.value;
    if (s != null) {
      final ReceiptTrackPrefill? track = s.lines
          .where((ReceiptSuggestionLine l) => l.lineItemId == lineItemId)
          .firstOrNull
          ?.track;
      return _ProductForm(
        key: ValueKey<String>('line:$lineItemId:${track != null}'),
        prefill: track == null ? null : productPrefillOf(track, s.store),
        lineUnavailable: track == null,
      );
    }
    final Widget body;
    if (value.hasError && !value.isLoading && _unusable(value.error)) {
      body = MessageStateView(
        icon: Icons.receipt_long_outlined,
        title: l10n.pbNewSourceUnusable,
        body: l10n.pbNewSourceUnusableBody,
        action: FilledButton(
          onPressed: () => context.pushReplacement(AppRoutes.priceBookNew),
          child: Text(l10n.pbNewByHand),
        ),
      );
    } else {
      body = AsyncValueView<PriceReceiptSuggestions>(
        value: value,
        loadingLabel: l10n.pbNewPrefillLoading,
        onRetry: () =>
            ref.invalidate(receiptPriceSuggestionsProvider(receiptId)),
        data: (_) => const SizedBox.shrink(),
      );
    }
    return Scaffold(
      appBar: AppBar(title: Text(l10n.pbNewTitle)),
      body: body,
    );
  }
}

/// One capture rule as edited in the form.
class _RuleDraft {
  _RuleDraft({
    this.matchType = 'contains',
    String pattern = '',
    List<MerchantChoice>? merchants,
  }) : pattern = TextEditingController(text: pattern),
       merchants = merchants ?? <MerchantChoice>[];

  String matchType;
  final TextEditingController pattern;
  final List<MerchantChoice> merchants;
}

class _ProductForm extends ConsumerStatefulWidget {
  const _ProductForm({
    this.original,
    this.prefill,
    this.lineUnavailable = false,
    super.key,
  });

  final TrackedProductDetail? original;
  final ProductPrefill? prefill;

  /// The receipt line can't start a product (it may already match one).
  final bool lineUnavailable;

  @override
  ConsumerState<_ProductForm> createState() => _ProductFormState();
}

class _ProductFormState extends ConsumerState<_ProductForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _name = TextEditingController();
  final TextEditingController _group = TextEditingController();
  final TextEditingController _packSize = TextEditingController(text: '1');
  final TextEditingController _notes = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  final List<_RuleDraft> _rules = <_RuleDraft>[];
  String _unit = 'piece';
  String _packUnit = 'piece';
  bool _fuel = false;
  String? _vehicleId;
  String? _vehicleName;
  ServerFormErrors _errors = ServerFormErrors.none;
  bool _conflictReloaded = false;
  bool _busy = false;

  static const int _maxRules = 10;

  static const Map<String, String> _fields = <String, String>{
    'name': 'name',
    'group': 'group',
    'unit': 'unit',
    'default_pack_size': 'packSize',
    'default_pack_unit': 'packSize',
    'notes': 'notes',
    'is_fuel': 'fuel',
    'vehicle_item_id': 'vehicle',
    'capture_rules': 'rules',
  };

  bool get _editing => widget.original != null;

  bool get _unitLocked => widget.original?.unitLocked ?? false;

  @override
  void initState() {
    super.initState();
    final TrackedProductDetail? o = widget.original;
    if (o != null) {
      _load(o);
      return;
    }
    final ProductPrefill? p = widget.prefill;
    if (p != null) {
      _name.text = p.name ?? '';
      if ((p.pattern ?? '').isNotEmpty) {
        _rules.add(
          _RuleDraft(
            matchType: p.matchType ?? 'equals',
            pattern: p.pattern!,
            merchants: <MerchantChoice>[
              if (p.merchantId != null)
                MerchantChoice(
                  id: p.merchantId,
                  name: p.merchantName ?? p.merchantId!,
                ),
            ],
          ),
        );
      }
    }
  }

  @override
  void didUpdateWidget(covariant _ProductForm oldWidget) {
    super.didUpdateWidget(oldWidget);
    final TrackedProductDetail? next = widget.original;
    if (next != null && next.version != oldWidget.original?.version) {
      _load(next);
    }
  }

  void _load(TrackedProductDetail o) {
    _name.text = o.name;
    _group.text = o.group ?? '';
    _notes.text = o.notes ?? '';
    _unit = o.unit.json;
    _packSize.text = o.defaultPack.size;
    _packUnit = o.defaultPack.unit.json;
    _fuel = o.isFuel;
    _vehicleId = o.vehicleItemId;
    _vehicleName = o.vehicleName;
    for (final _RuleDraft r in _rules) {
      r.pattern.dispose();
    }
    _rules
      ..clear()
      ..addAll(<_RuleDraft>[
        for (final PriceCaptureRule r in o.captureRules)
          _RuleDraft(
            matchType: r.matchType.json,
            pattern: r.pattern,
            merchants: <MerchantChoice>[
              for (int i = 0; i < r.merchantIds.length; i++)
                MerchantChoice(
                  id: r.merchantIds[i],
                  name: i < r.merchantNames.length
                      ? r.merchantNames[i]
                      : r.merchantIds[i],
                ),
            ],
          ),
      ]);
  }

  @override
  void dispose() {
    _name.dispose();
    _group.dispose();
    _packSize.dispose();
    _notes.dispose();
    for (final _RuleDraft r in _rules) {
      r.pattern.dispose();
    }
    super.dispose();
  }

  String? _trimmed(TextEditingController c) {
    final String v = c.text.trim();
    return v.isEmpty ? null : v;
  }

  void _setUnit(String unit) {
    setState(() {
      _unit = unit;
      if (!packUnitsFor(unit).contains(_packUnit)) {
        _packUnit = unit;
      }
    });
  }

  void _setFuel(bool on) {
    setState(() {
      _fuel = on;
      if (on && !_unitLocked && _unit != 'L') {
        _unit = 'L';
        _packUnit = 'L';
      }
      if (!on) {
        _vehicleId = null;
        _vehicleName = null;
      }
    });
  }

  Future<void> _pickVehicle() async {
    final Picked<FuelVehicle>? picked =
        await showSingleSelection<FuelVehicle, FuelVehicle>(
          context,
          title: context.l10n.pbVehicleLabel,
          source: fuelVehiclesProvider,
          onRetry: (WidgetRef ref) => ref.invalidate(fuelVehiclesProvider),
          items: (BuildContext context, List<FuelVehicle> vehicles) =>
              <SelectionItem<FuelVehicle>>[
                for (final FuelVehicle v in vehicles)
                  if (v.eligible || v.itemId == _vehicleId)
                    SelectionItem<FuelVehicle>(
                      id: v.itemId,
                      value: v,
                      label: v.name,
                      subtitle: v.eligible
                          ? context.l10n.pbVehicleFills(v.fills)
                          : context.l10n.pbVehicleNotEligible,
                    ),
              ],
          selectedId: _vehicleId,
          emptyText: context.l10n.pbVehicleNone,
        );
    if (picked != null && mounted) {
      setState(() {
        _vehicleId = picked.value?.itemId;
        _vehicleName = picked.value?.name;
      });
    }
  }

  Future<void> _addMerchant(_RuleDraft rule) async {
    final Picked<MerchantChoice>? picked = await showMerchantPicker(
      context,
      allowCreate: false,
      allowNone: false,
    );
    final MerchantChoice? m = picked?.value;
    if (m != null && m.id != null && mounted) {
      setState(() {
        if (!rule.merchants.any((MerchantChoice x) => x.id == m.id)) {
          rule.merchants.add(m);
        }
      });
    }
  }

  List<PriceCaptureRuleInput> _ruleInputs() => <PriceCaptureRuleInput>[
    for (final _RuleDraft r in _rules)
      if (r.pattern.text.trim().isNotEmpty)
        PriceCaptureRuleInput(
          matchType: PriceCaptureRuleInputMatchType.fromJson(r.matchType),
          pattern: r.pattern.text.trim(),
          merchantIds: <String>[
            for (final MerchantChoice m in r.merchants) ?m.id,
          ],
        ),
  ];

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _errors = ServerFormErrors.none;
      _conflictReloaded = false;
    });
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    if (_fuel && _vehicleId == null) {
      setState(
        () => _errors = ServerFormErrors(
          fields: <String, String>{'vehicle': l10n.pbVehicleRequired},
        ),
      );
      return;
    }
    setState(() => _busy = true);
    try {
      final TrackedProductDetail? o = widget.original;
      if (o == null) {
        await _create();
      } else {
        await _save(o);
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  Future<void> _create() async {
    final AppLocalizations l10n = context.l10n;
    final TrackedProductInput input = TrackedProductInput(
      name: _name.text.trim(),
      group: _trimmed(_group),
      unit: TrackedProductInputUnit.fromJson(_unit),
      defaultPackSize: _packSize.text.trim(),
      defaultPackUnit: TrackedProductInputDefaultPackUnit.fromJson(_packUnit),
      notes: _trimmed(_notes),
      isFuel: _fuel ? true : null,
      vehicleItemId: _fuel ? _vehicleId : null,
      captureRules: _ruleInputs(),
    );
    try {
      final TrackedProductDetail saved = await ref
          .read(priceBookActionsProvider)
          .createProduct(input, key: _submission.keyFor(input.toJson()));
      _submission.reset();
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.pbCreated);
      context.pushReplacement(AppRoutes.priceBookProduct(saved.id));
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

  Future<void> _save(TrackedProductDetail o) async {
    final AppLocalizations l10n = context.l10n;
    try {
      await ref
          .read(trackedProductProvider(o.id).notifier)
          .save(
            (int version) => TrackedProductUpdate(
              version: version,
              name: _name.text.trim(),
              group: _trimmed(_group) ?? '',
              unit: TrackedProductUpdateUnit.fromJson(_unit),
              defaultPackSize: _packSize.text.trim(),
              defaultPackUnit: TrackedProductUpdateDefaultPackUnit.fromJson(
                _packUnit,
              ),
              notes: _trimmed(_notes) ?? '',
              isFuel: _fuel,
              vehicleItemId: _fuel ? _vehicleId : null,
              captureRules: _ruleInputs(),
            ),
          );
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.pbSaved);
      if (context.canPop()) {
        context.pop();
      } else {
        context.go(AppRoutes.priceBookProduct(o.id));
      }
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        ref.invalidate(trackedProductProvider(o.id));
        setState(() => _conflictReloaded = true);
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
    final String? general = _errors.general;
    final List<String> packUnits = packUnitsFor(_unit);
    return Scaffold(
      appBar: AppBar(
        title: Text(_editing ? l10n.pbEditTitle : l10n.pbNewTitle),
      ),
      body: Form(
        key: _form,
        child: ScrollableContent(
          children: <Widget>[
            if (_conflictReloaded) ...<Widget>[
              NoticeBanner(
                tone: NoticeTone.warning,
                message: l10n.versionConflictReloaded,
              ),
              const SizedBox(height: Insets.md),
            ],
            if (widget.prefill != null) ...<Widget>[
              NoticeBanner(message: l10n.pbFromReceiptLine),
              const SizedBox(height: Insets.md),
            ],
            if (widget.lineUnavailable) ...<Widget>[
              NoticeBanner(message: l10n.pbNewLineUnavailable),
              const SizedBox(height: Insets.md),
            ],
            TextFormField(
              controller: _name,
              maxLength: 120,
              textCapitalization: TextCapitalization.sentences,
              decoration: InputDecoration(
                labelText: l10n.pbNameLabel,
                hintText: l10n.pbNameHint,
                errorText: _errors['name'],
              ),
              validator: (String? v) =>
                  (v ?? '').trim().isEmpty ? l10n.validationRequired : null,
            ),
            const SizedBox(height: Insets.sm),
            TextFormField(
              controller: _group,
              maxLength: 60,
              textCapitalization: TextCapitalization.sentences,
              decoration: InputDecoration(
                labelText: l10n.pbGroupLabel,
                hintText: l10n.pbGroupHint,
                helperText: l10n.pbGroupHelp,
                helperMaxLines: 3,
                errorText: _errors['group'],
              ),
            ),
            const SizedBox(height: Insets.md),
            DropdownButtonFormField<String>(
              key: ValueKey<String>('unit-$_unit-$_fuel'),
              initialValue: _unit,
              isExpanded: true,
              decoration: InputDecoration(
                labelText: l10n.pbUnitLabel,
                helperText: _unitLocked
                    ? l10n.pbUnitLockedHelp
                    : _fuel
                    ? l10n.pbFuelUnitHelp
                    : null,
                helperMaxLines: 3,
                errorText: _errors['unit'],
              ),
              items: <DropdownMenuItem<String>>[
                for (final String u in priceUnits)
                  DropdownMenuItem<String>(
                    value: u,
                    child: Text(priceUnitWord(l10n, u)),
                  ),
              ],
              onChanged: _unitLocked || _fuel
                  ? null
                  : (String? u) {
                      if (u != null) {
                        _setUnit(u);
                      }
                    },
            ),
            const SizedBox(height: Insets.md),
            Wrap(
              spacing: Insets.md,
              runSpacing: Insets.sm,
              crossAxisAlignment: WrapCrossAlignment.end,
              children: <Widget>[
                ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 240),
                  child: TextFormField(
                    controller: _packSize,
                    keyboardType: const TextInputType.numberWithOptions(
                      decimal: true,
                    ),
                    decoration: InputDecoration(
                      labelText: l10n.pbDefaultPackLabel,
                      helperText: l10n.pbDefaultPackHelp,
                      helperMaxLines: 3,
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
                    key: ValueKey<String>('pack-$_unit-$_packUnit'),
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
                    onChanged: packUnits.length < 2
                        ? null
                        : (String? u) => setState(() => _packUnit = u ?? _unit),
                  ),
                ),
              ],
            ),
            const SizedBox(height: Insets.md),
            FormSectionHeader(l10n.pbFuelSection),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              value: _fuel,
              onChanged: (_unitLocked && _unit != 'L') ? null : _setFuel,
              title: Text(l10n.pbFuelMode),
              subtitle: Text(
                _errors['fuel'] ??
                    ((_unitLocked && _unit != 'L')
                        ? l10n.pbFuelNeedsLitres
                        : l10n.pbFuelModeHelp),
              ),
            ),
            if (_fuel) ...<Widget>[
              SelectorField(
                label: l10n.pbVehicleLabel,
                icon: Icons.directions_car_outlined,
                value: _vehicleName,
                placeholder: l10n.pbVehiclePlaceholder,
                helperText: l10n.pbVehicleHelp,
                errorText: _errors['vehicle'],
                onTap: _pickVehicle,
              ),
            ],
            const SizedBox(height: Insets.md),
            FormSectionHeader(l10n.pbRulesSection),
            Text(
              l10n.pbRulesHelp,
              style: Theme.of(context).textTheme.bodySmall,
            ),
            if (_errors['rules'] case final String e)
              Padding(
                padding: const EdgeInsets.only(top: Insets.xs),
                child: Text(
                  e,
                  style: TextStyle(color: Theme.of(context).colorScheme.error),
                ),
              ),
            for (int i = 0; i < _rules.length; i++)
              _RuleEditor(
                index: i,
                rule: _rules[i],
                onChanged: () => setState(() {}),
                onAddMerchant: () => _addMerchant(_rules[i]),
                onRemove: () => setState(() {
                  _rules.removeAt(i).pattern.dispose();
                }),
              ),
            if (_rules.length < _maxRules)
              Align(
                alignment: AlignmentDirectional.centerStart,
                child: TextButton.icon(
                  onPressed: () => setState(() => _rules.add(_RuleDraft())),
                  icon: const Icon(Icons.add),
                  label: Text(l10n.pbRuleAdd),
                ),
              ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _notes,
              maxLength: 500,
              maxLines: 3,
              minLines: 1,
              decoration: InputDecoration(
                labelText: l10n.pbNotesLabel,
                errorText: _errors['notes'],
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
            const SizedBox(height: Insets.lg),
            SubmitButton(
              label: _editing ? l10n.pbSave : l10n.pbCreate,
              busy: _busy,
              onPressed: _submit,
            ),
            const SizedBox(height: Insets.lg),
          ],
        ),
      ),
    );
  }
}

class _RuleEditor extends StatelessWidget {
  const _RuleEditor({
    required this.index,
    required this.rule,
    required this.onChanged,
    required this.onAddMerchant,
    required this.onRemove,
  });

  final int index;
  final _RuleDraft rule;
  final VoidCallback onChanged;
  final VoidCallback onAddMerchant;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Card(
      margin: const EdgeInsets.only(top: Insets.sm),
      child: Padding(
        padding: const EdgeInsets.all(Insets.sm),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Row(
              children: <Widget>[
                Expanded(
                  child: Semantics(
                    header: true,
                    child: Text(
                      l10n.pbRuleTitle(index + 1),
                      style: Theme.of(context).textTheme.titleSmall,
                    ),
                  ),
                ),
                IconButton(
                  tooltip: l10n.pbRuleRemove(index + 1),
                  icon: const Icon(Icons.delete_outline),
                  onPressed: onRemove,
                ),
              ],
            ),
            DropdownButtonFormField<String>(
              initialValue: rule.matchType,
              isExpanded: true,
              decoration: InputDecoration(labelText: l10n.pbRuleMatchLabel),
              items: <DropdownMenuItem<String>>[
                for (final String m in <String>[
                  'contains',
                  'starts_with',
                  'equals',
                ])
                  DropdownMenuItem<String>(
                    value: m,
                    child: Text(matchTypeWord(l10n, m)),
                  ),
              ],
              onChanged: (String? m) {
                rule.matchType = m ?? rule.matchType;
                onChanged();
              },
            ),
            const SizedBox(height: Insets.sm),
            TextFormField(
              controller: rule.pattern,
              maxLength: 120,
              decoration: InputDecoration(
                labelText: l10n.pbRulePatternLabel,
                helperText: l10n.pbRulePatternHelp,
                helperMaxLines: 3,
              ),
            ),
            Text(
              rule.merchants.isEmpty ? l10n.pbRuleAnyStore : l10n.pbRuleStores,
              style: Theme.of(context).textTheme.bodySmall,
            ),
            Wrap(
              spacing: Insets.sm,
              children: <Widget>[
                for (final MerchantChoice m in rule.merchants)
                  InputChip(
                    label: Text(m.name),
                    onDeleted: () {
                      rule.merchants.remove(m);
                      onChanged();
                    },
                    deleteButtonTooltipMessage: l10n.pbRuleStoreRemove(m.name),
                  ),
                if (rule.merchants.length < 20)
                  ActionChip(
                    avatar: const Icon(Icons.add_business_outlined, size: 18),
                    label: Text(l10n.pbRuleStoreAdd),
                    onPressed: onAddMerchant,
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
