import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/relative_time.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/think_twice/application/think_twice_providers.dart';
import 'package:montra_mobile/features/think_twice/domain/think_twice_display.dart';
import 'package:montra_mobile/features/think_twice/presentation/think_twice_widgets.dart';

/// Opinions friends asked the user for (newest first). Each shows only
/// what the friend shared: the name, price, link and, when shared, why.
class BuddyInboxScreen extends ConsumerWidget {
  /// Creates the screen.
  const BuddyInboxScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<WishlistBuddyRequest>> requests = ref.watch(
      buddyRequestsProvider,
    );
    Future<void> refresh() async {
      ref.invalidate(buddyRequestsProvider);
      try {
        await ref.read(buddyRequestsProvider.future);
      } on Object {
        // Shown by the list state.
      }
    }

    return Scaffold(
      appBar: AppBar(title: Text(l10n.ttBuddyInboxTitle)),
      body: AsyncValueView<List<WishlistBuddyRequest>>(
        value: requests,
        onRetry: refresh,
        data: (List<WishlistBuddyRequest> list) => RefreshIndicator(
          onRefresh: refresh,
          child: list.isEmpty
              ? ListView(
                  physics: const AlwaysScrollableScrollPhysics(),
                  children: <Widget>[
                    Padding(
                      padding: const EdgeInsets.only(top: Insets.lg),
                      child: MessageStateView(
                        icon: Icons.forum_outlined,
                        title: l10n.ttBuddyInboxEmptyTitle,
                        body: l10n.ttBuddyInboxEmptyBody,
                      ),
                    ),
                  ],
                )
              : ListView.builder(
                  physics: const AlwaysScrollableScrollPhysics(),
                  padding: const EdgeInsets.symmetric(vertical: Insets.sm),
                  itemCount: list.length,
                  itemBuilder: (BuildContext context, int i) {
                    final WishlistBuddyRequest r = list[i];
                    final WishlistBuddyRequestAnswer? answer = r.answer;
                    final String? decision = buddyRequestDecisionLabel(
                      l10n,
                      r.decision,
                    );
                    return ListTile(
                      onTap: () =>
                          context.push(AppRoutes.thinkTwiceBuddyRequest(r.id)),
                      leading: const ExcludeSemantics(
                        child: Icon(Icons.help_outline),
                      ),
                      title: Text(
                        l10n.ttBuddyAskedBy(
                          ownerPartyName(
                            l10n,
                            r.ownerPartyKind,
                            r.ownerDisplayName,
                          ),
                        ),
                      ),
                      subtitle: Text(
                        <String>[
                          r.item.name,
                          if (decision != null)
                            l10n.ttBuddyTheirDecision(decision),
                        ].join('\n'),
                      ),
                      trailing: StatusLabel(
                        text: answer == null
                            ? l10n.ttBuddyNotAnswered
                            : buddyAnswerLabel(l10n, answer.json),
                        tone: answer == null
                            ? StatusTone.caution
                            : StatusTone.neutral,
                      ),
                    );
                  },
                ),
        ),
      ),
    );
  }
}

/// One opinion request: what the friend shared, and 👍 / 👎 with an
/// optional short comment (only the friend sees it).
class BuddyRequestScreen extends ConsumerWidget {
  /// Creates the screen.
  const BuddyRequestScreen({required this.requestId, super.key});

  /// The request.
  final String requestId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.ttBuddyRequestTitle)),
      body: ThinkTwiceValueView<WishlistBuddyRequest>(
        value: ref.watch(buddyRequestProvider(requestId)),
        onRetry: () => ref.invalidate(buddyRequestProvider(requestId)),
        notFoundTitle: l10n.ttBuddyNotFoundTitle,
        notFoundBody: l10n.ttBuddyNotFoundBody,
        data: (WishlistBuddyRequest r) => _RequestBody(request: r),
      ),
    );
  }
}

class _RequestBody extends ConsumerStatefulWidget {
  const _RequestBody({required this.request});

  final WishlistBuddyRequest request;

  @override
  ConsumerState<_RequestBody> createState() => _RequestBodyState();
}

class _RequestBodyState extends ConsumerState<_RequestBody> {
  late final TextEditingController _comment = TextEditingController(
    text: widget.request.comment ?? '',
  );
  late WishlistBuddyAnswerInputAnswer? _answer =
      switch (widget.request.answer) {
        WishlistBuddyRequestAnswer.yes => WishlistBuddyAnswerInputAnswer.yes,
        WishlistBuddyRequestAnswer.no => WishlistBuddyAnswerInputAnswer.no,
        _ => null,
      };
  String? _error;

  @override
  void dispose() {
    _comment.dispose();
    super.dispose();
  }

