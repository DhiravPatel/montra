import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/formatting/file_size.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/receipts/presentation/file_actions.dart';
import 'package:montra_mobile/features/things_i_own/application/things_i_own_providers.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_display.dart';
import 'package:montra_mobile/features/things_i_own/presentation/claim_pack_screen.dart';
import 'package:montra_mobile/features/things_i_own/presentation/owned_item_sheets.dart';
import 'package:montra_mobile/features/things_i_own/presentation/things_i_own_widgets.dart';

OwnedItemController _controller(WidgetRef ref, String id) =>
    ref.read(ownedItemProvider(id).notifier);

Future<bool> _confirmRemove(BuildContext context, String what) =>
    showConfirmDialog(
      context,
      title: context.l10n.tioRemoveTitle(what),
      body: context.l10n.tioRemoveBody,
      confirmLabel: context.l10n.tioRemove,
      destructive: true,
    );

Widget _empty(BuildContext context, String text) => Padding(
  padding: const EdgeInsets.symmetric(
    horizontal: Insets.md,
    vertical: Insets.sm,
  ),
  child: Text(text, style: Theme.of(context).textTheme.bodyMedium),
);

Widget _addButton(String label, IconData icon, VoidCallback onPressed) => Align(
  alignment: AlignmentDirectional.centerStart,
  child: Padding(
    padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
    child: TextButton.icon(
      onPressed: onPressed,
      icon: Icon(icon),
      label: Text(label),
    ),
  ),
);

/// The warranty, the return window and extended warranties or insurance.
class CoverageSection extends ConsumerWidget {
  /// Creates the section.
  const CoverageSection({required this.item, required this.locked, super.key});

  /// The item.
  final OwnedItemDetail item;

  /// Whether nothing can change (the item's life ended).
  final bool locked;

  Future<void> _edit(
    BuildContext context,
    WidgetRef ref, [
    OwnedCoverage? original,
  ]) async {
    final AppLocalizations l10n = context.l10n;
    final CoverageDraft? d = await showCoverageSheet(
      context,
      currency: item.price.currency,
      original: original,
    );
    if (d == null || !context.mounted) {
      return;
    }
    await runOwnedAction(
      context,
      ref,
      item.id,
      () => _controller(ref, item.id).saveCoverage(
        (int version) => OwnedCoverageWrite(
          version: version,
          kind: OwnedCoverageWriteKind.fromJson(d.kind),
          provider: d.provider,
          endsOn: d.endsOn,
          startsOn: d.startsOn,
          policyRefLabel: d.policyRefLabel,
          cost: d.cost,
          costCurrency: d.costCurrency,
          costTransactionId: d.costTransactionId,
        ),
        coverageId: original?.id,
      ),
      message: l10n.tioSaved,
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final OwnedWarranty? w = item.warranty;
    final String? returnCloses = item.returnClosesOn;
    return ContentFrame(
      child: SectionCard(
        title: l10n.tioCoverSection,
        children: <Widget>[
          if (returnCloses != null)
            DetailRow(
              label: l10n.tioReturnWindowLabel,
              value: l10n.tioReturnUntil(
                LocalDates.display(returnCloses, locale: locale),
              ),
            ),
          if (w != null)
            DetailRow(
              label: l10n.tioWarrantyLabel,
              value: l10n.tioWarrantyValue(
                w.months,
                LocalDates.display(w.startOn, locale: locale),
                LocalDates.display(w.endsOn, locale: locale),
              ),
            )
          else
            _empty(context, l10n.tioNoWarranty),
          if (w?.starts.json == 'carried_over')
            _empty(context, l10n.tioWarrantyCarriedOver),
          for (final OwnedCoverage c in item.coverages)
            ListTile(
              leading: const ExcludeSemantics(
                child: Icon(Icons.verified_user_outlined),
              ),
              title: Text(
                '${coverageKindLabel(l10n, c.kind.json)} · ${c.provider}',
              ),
              subtitle: Text(
                <String>[
                  l10n.tioCoverageEndsOn(
                    LocalDates.display(c.endsOn, locale: locale),
                  ),
                  if (c.policyRefLabel case final String ref)
                    l10n.tioCoveragePolicyEnding(ref),
                  if (c.cost case final Money cost)
                    formatMoney(context, ref, cost),
                  if (!c.active) l10n.tioCoverageEnded,
                ].join(' · '),
              ),
              trailing: locked
                  ? null
                  : PopupMenuButton<String>(
                      tooltip: l10n.actionMore,
                      onSelected: (String a) async {
                        if (a == 'edit') {
                          await _edit(context, ref, c);
                        } else if (await _confirmRemove(
                              context,
                              coverageKindLabel(l10n, c.kind.json),
                            ) &&
                            context.mounted) {
                          await runOwnedAction(
                            context,
                            ref,
                            item.id,
                            () =>
                                _controller(ref, item.id).removeCoverage(c.id),
                            message: l10n.tioRemoved,
                          );
                        }
                      },
                      itemBuilder: (BuildContext context) =>
                          <PopupMenuEntry<String>>[
                            PopupMenuItem<String>(
                              value: 'edit',
                              child: Text(l10n.actionEdit),
                            ),
                            PopupMenuItem<String>(
                              value: 'remove',
                              child: Text(l10n.tioRemove),
                            ),
                          ],
                    ),
            ),
          if (!locked)
            _addButton(
              l10n.tioCoverageAdd,
              Icons.add,
              () => _edit(context, ref),
            ),
        ],
      ),
    );
  }
}

/// Photos, the invoice, the warranty card and job cards.
class DocumentsSection extends ConsumerWidget {
  /// Creates the section.
  const DocumentsSection({required this.item, required this.locked, super.key});

