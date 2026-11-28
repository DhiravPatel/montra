import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/things_i_own/application/things_i_own_providers.dart';
import 'package:montra_mobile/features/things_i_own/presentation/things_i_own_widgets.dart';

/// Lets the user pick one of their Things I Own items that can be lent now
/// (`GET /owned-items?status=owned`). Returns null when dismissed.
Future<OwnedItem?> showOwnedItemPicker(BuildContext context) =>
    showModalBottomSheet<OwnedItem>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (BuildContext sheetContext) => const _OwnedItemPickerSheet(),
    );

/// Marks Things I Own data as changed (after lending an owned item, which
/// puts it in the `lent` state).
void ownedItemsChanged(WidgetRef ref) =>
    ref.read(thingsIOwnRevisionProvider.notifier).bump();

class _OwnedItemPickerSheet extends ConsumerWidget {
  const _OwnedItemPickerSheet();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<OwnedItem>> items = ref.watch(
      lendableOwnedItemsProvider,
    );
    return SizedBox(
      height: MediaQuery.sizeOf(context).height * 0.7,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Semantics(
              header: true,
              child: Text(
                l10n.tioPickerTitle,
                style: Theme.of(context).textTheme.titleLarge,
              ),
            ),
          ),
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(
              l10n.tioPickerHelp,
              style: Theme.of(context).textTheme.bodySmall,
            ),
          ),
          Expanded(
            child: AsyncValueView<List<OwnedItem>>(
              value: items,
              onRetry: () => ref.invalidate(lendableOwnedItemsProvider),
              isEmpty: (List<OwnedItem> list) => list.isEmpty,
              empty: MessageStateView(
                icon: Icons.inventory_2_outlined,
                title: l10n.tioPickerEmptyTitle,
                body: l10n.tioPickerEmptyBody,
              ),
              data: (List<OwnedItem> list) => ListView(
                children: <Widget>[
                  for (final OwnedItem i in list)
                    ListTile(
                      leading: OwnedPhoto(fileId: i.photoFileId, size: 40),
                      title: Text(i.name),
                      subtitle: i.model == null ? null : Text(i.model!),
                      onTap: () => Navigator.of(context).pop(i),
                    ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}
