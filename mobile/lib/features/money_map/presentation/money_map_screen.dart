import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/money_map/application/money_map_providers.dart';
import 'package:montra_mobile/features/money_map/domain/money_map_display.dart';
import 'package:montra_mobile/features/money_map/presentation/money_map_contacts.dart';
import 'package:montra_mobile/features/money_map/presentation/money_map_widgets.dart';

/// Money Map home (Settings → Money Map): the explainer and Start, then
/// sections with completeness, review dates, the release state, trusted
/// contacts, release rules and the access log.
class MoneyMapScreen extends ConsumerWidget {
  /// Creates the screen.
  const MoneyMapScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<MoneyMapHome> home = ref.watch(moneyMapHomeProvider);
    Future<void> refresh() async {
      ref.invalidate(moneyMapHomeProvider);
      try {
        await ref.read(moneyMapHomeProvider.future);
      } on Object {
        // Shown by the view.
      }
    }

    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.mmTitle),
        actions: <Widget>[
          IconButton(
            tooltip: l10n.mmTrustedTitle,
            icon: const Icon(Icons.people_alt_outlined),
            onPressed: () => context.push(AppRoutes.moneyMapTrusted),
          ),
        ],
      ),
      body: AsyncValueView<MoneyMapHome>(
        value: home,
        onRetry: refresh,
        data: (MoneyMapHome h) => RefreshIndicator(
          onRefresh: refresh,
          child: h.started
              ? MoneyMapHomeBody(home: h)
              : const MoneyMapStartExplainer(),
        ),
      ),
    );
  }
}

/// The started map's home.
class MoneyMapHomeBody extends ConsumerWidget {
  /// Creates the body for [home].
  const MoneyMapHomeBody({required this.home, super.key});

  /// The home data.
  final MoneyMapHome home;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final MoneyMapHome h = home;
    final (String stateText, StatusTone tone) = moneyMapStateLabel(
      l10n,
      h.release.state,
    );
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.only(bottom: Insets.xl),
      children: <Widget>[
        ContentFrame(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              MoneyMapStateBanner(home: h),
              const SizedBox(height: Insets.sm),
              Row(
                children: <Widget>[
                  Expanded(child: Text(l10n.mmReleaseStateTitle)),
                  StatusLabel(text: stateText, tone: tone),
                ],
              ),
              const SizedBox(height: Insets.md),
              _CompletenessCard(home: h),
            ],
          ),
        ),
        ContentFrame(child: SectionHeading(l10n.mmSectionsTitle)),
        for (final MoneyMapSectionSummary s in h.sections)
          ListTile(
            key: Key('moneyMap.section.${s.key.json}'),
            leading: ExcludeSemantics(
              child: Icon(
                !s.relevant
                    ? Icons.remove_circle_outline
                    : (s.filled
                          ? Icons.check_circle_outline
                          : Icons.radio_button_unchecked),
              ),
            ),
            title: Text(moneyMapSectionTitle(l10n, s.key.json)),
            subtitle: Text(
              !s.relevant
                  ? l10n.mmSectionNotRelevant
                  : (s.key == MoneyMapSectionSummaryKey.letter
                        ? (s.filled
                              ? l10n.mmLetterWritten
                              : l10n.mmLetterNotWritten)
                        : l10n.mmSectionCounts(s.entries, s.automatic)),
            ),
            trailing: const Icon(Icons.chevron_right),
            onTap: () => context.push(
              s.key == MoneyMapSectionSummaryKey.letter
                  ? AppRoutes.moneyMapLetter
                  : AppRoutes.moneyMapSection(s.key.json),
            ),
          ),
        ContentFrame(child: MoneyMapContactsSection(home: h)),
        ListTile(
          leading: const ExcludeSemantics(
            child: CircleAvatar(child: Icon(Icons.rule, size: 20)),
          ),
          title: Text(l10n.mmRulesTitle),
          subtitle: Text(
            h.rules.enabled
                ? l10n.mmRulesSummary(
                    h.rules.inactivityDays,
                    h.rules.waitingDays,
                  )
                : l10n.mmRulesOff,
          ),
          trailing: const Icon(Icons.chevron_right),
          onTap: () => context.push(AppRoutes.moneyMapReleaseSettings),
        ),
        ListTile(
          leading: const ExcludeSemantics(
            child: CircleAvatar(child: Icon(Icons.history, size: 20)),
          ),
          title: Text(l10n.mmAccessLogTitle),
          subtitle: Text(l10n.mmAccessLogSubtitle),
          trailing: const Icon(Icons.chevron_right),
          onTap: () => context.push(AppRoutes.moneyMapAccessLog),
        ),
        ListTile(
          leading: const ExcludeSemantics(
            child: CircleAvatar(
              child: Icon(Icons.people_alt_outlined, size: 20),
            ),
          ),
          title: Text(l10n.mmTrustedTitle),
          subtitle: Text(l10n.mmTrustedSubtitle),
          trailing: const Icon(Icons.chevron_right),
          onTap: () => context.push(AppRoutes.moneyMapTrusted),
        ),
        const ContentFrame(child: MoneyMapDisclaimer()),
      ],
    );
  }
}

class _CompletenessCard extends ConsumerWidget {
  const _CompletenessCard({required this.home});