  Future<void> _send() async {
    final AppLocalizations l10n = context.l10n;
    final WishlistBuddyAnswerInputAnswer? answer = _answer;
    if (answer == null) {
      setState(() => _error = l10n.ttBuddyChooseAnswer);
      return;
    }
    setState(() => _error = null);
    final String comment = _comment.text.trim();
    try {
      await ref
          .read(buddyRequestProvider(widget.request.id).notifier)
          .answer(answer, comment: comment.isEmpty ? null : comment);
      if (mounted) {
        showSnack(context, l10n.ttBuddyAnswered);
      }
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        ref.invalidate(buddyRequestProvider(widget.request.id));
        showSnack(context, l10n.versionConflictReloaded);
        return;
      }
      setState(() => _error = thinkTwiceError(l10n, error));
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final WishlistBuddyRequest r = widget.request;
    final WishlistSharedItem item = r.item;
    final String owner = ownerPartyName(
      l10n,
      r.ownerPartyKind,
      r.ownerDisplayName,
    );
    final String? decision = buddyRequestDecisionLabel(l10n, r.decision);
    final String? reason = item.reason;
    final String? link = item.linkUrl;
    final String? error = _error;
    return ScrollableContent(
      children: <Widget>[
        Semantics(
          header: true,
          child: Text(
            l10n.ttBuddyAskedBy(owner),
            style: theme.textTheme.titleLarge,
          ),
        ),
        Text(
          formatRelativeTime(
            l10n,
            r.askedAt,
            now: ref.watch(thinkTwiceClockProvider)(),
            locale: locale,
          ),
          style: theme.textTheme.bodySmall,
        ),
        const SizedBox(height: Insets.md),
        SectionCard(
          children: <Widget>[
            DetailRow(label: l10n.ttNameLabelShort, value: item.name),
            DetailRow(label: l10n.ttPriceLabel, child: MoneyText(item.price)),
            if (reason != null)
              DetailRow(label: l10n.ttBuddyTheirReason, value: reason),
            if (decision != null)
              Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: Insets.md,
                  vertical: Insets.sm,
                ),
                child: Text(
                  l10n.ttBuddyTheirDecision(decision),
                  style: theme.textTheme.titleSmall,
                ),
              ),
            if (link != null)
              Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: Insets.md,
                  vertical: Insets.sm,
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(l10n.ttLinkLabel, style: theme.textTheme.labelLarge),
                    SelectableText(link),
                    TextButton.icon(
                      onPressed: () async {
                        await Clipboard.setData(ClipboardData(text: link));
                        if (context.mounted) {
                          showSnack(context, l10n.ttLinkCopied);
                        }
                      },
                      icon: const Icon(Icons.copy),
                      label: Text(l10n.ttLinkCopy),
                    ),
                  ],
                ),
              ),
          ],
        ),
        const SizedBox(height: Insets.sm),
        Text(l10n.ttBuddyPrivacy, style: theme.textTheme.bodySmall),
        const SizedBox(height: Insets.md),
        Semantics(
          header: true,
          child: Text(
            l10n.ttBuddyAnswerPrompt,
            style: theme.textTheme.titleMedium,
          ),
        ),
        const SizedBox(height: Insets.sm),
        Wrap(
          spacing: Insets.sm,
          runSpacing: Insets.xs,
          children: <Widget>[
            ChoiceChip(
              label: Text(
                l10n.ttBuddyYesLabel,
                semanticsLabel: l10n.ttBuddyYesSemantics,
              ),
              selected: _answer == WishlistBuddyAnswerInputAnswer.yes,
              onSelected: (_) =>
                  setState(() => _answer = WishlistBuddyAnswerInputAnswer.yes),
            ),
            ChoiceChip(
              label: Text(
                l10n.ttBuddyNoLabel,
                semanticsLabel: l10n.ttBuddyNoSemantics,
              ),
              selected: _answer == WishlistBuddyAnswerInputAnswer.no,
              onSelected: (_) =>
                  setState(() => _answer = WishlistBuddyAnswerInputAnswer.no),
            ),
          ],
        ),
        const SizedBox(height: Insets.sm),
        TextField(
          controller: _comment,
          maxLength: 280,
          minLines: 1,
          maxLines: 4,
          decoration: InputDecoration(
            labelText: l10n.optionalLabel(l10n.ttBuddyCommentLabel),
          ),
        ),
        if (error != null) ...<Widget>[
          NoticeBanner(tone: NoticeTone.error, message: error),
          const SizedBox(height: Insets.sm),
        ],
        SubmitButton(
          label: r.answer == null ? l10n.ttBuddySend : l10n.ttBuddyChangeAnswer,
          onPressed: _send,
        ),
      ],
    );
  }
}
