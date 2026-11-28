import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/money_map/application/money_map_providers.dart';
import 'package:montra_mobile/features/money_map/domain/money_map_display.dart';
import 'package:montra_mobile/features/money_map/presentation/money_map_widgets.dart';
import 'package:montra_mobile/features/people/presentation/people_pickers.dart';

/// Most trusted contacts a map can have.
const int moneyMapMaxContacts = 3;

/// Trusted contacts on the home screen: name, status, what they can see,
/// whether something is shared now, and the actions (preview, share now,
/// stop sharing, change sections, remove).
class MoneyMapContactsSection extends ConsumerWidget {
  /// Creates the section for [home].
  const MoneyMapContactsSection({required this.home, super.key});

  /// The home data.
  final MoneyMapHome home;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final List<MoneyMapContact> contacts = home.contacts;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        SectionHeading(l10n.mmContactsTitle),
        Text(l10n.mmContactsHint),
        const SizedBox(height: Insets.sm),
        if (contacts.isEmpty)
          Text(
            l10n.mmContactsEmpty,
            style: Theme.of(context).textTheme.bodyMedium?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        for (final MoneyMapContact c in contacts)
          Card(
            margin: const EdgeInsets.symmetric(vertical: Insets.xs),
            child: ListTile(
              key: Key('moneyMap.contact.${c.id}'),
              title: Text(c.displayName),
              subtitle: Text(
                <String>[
                  // Named on, or accepted on (the status is the label).
                  if (c.status == MoneyMapContactStatus.accepted &&
                      c.respondedAt != null)
                    l10n.mmContactAcceptedOn(
                      moneyMapDate(context, c.respondedAt!),
                    )
                  else
                    l10n.mmContactInvitedOn(moneyMapDate(context, c.invitedAt)),
                  l10n.mmContactSees(
                    c.sections
                        .map(
                          (MoneyMapContactSectionsItem s) =>
                              moneyMapSectionTitle(l10n, s.json),
                        )
                        .join(', '),
                  ),
                  if (c.share != null)
                    c.share!.kind == MoneyMapShareKind.manual
                        ? l10n.mmSharedOn(
                            moneyMapDate(context, c.share!.takenAt),
                          )
                        : l10n.mmReleasedOn(
                            moneyMapDate(context, c.share!.takenAt),
                          ),
                ].join('\n'),
              ),
              trailing: StatusLabel(
                text: moneyMapContactStatusLabel(l10n, c.status),
                tone: c.status == MoneyMapContactStatus.accepted
                    ? StatusTone.positive
                    : StatusTone.neutral,
              ),
              onTap: () => _contactActions(context, ref, home, c),
            ),
          ),
        const SizedBox(height: Insets.sm),
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: OutlinedButton.icon(
            key: const Key('moneyMap.addContact'),
            icon: const Icon(Icons.person_add_alt),
            label: Text(l10n.mmAddContact),
            onPressed: contacts.length >= moneyMapMaxContacts
                ? null
                : () => _addContact(context, ref, contacts),
          ),
        ),
        if (contacts.length >= moneyMapMaxContacts)
          Text(l10n.mmContactLimitNote),
        // Said before anything is released or shared.
        if (contacts.isNotEmpty &&
            home.release.state != MoneyMapReleaseState.released) ...<Widget>[
          const SizedBox(height: Insets.sm),
          NoticeBanner(
            key: const Key('moneyMap.downloadsWarning'),
            message: l10n.mmDownloadsWarning,
            tone: NoticeTone.warning,
          ),
        ],
      ],
    );
  }
}

Future<void> _addContact(
  BuildContext context,
  WidgetRef ref,
  List<MoneyMapContact> existing,
) async {
  final AppLocalizations l10n = context.l10n;
  final PersonChoice? person = await showPersonPicker(
    context,
    excludeIds: <String>{for (final MoneyMapContact c in existing) c.userId},
  );
  if (person == null || !context.mounted) {
    return;
  }
  final List<String>? sections = await showMoneyMapSectionChooser(
    context,
    title: l10n.mmChooseSectionsFor(person.displayName),
    initial: moneyMapSections,
  );
  if (sections == null || !context.mounted) {
    return;
  }
  final String key = Idempotency.generateKey();
  await runMoneyMapAction(
    context,
    () => ref
        .read(moneyMapHomeProvider.notifier)
        .addContact(
          MoneyMapContactInput(
            userId: person.userId,
            sections: sections
                .map(MoneyMapContactInputSectionsItem.fromJson)
                .toList(),
          ),
          key: key,
        ),
    success: l10n.mmContactAdded(person.displayName),
    reauth: true,
  );
}

