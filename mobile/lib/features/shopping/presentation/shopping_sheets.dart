import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/budgets/application/budgets_providers.dart';
import 'package:montra_mobile/features/groups/application/groups_providers.dart';
import 'package:montra_mobile/features/labels/application/labels_providers.dart';
import 'package:montra_mobile/features/people/application/people_providers.dart';
import 'package:montra_mobile/features/shopping/application/shopping_providers.dart';
import 'package:montra_mobile/features/shopping/data/shopping_api.dart';
import 'package:montra_mobile/features/shopping/domain/shopping_codes.dart';

/// Opens [child] as a scrollable bottom sheet above the keyboard.
Future<T?> showShoppingSheet<T>(BuildContext context, Widget child) =>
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

/// Whether [error] says someone changed the record meanwhile.
bool isShoppingConflict(Object error) =>
    error is ApiException && error.code == ErrorObjectCode.versionConflict;

/// A dropdown of units ("" for none), each word in the interface language.
class _UnitField extends StatelessWidget {
  const _UnitField({required this.value, required this.onChanged, super.key});

  final String value;
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return DropdownButtonFormField<String>(
      initialValue: value,
      isExpanded: true,
      decoration: InputDecoration(labelText: l10n.shopFieldUnit),
      items: <DropdownMenuItem<String>>[
        DropdownMenuItem<String>(value: '', child: Text(l10n.shopUnitNone)),
        for (final String u in shoppingUnits)
          DropdownMenuItem<String>(
            value: u,
            child: Text(shoppingUnitWord(l10n, u)),
          ),
      ],
      onChanged: (String? v) => onChanged(v ?? ''),
    );
  }
}

/// Creates a list (empty or from usuals) or changes a list's settings
/// ([list], the owner). Answers the list as saved.
class ShoppingListFormSheet extends ConsumerStatefulWidget {
  /// Creates the sheet.
  const ShoppingListFormSheet({this.list, super.key});

  /// The list to change, or null to create one.
  final ShoppingList? list;

  @override
  ConsumerState<ShoppingListFormSheet> createState() =>
      _ShoppingListFormSheetState();
}

