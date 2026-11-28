import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/files/file_widgets.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/formatting/file_size.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/hero_surface.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/insurance/application/insurance_providers.dart';
import 'package:montra_mobile/features/insurance/data/insurance_api.dart';
import 'package:montra_mobile/features/insurance/domain/insurance_display.dart';
import 'package:montra_mobile/features/insurance/presentation/insurance_sheets.dart';
import 'package:montra_mobile/features/insurance/presentation/insurance_widgets.dart';
import 'package:montra_mobile/features/receipts/presentation/file_actions.dart';

/// One policy (WAVE4 §2): its status today (active, in grace or lapsed as
/// recorded, or how it ended), the premium schedule with a state per due
/// date and a way to pay each one (link a transaction or record the
/// expense), payments with "Add to Tax Saver" for a paid premium (never
/// automatic), reinstate, renew, end, reopen and delete, the terms kept
/// as history, the claims log and the documents. Someone else's policy
/// answers 404 (shown as not found).
class PolicyDetailScreen extends ConsumerWidget {
  /// Creates the screen for policy [id].
  const PolicyDetailScreen({required this.id, super.key});

  /// The policy's ID.
  final String id;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<InsurancePolicyDetail> detail = ref.watch(
      insurancePolicyProvider(id),
    );
    return Scaffold(
      appBar: AppBar(title: Text(detail.value?.policy.label ?? l10n.insPolicy)),
      body: AsyncValueView<InsurancePolicyDetail>(
        value: detail,
        loadingLabel: l10n.insLoading,
        onRetry: () => ref.invalidate(insurancePolicyProvider(id)),
        data: (InsurancePolicyDetail d) => _Body(detail: d),
      ),
    );
  }
}

class _Body extends ConsumerStatefulWidget {
  const _Body({required this.detail});

  final InsurancePolicyDetail detail;

  @override
  ConsumerState<_Body> createState() => _BodyState();
}

class _BodyState extends ConsumerState<_Body> {
  bool _busy = false;

  InsurancePolicyDetail get d => widget.detail;
  InsurancePolicy get p => d.policy;

