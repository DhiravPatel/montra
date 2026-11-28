import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/credit_cards/application/credit_cards_providers.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_codes.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_display.dart';
import 'package:montra_mobile/features/credit_cards/presentation/cards_widgets.dart';

/// Records a statement from the bank's PDF or SMS (statement amount,
/// minimum due, due date, optional reward points) for one of the card's
/// closed cycles, or, with [statementId], edits a recorded one (a new
/// revision; earlier ones are kept) and can void it.
class CardStatementScreen extends ConsumerWidget {
  /// Creates the screen.
  const CardStatementScreen({
    required this.cardId,
    this.statementDate,
    this.statementId,
    super.key,
  });

  /// The card.
  final String cardId;

  /// The cycle to record (`YYYY-MM-DD`), when chosen already.
  final String? statementDate;

  /// The recorded statement to edit.
  final String? statementId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<CardDetail> card = ref.watch(cardProvider(cardId));
    return Scaffold(
      appBar: AppBar(
        title: Text(
          statementId == null
              ? l10n.cardsRecordStatement
              : l10n.cardsEditStatement,
        ),
      ),
      body: CardAsyncView<CardDetail>(
        value: card,
        onRetry: () => ref.invalidate(cardProvider(cardId)),
        onBack: () => context.go(AppRoutes.creditCards),
        data: (CardDetail d) {
          final String? sid = statementId;
          if (sid != null) {
            final CardStatementView? s = d.statements
                .where((CardStatementView v) => v.statementId == sid)
                .firstOrNull;
            if (s == null) {
              return MessageStateView(
                icon: Icons.search_off,
                title: l10n.cardsStatementNotFoundTitle,
                body: l10n.cardsStatementNotFoundBody,
                action: OutlinedButton(
                  onPressed: () => context.go(AppRoutes.creditCard(cardId)),
                  child: Text(l10n.cardsOpenCard),
                ),
              );
            }
            return StatementForm(card: d, statement: s);
          }
          final List<CardStatementView> open = <CardStatementView>[
            for (final CardStatementView v in d.statements)
              if (!v.recorded) v,
          ];
          if (d.needsCycleDays || open.isEmpty) {
            return MessageStateView(
              icon: Icons.task_alt,
              title: d.needsCycleDays
                  ? l10n.cardsNeedsCycleDays
                  : l10n.cardsAllRecordedTitle,
              body: d.needsCycleDays
                  ? l10n.cardsNeedsCycleDaysBody
                  : l10n.cardsAllRecordedBody,
              action: OutlinedButton(
                onPressed: () => context.go(AppRoutes.creditCard(cardId)),
                child: Text(l10n.cardsOpenCard),
              ),
            );
          }
          return StatementForm(card: d, open: open, initialDate: statementDate);
        },
      ),
    );
  }
}

/// The statement form: record (choose one of the [open] cycles) or edit
/// [statement].
class StatementForm extends ConsumerStatefulWidget {
  /// Creates the form.
  const StatementForm({
    required this.card,
    this.statement,
    this.open = const <CardStatementView>[],
    this.initialDate,
    super.key,
  });

  /// The card.
  final CardDetail card;

  /// The recorded statement to edit (null to record).
  final CardStatementView? statement;

  /// Closed cycles without a recorded statement (to record).
  final List<CardStatementView> open;

  /// The cycle to preselect.
  final String? initialDate;

  @override
  ConsumerState<StatementForm> createState() => _StatementFormState();
}

