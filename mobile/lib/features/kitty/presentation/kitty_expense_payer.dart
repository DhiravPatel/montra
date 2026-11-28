import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/features/kitty/application/kitty_providers.dart';
import 'package:montra_mobile/features/kitty/domain/kitty_codes.dart';
import 'package:montra_mobile/features/kitty/domain/kitty_display.dart';

export 'package:montra_mobile/features/kitty/application/kitty_providers.dart'
    show groupKittiesProvider, kittyChanged;
export 'package:montra_mobile/features/kitty/domain/kitty_display.dart'
    show KittyShortfall;
export 'package:montra_mobile/features/kitty/presentation/kitty_paths.dart'
    show KittyPaths;
export 'package:montra_mobile/features/kitty/presentation/kitty_widgets.dart'
    show KittyBadge;

/// Open kitties of a group that the user may pay an expense from
/// (collecting or active, and the user is in them).
List<KittyDto> payableKitties(List<KittyDto> kitties) => <KittyDto>[
  for (final KittyDto k in kitties)
    if (kittyIsOpen(k.state.json) &&
        (k.myRole == KittyDtoMyRole.holder ||
            k.myRole == KittyDtoMyRole.member))
      k,
];

/// The members of kitty [kittyId] who are still active in the group (the
/// default participants of an expense paid from it).
Future<Set<String>> kittyMemberIds(WidgetRef ref, String kittyId) async {
  final KittyDetailDto k = await ref.read(kittyDetailProvider(kittyId).future);
  return <String>{
    for (final KittyMemberDto m in k.members)
      if (m.inKitty && m.memberStatus == KittyMemberDtoMemberStatus.active)
        m.person.userId,
  };
}

/// The quick "Paid from kitty" switch of the add-expense screen, with a
/// kitty picker when several are open. Shows nothing while the group's
/// kitties load, when they cannot load or when there is none to pay from:
/// the expense is then paid by people as usual.
class KittyPayerToggle extends ConsumerWidget {
  /// Creates the switch for [groupId]; [selectedId] is the chosen kitty
  /// (null: paid by people).
  const KittyPayerToggle({
    required this.groupId,
    required this.selectedId,
    required this.onChanged,
    super.key,
  });

  /// The group.
  final String groupId;

  /// The kitty paying, or null.
  final String? selectedId;

  /// Called with the chosen kitty, or null when switched off.
  final ValueChanged<KittyDto?> onChanged;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final List<KittyDto> kitties = payableKitties(
      ref
              .watch(groupKittiesProvider((groupId: groupId, state: 'open')))
              .value ??
          const <KittyDto>[],
    );
    if (kitties.isEmpty) {
      return const SizedBox.shrink();
    }
    KittyDto? selected;
    for (final KittyDto k in kitties) {
      if (k.id == selectedId) {
        selected = k;
      }
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        SwitchListTile(
          contentPadding: EdgeInsets.zero,
          secondary: const ExcludeSemantics(
            child: Icon(Icons.savings_outlined),
          ),
          title: Text(l10n.ktPaidFromKitty),
          subtitle: Text(
            selected == null
                ? l10n.ktPaidFromKittyHelp
                : l10n.ktPaidFromKittyCash(
                    selected.name,
                    formatMoney(context, ref, selected.cashOnHand),
                  ),
          ),
          value: selectedId != null,
          onChanged: (bool on) =>
              onChanged(on ? (selected ?? kitties.first) : null),
        ),
        if (selectedId != null && kitties.length > 1) ...<Widget>[
          SelectorField(
            label: l10n.ktWhichKitty,
            value: selected?.name,
            icon: Icons.savings_outlined,
            onTap: () async {
              final String? picked = await showOptionSheet<String>(
                context,
                title: l10n.ktWhichKitty,
                selected: selectedId,
                options: <SheetOption<String>>[
                  for (final KittyDto k in kitties)
                    SheetOption<String>(
                      value: k.id,
                      label: k.name,
                      subtitle: l10n.ktCashOnHandIs(
                        formatMoney(context, ref, k.cashOnHand),
                      ),
                    ),
                ],
              );
              if (picked != null) {
                onChanged(kitties.firstWhere((KittyDto k) => k.id == picked));
              }
            },
          ),
          const SizedBox(height: Insets.sm),
        ],
      ],
    );
  }
}

/// What the user chose when the kitty could not pay in full.
enum KittyShortfallChoice {
  /// The holder paid the extra from their own pocket (an advance).
  advance,

  /// Record a contribution first.
  contribute,

  /// Ask the group for a top-up.
  topUp,
}

/// Tells the user the kitty only has part of the amount. The holder
/// ([KittyShortfall.canAdvance]) is asked whether they paid the extra
/// themselves; anyone else is refused with a "Request top-up" shortcut.
/// Returns null when dismissed.
Future<KittyShortfallChoice?> showKittyShortfallDialog(
  BuildContext context,
  KittyShortfall shortfall,
) {
  final AppLocalizations l10n = context.l10n;
  final String locale = l10n.localeName;
  final String available =
      kittyParamMoney(shortfall.available, shortfall.currency, locale) ??
      '${shortfall.available} ${shortfall.currency}';
  final String extra =
      kittyParamMoney(shortfall.shortfall, shortfall.currency, locale) ??
      '${shortfall.shortfall} ${shortfall.currency}';
  return showDialog<KittyShortfallChoice>(
    context: context,
    builder: (BuildContext dialogContext) => AlertDialog(
      title: Text(l10n.ktShortTitle),
      content: Text(
        shortfall.canAdvance
            ? l10n.ktShortAskAdvance(available, extra)
            : l10n.ktShortRefused(available, extra),
      ),
      actions: shortfall.canAdvance
          ? <Widget>[
              TextButton(
                onPressed: () =>
                    Navigator.of(dialogContext)
                        .pop(KittyShortfallChoice.contribute),
                child: Text(l10n.ktShortNo),
              ),
              FilledButton(
                onPressed: () =>
                    Navigator.of(dialogContext)
                        .pop(KittyShortfallChoice.advance),
                child: Text(l10n.ktShortYes),
              ),
            ]
          : <Widget>[
              TextButton(
                onPressed: () => Navigator.of(dialogContext).pop(),
                child: Text(l10n.actionCancel),
              ),
              FilledButton(
                onPressed: () =>
                    Navigator.of(dialogContext).pop(KittyShortfallChoice.topUp),
                child: Text(l10n.ktRequestTopUp),
              ),
            ],
    ),
  );
}

/// "Paid by" for a kitty-paid expense: the kitty, its amount and any
/// advance the holder covered.
class KittyPaidByRows extends ConsumerWidget {
  /// Creates the rows for [payer].
  const KittyPaidByRows({required this.payer, super.key});

  /// The kitty that paid.
  final KittyPayerDto payer;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        DetailRow(
          label: l10n.ktPaidFromKittyNamed(payer.name),
          semanticsValue: formatMoney(context, ref, payer.amount),
          child: MoneyText(payer.amount),
        ),
        if (payer.advance.amountMinor > 0)
          DetailRow(
            label: l10n.ktAdvanceByHolder,
            semanticsValue: formatMoney(context, ref, payer.advance),
            child: MoneyText(payer.advance),
          ),
      ],
    );
  }
}
