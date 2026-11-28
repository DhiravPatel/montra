import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/relative_time.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/money_map/application/money_map_providers.dart';
import 'package:montra_mobile/features/money_map/domain/money_map_display.dart';
import 'package:montra_mobile/features/settings/presentation/reauth_sheet.dart';

/// The legal disclaimer shown on every Money Map screen (spec §8.2).
class MoneyMapDisclaimer extends StatelessWidget {
  /// Creates the notice.
  const MoneyMapDisclaimer({super.key});

  @override
  Widget build(BuildContext context) =>
      NoticeBanner(message: context.l10n.mmDisclaimer, tone: NoticeTone.info);
}

/// "Never enter passwords or full numbers", shown under free-text fields.
class MoneyMapSecretHint extends StatelessWidget {
  /// Creates the hint.
  const MoneyMapSecretHint({super.key});

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(vertical: Insets.sm),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        const ExcludeSemantics(child: Icon(Icons.lock_outline, size: 18)),
        const SizedBox(width: Insets.sm),
        Expanded(child: Text(context.l10n.mmSecretHint)),
      ],
    ),
  );
}

/// The last-4 field's formatter: it holds at most 4 characters, and a
/// longer value (a pasted full account, card or policy number) keeps its
/// last 4 letters or digits, never the first 4 ([moneyMapLast4Of]);
/// [onCut] is told when that happened.
class MoneyMapLast4Formatter extends TextInputFormatter {
  /// Creates the formatter.
  const MoneyMapLast4Formatter({this.onCut});

  /// Called when a longer value was cut to its last 4 characters.
  final VoidCallback? onCut;

  @override
  TextEditingValue formatEditUpdate(
    TextEditingValue oldValue,
    TextEditingValue newValue,
  ) {
    final String kept = moneyMapLast4Of(newValue.text);
    if (kept == newValue.text) {
      return newValue;
    }
    onCut?.call();
    return TextEditingValue(
      text: kept,
      selection: TextSelection.collapsed(offset: kept.length),
    );
  }
}

/// Leaves a form after a save: back to where it was opened from, or to
/// the map when it was opened from a link with nothing underneath.
void moneyMapLeave(BuildContext context) {
  if (context.canPop()) {
    context.pop();
  } else {
    context.go(AppRoutes.moneyMap);
  }
}

/// The locale amounts and dates are formatted for.
String moneyMapLocale(BuildContext context) =>
    Localizations.localeOf(context).toString();

/// Formats an instant as a short local date.
String moneyMapDate(BuildContext context, DateTime when) => formatShortDate(
  when.toLocal(),
  locale: Localizations.localeOf(context).toString(),
);

/// Formats a `YYYY-MM-DD` date as a short local date (as given when it
/// cannot be read).
String moneyMapDay(BuildContext context, String day) {
  final DateTime? d = DateTime.tryParse(day);
  return d == null ? day : moneyMapDate(context, d);
}

/// Runs [action] (retrying once after re-authentication when the server
/// asks for it), then shows [success]. Errors are shown as a snack bar; a
/// stale edit (`VERSION_CONFLICT`, whose record the providers reload) says
/// it changed somewhere else and was reloaded. Returns true when the
/// action succeeded.
Future<bool> runMoneyMapAction(
  BuildContext context,
  Future<Object?> Function() action, {
  String? success,
  bool reauth = false,
}) async {
  final AppLocalizations l10n = context.l10n;
  try {
    if (reauth) {
      final Object? done = await runWithReauth<Object?>(
        context,
        () async => await action() ?? true,
      );
      if (done == null) {
        return false;
      }
    } else {
      await action();
    }
    if (success != null && context.mounted) {
      showSnack(context, success);
    }
    return true;
  } on Object catch (error) {
    if (context.mounted) {
      showSnack(context, moneyMapErrorText(l10n, error));
    }
    return false;
  }
}

/// A live Montra record (pulled, or included automatically).
class MoneyMapLiveTile extends StatelessWidget {
  /// Creates the tile.
  const MoneyMapLiveTile({required this.record, this.trailing, super.key});

  /// The record.
  final MoneyMapLive record;

  /// Optional trailing widget.
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return ListTile(
      leading: const ExcludeSemantics(
        child: CircleAvatar(child: Icon(Icons.sync_alt, size: 20)),
      ),
      title: Text(record.name.isEmpty ? l10n.mmNotAvailable : record.name),
      subtitle: Text(
        moneyMapLiveLine(l10n, record, locale: moneyMapLocale(context)),
      ),
      trailing: trailing,
    );
  }
}

