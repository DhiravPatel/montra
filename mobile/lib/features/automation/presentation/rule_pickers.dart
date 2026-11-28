import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/selection_sheet.dart';
import 'package:montra_mobile/features/cash_drawer/application/cash_drawer_providers.dart';
import 'package:montra_mobile/features/labels/application/labels_providers.dart';

/// A record chosen in the rule builders: its ID and name.
@immutable
class RefChoice {
  /// Creates the choice.
  const RefChoice(this.id, this.name);

  /// Record ID.
  final String id;

  /// Display name.
  final String name;
}

/// Picks one existing tag (a condition looks for one tag; no new tags are
/// created from a rule). Returns null when dismissed.
Future<RefChoice?> showRuleTagPicker(
  BuildContext context, {
  String? selectedId,
}) async {
  final Picked<RefChoice>? picked =
      await showSingleSelection<TagDto, RefChoice>(
        context,
        title: context.l10n.tagPickerTitle,
        source: tagsProvider,
        onRetry: (WidgetRef ref) => ref.invalidate(tagsProvider),
        items: (BuildContext context, List<TagDto> data) =>
            <SelectionItem<RefChoice>>[
              for (final TagDto t in data)
                SelectionItem<RefChoice>(
                  id: t.id,
                  value: RefChoice(t.id, t.name),
                  label: t.name,
                  leading: const Icon(Icons.sell_outlined),
                ),
            ],
        selectedId: selectedId,
        emptyText: context.l10n.tagPickerEmpty,
      );
  return picked?.value;
}

/// Envelopes of every cash drawer, flattened (a picker row each).
final FutureProvider<List<(CashDrawerDto, CashEnvelopeBriefDto)>>
ruleEnvelopeChoicesProvider =
    FutureProvider.autoDispose<List<(CashDrawerDto, CashEnvelopeBriefDto)>>((
      Ref ref,
    ) async {
      final List<CashDrawerDto> drawers = await ref.watch(
        cashDrawersProvider.future,
      );
      return <(CashDrawerDto, CashEnvelopeBriefDto)>[
        for (final CashDrawerDto d in drawers)
          for (final CashEnvelopeBriefDto e in d.envelopes) (d, e),
      ];
    });

/// Picks a Cash Drawer envelope (the action applies only to transactions
/// in that envelope's cash account). Returns null when dismissed.
Future<RefChoice?> showRuleEnvelopePicker(
  BuildContext context, {
  String? selectedId,
}) async {
  final AppLocalizations l10n = context.l10n;
  final Picked<RefChoice>? picked =
      await showSingleSelection<
        (CashDrawerDto, CashEnvelopeBriefDto),
        RefChoice
      >(
        context,
        title: l10n.autoEnvelopePickerTitle,
        source: ruleEnvelopeChoicesProvider,
        onRetry: (WidgetRef ref) => ref.invalidate(cashDrawersProvider),
        items:
            (
              BuildContext context,
              List<(CashDrawerDto, CashEnvelopeBriefDto)> data,
            ) => <SelectionItem<RefChoice>>[
              for (final (CashDrawerDto d, CashEnvelopeBriefDto e) in data)
                SelectionItem<RefChoice>(
                  id: e.id,
                  value: RefChoice(e.id, e.name),
                  label: e.name,
                  subtitle: d.accountName,
                  searchText: d.accountName,
                  leading: const Icon(Icons.mail_outline),
                ),
            ],
        selectedId: selectedId,
        emptyText: l10n.autoEnvelopePickerEmpty,
      );
  return picked?.value;
}
