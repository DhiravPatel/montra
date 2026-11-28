import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/core/files/file_widgets.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/features/gift_register/data/gift_register_api.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';

/// Exports the register (or one event, [eventId]) as CSV or PDF and hands
/// it to the share sheet ("Save to Files", Drive, mail…). Nothing is
/// written anywhere the user did not choose.
Future<void> showGiftExportSheet(
  BuildContext context,
  WidgetRef ref, {
  String? registerId,
  String? eventId,
}) async {
  final AppLocalizations l10n = context.l10n;
  final String? format = await showOptionSheet<String>(
    context,
    title: eventId == null ? l10n.giftExportRegister : l10n.giftExportEvent,
    options: <SheetOption<String>>[
      SheetOption<String>(
        value: 'csv',
        label: l10n.giftExportCsv,
        icon: Icons.table_view_outlined,
      ),
      SheetOption<String>(
        value: 'pdf',
        label: l10n.giftExportPdf,
        icon: Icons.picture_as_pdf_outlined,
      ),
    ],
  );
  if (format == null || !context.mounted) {
    return;
  }
  showSnack(context, l10n.giftExporting);
  try {
    final DownloadedFile file = await ref
        .read(giftRegisterApiProvider)
        .export(format: format, registerId: registerId, eventId: eventId);
    if (context.mounted) {
      await shareDownloadedFile(context, ref, file);
    }
  } on Object catch (error) {
    if (context.mounted) {
      showSnack(context, giftError(l10n, error));
    }
  }
}
