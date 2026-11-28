import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/money_map/application/money_map_providers.dart';
import 'package:montra_mobile/features/money_map/data/money_map_api.dart';
import 'package:montra_mobile/features/money_map/domain/money_map_display.dart';
import 'package:montra_mobile/features/money_map/presentation/money_map_forms.dart';
import 'package:montra_mobile/features/money_map/presentation/money_map_widgets.dart';

/// One section: relevance, its entries (typed or pulled from Montra, the
/// pulled ones live until release) and what is included automatically.
class MoneyMapSectionScreen extends ConsumerWidget {
  /// Creates the screen for [section].
  const MoneyMapSectionScreen({required this.section, super.key});

  /// Section key.
  final String section;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    if (section == 'letter') {
      return const MoneyMapLetterScreen();
    }
    if (!moneyMapEntrySections.contains(section)) {
      // A mistyped or old link: not a section of any map.
      return Scaffold(
        appBar: AppBar(title: Text(l10n.mmNotFoundTitle)),
        body: const MoneyMapNotFoundView(),
      );
    }
    final AsyncValue<MoneyMapSection> value = ref.watch(
      moneyMapSectionProvider(section),
    );
    final bool loaded = value.hasValue && !value.hasError;
    Future<void> refresh() async {
      ref.invalidate(moneyMapSectionProvider(section));
      try {
        await ref.read(moneyMapSectionProvider(section).future);
      } on Object {
        // Shown by the view.
      }
    }

