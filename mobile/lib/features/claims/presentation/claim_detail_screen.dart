import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/core/files/file_widgets.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/amount_input.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/accounts/application/accounts_providers.dart';
import 'package:montra_mobile/features/claims/application/claims_providers.dart';
import 'package:montra_mobile/features/claims/data/claims_api.dart';
import 'package:montra_mobile/features/claims/domain/claims_display.dart';

/// Whether [error] is the 404 a claim that does not exist (or is someone
/// else's) answers.
bool isClaimNotFound(Object? error) =>
    error is ApiException && error.code == ErrorObjectCode.notFound;

/// One claim: details, totals (outstanding = approved − paid), expenses,
/// payments, the status timeline and claim packs, with the actions the
/// claim allows now (`actions`). Every change sends the version shown; a
/// change made elsewhere (409) reloads the claim and says so.
class ClaimDetailScreen extends ConsumerWidget {
  /// Creates the screen for [claimId].
  const ClaimDetailScreen({required this.claimId, super.key});

  /// The claim.
  final String claimId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<ClaimDto> claim = ref.watch(claimProvider(claimId));
    final bool notFound =
        claim is AsyncError<ClaimDto> &&
        !claim.isLoading &&
        isClaimNotFound(claim.error);
    return Scaffold(
      appBar: AppBar(title: Text(claim.value?.title ?? l10n.claimsTitle)),
      body: notFound
          ? MessageStateView(
              icon: Icons.receipt_long_outlined,
              title: l10n.claimsNotFoundTitle,
              body: l10n.claimsNotFoundBody,
              action: OutlinedButton(
                onPressed: () => context.go(AppRoutes.claims),
                child: Text(l10n.claimsBackToList),
              ),
            )
          : AsyncValueView<ClaimDto>(
              value: claim,
              onRetry: () => ref.invalidate(claimProvider(claimId)),
              data: (ClaimDto c) => _ClaimBody(claim: c),
            ),
    );
  }
}

/// The checked amount of an approval field: null when valid, else why.
String? approvedAmountProblem(
  AppLocalizations l10n,
  String text,
  Money claimAmount,
  String Function(Money) format, {
  String locale = 'en',
}) {
  final int exponent = exponentFor(claimAmount.currency);
  final AmountParseResult parsed = AmountInput.parseForLocale(
    text,
    exponent: exponent,
    locale: locale,
  );
  if (!parsed.isValid) {
    return amountErrorText(l10n, parsed.error!, exponent: exponent);
  }
  final BigInt minor = BigInt.parse(parsed.value!.replaceAll('.', ''));
  if (minor > BigInt.from(claimAmount.amountMinor)) {
    return l10n.claimsAmountTooHigh(format(claimAmount));
  }
  return null;
}

class _ClaimBody extends ConsumerWidget {
  const _ClaimBody({required this.claim});

  final ClaimDto claim;

  bool _can(ClaimDtoActionsItem a) => claim.actions.contains(a);

  Future<void> _run(
    BuildContext context,
    WidgetRef ref,
    Future<Object?> Function(ClaimsApi api) action,
  ) async {
    final AppLocalizations l10n = context.l10n;
    try {
      await action(ref.read(claimsApiProvider));
      ref.financeChanged();
      if (context.mounted) {
        showSnack(context, l10n.claimsDone);
      }
    } on Object catch (e) {
      // A stale version or status (or anything else) reloads the claim, so
      // the person sees what changed before trying again.
      ref.invalidate(claimProvider(claim.id));
      if (context.mounted) {
        showSnack(context, claimsError(l10n, e));
      }
    }
  }

