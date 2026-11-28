import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/lend_borrow/application/lend_borrow_providers.dart';
import 'package:montra_mobile/features/lend_borrow/domain/lend_borrow_display.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/lend_borrow_widgets.dart';

/// Everything with one person on one page: net per currency, money
/// records (open first) and things. [userId] is a Montra user; [name] a
/// typed name (private records only).
class LendBorrowPersonScreen extends ConsumerWidget {
  /// Creates the screen.
  const LendBorrowPersonScreen({this.userId, this.name, super.key});

  /// The Montra user.
  final String? userId;

  /// The typed name.
  final String? name;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final LendBorrowPersonKey key = (userId: userId, name: name);
    final AsyncValue<LendBorrowPersonDto> person = ref.watch(
      lendBorrowPersonProvider(key),
    );
    final LendBorrowPersonDto? loaded = person.value;
    Future<void> refresh() async {
      ref.invalidate(lendBorrowPersonProvider(key));
      try {
        await ref.read(lendBorrowPersonProvider(key).future);
      } on Object {
        // Shown by the view.
      }
    }

    final bool canAdd =
        loaded != null &&
        !loaded.person.deleted &&
        (loaded.person.userId != null || (loaded.person.name ?? '').isNotEmpty);
    return Scaffold(
      appBar: AppBar(
        title: Text(
          loaded == null ? l10n.lbPersonTitle : personName(l10n, loaded.person),
        ),
      ),
      floatingActionButton: canAdd
          ? FloatingActionButton.extended(
              heroTag: null,
              onPressed: () => context.push(
                AppRoutes.lendBorrowNewMoneyFor(
                  direction: 'lent',
                  userId: loaded.person.userId,
                  name: loaded.person.userId == null
                      ? loaded.person.name
                      : null,
                ),
              ),
              icon: const Icon(Icons.add),
              label: Text(l10n.lbNewWithPerson),
            )
          : null,
      // The server answers 404 when nothing is recorded with this person
      // (or nothing the user may see): that is an empty page, not an error.
      body: _isNotFound(person)
          ? MessageStateView(
              icon: Icons.person_search_outlined,
              title: l10n.lbPersonNotFoundTitle,
              body: l10n.lbPersonNotFoundBody,
              action: OutlinedButton(
                onPressed: () => context.go(AppRoutes.lendBorrow),
                child: Text(l10n.lbPersonNotFoundAction),
              ),
            )
          : AsyncValueView<LendBorrowPersonDto>(
              value: person,
              onRetry: refresh,
              data: (LendBorrowPersonDto p) => RefreshIndicator(
                onRefresh: refresh,
                child: ListView(
                  physics: const AlwaysScrollableScrollPhysics(),
                  padding: const EdgeInsets.only(bottom: 96),
                  children: <Widget>[
                    ContentFrame(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: <Widget>[
                          LendBorrowTotalsCard(
                            totals: p.totals,
                            title: l10n.lbNetWithPerson,
                          ),
                          const SizedBox(height: Insets.sm),
                          const RecordedNote(),
                        ],
                      ),
                    ),
                    ContentFrame(child: SectionHeading(l10n.lbTabMoney)),
                    if (p.ious.isEmpty)
                      ContentFrame(
                        child: Text(
                          l10n.lbPersonNoMoney,
                          style: Theme.of(context).textTheme.bodyMedium
                              ?.copyWith(
                                color: Theme.of(context)
                                    .colorScheme
                                    .onSurfaceVariant,
                              ),
                        ),
                      )
                    else
                      for (final Ioudto x in p.ious) IouTile(iou: x),
                    ContentFrame(child: SectionHeading(l10n.lbTabThings)),
                    if (p.items.isEmpty)
                      ContentFrame(
                        child: Text(
                          l10n.lbPersonNoThings,
                          style: Theme.of(context).textTheme.bodyMedium
                              ?.copyWith(
                                color: Theme.of(context)
                                    .colorScheme
                                    .onSurfaceVariant,
                              ),
                        ),
                      )
                    else
                      for (final ItemLoanDto x in p.items)
                        ItemLoanTile(item: x),
                    const SizedBox(height: Insets.lg),
                  ],
                ),
              ),
            ),
    );
  }

  static bool _isNotFound(AsyncValue<LendBorrowPersonDto> value) =>
      !value.isLoading &&
      value.error is ApiException &&
      (value.error! as ApiException).code == ErrorObjectCode.notFound;
}