class _StatementFormState extends ConsumerState<StatementForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _amount = TextEditingController();
  final TextEditingController _minimum = TextEditingController();
  final TextEditingController _points = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  late String? _date;
  String? _due;
  ServerFormErrors _errors = ServerFormErrors.none;
  bool _conflictReloaded = false;

  static const Map<String, String> _fields = <String, String>{
    'statement_date': 'date',
    'statement_amount': 'amount',
    'minimum_due': 'minimum',
    'due_date': 'due',
    'reward_points': 'points',
  };

  bool get _editing => widget.statement != null;

  @override
  void initState() {
    super.initState();
    final CardStatementView? s = widget.statement;
    if (s != null) {
      _prefill(s);
    } else {
      final CardStatementView? initial =
          widget.open
              .where(
                (CardStatementView v) => v.statementDate == widget.initialDate,
              )
              .firstOrNull ??
          widget.open.firstOrNull;
      _date = initial?.statementDate;
      _due = initial?.dueDate;
    }
  }

  void _prefill(CardStatementView s) {
    _date = s.statementDate;
    _due = s.dueDate;
    _amount.text = s.statementAmount?.amount ?? '';
    _minimum.text = s.minimumDue?.amount ?? '';
    _points.text = s.rewardPoints?.toString() ?? '';
  }

  @override
  void dispose() {
    _amount.dispose();
    _minimum.dispose();
    _points.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _errors = ServerFormErrors.none;
      _conflictReloaded = false;
    });
    final bool valid = _form.currentState?.validate() ?? false;
    final String? date = _date;
    final String? due = _due;
    final Map<String, String> fields = <String, String>{
      if (date == null) 'date': l10n.validationRequired,
      if (due == null) 'due': l10n.validationRequired,
    };
    final String currency = widget.card.currency;
    final String? amount = readAmount(
      context,
      ref,
      _amount.text,
      currency: currency,
      allowZero: true,
    ).value;
    final String? minimum = readAmount(
      context,
      ref,
      _minimum.text,
      currency: currency,
      allowZero: true,
    ).value;
    if (date != null) {
      for (final StatementProblem p in statementProblems(
        statementDate: date,
        dueDate: due,
        amountMinor: _minor(amount),
        minimumMinor: _minor(minimum),
        today: DateTime.now(),
      )) {
        final String key = switch (p) {
          StatementProblem.inFuture => 'date',
          StatementProblem.dueNotAfterStatement ||
          StatementProblem.dueTooLate => 'due',
          StatementProblem.minimumAboveAmount => 'minimum',
        };
        fields.putIfAbsent(key, () => statementProblemText(l10n, p));
      }
    }
    if (fields.isNotEmpty) {
      setState(() => _errors = ServerFormErrors(fields: fields));
    }
    if (!valid ||
        fields.isNotEmpty ||
        date == null ||
        due == null ||
        amount == null ||
        minimum == null) {
      return;
    }
    final String pointsText = _points.text.trim();
    final int? points = pointsText.isEmpty ? null : int.tryParse(pointsText);
    final CardController c = ref.read(cardProvider(widget.card.id).notifier);
    final CardStatementView? s = widget.statement;
    try {
      if (s == null) {
        final CardStatementInput input = CardStatementInput(
          statementDate: date,
          statementAmount: amount,
          minimumDue: minimum,
          dueDate: due,
          rewardPoints: points,
        );
        await c.recordStatement(input, key: _submission.keyFor(input.toJson()));
        _submission.reset();
      } else {
        await c.editStatement(
          s.statementId!,
          CardStatementEdit(
            version: s.version ?? 1,
            statementAmount: amount,
            minimumDue: minimum,
            dueDate: due,
            rewardPoints: points,
            clearRewardPoints: points == null && s.rewardPoints != null
                ? true
                : null,
          ),
        );
      }
      if (!mounted) {
        return;
      }
      showSnack(
        context,
        s == null ? l10n.cardsStatementRecorded : l10n.cardsStatementSaved,
      );
      leaveCardScreen(context, AppRoutes.creditCard(widget.card.id));
    } on Object catch (error) {
      if (!mounted) {
        return;
      }
      if (isCardVersionConflict(error)) {
        await c.reload();
        if (mounted) {
          setState(() => _conflictReloaded = true);
        }
        return;
      }
      if (error is ApiException &&
          error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      setState(() => _errors = cardsFormErrors(l10n, error, fieldMap: _fields));
    }
  }

  /// Minor units of a normalized amount (`1234.50`, already padded to the
  /// currency's decimals by [readAmount]), for the form's own checks only.
  static int? _minor(String? normalized) =>
      normalized == null ? null : int.tryParse(normalized.replaceAll('.', ''));

  Future<void> _void() async {
    final AppLocalizations l10n = context.l10n;
    final CardStatementView? s = widget.statement;
    if (s == null) {
      return;
    }
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.cardsVoidTitle,
      body: l10n.cardsVoidBody,
      confirmLabel: l10n.cardsVoid,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    final bool done = await runCardAction(
      context,
      ref,
      widget.card.id,
      () => ref
          .read(cardProvider(widget.card.id).notifier)
          .voidStatement(s.statementId!, version: s.version ?? 1),
      done: l10n.cardsStatementVoided,
    );
    if (done && mounted) {
      leaveCardScreen(context, AppRoutes.creditCard(widget.card.id));
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final CardDetail card = widget.card;
    final CardStatementView? s = widget.statement;
    final String? general = _errors.general;
    final CardStatementView? cycle =
        s ??
        widget.open
            .where((CardStatementView v) => v.statementDate == _date)
            .firstOrNull;
    return Form(
      key: _form,
      child: ScrollableContent(
        children: <Widget>[
          Text(l10n.cardsStatementIntro),
          const SizedBox(height: Insets.md),
          if (_conflictReloaded) ...<Widget>[
            NoticeBanner(
              tone: NoticeTone.warning,
              message: l10n.versionConflictReloaded,
            ),
            const SizedBox(height: Insets.md),
          ],
          if (general != null) ...<Widget>[
            NoticeBanner(
              tone: NoticeTone.error,
              message: general,
              requestId: _errors.requestId,
            ),
            const SizedBox(height: Insets.md),
          ],
          if (_editing)
            DetailRow(
              label: l10n.cardsStatementDate,
              value: LocalDates.display(s!.statementDate, locale: locale),
            )
          else
            DropdownButtonFormField<String>(
              initialValue: _date,
              isExpanded: true,
              decoration: InputDecoration(
                labelText: l10n.cardsStatementDate,
                errorText: _errors['date'],
              ),
              items: <DropdownMenuItem<String>>[
                for (final CardStatementView v in widget.open)
                  DropdownMenuItem<String>(
                    value: v.statementDate,
                    child: Text(
                      LocalDates.display(v.statementDate, locale: locale),
                    ),
                  ),
              ],
              onChanged: (String? d) => setState(() {
                _date = d;
                _due = widget.open
                    .where((CardStatementView v) => v.statementDate == d)
                    .firstOrNull
                    ?.dueDate;
              }),
            ),
          if (cycle != null) ...<Widget>[
            const SizedBox(height: Insets.sm),
            Wrap(
              spacing: Insets.xs,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: <Widget>[
                Text(l10n.cardsMontraTotalWas),
                MoneyText(cycle.montra.total),
              ],
            ),
          ],
          const SizedBox(height: Insets.md),
          AmountField(
            controller: _amount,
            label: l10n.cardsStatementAmount,
            helperText: l10n.cardsStatementAmountHelp,
            currency: card.currency,
            allowZero: true,
            errorText: _errors['amount'],
          ),
          const SizedBox(height: Insets.md),
          AmountField(
            controller: _minimum,
            label: l10n.cardsMinimumDue,
            currency: card.currency,
            allowZero: true,
            errorText: _errors['minimum'],
          ),
          const SizedBox(height: Insets.md),
          DateSelectorField(
            label: l10n.cardsDueDateLabel,
            value: _due,
            helperText: l10n.cardsDueDateHelp,
            errorText: _errors['due'],
            onChanged: (String? d) => setState(() => _due = d),
          ),
          const SizedBox(height: Insets.md),
          TextFormField(
            controller: _points,
            keyboardType: TextInputType.number,
            inputFormatters: <TextInputFormatter>[
              FilteringTextInputFormatter.digitsOnly,
              LengthLimitingTextInputFormatter(10),
            ],
            decoration: InputDecoration(
              labelText: l10n.optionalLabel(l10n.cardsRewardPoints),
              errorText: _errors['points'],
            ),
            validator: (String? v) {
              final String t = (v ?? '').trim();
              if (t.isEmpty) {
                return null;
              }
              final int? n = int.tryParse(t);
              return n == null || n > 1000000000
                  ? l10n.cardsRewardPointsInvalid
                  : null;
            },
          ),
          const SizedBox(height: Insets.lg),
          SubmitButton(
            label: _editing ? l10n.actionSave : l10n.cardsRecordStatement,
            onPressed: _submit,
          ),
          if (_editing) ...<Widget>[
            const SizedBox(height: Insets.md),
            OutlinedButton.icon(
              onPressed: () => context.push(
                AppRoutes.creditCardStatementHistory(card.id, s!.statementId!),
              ),
              icon: const Icon(Icons.history),
              label: Text(l10n.cardsHistory),
            ),
            const SizedBox(height: Insets.sm),
            SubmitButton(
              label: l10n.cardsVoid,
              kind: SubmitButtonKind.destructive,
              onPressed: _void,
            ),
          ],
          const SizedBox(height: Insets.lg),
        ],
      ),
    );
  }
}

