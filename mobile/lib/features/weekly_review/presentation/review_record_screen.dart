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
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/weekly_review/application/weekly_review_providers.dart';
import 'package:montra_mobile/features/weekly_review/data/weekly_review_api.dart';
import 'package:montra_mobile/features/weekly_review/domain/weekly_review_display.dart';
import 'package:montra_mobile/features/weekly_review/presentation/weekly_review_widgets.dart';

/// One finished review: its snapshot (never changes), the private note
/// (the only part that can change, versioned) and that week's numbers.
class ReviewRecordScreen extends ConsumerWidget {
  /// Creates the screen for review [id].
  const ReviewRecordScreen({required this.id, super.key});

  /// The review.
  final String id;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final AsyncValue<WeeklyReviewRecord> record = ref.watch(
      weeklyReviewRecordProvider(id),
    );
    final WeeklyReviewRecord? data = record.value;
    final Object? error = record.hasError && !record.isLoading
        ? record.error
        : null;
    if (error is ApiException && error.code == ErrorObjectCode.notFound) {
      return Scaffold(
        appBar: AppBar(title: Text(l10n.wrRecordTitle)),
        body: MessageStateView(
          icon: Icons.history,
          title: l10n.wrRecordNotFound,
          body: l10n.wrRecordNotFoundBody,
          action: TextButton(
            onPressed: () => context.go(AppRoutes.weeklyReviewHistory),
            child: Text(l10n.wrRecordBack),
          ),
        ),
      );
    }
    return Scaffold(
      appBar: AppBar(
        title: Text(
          data == null
              ? l10n.wrRecordTitle
              : l10n.wrWeekOf(
                  LocalDates.displayRange(
                    data.week.start,
                    data.week.end,
                    locale: locale,
                  ),
                ),
        ),
      ),
      body: AsyncValueView<WeeklyReviewRecord>(
        value: record,
        onRetry: () => ref.invalidate(weeklyReviewRecordProvider(id)),
        data: (WeeklyReviewRecord r) => ListView(
          padding: const EdgeInsets.only(bottom: Insets.xl),
          children: <Widget>[
            SectionCard(
              title: l10n.wrRecordSnapshot,
              children: <Widget>[
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                  child: Text(
                    l10n.wrHistoryFinishedOn(
                      LocalDates.displayDay(
                        r.finishedAt.toLocal(),
                        locale: locale,
                      ),
                    ),
                  ),
                ),
                if (r.countsForWeek.start != r.week.start)
                  Padding(
                    padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                    child: Text(
                      l10n.wrRecordCountsFor(
                        LocalDates.displayRange(
                          r.countsForWeek.start,
                          r.countsForWeek.end,
                          locale: locale,
                        ),
                      ),
                    ),
                  ),
                if (r.tasks.isEmpty)
                  Padding(
                    padding: const EdgeInsets.all(Insets.md),
                    child: Text(l10n.wrRecordNoTasks),
                  ),
                for (final WeeklyReviewSnapshotTask t in r.tasks)
                  if (WeeklyReviewTaskCode.fromJson(t.code) !=
                      WeeklyReviewTaskCode.unrecognized)
                    _SnapshotRow(task: t),
              ],
            ),
            _NoteSection(record: r),
            if (r.numbers != null) WeekNumbersSection(numbers: r.numbers!),
          ],
        ),
      ),
    );
  }
}

class _SnapshotRow extends StatelessWidget {
  const _SnapshotRow({required this.task});

  final WeeklyReviewSnapshotTask task;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final WeeklyReviewTaskCode code = WeeklyReviewTaskCode.fromJson(task.code);
    final ({String text, StatusTone tone, IconData icon}) look =
        reviewStatusLook(l10n, task.status.json);
    final String title = reviewTaskTitle(l10n, code);
    return MergeSemantics(
      child: ListTile(
        leading: Icon(reviewTaskIcon(code)),
        title: Text(title),
        subtitle: Wrap(
          spacing: Insets.sm,
          children: <Widget>[
            Text(l10n.wrRecordCount(task.count)),
            StatusLabel(text: look.text, tone: look.tone, icon: look.icon),
          ],
        ),
      ),
    );
  }
}

class _NoteSection extends ConsumerStatefulWidget {
  const _NoteSection({required this.record});

  final WeeklyReviewRecord record;

  @override
  ConsumerState<_NoteSection> createState() => _NoteSectionState();
}

class _NoteSectionState extends ConsumerState<_NoteSection> {
  late final TextEditingController _note = TextEditingController(
    text: widget.record.note ?? '',
  )..addListener(() => setState(() {}));
  bool _busy = false;
  String? _noteError;

  @override
  void dispose() {
    _note.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final ScaffoldMessengerState messenger = ScaffoldMessenger.of(context);
    setState(() {
      _busy = true;
      _noteError = null;
    });
    try {
      await ref
          .read(weeklyReviewApiProvider)
          .updateNote(
            widget.record.id,
            note: _note.text.trim(),
            version: widget.record.version,
          );
      ref.read(weeklyReviewRevisionProvider.notifier).bump();
      messenger.showSnackBar(SnackBar(content: Text(l10n.wrNoteSaved)));
    } on Object catch (error) {
      final String? field = reviewNoteError(l10n, error);
      if (field != null) {
        setState(() => _noteError = field);
      } else {
        if (isStaleReviewError(error)) {
          ref.read(weeklyReviewRevisionProvider.notifier).bump();
        }
        messenger.showSnackBar(
          SnackBar(content: Text(weeklyReviewErrorText(l10n, error))),
        );
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final bool changed = _note.text.trim() != (widget.record.note ?? '');
    return SectionCard(
      title: l10n.wrNoteTitle,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Text(l10n.wrNotePrivate),
              const SizedBox(height: Insets.sm),
              ReviewNoteField(
                controller: _note,
                errorText: _noteError,
                enabled: !_busy,
              ),
              Align(
                alignment: AlignmentDirectional.centerStart,
                child: OutlinedButton(
                  onPressed: changed && !_busy ? _save : null,
                  child: Text(l10n.wrNoteSave),
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
