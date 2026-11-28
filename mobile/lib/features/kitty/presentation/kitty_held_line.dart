import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/kitty/application/kitty_providers.dart';

/// "Held for others: ₹X across 2 kitties" under the account where the
/// holder keeps kitty money ([accountId]), or, with a null [accountId], for
/// kitties held without a chosen account. Shows nothing when there is
/// nothing held (or while it loads or cannot load): it is a label, never
/// the account's balance.
class KittyHeldLine extends ConsumerWidget {
  /// Creates the line for [accountId] (null: no account chosen).
  const KittyHeldLine({required this.accountId, super.key});

  /// The account, or null for kitties without one.
  final String? accountId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final List<KittyHeldDto> all =
        ref.watch(kittiesHeldProvider).value ?? const <KittyHeldDto>[];
    final List<KittyHeldDto> mine = <KittyHeldDto>[
      for (final KittyHeldDto h in all)
        if (h.accountId == accountId && h.kitties.isNotEmpty) h,
    ];
    if (mine.isEmpty) {
      return const SizedBox.shrink();
    }
    return Column(
      children: <Widget>[
        for (final KittyHeldDto h in mine)
          ListTile(
            dense: true,
            contentPadding: const EdgeInsetsDirectional.only(
              start: Insets.xl,
              end: Insets.md,
            ),
            leading: const ExcludeSemantics(
              child: Icon(Icons.savings_outlined, size: 20),
            ),
            title: Text(
              (accountId == null ? l10n.ktHeldNoAccount : l10n.ktHeldForOthers)(
                formatMoney(context, ref, h.heldForOthers),
                h.kitties.length,
              ),
            ),
            subtitle: Text(l10n.ktHeldHelp),
            trailing: const Icon(Icons.chevron_right),
            onTap: () => _showKitties(context, ref, h),
          ),
      ],
    );
  }

  Future<void> _showKitties(
    BuildContext context,
    WidgetRef ref,
    KittyHeldDto held,
  ) => showModalBottomSheet<void>(
    context: context,
    useSafeArea: true,
    showDragHandle: true,
    isScrollControlled: true,
    builder: (BuildContext sheetContext) => SingleChildScrollView(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          for (final KittyHeldEntry k in held.kitties)
            ListTile(
              title: Text(k.name),
              subtitle: Text(
                sheetContext.l10n.ktHeldEntry(
                  formatMoney(sheetContext, ref, k.heldForOthers),
                  formatMoney(sheetContext, ref, k.cashOnHand),
                ),
              ),
              trailing: const Icon(Icons.chevron_right),
              onTap: () {
                Navigator.of(sheetContext).pop();
                context.push(AppRoutes.groupKitty(k.groupId, k.kittyId));
              },
            ),
        ],
      ),
    ),
  );
}
