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
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selection_sheet.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/price_book/application/price_book_providers.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_codes.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_display.dart';
import 'package:montra_mobile/features/price_book/presentation/price_book_widgets.dart';
import 'package:montra_mobile/features/price_book/presentation/price_point_sheets.dart';

/// "Add to Price Book" from one of the user's expenses ([transactionId]):
/// choose a tracked product and enter the quantity and pack size; the
/// price is the transaction's amount (the user's share of a group
/// expense), with its date, currency and merchant. A fuel product linked
/// to a vehicle records a fill-up instead (litres, odometer, full tank).
class AddFromTransactionScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const AddFromTransactionScreen({required this.transactionId, super.key});

  /// The expense.
  final String transactionId;

  @override
  ConsumerState<AddFromTransactionScreen> createState() =>
      _AddFromTransactionScreenState();
}

class _AddFromTransactionScreenState
    extends ConsumerState<AddFromTransactionScreen> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _quantity = TextEditingController(text: '1');
  final TextEditingController _packSize = TextEditingController();
  final TextEditingController _odometer = TextEditingController();
  final TextEditingController _note = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  TrackedProduct? _product;
  String _packUnit = 'piece';
  bool _fullTank = true;
  ServerFormErrors _errors = ServerFormErrors.none;
  bool _busy = false;
  ({PricePoint point, TrackedProductDetail product})? _saved;

  static const Map<String, String> _fields = <String, String>{
    'quantity': 'quantity',
    'pack_size': 'packSize',
    'pack_unit': 'packSize',
    'litres': 'packSize',
    'odometer_km': 'odometer',
    'full_tank': 'odometer',
    'note': 'note',
    'transaction_id': 'product',
  };

  bool get _asFill =>
      _product != null && _product!.isFuel && _product!.vehicleItemId != null;

  @override
  void dispose() {
    for (final TextEditingController c in <TextEditingController>[
      _quantity,
      _packSize,
      _odometer,
      _note,
    ]) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _pickProduct() async {
    final AppLocalizations l10n = context.l10n;
    final Picked<TrackedProduct>? picked =
        await showSingleSelection<TrackedProduct, TrackedProduct>(
          context,
          title: l10n.pbChooseProduct,
          source: activeProductsProvider,
          onRetry: (WidgetRef ref) => ref.invalidate(activeProductsProvider),
          items: (BuildContext context, List<TrackedProduct> products) =>
              <SelectionItem<TrackedProduct>>[
                for (final TrackedProduct p in products)
                  SelectionItem<TrackedProduct>(
                    id: p.id,
                    value: p,
                    label: p.name,
                    subtitle: <String>[
                      if ((p.group ?? '').isNotEmpty) p.group!,
                      l10n.pbPerUnitOnly(priceUnitWord(l10n, p.unit.json)),
                    ].join(' · '),
                    searchText: '${p.name} ${p.group ?? ''}',
                  ),
              ],
          selectedId: _product?.id,
          emptyText: l10n.pbEmptyTitle,
        );
    final TrackedProduct? p = picked?.value;
    if (p != null && mounted) {
      setState(() {
        _product = p;
        _packSize.text = p.isFuel ? '' : p.defaultPack.size;
        _packUnit = p.defaultPack.unit.json;
      });
    }
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _errors = ServerFormErrors.none);
    final TrackedProduct? product = _product;
    if (product == null) {
      setState(
        () => _errors = ServerFormErrors(
          fields: <String, String>{'product': l10n.pbChooseProductFirst},
        ),
      );
      return;
    }
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final String? note = _note.text.trim().isEmpty ? null : _note.text.trim();
    setState(() => _busy = true);
    try {
      if (_asFill) {
        final FuelFillInput input = FuelFillInput(
          transactionId: widget.transactionId,
          litres: _packSize.text.trim(),
          odometerKm: int.parse(_odometer.text.trim()),
          fullTank: _fullTank,
          note: note,
        );
        final FuelFillResult r = await ref
            .read(priceBookActionsProvider)
            .addFillFromTransaction(
              product.id,
              input,
              key: _submission.keyFor(input.toJson()),
            );
        _submission.reset();
        if (mounted) {
          setState(() => _saved = (point: r.point, product: r.product));
        }
      } else {
        final PricePointInput input = PricePointInput(
          transactionId: widget.transactionId,
          quantity: _quantity.text.trim(),
          packSize: _packSize.text.trim(),
          packUnit: PricePointInputPackUnit.fromJson(_packUnit),
          note: note,
        );
        final PricePointResult r = await ref
            .read(priceBookActionsProvider)
            .addFromTransaction(
              product.id,
              input,
              key: _submission.keyFor(<String, Object?>{
                'product': product.id,
                ...input.toJson(),
              }),
            );
        _submission.reset();
        if (mounted) {
          setState(() => _saved = (point: r.point, product: r.product));
        }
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
    final ({PricePoint point, TrackedProductDetail product})? saved = _saved;
    if (saved != null) {
      return Scaffold(
        appBar: AppBar(title: Text(l10n.pbAddToPriceBook)),
        body: SafeArea(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Expanded(
                child: PricePointResultView(
                  point: saved.point,
                  product: saved.product,
                  title: l10n.pbPointAdded,
                ),
              ),
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: OutlinedButton(
                  onPressed: () => context.pushReplacement(
                    AppRoutes.priceBookProduct(saved.product.id),
                  ),
                  child: Text(l10n.pbOpenProduct),
                ),
              ),
            ],
          ),
        ),
      );
    }
    final TrackedProduct? product = _product;
    final String? general = _errors.general;
    final List<String> packUnits = product == null
        ? const <String>[]
        : packUnitsFor(product.unit.json);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.pbAddToPriceBook)),
      body: Form(
        key: _form,
        child: ScrollableContent(
          children: <Widget>[
            NoticeBanner(message: l10n.pbFromTransactionHelp),
            const SizedBox(height: Insets.md),
            SelectorField(
              label: l10n.pbProductLabel,
              icon: Icons.sell_outlined,
              value: product?.name,
              placeholder: l10n.pbChooseProduct,
              errorText: _errors['product'],
              onTap: _pickProduct,
            ),
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextButton.icon(
                onPressed: () => context.push(AppRoutes.priceBookNew),
                icon: const Icon(Icons.add),
                label: Text(l10n.pbAddProduct),
              ),
            ),
            if (product != null) ...<Widget>[
              const SizedBox(height: Insets.md),
              if (_asFill) ...<Widget>[
                Text(
                  l10n.pbFromTransactionFill,
                  style: Theme.of(context).textTheme.bodySmall,
                ),
                const SizedBox(height: Insets.sm),
                TextFormField(
                  controller: _packSize,
                  keyboardType: const TextInputType.numberWithOptions(
                    decimal: true,
                  ),
                  decoration: InputDecoration(
                    labelText: l10n.pbLitresLabel,
                    errorText: _errors['packSize'],
                  ),
                  validator: (String? v) => isPositiveQuantity(v ?? '')
                      ? null
                      : l10n.pbQuantityInvalid,
                ),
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
              ] else ...<Widget>[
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
                  validator: (String? v) => isPositiveQuantity(v ?? '')
                      ? null
                      : l10n.pbQuantityInvalid,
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
                          labelText: l10n.pbPackSizeLabel,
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
                        key: ValueKey<String>('unit-${product.id}'),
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
                            : (String? u) =>
                                  setState(() => _packUnit = u ?? _packUnit),
                      ),
                    ),
                  ],
                ),
              ],
              const SizedBox(height: Insets.md),
              TextFormField(
                controller: _note,
                maxLength: 300,
                decoration: InputDecoration(
                  labelText: l10n.pbNoteLabel,
                  errorText: _errors['note'],
                ),
              ),
            ],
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
              label: l10n.pbAddToPriceBook,
              busy: _busy,
              onPressed: _submit,
            ),
          ],
        ),
      ),
    );
  }
}
