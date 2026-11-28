import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/labels/application/labels_providers.dart';
import 'package:montra_mobile/features/shopping/application/shopping_providers.dart';
import 'package:montra_mobile/features/shopping/data/shopping_api.dart';
import 'package:montra_mobile/features/shopping/domain/shopping_codes.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_prefill.dart';

/// "Record the purchase" (WAVE4 §4). The purchase is recorded with the
/// existing add-expense form (or the group's add-expense form for a list
/// shared with a group), started with the store as merchant and the list's
/// category; the amount is typed from the bill. The form hands back what
/// it recorded; marking the list done links it. That call is idempotent,
/// and the recorded ID is kept here, so "Try again" after a failure
/// resends the same ID and never records a second expense. Prices entered
/// for items linked to your own Price Book products become price points.
class ShoppingFinishScreen extends ConsumerStatefulWidget {
  /// Creates the screen for list [listId].
  const ShoppingFinishScreen({required this.listId, super.key});

  /// The list.
  final String listId;

  @override
  ConsumerState<ShoppingFinishScreen> createState() =>
      _ShoppingFinishScreenState();
}

class _ShoppingFinishScreenState extends ConsumerState<ShoppingFinishScreen> {
  String? _transactionId;
  String? _groupExpenseId;
  final Map<String, TextEditingController> _prices =
      <String, TextEditingController>{};
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    for (final TextEditingController c in _prices.values) {
      c.dispose();
    }
    super.dispose();
  }

  TextEditingController _price(String itemId) =>
      _prices.putIfAbsent(itemId, TextEditingController.new);

  Future<void> _recordExpense(ShoppingList list) async {
    CategoryRef? category;
    final String? categoryId = list.categoryId;
    if (categoryId != null) {
      final List<CategoryDto> all =
          ref.read(categoriesProvider).value ?? const <CategoryDto>[];
      for (final CategoryDto c in all) {
        if (c.id == categoryId) {
          category = CategoryRef(
            id: c.id,
            name: c.name,
            systemKey: c.systemKey,
          );
        }
      }
    }
    final Object? created = await context.push<Object?>(
      AppRoutes.newTransactionOf('expense'),
      extra: TransactionPrefill(merchantName: list.store, category: category),
    );
    if (created is TransactionDto && mounted) {
      setState(() => _transactionId = created.id);
    }
  }

  Future<void> _recordGroupExpense(ShoppingList list, String groupId) async {
    final Object? created = await context.push<Object?>(
      Uri(
        path: AppRoutes.newGroupExpense(groupId),
        queryParameters: <String, String>{
          'description': list.store ?? list.name,
          'return': 'created',
        },
      ).toString(),
    );
    if (created is GroupExpenseDetail && mounted) {
      setState(() => _groupExpenseId = created.id);
    }
  }

  Future<void> _finish(
    ShoppingListDetail d, {
    bool withoutPurchase = false,
  }) async {
    if (_busy) {
      return;
    }
    final Map<String, String> prices = <String, String>{};
    if (!withoutPurchase) {
      if (!(_form.currentState?.validate() ?? true)) {
        return;
      }
      for (final MapEntry<String, TextEditingController> e in _prices.entries) {
        final String text = e.value.text.trim();
        if (text.isEmpty) {
          continue;
        }
        final String? v = readAmount(
          context,
          ref,
          text,
          currency: d.list.currency,
        ).value;
        if (v != null) {
          prices[e.key] = v;
        }
      }
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref
          .read(shoppingListProvider(widget.listId).notifier)
          .apply(
            (ShoppingApi api) => api.finish(
              widget.listId,
              transactionId: withoutPurchase ? null : _transactionId,
              groupExpenseId: withoutPurchase ? null : _groupExpenseId,
              prices: prices,
            ),
          );
      if (mounted) {
        showSnack(context, context.l10n.shopDoneTitle);
        context.pop();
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
    final AsyncValue<ShoppingListDetail> value = ref.watch(
      shoppingListProvider(widget.listId),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.shopFinishTitle)),
      body: AsyncValueView<ShoppingListDetail>(
        value: value,
        onRetry: () => ref.invalidate(shoppingListProvider(widget.listId)),
        loadingLabel: l10n.shopListLoading,
        data: (ShoppingListDetail d) => _body(context, l10n, d),
      ),
    );
  }

  Widget _body(
    BuildContext context,
    AppLocalizations l10n,
    ShoppingListDetail d,
  ) {
    final ShoppingList list = d.list;
    final ThemeData theme = Theme.of(context);
    if (!d.can.finish) {
      return MessageStateView(
        icon: Icons.check_circle_outline,
        title: l10n.shopAlreadyDone,
      );
    }
    final bool recorded = _transactionId != null || _groupExpenseId != null;
    final List<ShoppingItem> priced = <ShoppingItem>[
      for (final ShoppingItem i in d.items)
        if ((i.product?.mine ?? false) && i.pricePointId == null) i,
    ];
    final ShoppingGroupRef? group = list.group;
    return Form(
      key: _form,
      child: ListView(
        padding: const EdgeInsets.all(Insets.md),
        children: <Widget>[
          Text(l10n.shopFinishBody),
          const SizedBox(height: Insets.md),
          if (!recorded) ...<Widget>[
            FilledButton.icon(
              onPressed: () => _recordExpense(list),
              icon: const Icon(Icons.receipt_long_outlined),
              label: Text(l10n.shopRecordMyExpense),
            ),
            if (group != null && group.name != null) ...<Widget>[
              const SizedBox(height: Insets.sm),
              OutlinedButton.icon(
                onPressed: () => _recordGroupExpense(list, group.id),
                icon: const Icon(Icons.groups_outlined),
                label: Text(l10n.shopRecordGroupExpense),
              ),
              Text(
                l10n.shopGroupHelp(group.name!),
                style: theme.textTheme.bodySmall,
              ),
            ],
            const Divider(height: Insets.xl),
            OutlinedButton(
              onPressed: _busy ? null : () => _finish(d, withoutPurchase: true),
              child: Text(l10n.shopDoneWithout),
            ),
          ] else ...<Widget>[
            Semantics(
              liveRegion: true,
              child: Text(
                _groupExpenseId != null
                    ? l10n.shopRecordedGroup
                    : l10n.shopRecorded,
                style: theme.textTheme.titleMedium,
              ),
            ),
            const SizedBox(height: Insets.md),
            SectionCard(
              title: l10n.shopPricesTitle,
              children: <Widget>[
                Text(l10n.shopPricesHelp),
                if (priced.isEmpty) Text(l10n.shopNoPricesToAdd),
                for (final ShoppingItem i in priced)
                  AmountField(
                    controller: _price(i.id),
                    label: l10n.shopPriceFor(
                      i.name,
                      shoppingQuantity(l10n, i).isEmpty
                          ? i.quantity
                          : shoppingQuantity(l10n, i),
                    ),
                    currency: list.currency,
                    isRequired: false,
                  ),
              ],
            ),
            const SizedBox(height: Insets.md),
            FilledButton(
              onPressed: _busy ? null : () => _finish(d),
              child: Text(
                _error == null ? l10n.shopMarkDone : l10n.shopTryAgain,
              ),
            ),
          ],
          if (_error case final String e) ...<Widget>[
            const SizedBox(height: Insets.sm),
            Text(e, style: TextStyle(color: theme.colorScheme.error)),
            if (recorded) Text(l10n.shopFinishFailed),
          ],
        ],
      ),
    );
  }
}
