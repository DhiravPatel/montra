import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/files/file_widgets.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/formatting/file_size.dart';
import 'package:montra_mobile/core/formatting/relative_time.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/receipts/presentation/file_actions.dart';
import 'package:montra_mobile/features/tax_saver/application/tax_saver_providers.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_codes.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_display.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_saver_widgets.dart';

/// One entry: its fields, its proofs (attach, open, detach) and edit and
/// remove. A locked year keeps its entries as they are, but proofs can
/// still be attached; a removed entry is kept as history.
class TaxEntryDetailScreen extends ConsumerWidget {
  /// Creates the screen.
  const TaxEntryDetailScreen({required this.entryId, super.key});

  /// The entry.
  final String entryId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<TaxEntryDetail> entry = ref.watch(
      taxEntryProvider(entryId),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.taxEntryTitle)),
      body: TaxAsyncView<TaxEntryDetail>(
        value: entry,
        onRetry: () => ref.invalidate(taxEntryProvider(entryId)),
        loadingLabel: l10n.taxLoading,
        data: (TaxEntryDetail e) => _Body(entry: e),
      ),
    );
  }
}

class _Body extends ConsumerStatefulWidget {
  const _Body({required this.entry});

  final TaxEntryDetail entry;

  @override
  ConsumerState<_Body> createState() => _BodyState();
}

class _BodyState extends ConsumerState<_Body> {
  bool _busy = false;

  TaxEntryController get _controller =>
      ref.read(taxEntryProvider(widget.entry.id).notifier);