class _ShoppingListFormSheetState extends ConsumerState<ShoppingListFormSheet> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late final TextEditingController _name = TextEditingController(
    text: widget.list?.name ?? '',
  );
  late final TextEditingController _store = TextEditingController(
    text: widget.list?.store ?? '',
  );
  late String? _planned = widget.list?.plannedOn;
  late String _budgetId = widget.list?.budgetId ?? '';
  late String _categoryId = widget.list?.categoryId ?? '';
  late bool _usuals = widget.list?.isUsuals ?? false;
  String _fromId = '';
  bool _busy = false;
  String? _error;
  final IdempotentSubmission _submission = IdempotentSubmission();

  @override
  void dispose() {
    _name.dispose();
    _store.dispose();
    super.dispose();
  }

  Future<void> _pickDate() async {
    final DateTime now = DateTime.now();
    final DateTime? picked = await showDatePicker(
      context: context,
      firstDate: DateTime(now.year - 1),
      lastDate: DateTime(now.year + 2),
      initialDate: _planned == null ? now : DateTime.parse(_planned!),
    );
    if (picked != null) {
      setState(() => _planned = LocalDates.format(picked));
    }
  }

  Future<void> _save() async {
    if (_busy || !(_form.currentState?.validate() ?? false)) {
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    final ShoppingApi api = ref.read(shoppingApiProvider);
    final ShoppingList? list = widget.list;
    try {
      final ShoppingListDetail saved;
      if (list == null) {
        final Map<String, Object?> body = <String, Object?>{
          if (_name.text.trim().isNotEmpty) 'name': _name.text.trim(),
          if (_store.text.trim().isNotEmpty) 'store': _store.text.trim(),
          'planned_on': ?_planned,
          if (_budgetId.isNotEmpty) 'budget_id': _budgetId,
          if (_categoryId.isNotEmpty) 'category_id': _categoryId,
          if (_usuals) 'is_usuals': true,
          if (_fromId.isNotEmpty) ...<String, Object?>{
            'from_list_id': _fromId,
            'from_mode': 'usuals',
          },
        };
        saved = await api.create(body, key: _submission.keyFor(body));
        _submission.reset();
      } else {
        final List<String> clear = <String>[];
        final Map<String, Object?> patch = <String, Object?>{
          'version': list.version,
          if (_name.text.trim() != list.name) 'name': _name.text.trim(),
          if (_store.text.trim() != (list.store ?? ''))
            'store': _store.text.trim(),
        };
        if (_planned != list.plannedOn) {
          _planned == null
              ? clear.add('planned_on')
              : patch['planned_on'] = _planned;
        }
        if (_budgetId != (list.budgetId ?? '')) {
          _budgetId.isEmpty
              ? clear.add('budget_id')
              : patch['budget_id'] = _budgetId;
        }
        if (_categoryId != (list.categoryId ?? '')) {
          _categoryId.isEmpty
              ? clear.add('category_id')
              : patch['category_id'] = _categoryId;
        }
        if (_usuals != list.isUsuals) {
          patch['is_usuals'] = _usuals;
        }
        if (clear.isNotEmpty) {
          patch['clear'] = clear;
        }
        saved = await api.update(list.id, patch);
      }
      ref.read(shoppingRevisionProvider.notifier).bump();
      if (mounted) {
        Navigator.of(context).pop(saved);
      }
    } on Object catch (error) {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = describeError(context.l10n, error);
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final List<ShoppingList> usuals = widget.list == null
        ? ref.watch(shoppingUsualsProvider).value ?? const <ShoppingList>[]
        : const <ShoppingList>[];
    final List<BudgetDto> budgets =
        ref.watch(budgetsProvider(false)).value ?? const <BudgetDto>[];
    final List<CategoryDto> categories = <CategoryDto>[
      for (final CategoryDto c
          in ref.watch(categoriesProvider).value ?? const <CategoryDto>[])
        if (c.kind != CategoryDtoKind.income &&
            c.status == CategoryDtoStatus.active)
          c,
    ];
    final String? planned = _planned;
    return Form(
      key: _form,
      child: ListView(
        shrinkWrap: true,
        padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.lg),
        children: <Widget>[
          Text(
            widget.list == null ? l10n.shopCreateTitle : l10n.shopSettingsTitle,
            style: Theme.of(context).textTheme.titleLarge,
          ),
          const SizedBox(height: Insets.md),
          if (usuals.isNotEmpty) ...<Widget>[
            DropdownButtonFormField<String>(
              initialValue: _fromId,
              isExpanded: true,
              decoration: InputDecoration(labelText: l10n.shopFromUsuals),
              items: <DropdownMenuItem<String>>[
                DropdownMenuItem<String>(
                  value: '',
                  child: Text(l10n.shopFromUsualsNone),
                ),
                for (final ShoppingList u in usuals)
                  DropdownMenuItem<String>(value: u.id, child: Text(u.name)),
              ],
              onChanged: (String? v) => setState(() => _fromId = v ?? ''),
            ),
            const SizedBox(height: Insets.md),
          ],
          TextFormField(
            controller: _name,
            maxLength: 120,
            textInputAction: TextInputAction.next,
            decoration: InputDecoration(labelText: l10n.shopFieldName),
            validator: (String? v) =>
                (v ?? '').trim().isEmpty && _fromId.isEmpty
                ? l10n.shopNameRequired
                : null,
          ),
          TextFormField(
            controller: _store,
            maxLength: 120,
            decoration: InputDecoration(
              labelText: l10n.shopFieldStore,
              helperText: l10n.shopFieldStoreHelp,
              helperMaxLines: 3,
            ),
          ),
          const SizedBox(height: Insets.sm),
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.event_outlined),
            title: Text(l10n.shopFieldPlanned),
            subtitle: Text(
              planned == null
                  ? l10n.shopNoDate
                  : LocalDates.display(
                      planned,
                      locale: Localizations.localeOf(context).toString(),
                    ),
            ),
            trailing: planned == null
                ? null
                : IconButton(
                    tooltip: l10n.shopClearDate,
                    icon: const Icon(Icons.clear),
                    onPressed: () => setState(() => _planned = null),
                  ),
            onTap: _pickDate,
          ),
          DropdownButtonFormField<String>(
            initialValue: budgets.any((BudgetDto b) => b.id == _budgetId)
                ? _budgetId
                : '',
            isExpanded: true,
            decoration: InputDecoration(
              labelText: l10n.shopFieldBudget,
              helperText: l10n.shopFieldBudgetHelp,
              helperMaxLines: 3,
            ),
            items: <DropdownMenuItem<String>>[
              DropdownMenuItem<String>(
                value: '',
                child: Text(l10n.shopNoBudget),
              ),
              for (final BudgetDto b in budgets)
                DropdownMenuItem<String>(
                  value: b.id,
                  child: Text('${b.name} (${b.currency})'),
                ),
            ],
            onChanged: (String? v) => setState(() => _budgetId = v ?? ''),
          ),
          const SizedBox(height: Insets.md),
          DropdownButtonFormField<String>(
            initialValue: categories.any((CategoryDto c) => c.id == _categoryId)
                ? _categoryId
                : '',
            isExpanded: true,
            decoration: InputDecoration(labelText: l10n.shopFieldCategory),
            items: <DropdownMenuItem<String>>[
              DropdownMenuItem<String>(
                value: '',
                child: Text(l10n.shopNoCategory),
              ),
              for (final CategoryDto c in categories)
                DropdownMenuItem<String>(value: c.id, child: Text(c.name)),
            ],
            onChanged: (String? v) => setState(() => _categoryId = v ?? ''),
          ),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            value: _usuals,
            title: Text(l10n.shopFieldUsuals),
            onChanged: (bool v) => setState(() => _usuals = v),
          ),
          if (_error case final String e)
            Padding(
              padding: const EdgeInsets.only(bottom: Insets.sm),
              child: Text(
                e,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
            ),
          FilledButton(
            onPressed: _busy ? null : _save,
            child: Text(
              widget.list == null ? l10n.shopCreate : l10n.shopSaveSettings,
            ),
          ),
        ],
      ),
    );
  }
}

