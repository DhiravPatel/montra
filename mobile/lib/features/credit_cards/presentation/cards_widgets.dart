import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/credit_cards/application/credit_cards_providers.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_codes.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_display.dart';

/// Runs a change of card [cardId] and tells the person how it went: a
/// stale version reloads the card and says so, any other failure is shown
/// in a card's words. Returns whether it succeeded.
Future<bool> runCardAction(
  BuildContext context,
  WidgetRef ref,
  String cardId,
  Future<Object?> Function() action, {
  String? done,
}) async {
  final AppLocalizations l10n = context.l10n;
  try {
    await action();
    if (context.mounted && done != null) {
      showSnack(context, done);
    }
    return true;
  } on Object catch (error) {
    if (isCardVersionConflict(error)) {
      await ref.read(cardProvider(cardId).notifier).reload();
    }
    if (context.mounted) {
      showSnack(context, cardsError(l10n, error));
    }
    return false;
  }
}

/// Leaves the current screen: back when there is a screen to go back to,
/// otherwise to [fallback] (opened from a link).
void leaveCardScreen(BuildContext context, String fallback) {
  if (context.canPop()) {
    context.pop();
  } else {
    context.go(fallback);
  }
}

/// [value] with a card's not-found state: a card that is not there (or is
/// not the person's own) answers 404, shown as "card not found" with a way
/// back to the overview instead of a generic error.
class CardAsyncView<T> extends StatelessWidget {
  /// Creates the view.
  const CardAsyncView({
    required this.value,
    required this.data,
    required this.onRetry,
    required this.onBack,
    this.loadingLabel,
    super.key,
  });

  /// The value to render.
  final AsyncValue<T> value;

  /// Builds the data state.
  final Widget Function(T data) data;

  /// Retries after an error.
  final VoidCallback onRetry;

  /// Goes back to the overview from the not-found state.
  final VoidCallback onBack;

  /// Loading label.
  final String? loadingLabel;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    if (!value.isLoading && isCardNotFound(value.error)) {
      return MessageStateView(
        icon: Icons.credit_card_off_outlined,
        title: l10n.cardsNotFoundTitle,
        body: l10n.cardsNotFoundBody,
        action: OutlinedButton(
          onPressed: onBack,
          child: Text(l10n.cardsOpenOverview),
        ),
      );
    }
    return AsyncValueView<T>(
      value: value,
      data: data,
      onRetry: onRetry,
      loadingLabel: loadingLabel ?? l10n.cardsLoading,
    );
  }
}

/// A cycle's payment status: icon and text, never color alone.
class CardStatusChip extends StatelessWidget {
  /// Creates the chip for wire [status].
  const CardStatusChip(this.status, {super.key});

  /// `paid_in_full`, `minimum_paid`, `partially_paid`, `unpaid`, `overdue`,
  /// `paid_late` or `not_recorded`.
  final String status;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final (String text, StatusTone tone, IconData icon) = cardStatusLabel(
      l10n,
      status,
    );
    final String? note = cardStatusNote(l10n, status);
    return StatusLabel(
      text: text,
      tone: tone,
      icon: icon,
      semanticsLabel: note == null ? null : '$text. $note',
    );
  }
}

/// "Estimate": marks a figure Montra computed from its own cycle total
/// because no statement is recorded.
class EstimateLabel extends StatelessWidget {
  /// Creates the label.
  const EstimateLabel({super.key});

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return StatusLabel(
      text: l10n.cardsEstimate,
      icon: Icons.info_outline,
      semanticsLabel: l10n.cardsEstimateNote,
    );
  }
}

/// Utilization (outstanding ÷ limit): a bar with the percent as visible
/// text and as the screen-reader value, the gentle note above 30 % and how
/// it is calculated.
class UtilizationBar extends ConsumerWidget {
  /// Creates the bar.
  const UtilizationBar({required this.utilization, super.key});

  /// The card's utilization.
  final CardUtilization utilization;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String numbers = numberLocaleOf(context, ref);
    final CardUtilization u = utilization;
    final String text = utilizationText(l10n, u);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Semantics(
          container: true,
          label: l10n.cardsUtilizationLabel,
          value: text,
          child: ExcludeSemantics(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                ClipRRect(
                  borderRadius: BorderRadius.circular(999),
                  child: LinearProgressIndicator(
                    value: utilizationFraction(u),
                    minHeight: 8,
                    // Read from the scheme so the bar also reads on the hero.
                    backgroundColor: theme.colorScheme.surfaceContainerHighest,
                    color: u.aboveNote
                        ? StatusColors.of(context).warning
                        : theme.colorScheme.primary,
                  ),
                ),
                const SizedBox(height: Insets.sm),
                Text(text, style: theme.textTheme.titleSmall),
              ],
            ),
          ),
        ),
        Semantics(
          label: l10n.cardsOutstandingOfLimit(
            moneySemantics(l10n, u.outstanding, numbers),
            moneySemantics(l10n, u.limit, numbers),
          ),
          child: ExcludeSemantics(
            child: Text(
              l10n.cardsOutstandingOfLimit(
                formatMoneyText(u.outstanding, numbers),
                formatMoneyText(u.limit, numbers),
              ),
              style: theme.textTheme.bodyMedium?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        ),
        if (u.aboveNote) ...<Widget>[
          const SizedBox(height: Insets.xs),
          Text(
            l10n.cardsUtilizationNote,
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ],
        FormulaNote(formula: u.formula),
      ],
    );
  }
}