  final MoneyMapHome home;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final MoneyMapCompleteness c = home.completeness;
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Text(
              l10n.mmCompleteness(c.filled, c.relevant, c.percent),
              style: Theme.of(context).textTheme.titleMedium,
            ),
            const SizedBox(height: Insets.sm),
            Semantics(
              label: l10n.mmCompleteness(c.filled, c.relevant, c.percent),
              child: ExcludeSemantics(
                child: LinearProgressIndicator(value: c.percent / 100),
              ),
            ),
            const SizedBox(height: Insets.sm),
            if (home.lastReviewedAt != null)
              Text(
                l10n.mmLastReviewed(
                  moneyMapDate(context, home.lastReviewedAt!),
                ),
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            if (home.nextReviewOn != null)
              Text(
                l10n.mmNextReview(moneyMapDay(context, home.nextReviewOn!)),
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            const SizedBox(height: Insets.sm),
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: OutlinedButton.icon(
                key: const Key('moneyMap.review'),
                icon: const Icon(Icons.fact_check_outlined),
                label: Text(l10n.mmMarkReviewed),
                onPressed: () => runMoneyMapAction(
                  context,
                  () => ref.read(moneyMapHomeProvider.notifier).review(),
                  success: l10n.mmReviewed,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// The release state as the owner must see it: check-ins ("I'm here"),
/// open requests (Deny) in every state before a release, and a release
/// (Revoke).
class MoneyMapStateBanner extends ConsumerWidget {
  /// Creates the banner for [home].
  const MoneyMapStateBanner({required this.home, super.key});

  /// The home data.
  final MoneyMapHome home;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final MoneyMapRelease r = home.release;
    final MoneyMapHomeController ctrl = ref.read(moneyMapHomeProvider.notifier);
    final Widget imHere = FilledButton.icon(
      key: const Key('moneyMap.checkIn'),
      icon: const Icon(Icons.how_to_reg_outlined),
      label: Text(l10n.mmImHere),
      onPressed: () =>
          runMoneyMapAction(context, ctrl.checkIn, success: l10n.mmCheckedIn),
    );
    final List<Widget> requests = <Widget>[
      for (final MoneyMapRequest q in home.pendingRequests)
        Card(
          margin: const EdgeInsets.symmetric(vertical: Insets.xs),
          child: ListTile(
            title: Text(l10n.mmRequestFrom(q.contactName)),
            subtitle: Text(
              <String>[
                moneyMapDate(context, q.requestedAt),
                if ((q.note ?? '').isNotEmpty) q.note!,
              ].join('\n'),
            ),
            trailing: TextButton(
              key: Key('moneyMap.deny.${q.id}'),
              onPressed: () async {
                final bool ok = await showConfirmDialog(
                  context,
                  title: l10n.mmDenyTitle,
                  body: l10n.mmDenyBody(q.contactName),
                  confirmLabel: l10n.mmDeny,
                );
                if (ok && context.mounted) {
                  await runMoneyMapAction(
                    context,
                    () => ctrl.deny(q.id),
                    success: l10n.mmDenied,
                    reauth: true,
                  );
                }
              },
              // Says whose request it denies to a screen reader.
              child: Semantics(
                label: l10n.mmDenyNamed(q.contactName),
                child: ExcludeSemantics(child: Text(l10n.mmDeny)),
              ),
            ),
          ),
        ),
    ];
    switch (r.state) {
      case MoneyMapReleaseState.checkInPending:
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            NoticeBanner(
              tone: NoticeTone.warning,
              title: l10n.mmCheckInTitle,
              message: l10n.mmCheckInBody,
              action: imHere,
            ),
            // A request still open is answered here too (as on the web).
            ...requests,
          ],
        );
      case MoneyMapReleaseState.contactMayRequest:
      case MoneyMapReleaseState.waitingPeriod:
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            NoticeBanner(
              tone: NoticeTone.error,
              title: r.state == MoneyMapReleaseState.waitingPeriod
                  ? l10n.mmWaitingTitle
                  : l10n.mmMayRequestTitle,
              message: r.waitingEndsAt == null
                  ? l10n.mmMayRequestBody
                  : l10n.mmWaitingBody(moneyMapDate(context, r.waitingEndsAt!)),
              action: imHere,
            ),
            ...requests,
          ],
        );
      case MoneyMapReleaseState.released:
        return NoticeBanner(
          tone: NoticeTone.warning,
          title: l10n.mmReleasedBanner(
            r.releasedAt == null ? '' : moneyMapDate(context, r.releasedAt!),
          ),
          message: l10n.mmReleasedBody,
          action: Wrap(
            spacing: Insets.sm,
            children: <Widget>[
              FilledButton(
                key: const Key('moneyMap.revoke'),
                onPressed: () async {
                  final bool ok = await showConfirmDialog(
                    context,
                    title: l10n.mmRevokeTitle,
                    body: l10n.mmRevokeBody,
                    confirmLabel: l10n.mmRevoke,
                    destructive: true,
                  );
                  if (ok && context.mounted) {
                    await runMoneyMapAction(
                      context,
                      ctrl.revoke,
                      success: l10n.mmRevoked,
                    );
                  }
                },
                child: Text(l10n.mmRevoke),
              ),
              OutlinedButton(
                onPressed: () => context.push(AppRoutes.moneyMapAccessLog),
                child: Text(l10n.mmAccessLogTitle),
              ),
            ],
          ),
        );
      case MoneyMapReleaseState.activeOwner:
      case MoneyMapReleaseState.unrecognized:
        return requests.isEmpty
            ? const SizedBox.shrink()
            : Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: requests,
              );
    }
  }
}
