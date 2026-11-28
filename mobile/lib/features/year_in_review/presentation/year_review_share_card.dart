import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/year_in_review/domain/year_in_review_display.dart';

/// Opens the share sheet for [recap]'s card.
Future<void> showYearReviewShareSheet(
  BuildContext context,
  YearReviewRecap recap,
) => showModalBottomSheet<void>(
  context: context,
  isScrollControlled: true,
  showDragHandle: true,
  builder: (BuildContext context) => YearReviewShareSheet(recap: recap),
);

/// The share card's preview, the per-card "Show amounts on this card"
/// switch (off by default and never saved) and the share button. The card
/// is drawn on the device ([RepaintBoundary.toImage]) and handed to the
/// system share sheet as a PNG; nothing is uploaded to Montra.
class YearReviewShareSheet extends ConsumerStatefulWidget {
  /// Creates the sheet.
  const YearReviewShareSheet({required this.recap, super.key});

  /// The recap shared.
  final YearReviewRecap recap;

  @override
  ConsumerState<YearReviewShareSheet> createState() =>
      _YearReviewShareSheetState();
}

class _YearReviewShareSheetState extends ConsumerState<YearReviewShareSheet> {
  final GlobalKey _card = GlobalKey();
  bool _showAmounts = false;
  bool _busy = false;

  Future<void> _share() async {
    final AppLocalizations l10n = context.l10n;
    final RenderObject? box = _card.currentContext?.findRenderObject();
    if (box is! RenderRepaintBoundary) {
      return;
    }
    setState(() => _busy = true);
    try {
      final ui.Image image = await box.toImage(pixelRatio: 3);
      final ByteData? data = await image.toByteData(
        format: ui.ImageByteFormat.png,
      );
      image.dispose();
      if (data == null) {
        throw StateError('no image');
      }
      await ref
          .read(fileExporterProvider)
          .share(
            DownloadedFile(
              name: 'montra-recap-${widget.recap.period.key}.png',
              bytes: data.buffer.asUint8List(),
              mimeType: 'image/png',
            ),
          );
    } on Object {
      if (mounted) {
        showSnack(context, l10n.yirShareFailed);
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    return SafeArea(
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.lg),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Semantics(
              header: true,
              child: Text(
                l10n.yirShareTitle,
                style: theme.textTheme.titleLarge,
              ),
            ),
            const SizedBox(height: Insets.sm),
            Text(l10n.yirShareIntro),
            const SizedBox(height: Insets.md),
            RepaintBoundary(
              key: _card,
              child: YearReviewShareCard(
                recap: widget.recap,
                showAmounts: _showAmounts,
              ),
            ),
            const SizedBox(height: Insets.sm),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              value: _showAmounts,
              title: Text(l10n.yirShareShowAmounts),
              subtitle: Text(l10n.yirShareShowAmountsHint),
              onChanged: (bool v) => setState(() => _showAmounts = v),
            ),
            const SizedBox(height: Insets.sm),
            FilledButton.icon(
              onPressed: _busy ? null : _share,
              icon: const Icon(Icons.share_outlined),
              label: Text(l10n.yirShareImage),
            ),
          ],
        ),
      ),
    );
  }
}

/// The image shared: the period, counts and percentages (no amounts,
/// merchant, category or person names) and, only when [showAmounts], money
/// in and out per currency. Text wraps, so it fits at 200 % text.
class YearReviewShareCard extends ConsumerWidget {
  /// Creates the card.
  const YearReviewShareCard({
    required this.recap,
    required this.showAmounts,
    super.key,
  });

  /// The recap.
  final YearReviewRecap recap;

  /// Whether money in and out are added (off by default).
  final bool showAmounts;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final ColorScheme scheme = theme.colorScheme;
    final String dates = Localizations.localeOf(context).toString();
    final String numbers = numberLocaleOf(context, ref);
    final List<String> lines = yearReviewShareLines(
      l10n,
      recap,
      locale: dates,
      showAmounts: showAmounts,
      formatMoney: (Money m) => formatMoneyText(m, numbers),
    );
    final TextStyle? onCard = theme.textTheme.titleMedium?.copyWith(
      color: scheme.onPrimaryContainer,
    );
    return Container(
      padding: const EdgeInsets.all(Insets.lg),
      decoration: BoxDecoration(
        color: scheme.primaryContainer,
        borderRadius: BorderRadius.circular(16),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Text(
            l10n.yirIntroTitle(
              yearReviewPeriodTitle(l10n, recap.period, dates),
            ),
            style: theme.textTheme.headlineSmall?.copyWith(
              color: scheme.onPrimaryContainer,
            ),
          ),
          const SizedBox(height: Insets.md),
          if (lines.isEmpty)
            Text(l10n.yirShareNothing, style: onCard)
          else
            for (final String line in lines)
              Padding(
                padding: const EdgeInsets.only(bottom: Insets.sm),
                child: Text(line, style: onCard),
              ),
          const SizedBox(height: Insets.sm),
          Text(
            l10n.yirShareFooter,
            style: theme.textTheme.bodySmall?.copyWith(
              color: scheme.onPrimaryContainer,
            ),
          ),
        ],
      ),
    );
  }
}