  /// Runs a write and says how it went; a stale version reloads the
  /// policy (the controller does) and says so.
  Future<bool> _run(
    Future<Object?> Function(InsuranceApi api) call, {
    String? done,
  }) async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _busy = true);
    try {
      await ref.read(insuranceControllerProvider).run(call);
      if (mounted && done != null) {
        showSnack(context, done);
      }
      return true;
    } on Object catch (e) {
      if (mounted) {
        showSnack(context, insuranceErrorText(l10n, e));
      }
      return false;
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  Future<void> _reinstate() async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.insReinstateTitle,
      body: l10n.insReinstateBody,
      confirmLabel: l10n.insReinstate,
    );
    if (ok && mounted) {
      await _run(
        (InsuranceApi api) => api.reinstate(p.id, p.version),
        done: l10n.insReinstated,
      );
    }
  }

  Future<void> _reopen() => _run(
    (InsuranceApi api) => api.reopen(p.id, p.version),
    done: context.l10n.insReopened,
  );

  Future<void> _delete() async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.insDeleteTitle,
      body: l10n.insDeleteBody,
      confirmLabel: l10n.insDelete,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    final GoRouter router = GoRouter.of(context);
    final bool deleted = await _run(
      (InsuranceApi api) => api.delete(p.id, p.version),
      done: l10n.insDeleted,
    );
    if (deleted) {
      if (router.canPop()) {
        router.pop();
      } else {
        router.go(AppRoutes.insurance);
      }
    }
  }

  Future<void> _removePayment(InsurancePremiumPayment pay) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.insRemovePaymentTitle,
      body: l10n.insRemovePaymentBody,
      confirmLabel: l10n.insRemovePayment,
      destructive: true,
    );
    if (ok && mounted) {
      await _run(
        (InsuranceApi api) => api.removePayment(p.id, pay.id),
        done: l10n.insPaymentRemoved,
      );
    }
  }

  /// Opens Tax Saver's own add-entry form for the payment's year and
  /// category, starting from the linked transaction. Nothing is added
  /// until the person saves it there.
  void _addToTaxSaver(InsurancePremiumPayment pay) {
    final InsuranceTaxHint hint = pay.taxSaver!;
    final InsuranceTransactionRef tx = pay.transaction!;
    final String locale = Localizations.localeOf(context).toString();
    context.push(
      AppRoutes.taxSaverEntryNew(
        hint.year,
        category: hint.category.json,
        transactionId: tx.id,
        transactionLabel: <String>[
          p.label,
          LocalDates.display(tx.localDate, locale: locale),
          formatMoneyText(tx.amount, locale),
        ].join(' · '),
      ),
    );
  }

  Future<void> _attachDocument({String? claimId}) async {
    final AppLocalizations l10n = context.l10n;
    final PickedFile? picked = await pickFileFor(
      context,
      ref,
      purpose: UploadPurpose.insuranceDocument,
    );
    if (picked == null || !mounted) {
      return;
    }
    final FileDto? file = await uploadWithProgress(
      context,
      file: picked,
      purpose: UploadPurpose.insuranceDocument,
    );
    if (file == null || !mounted) {
      return;
    }
    await _run(
      (InsuranceApi api) => claimId == null
          ? api.attach(p.id, file.id)
          : api.attachClaim(claimId, file.id),
      done: l10n.insDocumentAttached,
    );
  }

  Future<void> _detachDocument(InsuranceDocument doc, {String? claimId}) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.insDetachTitle,
      body: l10n.insDetachBody,
      confirmLabel: l10n.insDetach,
      destructive: true,
    );
    if (ok && mounted) {
      await _run(
        (InsuranceApi api) => claimId == null
            ? api.detach(p.id, doc.fileId)
            : api.detachClaim(claimId, doc.fileId),
        done: l10n.insDocumentDetached,
      );
    }
  }

  Future<void> _deleteClaim(InsuranceClaim c) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.insClaimDeleteTitle,
      body: l10n.insClaimDeleteBody,
      confirmLabel: l10n.insDelete,
      destructive: true,
    );
    if (ok && mounted) {
      await _run(
        (InsuranceApi api) => api.deleteClaim(c.id, c.version),
        done: l10n.insClaimDeleted,
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final InsurancePolicyActions a = d.actions;
    final InsurancePolicyTerm term = p.term;
    String day(String v) => LocalDates.display(v, locale: locale);
    const Widget gap = SizedBox(height: Insets.md);
    return ScrollableContent(
      children: <Widget>[
        _Hero(detail: d),
        gap,
        Wrap(
          spacing: Insets.sm,
          runSpacing: Insets.sm,
          children: <Widget>[
            if (a.edit)
              OutlinedButton.icon(
                onPressed: _busy
                    ? null
                    : () => context.push(AppRoutes.insurancePolicyEdit(p.id)),
                icon: const Icon(Icons.edit_outlined),
                label: Text(l10n.insEdit),
              ),
            if (a.reinstate)
              FilledButton(
                onPressed: _busy ? null : _reinstate,
                child: Text(l10n.insReinstate),
              ),
            if (a.renew)
              OutlinedButton(
                onPressed: _busy
                    ? null
                    : () => showInsuranceSheet(context, RenewSheet(detail: d)),
                child: Text(l10n.insRenew),
              ),
            if (a.end)
              OutlinedButton(
                onPressed: _busy
                    ? null
                    : () => showInsuranceSheet(context, EndSheet(policy: p)),
                child: Text(l10n.insEnd),
              ),
            if (a.reopen)
              OutlinedButton(
                onPressed: _busy ? null : _reopen,
                child: Text(l10n.insReopen),
              ),
          ],
        ),
        gap,
        SectionCard(
          title: l10n.insDetailsTitle,
          children: <Widget>[
            DetailRow(
              label: l10n.insKind,
              value: insuranceKindLabel(l10n, p.kind.json),
            ),
            if ((p.insurerLabel ?? '').isNotEmpty)
              DetailRow(label: l10n.insInsurer, value: p.insurerLabel),
            if ((p.refLast4 ?? '').isNotEmpty)
              DetailRow(
                label: l10n.insRefRow,
                value: '•••• ${p.refLast4}',
                semanticsValue: l10n.insRefSemantics(p.refLast4!),
              ),
            if (p.coveredPeople.isNotEmpty)
              DetailRow(
                label: l10n.insCoveredPeople,
                value: p.coveredPeople.join(', '),
              ),
            if (p.nominees.isNotEmpty)
              DetailRow(label: l10n.insNominees, value: p.nominees.join(', ')),
            if (term.cover != null)
              DetailRow(label: l10n.insCoverRow, child: MoneyText(term.cover!)),
            if (term.premium != null && term.frequency != null)
              DetailRow(
                label: l10n.insPremiumRow,
                value:
                    '${formatMoneyText(term.premium!, locale)} · '
                    '${premiumFrequencyLabel(l10n, term.frequency!.json)}',
              ),
            if (p.premiumPerYear != null)
              DetailRow(
                label: l10n.insPremiumPerYear,
                child: MoneyText(p.premiumPerYear!),
              ),
            DetailRow(
              label: l10n.insTermRow,
              value: term.endOn == null
                  ? l10n.insTermNoEnd(day(term.startOn))
                  : l10n.insTermRange(day(term.startOn), day(term.endOn!)),
            ),
            if (term.premium != null)
              DetailRow(
                label: l10n.insGraceDays,
                value: l10n.insGraceDaysValue(term.graceDays),
              ),
            if (p.vehicle != null)
              DetailRow(
                label: l10n.insVehicle,
                value: p.vehicle!.name,
                onTap: () => context.push(AppRoutes.ownedItem(p.vehicle!.id)),
              ),
            if ((d.agentLabel ?? '').isNotEmpty ||
                (d.agentPhone ?? '').isNotEmpty)
              DetailRow(
                label: l10n.insAgentLabel,
                value: <String>[
                  if ((d.agentLabel ?? '').isNotEmpty) d.agentLabel!,
                  if ((d.agentPhone ?? '').isNotEmpty) d.agentPhone!,
                ].join(' · '),
              ),
            if ((d.topUpNote ?? '').isNotEmpty)
              DetailRow(label: l10n.insTopUpNote, value: d.topUpNote),
            if ((d.roomRentNote ?? '').isNotEmpty)
              DetailRow(label: l10n.insRoomRentNote, value: d.roomRentNote),
            if (d.reinstatedOn != null)
              DetailRow(
                label: l10n.insReinstatedOn,
                value: day(d.reinstatedOn!),
              ),
            if ((d.notes ?? '').isNotEmpty)
              DetailRow(label: l10n.insNotes, value: d.notes),
          ],
        ),
        gap,
        SectionCard(
          title: l10n.insScheduleTitle,
          children: <Widget>[
            if (d.schedule.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(
                  term.premium == null
                      ? l10n.insNoScheduleText
                      : l10n.insScheduleDone,
                ),
              ),
            for (final InsurancePremiumDue due in d.schedule)
              _DueRow(
                due: due,
                canPay: a.payPremium && due.payment == null,
                busy: _busy,
                onPay: () =>
                    showInsuranceSheet(context, PaySheet(policy: p, due: due)),
                onRemove: due.payment == null
                    ? null
                    : () => _removePayment(due.payment!),
                onTaxSaver:
                    due.payment?.taxSaver != null &&
                        due.payment?.transaction != null
                    ? () => _addToTaxSaver(due.payment!)
                    : null,
              ),
          ],
        ),
        if (d.payments.isNotEmpty) ...<Widget>[
          gap,
          SectionCard(
            title: l10n.insPaymentsTitle,
            children: <Widget>[
              for (final InsurancePremiumPayment pay in d.payments)
                ListTile(
                  title: Text(l10n.insPaymentFor(day(pay.dueOn), pay.termNo)),
                  subtitle: Text(
                    <String>[
                      l10n.insPaidOn(day(pay.paidOn)),
                      if (pay.source == InsurancePremiumPaymentSource.recorded)
                        l10n.insPaymentRecorded
                      else
                        l10n.insPaymentLinked,
                      if (pay.removed)
                        l10n.insPaymentRemovedState
                      else if (!pay.counts)
                        l10n.insPaymentVoided,
                    ].join(' · '),
                  ),
                  trailing: ConstrainedBox(
                    constraints: BoxConstraints(
                      maxWidth: MediaQuery.sizeOf(context).width * 0.35,
                    ),
                    child: MoneyText(pay.amount, textAlign: TextAlign.end),
                  ),
                  onTap: pay.transaction == null
                      ? null
                      : () => context.push(
                          AppRoutes.transactionDetail(pay.transaction!.id),
                        ),
                ),
            ],
          ),
        ],
        if (d.terms.length > 1) ...<Widget>[
          gap,
          SectionCard(
            title: l10n.insTermsTitle,
            children: <Widget>[
              for (final InsurancePolicyTerm t in d.terms.reversed)
                ListTile(
                  title: Text(l10n.insTermNumber(t.termNo)),
                  subtitle: Text(
                    <String>[
                      if (t.endOn == null)
                        l10n.insTermNoEnd(day(t.startOn))
                      else
                        l10n.insTermRange(day(t.startOn), day(t.endOn!)),
                      if (t.cover != null)
                        l10n.insCoverValue(formatMoneyText(t.cover!, locale)),
                      if (t.premium != null && t.frequency != null) ...<String>[
                        formatMoneyText(t.premium!, locale),
                        premiumFrequencyLabel(l10n, t.frequency!.json),
                      ],
                      if (t.current) l10n.insTermCurrent,
                    ].join(' · '),
                  ),
                ),
            ],
          ),
        ],
        gap,
        SectionCard(
          title: l10n.insClaimsTitle,
          children: <Widget>[
            // In the body rather than next to the heading: at 200 % text the
            // label is wider than the heading row and would overflow.
            if (a.addClaim)
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
                child: Align(
                  alignment: AlignmentDirectional.centerStart,
                  child: TextButton(
                    onPressed: _busy
                        ? null
                        : () => showInsuranceSheet(
                            context,
                            ClaimSheet(policy: p),
                          ),
                    child: Text(l10n.insAddClaim),
                  ),
                ),
              ),
            if (d.claims.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(l10n.insNoClaims),
              ),
            for (final InsuranceClaim c in d.claims)
              _ClaimTile(
                claim: c,
                busy: _busy,
                onEdit: () => showInsuranceSheet(
                  context,
                  ClaimSheet(policy: p, claim: c),
                ),
                onDelete: () => _deleteClaim(c),
                onAttach: () => _attachDocument(claimId: c.id),
                onDetach: (InsuranceDocument doc) =>
                    _detachDocument(doc, claimId: c.id),
              ),
          ],
        ),
        gap,
        SectionCard(
          title: l10n.insDocumentsTitle,
          children: <Widget>[
            if (d.documents.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(l10n.insNoDocuments),
              ),
            for (final InsuranceDocument doc in d.documents)
              DocumentTile(
                document: doc,
                onDetach: _busy ? null : () => _detachDocument(doc),
              ),
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    acceptedFilesText(l10n, UploadPurpose.insuranceDocument),
                    style: theme.textTheme.bodySmall,
                  ),
                  const SizedBox(height: Insets.xs),
                  OutlinedButton.icon(
                    onPressed: _busy || d.documents.length >= 20
                        ? null
                        : _attachDocument,
                    icon: const Icon(Icons.upload_file_outlined),
                    label: Text(l10n.insAddDocument),
                  ),
                ],
              ),
            ),
          ],
        ),
        if (a.delete) ...<Widget>[
          gap,
          Align(
            alignment: AlignmentDirectional.centerStart,
            child: TextButton.icon(
              style: TextButton.styleFrom(
                foregroundColor: theme.colorScheme.error,
              ),
              onPressed: _busy ? null : _delete,
              icon: const Icon(Icons.delete_outline),
              label: Text(l10n.insDelete),
            ),
          ),
        ],
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Text(d.disclaimer, style: muted),
        ),
      ],
    );
  }
}

