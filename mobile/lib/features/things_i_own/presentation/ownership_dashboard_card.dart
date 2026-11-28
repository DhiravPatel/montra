import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/things_i_own/application/things_i_own_providers.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_display.dart';

/// The Home widget `ownership`: return windows, warranties and cover
/// ending in the next 60 days and services due, with how many items are
/// tracked, returnable, lent or in repair. Has its own loading, empty and
/// error states.
class OwnershipDashboardCard extends ConsumerWidget {
  /// Creates the card; [title] is the widget's name.
  const OwnershipDashboardCard({required this.title, super.key});

  /// The widget's name.
  final String title;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final AsyncValue<OwnershipSummary> summary = ref.watch(
      ownershipSummaryProvider,
    );
    final OwnershipSummary? s = summary.value;
    final Widget body;
    if (s == null) {
      body = summary.hasError && !summary.isLoading
          ? Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(describeError(l10n, summary.error!)),
                  TextButton(
                    onPressed: () => ref.invalidate(ownershipSummaryProvider),
                    child: Text(l10n.actionRetry),
                  ),
                ],
              ),
            )
          : Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Semantics(
                label: l10n.loadingLabel,
                child: const LinearProgressIndicator(),
              ),
            );
    } else if (s.active == 0) {
      body = Padding(
        padding: const EdgeInsets.fromLTRB(
          Insets.md,
          Insets.xs,
          Insets.md,
          Insets.md,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(l10n.tioWidgetEmpty),
            const SizedBox(height: Insets.sm),
            OutlinedButton.icon(
              onPressed: () => context.push(AppRoutes.thingsIOwnNew),
              icon: const Icon(Icons.add),
              label: Text(l10n.tioAdd),
            ),
          ],
        ),
      );
    } else {
      String when(OwnershipSoon x) {
        final String? on = x.onValue;
        return on == null
            ? soonKindLabel(l10n, x.kind.json)
            : '${soonKindLabel(l10n, x.kind.json)} · '
                  '${LocalDates.display(on, locale: locale)}';
      }

      body = Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(
              <String>[
                l10n.tioWidgetActive(s.active),
                if (s.returnable > 0) l10n.tioWidgetReturnable(s.returnable),
                if (s.lent > 0) l10n.tioWidgetLent(s.lent),
                if (s.inRepair > 0) l10n.tioWidgetInRepair(s.inRepair),
              ].join(' · '),
            ),
          ),
          if (s.coverageEnding.isEmpty && s.serviceDue.isEmpty)
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Text(l10n.tioWidgetNothingSoon),
            ),
          if (s.coverageEnding.isNotEmpty) ...<Widget>[
            Padding(
              padding: const EdgeInsets.fromLTRB(
                Insets.md,
                Insets.md,
                Insets.md,
                0,
              ),
              child: Text(
                l10n.tioWidgetCoverageEnding,
                style: Theme.of(context).textTheme.titleSmall,
              ),
            ),
            for (final OwnershipSoon x in s.coverageEnding)
              DetailRow(
                label: x.name,
                value: when(x),
                onTap: () => context.push(AppRoutes.ownedItem(x.itemId)),
              ),
          ],
          if (s.serviceDue.isNotEmpty) ...<Widget>[
            Padding(
              padding: const EdgeInsets.fromLTRB(
                Insets.md,
                Insets.md,
                Insets.md,
                0,
              ),
              child: Text(
                l10n.tioWidgetServiceDue,
                style: Theme.of(context).textTheme.titleSmall,
              ),
            ),
            for (final OwnershipSoon x in s.serviceDue)
              DetailRow(
                label: x.name,
                value: when(x),
                onTap: () => context.push(AppRoutes.ownedItem(x.itemId)),
              ),
          ],
        ],
      );
    }
    return SectionCard(
      title: title,
      trailing: TextButton(
        onPressed: () => context.push(AppRoutes.thingsIOwn),
        child: Text(l10n.actionSeeAll, semanticsLabel: l10n.tioWidgetOpen),
      ),
      children: <Widget>[body],
    );
  }
}
