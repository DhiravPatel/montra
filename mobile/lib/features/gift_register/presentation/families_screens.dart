import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/gift_register/application/gift_register_providers.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_widgets.dart';
import 'package:montra_mobile/features/labels/application/paged_list.dart';
import 'package:montra_mobile/features/labels/presentation/load_more_footer.dart';

/// The private address book of the selected register: family and person
/// cards (never matched to Montra users, never contacted), searchable by
/// name, city or a member's name, with archived cards on their own tab.
class GiftFamiliesScreen extends ConsumerStatefulWidget {
  /// Creates the screen, optionally searching for [initialQuery].
  const GiftFamiliesScreen({this.initialQuery, super.key});

  /// Search text to start with.
  final String? initialQuery;

  @override
  ConsumerState<GiftFamiliesScreen> createState() => _GiftFamiliesScreenState();
}

class _GiftFamiliesScreenState extends ConsumerState<GiftFamiliesScreen> {
  late final TextEditingController _query = TextEditingController(
    text: widget.initialQuery ?? '',
  );
  late String _text = widget.initialQuery ?? '';
  bool _archived = false;

  @override
  void dispose() {
    _query.dispose();
    super.dispose();
  }

  Future<void> _create() async {
    final GiftFamilyDetail? created = await showGiftFamilyForm(context, ref);
    if (created != null && mounted) {
      await context.push(AppRoutes.giftFamily(created.id));
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final GiftFamilyQuery q = GiftFamilyQuery(text: _text, archived: _archived);
    final AsyncValue<PagedList<GiftFamily>> list = ref.watch(
      giftFamiliesProvider(q),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.giftFamiliesTitle)),
      floatingActionButton: FloatingActionButton.extended(
        heroTag: null,
        onPressed: _create,
        icon: const Icon(Icons.person_add_alt),
        label: Text(l10n.giftFamilyAdd),
      ),
      body: Column(
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.sm,
              Insets.md,
              0,
            ),
            child: TextField(
              controller: _query,
              textInputAction: TextInputAction.search,
              decoration: InputDecoration(
                labelText: l10n.giftSearchFamilies,
                prefixIcon: const Icon(Icons.search),
              ),
              onSubmitted: (String v) => setState(() => _text = v.trim()),
            ),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(l10n.giftShowArchived),
              value: _archived,
              onChanged: (bool v) => setState(() => _archived = v),
            ),
          ),
          Text(
            l10n.giftFamiliesPrivate,
            style: Theme.of(context).textTheme.bodySmall,
          ),
          Expanded(
            child: GiftValueView<PagedList<GiftFamily>>(
              value: list,
              onRetry: () => ref.invalidate(giftFamiliesProvider(q)),
              data: (PagedList<GiftFamily> page) {
                if (page.items.isEmpty) {
                  return MessageStateView(
                    icon: Icons.contacts_outlined,
                    title: _text.isEmpty
                        ? l10n.giftFamiliesEmpty
                        : l10n.giftFamiliesNoMatch,
                    body: _text.isEmpty ? l10n.giftFamiliesEmptyBody : null,
                    action: FilledButton.icon(
                      onPressed: _create,
                      icon: const Icon(Icons.person_add_alt),
                      label: Text(l10n.giftFamilyAdd),
                    ),
                  );
                }
                return ListView.builder(
                  padding: const EdgeInsets.only(bottom: 96),
                  itemCount: page.items.length + 1,
                  itemBuilder: (BuildContext context, int i) {
                    if (i == page.items.length) {
                      return LoadMoreFooter(
                        list: page,
                        onLoadMore: () => ref
                            .read(giftFamiliesProvider(q).notifier)
                            .loadMore(),
                      );
                    }
                    final GiftFamily f = page.items[i];
                    final List<String> parts = <String>[
                      if (f.relation != null)
                        giftRelationLabel(l10n, f.relation!.json),
                      ?f.city,
                      l10n.giftCount(f.giftCount),
                    ];
                    return ListTile(
                      leading: const ExcludeSemantics(
                        child: Icon(Icons.family_restroom),
                      ),
                      title: Text(f.name),
                      subtitle: Text(parts.join(' · ')),
                      onTap: () => context.push(AppRoutes.giftFamily(f.id)),
                    );
                  },
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}

/// Opens the family card form: a new card, or an edit of [existing].
/// Returns the saved card, or null when cancelled.
Future<GiftFamilyDetail?> showGiftFamilyForm(
  BuildContext context,
  WidgetRef ref, {
  GiftFamilyDetail? existing,
}) => showModalBottomSheet<GiftFamilyDetail>(
  context: context,
  isScrollControlled: true,
  useSafeArea: true,
  showDragHandle: true,
  builder: (BuildContext context) => _FamilyForm(existing: existing),
);

class _FamilyForm extends ConsumerStatefulWidget {
  const _FamilyForm({this.existing});

  final GiftFamilyDetail? existing;

  @override
  ConsumerState<_FamilyForm> createState() => _FamilyFormState();
}

class _FamilyFormState extends ConsumerState<_FamilyForm> {
  late final GiftFamilyDetail? _e = widget.existing;
  late final TextEditingController _name = TextEditingController(
    text: _e?.name,
  );
  late final TextEditingController _city = TextEditingController(
    text: _e?.city,
  );
  late final TextEditingController _notes = TextEditingController(
    text: _e?.notes,
  );
  late final TextEditingController _members = TextEditingController(
    text: _e?.members.map((GiftFamilyMember m) => m.name).join('\n'),
  );
  late String? _relation = _e?.relation?.json;
  late final String _key = ref.read(giftActionsProvider).newKey();
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _name.dispose();
    _city.dispose();
    _notes.dispose();
    _members.dispose();
    super.dispose();
  }

  List<GiftFamilyMember> get _memberList => <GiftFamilyMember>[
    for (final String line in _members.text.split('\n'))
      if (line.trim().isNotEmpty) GiftFamilyMember(name: line.trim()),
  ];

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    if (_name.text.trim().isEmpty) {
      setState(() => _error = l10n.giftNameRequired);
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final GiftActions a = ref.read(giftActionsProvider);
      final GiftFamilyDetail? e = _e;
      final GiftFamilyDetail saved;
      if (e == null) {
        saved = await a.createFamily(
          GiftFamilyInput(
            registerId: ref.read(giftRegisterSelectionProvider),
            name: _name.text.trim(),
            relation: _relation == null
                ? null
                : GiftFamilyInputRelation.fromJson(_relation!),
            city: _city.text.trim().isEmpty ? null : _city.text.trim(),
            notes: _notes.text.trim().isEmpty ? null : _notes.text.trim(),
            members: _memberList,
          ),
          _key,
        );
      } else {
        final List<GiftFamilyPatchClearItem> clear = <GiftFamilyPatchClearItem>[
          if (_relation == null && e.relation != null)
            GiftFamilyPatchClearItem.relation,
          if (_city.text.trim().isEmpty && e.city != null)
            GiftFamilyPatchClearItem.city,
          if (_notes.text.trim().isEmpty && e.notes != null)
            GiftFamilyPatchClearItem.notes,
        ];
        saved = await a.updateFamily(
          e.id,
          GiftFamilyPatch(
            version: e.version,
            name: _name.text.trim(),
            relation: _relation == null
                ? null
                : GiftFamilyPatchRelation.fromJson(_relation!),
            city: _city.text.trim().isEmpty ? null : _city.text.trim(),
            notes: _notes.text.trim().isEmpty ? null : _notes.text.trim(),
            members: _memberList,
            clear: clear.isEmpty ? null : clear,
          ),
        );
      }
      if (mounted) {
        Navigator.of(context).pop(saved);
      }
    } on Object catch (error) {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = giftError(l10n, error);
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Padding(
      padding: EdgeInsets.only(
        left: Insets.md,
        right: Insets.md,
        bottom: MediaQuery.viewInsetsOf(context).bottom + Insets.md,
      ),
      child: SingleChildScrollView(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Semantics(
              header: true,
              child: Text(
                _e == null ? l10n.giftFamilyAdd : l10n.giftFamilyEdit,
                style: Theme.of(context).textTheme.titleLarge,
              ),
            ),
            const SizedBox(height: Insets.sm),
            Text(
              l10n.giftFamiliesPrivate,
              style: Theme.of(context).textTheme.bodySmall,
            ),
            const SizedBox(height: Insets.md),
            TextField(
              controller: _name,
              autofocus: _e == null,
              maxLength: 120,
              textInputAction: TextInputAction.next,
              decoration: InputDecoration(labelText: l10n.giftFamilyName),
            ),
            DropdownButtonFormField<String?>(
              initialValue: _relation,
              decoration: InputDecoration(labelText: l10n.giftRelation),
              items: <DropdownMenuItem<String?>>[
                DropdownMenuItem<String?>(child: Text(l10n.giftRelationNone)),
                for (final String r in giftRelations)
                  DropdownMenuItem<String?>(
                    value: r,
                    child: Text(giftRelationLabel(l10n, r)),
                  ),
              ],
              onChanged: (String? v) => setState(() => _relation = v),
            ),
            const SizedBox(height: Insets.sm),
            TextField(
              controller: _city,
              maxLength: 80,
              textInputAction: TextInputAction.next,
              decoration: InputDecoration(labelText: l10n.giftCity),
            ),
            TextField(
              controller: _members,
              minLines: 2,
              maxLines: 6,
              decoration: InputDecoration(
                labelText: l10n.giftMembers,
                helperText: l10n.giftMembersHelp,
              ),
            ),
            const SizedBox(height: Insets.sm),
            TextField(
              controller: _notes,
              minLines: 1,
              maxLines: 4,
              maxLength: 2000,
              decoration: InputDecoration(labelText: l10n.giftNotes),
            ),
            if (_error != null)
              Padding(
                padding: const EdgeInsets.only(bottom: Insets.sm),
                child: Text(
                  _error!,
                  style: TextStyle(color: Theme.of(context).colorScheme.error),
                ),
              ),
            FilledButton(
              onPressed: _busy ? null : _save,
              child: Text(l10n.actionSave),
            ),
          ],
        ),
      ),
    );
  }
}