/// A statement's revisions (recorded, edited, voided), newest first.
class CardStatementHistoryScreen extends ConsumerWidget {
  /// Creates the screen.
  const CardStatementHistoryScreen({
    required this.cardId,
    required this.statementId,
    super.key,
  });

  /// The card.
  final String cardId;

  /// The statement.
  final String statementId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final (String, String) key = (cardId, statementId);
    final AsyncValue<CardStatementHistory> history = ref.watch(
      cardStatementHistoryProvider(key),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.cardsHistoryTitle)),
      body: CardAsyncView<CardStatementHistory>(
        value: history,
        onRetry: () => ref.invalidate(cardStatementHistoryProvider(key)),
        onBack: () => context.go(AppRoutes.creditCard(cardId)),
        data: (CardStatementHistory h) => ListView(
          padding: const EdgeInsets.all(Insets.sm),
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.all(Insets.sm),
              child: Text(
                <String>[
                  l10n.cardsStatementOn(
                    LocalDates.display(h.statementDate, locale: locale),
                  ),
                  if (h.voided) l10n.cardsVoided,
                ].join(' · '),
                style: Theme.of(context).textTheme.titleMedium,
              ),
            ),
            if (h.revisions.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(
                  l10n.cardsHistoryEmpty,
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            for (final CardStatementRevision r in h.revisions)
              SectionCard(
                title: l10n.cardsRevision(r.revision, switch (r.change) {
                  CardStatementRevisionChange.recorded =>
                    l10n.cardsChangeRecorded,
                  CardStatementRevisionChange.edited => l10n.cardsChangeEdited,
                  CardStatementRevisionChange.voided => l10n.cardsChangeVoided,
                  CardStatementRevisionChange.unrecognized =>
                    l10n.cardsChangeOther,
                }),
                children: <Widget>[
                  DetailRow(
                    label: l10n.cardsChangedOn,
                    value: LocalDates.displayDay(
                      r.createdAt.toLocal(),
                      locale: locale,
                    ),
                  ),
                  DetailRow(
                    label: l10n.cardsStatementAmount,
                    child: MoneyText(r.statementAmount),
                  ),
                  DetailRow(
                    label: l10n.cardsMinimumDue,
                    child: MoneyText(r.minimumDue),
                  ),
                  DetailRow(
                    label: l10n.cardsDueDateLabel,
                    value: LocalDates.display(r.dueDate, locale: locale),
                  ),
                  if (r.rewardPoints != null)
                    DetailRow(
                      label: l10n.cardsRewardPoints,
                      value: '${r.rewardPoints}',
                    ),
                ],
              ),
          ],
        ),
      ),
    );
  }
}
