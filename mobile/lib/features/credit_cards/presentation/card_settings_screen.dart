import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/credit_cards/application/credit_cards_providers.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_codes.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_display.dart';
import 'package:montra_mobile/features/credit_cards/presentation/card_detail_screen.dart';
import 'package:montra_mobile/features/credit_cards/presentation/card_fields.dart';
import 'package:montra_mobile/features/credit_cards/presentation/cards_widgets.dart';

/// A card's settings: credit limit, statement and due day, last 4 digits
/// (saved on the account), the APR and minimum-due rule (for the debt-free
/// planner only), reminders, and archive. Only what changed is sent, with
/// the displayed version.
class CardSettingsScreen extends ConsumerWidget {
  /// Creates the screen.
  const CardSettingsScreen({required this.cardId, super.key});

  /// The card.
  final String cardId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<CardDetail> card = ref.watch(cardProvider(cardId));
    return Scaffold(
      appBar: AppBar(title: Text(l10n.cardsSettingsTitle)),
      body: CardAsyncView<CardDetail>(
        value: card,
        onRetry: () => ref.invalidate(cardProvider(cardId)),
        onBack: () => context.go(AppRoutes.creditCards),
        data: (CardDetail d) => CardSettingsForm(
          // A reload after a conflict starts the form over.
          key: ValueKey<int>(d.version),
          card: d,
        ),
      ),
    );
  }
}

/// The settings form of [CardSettingsScreen].
class CardSettingsForm extends ConsumerStatefulWidget {
  /// Creates the form.
  const CardSettingsForm({required this.card, super.key});

  /// The card.
  final CardDetail card;

  @override
  ConsumerState<CardSettingsForm> createState() => _CardSettingsFormState();
}

