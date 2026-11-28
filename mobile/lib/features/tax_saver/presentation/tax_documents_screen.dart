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
import 'package:montra_mobile/core/formatting/file_size.dart';
import 'package:montra_mobile/core/formatting/relative_time.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/tax_saver/application/tax_saver_providers.dart';
import 'package:montra_mobile/features/tax_saver/data/tax_saver_api.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_codes.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_display.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_saver_widgets.dart';

/// Downloads a Tax Saver document's PDF or CSV through a short-lived signed
/// link and opens the share sheet. Failures are shown as a snack bar.
Future<void> shareTaxDocument(
  BuildContext context,
  WidgetRef ref,
  String documentId,
  TaxDocumentAccessInputFile file,
) async {
  final AppLocalizations l10n = context.l10n;
  try {
    final Access access = await ref
        .read(taxSaverApiProvider)
        .documentAccess(documentId, file);
    final DownloadedFile f = await ref
        .read(fileDownloaderProvider)
        .fetch(access);
    if (context.mounted) {
      await shareDownloadedFile(context, ref, f);
    }
  } on Object catch (e) {
    if (context.mounted) {
      if (e is ApiException && e.code == ErrorObjectCode.gone) {
        // It expired since the list was read: read it again to show it so.
        ref.read(taxSaverRevisionProvider.notifier).bump();
      }
      showSnack(context, taxError(l10n, e));
    }
  }
}

/// The proof pack export (a PDF and a CSV of the year for the employer's
/// investment declaration, with or without the proof files) and every
/// rent receipt and proof pack of the year.
class TaxDocumentsScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const TaxDocumentsScreen({required this.year, super.key});

  /// The financial year's start year.
  final int year;

  @override
  ConsumerState<TaxDocumentsScreen> createState() => _TaxDocumentsScreenState();
}

class _TaxDocumentsScreenState extends ConsumerState<TaxDocumentsScreen> {
  bool _includeProofs = true;
  String? _error;
  final Map<bool, String> _keys = <bool, String>{};

  Future<void> _export() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _error = null);
    final bool include = _includeProofs;
    final String key = _keys.putIfAbsent(include, Idempotency.generateKey);
    try {
      await ref
          .read(taxSaverApiProvider)
          .proofPack(widget.year, includeProofs: include, key: key);
      _keys.remove(include);
      ref.read(taxSaverRevisionProvider.notifier).bump();
      if (mounted) {
        showSnack(context, l10n.taxPackCreated);
      }
    } on Object catch (e) {
      if (mounted) {
        setState(() => _error = taxError(l10n, e));
      }
    }
  }

  Future<void> _refresh() async {
    ref.invalidate(taxDocumentsProvider(widget.year));
    try {
      await ref.read(taxDocumentsProvider(widget.year).future);
    } on Object {
      // Shown by the screen state.
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<TaxDocumentList> docs = ref.watch(
      taxDocumentsProvider(widget.year),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.taxDocsTitle)),
      body: RefreshIndicator(
        onRefresh: _refresh,
        child: TaxAsyncView<TaxDocumentList>(
          value: docs,
          onRetry: _refresh,
          loadingLabel: l10n.taxLoading,
          data: (TaxDocumentList list) => ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.only(bottom: Insets.xl),
            children: <Widget>[
              TaxLimitsHeader(limits: list.limits),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
                child: SectionCard(
                  title: l10n.taxPackTitle,
                  children: <Widget>[
                    Padding(
                      padding: const EdgeInsets.symmetric(
                        horizontal: Insets.md,
                      ),
                      child: Text(l10n.taxPackIntro),
                    ),
                    CheckboxListTile(
                      value: _includeProofs,
                      title: Text(l10n.taxPackIncludeProofs),
                      subtitle: Text(l10n.taxPackIncludeProofsHint),
                      onChanged: (bool? v) =>
                          setState(() => _includeProofs = v ?? false),
                    ),
                    if (_error != null)
                      Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: Insets.md,
                        ),
                        child: NoticeBanner(
                          message: _error!,
                          tone: NoticeTone.error,
                        ),
                      ),
                    Padding(
                      padding: const EdgeInsets.all(Insets.md),
                      child: SubmitButton(
                        label: l10n.taxPackCreate,
                        icon: Icons.picture_as_pdf_outlined,
                        onPressed: _export,
                      ),
                    ),
                    Padding(
                      padding: const EdgeInsets.symmetric(
                        horizontal: Insets.md,
                      ),
                      child: TextButton.icon(
                        onPressed: () => context.push(
                          AppRoutes.taxSaverRentReceipts(widget.year),
                        ),
                        icon: const Icon(Icons.key_outlined),
                        label: Text(l10n.taxRentTitle),
                      ),
                    ),
                  ],
                ),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  Insets.md,
                  Insets.md,
                  Insets.md,
                  Insets.xs,
                ),
                child: SectionHeading(l10n.taxDocsListTitle),
              ),
              if (list.documents.isEmpty)
                MessageStateView(
                  icon: Icons.folder_open_outlined,
                  title: l10n.taxDocsEmptyTitle,
                  body: l10n.taxDocsEmptyBody,
                )
              else
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
                  child: SectionCard(
                    children: <Widget>[
                      for (final TaxDocument d in list.documents)
                        TaxDocumentTile(document: d),
                    ],
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

/// One rent-receipts PDF or proof pack: when it was made, until when it can
/// be downloaded, and share buttons for its PDF and CSV.
class TaxDocumentTile extends ConsumerWidget {
  /// Creates the tile.
  const TaxDocumentTile({required this.document, super.key});

  /// The document.
  final TaxDocument document;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final TaxDocument d = document;
    final String kind = taxDocumentKindLabel(l10n, d.kind);
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.sm,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(kind, style: Theme.of(context).textTheme.titleSmall),
          Text(
            <String>[
              l10n.taxFy(d.fy),
              formatShortDate(d.createdAt, locale: locale),
              if (d.kind == TaxDocumentKind.rentReceipts)
                l10n.taxDocReceipts(d.receiptCount),
              if (d.pdfSizeBytes != null) formatFileSize(l10n, d.pdfSizeBytes),
            ].join(' · '),
          ),
          if (d.expired)
            Padding(
              padding: const EdgeInsets.only(top: Insets.xs),
              child: StatusLabel(
                text: l10n.taxDocExpired,
                icon: Icons.history_toggle_off,
              ),
            )
          else ...<Widget>[
            Text(
              l10n.taxDocAvailableUntil(
                formatShortDate(d.expiresAt, locale: locale),
              ),
              style: Theme.of(context).textTheme.bodySmall,
            ),
            Wrap(
              spacing: Insets.sm,
              children: <Widget>[
                TextButton.icon(
                  onPressed: () => shareTaxDocument(
                    context,
                    ref,
                    d.id,
                    TaxDocumentAccessInputFile.pdf,
                  ),
                  icon: const Icon(Icons.picture_as_pdf_outlined),
                  label: Text(
                    l10n.taxSharePdf,
                    semanticsLabel: l10n.taxSharePdfOf(kind),
                  ),
                ),
                if (d.hasCsv)
                  TextButton.icon(
                    onPressed: () => shareTaxDocument(
                      context,
                      ref,
                      d.id,
                      TaxDocumentAccessInputFile.csv,
                    ),
                    icon: const Icon(Icons.table_chart_outlined),
                    label: Text(
                      l10n.taxShareCsv,
                      semanticsLabel: l10n.taxShareCsvOf(kind),
                    ),
                  ),
              ],
            ),
          ],
        ],
      ),
    );
  }
}