/// Adds an item, with suggestions from the person's Price Book and earlier
/// lists while the name is typed. Keeps the sheet open for the next item.
class ShoppingAddItemSheet extends ConsumerStatefulWidget {
  /// Creates the sheet.
  const ShoppingAddItemSheet({
    required this.listId,
    required this.currency,
    super.key,
  });

  /// The list.
  final String listId;

  /// The list's currency (a typed estimate is in it).
  final String currency;

  @override
  ConsumerState<ShoppingAddItemSheet> createState() =>
      _ShoppingAddItemSheetState();
}

class _ShoppingAddItemSheetState extends ConsumerState<ShoppingAddItemSheet> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _name = TextEditingController();
  final TextEditingController _quantity = TextEditingController();
  final TextEditingController _note = TextEditingController();
  final TextEditingController _estimate = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  String _unit = '';
  String? _productId;
  String? _productName;
  String _q = '';
  Timer? _debounce;
  bool _busy = false;
  String? _error;
  String? _added;

  @override
  void dispose() {
    _debounce?.cancel();
    _name.dispose();
    _quantity.dispose();
    _note.dispose();
    _estimate.dispose();
    super.dispose();
  }

  void _onName(String text) {
    _debounce?.cancel();
    _productId = null;
    _productName = null;
    _debounce = Timer(const Duration(milliseconds: 300), () {
      if (mounted) {
        setState(() => _q = text.trim());
      }
    });
  }

  Future<void> _add() async {
    if (_busy || !(_form.currentState?.validate() ?? false)) {
      return;
    }
    final String? estimate = _estimate.text.trim().isEmpty
        ? null
        : readAmount(
            context,
            ref,
            _estimate.text,
            currency: widget.currency,
          ).value;
    final Map<String, Object?> body = <String, Object?>{
      'name': _name.text.trim(),
      if (_quantity.text.trim().isNotEmpty) 'quantity': _quantity.text.trim(),
      if (_unit.isNotEmpty) 'unit': _unit,
      if (_note.text.trim().isNotEmpty) 'note': _note.text.trim(),
      'product_id': ?_productId,
      'estimate': ?estimate,
    };
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref
          .read(shoppingListProvider(widget.listId).notifier)
          .apply(
            (ShoppingApi api) =>
                api.addItem(widget.listId, body, key: _submission.keyFor(body)),
          );
      _submission.reset();
      if (!mounted) {
        return;
      }
      setState(() {
        _busy = false;
        _added = context.l10n.shopItemAdded(body['name']! as String);
        _name.clear();
        _quantity.clear();
        _note.clear();
        _estimate.clear();
        _unit = '';
        _productId = null;
        _productName = null;
        _q = '';
      });
    } on Object catch (error) {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = describeError(context.l10n, error);
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ShoppingSuggestions? s = _q.isEmpty || _productId != null
        ? null
        : ref.watch(shoppingSuggestionsProvider(_q)).value;
    return Form(
      key: _form,
      child: ListView(
        shrinkWrap: true,
        padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.lg),
        children: <Widget>[
          Text(l10n.shopAddItem, style: Theme.of(context).textTheme.titleLarge),
          const SizedBox(height: Insets.md),
          TextFormField(
            controller: _name,
            autofocus: true,
            maxLength: 120,
            onChanged: _onName,
            textInputAction: TextInputAction.done,
            onFieldSubmitted: (_) => _add(),
            decoration: InputDecoration(labelText: l10n.shopFieldItem),
            validator: (String? v) =>
                (v ?? '').trim().isEmpty ? l10n.shopItemNameRequired : null,
          ),
          if (s != null && (s.products.isNotEmpty || s.items.isNotEmpty))
            Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.xs,
              children: <Widget>[
                for (final ShoppingProductSuggestion p in s.products.take(5))
                  ActionChip(
                    avatar: const Icon(Icons.sell_outlined),
                    label: Text(l10n.shopSuggestProduct(p.name)),
                    onPressed: () => setState(() {
                      _name.text = p.name;
                      _unit = p.unit.json;
                      _productId = p.id;
                      _productName = p.name;
                    }),
                  ),
                for (final ShoppingItemSuggestion i in s.items.take(5))
                  ActionChip(
                    avatar: const Icon(Icons.history),
                    label: Text(l10n.shopSuggestItem(i.name)),
                    onPressed: () => setState(() {
                      _name.text = i.name;
                      _quantity.text = i.quantity;
                      _unit = i.unit?.json ?? '';
                      _productId = i.productId;
                      _productName = i.productId == null ? null : i.name;
                    }),
                  ),
              ],
            ),
          if (_productName case final String name)
            Padding(
              padding: const EdgeInsets.only(top: Insets.xs),
              child: Text(l10n.shopLinkedTo(name)),
            ),
          const SizedBox(height: Insets.sm),
          TextFormField(
            controller: _quantity,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            decoration: InputDecoration(
              labelText: l10n.shopFieldQuantity,
              hintText: '1',
            ),
          ),
          const SizedBox(height: Insets.md),
          _UnitField(
            key: ValueKey<String>('unit-$_unit'),
            value: _unit,
            onChanged: (String v) => setState(() => _unit = v),
          ),
          const SizedBox(height: Insets.md),
          TextFormField(
            controller: _note,
            maxLength: 300,
            decoration: InputDecoration(labelText: l10n.shopFieldNote),
          ),
          AmountField(
            controller: _estimate,
            label: l10n.shopFieldEstimate,
            currency: widget.currency,
            isRequired: false,
            helperText: l10n.shopFieldEstimateHelp,
          ),
          if (_error case final String e)
            Padding(
              padding: const EdgeInsets.only(top: Insets.sm),
              child: Text(
                e,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
            ),
          if (_added case final String a)
            Padding(
              padding: const EdgeInsets.only(top: Insets.sm),
              child: Semantics(liveRegion: true, child: Text(a)),
            ),
          const SizedBox(height: Insets.md),
          FilledButton(
            onPressed: _busy ? null : _add,
            child: Text(l10n.shopAdd),
          ),
        ],
      ),
    );
  }
}