  /// The item.
  final OwnedItemDetail item;

  /// Whether nothing can change.
  final bool locked;

  Future<void> _add(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final ({String fileId, String kind})? doc = await pickOwnedDocument(
      context,
      ref,
    );
    if (doc == null || !context.mounted) {
      return;
    }
    await runOwnedAction(
      context,
      ref,
      item.id,
      () => _controller(
        ref,
        item.id,
      ).addDocument(doc.fileId, OwnedDocumentWriteKind.fromJson(doc.kind)),
      message: l10n.tioDocAdded,
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return ContentFrame(
      child: SectionCard(
        title: l10n.tioDocsSection,
        children: <Widget>[
          if (item.documents.isEmpty) _empty(context, l10n.tioDocsEmpty),
          for (final OwnedDocument d in item.documents)
            ListTile(
              leading: ExcludeSemantics(
                child: Icon(documentKindIcon(d.kind.json)),
              ),
              title: Text(documentKindLabel(l10n, d.kind.json)),
              subtitle: Text(
                <String>[
                  ?d.filename,
                  if (d.sizeBytes != null) formatFileSize(l10n, d.sizeBytes),
                ].join(' · '),
              ),
              onTap: () => openPrivateFile(
                context,
                fileId: d.fileId,
                name: d.filename ?? documentKindLabel(l10n, d.kind.json),
              ),
              trailing: locked
                  ? null
                  : IconButton(
                      tooltip: l10n.tioRemove,
                      icon: const Icon(Icons.delete_outline),
                      onPressed: () async {
                        if (await _confirmRemove(
                              context,
                              documentKindLabel(l10n, d.kind.json),
                            ) &&
                            context.mounted) {
                          await runOwnedAction(
                            context,
                            ref,
                            item.id,
                            () => _controller(
                              ref,
                              item.id,
                            ).removeDocument(d.fileId),
                            message: l10n.tioRemoved,
                          );
                        }
                      },
                    ),
            ),
          if (!locked)
            _addButton(
              l10n.tioDocAdd,
              Icons.attach_file,
              () => _add(context, ref),
            ),
        ],
      ),
    );
  }
}

/// Service schedules: every N months, every N km or hours, or both.
class SchedulesSection extends ConsumerWidget {
  /// Creates the section.
  const SchedulesSection({required this.item, required this.locked, super.key});

  /// The item.
  final OwnedItemDetail item;

  /// Whether nothing can change.
  final bool locked;

  String? get _unit => item.usageSettings?.unit?.json;

