import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/hero_surface.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/weekly_review/application/weekly_review_providers.dart';
import 'package:montra_mobile/features/weekly_review/data/weekly_review_api.dart';
import 'package:montra_mobile/features/weekly_review/domain/weekly_review_display.dart';
import 'package:montra_mobile/features/weekly_review/presentation/weekly_review_widgets.dart';

/// Weekly Review (WAVE4 §6): this week's tasks computed live from the
/// person's own records, each opening the screen and filter its count comes
/// from; the week in numbers; finishing with an optional private note; the
/// streak of weeks finished in a row; and the optional weekly reminder.
/// Counts and links only, no praise or blame.
class WeeklyReviewScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const WeeklyReviewScreen({super.key});

  @override
  ConsumerState<WeeklyReviewScreen> createState() => _WeeklyReviewScreenState();
}

class _WeeklyReviewScreenState extends ConsumerState<WeeklyReviewScreen> {
  bool _busy = false;

  Future<void> _refresh() async {
    ref.invalidate(weeklyReviewProvider);
    try {
      await ref.read(weeklyReviewProvider.future);
    } on Object {
      // Shown by the screen state.
    }
  }

  Future<void> _skip(
    WeeklyReview review,
    WeeklyReviewTask task,
    bool skip,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final ScaffoldMessengerState messenger = ScaffoldMessenger.of(context);
    setState(() => _busy = true);
    try {
      await ref
          .read(weeklyReviewApiProvider)
          .setSkip(task.code.json, weekStart: review.week.start, skip: skip);
      ref.read(weeklyReviewRevisionProvider.notifier).bump();
    } on Object catch (error) {
      if (isStaleReviewError(error)) {
        ref.read(weeklyReviewRevisionProvider.notifier).bump();
      }
      messenger.showSnackBar(
        SnackBar(content: Text(weeklyReviewErrorText(l10n, error))),
      );
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<WeeklyReview> review = ref.watch(weeklyReviewProvider);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.wrTitle),
        actions: <Widget>[
          IconButton(
            tooltip: l10n.wrHistoryTitle,
            icon: const Icon(Icons.history),
            onPressed: () => context.push(AppRoutes.weeklyReviewHistory),
          ),
        ],
      ),
      body: AsyncValueView<WeeklyReview>(
        value: review,
        onRetry: _refresh,
        loadingLabel: l10n.wrLoading,
        data: (WeeklyReview r) {
          final List<WeeklyReviewTask> tasks = <WeeklyReviewTask>[
            for (final WeeklyReviewTask t in r.tasks)
              if (t.code != WeeklyReviewTaskCode.unrecognized) t,
          ];
          return RefreshIndicator(
            onRefresh: _refresh,
            child: ListView(
              physics: const AlwaysScrollableScrollPhysics(),
              padding: const EdgeInsets.only(bottom: Insets.xl),
              children: <Widget>[
                Padding(
                  padding: const EdgeInsets.all(Insets.md),
                  child: Text(l10n.wrIntro),
                ),
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                  child: ReviewHero(review: r),
                ),
                const SizedBox(height: Insets.md),
                SectionCard(
                  title: l10n.wrTasksTitle,
                  children: <Widget>[
                    if (tasks.isEmpty)
                      MessageStateView(
                        icon: Icons.check_circle_outline,
                        title: l10n.wrTasksEmptyTitle,
                        body: l10n.wrTasksEmptyBody,
                      )
                    else ...<Widget>[
                      Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: Insets.md,
                        ),
                        child: Text(
                          l10n.wrTasksSummary(
                            r.openTasks,
                            r.doneTasks,
                            r.skippedTasks,
                          ),
                        ),
                      ),
                      for (final WeeklyReviewTask t in tasks)
                        ReviewTaskTile(
                          key: ValueKey<String>('review-task-${t.code.json}'),
                          task: t,
                          busy: _busy,
                          onSkip: () => _skip(r, t, true),
                          onUnskip: () => _skip(r, t, false),
                        ),
                    ],
                  ],
                ),
                WeekNumbersSection(numbers: r.numbers),
                _FinishSection(review: r),
                const _ReminderSection(),
              ],
            ),
          );
        },
      ),
    );
  }
}

/// The one headline: the week and the weeks finished in a row.
class ReviewHero extends StatelessWidget {
  /// Creates the headline.
  const ReviewHero({required this.review, super.key});

