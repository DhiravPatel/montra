import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/transactions/application/transfer_conversion_providers.dart';
import 'package:montra_mobile/features/transactions/domain/transfer_conversion_display.dart';

/// [describeError] with the convert-to-transfer codes localized
/// (ineligibility reasons, currency and amount mismatches, undo states).
String transferConversionError(AppLocalizations l10n, Object error) {
  if (error is ApiException) {
    for (final Detail d in error.details) {
      if (transferConversionDetailMessage(l10n, d) case final String text) {
        return text;
      }
    }
  }
  return describeError(l10n, error);
}

/// Asks before converting [s]: bookkeeping only, nothing moves, balances
/// stay the same and it can be undone.
Future<bool> confirmTransferConversion(
  BuildContext context,
  WidgetRef ref,
  TransferPairSuggestion s,
) {
  final AppLocalizations l10n = context.l10n;
  return showConfirmDialog(
    context,
    title: l10n.transferConvertConfirmTitle,
    body: l10n.transferConvertConfirmBody(
      formatMoney(context, ref, s.amount),
      s.from.accountName,
      s.to.accountName,
    ),
    confirmLabel: l10n.transferConvertConfirm,
  );
}

/// Converts [s] after confirmation; returns the conversion, or null when
/// the user cancelled or the server refused (the reason is shown).
/// [submission] keeps the idempotency key across retries of the same pair.
Future<TransferConversionDto?> runTransferConversion(
  BuildContext context,
  WidgetRef ref,
  TransferPairSuggestion s, {
  required ConvertTransferInputOrigin origin,
  required IdempotentSubmission submission,
  VoidCallback? onConfirmed,
}) async {
  final AppLocalizations l10n = context.l10n;
  if (!await confirmTransferConversion(context, ref, s) || !context.mounted) {
    return null;
  }
  onConfirmed?.call();
  final ConvertTransferInput input = TransferConversionActions.inputFor(
    s,
    origin: origin,
  );
  final String key = submission.keyFor(input.toJson());
  try {
    final TransferConversionDto result = await ref
        .read(transferConversionActionsProvider)
        .convert(input, key: key);
    submission.reset();
    if (context.mounted) {
      showSnack(context, l10n.transferConverted);
    }
    return result;
  } on ApiException catch (error) {
    // A refused pair or a stale version gets a new key next time.
    if (error.kind == ApiErrorKind.server) {
      submission.reset();
    }
    if (context.mounted) {
      showSnack(context, transferConversionError(l10n, error));
    }
    return null;
  }
}

/// One side of a pair: account, date, description and amount.
class _LegRow extends ConsumerWidget {
  const _LegRow({required this.leg, required this.label});

  final TransferPairLeg leg;
  final String label;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final bool out = leg.direction == TransferPairLegDirection.outflow;
    final String? text = leg.description ?? leg.merchantName;
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        ExcludeSemantics(
          child: Icon(out ? Icons.north_east : Icons.south_west, size: 20),
        ),
        const SizedBox(width: Insets.sm),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(label, style: theme.textTheme.labelMedium),
              Text(leg.accountName, style: theme.textTheme.titleSmall),
              Text(
                <String>[
                  LocalDates.display(leg.localDate, locale: locale),
                  if (text != null && text.isNotEmpty) text,
                ].join(' · '),
                style: theme.textTheme.bodySmall,
              ),
            ],
          ),
        ),
        MoneyText(leg.amount, flow: out ? MoneyFlow.outflow : MoneyFlow.inflow),
      ],
    );
  }
}

/// A suggested or chosen pair with why it matched, and its actions.
class TransferPairCard extends StatelessWidget {
  /// Creates the card.
  const TransferPairCard({
    required this.suggestion,
    required this.onConvert,
    this.onDismiss,
    this.busy = false,
    super.key,
  });

  /// The pair.
  final TransferPairSuggestion suggestion;

  /// Converts (after confirmation).
  final VoidCallback onConvert;

  /// Dismisses (after confirmation); hidden when null.
  final VoidCallback? onDismiss;