  Future<void> _edit(
    BuildContext context,
    WidgetRef ref, [
    OwnedSchedule? original,
  ]) async {
    final AppLocalizations l10n = context.l10n;
    final ScheduleDraft? d = await showScheduleSheet(
      context,
      unit: _unit,
      original: original,
    );
    if (d == null || !context.mounted) {
      return;
    }
    await runOwnedAction(
      context,
      ref,
      item.id,
      () => _controller(ref, item.id).saveSchedule(
        (int version) => OwnedScheduleWrite(
          version: version,
          label: d.label,
          everyMonths: d.everyMonths,
          everyUsage: d.everyUsage,
          lastServiceOn: d.lastServiceOn,
          lastReading: d.lastReading,
        ),
        scheduleId: original?.id,
      ),
      message: l10n.tioSaved,
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String unitName = usageUnitLabel(l10n, _unit);
    return ContentFrame(
      child: SectionCard(
        title: l10n.tioSchedulesTitle,
        children: <Widget>[
          if (item.schedules.isEmpty) _empty(context, l10n.tioSchedulesEmpty),
          for (final OwnedSchedule s in item.schedules)
            ListTile(
              leading: ExcludeSemantics(
                child: Icon(
                  s.due ? Icons.build_circle_outlined : Icons.event_repeat,
                ),
              ),
              title: Text(s.label),
              subtitle: Text(
                <String>[
                  if (s.everyMonths case final int m) l10n.tioEveryMonths(m),
                  if (s.everyUsage case final int u)
                    l10n.tioEveryUsage('$u', unitName),
                  if (s.nextDueOn case final String on)
                    l10n.tioNextDueOn(LocalDates.display(on, locale: locale)),
                  if (s.nextDueReading case final int r)
                    l10n.tioNextDueAt('$r', unitName),
                  if (s.due) l10n.tioServiceDueBadge,
                ].join(' · '),
              ),
              trailing: locked
                  ? null
                  : PopupMenuButton<String>(
                      tooltip: l10n.actionMore,
                      onSelected: (String a) async {
                        if (a == 'edit') {
                          await _edit(context, ref, s);
                        } else if (await _confirmRemove(context, s.label) &&
                            context.mounted) {
                          await runOwnedAction(
                            context,
                            ref,
                            item.id,
                            () =>
                                _controller(ref, item.id).removeSchedule(s.id),
                            message: l10n.tioRemoved,
                          );
                        }
                      },
                      itemBuilder: (BuildContext context) =>
                          <PopupMenuEntry<String>>[
                            PopupMenuItem<String>(
                              value: 'edit',
                              child: Text(l10n.actionEdit),
                            ),
                            PopupMenuItem<String>(
                              value: 'remove',
                              child: Text(l10n.tioRemove),
                            ),
                          ],
                    ),
            ),
          if (!locked)
            _addButton(
              l10n.tioScheduleAdd,
              Icons.add,
              () => _edit(context, ref),
            ),
        ],
      ),
    );
  }
}

/// Services and repairs, with their costs (voided ones stay in the list).
class ServicesSection extends ConsumerWidget {
  /// Creates the section.
  const ServicesSection({required this.item, required this.locked, super.key});

  /// The item.
  final OwnedItemDetail item;

  /// Whether nothing can change.
  final bool locked;

  Future<void> _add(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final ServiceDraft? d = await showServiceSheet(
      context,
      currency: item.price.currency,
      schedules: item.schedules,
      unit: item.usageSettings?.unit?.json,
    );
    if (d == null || !context.mounted) {
      return;
    }
    final String key = Idempotency.generateKey();
    await runOwnedAction(
      context,
      ref,
      item.id,
      () => _controller(ref, item.id).addService(
        (int version) => OwnedServiceInput(
          version: version,
          kind: OwnedServiceInputKind.fromJson(d.kind),
          servicedOn: d.servicedOn,
          provider: d.provider,
          cost: d.cost,
          costCurrency: d.costCurrency,
          transactionId: d.transactionId,
          createExpense: d.accountId == null
              ? null
              : OwnedServiceInputCreateExpenseStruct(accountId: d.accountId!),
          underWarranty: d.underWarranty,
          notes: d.notes,
          reading: d.reading,
          scheduleId: d.scheduleId,
          documents: d.jobCardFileIds.isEmpty
              ? null
              : <OwnedDocumentInput>[
                  for (final String fileId in d.jobCardFileIds)
                    OwnedDocumentInput(
                      fileId: fileId,
                      kind: OwnedDocumentInputKind.jobCard,
                    ),
                ],
        ),
        key: key,
        finance: d.accountId != null || d.transactionId != null,
      ),
      message: l10n.tioServiceAdded,
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return ContentFrame(
      child: SectionCard(
        title: l10n.tioServicesTitle,
        children: <Widget>[
          if (item.services.isEmpty) _empty(context, l10n.tioServicesEmpty),
          for (final OwnedService s in item.services)
            ListTile(
              leading: ExcludeSemantics(
                child: Icon(
                  s.kind.json == 'repair'
                      ? Icons.build_outlined
                      : Icons.miscellaneous_services_outlined,
                ),
              ),
              title: Text(
                <String>[
                  serviceKindLabel(l10n, s.kind.json),
                  ?s.provider,
                ].join(' · '),
              ),
              subtitle: Text(
                <String>[
                  LocalDates.display(s.servicedOn, locale: locale),
                  if (s.cost case final Money cost)
                    formatMoney(context, ref, cost),
                  if (s.underWarranty) l10n.tioUnderWarranty,
                  if (s.voided) l10n.tioVoided,
                ].join(' · '),
              ),
              onTap: s.transactionId == null
                  ? null
                  : () => context.push(
                      AppRoutes.transactionDetail(s.transactionId!),
                    ),
              trailing: locked || s.voided
                  ? null
                  : IconButton(
                      tooltip: l10n.tioServiceVoid,
                      icon: const Icon(Icons.block),
                      onPressed: () async {
                        final bool ok = await showConfirmDialog(
                          context,
                          title: l10n.tioServiceVoidTitle,
                          body: l10n.tioServiceVoidBody,
                          confirmLabel: l10n.tioServiceVoid,
                          destructive: true,
                        );
                        if (ok && context.mounted) {
                          await runOwnedAction(
                            context,
                            ref,
                            item.id,
                            () => _controller(ref, item.id).voidService(s.id),
                            message: l10n.tioServiceVoided,
                          );
                        }
                      },
                    ),
            ),
          if (!locked)
            _addButton(l10n.tioServiceAdd, Icons.add, () => _add(context, ref)),
        ],
      ),
    );
  }
}

/// Usage readings and "Used it" check-ins.
class UsageSection extends ConsumerWidget {
  /// Creates the section.
  const UsageSection({required this.item, required this.locked, super.key});