/// The headline: the policy's status and the premium waiting (or that the
/// term is paid, or that there is no premium schedule).
class _Hero extends StatelessWidget {
  const _Hero({required this.detail});

  final InsurancePolicyDetail detail;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final InsurancePolicy p = detail.policy;
    final String? next = p.nextDueOn;
    final Money? premium = p.term.premium;
    String day(String v) => LocalDates.display(v, locale: locale);
    return HeroSurface(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          policyStatusChip(l10n, p.status.json),
          const SizedBox(height: Insets.sm),
          if (next != null && premium != null) ...<Widget>[
            Text(l10n.insNextPremiumTitle, style: theme.textTheme.titleMedium),
            MoneyText(premium, style: theme.textTheme.headlineMedium),
            Text(
              <String>[
                day(next),
                if (p.daysToNextDue != null) dueInText(l10n, p.daysToNextDue!),
              ].join(' · '),
              style: theme.textTheme.bodyLarge,
            ),
          ] else
            Text(
              premium == null ? l10n.insNoScheduleText : l10n.insScheduleDone,
              style: theme.textTheme.bodyLarge,
            ),
          if (p.graceEndsOn != null)
            Padding(
              padding: const EdgeInsets.only(top: Insets.xs),
              child: Text(l10n.insGraceEnds(day(p.graceEndsOn!))),
            ),
          if (p.lapsedOn != null)
            Padding(
              padding: const EdgeInsets.only(top: Insets.xs),
              child: Text(l10n.insLapsedOn(day(p.lapsedOn!))),
            ),
          if (p.endedOn != null)
            Padding(
              padding: const EdgeInsets.only(top: Insets.xs),
              child: Text(l10n.insEndedOn(day(p.endedOn!))),
            ),
          if (p.daysToEnd != null && p.endedOn == null)
            Padding(
              padding: const EdgeInsets.only(top: Insets.xs),
              child: Text(endsInText(l10n, p.daysToEnd!)),
            ),
        ],
      ),
    );
  }
}