/// One item of a section: the record as pulled (if any) plus the person's
/// fields. Shared by the section editor, the preview and the copies.
class MoneyMapItemCard extends StatelessWidget {
  /// Creates the card.
  const MoneyMapItemCard({
    required this.fields,
    this.record,
    this.onTap,
    super.key,
  });

  /// What the person typed.
  final MoneyMapFields fields;

  /// The live record, for pulled items.
  final MoneyMapLive? record;

  /// Opens the item.
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final MoneyMapLive? r = record;
    final String title = r == null
        ? moneyMapEntryTitle(l10n, fields)
        : (r.name.isEmpty ? l10n.mmNotAvailable : r.name);
    final String locale = moneyMapLocale(context);
    final String facts = moneyMapFieldsLine(l10n, fields, locale: locale);
    final List<String> lines = <String>[
      if (r != null) moneyMapLiveLine(l10n, r, locale: locale),
      if (facts.isNotEmpty) facts,
      if ((fields.note ?? '').isNotEmpty) fields.note!,
    ];
    return Card(
      margin: const EdgeInsets.symmetric(vertical: Insets.xs),
      child: ListTile(
        onTap: onTap,
        leading: ExcludeSemantics(
          child: Icon(r == null ? Icons.edit_note : Icons.sync_alt),
        ),
        title: Text(title),
        subtitle: lines.isEmpty ? null : Text(lines.join('\n')),
        trailing: onTap == null ? null : const Icon(Icons.chevron_right),
      ),
    );
  }
}

/// A read-only copy: "Snapshot as of {date}" (or the preview notice), then
/// each permitted section with its items or the letter.
class MoneyMapDocumentView extends StatelessWidget {
  /// Creates the view.
  const MoneyMapDocumentView({
    required this.document,
    this.explainMasked = false,
    this.notice,
    super.key,
  });

  /// The copy.
  final MoneyMapDocument document;

  /// A line under the owner's name (the contact's copy: that views and
  /// downloads are logged and the PDF is watermarked).
  final String? notice;

  /// Says what was masked (the owner's preview only): a notice when the
  /// copy masks text that looked like a full number, a password or an ID,
  /// and a line under each section that masks some.
  final bool explainMasked;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final MoneyMapDocument d = document;
    return ListView(
      padding: const EdgeInsets.only(bottom: Insets.xl),
      children: <Widget>[
        ContentFrame(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Semantics(
                header: true,
                child: Text(
                  d.kind == MoneyMapDocumentKind.preview
                      ? l10n.mmPreviewAsOf(moneyMapDate(context, d.snapshotAt))
                      : l10n.mmSnapshotAsOf(
                          moneyMapDate(context, d.snapshotAt),
                        ),
                  style: Theme.of(context).textTheme.titleMedium,
                ),
              ),
              const SizedBox(height: Insets.sm),
              Text(l10n.mmDocumentOwner(d.ownerName)),
              if (notice != null) ...<Widget>[
                const SizedBox(height: Insets.sm),
                Text(notice!, key: const Key('moneyMap.document.notice')),
              ],
              const SizedBox(height: Insets.sm),
              const MoneyMapDisclaimer(),
              if (explainMasked && d.masked) ...<Widget>[
                const SizedBox(height: Insets.sm),
                NoticeBanner(
                  key: const Key('moneyMap.preview.masked'),
                  tone: NoticeTone.warning,
                  title: l10n.mmMaskedTitle,
                  message: l10n.mmMaskedNotice,
                ),
              ],
            ],
          ),
        ),
        if (d.sections.isEmpty) ContentFrame(child: Text(l10n.mmDocumentEmpty)),
        for (final MoneyMapDocSection s in d.sections)
          ContentFrame(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                SectionHeading(moneyMapSectionTitle(l10n, s.key.json)),
                if (explainMasked && s.masked)
                  _MaskedLine(
                    key: Key('moneyMap.preview.masked.${s.key.json}'),
                  ),
                if (s.key == MoneyMapDocSectionKey.letter)
                  Text(s.letter ?? l10n.mmSectionNothing)
                else if (s.items.isEmpty)
                  Text(
                    l10n.mmSectionNothing,
                    style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  )
                else
                  for (final MoneyMapDocItem it in s.items)
                    MoneyMapItemCard(fields: it.fields, record: it.record),
              ],
            ),
          ),
      ],
    );
  }
}

/// "Some text in this section is masked." under a section of the preview.
class _MaskedLine extends StatelessWidget {
  const _MaskedLine({super.key});

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: Insets.xs),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        const ExcludeSemantics(
          child: Icon(Icons.visibility_off_outlined, size: 18),
        ),
        const SizedBox(width: Insets.sm),
        Expanded(child: Text(context.l10n.mmSectionMasked)),
      ],
    ),
  );
}