/// A family card: members, notes, the history both ways with totals per
/// currency, the events they host, and edit / archive / delete (only a
/// card without gifts can be deleted).
class GiftFamilyScreen extends ConsumerWidget {
  /// Creates the screen for [familyId].
  const GiftFamilyScreen({required this.familyId, super.key});

  /// The card.
  final String familyId;

  Future<void> _menu(
    BuildContext context,
    WidgetRef ref,
    GiftFamilyDetail f,
    String action,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final GiftActions a = ref.read(giftActionsProvider);
    try {
      switch (action) {
        case 'edit':
          await showGiftFamilyForm(context, ref, existing: f);
        case 'archive':
        case 'unarchive':
          await a.setArchived(
            f.id,
            archived: action == 'archive',
            version: f.version,
          );
        case 'delete':
          final bool ok = await showConfirmDialog(
            context,
            title: l10n.giftFamilyDeleteTitle,
            body: l10n.giftFamilyDeleteBody,
            confirmLabel: l10n.actionDelete,
            destructive: true,
          );
          if (!ok) {
            return;
          }
          await a.deleteFamily(f.id, f.version);
          if (context.mounted) {
            context.pop();
          }
      }
    } on ApiException catch (error) {
      if (context.mounted) {
        showSnack(context, giftError(l10n, error));
      }
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<GiftFamilyDetail> value = ref.watch(
      giftFamilyProvider(familyId),
    );
    final GiftFamilyDetail? f = value.value;
    return Scaffold(
      appBar: AppBar(
        title: Text(f?.name ?? l10n.giftFamilyTitle),
        actions: <Widget>[
          if (f != null)
            PopupMenuButton<String>(
              tooltip: l10n.giftMoreActions,
              onSelected: (String a) => _menu(context, ref, f, a),
              itemBuilder: (BuildContext context) => <PopupMenuEntry<String>>[
                PopupMenuItem<String>(
                  value: 'edit',
                  child: Text(l10n.actionEdit),
                ),
                if (f.status.json == 'archived')
                  PopupMenuItem<String>(
                    value: 'unarchive',
                    child: Text(l10n.giftUnarchive),
                  )
                else
                  PopupMenuItem<String>(
                    value: 'archive',
                    child: Text(l10n.giftArchive),
                  ),
                if (f.canDelete)
                  PopupMenuItem<String>(
                    value: 'delete',
                    child: Text(l10n.actionDelete),
                  ),
              ],
            ),
        ],
      ),
      floatingActionButton: f == null
          ? null
          : FloatingActionButton.extended(
              heroTag: null,
              onPressed: () => context.push(
                AppRoutes.giftNew(direction: 'given', familyId: f.id),
              ),
              icon: const Icon(Icons.add),
              label: Text(l10n.giftAdd),
            ),
      body: GiftValueView<GiftFamilyDetail>(
        value: value,
        onRetry: () => ref.invalidate(giftFamilyProvider(familyId)),
        data: (GiftFamilyDetail f) => _FamilyBody(family: f),
      ),
    );
  }
}

class _FamilyBody extends StatelessWidget {
  const _FamilyBody({required this.family});

