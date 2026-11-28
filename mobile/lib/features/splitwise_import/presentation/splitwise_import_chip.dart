import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';

/// The labels of a group expense or payment that came from an import:
/// "Imported from Splitwise", and "Imported (net)" for a balance-preserving
/// entry (several payers, the full cost in the notes).
class ImportedRecordLabels extends StatelessWidget {
  /// Creates the labels for [mark].
  const ImportedRecordLabels({required this.mark, super.key});

  /// Where the record came from.
  final ImportMark mark;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Wrap(
      spacing: Insets.sm,
      runSpacing: Insets.xs,
      children: <Widget>[
        StatusLabel(text: l10n.swiChipImported, icon: Icons.move_down_outlined),
        if (mark.net)
          StatusLabel(text: l10n.swiChipNet, icon: Icons.balance_outlined),
      ],
    );
  }
}
