import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/settings/app_preferences.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/year_in_review/application/year_in_review_providers.dart';
import 'package:montra_mobile/features/year_in_review/domain/year_in_review_codes.dart';
import 'package:montra_mobile/features/year_in_review/domain/year_in_review_display.dart';
import 'package:montra_mobile/features/year_in_review/presentation/year_review_sections.dart';
import 'package:montra_mobile/features/year_in_review/presentation/year_review_share_card.dart';

/// One period's recap (`/year-in-review/:period`): a story (one screen per
/// visible section between an intro and an outro, moved by swiping, the
/// Previous and Next buttons or the arrow keys) and a one-page summary,
/// always reachable from the story. With reduced motion (the device's or
/// the app's setting) only the summary is shown. Sections the server does
/// not list are never drawn. A period that has not opened yet says when it
/// opens.
class YearReviewRecapScreen extends ConsumerStatefulWidget {
  /// Creates the screen for the period key [period].
  const YearReviewRecapScreen({required this.period, super.key});

  /// `2025`, `FY2025` or `2025-10`.
  final String period;

  @override
  ConsumerState<YearReviewRecapScreen> createState() =>
      _YearReviewRecapScreenState();
}

class _YearReviewRecapScreenState extends ConsumerState<YearReviewRecapScreen> {
  bool _summary = false;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final bool reducedMotion =
        MediaQuery.disableAnimationsOf(context) ||
        ref.watch(accessibilitySettingsProvider).reducedMotion;
    final AsyncValue<YearReviewRecap> recap = ref.watch(
      yearReviewRecapProvider(widget.period),
    );
    final YearReviewRecap? data = recap.value;
    final bool summary = reducedMotion || _summary;
    final YearReviewRecap? shown =
        data != null && yearReviewVisibleSections(data).isNotEmpty
        ? data
        : null;
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.yirTitle),
        actions: <Widget>[
          if (shown != null && !reducedMotion)
            TextButton(
              onPressed: () => setState(() => _summary = !_summary),
              child: Text(_summary ? l10n.yirStory : l10n.yirSummary),
            ),
          if (shown != null)
            IconButton(
              icon: const Icon(Icons.share_outlined),
              tooltip: l10n.yirShare,
              onPressed: () => showYearReviewShareSheet(context, shown),
            ),
        ],
      ),
      body: _body(context, recap, summary: summary, reduced: reducedMotion),
    );
  }

  Widget _body(
    BuildContext context,
    AsyncValue<YearReviewRecap> recap, {
    required bool summary,
    required bool reduced,
  }) {
    final AppLocalizations l10n = context.l10n;
    if (recap case AsyncError<YearReviewRecap>(:final Object error)
        when !recap.isLoading) {
      final Detail? notOpen = recapNotAvailable(error);
      if (notOpen != null) {
        return MessageStateView(
          icon: Icons.lock_clock_outlined,
          title: l10n.yirNotAvailableTitle,
          body: yearReviewDetailMessage(l10n, notOpen),
          action: OutlinedButton(
            onPressed: () => context.go(AppRoutes.yearInReview),
            child: Text(l10n.yirAllRecaps),
          ),
        );
      }
    }
    return AsyncValueView<YearReviewRecap>(
      value: recap,
      onRetry: () => ref.invalidate(yearReviewRecapProvider(widget.period)),
      loadingLabel: l10n.yirLoading,
      isEmpty: (YearReviewRecap r) => yearReviewVisibleSections(r).isEmpty,
      empty: MessageStateView(
        icon: Icons.auto_stories_outlined,
        title: l10n.yirNothingTitle,
        body: l10n.yirNothingBody,
      ),
      data: (YearReviewRecap r) => summary
          ? YearReviewSummary(recap: r, reducedMotion: reduced)
          : YearReviewStory(
              recap: r,
              onSummary: () => setState(() => _summary = true),
            ),
    );
  }
}

YearReviewLocales _locales(BuildContext context, WidgetRef ref) => (
  dates: Localizations.localeOf(context).toString(),
  numbers: numberLocaleOf(context, ref),
);

/// The intro's lines: the period, its dates and "so far" while running.
class _Intro extends StatelessWidget {
  const _Intro({required this.recap, required this.locales, this.focusNode});

