import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selection_sheet.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/labels/application/labels_providers.dart';
import 'package:montra_mobile/features/labels/presentation/label_pickers.dart';
import 'package:montra_mobile/features/things_i_own/application/things_i_own_providers.dart';
import 'package:montra_mobile/features/things_i_own/data/things_i_own_api.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_display.dart';
import 'package:montra_mobile/features/things_i_own/presentation/owned_item_sheets.dart';
import 'package:montra_mobile/features/things_i_own/presentation/things_i_own_widgets.dart';

/// Adds an item (with an `Idempotency-Key`), pre-filled from a transaction
/// ([transactionId]), a receipt ([receiptId]) or a bought Think Twice item
/// ([wishlistItemId]), or edits one when [itemId] is given (only what
/// changed, with the `version`).
///
/// Serial and model numbers are fine; card, account and policy numbers are
/// refused by the server (`contains_secret`), and a policy reference keeps
/// its last 4 characters only (`masked_only`). Photos are scaled down and
/// stripped of location and other metadata before they are uploaded.
class OwnedItemFormScreen extends ConsumerWidget {
  /// Creates the form.
  const OwnedItemFormScreen({
    this.itemId,
    this.transactionId,
    this.receiptId,
    this.wishlistItemId,
    super.key,
  });

  /// The item to edit, or null to add one.
  final String? itemId;

  /// Pre-fill from this expense.
  final String? transactionId;

  /// Pre-fill from this receipt (its pages become the invoice).
  final String? receiptId;

  /// Pre-fill from this bought Think Twice item.
  final String? wishlistItemId;

  bool get _hasSource =>
      transactionId != null || receiptId != null || wishlistItemId != null;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String? id = itemId;
    Widget frame(Widget body) => Scaffold(
      appBar: AppBar(
        title: Text(id == null ? l10n.tioNewTitle : l10n.tioEditTitle),
      ),
      body: body,
    );
    if (id != null) {
      final AsyncValue<OwnedItemDetail> item = ref.watch(ownedItemProvider(id));
      final OwnedItemDetail? d = item.value;
      if (d != null) {
        if (isEndedStatus(d.status.json)) {
          return frame(
            MessageStateView(
              icon: Icons.lock_outline,
              title: l10n.tioEndedTitle,
              body: l10n.tioErrItemEnded,
            ),
          );
        }
        return _OwnedItemForm(original: d);
      }
      return frame(
        OwnedValueView<OwnedItemDetail>(
          value: item,
          onRetry: () => ref.invalidate(ownedItemProvider(id)),
          data: (_) => const SizedBox.shrink(),
        ),
      );
    }
    if (!_hasSource) {
      return const _OwnedItemForm();
    }
    final PrefillQuery q = (
      transactionId: transactionId,
      receiptId: receiptId,
      wishlistItemId: wishlistItemId,
    );
    final AsyncValue<OwnedItemPrefill> prefill = ref.watch(
      ownedPrefillProvider(q),
    );
    final OwnedItemPrefill? p = prefill.value;
    if (p != null) {
      return _OwnedItemForm(prefill: p);
    }
    return frame(
      OwnedValueView<OwnedItemPrefill>(
        value: prefill,
        loadingLabel: l10n.tioPrefillLoading,
        onRetry: () => ref.invalidate(ownedPrefillProvider(q)),
        data: (_) => const SizedBox.shrink(),
      ),
    );
  }
}

class _DocDraft {
  const _DocDraft(this.fileId, this.kind);

  final String fileId;
  final String kind;
}

class _OwnedItemForm extends ConsumerStatefulWidget {
  const _OwnedItemForm({this.original, this.prefill});

  final OwnedItemDetail? original;
  final OwnedItemPrefill? prefill;

  @override
  ConsumerState<_OwnedItemForm> createState() => _OwnedItemFormState();
}