  /// Disables the actions while a request runs.
  final bool busy;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final TransferPairSuggestion s = suggestion;
    final List<String> reasons = transferReasons(l10n, s);
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            _LegRow(leg: s.from, label: l10n.transferSuggestionOut),
            const SizedBox(height: Insets.sm),
            _LegRow(leg: s.to, label: l10n.transferSuggestionIn),
            const Divider(height: Insets.lg),
            Text(
              l10n.transferSuggestionConfidence(
                confidencePercent(s.confidence),
              ),
              style: theme.textTheme.labelLarge,
            ),
            const SizedBox(height: Insets.xs),
            Semantics(
              label: l10n.transferSuggestionWhy,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  for (final String reason in reasons)
                    Padding(
                      padding: const EdgeInsets.only(bottom: Insets.xs),
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: <Widget>[
                          const ExcludeSemantics(
                            child: Icon(Icons.check, size: 16),
                          ),
                          const SizedBox(width: Insets.xs),
                          Expanded(
                            child: Text(
                              reason,
                              style: theme.textTheme.bodySmall,
                            ),
                          ),
                        ],
                      ),
                    ),
                ],
              ),
            ),
            const SizedBox(height: Insets.sm),
            Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.xs,
              alignment: WrapAlignment.end,
              children: <Widget>[
                if (onDismiss != null)
                  TextButton(
                    onPressed: busy ? null : onDismiss,
                    child: Text(l10n.transferDismissAction),
                  ),
                FilledButton.icon(
                  onPressed: busy ? null : onConvert,
                  icon: const Icon(Icons.swap_horiz),
                  label: Text(l10n.transferConvertAction),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

/// "Possible transfers": expense and income pairs on two of the user's
/// accounts that look like one transfer, best first, each explained. Each
/// can be converted (confirmed; bookkeeping only) or dismissed for good.
class TransferSuggestionsScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const TransferSuggestionsScreen({super.key});

  @override
  ConsumerState<TransferSuggestionsScreen> createState() =>
      _TransferSuggestionsScreenState();
}

class _TransferSuggestionsScreenState
    extends ConsumerState<TransferSuggestionsScreen> {
  final IdempotentSubmission _submission = IdempotentSubmission();
  String? _busyKey;

  Future<void> _convert(TransferPairSuggestion s) async {
    try {
      await runTransferConversion(
        context,
        ref,
        s,
        origin: ConvertTransferInputOrigin.suggestion,
        submission: _submission,
        onConfirmed: () => setState(() => _busyKey = suggestionKey(s)),
      );
    } finally {
      if (mounted) {
        setState(() => _busyKey = null);
      }
    }
  }

  Future<void> _dismiss(TransferPairSuggestion s) async {
    final AppLocalizations l10n = context.l10n;
    final bool confirmed = await showConfirmDialog(
      context,
      title: l10n.transferDismissConfirmTitle,
      body: l10n.transferDismissConfirmBody,
      confirmLabel: l10n.transferDismissAction,
    );
    if (!confirmed || !mounted) {
      return;
    }
    setState(() => _busyKey = suggestionKey(s));
    try {
      await ref.read(transferSuggestionsProvider.notifier).dismiss(s);
      if (mounted) {
        showSnack(context, l10n.transferDismissed);
      }
    } on ApiException catch (error) {
      if (mounted) {
        showSnack(context, transferConversionError(l10n, error));
      }
    } finally {
      if (mounted) {
        setState(() => _busyKey = null);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<TransferSuggestionsState> view = ref.watch(
      transferSuggestionsProvider,
    );
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.transferSuggestionsTitle),
        bottom: _busyKey != null || (view.isLoading && view.hasValue)
            ? const PreferredSize(
                preferredSize: Size.fromHeight(4),
                child: LinearProgressIndicator(),
              )
            : null,
      ),
      body: AsyncValueView<TransferSuggestionsState>(
        value: view,
        onRetry: () => ref.invalidate(transferSuggestionsProvider),
        isEmpty: (TransferSuggestionsState s) => s.items.isEmpty,
        empty: MessageStateView(
          icon: Icons.swap_horiz,
          title: l10n.transferSuggestionsEmpty,
          body: l10n.transferSuggestionsEmptyBody,
        ),
        data: (TransferSuggestionsState s) => RefreshIndicator(
          onRefresh: ref.read(transferSuggestionsProvider.notifier).refresh,
          child: NotificationListener<ScrollNotification>(
            onNotification: (ScrollNotification n) {
              if (n.metrics.extentAfter < 400) {
                ref.read(transferSuggestionsProvider.notifier).loadMore();
              }
              return false;
            },
            child: ListView(
              padding: const EdgeInsets.all(Insets.md),
              physics: const AlwaysScrollableScrollPhysics(),
              children: <Widget>[
                NoticeBanner(message: l10n.transferSuggestionsIntro),
                const SizedBox(height: Insets.md),
                for (final TransferPairSuggestion x in s.items)
                  Padding(
                    padding: const EdgeInsets.only(bottom: Insets.sm),
                    child: TransferPairCard(
                      suggestion: x,
                      busy: _busyKey != null,
                      onConvert: () => _convert(x),
                      onDismiss: () => _dismiss(x),
                    ),
                  ),
                if (s.loadingMore)
                  const Padding(
                    padding: EdgeInsets.all(Insets.md),
                    child: Center(child: CircularProgressIndicator()),
                  )
                else if (s.loadMoreError != null)
                  Center(
                    child: TextButton(
                      onPressed: ref
                          .read(transferSuggestionsProvider.notifier)
                          .loadMore,
                      child: Text(l10n.actionRetry),
                    ),
                  )
                else if (s.hasMore)
                  Center(
                    child: TextButton(
                      onPressed: ref
                          .read(transferSuggestionsProvider.notifier)
                          .loadMore,
                      child: Text(l10n.transferSuggestionsLoadMore),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// "Convert to transfer" from one expense or income: pick the matching
/// transaction in another account (same currency and amount, at most 7
/// days apart), confirm, convert. An ineligible transaction explains why.
class ConvertToTransferScreen extends ConsumerStatefulWidget {
  /// Creates the picker for [transactionId].
  const ConvertToTransferScreen({required this.transactionId, super.key});

  /// The expense or income being converted.
  final String transactionId;

  @override
  ConsumerState<ConvertToTransferScreen> createState() =>
      _ConvertToTransferScreenState();
}

class _ConvertToTransferScreenState
    extends ConsumerState<ConvertToTransferScreen> {
  final IdempotentSubmission _submission = IdempotentSubmission();
  bool _busy = false;

  Future<void> _convert(TransferPairSuggestion s) async {
    final GoRouter router = GoRouter.of(context);
    try {
      final TransferConversionDto? done = await runTransferConversion(
        context,
        ref,
        s,
        origin: ConvertTransferInputOrigin.manual,
        submission: _submission,
        onConfirmed: () => setState(() => _busy = true),
      );
      if (done != null && mounted) {
        unawaited(
          router.pushReplacement(AppRoutes.transferDetail(done.transferId)),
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
    final AsyncValue<List<TransferPairSuggestion>> view = ref.watch(
      transferCounterpartsProvider(widget.transactionId),
    );
    final Object? error = view.error;
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.transferConvertAction),
        bottom: _busy
            ? const PreferredSize(
                preferredSize: Size.fromHeight(4),
                child: LinearProgressIndicator(),
              )
            : null,
      ),
      // An ineligible transaction is an answer, not a failure: say why.
      body:
          error is ApiException &&
              error.code == ErrorObjectCode.domainRuleViolation &&
              !view.isLoading
          ? MessageStateView(
              icon: Icons.block,
              title: l10n.transferCounterpartsIneligibleTitle,
              body: transferConversionError(l10n, error),
            )
          : AsyncValueView<List<TransferPairSuggestion>>(
              value: view,
              onRetry: () => ref.invalidate(
                transferCounterpartsProvider(widget.transactionId),
              ),
              isEmpty: (List<TransferPairSuggestion> l) => l.isEmpty,
              empty: MessageStateView(
                icon: Icons.search_off,
                title: l10n.transferCounterpartsEmpty,
                body: l10n.transferCounterpartsEmptyBody,
              ),
              data: (List<TransferPairSuggestion> pairs) => ListView(
                padding: const EdgeInsets.all(Insets.md),
                children: <Widget>[
                  NoticeBanner(message: l10n.transferCounterpartsIntro),
                  const SizedBox(height: Insets.md),
                  for (final TransferPairSuggestion s in pairs)
                    Padding(
                      padding: const EdgeInsets.only(bottom: Insets.sm),
                      child: TransferPairCard(
                        suggestion: s,
                        busy: _busy,
                        onConvert: () => _convert(s),
                      ),
                    ),
                ],
              ),
            ),
    );
  }
}