    return Scaffold(
      appBar: AppBar(title: Text(moneyMapSectionTitle(l10n, section))),
      floatingActionButton: loaded
          ? FloatingActionButton.extended(
              key: const Key('moneyMap.entry.add'),
              heroTag: null,
              onPressed: () =>
                  context.push(AppRoutes.moneyMapEntryNew(section)),
              icon: const Icon(Icons.add),
              label: Text(l10n.mmAddEntry),
            )
          : null,
      body: MoneyMapAsyncView<MoneyMapSection>(
        value: value,
        onRetry: refresh,
        data: (MoneyMapSection s) => RefreshIndicator(
          onRefresh: refresh,
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.only(bottom: 96),
            children: <Widget>[
              ContentFrame(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: <Widget>[
                    Text(moneyMapSectionHint(l10n, section)),
                    const SizedBox(height: Insets.sm),
                    const MoneyMapDisclaimer(),
                  ],
                ),
              ),
              SwitchListTile(
                key: const Key('moneyMap.section.relevant'),
                value: s.relevant,
                title: Text(l10n.mmRelevant),
                subtitle: Text(l10n.mmRelevantHint),
                onChanged: (bool v) => runMoneyMapAction(
                  context,
                  () => ref
                      .read(moneyMapHomeProvider.notifier)
                      .setRelevant(section, relevant: v),
                ),
              ),
              if (moneyMapPullSections.contains(section))
                ContentFrame(
                  child: Align(
                    alignment: AlignmentDirectional.centerStart,
                    child: OutlinedButton.icon(
                      key: const Key('moneyMap.pull'),
                      icon: const Icon(Icons.download_for_offline_outlined),
                      label: Text(l10n.mmPullFromMontra),
                      onPressed: () => showModalBottomSheet<void>(
                        context: context,
                        isScrollControlled: true,
                        useSafeArea: true,
                        showDragHandle: true,
                        builder: (BuildContext context) =>
                            MoneyMapSourcesSheet(section: section),
                      ),
                    ),
                  ),
                ),
              ContentFrame(child: SectionHeading(l10n.mmEntriesTitle)),
              if (s.entries.isEmpty)
                ContentFrame(
                  child: MessageStateView(
                    icon: Icons.edit_note,
                    title: l10n.mmEntriesEmpty,
                    body: l10n.mmEntriesEmptyBody,
                  ),
                )
              else
                for (final MoneyMapEntry e in s.entries)
                  ContentFrame(
                    child: MoneyMapItemCard(
                      key: Key('moneyMap.entry.${e.id}'),
                      fields: e.fields,
                      record: e.live,
                      onTap: () =>
                          context.push(AppRoutes.moneyMapEntry(section, e.id)),
                    ),
                  ),
              if (s.automatic.isNotEmpty) ...<Widget>[
                ContentFrame(child: SectionHeading(l10n.mmAutomaticTitle)),
                ContentFrame(child: Text(l10n.mmAutomaticHint)),
                for (final MoneyMapLive r in s.automatic)
                  MoneyMapLiveTile(record: r),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

/// "Include these records?": Montra records the section can pull, with
/// checkboxes. Records already in the section are marked.
class MoneyMapSourcesSheet extends ConsumerStatefulWidget {
  /// Creates the sheet for [section].
  const MoneyMapSourcesSheet({required this.section, super.key});

  /// Section key.
  final String section;

  @override
  ConsumerState<MoneyMapSourcesSheet> createState() =>
      _MoneyMapSourcesSheetState();
}

class _MoneyMapSourcesSheetState extends ConsumerState<MoneyMapSourcesSheet> {
  final Set<String> _chosen = <String>{};
  final Map<String, String> _keys = <String, String>{};
  bool _busy = false;

  /// Why including failed, shown in the sheet (a snack bar would be hidden
  /// behind it).
  String? _error;

  Future<void> _include(List<MoneyMapSourceOption> options) async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _busy = true;
      _error = null;
    });
    final MoneyMapApi api = ref.read(moneyMapApiProvider);
    final MoneyMapRevision revision = ref.read(
      moneyMapRevisionProvider.notifier,
    );
    final int count = _chosen.length;
    String? error;
    try {
      for (final MoneyMapSourceOption o in options) {
        if (!_chosen.contains(o.record.id)) {
          continue;
        }
        await api.createEntry(
          MoneyMapEntryInput(
            section: MoneyMapEntryInputSection.fromJson(widget.section),
            sourceType: MoneyMapEntryInputSourceType.fromJson(
              o.record.kind.json,
            ),
            sourceId: o.record.id,
            fields: const MoneyMapFields(),
          ),
          key: _keys.putIfAbsent(o.record.id, Idempotency.generateKey),
        );
      }
    } on Object catch (e) {
      error = moneyMapErrorText(l10n, e);
    } finally {
      // Records included before a failure are in the map: show them.
      revision.bump();
    }
    if (!mounted) {
      return;
    }
    if (error == null) {
      showSnack(context, l10n.mmIncluded(count));
      Navigator.of(context).pop();
      return;
    }
    setState(() {
      _busy = false;
      _error = error;
    });
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<MoneyMapSourceOption>> value = ref.watch(
      moneyMapSourcesProvider(widget.section),
    );
    return AsyncValueView<List<MoneyMapSourceOption>>(
      value: value,
      onRetry: () => ref.invalidate(moneyMapSourcesProvider(widget.section)),
      isEmpty: (List<MoneyMapSourceOption> l) => l.isEmpty,
      empty: MessageStateView(
        icon: Icons.inbox_outlined,
        title: l10n.mmSourcesEmpty,
      ),
      data: (List<MoneyMapSourceOption> options) => ListView(
        shrinkWrap: true,
        children: <Widget>[
          ContentFrame(child: SectionHeading(l10n.mmPullFromMontra)),
          ContentFrame(child: Text(l10n.mmPullHint)),
          for (final MoneyMapSourceOption o in options)
            o.entryId != null
                ? MoneyMapLiveTile(
                    record: o.record,
                    trailing: Text(l10n.mmAlreadyIncluded),
                  )
                : CheckboxListTile(
                    key: Key('moneyMap.source.${o.record.id}'),
                    value: _chosen.contains(o.record.id),
                    title: Text(o.record.name),
                    subtitle: Text(
                      moneyMapLiveLine(
                        l10n,
                        o.record,
                        locale: moneyMapLocale(context),
                      ),
                    ),
                    onChanged: _busy
                        ? null
                        : (bool? v) => setState(() {
                            if (v ?? false) {
                              _chosen.add(o.record.id);
                            } else {
                              _chosen.remove(o.record.id);
                            }
                          }),
                  ),
          if (_error != null)
            ContentFrame(
              child: NoticeBanner(
                key: const Key('moneyMap.source.error'),
                message: _error!,
                tone: NoticeTone.error,
              ),
            ),
          ContentFrame(
            child: FilledButton(
              key: const Key('moneyMap.source.include'),
              onPressed: _busy || _chosen.isEmpty
                  ? null
                  : () => _include(options),
              child: Text(l10n.mmIncludeCount(_chosen.length)),
            ),
          ),
        ],
      ),
    );
  }
}