class _OwnedItemFormState extends ConsumerState<_OwnedItemForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _name = TextEditingController();
  final TextEditingController _price = TextEditingController();
  final TextEditingController _seller = TextEditingController();
  final TextEditingController _room = TextEditingController();
  final TextEditingController _model = TextEditingController();
  final TextEditingController _serial = TextEditingController();
  final TextEditingController _notes = TextEditingController();
  final TextEditingController _warrantyMonths = TextEditingController();
  final TextEditingController _estimateCount = TextEditingController();
  final TextEditingController _currentValue = TextEditingController();
  final TextEditingController _deprYears = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();

  String? _currency;
  String? _purchasedOn;
  String? _categoryId;
  String? _categoryName;
  String? _parentId;
  String? _parentName;
  int? _returnDays;
  String _warrantyStarts = 'purchase';
  String? _installedOn;
  String? _usageMethod;
  String? _usageMethodWas;
  int? _estimateCountWas;
  String? _estimatePeriodWas;
  String? _usageUnitWas;
  String _estimatePeriod = 'week';
  String _usageUnit = 'km';
  final List<CoverageDraft> _coverages = <CoverageDraft>[];
  final List<_DocDraft> _documents = <_DocDraft>[];
  ServerFormErrors _errors = ServerFormErrors.none;
  bool _conflictReloaded = false;
  String? _trackedItemId;

  static const Map<String, String> _fields = <String, String>{
    'name': 'name',
    'price': 'price',
    'currency': 'currency',
    'purchased_on': 'purchasedOn',
    'seller_name': 'seller',
    'category_id': 'category',
    'room': 'room',
    'model': 'model',
    'serial_number': 'serial',
    'notes': 'notes',
    'return_window_days': 'returnWindow',
    'warranty_months': 'warrantyMonths',
    'warranty_starts': 'warrantyStarts',
    'installed_on': 'installedOn',
    'usage_method': 'usage',
    'usage_estimate_count': 'usage',
    'usage_estimate_period': 'usage',
    'usage_unit': 'usage',
    'current_value': 'currentValue',
    'depreciation_years': 'deprYears',
    'coverages': 'coverages',
    'documents': 'documents',
    'parent_item_id': 'parent',
  };

  bool get _editing => widget.original != null;

  bool get _fromTransaction =>
      widget.prefill?.transactionId != null ||
      widget.original?.transactionId != null;

  @override
  void initState() {
    super.initState();
    final OwnedItemDetail? o = widget.original;
    final OwnedItemPrefill? p = widget.prefill;
    if (o != null) {
      _load(o);
    } else if (p != null) {
      _name.text = p.name ?? '';
      _seller.text = p.sellerName ?? '';
      _purchasedOn = p.purchasedOn;
      _categoryId = p.categoryId;
      final Money? price = p.price;
      if (price != null) {
        _price.text = price.amount;
        _currency = price.currency;
      }
    }
    if (_currency == null) {
      final AuthState auth = ref.read(authControllerProvider);
      _currency = auth is SignedIn ? auth.user.baseCurrency : null;
    }
  }

  @override
  void didUpdateWidget(covariant _OwnedItemForm oldWidget) {
    super.didUpdateWidget(oldWidget);
    final OwnedItemDetail? next = widget.original;
    if (next != null && next.version != oldWidget.original?.version) {
      _load(next);
    }
  }

  void _load(OwnedItemDetail o) {
    _name.text = o.name;
    _price.text = o.price.amount;
    _currency = o.price.currency;
    _seller.text = o.sellerName ?? '';
    _room.text = o.room ?? '';
    _model.text = o.model ?? '';
    _serial.text = o.serialNumber ?? '';
    _notes.text = o.notes ?? '';
    _purchasedOn = o.purchasedOn;
    _categoryId = o.categoryId;
    _categoryName = o.categoryName;
    _parentId = o.parentItemId;
    _parentName = o.parent?.name;
    _returnDays = o.returnWindowDays;
    final OwnedWarranty? w = o.warranty;
    _warrantyMonths.text = w == null ? '' : '${w.months}';
    _warrantyStarts = w?.starts.json == 'installation'
        ? 'installation'
        : 'purchase';
    _installedOn = w?.starts.json == 'installation' ? w?.startOn : null;
    final OwnedUsageSettings? u = o.usageSettings;
    _usageMethodWas = u?.method.json;
    _usageMethod = _usageMethodWas;
    _estimateCountWas = u?.estimateCount;
    _estimateCount.text = u?.estimateCount?.toString() ?? '';
    _estimatePeriodWas = u?.estimatePeriod?.json;
    _estimatePeriod = _estimatePeriodWas ?? 'week';
    _usageUnitWas = u?.unit?.json;
    _usageUnit = _usageUnitWas ?? 'km';
    _currentValue.text = o.currentValue?.amount ?? '';
    _deprYears.text = o.depreciationYears?.toString() ?? '';
  }

  @override
  void dispose() {
    for (final TextEditingController c in <TextEditingController>[
      _name,
      _price,
      _seller,
      _room,
      _model,
      _serial,
      _notes,
      _warrantyMonths,
      _estimateCount,
      _currentValue,
      _deprYears,
    ]) {
      c.dispose();
    }
    super.dispose();
  }

  String? _trimmed(TextEditingController c) {
    final String v = c.text.trim();
    return v.isEmpty ? null : v;
  }

  int? _intOf(TextEditingController c) => int.tryParse(c.text.trim());

  String? _positiveInt(String? v) {
    final String t = (v ?? '').trim();
    if (t.isEmpty) {
      return null;
    }
    final int? n = int.tryParse(t);
    return n == null || n <= 0 ? context.l10n.tioWholeNumber : null;
  }

  Future<void> _pickCurrency() async {
    final String? code = await showCurrencyPicker(context, selected: _currency);
    if (code != null && mounted) {
      setState(() => _currency = code);
    }
  }

  Future<void> _pickCategory() async {
    final Picked<CategoryDto>? picked = await showCategoryPicker(
      context,
      kind: CategoryKindFilter.spending,
      selectedId: _categoryId,
    );
    if (picked != null && mounted) {
      setState(() {
        _categoryId = picked.value?.id;
        _categoryName = picked.value?.name;
      });
    }
  }

  /// "Accessory of": one of the user's other items that is not an
  /// accessory itself (one level only), or "Not an accessory".
  Future<void> _pickParent(OwnedItemDetail o) async {
    final AppLocalizations l10n = context.l10n;
    final Picked<OwnedItem>? picked =
        await showSingleSelection<OwnedItem, OwnedItem>(
          context,
          title: l10n.tioAccessoryOf,
          source: accessoryChoicesProvider,
          onRetry: (WidgetRef ref) => ref.invalidate(accessoryChoicesProvider),
          selectedId: _parentId,
          noneLabel: l10n.tioAccessoryNone,
          emptyText: l10n.tioAccessoryNoCandidates,
          items: (BuildContext context, List<OwnedItem> data) =>
              <SelectionItem<OwnedItem>>[
                for (final OwnedItem c in accessoryParentCandidates(o, data))
                  SelectionItem<OwnedItem>(
                    id: c.id,
                    value: c,
                    label: c.name,
                    subtitle: ownedChoiceSubtitle(c),
                  ),
              ],
        );
    if (picked != null && mounted) {
      setState(() {
        _parentId = picked.value?.id;
        _parentName = picked.value?.name;
      });
    }
  }

  Future<void> _addCoverage() async {
    final CoverageDraft? draft = await showCoverageSheet(
      context,
      currency: _currency ?? 'INR',
    );
    if (draft != null && mounted) {
      setState(() => _coverages.add(draft));
    }
  }

  Future<void> _addDocument() async {
    final ({String fileId, String kind})? doc = await pickOwnedDocument(
      context,
      ref,
    );
    if (doc != null && mounted) {
      setState(() => _documents.add(_DocDraft(doc.fileId, doc.kind)));
    }
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _errors = ServerFormErrors.none;
      _conflictReloaded = false;
      _trackedItemId = null;
    });
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final String? currency = _currency;
    if (currency == null) {
      setState(
        () => _errors = ServerFormErrors(
          fields: <String, String>{'currency': l10n.validationCurrencyRequired},
        ),
      );
      return;
    }
    if (_warrantyStarts == 'installation' && _installedOn == null) {
      setState(
        () => _errors = ServerFormErrors(
          fields: <String, String>{'installedOn': l10n.validationRequired},
        ),
      );
      return;
    }
    final String? price = readAmount(
      context,
      ref,
      _price.text,
      currency: currency,
      allowZero: true,
    ).value;
    if (price == null) {
      return;
    }
    String? currentValue;
    if (_currentValue.text.trim().isNotEmpty) {
      currentValue = readAmount(
        context,
        ref,
        _currentValue.text,
        currency: currency,
        allowZero: true,
      ).value;
      if (currentValue == null) {
        return;
      }
    }
    final OwnedItemDetail? original = widget.original;
    if (original != null) {
      await _saveEdit(original, price, currentValue);
    } else {
      await _create(price, currency, currentValue);
    }
  }

  Future<void> _create(
    String price,
    String currency,
    String? currentValue,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final OwnedItemPrefill? p = widget.prefill;
    final String? method = _usageMethod;
    final OwnedItemInput input = OwnedItemInput(
      name: _name.text.trim(),
      price: price,
      currency: p?.transactionId != null ? null : currency,
      purchasedOn: _purchasedOn,
      sellerName: _trimmed(_seller),
      categoryId: _categoryId,
      room: _trimmed(_room),
      model: _trimmed(_model),
      serialNumber: _trimmed(_serial),
      notes: _trimmed(_notes),
      returnWindowDays: _returnDays,
      warrantyMonths: _intOf(_warrantyMonths),
      warrantyStarts: _intOf(_warrantyMonths) == null
          ? null
          : OwnedItemInputWarrantyStarts.fromJson(_warrantyStarts),
      installedOn: _warrantyStarts == 'installation' ? _installedOn : null,
      usageMethod: method == null
          ? null
          : OwnedItemInputUsageMethod.fromJson(method),
      usageEstimateCount: method == 'estimated' ? _intOf(_estimateCount) : null,
      usageEstimatePeriod: method == 'estimated'
          ? OwnedItemInputUsageEstimatePeriod.fromJson(_estimatePeriod)
          : null,
      usageUnit: method == 'readings'
          ? OwnedItemInputUsageUnit.fromJson(_usageUnit)
          : null,
      currentValue: currentValue,
      depreciationYears: _intOf(_deprYears),
      transactionId: p?.transactionId,
      receiptId: p?.receiptId,
      wishlistItemId: p?.wishlistItemId,
      coverages: _coverages.isEmpty
          ? null
          : <OwnedCoverageInput>[
              for (final CoverageDraft c in _coverages)
                OwnedCoverageInput(
                  kind: OwnedCoverageInputKind.fromJson(c.kind),
                  provider: c.provider,
                  endsOn: c.endsOn,
                  startsOn: c.startsOn,
                  policyRefLabel: c.policyRefLabel,
                  cost: c.cost,
                  costCurrency: c.costCurrency,
                  costTransactionId: c.costTransactionId,
                ),
            ],
      documents: _documents.isEmpty
          ? null
          : <OwnedDocumentInput>[
              for (final _DocDraft d in _documents)
                OwnedDocumentInput(
                  fileId: d.fileId,
                  kind: OwnedDocumentInputKind.fromJson(d.kind),
                ),
            ],
    );
    final ThingsIOwnRevision revision = ref.read(
      thingsIOwnRevisionProvider.notifier,
    );
    try {
      final OwnedItemDetail saved = await ref
          .read(thingsIOwnApiProvider)
          .create(input, key: _submission.keyFor(input.toJson()));
      _submission.reset();
      revision.bump();
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.tioCreated);
      context.pushReplacement(AppRoutes.ownedItem(saved.id));
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      setState(() {
        _trackedItemId = alreadyTrackedItemId(error);
        _errors = thingsIOwnFormErrors(l10n, error, fieldMap: _fields);
      });
    }
  }

  Future<void> _saveEdit(
    OwnedItemDetail o,
    String price,
    String? currentValue,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final OwnedItemPatch? patch = _patchOf(o, price, currentValue);
    if (patch == null) {
      showSnack(context, l10n.tioNothingChanged);
      _leave(o.id);
      return;
    }
    try {
      await ref.read(ownedItemProvider(o.id).notifier).edit(patch);
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.tioSaved);
      _leave(o.id);
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        ref.invalidate(ownedItemProvider(o.id));
        setState(() => _conflictReloaded = true);
        return;
      }
      setState(
        () => _errors = thingsIOwnFormErrors(l10n, error, fieldMap: _fields),
      );
    }
  }

  /// Back to the item: pops when the form was pushed, otherwise (opened
  /// from a link) goes to the item's page.
  void _leave(String id) {
    if (context.canPop()) {
      context.pop();
    } else {
      context.go(AppRoutes.ownedItem(id));
    }
  }

  OwnedItemPatch? _patchOf(
    OwnedItemDetail o,
    String price,
    String? currentValue,
  ) {
    String? changed(TextEditingController c, String? was) {
      final String v = c.text.trim();
      return v.isNotEmpty && v != (was ?? '') ? v : null;
    }

    bool cleared(TextEditingController c, String? was) =>
        c.text.trim().isEmpty && (was ?? '').isNotEmpty;

    final List<OwnedItemPatchClearItem> clear = <OwnedItemPatchClearItem>[
      if (_categoryId == null && o.categoryId != null)
        OwnedItemPatchClearItem.categoryId,
      if (cleared(_room, o.room)) OwnedItemPatchClearItem.room,
      if (cleared(_model, o.model)) OwnedItemPatchClearItem.model,
      if (cleared(_serial, o.serialNumber))
        OwnedItemPatchClearItem.serialNumber,
      if (cleared(_seller, o.sellerName)) OwnedItemPatchClearItem.sellerName,
      if (cleared(_notes, o.notes)) OwnedItemPatchClearItem.notes,
      if (_parentId == null && o.parentItemId != null)
        OwnedItemPatchClearItem.parentItemId,
    ];
    final OwnedWarranty? w = o.warranty;
    final int? months = _intOf(_warrantyMonths);
    final String startsWas = w?.starts.json == 'installation'
        ? 'installation'
        : 'purchase';
    final String? installedWas = w?.starts.json == 'installation'
        ? w?.startOn
        : null;
    final bool startsChanged =
        months != null &&
        (_warrantyStarts != startsWas ||
            (_warrantyStarts == 'installation' &&
                _installedOn != installedWas));
    final String? chosen = _usageMethod;
    final bool usageChanged =
        chosen != _usageMethodWas ||
        (chosen == 'estimated' &&
            (_intOf(_estimateCount) != _estimateCountWas ||
                _estimatePeriod != _estimatePeriodWas)) ||
        (chosen == 'readings' && _usageUnit != _usageUnitWas);
    final String? method = usageChanged ? chosen : null;
    final OwnedItemPatch patch = OwnedItemPatch(
      version: o.version,
      name: changed(_name, o.name),
      price: price != o.price.amount ? price : null,
      purchasedOn: _purchasedOn != o.purchasedOn ? _purchasedOn : null,
      sellerName: changed(_seller, o.sellerName),
      categoryId: _categoryId != null && _categoryId != o.categoryId
          ? _categoryId
          : null,
      room: changed(_room, o.room),
      model: changed(_model, o.model),
      serialNumber: changed(_serial, o.serialNumber),
      notes: changed(_notes, o.notes),
      parentItemId: _parentId != null && _parentId != o.parentItemId
          ? _parentId
          : null,
      // 0 removes the return window or the warranty.
      returnWindowDays: _returnDays == o.returnWindowDays
          ? null
          : (_returnDays ?? 0),
      warrantyMonths: months == w?.months ? null : (months ?? 0),
      warrantyStarts: startsChanged
          ? OwnedItemPatchWarrantyStarts.fromJson(_warrantyStarts)
          : null,
      installedOn: startsChanged && _warrantyStarts == 'installation'
          ? _installedOn
          : null,
      usageMethod: !usageChanged
          ? null
          : method == null
          ? OwnedItemPatchUsageMethod.none
          : OwnedItemPatchUsageMethod.fromJson(method),
      usageEstimateCount: method == 'estimated' ? _intOf(_estimateCount) : null,
      usageEstimatePeriod: method == 'estimated'
          ? OwnedItemPatchUsageEstimatePeriod.fromJson(_estimatePeriod)
          : null,
      usageUnit: method == 'readings'
          ? OwnedItemPatchUsageUnit.fromJson(_usageUnit)
          : null,
      currentValue:
          currentValue != null && currentValue != o.currentValue?.amount
          ? currentValue
          : null,
      depreciationYears:
          _intOf(_deprYears) != null &&
              _intOf(_deprYears) != o.depreciationYears
          ? _intOf(_deprYears)
          : null,
      clear: clear.isEmpty ? null : clear,
    );
    final Map<String, Object?> json = patch.toJson()..remove('version');
    return json.isEmpty ? null : patch;
  }

  Widget _sourceBanner(AppLocalizations l10n) {
    final OwnedItemPrefill? p = widget.prefill;
    if (p == null) {
      return const SizedBox.shrink();
    }
    final String source = p.wishlistItemId != null
        ? l10n.tioFromWishlist
        : p.receiptId != null && p.transactionId == null
        ? l10n.tioFromReceipt
        : l10n.tioFromTransaction;
    final Money? used = p.sharesUsed;
    final Money? amount = p.transactionAmount;
    return Padding(
      padding: const EdgeInsets.only(bottom: Insets.md),
      child: NoticeBanner(
        title: source,
        message: <String>[
          l10n.tioPrefillHelp,
          if (p.invoiceFileIds.isNotEmpty)
            l10n.tioInvoicePages(p.invoiceFileIds.length),
          if (amount != null && used != null && used.amountMinor > 0)
            l10n.tioSharesUsed(
              formatMoney(context, ref, used),
              formatMoney(context, ref, amount),
            ),
          for (final OwnedItemRef e in p.existingItems)
            l10n.tioAlreadyTrackedLine(e.name),
        ].join('\n'),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String? general = _errors.general;
    final String? tracked = _trackedItemId;
    final String? categoryName =
        _categoryName ??
        (_categoryId == null
            ? null
            : ref.watch(categoryIndexProvider)[_categoryId]?.name);
    final List<String> rooms =
        ref.watch(ownedRoomsProvider).value ?? const <String>[];
    final bool currencyFixed = _editing || _fromTransaction;
    return Scaffold(
      appBar: AppBar(
        title: Text(_editing ? l10n.tioEditTitle : l10n.tioNewTitle),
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
            if (general != null) ...<Widget>[
              NoticeBanner(
                tone: NoticeTone.error,
                message: general,
                requestId: _errors.requestId,
                action: tracked == null
                    ? null
                    : OutlinedButton(
                        onPressed: () => context.pushReplacement(
                          AppRoutes.ownedItem(tracked),
                        ),
                        child: Text(l10n.tioViewTracked),
                      ),
              ),
              const SizedBox(height: Insets.md),
            ],
            _sourceBanner(l10n),
            TextFormField(
              controller: _name,
              maxLength: 120,
              decoration: InputDecoration(
                labelText: l10n.tioNameLabel,
                errorText: _errors['name'],
                counterText: '',
              ),
              validator: (String? v) =>
                  (v ?? '').trim().isEmpty ? l10n.validationRequired : null,
            ),
            const SizedBox(height: Insets.md),
            SelectorField(
              label: l10n.currencyFieldLabel,
              value: _currency,
              icon: Icons.currency_exchange,
              helperText: currencyFixed ? l10n.tioCurrencyFixed : null,
              errorText: _errors['currency'],
              enabled: !currencyFixed,
              onTap: currencyFixed ? null : _pickCurrency,
            ),
            const SizedBox(height: Insets.md),
            AmountField(
              controller: _price,
              label: l10n.tioPriceLabel,
              currency: _currency,
              allowZero: true,
              errorText: _errors['price'],
              helperText: _fromTransaction
                  ? l10n.tioPriceShareHelp
                  : l10n.tioPriceHelp,
            ),
            const SizedBox(height: Insets.md),
            DateSelectorField(
              label: l10n.tioPurchasedOn,
              value: _purchasedOn,
              emptyLabel: l10n.dateToday,
              errorText: _errors['purchasedOn'],
              firstDate: DateTime(1970),
              lastDate: DateTime.now(),
              onChanged: (String? d) => setState(() => _purchasedOn = d),
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _seller,
              maxLength: 120,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.tioSellerLabel),
                errorText: _errors['seller'],
                counterText: '',
              ),
            ),
            const SizedBox(height: Insets.md),
            SelectorField(
              label: l10n.optionalLabel(l10n.tioCategoryLabel),
              value: categoryName,
              placeholder: l10n.categoryNone,
              icon: Icons.category_outlined,
              errorText: _errors['category'],
              onTap: _pickCategory,
              onClear: _categoryId == null
                  ? null
                  : () => setState(() {
                      _categoryId = null;
                      _categoryName = null;
                    }),
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _room,
              maxLength: 60,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.tioRoomLabel),
                helperText: l10n.tioRoomHelp,
                errorText: _errors['room'],
                counterText: '',
              ),
            ),
            if (rooms.isNotEmpty)
              Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                children: <Widget>[
                  for (final String r in rooms)
                    ActionChip(
                      label: Text(r),
                      onPressed: () => setState(() => _room.text = r),
                    ),
                ],
              ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _model,
              maxLength: 80,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.tioModelLabel),
                errorText: _errors['model'],
                counterText: '',
              ),
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _serial,
              maxLength: 80,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.tioSerialLabel),
                helperText: l10n.tioSerialHelp,
                helperMaxLines: 2,
                errorText: _errors['serial'],
                counterText: '',
              ),
            ),
            if (widget.original case final OwnedItemDetail o) ...<Widget>[
              const SizedBox(height: Insets.md),
              SelectorField(
                label: l10n.optionalLabel(l10n.tioAccessoryOf),
                value: _parentName,
                placeholder: l10n.tioAccessoryNone,
                icon: Icons.link,
                enabled: o.accessoryCount == 0,
                errorText: _errors['parent'],
                onTap: () => _pickParent(o),
                onClear: _parentId == null || o.accessoryCount > 0
                    ? null
                    : () => setState(() {
                        _parentId = null;
                        _parentName = null;
                      }),
              ),
              Padding(
                padding: const EdgeInsetsDirectional.only(
                  start: Insets.md,
                  top: Insets.xs,
                ),
                child: Text(
                  o.accessoryCount > 0
                      ? l10n.tioAccessoryLocked(o.accessoryCount)
                      : l10n.tioAccessoryOfHelp,
                  style: Theme.of(context).textTheme.bodySmall,
                ),
              ),
            ],
            FormSectionHeader(l10n.tioCoverSection),
            ChoiceRow<int?>(
              label: l10n.tioReturnWindowLabel,
              options: <(int?, String)>[
                (null, l10n.tioReturnNone),
                for (final int d in const <int>[7, 10, 15, 30])
                  (d, l10n.tioReturnDays(d)),
              ],
              selected: _returnDays,
              onSelected: (int? v) => setState(() => _returnDays = v),
            ),
            if (_errors['returnWindow'] case final String e)
              Text(
                e,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _warrantyMonths,
              keyboardType: TextInputType.number,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.tioWarrantyMonths),
                errorText: _errors['warrantyMonths'],
              ),
              validator: _positiveInt,
            ),
            const SizedBox(height: Insets.sm),
            ChoiceRow<String>(
              label: l10n.tioWarrantyStartsLabel,
              options: <(String, String)>[
                ('purchase', l10n.tioWarrantyFromPurchase),
                ('installation', l10n.tioWarrantyFromInstallation),
              ],
              selected: _warrantyStarts,
              onSelected: (String v) => setState(() => _warrantyStarts = v),
            ),
            if (_warrantyStarts == 'installation') ...<Widget>[
              const SizedBox(height: Insets.md),
              DateSelectorField(
                label: l10n.tioInstalledOn,
                value: _installedOn,
                emptyLabel: l10n.notSetLabel,
                errorText: _errors['installedOn'],
                firstDate: DateTime(1970),
                lastDate: DateTime.now(),
                onChanged: (String? d) => setState(() => _installedOn = d),
              ),
            ],
            if (!_editing) ...<Widget>[
              const SizedBox(height: Insets.md),
              Text(
                l10n.tioExtendedSection,
                style: Theme.of(context).textTheme.titleSmall,
              ),
              for (final (int i, CoverageDraft c) in _coverages.indexed)
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  leading: const Icon(Icons.verified_user_outlined),
                  title: Text(
                    '${coverageKindLabel(l10n, c.kind)} · ${c.provider}',
                  ),
                  subtitle: Text(
                    l10n.tioCoverageEndsOn(
                      LocalDates.display(c.endsOn, locale: locale),
                    ),
                  ),
                  trailing: IconButton(
                    tooltip: l10n.tioRemove,
                    icon: const Icon(Icons.delete_outline),
                    onPressed: () => setState(() => _coverages.removeAt(i)),
                  ),
                ),
              if (_errors['coverages'] case final String e)
                Text(
                  e,
                  style: TextStyle(color: Theme.of(context).colorScheme.error),
                ),
              Align(
                alignment: AlignmentDirectional.centerStart,
                child: TextButton.icon(
                  onPressed: _addCoverage,
                  icon: const Icon(Icons.add),
                  label: Text(l10n.tioCoverageAdd),
                ),
              ),
            ],
            FormSectionHeader(l10n.tioUsageSection),
            ChoiceRow<String?>(
              label: l10n.tioUsageMethodLabel,
              options: <(String?, String)>[
                (null, l10n.tioUsageNone),
                ('check_ins', l10n.tioUsageCheckIns),
                ('estimated', l10n.tioUsageEstimated),
                ('readings', l10n.tioUsageReadings),
              ],
              selected: _usageMethod,
              onSelected: (String? v) => setState(() => _usageMethod = v),
            ),
            if (_usageMethod == 'estimated') ...<Widget>[
              const SizedBox(height: Insets.md),
              TextFormField(
                controller: _estimateCount,
                keyboardType: TextInputType.number,
                decoration: InputDecoration(
                  labelText: l10n.tioUsageEstimateCount,
                  helperText: l10n.tioUsageEstimateHelp,
                  helperMaxLines: 2,
                ),
                validator: (String? v) => (v ?? '').trim().isEmpty
                    ? l10n.validationRequired
                    : _positiveInt(v),
              ),
              const SizedBox(height: Insets.sm),
              ChoiceRow<String>(
                label: l10n.tioUsageEstimatePeriod,
                options: <(String, String)>[
                  ('day', l10n.tioPerDay),
                  ('week', l10n.tioPerWeek),
                  ('month', l10n.tioPerMonth),
                ],
                selected: _estimatePeriod,
                onSelected: (String v) => setState(() => _estimatePeriod = v),
              ),
            ],
            if (_usageMethod == 'readings') ...<Widget>[
              const SizedBox(height: Insets.md),
              ChoiceRow<String>(
                label: l10n.tioUsageUnitLabel,
                options: <(String, String)>[
                  ('km', l10n.tioUnitKm),
                  ('hours', l10n.tioUnitHours),
                ],
                selected: _usageUnit,
                onSelected: (String v) => setState(() => _usageUnit = v),
              ),
            ],
            if (_errors['usage'] case final String e)
              Text(
                e,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
            FormSectionHeader(l10n.tioValueSection),
            AmountField(
              controller: _currentValue,
              label: l10n.optionalLabel(l10n.tioCurrentValue),
              currency: _currency,
              isRequired: false,
              allowZero: true,
              errorText: _errors['currentValue'],
              helperText: l10n.tioCurrentValueHelp,
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _deprYears,
              keyboardType: TextInputType.number,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.tioDepreciationYears),
                helperText: l10n.tioDepreciationHelp,
                helperMaxLines: 3,
                errorText: _errors['deprYears'],
              ),
              validator: _positiveInt,
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _notes,
              maxLength: 2000,
              minLines: 1,
              maxLines: 4,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.tioNotesLabel),
                helperText: l10n.tioNoSecretsHelp,
                helperMaxLines: 2,
                errorText: _errors['notes'],
                counterText: '',
              ),
            ),
            if (!_editing) ...<Widget>[
              FormSectionHeader(l10n.tioDocsSection),
              Text(
                l10n.tioDocsHelp,
                style: Theme.of(context).textTheme.bodySmall,
              ),
              for (final (int i, _DocDraft d) in _documents.indexed)
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  leading: Icon(documentKindIcon(d.kind)),
                  title: Text(documentKindLabel(l10n, d.kind)),
                  trailing: IconButton(
                    tooltip: l10n.tioRemove,
                    icon: const Icon(Icons.delete_outline),
                    onPressed: () => setState(() => _documents.removeAt(i)),
                  ),
                ),
              if (_errors['documents'] case final String e)
                Text(
                  e,
                  style: TextStyle(color: Theme.of(context).colorScheme.error),
                ),
              Align(
                alignment: AlignmentDirectional.centerStart,
                child: TextButton.icon(
                  onPressed: _addDocument,
                  icon: const Icon(Icons.attach_file),
                  label: Text(l10n.tioDocAdd),
                ),
              ),
            ],
            const SizedBox(height: Insets.lg),
            SubmitButton(
              label: _editing ? l10n.actionSave : l10n.tioSaveItem,
              onPressed: _submit,
            ),
          ],
        ),
      ),
    );
  }
}