class _CardSettingsFormState extends ConsumerState<CardSettingsForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late final TextEditingController _limit = TextEditingController(
    text: widget.card.creditLimit?.amount ?? '',
  );
  late final TextEditingController _last4 = TextEditingController(
    text: widget.card.last4 ?? '',
  );
  late final TextEditingController _apr = TextEditingController(
    text: widget.card.apr ?? '',
  );
  late final TextEditingController _minPercent = TextEditingController(
    text: widget.card.minDuePercent ?? '',
  );
  late final TextEditingController _minFloor = TextEditingController(
    text: widget.card.minDueFloor?.amount ?? '',
  );
  late int? _statementDay = widget.card.statementDay;
  late int? _dueDay = widget.card.paymentDueDay;
  late bool _remindDue = widget.card.reminders.due;
  late bool _remindStatement = widget.card.reminders.statement;
  late bool _remindOverdue = widget.card.reminders.overdue;
  ServerFormErrors _errors = ServerFormErrors.none;
  bool _conflictReloaded = false;

  static const Map<String, String> _fields = <String, String>{
    'credit_limit': 'limit',
    'statement_day': 'statement',
    'payment_due_day': 'due',
    'last4': 'last4',
    'apr': 'apr',
    'min_due_percent': 'minPercent',
    'min_due_floor': 'minFloor',
  };

  @override
  void dispose() {
    _limit.dispose();
    _last4.dispose();
    _apr.dispose();
    _minPercent.dispose();
    _minFloor.dispose();
    super.dispose();
  }

  /// The text to send when it changed (`''` clears), else null.
  static String? _changed(String now, String? before) =>
      now == (before ?? '') ? null : now;

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _errors = ServerFormErrors.none;
      _conflictReloaded = false;
    });
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final CardDetail c = widget.card;
    final String currency = c.currency;
    String amountOf(TextEditingController t) {
      final String text = t.text.trim();
      return text.isEmpty
          ? ''
          : readAmount(context, ref, text, currency: currency).value ?? text;
    }

    final String limit = amountOf(_limit);
    final String last4 = _last4.text.trim();
    final String apr = _apr.text.trim();
    final String minPercent = _minPercent.text.trim();
    final String minFloor = amountOf(_minFloor);
    // The minimum-due rule is both parts or neither.
    if (minPercent.isEmpty != minFloor.isEmpty) {
      setState(
        () => _errors = ServerFormErrors(
          fields: <String, String>{
            minPercent.isEmpty ? 'minPercent' : 'minFloor':
                l10n.cardsErrMinDueRuleIncomplete,
          },
        ),
      );
      return;
    }
    final bool ruleChanged =
        minPercent != (c.minDuePercent ?? '') ||
        minFloor != (c.minDueFloor?.amount ?? '');
    final CardController controller = ref.read(cardProvider(c.id).notifier);
    try {
      await controller.saveSettings(
        (int version) => CardSettingsInput(
          version: version,
          creditLimit: _changed(limit, c.creditLimit?.amount),
          statementDay: _statementDay == c.statementDay ? null : _statementDay,
          paymentDueDay: _dueDay == c.paymentDueDay ? null : _dueDay,
          last4: _changed(last4, c.last4),
          apr: _changed(apr, c.apr),
          // The rule is sent whole (both or neither) when either changed.
          minDuePercent: ruleChanged ? minPercent : null,
          minDueFloor: ruleChanged && minPercent.isNotEmpty ? minFloor : null,
          remindDue: _remindDue == c.reminders.due ? null : _remindDue,
          remindStatement: _remindStatement == c.reminders.statement
              ? null
              : _remindStatement,
          remindOverdue: _remindOverdue == c.reminders.overdue
              ? null
              : _remindOverdue,
        ),
      );
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.cardsSettingsSaved);
      leaveCardScreen(context, AppRoutes.creditCard(c.id));
    } on Object catch (error) {
      if (!mounted) {
        return;
      }
      if (isCardVersionConflict(error)) {
        await controller.reload();
        if (mounted) {
          setState(() => _conflictReloaded = true);
        }
        return;
      }
      setState(() => _errors = cardsFormErrors(l10n, error, fieldMap: _fields));
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final CardDetail c = widget.card;
    final String? general = _errors.general;
    return Form(
      key: _form,
      child: ScrollableContent(
        children: <Widget>[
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
          FormSectionHeader(l10n.cardsSettingsCard),
          AmountField(
            controller: _limit,
            label: l10n.optionalLabel(l10n.cardsLimitLabel),
            helperText: l10n.cardsLimitHelp,
            currency: c.currency,
            isRequired: false,
            errorText: _errors['limit'],
          ),
          const SizedBox(height: Insets.md),
          DayOfMonthField(
            label: l10n.cardsStatementDay,
            helper: l10n.cardsStatementDayHelp,
            value: _statementDay,
            errorText: _errors['statement'],
            onChanged: (int? d) => setState(() => _statementDay = d),
          ),
          const SizedBox(height: Insets.md),
          DayOfMonthField(
            label: l10n.cardsDueDay,
            helper: l10n.cardsDueDayHelp,
            value: _dueDay,
            errorText: _errors['due'],
            onChanged: (int? d) => setState(() => _dueDay = d),
          ),
          const SizedBox(height: Insets.md),
          Last4Field(controller: _last4, errorText: _errors['last4']),
          FormSectionHeader(l10n.cardsSettingsPlanner),
          Text(l10n.cardsPlannerOnly),
          const SizedBox(height: Insets.md),
          TextFormField(
            controller: _apr,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            decoration: InputDecoration(
              labelText: l10n.optionalLabel(l10n.cardsApr),
              helperText: l10n.cardsAprHelp,
              suffixText: '%',
              errorText: _errors['apr'],
            ),
            validator: (String? v) {
              final String t = (v ?? '').trim();
              return t.isEmpty || isPercentText(t, decimals: 4)
                  ? null
                  : l10n.cardsPercentInvalid;
            },
          ),
          const SizedBox(height: Insets.md),
          Text(l10n.cardsMinDueRule),
          const SizedBox(height: Insets.sm),
          TextFormField(
            controller: _minPercent,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            decoration: InputDecoration(
              labelText: l10n.optionalLabel(l10n.cardsMinDuePercent),
              suffixText: '%',
              errorText: _errors['minPercent'],
            ),
            validator: (String? v) {
              final String t = (v ?? '').trim();
              return t.isEmpty || isPercentText(t, decimals: 2)
                  ? null
                  : l10n.cardsPercentInvalid;
            },
          ),
          const SizedBox(height: Insets.md),
          AmountField(
            controller: _minFloor,
            label: l10n.optionalLabel(l10n.cardsMinDueFloor),
            currency: c.currency,
            isRequired: false,
            allowZero: true,
            errorText: _errors['minFloor'],
          ),
          FormSectionHeader(l10n.cardsSettingsReminders),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(l10n.cardsRemindDue),
            value: _remindDue,
            onChanged: (bool v) => setState(() => _remindDue = v),
          ),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(l10n.cardsRemindStatement),
            value: _remindStatement,
            onChanged: (bool v) => setState(() => _remindStatement = v),
          ),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(l10n.cardsRemindOverdue),
            value: _remindOverdue,
            onChanged: (bool v) => setState(() => _remindOverdue = v),
          ),
          const SizedBox(height: Insets.lg),
          SubmitButton(label: l10n.actionSave, onPressed: _submit),
          if (!c.archived) ...<Widget>[
            const SizedBox(height: Insets.md),
            OutlinedButton.icon(
              onPressed: () async {
                final bool done = await confirmArchiveCard(context, ref, c.id);
                if (done && context.mounted) {
                  context.go(AppRoutes.creditCards);
                }
              },
              icon: const Icon(Icons.inventory_2_outlined),
              label: Text(l10n.cardsArchive),
            ),
          ],
          const SizedBox(height: Insets.lg),
        ],
      ),
    );
  }
}