/// Changes or removes one item (versioned). The estimate can be typed or
/// set back to the last price, and the product unlinked. Shows "Why this
/// number" for a last-price estimate.
class ShoppingEditItemSheet extends ConsumerStatefulWidget {
  /// Creates the sheet.
  const ShoppingEditItemSheet({
    required this.listId,
    required this.currency,
    required this.item,
    super.key,
  });

  /// The list.
  final String listId;

  /// The list's currency.
  final String currency;

  /// The item as shown.
  final ShoppingItem item;

  @override
  ConsumerState<ShoppingEditItemSheet> createState() =>
      _ShoppingEditItemSheetState();
}

class _ShoppingEditItemSheetState extends ConsumerState<ShoppingEditItemSheet> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late final ShoppingItem _item = widget.item;
  late final String _typed =
      _item.estimate?.source == ShoppingEstimateSource.typed
      ? _item.estimate!.amount.amount
      : '';
  late final TextEditingController _name = TextEditingController(
    text: _item.name,
  );
  late final TextEditingController _quantity = TextEditingController(
    text: _item.quantity,
  );
  late final TextEditingController _note = TextEditingController(
    text: _item.note ?? '',
  );
  late final TextEditingController _estimate = TextEditingController(
    text: _typed,
  );
  late String _unit = _item.unit?.json ?? '';
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _name.dispose();
    _quantity.dispose();
    _note.dispose();
    _estimate.dispose();
    super.dispose();
  }

  ShoppingListController get _controller =>
      ref.read(shoppingListProvider(widget.listId).notifier);

  Future<void> _run(
    Future<ShoppingListDetail> Function(ShoppingApi api) change,
  ) async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await _controller.apply(change);
      if (mounted) {
        Navigator.of(context).pop();
      }
    } on Object catch (error) {
      if (!mounted) {
        return;
      }
      if (isShoppingConflict(error)) {
        unawaited(_controller.refresh());
      }
      setState(() {
        _busy = false;
        _error = isShoppingConflict(error)
            ? context.l10n.shopErrChangedElsewhere
            : describeError(context.l10n, error);
      });
    }
  }

  Future<void> _save() async {
    if (_busy || !(_form.currentState?.validate() ?? false)) {
      return;
    }
    final String? estimate = _estimate.text.trim().isEmpty
        ? null
        : readAmount(
            context,
            ref,
            _estimate.text,
            currency: widget.currency,
          ).value;
    final Map<String, Object?> patch = <String, Object?>{
      'version': _item.version,
      if (_name.text.trim() != _item.name) 'name': _name.text.trim(),
      if (_quantity.text.trim().isNotEmpty &&
          _quantity.text.trim() != _item.quantity)
        'quantity': _quantity.text.trim(),
      if (_unit != (_item.unit?.json ?? '')) 'unit': _unit,
      if (_note.text.trim() != (_item.note ?? '')) 'note': _note.text.trim(),
      if (estimate != null && estimate != _typed) 'estimate': estimate,
      if (estimate == null && _typed.isNotEmpty) 'clear': <String>['estimate'],
    };
    await _run(
      (ShoppingApi api) => api.updateItem(widget.listId, _item.id, patch),
    );
  }

  Future<void> _remove() async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.shopRemoveItemTitle(_item.name),
      body: l10n.shopRemoveItemBody,
      confirmLabel: l10n.shopRemoveItem,
      destructive: true,
    );
    if (ok) {
      await _run(
        (ShoppingApi api) =>
            api.deleteItem(widget.listId, _item.id, _item.version),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final ShoppingEstimate? last = _item.lastPrice;
    final ShoppingItemProduct? product = _item.product;
    return Form(
      key: _form,
      child: ListView(
        shrinkWrap: true,
        padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.lg),
        children: <Widget>[
          Text(l10n.shopEditItemTitle, style: theme.textTheme.titleLarge),
          const SizedBox(height: Insets.md),
          TextFormField(
            controller: _name,
            maxLength: 120,
            decoration: InputDecoration(labelText: l10n.shopFieldItem),
            validator: (String? v) =>
                (v ?? '').trim().isEmpty ? l10n.shopItemNameRequired : null,
          ),
          TextFormField(
            controller: _quantity,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            decoration: InputDecoration(labelText: l10n.shopFieldQuantity),
          ),
          const SizedBox(height: Insets.md),
          _UnitField(
            value: _unit,
            onChanged: (String v) => setState(() => _unit = v),
          ),
          const SizedBox(height: Insets.md),
          TextFormField(
            controller: _note,
            maxLength: 300,
            decoration: InputDecoration(labelText: l10n.shopFieldNote),
          ),
          AmountField(
            controller: _estimate,
            label: l10n.shopFieldEstimate,
            currency: widget.currency,
            isRequired: false,
            helperText: l10n.shopFieldEstimateHelp,
          ),
          if (product != null)
            Padding(
              padding: const EdgeInsets.only(top: Insets.sm),
              child: Text(
                product.mine && product.name != null
                    ? l10n.shopLinkedTo(product.name!)
                    : l10n.shopLinkedOther,
              ),
            ),
          if (last != null &&
              last.perUnitDecimal != null &&
              last.units != null &&
              last.exactDecimal != null)
            Padding(
              padding: const EdgeInsets.only(top: Insets.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    l10n.shopWhyThisNumber,
                    style: theme.textTheme.titleSmall,
                  ),
                  Text(
                    l10n.shopEstimateFormula(
                      '${last.perUnitDecimal} ${widget.currency}',
                      last.unit ?? '',
                      last.units!,
                      '${last.exactDecimal} ${widget.currency}',
                      '${last.amount.amount} ${widget.currency}',
                    ),
                  ),
                ],
              ),
            ),
          if (_error case final String e)
            Padding(
              padding: const EdgeInsets.only(top: Insets.sm),
              child: Text(e, style: TextStyle(color: theme.colorScheme.error)),
            ),
          const SizedBox(height: Insets.md),
          FilledButton(
            onPressed: _busy ? null : _save,
            child: Text(l10n.shopSaveItem),
          ),
          if (product != null)
            OutlinedButton(
              onPressed: _busy
                  ? null
                  : () => _run(
                      (ShoppingApi api) => api.updateItem(
                        widget.listId,
                        _item.id,
                        <String, Object?>{
                          'version': _item.version,
                          'clear': <String>['product_id'],
                        },
                      ),
                    ),
              child: Text(l10n.shopUnlinkProduct),
            ),
          const Divider(height: Insets.xl),
          TextButton.icon(
            onPressed: _busy ? null : _remove,
            icon: Icon(Icons.delete_outline, color: theme.colorScheme.error),
            label: Text(
              l10n.shopRemoveItem,
              style: TextStyle(color: theme.colorScheme.error),
            ),
          ),
        ],
      ),
    );
  }
}