  Future<void> _run(
    Future<Object?> Function() action, {
    required String done,
  }) async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _busy = true);
    try {
      await action();
      if (mounted) {
        showSnack(context, done);
      }
    } on Object catch (e) {
      if (isTaxStale(e)) {
        await _controller.reload();
      }
      if (mounted) {
        showSnack(context, taxError(l10n, e));
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  Future<void> _remove() async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.taxRemoveTitle,
      body: l10n.taxRemoveBody,
      confirmLabel: l10n.taxRemove,
      destructive: true,
    );
    if (ok && mounted) {
      await _run(_controller.remove, done: l10n.taxRemovedDone);
    }
  }

  Future<void> _attach() async {
    final AppLocalizations l10n = context.l10n;
    final PickedFile? picked = await pickFileFor(
      context,
      ref,
      purpose: UploadPurpose.taxProof,
    );
    if (picked == null || !mounted) {
      return;
    }
    final FileDto? file = await uploadWithProgress(
      context,
      file: picked,
      purpose: UploadPurpose.taxProof,
    );
    if (file == null || !mounted) {
      return;
    }
    await _run(() => _controller.attach(file.id), done: l10n.taxProofAttached);
  }

  Future<void> _detach(TaxProof p) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.taxDetachTitle,
      body: l10n.taxDetachBody,
      confirmLabel: l10n.taxDetach,
      destructive: true,
    );
    if (ok && mounted) {
      await _run(
        () => _controller.detach(p.fileId),
        done: l10n.taxProofDetached,
      );
    }
  }

  Future<void> _open(TaxProof p) async {
    final AppLocalizations l10n = context.l10n;
    try {
      final DownloadedFile f = await ref
          .read(fileDownloaderProvider)
          .download(p.fileId);
      if (mounted) {
        await shareDownloadedFile(context, ref, f);
      }
    } on Object catch (e) {
      if (mounted) {
        showSnack(context, taxError(l10n, e));
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final TaxEntryDetail e = widget.entry;
    final bool frozen = e.yearLocked || e.removed;
    final String? reference = e.referenceLast4;
    final String? notes = e.notes;
    final DateTime? removedAt = e.removedAt;
    return ListView(
      padding: const EdgeInsets.only(bottom: Insets.xl),
      children: <Widget>[
        TaxLimitsHeader(limits: e.limits),
        if (e.yearLocked) const TaxLockedNotice(),
        if (e.removed)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.xs,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                StatusLabel(text: l10n.taxRemovedBadge, icon: Icons.history),
                if (removedAt != null)
                  Text(
                    l10n.taxRemovedOn(
                      formatShortDate(removedAt, locale: locale),
                    ),
                  ),
              ],
            ),
          ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
          child: SectionCard(
            title: e.description,
            children: <Widget>[
              DetailRow(
                label: l10n.taxFieldCategory,
                value: taxCategoryLabel(l10n, e.category.json),
              ),
              DetailRow(label: l10n.taxFieldAmount, child: MoneyText(e.amount)),
              DetailRow(
                label: l10n.taxFieldDate,
                value: LocalDates.display(e.date, locale: locale),
              ),
              DetailRow(
                label: l10n.taxEntrySourceLabel,
                value: e.source == TaxEntryDetailSource.transaction
                    ? l10n.taxFromTransaction
                    : l10n.taxByHand,
                onTap: e.transactionId == null
                    ? null
                    : () => context.push(
                        AppRoutes.transactionDetail(e.transactionId!),
                      ),
              ),
              if (e.checkupFor != null)
                DetailRow(
                  label: l10n.taxFieldCheckupFor,
                  value: taxCheckupForLabel(l10n, e.checkupFor!.json),
                ),
              if (e.donationEligibility != null)
                DetailRow(
                  label: l10n.taxFieldEligibility,
                  value: e.donationEligibility == 50
                      ? l10n.taxEligibility50
                      : l10n.taxEligibility100,
                ),
              if (reference != null)
                DetailRow(
                  label: l10n.taxFieldReference,
                  value: l10n.taxReferenceEnding(reference),
                ),
              if (notes != null && notes.isNotEmpty)
                DetailRow(label: l10n.taxFieldNotes, value: notes),
            ],
          ),
        ),
        if (!frozen)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.sm,
            ),
            child: Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.sm,
              children: <Widget>[
                FilledButton.tonalIcon(
                  onPressed: _busy
                      ? null
                      : () => context.push(AppRoutes.taxSaverEntryEdit(e.id)),
                  icon: const Icon(Icons.edit_outlined),
                  label: Text(l10n.taxEdit),
                ),
                OutlinedButton.icon(
                  onPressed: _busy ? null : _remove,
                  icon: const Icon(Icons.remove_circle_outline),
                  label: Text(l10n.taxRemove),
                ),
              ],
            ),
          ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
          child: SectionCard(
            title: l10n.taxProofsTitle,
            children: <Widget>[
              if (e.proofs.isEmpty)
                Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: Insets.md,
                    vertical: Insets.sm,
                  ),
                  child: Text(l10n.taxNoProofs),
                ),
              for (final TaxProof p in e.proofs)
                ListTile(
                  leading: Icon(
                    (p.contentType ?? '').contains('pdf')
                        ? Icons.picture_as_pdf_outlined
                        : Icons.image_outlined,
                  ),
                  title: Text(
                    (p.name ?? '').isEmpty ? l10n.taxProofUnnamed : p.name!,
                  ),
                  subtitle: Text(
                    <String>[
                      if (p.sizeBytes != null)
                        formatFileSize(l10n, p.sizeBytes),
                      if (p.status != 'ready') l10n.taxProofProcessing,
                    ].join(' · '),
                  ),
                  onTap: p.status == 'ready' ? () => _open(p) : null,
                  trailing: e.removed
                      ? null
                      : IconButton(
                          tooltip: l10n.taxDetachNamed(p.name ?? ''),
                          icon: const Icon(Icons.link_off),
                          onPressed: _busy ? null : () => _detach(p),
                        ),
                ),
              if (!e.removed)
                Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: Insets.md,
                    vertical: Insets.sm,
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(
                        acceptedFilesText(l10n, UploadPurpose.taxProof),
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                      const SizedBox(height: Insets.xs),
                      OutlinedButton.icon(
                        onPressed: _busy || e.proofs.length >= 10
                            ? null
                            : _attach,
                        icon: const Icon(Icons.upload_file_outlined),
                        label: Text(l10n.taxAddProof),
                      ),
                    ],
                  ),
                ),
            ],
          ),
        ),
      ],
    );
  }
}