  /// This week's review.
  final WeeklyReview review;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final ThemeData theme = Theme.of(context);
    final WeeklyReviewStreak streak = review.streak;
    final bool finished = review.status == WeeklyReviewStatus.finished;
    return HeroSurface(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            l10n.wrWeekOf(
              LocalDates.displayRange(
                review.week.start,
                review.week.end,
                locale: locale,
              ),
            ),
            style: theme.textTheme.labelLarge,
          ),
          const SizedBox(height: Insets.xs),
          Semantics(
            header: true,
            child: Text(
              l10n.wrStreakWeeks(streak.weeks),
              key: const ValueKey<String>('review-streak'),
              style: theme.textTheme.headlineMedium,
            ),
          ),
          const SizedBox(height: Insets.xs),
          Text(
            streak.weeks == 0
                ? l10n.wrStreakNone
                : streak.finishedThisWeek
                ? l10n.wrStreakIncludesThisWeek
                : l10n.wrStreakUntilLastWeek,
          ),
          if (streak.longest > streak.weeks)
            Text(l10n.wrStreakLongest(streak.longest)),
          const SizedBox(height: Insets.sm),
          StatusLabel(
            text: finished
                ? l10n.wrFinishedBadge
                : l10n.wrOpenTasks(review.openTasks),
            tone: finished ? StatusTone.positive : StatusTone.neutral,
            icon: finished
                ? Icons.check_circle_outline
                : Icons.radio_button_unchecked,
          ),
        ],
      ),
    );
  }
}

class _FinishSection extends ConsumerStatefulWidget {
  const _FinishSection({required this.review});

  final WeeklyReview review;

  @override
  ConsumerState<_FinishSection> createState() => _FinishSectionState();
}

class _FinishSectionState extends ConsumerState<_FinishSection> {
  final TextEditingController _note = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  bool _busy = false;
  String? _noteError;

  @override
  void dispose() {
    _note.dispose();
    super.dispose();
  }

  Future<void> _finish() async {
    final AppLocalizations l10n = context.l10n;
    final ScaffoldMessengerState messenger = ScaffoldMessenger.of(context);
    final String note = _note.text.trim();
    final WeeklyReviewFinishInput input = WeeklyReviewFinishInput(
      weekStart: widget.review.week.start,
      note: note.isEmpty ? null : note,
    );
    setState(() {
      _busy = true;
      _noteError = null;
    });
    try {
      await ref
          .read(weeklyReviewApiProvider)
          .finish(input, key: _submission.keyFor(input.toJson()));
      _submission.reset();
      _note.clear();
      ref.read(weeklyReviewRevisionProvider.notifier).bump();
      messenger.showSnackBar(SnackBar(content: Text(l10n.wrFinished)));
    } on Object catch (error) {
      final String? field = reviewNoteError(l10n, error);
      if (field != null) {
        setState(() => _noteError = field);
      } else {
        if (isStaleReviewError(error)) {
          _submission.reset();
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
    final WeeklyReviewRecord? done = widget.review.finishedReview;
    if (widget.review.status == WeeklyReviewStatus.finished && done != null) {
      return SectionCard(
        title: l10n.wrFinishTitle,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: StatusLabel(
              text: l10n.wrFinishDoneTitle,
              tone: StatusTone.positive,
              icon: Icons.check_circle_outline,
            ),
          ),
          Align(
            alignment: AlignmentDirectional.centerStart,
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
              child: TextButton(
                onPressed: () =>
                    context.push(AppRoutes.weeklyReviewRecord(done.id)),
                child: Text(l10n.wrFinishView),
              ),
            ),
          ),
        ],
      );
    }
    return SectionCard(
      title: l10n.wrFinishTitle,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Text(l10n.wrFinishBody),
              const SizedBox(height: Insets.sm),
              ReviewNoteField(
                controller: _note,
                errorText: _noteError,
                enabled: !_busy,
              ),
              const SizedBox(height: Insets.sm),
              FilledButton(
                onPressed: _busy ? null : _finish,
                child: Text(l10n.wrFinishAction),
              ),
              if (widget.review.openTasks > 0) ...<Widget>[
                const SizedBox(height: Insets.xs),
                Text(l10n.wrFinishOpenNote(widget.review.openTasks)),
              ],
            ],
          ),
        ),
      ],
    );
  }
}

