import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/gift_register/application/gift_register_providers.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';
import 'package:montra_mobile/features/labels/application/paged_list.dart';

/// A family chosen in a form: an existing card ([id]) or a typed [name]
/// that creates a card on the fly when saved.
@immutable
class FamilyChoice {
  /// Creates the choice.
  const FamilyChoice({required this.name, this.id});

  /// The card's ID, or null for a new card.
  final String? id;

  /// The name shown (and sent for a new card).
  final String name;
}

/// Picks a family card of the selected register (with [ownRegister], of
/// the user's own register), or types a new name. Returns null when
/// dismissed.
Future<FamilyChoice?> showGiftFamilyPicker(
  BuildContext context, {
  bool ownRegister = false,
}) => showModalBottomSheet<FamilyChoice>(
  context: context,
  isScrollControlled: true,
  useSafeArea: true,
  showDragHandle: true,
  builder: (BuildContext context) => _FamilyPicker(ownRegister: ownRegister),
);

class _FamilyPicker extends ConsumerStatefulWidget {
  const _FamilyPicker({required this.ownRegister});

  final bool ownRegister;

  @override
  ConsumerState<_FamilyPicker> createState() => _FamilyPickerState();
}

class _FamilyPickerState extends ConsumerState<_FamilyPicker> {
  final TextEditingController _q = TextEditingController();
  String _text = '';

  @override
  void dispose() {
    _q.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<GiftFamily>> list = widget.ownRegister
        ? ref
              .watch(giftOwnFamiliesProvider(_text))
              .whenData((CursorPage<GiftFamily> p) => p.items)
        : ref
              .watch(giftFamiliesProvider(GiftFamilyQuery(text: _text)))
              .whenData((PagedList<GiftFamily> p) => p.items);
    final List<GiftFamily> items = list.value ?? <GiftFamily>[];
    final String typed = _q.text.trim();
    final bool exact = items.any(
      (GiftFamily f) => f.name.toLowerCase() == typed.toLowerCase(),
    );
    return Padding(
      padding: EdgeInsets.only(
        left: Insets.md,
        right: Insets.md,
        bottom: MediaQuery.viewInsetsOf(context).bottom + Insets.md,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Semantics(
            header: true,
            child: Text(
              l10n.giftPickFamily,
              style: Theme.of(context).textTheme.titleLarge,
            ),
          ),
          const SizedBox(height: Insets.sm),
          TextField(
            controller: _q,
            autofocus: true,
            textInputAction: TextInputAction.done,
            decoration: InputDecoration(
              labelText: l10n.giftFamilyName,
              prefixIcon: const Icon(Icons.search),
            ),
            onChanged: (String v) => setState(() => _text = v.trim()),
            onSubmitted: (String v) {
              if (v.trim().isEmpty) {
                return;
              }
              final GiftFamily? match = items
                  .where(
                    (GiftFamily f) =>
                        f.name.toLowerCase() == v.trim().toLowerCase(),
                  )
                  .firstOrNull;
              Navigator.of(
                context,
              ).pop(FamilyChoice(id: match?.id, name: match?.name ?? v.trim()));
            },
          ),
          if (list.isLoading && items.isEmpty)
            const Padding(
              padding: EdgeInsets.all(Insets.md),
              child: Center(child: CircularProgressIndicator()),
            ),
          if (list.hasError && !list.isLoading)
            Padding(
              padding: const EdgeInsets.all(Insets.sm),
              child: Text(giftError(l10n, list.error!)),
            ),
          Flexible(
            child: ListView(
              shrinkWrap: true,
              children: <Widget>[
                if (typed.isNotEmpty && !exact)
                  ListTile(
                    leading: const Icon(Icons.person_add_alt),
                    title: Text(l10n.giftCreateCard(typed)),
                    onTap: () =>
                        Navigator.of(context).pop(FamilyChoice(name: typed)),
                  ),
                for (final GiftFamily f in items)
                  ListTile(
                    leading: const ExcludeSemantics(
                      child: Icon(Icons.family_restroom),
                    ),
                    title: Text(f.name),
                    subtitle: f.city == null && f.relation == null
                        ? null
                        : Text(
                            <String>[
                              if (f.relation != null)
                                giftRelationLabel(l10n, f.relation!.json),
                              ?f.city,
                            ].join(' · '),
                          ),
                    onTap: () =>
                        Navigator.of(context)
                            .pop(FamilyChoice(id: f.id, name: f.name)),
                  ),
                if (items.isEmpty && typed.isEmpty && list.hasValue)
                  Padding(
                    padding: const EdgeInsets.all(Insets.md),
                    child: Text(
                      l10n.giftFamiliesEmptyBody,
                      style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                        color: Theme.of(context).colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
