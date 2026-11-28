import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/api/partial_patch.dart';
import 'package:montra_mobile/core/formatting/amount_input.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/forecast/application/forecast_providers.dart';
import 'package:montra_mobile/features/forecast/data/forecast_api.dart';
import 'package:montra_mobile/features/forecast/domain/forecast_display.dart';

/// Add a planned item, or edit one ([id]): label, income or expense,
/// account, amount, date (today to two years ahead) and notes. A new item
/// is sent with an `Idempotency-Key`; an edit sends only what changed with
/// the shown `version`.
class PlannedItemFormScreen extends ConsumerWidget {
  /// Creates the screen; [id] null adds a new item.
  const PlannedItemFormScreen({this.id, super.key});

  /// The item to edit.
  final String? id;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<CashForecastSettings> settings = ref.watch(
      forecastSettingsProvider,
    );
    final String? editing = id;
    final AsyncValue<PlannedItem?> item = editing == null
        ? const AsyncData<PlannedItem?>(null)
        : ref.watch(plannedItemProvider(editing));
    final AsyncValue<(CashForecastSettings, PlannedItem?)> both = switch ((
      settings,
      item,
    )) {
      (
        AsyncData<CashForecastSettings>(value: final s),
        AsyncData<PlannedItem?>(value: final p),
      ) =>
        AsyncData<(CashForecastSettings, PlannedItem?)>((s, p)),
      (AsyncError<CashForecastSettings>(:final error), _) ||
      (
        _,
        AsyncError<PlannedItem?>(:final error),
      ) => AsyncError<(CashForecastSettings, PlannedItem?)>(
        error,
        StackTrace.empty,
      ),
      _ => const AsyncLoading<(CashForecastSettings, PlannedItem?)>(),
    };
    return Scaffold(
      appBar: AppBar(
        title: Text(
          editing == null ? l10n.forecastPlannedAdd : l10n.forecastPlannedEdit,
        ),
      ),
      body: AsyncValueView<(CashForecastSettings, PlannedItem?)>(
        value: both,
        onRetry: () {
          ref.invalidate(forecastSettingsProvider);
          if (editing != null) {
            ref.invalidate(plannedItemProvider(editing));
          }
        },
        data: ((CashForecastSettings, PlannedItem?) v) => _PlannedForm(
          key: ValueKey<int>(v.$2?.version ?? 0),
          accounts: v.$1.accounts,
          item: v.$2,
        ),
      ),
    );
  }
}

class _PlannedForm extends ConsumerStatefulWidget {
  const _PlannedForm({required this.accounts, this.item, super.key});

  final List<CashForecastAccountSetting> accounts;
  final PlannedItem? item;

  @override
  ConsumerState<_PlannedForm> createState() => _PlannedFormState();
}