class _ReminderSection extends ConsumerWidget {
  const _ReminderSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<WeeklyReviewSettings> settings = ref.watch(
      weeklyReviewSettingsProvider,
    );
    final WeeklyReviewSettings? data = settings.value;
    return SectionCard(
      title: l10n.wrReminderTitle,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(l10n.wrReminderBody),
        ),
        if (data != null)
          ReminderForm(settings: data)
        else if (settings.hasError && !settings.isLoading)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(weeklyReviewErrorText(l10n, settings.error!)),
                TextButton(
                  onPressed: () => ref.invalidate(weeklyReviewSettingsProvider),
                  child: Text(l10n.actionRetry),
                ),
              ],
            ),
          )
        else
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Semantics(
              label: l10n.loadingLabel,
              child: const LinearProgressIndicator(),
            ),
          ),
      ],
    );
  }
}

/// The reminder: on or off (off by default), a weekday and a quarter-hour
/// local time.
class ReminderForm extends ConsumerStatefulWidget {
  /// Creates the form from the saved [settings].
  const ReminderForm({required this.settings, super.key});

  /// The saved settings.
  final WeeklyReviewSettings settings;

  @override
  ConsumerState<ReminderForm> createState() => _ReminderFormState();
}

class _ReminderFormState extends ConsumerState<ReminderForm> {
  late bool _enabled = widget.settings.reminderEnabled;
  late String _weekday = widget.settings.reminderWeekday.json;
  late String _time = widget.settings.reminderTime;
  bool _busy = false;

  bool get _changed =>
      _enabled != widget.settings.reminderEnabled ||
      _weekday != widget.settings.reminderWeekday.json ||
      _time != widget.settings.reminderTime;

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final ScaffoldMessengerState messenger = ScaffoldMessenger.of(context);
    setState(() => _busy = true);
    try {
      await ref
          .read(weeklyReviewApiProvider)
          .saveSettings(
            WeeklyReviewSettingsInput(
              reminderEnabled: _enabled,
              reminderWeekday:
                  WeeklyReviewSettingsInputReminderWeekday.fromJson(_weekday),
              reminderTime: _time,
              version: widget.settings.version,
            ),
          );
      ref.invalidate(weeklyReviewSettingsProvider);
      messenger.showSnackBar(SnackBar(content: Text(l10n.wrReminderSaved)));
    } on Object catch (error) {
      if (isStaleReviewError(error)) {
        ref.invalidate(weeklyReviewSettingsProvider);
      }
      messenger.showSnackBar(
        SnackBar(content: Text(weeklyReviewErrorText(l10n, error))),
      );
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: Insets.md),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(l10n.wrReminderEnable),
            subtitle: Text(l10n.wrReminderEnableHelp),
            value: _enabled,
            onChanged: _busy ? null : (bool v) => setState(() => _enabled = v),
          ),
          DropdownButtonFormField<String>(
            initialValue: _weekday,
            isExpanded: true,
            decoration: InputDecoration(labelText: l10n.wrReminderDay),
            items: <DropdownMenuItem<String>>[
              for (final String d in reviewWeekdays)
                DropdownMenuItem<String>(
                  value: d,
                  child: Text(reviewWeekdayLabel(l10n, d)),
                ),
            ],
            onChanged: !_enabled || _busy
                ? null
                : (String? v) => setState(() => _weekday = v ?? _weekday),
          ),
          const SizedBox(height: Insets.sm),
          DropdownButtonFormField<String>(
            initialValue: _time,
            isExpanded: true,
            decoration: InputDecoration(
              labelText: l10n.wrReminderTime,
              helperText: l10n.wrReminderTimeHelp(widget.settings.timezone),
              helperMaxLines: 3,
            ),
            items: <DropdownMenuItem<String>>[
              for (final String time in reviewReminderTimes)
                DropdownMenuItem<String>(value: time, child: Text(time)),
            ],
            onChanged: !_enabled || _busy
                ? null
                : (String? v) => setState(() => _time = v ?? _time),
          ),
          const SizedBox(height: Insets.sm),
          Align(
            alignment: AlignmentDirectional.centerStart,
            child: OutlinedButton(
              onPressed: _changed && !_busy ? _save : null,
              child: Text(l10n.wrReminderSave),
            ),
          ),
        ],
      ),
    );
  }
}