Future<void> _contactActions(
  BuildContext context,
  WidgetRef ref,
  MoneyMapHome home,
  MoneyMapContact c,
) async {
  final AppLocalizations l10n = context.l10n;
  final MoneyMapHomeController ctrl = ref.read(moneyMapHomeProvider.notifier);
  final bool manual = c.share?.kind == MoneyMapShareKind.manual;
  final String? action = await showOptionSheet<String>(
    context,
    title: c.displayName,
    options: <SheetOption<String>>[
      SheetOption<String>(
        value: 'preview',
        label: l10n.mmPreviewAs(c.displayName),
        icon: Icons.visibility_outlined,
      ),
      if (c.status == MoneyMapContactStatus.accepted)
        SheetOption<String>(
          value: 'share',
          label: manual ? l10n.mmShareAgain : l10n.mmShareNow,
          icon: Icons.share_outlined,
        ),
      if (manual)
        SheetOption<String>(
          value: 'unshare',
          label: l10n.mmStopSharing,
          icon: Icons.block,
        ),
      SheetOption<String>(
        value: 'sections',
        label: l10n.mmChangeSections,
        icon: Icons.checklist,
      ),
      SheetOption<String>(
        value: 'remove',
        label: l10n.mmRemoveContact,
        icon: Icons.person_remove_outlined,
      ),
    ],
  );
  if (action == null || !context.mounted) {
    return;
  }
  switch (action) {
    case 'preview':
      await context.push(AppRoutes.moneyMapPreview(c.id));
    case 'share':
      final bool ok = await showConfirmDialog(
        context,
        title: l10n.mmShareTitle(c.displayName),
        body: l10n.mmShareBody,
        confirmLabel: l10n.mmShareNow,
      );
      if (ok && context.mounted) {
        await runMoneyMapAction(
          context,
          () => ctrl.share(c),
          success: l10n.mmShared(c.displayName),
          reauth: true,
        );
      }
    case 'unshare':
      await runMoneyMapAction(
        context,
        () => ctrl.unshare(c),
        success: l10n.mmUnshared,
      );
    case 'sections':
      final List<String>? sections = await showMoneyMapSectionChooser(
        context,
        title: l10n.mmChooseSectionsFor(c.displayName),
        initial: c.sections
            .map((MoneyMapContactSectionsItem s) => s.json)
            .toList(),
      );
      if (sections != null && context.mounted) {
        await runMoneyMapAction(
          context,
          () => ctrl.updateContact(c, sections),
          success: l10n.mmSectionsSaved,
          reauth: true,
        );
      }
    case 'remove':
      // With "two contacts must both ask" on, removing one of the last two
      // contacts who can ask switches it to any one contact (the server
      // does it and tells the owner): say so before removing.
      final bool ok = await showConfirmDialog(
        context,
        title: l10n.mmRemoveTitle(c.displayName),
        body: moneyMapRemoveSwitchesMode(home, c)
            ? '${l10n.mmRemoveBody}\n\n${l10n.mmRemoveSwitchesMode}'
            : l10n.mmRemoveBody,
        confirmLabel: l10n.mmRemoveContact,
        destructive: true,
      );
      if (ok && context.mounted) {
        await runMoneyMapAction(
          context,
          () => ctrl.removeContact(c),
          success: l10n.mmContactRemovedDone,
          reauth: true,
        );
      }
  }
}

/// Asks which sections a contact may see. Returns null when dismissed.
Future<List<String>?> showMoneyMapSectionChooser(
  BuildContext context, {
  required String title,
  required List<String> initial,
}) => showModalBottomSheet<List<String>>(
  context: context,
  isScrollControlled: true,
  useSafeArea: true,
  showDragHandle: true,
  builder: (BuildContext context) =>
      _SectionChooser(title: title, initial: initial),
);

class _SectionChooser extends StatefulWidget {
  const _SectionChooser({required this.title, required this.initial});

  final String title;
  final List<String> initial;

  @override
  State<_SectionChooser> createState() => _SectionChooserState();
}

class _SectionChooserState extends State<_SectionChooser> {
  late final Set<String> _chosen = widget.initial.toSet();

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return ListView(
      shrinkWrap: true,
      children: <Widget>[
        ContentFrame(child: SectionHeading(widget.title)),
        for (final String s in moneyMapSections)
          CheckboxListTile(
            value: _chosen.contains(s),
            title: Text(moneyMapSectionTitle(l10n, s)),
            onChanged: (bool? v) => setState(() {
              if (v ?? false) {
                _chosen.add(s);
              } else {
                _chosen.remove(s);
              }
            }),
          ),
        ContentFrame(
          child: FilledButton(
            key: const Key('moneyMap.sections.save'),
            onPressed: _chosen.isEmpty
                ? null
                : () => Navigator.of(context).pop(<String>[
                    for (final String s in moneyMapSections)
                      if (_chosen.contains(s)) s,
                  ]),
            child: Text(l10n.actionSave),
          ),
        ),
      ],
    );
  }
}
