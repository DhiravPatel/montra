import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/gift_register/application/gift_register_providers.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_widgets.dart';

/// The `gift_events` Home widget: upcoming gift events in the next 30 days
/// (in the user's register and the one they co-edit) with planned amounts
/// per currency (`GET /gift-register/upcoming`), with its own loading,
/// empty and error states.
class GiftEventsDashboardCard extends ConsumerWidget {
  /// Creates the card titled [title].
  const GiftEventsDashboardCard({required this.title, super.key});

  /// The widget's name.
  final String title;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<GiftUpcoming> value = ref.watch(giftUpcomingProvider);
    final GiftUpcoming? u = value.value;
    final Widget body;
    if (u != null) {
      body = u.events.isEmpty
          ? Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(l10n.giftDashEmpty),
                  TextButton.icon(
                    onPressed: () => context.push(AppRoutes.giftEventNew()),
                    icon: const Icon(Icons.add),
                    label: Text(l10n.giftAddEvent),
                  ),
                ],
              ),
            )
          : Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                for (final GiftEvent e in u.events)
                  GiftEventTile(
                    event: e,
                    onTap: () => context.push(AppRoutes.giftEvent(e.id)),
                  ),
                if (u.planned.isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.fromLTRB(
                      Insets.md,
                      0,
                      Insets.md,
                      Insets.sm,
                    ),
                    child: Text(
                      l10n.giftDashPlanned(
                        u.planned
                            .map(
                              (Money m) =>
                                  formatMoneyText(m, giftLocale(context)),
                            )
                            .join(' · '),
                      ),
                    ),
                  ),
              ],
            );
    } else if (value.hasError && !value.isLoading) {
      body = Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(giftError(l10n, value.error!)),
            TextButton.icon(
              onPressed: () => ref.invalidate(giftUpcomingProvider),
              icon: const Icon(Icons.refresh),
              label: Text(l10n.actionRetry),
            ),
          ],
        ),
      );
    } else {
      body = Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Center(
          child: Semantics(
            label: l10n.giftLoading,
            child: const CircularProgressIndicator(),
          ),
        ),
      );
    }
    return SectionCard(
      title: title,
      trailing: TextButton(
        onPressed: () => context.push(AppRoutes.gifts),
        child: Text(l10n.actionSeeAll, semanticsLabel: l10n.giftSeeAll),
      ),
      children: <Widget>[body],
    );
  }
}