/// "How is this calculated?": the formula the server used, opened on tap.
/// Calculations are shown, never only their result.
class FormulaNote extends StatefulWidget {
  /// Creates the note.
  const FormulaNote({required this.formula, super.key});

  /// The formula with its inputs, as the server sent it.
  final String formula;

  @override
  State<FormulaNote> createState() => _FormulaNoteState();
}

class _FormulaNoteState extends State<FormulaNote> {
  bool _open = false;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: TextButton.icon(
            onPressed: () => setState(() => _open = !_open),
            icon: Icon(_open ? Icons.expand_less : Icons.expand_more),
            label: Text(l10n.cardsHowCalculated),
          ),
        ),
        if (_open)
          Padding(
            padding: const EdgeInsetsDirectional.only(start: Insets.sm),
            child: SelectableText(widget.formula),
          ),
      ],
    );
  }
}

/// "Spend today, pay by {date} — {n} days".
class InterestFreeText extends StatelessWidget {
  /// Creates the text.
  const InterestFreeText({required this.interestFree, super.key});

  /// The card's interest-free days.
  final CardInterestFree interestFree;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        const ExcludeSemantics(child: Icon(Icons.event_available_outlined)),
        const SizedBox(width: Insets.sm),
        Expanded(
          child: Text(
            l10n.cardsInterestFree(
              LocalDates.display(interestFree.payBy, locale: locale),
              interestFree.days,
            ),
          ),
        ),
      ],
    );
  }
}

/// A transaction on the card: date, what it is, how it counts toward the
/// cycle total and its amount.
class CardTxnTile extends StatelessWidget {
  /// Creates the tile.
  const CardTxnTile({
    required this.date,
    required this.kind,
    required this.amount,
    required this.counted,
    this.description,
    this.merchant,
    this.feeKind,
    this.pending = false,
    this.trailing,
    this.onTap,
    super.key,
  });

  /// From a [CardTxn].
  factory CardTxnTile.of(CardTxn t, {Widget? trailing, VoidCallback? onTap}) =>
      CardTxnTile(
        date: t.localDate,
        kind: t.kind.json,
        amount: t.amount,
        counted: t.counted,
        description: t.description,
        merchant: t.merchant,
        feeKind: t.feeKind?.json,
        pending: t.status == CardTxnStatus.pending,
        trailing: trailing,
        onTap: onTap,
      );

  /// `YYYY-MM-DD`.
  final String date;

  /// `spend`, `credit`, `payment` or `not_counted`.
  final String kind;

  /// As recorded (positive).
  final Money amount;

  /// What it adds to the cycle total.
  final Money counted;

  /// Its description.
  final String? description;

  /// Its merchant.
  final String? merchant;

  /// A fee tag, if any.
  final String? feeKind;

  /// Not posted yet.
  final bool pending;

  /// Extra widget under the details (e.g. a badge or an action).
  final Widget? trailing;

  /// Opens it.
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String title =
        <String?>[
          merchant,
          description,
        ].whereType<String>().where((String s) => s.isNotEmpty).firstOrNull ??
        cardTxnKindLabel(l10n, kind);
    final MoneyFlow flow = switch (kind) {
      'spend' => MoneyFlow.outflow,
      'credit' || 'payment' => MoneyFlow.inflow,
      _ => MoneyFlow.none,
    };
    return ListTile(
      onTap: onTap,
      title: Text(title),
      subtitle: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            <String>[
              LocalDates.display(date, locale: locale),
              cardTxnKindLabel(l10n, kind),
              if (feeKind != null) cardFeeKindLabel(l10n, feeKind!),
              if (pending) l10n.cardsTxnPending,
            ].join(' · '),
          ),
          ?trailing,
        ],
      ),
      trailing: ConstrainedBox(
        constraints: BoxConstraints(
          maxWidth: MediaQuery.sizeOf(context).width * 0.4,
        ),
        child: MoneyText(
          amount,
          flow: flow,
          style: Theme.of(context).textTheme.titleMedium,
          textAlign: TextAlign.end,
        ),
      ),
    );
  }
}