  /// The item.
  final OwnedItemDetail item;

  /// Whether nothing can change.
  final bool locked;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    if (item.usage.isEmpty && item.checkIns == 0) {
      return const SizedBox.shrink();
    }
    final String unitName = usageUnitLabel(
      l10n,
      item.usageSettings?.unit?.json,
    );
    return ContentFrame(
      child: SectionCard(
        title: l10n.tioUsageTitle,
        children: <Widget>[
          DetailRow(label: l10n.tioCheckInsCount, value: '${item.checkIns}'),
          if (item.latestReading case final int r)
            DetailRow(label: l10n.tioLatestReading, value: '$r $unitName'),
          for (final OwnedUsageEntry u in item.usage.take(20))
            ListTile(
              dense: true,
              title: Text(
                u.kind.json == 'reading'
                    ? l10n.tioTimelineReading('${u.reading ?? ''}')
                    : l10n.tioTimelineCheckIn,
              ),
              subtitle: Text(
                <String>[
                  LocalDates.display(u.recordedOn, locale: locale),
                  if (u.source.json == 'price_book') l10n.tioFromPriceBook,
                ].join(' · '),
              ),
              trailing: locked
                  ? null
                  : IconButton(
                      tooltip: l10n.tioRemove,
                      icon: const Icon(Icons.delete_outline),
                      onPressed: () async {
                        if (await _confirmRemove(
                              context,
                              u.kind.json == 'reading'
                                  ? l10n.tioReadingWord
                                  : l10n.tioCheckInWord,
                            ) &&
                            context.mounted) {
                          await runOwnedAction(
                            context,
                            ref,
                            item.id,
                            () => _controller(ref, item.id).removeUsage(u.id),
                            message: l10n.tioRemoved,
                          );
                        }
                      },
                    ),
            ),
        ],
      ),
    );
  }
}

/// The claim log: open, approved, rejected, repaired or replaced.
class ClaimsSection extends ConsumerWidget {
  /// Creates the section.
  const ClaimsSection({required this.item, required this.locked, super.key});

  /// The item.
  final OwnedItemDetail item;

  /// Whether nothing can change.
  final bool locked;

  Future<void> _log(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final ClaimDraft? d = await showClaimSheet(context);
    if (d == null || !context.mounted) {
      return;
    }
    await runOwnedAction(
      context,
      ref,
      item.id,
      () => _controller(ref, item.id).openClaim(
        (int version) => OwnedClaimInput(
          version: version,
          kind: OwnedClaimInputKind.fromJson(d.kind),
          openedOn: d.openedOn,
          referenceLabel: d.referenceLabel,
          issueDescription: d.issueDescription,
        ),
      ),
      message: l10n.tioClaimLogged,
    );
  }

  Future<void> _update(
    BuildContext context,
    WidgetRef ref,
    OwnedClaim c,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final ClaimDraft? d = await showClaimSheet(context, original: c);
    if (d == null || !context.mounted) {
      return;
    }
    await runOwnedAction(
      context,
      ref,
      item.id,
      () => _controller(ref, item.id).updateClaim(
        c.id,
        OwnedClaimPatch(
          version: c.version,
          status: d.status == null
              ? null
              : OwnedClaimPatchStatus.fromJson(d.status!),
          closedOn: d.closedOn,
          outcome: d.outcome,
          referenceLabel: d.referenceLabel,
          issueDescription: d.issueDescription,
        ),
      ),
      message: l10n.tioSaved,
    );
  }

