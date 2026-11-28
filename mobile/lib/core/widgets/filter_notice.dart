import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';

/// Says that a list is narrowed by a filter that came with a link (for
/// example a Weekly Review task) and offers the whole list. The words say
/// it, not colour; it wraps at large text sizes.
class FilterNotice extends StatelessWidget {
  /// Creates the notice; [label] says what the list is narrowed to.
  const FilterNotice({required this.label, required this.onShowAll, super.key});

  /// What the list shows, in words (no names or values of anyone).
  final String label;

  /// Shows the whole list again.
  final VoidCallback onShowAll;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    return Semantics(
      container: true,
      liveRegion: true,
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: theme.colorScheme.surfaceContainerHighest,
          borderRadius: BorderRadius.circular(12),
        ),
        child: Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: Insets.md,
            vertical: Insets.xs,
          ),
          child: Wrap(
            crossAxisAlignment: WrapCrossAlignment.center,
            spacing: Insets.sm,
            children: <Widget>[
              Icon(
                Icons.filter_alt_outlined,
                size: 18,
                color: theme.colorScheme.onSurfaceVariant,
              ),
              Text(l10n.filterNoticeText(label)),
              TextButton(
                onPressed: onShowAll,
                child: Text(l10n.filterNoticeShowAll),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