  final YearReviewRecap recap;
  final YearReviewLocales locales;
  final FocusNode? focusNode;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final YearReviewPeriod p = recap.period;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        YearReviewSectionHeading(
          l10n.yirIntroTitle(yearReviewPeriodTitle(l10n, p, locales.dates)),
          large: true,
          focusNode: focusNode,
        ),
        const SizedBox(height: Insets.sm),
        Text(
          l10n.yirRange(
            LocalDates.display(p.from, locale: locales.dates),
            LocalDates.display(p.to, locale: locales.dates),
          ),
        ),
        if (!p.complete) ...<Widget>[
          const SizedBox(height: Insets.sm),
          Text(l10n.yirIntroSoFar),
        ],
        const SizedBox(height: Insets.sm),
        Text(l10n.yirIntro),
      ],
    );
  }
}

class _PreviousIntent extends Intent {
  const _PreviousIntent();
}

class _NextIntent extends Intent {
  const _NextIntent();
}

/// The story: intro, one screen per visible section, outro. Every screen
/// is plain text (its own text equivalent) under a header. Moving puts
/// focus on the new screen's heading (where a screen reader then reads)
/// and the polite live region says "Screen N of M".
class YearReviewStory extends ConsumerStatefulWidget {
  /// Creates the story.
  const YearReviewStory({
    required this.recap,
    required this.onSummary,
    super.key,
  });

  /// The recap told.
  final YearReviewRecap recap;

  /// Switches to the one-page summary.
  final VoidCallback onSummary;

  @override
  ConsumerState<YearReviewStory> createState() => _YearReviewStoryState();
}

class _YearReviewStoryState extends ConsumerState<YearReviewStory> {
  final PageController _controller = PageController();
  final Map<int, FocusNode> _headings = <int, FocusNode>{};
  int _page = 0;

  FocusNode _heading(int page) => _headings.putIfAbsent(
    page,
    () => FocusNode(debugLabel: 'Year in Review screen ${page + 1}'),
  );

  @override
  void dispose() {
    _controller.dispose();
    for (final FocusNode node in _headings.values) {
      node.dispose();
    }
    super.dispose();
  }

  void _shown(int page) {
    setState(() => _page = page);
    // After the frame that builds the new screen: its heading takes focus.
    WidgetsBinding.instance.addPostFrameCallback((Duration _) {
      if (mounted && _page == page) {
        _heading(page).requestFocus();
      }
    });
  }