  Future<void> _replace(
    BuildContext context,
    WidgetRef ref,
    OwnedClaim c,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final ReplacementDraft? d = await showReplacementSheet(
      context,
      itemName: item.name,
    );
    if (d == null || !context.mounted) {
      return;
    }
    final String key = Idempotency.generateKey();
    OwnedItemDetail? created;
    final bool ok = await runOwnedAction(
      context,
      ref,
      item.id,
      () async => created = await _controller(ref, item.id).replace(
        c.id,
        OwnedReplacementInput(
          version: c.version,
          name: d.name,
          model: d.model,
          serialNumber: d.serialNumber,
          receivedOn: d.receivedOn,
          outcome: d.outcome,
        ),
        key: key,
      ),
      message: l10n.tioReplacementDone,
    );
    final OwnedItemDetail? next = created;
    if (ok && next != null && context.mounted) {
      await context.push(AppRoutes.ownedItem(next.id));
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return ContentFrame(
      child: SectionCard(
        title: l10n.tioClaimsTitle,
        children: <Widget>[
          if (item.claims.isEmpty) _empty(context, l10n.tioClaimsEmpty),
          for (final OwnedClaim c in item.claims)
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: Insets.md,
                vertical: Insets.sm,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Wrap(
                    spacing: Insets.sm,
                    runSpacing: Insets.xs,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: <Widget>[
                      Text(
                        claimKindLabel(l10n, c.kind.json),
                        style: Theme.of(context).textTheme.titleSmall,
                      ),
                      StatusLabel(
                        text: claimStatusLabel(l10n, c.status.json),
                        tone: c.status.json == 'open'
                            ? StatusTone.caution
                            : StatusTone.neutral,
                      ),
                    ],
                  ),
                  Text(
                    <String>[
                      l10n.tioClaimOpenedOnValue(
                        LocalDates.display(c.openedOn, locale: locale),
                      ),
                      if (c.referenceLabel case final String r)
                        l10n.tioClaimReferenceValue(r),
                      if (c.closedOn case final String closed)
                        l10n.tioClaimClosedOnValue(
                          LocalDates.display(closed, locale: locale),
                        ),
                    ].join(' · '),
                  ),
                  if (c.issueDescription case final String issue)
                    Text(issue, style: Theme.of(context).textTheme.bodySmall),
                  if (c.outcome case final String outcome)
                    Text(
                      l10n.tioClaimOutcomeValue(outcome),
                      style: Theme.of(context).textTheme.bodySmall,
                    ),
                  if (c.replacementItemId case final String newId)
                    TextButton(
                      onPressed: () => context.push(AppRoutes.ownedItem(newId)),
                      child: Text(l10n.tioOpenReplacement),
                    ),
                  if (!locked && c.status.json != 'replaced')
                    Wrap(
                      spacing: Insets.sm,
                      children: <Widget>[
                        TextButton(
                          onPressed: () => _update(context, ref, c),
                          child: Text(l10n.tioClaimUpdate),
                        ),
                        TextButton(
                          onPressed: () => context.push(
                            AppRoutes.ownedItemClaimPack(
                              item.id,
                              claimId: c.id,
                            ),
                          ),
                          child: Text(l10n.tioClaimPackCreate),
                        ),
                        TextButton(
                          onPressed: () => _replace(context, ref, c),
                          child: Text(l10n.tioReplacementTitle),
                        ),
                      ],
                    ),
                ],
              ),
            ),
          if (!locked)
            _addButton(l10n.tioClaimLog, Icons.add, () => _log(context, ref)),
        ],
      ),
    );
  }
}

/// Claim packs made so far. Each is a private PDF: "Share" asks for a
/// short-lived link, downloads it and opens the share sheet.
class ClaimPacksSection extends ConsumerWidget {
  /// Creates the section.
  const ClaimPacksSection({required this.item, super.key});

  /// The item.
  final OwnedItemDetail item;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (item.claimPacks.isEmpty) {
      return const SizedBox.shrink();
    }
    return ContentFrame(
      child: SectionCard(
        title: context.l10n.tioClaimPacksTitle,
        children: <Widget>[
          for (final OwnedClaimPack p in item.claimPacks)
            ClaimPackTile(itemId: item.id, pack: p),
        ],
      ),
    );
  }
}