  final GiftFamilyDetail family;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = giftLocale(context);
    final GiftFamilyDetail f = family;
    return ListView(
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.sm, Insets.md, 96),
      children: <Widget>[
        SectionCard(
          children: <Widget>[
            if (f.status.json == 'archived')
              DetailRow(label: l10n.giftStatus, value: l10n.giftArchived),
            if (f.relation != null)
              DetailRow(
                label: l10n.giftRelation,
                value: giftRelationLabel(l10n, f.relation!.json),
              ),
            if (f.city != null) DetailRow(label: l10n.giftCity, value: f.city),
            if (f.members.isNotEmpty)
              DetailRow(
                label: l10n.giftMembers,
                value: f.members.map((GiftFamilyMember m) => m.name).join(', '),
              ),
            if (f.notes != null)
              DetailRow(label: l10n.giftNotes, value: f.notes),
            DetailRow(
              label: l10n.giftAddedByLabel,
              value: giftAddedByText(l10n, f.addedBy),
            ),
          ],
        ),
        const SizedBox(height: Insets.md),
        GiftReciprocityCard(reciprocity: f.reciprocity),
        const SizedBox(height: Insets.md),
        SectionCard(
          title: l10n.giftTheirEvents,
          children: <Widget>[
            if (f.events.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(
                  l10n.giftNoHostedEvents,
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            for (final GiftEvent e in f.events)
              GiftEventTile(
                event: e,
                onTap: () => context.push(AppRoutes.giftEvent(e.id)),
              ),
            Padding(
              padding: const EdgeInsets.all(Insets.sm),
              child: TextButton.icon(
                onPressed: () => context.push(
                  AppRoutes.giftEventNew(side: 'theirs', familyId: f.id),
                ),
                icon: const Icon(Icons.add),
                label: Text(l10n.giftAddEvent),
              ),
            ),
          ],
        ),
        if (!f.canDelete)
          Padding(
            padding: const EdgeInsets.only(top: Insets.sm),
            child: Text(
              l10n.giftFamilyKeepHint,
              style: Theme.of(context).textTheme.bodySmall,
            ),
          ),
        if (f.lastGiftDate != null)
          Text(
            l10n.giftLastGift(
              LocalDates.display(f.lastGiftDate!, locale: locale),
            ),
            style: Theme.of(context).textTheme.bodySmall,
          ),
      ],
    );
  }
}