class _PlannedFormState extends ConsumerState<_PlannedForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final IdempotentSubmission _submission = IdempotentSubmission();
  late final TextEditingController _label;
  late final TextEditingController _amount;
  late final TextEditingController _notes;
  late PlannedItemInputDirection _direction;
  String? _account;
  String? _date;
  Map<String, String> _fieldErrors = const <String, String>{};
  String? _error;
  Map<String, Object?>? _before;

  @override
  void initState() {
    super.initState();
    final PlannedItem? p = widget.item;
    _label = TextEditingController(text: p?.label ?? '');
    _amount = TextEditingController(text: p?.amount.amount ?? '');
    _notes = TextEditingController(text: p?.notes ?? '');
    _direction = p?.direction == PlannedItemDirection.income
        ? PlannedItemInputDirection.income
        : PlannedItemInputDirection.expense;
    _account = p?.accountId;
    _date = p?.plannedOn;
    if (p != null) {
      _before = PlannedItemInput(
        label: p.label,
        direction: _direction,
        amount: p.amount.amount,
        plannedOn: p.plannedOn,
        accountId: p.accountId,
        notes: p.notes == null || p.notes!.isEmpty ? null : p.notes,
      ).toJson();
    }
  }

  @override
  void dispose() {
    _label.dispose();
    _amount.dispose();
    _notes.dispose();
    super.dispose();
  }

  String? get _currency {
    for (final CashForecastAccountSetting a in widget.accounts) {
      if (a.accountId == _account) {
        return a.currency;
      }
    }
    return widget.item?.amount.currency;
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final Map<String, String> local = <String, String>{
      if (_account == null) 'account_id': l10n.forecastChooseAccount,
      if (_date == null) 'planned_on': l10n.forecastChooseDate,
    };
    final bool valid = _form.currentState?.validate() ?? false;
    setState(() {
      _fieldErrors = local;
      _error = null;
    });
    if (!valid || local.isNotEmpty) {
      return;
    }
    final AmountParseResult amount = readAmount(
      context,
      ref,
      _amount.text,
      currency: _currency,
    );
    if (!amount.isValid) {
      return;
    }
    final String notes = _notes.text.trim();
    final PlannedItemInput input = PlannedItemInput(
      label: _label.text.trim(),
      direction: _direction,
      amount: amount.value!,
      plannedOn: _date!,
      accountId: _account!,
      notes: notes.isEmpty ? null : notes,
    );
    final ForecastApi api = ref.read(forecastApiProvider);
    final PlannedItem? editing = widget.item;
    try {
      if (editing == null) {
        await api.create(input, key: _submission.keyFor(input.toJson()));
        _submission.reset();
      } else {
        await api.update(
          editing.id,
          partialPatch(
            before: _before!,
            after: <String, Object?>{
              ...input.toJson(),
              'version': editing.version,
            },
            textFields: const <String>{'notes'},
          ),
        );
      }
      ref.read(forecastRevisionProvider.notifier).bump();
      if (mounted) {
        ScaffoldMessenger.of(context)
            .showSnackBar(SnackBar(content: Text(l10n.forecastPlannedSaved)));
        context.pop();
      }
    } on Object catch (error) {
      if (!mounted) {
        return;
      }
      if (isStaleForecastError(error) && editing != null) {
        ref.invalidate(plannedItemProvider(editing.id));
      }
      final Map<String, String> fields = forecastFieldErrors(l10n, error);
      setState(() {
        _fieldErrors = fields;
        _error = fields.isEmpty ? forecastErrorText(l10n, error) : null;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final DateTime today = LocalDates.today();
    final String? error = _error;
    return Form(
      key: _form,
      child: ScrollableContent(
        children: <Widget>[
          Text(l10n.forecastPlannedFormNote),
          const SizedBox(height: Insets.md),
          if (error != null) ...<Widget>[
            NoticeBanner(tone: NoticeTone.error, message: error),
            const SizedBox(height: Insets.md),
          ],
          TextFormField(
            controller: _label,
            maxLength: PlannedItemInput.labelMaxLength,
            decoration: InputDecoration(
              labelText: l10n.forecastLabelField,
              helperText: l10n.forecastPlannedLabelHelp,
              helperMaxLines: 3,
              errorText: _fieldErrors['label'],
              errorMaxLines: 3,
            ),
            validator: (String? v) =>
                (v ?? '').trim().isEmpty ? l10n.fieldRequired : null,
          ),
          const SizedBox(height: Insets.sm),
          SegmentedButton<PlannedItemInputDirection>(
            showSelectedIcon: false,
            segments: <ButtonSegment<PlannedItemInputDirection>>[
              ButtonSegment<PlannedItemInputDirection>(
                value: PlannedItemInputDirection.expense,
                label: Text(l10n.forecastExpense),
              ),
              ButtonSegment<PlannedItemInputDirection>(
                value: PlannedItemInputDirection.income,
                label: Text(l10n.forecastIncome),
              ),
            ],
            selected: <PlannedItemInputDirection>{_direction},
            onSelectionChanged: (Set<PlannedItemInputDirection> s) =>
                setState(() => _direction = s.first),
          ),
          const SizedBox(height: Insets.md),
          DropdownButtonFormField<String>(
            initialValue:
                widget.accounts.any(
                  (CashForecastAccountSetting a) => a.accountId == _account,
                )
                ? _account
                : null,
            isExpanded: true,
            decoration: InputDecoration(
              labelText: l10n.forecastAccountField,
              errorText: _fieldErrors['account_id'],
              errorMaxLines: 3,
            ),
            items: <DropdownMenuItem<String>>[
              for (final CashForecastAccountSetting a in widget.accounts)
                DropdownMenuItem<String>(
                  value: a.accountId,
                  child: Text('${a.name} · ${a.currency}'),
                ),
            ],
            onChanged: (String? v) => setState(() => _account = v),
          ),
          const SizedBox(height: Insets.md),
          AmountField(
            controller: _amount,
            label: l10n.forecastAmountField,
            currency: _currency,
            errorText: _fieldErrors['amount'],
          ),
          const SizedBox(height: Insets.md),
          DateSelectorField(
            label: l10n.forecastDateField,
            value: _date,
            errorText: _fieldErrors['planned_on'],
            helperText: l10n.forecastPlannedDateHelp,
            firstDate: today,
            lastDate: DateTime(today.year + 2, today.month, today.day),
            onChanged: (String? v) => setState(() => _date = v),
          ),
          const SizedBox(height: Insets.md),
          TextFormField(
            controller: _notes,
            maxLength: PlannedItemInput.notesMaxLength,
            maxLines: 3,
            decoration: InputDecoration(
              labelText: l10n.forecastNotesField,
              errorText: _fieldErrors['notes'],
              errorMaxLines: 3,
            ),
          ),
          const SizedBox(height: Insets.lg),
          SubmitButton(label: l10n.actionSave, onPressed: _save),
        ],
      ),
    );
  }
}