/// The explainer before a map exists (what it is, what is never stored and
/// how release works, with the disclaimer) and Start. Shown on the home
/// before Start, and on any owner screen the server answers
/// `money_map_not_started` for; starting reloads that screen.
class MoneyMapStartExplainer extends ConsumerWidget {
  /// Creates the explainer.
  const MoneyMapStartExplainer({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    // Keeps the home (which Start updates) alive on screens that do not
    // show it.
    ref.watch(moneyMapHomeProvider);
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      children: <Widget>[
        ContentFrame(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              SectionHeading(l10n.mmExplainerTitle, large: true),
              Text(l10n.mmExplainerWhat),
              const SizedBox(height: Insets.md),
              SectionHeading(l10n.mmExplainerNeverTitle),
              Text(l10n.mmExplainerNever),
              const SizedBox(height: Insets.md),
              SectionHeading(l10n.mmExplainerReleaseTitle),
              Text(l10n.mmExplainerRelease),
              const SizedBox(height: Insets.md),
              const MoneyMapDisclaimer(),
              const SizedBox(height: Insets.lg),
              SubmitButton(
                key: const Key('moneyMap.start'),
                label: l10n.mmStart,
                icon: Icons.map_outlined,
                onPressed: () => runMoneyMapAction(
                  context,
                  () => ref.read(moneyMapHomeProvider.notifier).start(),
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

/// "Not found": the record was removed, or it is not the user's (the
/// server answers 404 for anything a person may not see, never 403). Offers
/// the way back to the owner's map ([owner]) or to "People who trust you".
class MoneyMapNotFoundView extends StatelessWidget {
  /// Creates the view.
  const MoneyMapNotFoundView({
    this.owner = true,
    this.title,
    this.body,
    super.key,
  });

  /// Whether the way back is the owner's map.
  final bool owner;

  /// Headline (defaults to "Not found").
  final String? title;

  /// Explanation (defaults to "removed, or you don't have access").
  final String? body;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return ListView(
      key: const Key('moneyMap.notFound'),
      children: <Widget>[
        MessageStateView(
          icon: Icons.lock_outline,
          title: title ?? l10n.mmNotFoundTitle,
          body: body ?? l10n.mmNotFoundBody,
          action: OutlinedButton(
            key: const Key('moneyMap.notFound.back'),
            onPressed: () => context.go(
              owner ? AppRoutes.moneyMap : AppRoutes.moneyMapTrusted,
            ),
            child: Text(owner ? l10n.mmBackToMap : l10n.mmTrustedTitle),
          ),
        ),
        const ContentFrame(child: MoneyMapDisclaimer()),
      ],
    );
  }
}

/// A Money Map read in its states, as [AsyncValueView] (loading, error with
/// retry, empty, data), plus: a 404 shows [MoneyMapNotFoundView], and on
/// owner screens ([owner]) `422 money_map_not_started` shows the start
/// explainer.
class MoneyMapAsyncView<T> extends StatelessWidget {
  /// Creates the view.
  const MoneyMapAsyncView({
    required this.value,
    required this.data,
    required this.onRetry,
    this.isEmpty,
    this.empty,
    this.owner = true,
    this.notFoundTitle,
    this.notFoundBody,
    super.key,
  });

  /// The value to render.
  final AsyncValue<T> value;

  /// Builds the data state.
  final Widget Function(T data) data;

  /// Retries after an error.
  final VoidCallback onRetry;

  /// Whether [data] counts as empty.
  final bool Function(T data)? isEmpty;

  /// The empty state.
  final Widget? empty;

  /// An owner screen (the way back is the map; not started shows Start).
  final bool owner;

  /// Headline of the not-found state.
  final String? notFoundTitle;

  /// Explanation of the not-found state.
  final String? notFoundBody;

  @override
  Widget build(BuildContext context) {
    final AsyncValue<T> v = value;
    if (v is AsyncError<T> && !v.isLoading) {
      if (isMoneyMapNotFound(v.error)) {
        return MoneyMapNotFoundView(
          owner: owner,
          title: notFoundTitle,
          body: notFoundBody,
        );
      }
      if (owner && isMoneyMapNotStarted(v.error)) {
        return const MoneyMapStartExplainer();
      }
    }
    return AsyncValueView<T>(
      value: v,
      data: data,
      onRetry: onRetry,
      isEmpty: isEmpty,
      empty: empty,
    );
  }
}