/// Shares a list with a friend or a group (the owner).
class ShoppingShareSheet extends ConsumerStatefulWidget {
  /// Creates the sheet.
  const ShoppingShareSheet({required this.detail, super.key});

  /// The list as shown.
  final ShoppingListDetail detail;

  @override
  ConsumerState<ShoppingShareSheet> createState() => _ShoppingShareSheetState();
}

class _ShoppingShareSheetState extends ConsumerState<ShoppingShareSheet> {
  bool _busy = false;
  String? _error;

  Future<void> _run(
    Future<ShoppingListDetail> Function(ShoppingApi api) change,
    String done,
  ) async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref
          .read(shoppingListProvider(widget.detail.list.id).notifier)
          .apply(change);
      if (mounted) {
        showSnack(context, done);
        Navigator.of(context).pop();
      }
    } on Object catch (error) {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = describeError(context.l10n, error);
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String listId = widget.detail.list.id;
    final Set<String> onList = <String>{
      for (final ShoppingMember m in widget.detail.people) m.userId,
    };
    final List<PublicProfile> friends = <PublicProfile>[
      for (final PublicProfile p
          in ref.watch(friendsProvider).value ?? const <PublicProfile>[])
        if (!onList.contains(p.userId)) p,
    ];
    final List<GroupDto> groups = <GroupDto>[
      for (final GroupDto g
          in ref.watch(allGroupsProvider).value ?? const <GroupDto>[])
        if (g.status == GroupDtoStatus.active) g,
    ];
    final ShoppingGroupRef? shared = widget.detail.list.group;
    return ListView(
      shrinkWrap: true,
      padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.lg),
      children: <Widget>[
        Text(
          l10n.shopShareTitle,
          style: Theme.of(context).textTheme.titleLarge,
        ),
        const SizedBox(height: Insets.sm),
        Text(
          l10n.shopShareFriends,
          style: Theme.of(context).textTheme.titleSmall,
        ),
        if (friends.isEmpty) Text(l10n.shopNoFriends),
        for (final PublicProfile f in friends)
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.person_add_alt_outlined),
            title: Text(f.displayName),
            enabled: !_busy,
            onTap: () => _run(
              (ShoppingApi api) => api.addMember(listId, f.userId),
              l10n.shopSharedWith(f.displayName),
            ),
          ),
        const Divider(height: Insets.lg),
        Text(
          l10n.shopShareGroup,
          style: Theme.of(context).textTheme.titleSmall,
        ),
        Text(l10n.shopShareGroupHelp),
        if (shared != null)
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.group_off_outlined),
            title: Text(l10n.shopUnshareGroup),
            subtitle: Text(shared.name ?? l10n.shopAGroup),
            enabled: !_busy,
            onTap: () => _run(
              (ShoppingApi api) => api.unshareGroup(listId),
              l10n.shopUnshared,
            ),
          )
        else
          for (final GroupDto g in groups)
            ListTile(
              contentPadding: EdgeInsets.zero,
              leading: const Icon(Icons.groups_outlined),
              title: Text(g.name),
              enabled: !_busy,
              onTap: () => _run(
                (ShoppingApi api) => api.shareGroup(listId, g.id),
                l10n.shopSharedWith(g.name),
              ),
            ),
        if (_error case final String e)
          Text(e, style: TextStyle(color: Theme.of(context).colorScheme.error)),
      ],
    );
  }
}