  void _go(int page, int count) {
    if (page < 0 || page >= count || !_controller.hasClients) {
      return;
    }
    if (MediaQuery.disableAnimationsOf(context)) {
      _controller.jumpToPage(page);
    } else {
      _controller.animateToPage(
        page,
        duration: const Duration(milliseconds: 250),
        curve: Curves.easeOut,
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final YearReviewRecap recap = widget.recap;
    final YearReviewLocales locales = _locales(context, ref);
    final List<YearReviewRecapSectionsItem> sections =
        yearReviewVisibleSections(recap);
    final List<Widget> pages = <Widget>[
      _StoryPage(
        child: _Intro(recap: recap, locales: locales, focusNode: _heading(0)),
      ),
      for (final (int i, YearReviewRecapSectionsItem s) in sections.indexed)
        _StoryPage(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              YearReviewSectionHeading(
                yearReviewSectionTitle(l10n, s),
                large: true,
                focusNode: _heading(i + 1),
              ),
              const SizedBox(height: Insets.sm),
              ...yearReviewSectionBody(context, recap, s, locales),
            ],
          ),
        ),
      _StoryPage(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            YearReviewSectionHeading(
              l10n.yirOutroTitle,
              large: true,
              focusNode: _heading(sections.length + 1),
            ),
            const SizedBox(height: Insets.sm),
            Text(l10n.yirOutroBody),
            const SizedBox(height: Insets.md),
            FilledButton.icon(
              onPressed: () => showYearReviewShareSheet(context, recap),
              icon: const Icon(Icons.share_outlined),
              label: Text(l10n.yirShare),
            ),
            const SizedBox(height: Insets.sm),
            OutlinedButton(
              onPressed: widget.onSummary,
              child: Text(l10n.yirSeeSummary),
            ),
          ],
        ),
      ),
    ];
    final int count = pages.length;
    final int page = _page.clamp(0, count - 1);
    return Shortcuts(
      shortcuts: const <ShortcutActivator, Intent>{
        SingleActivator(LogicalKeyboardKey.arrowLeft): _PreviousIntent(),
        SingleActivator(LogicalKeyboardKey.arrowRight): _NextIntent(),
        SingleActivator(LogicalKeyboardKey.arrowUp): _PreviousIntent(),
        SingleActivator(LogicalKeyboardKey.arrowDown): _NextIntent(),
      },
      child: Actions(
        actions: <Type, Action<Intent>>{
          _PreviousIntent: CallbackAction<_PreviousIntent>(
            onInvoke: (_PreviousIntent _) => _go(page - 1, count),
          ),
          _NextIntent: CallbackAction<_NextIntent>(
            onInvoke: (_NextIntent _) => _go(page + 1, count),
          ),
        },
        child: Focus(
          autofocus: true,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Expanded(
                child: PageView(
                  controller: _controller,
                  onPageChanged: _shown,
                  children: pages,
                ),
              ),
              SafeArea(
                top: false,
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(
                    Insets.md,
                    Insets.xs,
                    Insets.md,
                    Insets.sm,
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: <Widget>[
                      Semantics(
                        liveRegion: true,
                        child: Text(
                          l10n.yirScreenOf(page + 1, count),
                          textAlign: TextAlign.center,
                        ),
                      ),
                      const SizedBox(height: Insets.xs),
                      Wrap(
                        alignment: WrapAlignment.spaceBetween,
                        spacing: Insets.sm,
                        runSpacing: Insets.xs,
                        children: <Widget>[
                          OutlinedButton.icon(
                            onPressed: page > 0
                                ? () => _go(page - 1, count)
                                : null,
                            icon: const Icon(Icons.arrow_back),
                            label: Text(l10n.yirPrevious),
                          ),
                          FilledButton.icon(
                            onPressed: page < count - 1
                                ? () => _go(page + 1, count)
                                : null,
                            icon: const Icon(Icons.arrow_forward),
                            label: Text(l10n.yirNext),
                          ),
                        ],
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _StoryPage extends StatelessWidget {
  const _StoryPage({required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) => SingleChildScrollView(
    padding: const EdgeInsets.all(Insets.lg),
    child: Center(
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: Insets.maxContentWidth),
        child: child,
      ),
    ),
  );
}

/// Every visible section on one scrollable page (the only view with
/// reduced motion).
class YearReviewSummary extends ConsumerWidget {
  /// Creates the summary.
  const YearReviewSummary({
    required this.recap,
    this.reducedMotion = false,
    super.key,
  });

  /// The recap.
  final YearReviewRecap recap;

  /// Whether it is shown because reduce motion is on (said on the page).
  final bool reducedMotion;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final YearReviewLocales locales = _locales(context, ref);
    return ListView(
      padding: const EdgeInsets.fromLTRB(
        Insets.md,
        Insets.sm,
        Insets.md,
        Insets.xl,
      ),
      children: <Widget>[
        if (reducedMotion) ...<Widget>[
          NoticeBanner(message: l10n.yirReducedMotionNote),
          const SizedBox(height: Insets.sm),
        ],
        _Intro(recap: recap, locales: locales),
        const SizedBox(height: Insets.md),
        for (final YearReviewRecapSectionsItem s in yearReviewVisibleSections(
          recap,
        ))
          Card(
            margin: const EdgeInsets.only(bottom: Insets.sm + Insets.xs),
            child: Padding(
              padding: const EdgeInsets.fromLTRB(
                Insets.md,
                Insets.md,
                Insets.xs,
                Insets.md,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: <Widget>[
                  YearReviewSectionHeading(yearReviewSectionTitle(l10n, s)),
                  ...yearReviewSectionBody(context, recap, s, locales),
                ],
              ),
            ),
          ),
        const SizedBox(height: Insets.xs),
        FilledButton.icon(
          onPressed: () => showYearReviewShareSheet(context, recap),
          icon: const Icon(Icons.share_outlined),
          label: Text(l10n.yirShare),
        ),
      ],
    );
  }
}
