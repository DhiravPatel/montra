import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/kitty/application/kitty_providers.dart';
import 'package:montra_mobile/features/kitty/domain/kitty_display.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_widgets.dart';

/// The `kitty` Home widget: the user's open kitties with cash on hand and
/// their position (`GET /kitties`), with its own loading, empty and error
/// states.
class KittyDashboardCard extends ConsumerWidget {
  /// Creates the card titled [title].
  const KittyDashboardCard({required this.title, super.key});

  /// The widget's name.
  final String title;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<KittyDto>> kitties = ref.watch(myKittiesProvider);
    final List<KittyDto>? list = kitties.value;
    final Widget body;
    if (list != null && list.isEmpty) {
      body = Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(l10n.ktDashEmpty),
            TextButton.icon(
              onPressed: () => context.push(AppRoutes.groups),
              icon: const Icon(Icons.groups_outlined),
              label: Text(l10n.ktDashOpenGroups),
            ),
          ],
        ),
      );
    } else if (list != null) {
      body = Column(
        children: <Widget>[
          for (final KittyDto k in list.take(5)) _KittyRow(kitty: k),
        ],
      );
    } else if (kitties.hasError && !kitties.isLoading) {
      body = Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(kittyError(l10n, kitties.error!)),
            TextButton.icon(
              onPressed: () => ref.invalidate(myKittiesProvider),
              icon: const Icon(Icons.refresh),
              label: Text(l10n.actionRetry),
            ),
          ],
        ),
      );
    } else {
      body = Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Center(
          child: Semantics(
            label: l10n.ktLoading,
            child: const CircularProgressIndicator(),
          ),
        ),
      );
    }
    return SectionCard(title: title, children: <Widget>[body]);
  }
}

class _KittyRow extends ConsumerWidget {
  const _KittyRow({required this.kitty});

  final KittyDto kitty;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final KittyDto k = kitty;
    final String position = formatMoney(context, ref, unsignedMoney(k.myNet));
    return ListTile(
      leading: const ExcludeSemantics(child: Icon(Icons.savings_outlined)),
      title: Text(k.name),
      isThreeLine: true,
      subtitle: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(k.groupName),
          Wrap(
            spacing: Insets.xs,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: <Widget>[
              Text('${l10n.ktCashOnHand}:'),
              MoneyText(k.cashOnHand, label: l10n.ktCashOnHand),
            ],
          ),
          Text(myPositionText(l10n, position, k.myNet.amountMinor)),
          if (k.toConfirm > 0 || k.lowBalance)
            Wrap(
              spacing: Insets.xs,
              runSpacing: Insets.xs,
              children: <Widget>[
                if (k.toConfirm > 0)
                  StatusLabel(
                    text: l10n.ktToConfirmCount(k.toConfirm),
                    tone: StatusTone.caution,
                  ),
                if (k.lowBalance)
                  StatusLabel(
                    text: l10n.ktLowBalance,
                    tone: StatusTone.caution,
                    icon: Icons.trending_down,
                  ),
              ],
            ),
        ],
      ),
      trailing: const Icon(Icons.chevron_right),
      onTap: () => context.push(AppRoutes.groupKitty(k.groupId, k.id)),
    );
  }
}