/// One due date of the schedule with its state and what can be done.
class _DueRow extends StatelessWidget {
  const _DueRow({
    required this.due,
    required this.canPay,
    required this.busy,
    required this.onPay,
    required this.onRemove,
    required this.onTaxSaver,
  });

  final InsurancePremiumDue due;
  final bool canPay;
  final bool busy;
  final VoidCallback onPay;
  final VoidCallback? onRemove;
  final VoidCallback? onTaxSaver;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final (String state, StatusTone tone, IconData icon) = dueStateLabel(
      l10n,
      due.state.json,
    );
    final InsurancePremiumPayment? pay = due.payment;
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.sm,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(
                      LocalDates.display(due.dueOn, locale: locale),
                      style: Theme.of(context).textTheme.titleSmall,
                    ),
                    const SizedBox(height: Insets.xs),
                    StatusLabel(text: state, tone: tone, icon: icon),
                    if (pay != null)
                      Text(
                        l10n.insPaidOn(
                          LocalDates.display(pay.paidOn, locale: locale),
                        ),
                      )
                    else if (due.state == InsurancePremiumDueState.inGrace)
                      Text(
                        l10n.insGraceEnds(
                          LocalDates.display(due.graceEndsOn, locale: locale),
                        ),
                      ),
                  ],
                ),
              ),
              MoneyText(due.amount),
            ],
          ),
          Wrap(
            spacing: Insets.sm,
            children: <Widget>[
              if (canPay)
                FilledButton.tonal(
                  onPressed: busy ? null : onPay,
                  child: Text(l10n.insPay),
                ),
              if (onTaxSaver != null)
                OutlinedButton(
                  onPressed: busy ? null : onTaxSaver,
                  child: Text(
                    l10n.insAddToTaxSaver(
                      taxHintCategoryLabel(l10n, pay!.taxSaver!.category.json),
                    ),
                  ),
                ),
              if (onRemove != null)
                TextButton(
                  onPressed: busy ? null : onRemove,
                  child: Text(l10n.insRemovePayment),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

/// One claim: what for, the amounts, the status and its documents.
class _ClaimTile extends StatelessWidget {
  const _ClaimTile({
    required this.claim,
    required this.busy,
    required this.onEdit,
    required this.onDelete,
    required this.onAttach,
    required this.onDetach,
  });

  final InsuranceClaim claim;
  final bool busy;
  final VoidCallback onEdit;
  final VoidCallback onDelete;
  final VoidCallback onAttach;
  final ValueChanged<InsuranceDocument> onDetach;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final InsuranceClaim c = claim;
    return ExpansionTile(
      title: Text(c.whatFor),
      subtitle: Text(
        <String>[
          LocalDates.display(c.claimDate, locale: locale),
          insuranceClaimStatusLabel(l10n, c.status.json),
          l10n.insClaimedValue(formatMoneyText(c.claimed, locale)),
          if (c.settled != null)
            l10n.insSettledValue(formatMoneyText(c.settled!, locale)),
        ].join(' · '),
      ),
      children: <Widget>[
        if (c.transaction != null)
          DetailRow(
            label: l10n.insClaimTransaction,
            value: LocalDates.display(c.transaction!.localDate, locale: locale),
            onTap: () =>
                context.push(AppRoutes.transactionDetail(c.transaction!.id)),
          ),
        for (final InsuranceDocument doc in c.documents)
          DocumentTile(
            document: doc,
            onDetach: busy ? null : () => onDetach(doc),
          ),
        Wrap(
          spacing: Insets.sm,
          children: <Widget>[
            TextButton(
              onPressed: busy ? null : onEdit,
              child: Text(l10n.insEdit),
            ),
            TextButton(
              onPressed: busy || c.documents.length >= 10 ? null : onAttach,
              child: Text(l10n.insAddDocument),
            ),
            TextButton(
              onPressed: busy ? null : onDelete,
              child: Text(l10n.insDelete),
            ),
          ],
        ),
      ],
    );
  }
}

/// A document: opens it (images in the app, other files to share or
/// save) and detaches it (the file stays in your files).
class DocumentTile extends StatelessWidget {
  /// Creates the tile.
  const DocumentTile({
    required this.document,
    required this.onDetach,
    super.key,
  });

  /// The document.
  final InsuranceDocument document;

  /// Detaches it (null while busy).
  final VoidCallback? onDetach;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final InsuranceDocument doc = document;
    final String name = (doc.name ?? '').isEmpty
        ? l10n.insDocumentUnnamed
        : doc.name!;
    return ListTile(
      leading: Icon(
        (doc.contentType ?? '').contains('pdf')
            ? Icons.picture_as_pdf_outlined
            : Icons.image_outlined,
      ),
      title: Text(name),
      subtitle: Text(
        <String>[
          if (doc.sizeBytes != null) formatFileSize(l10n, doc.sizeBytes),
          if (doc.status != 'ready') l10n.insDocumentProcessing,
        ].join(' · '),
      ),
      onTap: doc.status == 'ready'
          ? () => openPrivateFile(context, fileId: doc.fileId, name: name)
          : null,
      trailing: IconButton(
        tooltip: l10n.insDetachNamed(name),
        icon: const Icon(Icons.link_off),
        onPressed: onDetach,
      ),
    );
  }
}