  Future<void> _confirm(
    BuildContext context,
    WidgetRef ref, {
    required String title,
    required String body,
    required Future<Object?> Function(ClaimsApi api) action,
    bool destructive = false,
  }) async {
    final bool ok = await showConfirmDialog(
      context,
      title: title,
      body: body,
      confirmLabel: title,
      destructive: destructive,
    );
    if (ok && context.mounted) {
      await _run(context, ref, action);
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    String day(String d) => LocalDates.display(d, locale: locale);
    final ClaimTotals t = claim.totals;
    final bool decided = <ClaimDtoStatus>{
      ClaimDtoStatus.approved,
      ClaimDtoStatus.paid,
      ClaimDtoStatus.closed,
    }.contains(claim.status);
    const Widget gap = SizedBox(height: Insets.md);
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    return ListView(
      padding: const EdgeInsets.fromLTRB(
        Insets.md,
        Insets.sm,
        Insets.md,
        Insets.xl,
      ),
      children: <Widget>[
        SectionCard(
          children: <Widget>[
            DetailRow(
              label: l10n.claimsFieldPayer,
              value: '${claim.payerName} · ${claim.currency}',
            ),
            DetailRow(
              label: l10n.claimsDetailStatus,
              value: claimStatusLabel(l10n, claim.status.json),
            ),
            if (claim.periodFrom != null || claim.periodTo != null)
              DetailRow(
                label: l10n.claimsDetailPeriod,
                value: <String>[
                  if (claim.periodFrom case final String f) day(f),
                  if (claim.periodTo case final String to) day(to),
                ].join(' – '),
              ),
            if (claim.referenceLabel case final String r)
              DetailRow(label: l10n.claimsDetailReference, value: r),
            if (claim.submittedOn case final String d)
              DetailRow(label: l10n.claimsDetailSubmittedOn, value: day(d)),
            if (claim.approvedOn case final String d)
              DetailRow(label: l10n.claimsDetailApprovedOn, value: day(d)),
            if (claim.paidOn case final String d)
              DetailRow(label: l10n.claimsDetailPaidOn, value: day(d)),
            if (claim.closedOn case final String d)
              DetailRow(label: l10n.claimsDetailClosedOn, value: day(d)),
            if (claim.waitingDays case final int w)
              DetailRow(
                label: l10n.claimsDetailWaiting,
                value: l10n.claimsWaitingDays(w),
              ),
            if (claim.notes case final String n when n.isNotEmpty)
              DetailRow(label: l10n.claimsFieldNotes, value: n),
          ],
        ),
        Padding(
          padding: const EdgeInsets.symmetric(vertical: Insets.md),
          child: Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.sm,
            children: <Widget>[
              if (_can(ClaimDtoActionsItem.submit))
                FilledButton(
                  onPressed: () => _confirm(
                    context,
                    ref,
                    title: l10n.claimsActionSubmit,
                    body: l10n.claimsSubmitBody,
                    action: (ClaimsApi api) => api.submit(
                      claim.id,
                      ClaimSubmitInput(version: claim.version),
                    ),
                  ),
                  child: Text(l10n.claimsActionSubmit),
                ),
              if (_can(ClaimDtoActionsItem.approve))
                FilledButton(
                  onPressed: () => _approve(context, ref),
                  child: Text(l10n.claimsActionApprove),
                ),
              if (_can(ClaimDtoActionsItem.recordPayment))
                FilledButton(
                  onPressed: () => _payment(context, ref),
                  child: Text(l10n.claimsActionPayment),
                ),
              if (_can(ClaimDtoActionsItem.addItems))
                OutlinedButton(
                  key: const Key('claims.addItems'),
                  onPressed: () =>
                      context.push(AppRoutes.claimAddItems(claim.id)),
                  child: Text(l10n.claimsActionAddItems),
                ),
              if (_can(ClaimDtoActionsItem.edit))
                OutlinedButton(
                  key: const Key('claims.edit'),
                  onPressed: () => context.push(AppRoutes.claimEdit(claim.id)),
                  child: Text(l10n.claimsActionEdit),
                ),
              if (_can(ClaimDtoActionsItem.exportValue))
                OutlinedButton(
                  onPressed: () => _export(context, ref),
                  child: Text(l10n.claimsActionExport),
                ),
              if (_can(ClaimDtoActionsItem.close))
                OutlinedButton(
                  onPressed: () => _close(context, ref),
                  child: Text(l10n.claimsActionClose),
                ),
              if (_can(ClaimDtoActionsItem.cancel))
                TextButton(
                  onPressed: () => _confirm(
                    context,
                    ref,
                    title: l10n.claimsActionCancel,
                    body: l10n.claimsCancelBody,
                    destructive: true,
                    action: (ClaimsApi api) =>
                        api.cancel(claim.id, version: claim.version),
                  ),
                  child: Text(l10n.claimsActionCancel),
                ),
            ],
          ),
        ),
        SectionCard(
          title: l10n.claimsTotals,
          children: <Widget>[
            DetailRow(
              label: l10n.claimsClaimed,
              child: MoneyText(t.claimed, style: theme.textTheme.titleMedium),
            ),
            if (decided) ...<Widget>[
              DetailRow(
                label: l10n.claimsApproved,
                child: MoneyText(t.approved),
              ),
              DetailRow(
                label: l10n.claimsRejected,
                child: MoneyText(t.rejected),
              ),
              DetailRow(label: l10n.claimsPaid, child: MoneyText(t.paid)),
              DetailRow(
                label: l10n.claimsOutstanding,
                child: MoneyText(t.outstanding),
              ),
            ],
            if (t.otherIncome.amountMinor > 0)
              DetailRow(
                label: l10n.claimsOtherIncome,
                child: MoneyText(t.otherIncome),
              ),
            if (t.writtenOff.amountMinor > 0)
              DetailRow(
                label: l10n.claimsWrittenOff,
                child: MoneyText(t.writtenOff),
              ),
            if (decided)
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Text(l10n.claimsFormula, style: muted),
              ),
          ],
        ),
        gap,
        SectionCard(
          title: l10n.claimsItems,
          children: <Widget>[
            for (final ClaimItemDto it in claim.items)
              ListTile(
                title: Text(
                  it.description ?? it.merchantName ?? day(it.spentOn),
                ),
                subtitle: Text(
                  <String>[
                    day(it.spentOn),
                    if (it.category != null) it.category!.name,
                    if (it.fxRate != null) ...<String>[
                      l10n.claimsItemExpenseOf(
                        formatMoney(context, ref, it.expenseAmount),
                      ),
                      l10n.claimsItemRate(it.fxRate!, it.roundingDelta ?? '0'),
                    ],
                    if (it.approvedAmount case final Money a)
                      l10n.claimsItemApprovedOf(formatMoney(context, ref, a)),
                    if (it.rejectedTo == ClaimItemDtoRejectedTo.notClaimed)
                      l10n.claimsItemRejectedNotClaimed,
                    if (it.rejectedTo == ClaimItemDtoRejectedTo.writtenOff)
                      l10n.claimsItemRejectedWrittenOff,
                    if (it.reimbursed.amountMinor > 0)
                      l10n.claimsItemReimbursedOf(
                        formatMoney(context, ref, it.reimbursed),
                      ),
                    if (it.hasReceipt) l10n.claimsItemReceipt,
                  ].join(' · '),
                ),
                trailing: _can(ClaimDtoActionsItem.removeItems)
                    ? IconButton(
                        tooltip: l10n.claimsRemoveItem,
                        icon: const Icon(Icons.remove_circle_outline),
                        onPressed: () => _run(
                          context,
                          ref,
                          (ClaimsApi api) => api.removeItem(
                            claim.id,
                            it.id,
                            version: claim.version,
                          ),
                        ),
                      )
                    : ConstrainedBox(
                        constraints: BoxConstraints(
                          maxWidth: MediaQuery.sizeOf(context).width * 0.4,
                        ),
                        child: MoneyText(
                          it.claimAmount,
                          style: theme.textTheme.titleMedium,
                          textAlign: TextAlign.end,
                        ),
                      ),
              ),
          ],
        ),
        gap,
        SectionCard(
          title: l10n.claimsPayments,
          children: <Widget>[
            if (claim.payments.isEmpty)
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Text(l10n.claimsNoPayments, style: muted),
              ),
            for (final ClaimPaymentDto p in claim.payments)
              ListTile(
                title: MoneyText(p.amount, style: theme.textTheme.titleMedium),
                subtitle: Text(
                  <String>[
                    day(p.receivedOn),
                    if (p.origin == ClaimPaymentDtoOrigin.recorded)
                      l10n.claimsPaymentRecorded
                    else
                      l10n.claimsPaymentLinked,
                    if (p.otherIncome.amountMinor > 0)
                      l10n.claimsPaymentOtherIncomeOf(
                        formatMoney(context, ref, p.otherIncome),
                      ),
                    if (p.note case final String n when n.isNotEmpty) n,
                    if (p.removed) l10n.claimsPaymentRemoved,
                  ].join(' · '),
                ),
                trailing:
                    !p.removed &&
                        (claim.status == ClaimDtoStatus.approved ||
                            claim.status == ClaimDtoStatus.paid)
                    ? IconButton(
                        tooltip: l10n.claimsRemovePayment,
                        icon: const Icon(Icons.delete_outline),
                        onPressed: () => _removePayment(context, ref, p),
                      )
                    : null,
              ),
          ],
        ),
        gap,
        SectionCard(
          title: l10n.claimsTimeline,
          children: <Widget>[
            for (final ClaimEventDto e in claim.timeline)
              ListTile(
                dense: true,
                title: Text(claimEventLabel(l10n, e.kind)),
                subtitle: Text(
                  e.onDate != null
                      ? day(e.onDate!)
                      : formatDateTime(e.at.toLocal(), locale: locale),
                ),
              ),
          ],
        ),
        gap,
        SectionCard(
          title: l10n.claimsPacks,
          children: <Widget>[
            if (claim.packs.isEmpty)
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Text(l10n.claimsNoPacks, style: muted),
              ),
            for (final ClaimPackDto p in claim.packs)
              ListTile(
                title: Text(
                  p.parts.isEmpty
                      ? l10n.claimsPackSummaryOnly
                      : p.parts
                            .map(
                              (ClaimPackDtoPartsItem x) =>
                                  claimPackPartLabel(l10n, x.json),
                            )
                            .join(', '),
                ),
                subtitle: Text(
                  p.expired
                      ? l10n.claimsPackExpired
                      : l10n.claimsPackCreatedOn(
                          formatDateTime(p.createdAt.toLocal(), locale: locale),
                        ),
                ),
                trailing: p.expired
                    ? null
                    : Wrap(
                        children: <Widget>[
                          IconButton(
                            tooltip: l10n.claimsDownloadPdf,
                            icon: const Icon(Icons.picture_as_pdf_outlined),
                            onPressed: () => _share(
                              context,
                              ref,
                              p.id,
                              ClaimPackAccessInputFile.pdf,
                            ),
                          ),
                          if (p.hasCsv)
                            IconButton(
                              tooltip: l10n.claimsDownloadCsv,
                              icon: const Icon(Icons.table_chart_outlined),
                              onPressed: () => _share(
                                context,
                                ref,
                                p.id,
                                ClaimPackAccessInputFile.csv,
                              ),
                            ),
                        ],
                      ),
              ),
          ],
        ),
      ],
    );
  }

  Future<void> _share(
    BuildContext context,
    WidgetRef ref,
    String packId,
    ClaimPackAccessInputFile file,
  ) async {
    try {
      // A short-lived signed link for this person only (no public URL).
      final Access access = await ref
          .read(claimsApiProvider)
          .packAccess(claim.id, packId, file);
      final DownloadedFile f = await ref
          .read(fileDownloaderProvider)
          .fetch(access);
      if (context.mounted) {
        await shareDownloadedFile(context, ref, f);
      }
    } on Object catch (e) {
      if (context.mounted) {
        showSnack(context, claimsError(context.l10n, e));
      }
    }
  }

  Future<void> _close(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final bool owed = claim.totals.outstanding.amountMinor > 0;
    bool writeOff = false;
    final bool? ok = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialog) => StatefulBuilder(
        builder: (BuildContext context, StateSetter setState) => AlertDialog(
          title: Text(l10n.claimsActionClose),
          content: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(l10n.claimsCloseBody),
                if (owed)
                  CheckboxListTile(
                    contentPadding: EdgeInsets.zero,
                    value: writeOff,
                    title: Text(l10n.claimsCloseWriteOff),
                    subtitle: MoneyText(claim.totals.outstanding),
                    onChanged: (bool? v) =>
                        setState(() => writeOff = v ?? false),
                  ),
              ],
            ),
          ),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(dialog).pop(false),
              child: Text(l10n.actionCancel),
            ),
            FilledButton(
              onPressed: () => Navigator.of(dialog).pop(true),
              child: Text(l10n.claimsActionClose),
            ),
          ],
        ),
      ),
    );
    if ((ok ?? false) && context.mounted) {
      // Without the write-off a claim still owed answers
      // claim_not_fully_paid, which is shown.
      await _run(
        context,
        ref,
        (ClaimsApi api) => api.close(
          claim.id,
          ClaimCloseInput(
            version: claim.version,
            writeOffRest: writeOff ? true : null,
          ),
        ),
      );
    }
  }

  Future<void> _removePayment(
    BuildContext context,
    WidgetRef ref,
    ClaimPaymentDto p,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final bool recorded = p.origin == ClaimPaymentDtoOrigin.recorded;
    bool voidToo = false;
    final bool? ok = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialog) => StatefulBuilder(
        builder: (BuildContext context, StateSetter setState) => AlertDialog(
          title: Text(l10n.claimsRemovePayment),
          content: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(l10n.claimsRemovePaymentBody),
                if (recorded)
                  CheckboxListTile(
                    contentPadding: EdgeInsets.zero,
                    value: voidToo,
                    title: Text(l10n.claimsPaymentVoidToo),
                    onChanged: (bool? v) =>
                        setState(() => voidToo = v ?? false),
                  ),
              ],
            ),
          ),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(dialog).pop(false),
              child: Text(l10n.actionCancel),
            ),
            FilledButton(
              style: FilledButton.styleFrom(
                backgroundColor: Theme.of(context).colorScheme.error,
                foregroundColor: Theme.of(context).colorScheme.onError,
              ),
              onPressed: () => Navigator.of(dialog).pop(true),
              child: Text(l10n.claimsRemovePayment),
            ),
          ],
        ),
      ),
    );
    if ((ok ?? false) && context.mounted) {
      await _run(
        context,
        ref,
        (ClaimsApi api) => api.removePayment(
          claim.id,
          p.id,
          version: claim.version,
          voidTransaction: voidToo,
        ),
      );
    }
  }

  Future<void> _export(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final Set<ClaimPackInputPartsItem> parts = <ClaimPackInputPartsItem>{};
    final List<ClaimPackInputPartsItem> order = <ClaimPackInputPartsItem>[
      ClaimPackInputPartsItem.receipts,
      ClaimPackInputPartsItem.categories,
      ClaimPackInputPartsItem.descriptions,
      ClaimPackInputPartsItem.notes,
      ClaimPackInputPartsItem.csv,
    ];
    final bool? ok = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialog) => StatefulBuilder(
        builder: (BuildContext context, StateSetter setState) => AlertDialog(
          title: Text(l10n.claimsActionExport),
          content: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Semantics(header: true, child: Text(l10n.claimsPackParts)),
                for (final ClaimPackInputPartsItem part in order)
                  CheckboxListTile(
                    value: parts.contains(part),
                    title: Text(claimPackPartLabel(l10n, part.json)),
                    onChanged: (bool? v) => setState(() {
                      if (v ?? false) {
                        parts.add(part);
                      } else {
                        parts.remove(part);
                      }
                    }),
                  ),
              ],
            ),
          ),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(dialog).pop(false),
              child: Text(l10n.actionCancel),
            ),
            FilledButton(
              onPressed: () => Navigator.of(dialog).pop(true),
              child: Text(l10n.claimsPackCreate),
            ),
          ],
        ),
      ),
    );
    if ((ok ?? false) && context.mounted) {
      final String key = Idempotency.generateKey();
      await _run(
        context,
        ref,
        (ClaimsApi api) => api.createPack(
          claim.id,
          order.where(parts.contains).toList(growable: false),
          key: key,
        ),
      );
    }
  }

  Future<void> _approve(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final String numberLocale = numberLocaleOf(context, ref);
    String format(Money m) => formatMoney(context, ref, m);
    final List<ClaimItemDto> items = claim.items
        .where((ClaimItemDto i) => !i.released)
        .toList();
    final Map<String, bool> rejected = <String, bool>{};
    final Map<String, bool> writeOff = <String, bool>{};
    final Map<String, String?> problems = <String, String?>{};
    String date = LocalDates.format(LocalDates.today());
    final Map<String, TextEditingController> amounts =
        <String, TextEditingController>{
          for (final ClaimItemDto i in items)
            i.id: TextEditingController(text: i.claimAmount.amount),
        };
    final bool? ok = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialog) => StatefulBuilder(
        builder: (BuildContext context, StateSetter setState) => AlertDialog(
          title: Text(l10n.claimsApproveTitle),
          content: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                DateSelectorField(
                  label: l10n.claimsApproveDate,
                  value: date,
                  lastDate: LocalDates.today(),
                  onChanged: (String? v) => setState(() => date = v ?? date),
                ),
                for (final ClaimItemDto i in items) ...<Widget>[
                  const Divider(),
                  Text(
                    '${i.description ?? i.merchantName ?? i.spentOn} · '
                    '${format(i.claimAmount)}',
                  ),
                  SwitchListTile(
                    contentPadding: EdgeInsets.zero,
                    title: Text(
                      rejected[i.id] ?? false
                          ? l10n.claimsApproveReject
                          : l10n.claimsApproveFull,
                    ),
                    value: !(rejected[i.id] ?? false),
                    onChanged: (bool v) => setState(() {
                      rejected[i.id] = !v;
                      problems.remove(i.id);
                    }),
                  ),
                  if (rejected[i.id] ?? false)
                    CheckboxListTile(
                      contentPadding: EdgeInsets.zero,
                      value: writeOff[i.id] ?? false,
                      title: Text(l10n.claimsRejectWriteOff),
                      onChanged: (bool? v) =>
                          setState(() => writeOff[i.id] = v ?? false),
                    )
                  else
                    TextField(
                      controller: amounts[i.id],
                      keyboardType: const TextInputType.numberWithOptions(
                        decimal: true,
                      ),
                      decoration: InputDecoration(
                        labelText: l10n.claimsApprovedAmount(
                          format(i.claimAmount),
                        ),
                        errorText: problems[i.id],
                      ),
                    ),
                ],
              ],
            ),
          ),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(dialog).pop(false),
              child: Text(l10n.actionCancel),
            ),
            FilledButton(
              onPressed: () {
                problems.clear();
                for (final ClaimItemDto i in items) {
                  if (rejected[i.id] ?? false) {
                    continue;
                  }
                  final String? p = approvedAmountProblem(
                    l10n,
                    amounts[i.id]!.text,
                    i.claimAmount,
                    format,
                    locale: numberLocale,
                  );
                  if (p != null) {
                    problems[i.id] = p;
                  }
                }
                if (problems.isNotEmpty) {
                  setState(() {});
                  return;
                }
                Navigator.of(dialog).pop(true);
              },
              child: Text(l10n.claimsActionApprove),
            ),
          ],
        ),
      ),
    );
    final int exponent = exponentFor(claim.currency);
    final List<ClaimItemDecision> decisions = <ClaimItemDecision>[
      for (final ClaimItemDto i in items)
        (rejected[i.id] ?? false)
            ? ClaimItemDecision(
                itemId: i.id,
                decision: ClaimItemDecisionDecision.rejected,
                rejectedTo: (writeOff[i.id] ?? false)
                    ? ClaimItemDecisionRejectedTo.writtenOff
                    : ClaimItemDecisionRejectedTo.notClaimed,
              )
            : ClaimItemDecision(
                itemId: i.id,
                decision: ClaimItemDecisionDecision.approved,
                approvedAmount:
                    AmountInput.parseForLocale(
                      amounts[i.id]!.text,
                      exponent: exponent,
                      locale: numberLocale,
                    ).value ??
                    amounts[i.id]!.text.trim(),
              ),
    ];
    // The controllers are left to the garbage collector: the dialog's
    // closing animation may still read them.
    if ((ok ?? false) && context.mounted) {
      await _run(
        context,
        ref,
        (ClaimsApi api) => api.approve(
          claim.id,
          ClaimApproveInput(
            version: claim.version,
            approvedOn: date,
            items: decisions,
          ),
        ),
      );
    }
  }

  Future<void> _payment(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final String numberLocale = numberLocaleOf(context, ref);
    final String dateLocale = Localizations.localeOf(context).toString();
    final List<AccountDto> accounts;
    final List<ClaimPaymentCandidate> candidates;
    try {
      accounts = (await ref.read(accountsProvider(false).future))
          .where(
            (AccountDto a) =>
                a.owned &&
                a.currency == claim.currency &&
                a.status == AccountDtoStatus.active,
          )
          .toList();
      candidates = await ref.read(
        claimPaymentCandidatesProvider(claim.id).future,
      );
    } on Object catch (e) {
      if (context.mounted) {
        showSnack(context, claimsError(l10n, e));
      }
      return;
    }
    if (!context.mounted) {
      return;
    }
    String format(Money m) => formatMoney(context, ref, m);
    final int exponent = exponentFor(claim.currency);
    bool link = false;
    bool extra = false;
    String? account = accounts.isEmpty ? null : accounts.first.id;
    String? candidate = candidates.isEmpty
        ? null
        : candidates.first.transactionId;
    String received = LocalDates.format(LocalDates.today());
    String? amountValue;
    final Map<String, String?> problems = <String, String?>{};
    final TextEditingController amount = TextEditingController();
    final TextEditingController note = TextEditingController();
    final bool? ok = await showDialog<bool>(
      context: context,
      builder: (BuildContext dialog) => StatefulBuilder(
        builder: (BuildContext context, StateSetter setState) => AlertDialog(
          title: Text(l10n.claimsPaymentTitle),
          content: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                SegmentedButton<bool>(
                  segments: <ButtonSegment<bool>>[
                    ButtonSegment<bool>(
                      value: false,
                      label: Text(l10n.claimsPaymentRecord),
                    ),
                    ButtonSegment<bool>(
                      value: true,
                      label: Text(l10n.claimsPaymentLink),
                    ),
                  ],
                  selected: <bool>{link},
                  onSelectionChanged: (Set<bool> s) => setState(() {
                    link = s.first;
                    problems.clear();
                  }),
                ),
                if (!link) ...<Widget>[
                  DropdownButtonFormField<String>(
                    initialValue: account,
                    isExpanded: true,
                    decoration: InputDecoration(
                      labelText: l10n.claimsPaymentAccount,
                      errorText: problems['account'],
                    ),
                    items: <DropdownMenuItem<String>>[
                      for (final AccountDto a in accounts)
                        DropdownMenuItem<String>(
                          value: a.id,
                          child: Text(a.name),
                        ),
                    ],
                    onChanged: (String? v) => setState(() => account = v),
                  ),
                  DateSelectorField(
                    label: l10n.claimsPaymentDate,
                    value: received,
                    lastDate: LocalDates.today(),
                    onChanged: (String? v) =>
                        setState(() => received = v ?? received),
                  ),
                ] else if (candidates.isEmpty)
                  Text(l10n.claimsPaymentNoCandidates)
                else
                  DropdownButtonFormField<String>(
                    initialValue: candidate,
                    isExpanded: true,
                    decoration: InputDecoration(
                      labelText: l10n.claimsPaymentCandidate,
                      errorText: problems['candidate'],
                    ),
                    items: <DropdownMenuItem<String>>[
                      for (final ClaimPaymentCandidate c in candidates)
                        DropdownMenuItem<String>(
                          value: c.transactionId,
                          child: Text(
                            '${LocalDates.display(c.localDate, locale: dateLocale)}'
                            ' · ${format(c.unapplied)} · ${c.accountName}',
                          ),
                        ),
                    ],
                    onChanged: (String? v) => setState(() => candidate = v),
                  ),
                TextField(
                  controller: amount,
                  keyboardType: const TextInputType.numberWithOptions(
                    decimal: true,
                  ),
                  decoration: InputDecoration(
                    labelText:
                        '${l10n.claimsPaymentAmount} (${claim.currency})',
                    helperText:
                        '${l10n.claimsOutstanding}: '
                        '${format(claim.totals.outstanding)}',
                    errorText: problems['amount'],
                  ),
                ),
                CheckboxListTile(
                  contentPadding: EdgeInsets.zero,
                  value: extra,
                  title: Text(l10n.claimsPaymentExtra),
                  onChanged: (bool? v) => setState(() => extra = v ?? false),
                ),
                TextField(
                  controller: note,
                  maxLength: 500,
                  decoration: InputDecoration(
                    labelText: l10n.claimsPaymentNote,
                  ),
                ),
              ],
            ),
          ),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(dialog).pop(false),
              child: Text(l10n.actionCancel),
            ),
            FilledButton(
              onPressed: () {
                problems.clear();
                amountValue = null;
                final String text = amount.text.trim();
                if (text.isNotEmpty || !link) {
                  final AmountParseResult parsed = AmountInput.parseForLocale(
                    text,
                    exponent: exponent,
                    locale: numberLocale,
                  );
                  if (parsed.isValid) {
                    amountValue = parsed.value;
                  } else {
                    problems['amount'] = amountErrorText(
                      l10n,
                      parsed.error!,
                      exponent: exponent,
                    );
                  }
                }
                if (!link && account == null) {
                  problems['account'] = l10n.claimsPaymentChooseAccount(
                    claim.currency,
                  );
                }
                if (link && candidate == null) {
                  problems['candidate'] = l10n.claimsPaymentChooseCandidate;
                }
                if (problems.isNotEmpty) {
                  setState(() {});
                  return;
                }
                Navigator.of(dialog).pop(true);
              },
              child: Text(l10n.claimsActionPayment),
            ),
          ],
        ),
      ),
    );
    final String noteText = note.text.trim();
    if ((ok ?? false) && context.mounted) {
      final String key = Idempotency.generateKey();
      await _run(
        context,
        ref,
        (ClaimsApi api) => api.recordPayment(
          claim.id,
          ClaimPaymentInput(
            version: claim.version,
            accountId: link ? null : account,
            receivedOn: link ? null : received,
            transactionId: link ? candidate : null,
            amount: amountValue,
            extraAsOtherIncome: extra ? true : null,
            note: noteText.isEmpty ? null : noteText,
          ),
          key: key,
        ),
      );
    }
  }
}
