import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/files/file_widgets.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/features/accounts/presentation/account_picker.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/gift_register/presentation/family_picker.dart';
import 'package:montra_mobile/features/receipts/presentation/file_actions.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_display.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_filter.dart';
import 'package:montra_mobile/features/transactions/presentation/transaction_picker.dart';

/// Policy references keep the last 4 letters or digits only.
final RegExp policyLabelPattern = RegExp(r'^[A-Za-z0-9]{0,4}$');

/// Opens [child] as a scrollable bottom sheet.
Future<T?> showOwnedSheet<T>(BuildContext context, Widget child) =>
    showModalBottomSheet<T>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (BuildContext sheetContext) => Padding(
        padding: EdgeInsets.only(
          bottom: MediaQuery.viewInsetsOf(sheetContext).bottom,
        ),
        child: child,
      ),
    );

/// The common frame of an item sheet: a heading, the fields and Save.
class OwnedSheetFrame extends StatelessWidget {
  /// Creates the frame.
  const OwnedSheetFrame({
    required this.title,
    required this.formKey,
    required this.children,
    required this.onSave,
    this.saveLabel,
    super.key,
  });

  /// Heading.
  final String title;

  /// The form.
  final GlobalKey<FormState> formKey;

  /// Fields.
  final List<Widget> children;

  /// Validates and pops the result.
  final VoidCallback onSave;

  /// The save button's label.
  final String? saveLabel;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Form(
      key: formKey,
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.lg),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Semantics(
              header: true,
              child: Text(title, style: Theme.of(context).textTheme.titleLarge),
            ),
            const SizedBox(height: Insets.md),
            ...children,
            const SizedBox(height: Insets.md),
            FilledButton(
              onPressed: onSave,
              child: Text(saveLabel ?? l10n.actionSave),
            ),
            TextButton(
              onPressed: () => Navigator.of(context).pop(),
              child: Text(l10n.actionCancel),
            ),
          ],
        ),
      ),
    );
  }
}

/// A labelled row of choice chips.
class ChoiceRow<T> extends StatelessWidget {
  /// Creates the row.
  const ChoiceRow({
    required this.label,
    required this.options,
    required this.selected,
    required this.onSelected,
    super.key,
  });

  /// What is chosen.
  final String label;

  /// Values and their names.
  final List<(T, String)> options;

  /// The chosen value.
  final T selected;

  /// Called with the new value.
  final ValueChanged<T> onSelected;

  @override
  Widget build(BuildContext context) => Semantics(
    container: true,
    label: label,
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        ExcludeSemantics(
          child: Text(label, style: Theme.of(context).textTheme.labelLarge),
        ),
        const SizedBox(height: Insets.xs),
        Wrap(
          spacing: Insets.sm,
          runSpacing: Insets.xs,
          children: <Widget>[
            for (final (T value, String name) in options)
              ChoiceChip(
                label: Text(name),
                selected: selected == value,
                onSelected: (_) => onSelected(value),
              ),
          ],
        ),
      ],
    ),
  );
}

String? _trim(TextEditingController c) {
  final String v = c.text.trim();
  return v.isEmpty ? null : v;
}

int? _int(TextEditingController c) => int.tryParse(c.text.trim());

/// An extended warranty or insurance as typed in the sheet.
typedef CoverageDraft = ({
  String kind,
  String provider,
  String endsOn,
  String? startsOn,
  String? policyRefLabel,
  String? cost,
  String? costCurrency,
  String? costTransactionId,
});

/// Asks for an extended warranty or insurance ([original] to edit one).
Future<CoverageDraft?> showCoverageSheet(
  BuildContext context, {
  required String currency,
  OwnedCoverage? original,
}) => showOwnedSheet<CoverageDraft>(
  context,
  _CoverageSheet(currency: currency, original: original),
);

class _CoverageSheet extends ConsumerStatefulWidget {
  const _CoverageSheet({required this.currency, this.original});

  final String currency;
  final OwnedCoverage? original;

  @override
  ConsumerState<_CoverageSheet> createState() => _CoverageSheetState();
}

class _CoverageSheetState extends ConsumerState<_CoverageSheet> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _provider = TextEditingController();
  final TextEditingController _policy = TextEditingController();
  final TextEditingController _cost = TextEditingController();
  String _kind = 'extended_warranty';
  String? _startsOn;
  String? _endsOn;
  String? _endsError;
  late String _currency = widget.currency;
  String? _transactionId;
  String? _transactionLabel;

  @override
  void initState() {
    super.initState();
    final OwnedCoverage? o = widget.original;
    if (o != null) {
      _kind = o.kind.json;
      _provider.text = o.provider;
      _policy.text = o.policyRefLabel ?? '';
      _startsOn = o.startsOn;
      _endsOn = o.endsOn;
      _transactionId = o.costTransactionId;
      final Money? cost = o.cost;
      if (cost != null) {
        _cost.text = cost.amount;
        _currency = cost.currency;
      }
    }
  }

  @override
  void dispose() {
    _provider.dispose();
    _policy.dispose();
    _cost.dispose();
    super.dispose();
  }

  Future<void> _linkTransaction() async {
    final TransactionDto? tx = await showTransactionPicker(
      context,
      filter: const TransactionFilter(types: <String>{'expense'}),
      title: context.l10n.tioCoverageLinkTx,
    );
    if (tx != null && mounted) {
      setState(() {
        _transactionId = tx.id;
        _transactionLabel = tx.description ?? tx.amount.amount;
      });
    }
  }

  void _save() {
    final AppLocalizations l10n = context.l10n;
    setState(
      () => _endsError = _endsOn == null ? l10n.validationRequired : null,
    );
    if (!(_form.currentState?.validate() ?? false) || _endsOn == null) {
      return;
    }
    String? cost;
    if (_transactionId == null && _cost.text.trim().isNotEmpty) {
      cost = readAmount(
        context,
        ref,
        _cost.text,
        currency: _currency,
        allowZero: true,
      ).value;
      if (cost == null) {
        return;
      }
    }
    Navigator.of(context).pop<CoverageDraft>((
      kind: _kind,
      provider: _provider.text.trim(),
      endsOn: _endsOn!,
      startsOn: _startsOn,
      policyRefLabel: _trim(_policy),
      cost: cost,
      costCurrency: cost == null ? null : _currency,
      costTransactionId: _transactionId,
    ));
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return OwnedSheetFrame(
      title: widget.original == null
          ? l10n.tioCoverageAdd
          : l10n.tioCoverageEdit,
      formKey: _form,
      onSave: _save,
      children: <Widget>[
        ChoiceRow<String>(
          label: l10n.tioCoverageKindLabel,
          options: <(String, String)>[
            ('extended_warranty', l10n.tioCoverageExtended),
            ('insurance', l10n.tioCoverageInsurance),
          ],
          selected: _kind,
          onSelected: (String v) => setState(() => _kind = v),
        ),
        const SizedBox(height: Insets.md),
        TextFormField(
          controller: _provider,
          maxLength: 120,
          decoration: InputDecoration(
            labelText: l10n.tioCoverageProvider,
            counterText: '',
          ),
          validator: (String? v) =>
              (v ?? '').trim().isEmpty ? l10n.validationRequired : null,
        ),
        const SizedBox(height: Insets.md),
        DateSelectorField(
          label: l10n.optionalLabel(l10n.tioCoverageStarts),
          value: _startsOn,
          emptyLabel: l10n.notSetLabel,
          clearable: true,
          firstDate: DateTime(2000),
          lastDate: DateTime(DateTime.now().year + 30),
          onChanged: (String? d) => setState(() => _startsOn = d),
        ),
        const SizedBox(height: Insets.md),
        DateSelectorField(
          label: l10n.tioCoverageEnds,
          value: _endsOn,
          emptyLabel: l10n.notSetLabel,
          errorText: _endsError,
          firstDate: DateTime(2000),
          lastDate: DateTime(DateTime.now().year + 30),
          onChanged: (String? d) => setState(() => _endsOn = d),
        ),
        const SizedBox(height: Insets.md),
        TextFormField(
          controller: _policy,
          maxLength: 4,
          decoration: InputDecoration(
            labelText: l10n.optionalLabel(l10n.tioCoveragePolicyRef),
            helperText: l10n.tioCoveragePolicyHelp,
            helperMaxLines: 3,
          ),
          validator: (String? v) =>
              policyLabelPattern.hasMatch((v ?? '').trim())
              ? null
              : l10n.tioErrMaskedOnly,
        ),
        const SizedBox(height: Insets.md),
        if (_transactionId == null) ...<Widget>[
          SelectorField(
            label: l10n.currencyFieldLabel,
            value: _currency,
            icon: Icons.currency_exchange,
            onTap: () async {
              final String? code = await showCurrencyPicker(
                context,
                selected: _currency,
              );
              if (code != null && mounted) {
                setState(() => _currency = code);
              }
            },
          ),
          const SizedBox(height: Insets.md),
          AmountField(
            controller: _cost,
            label: l10n.optionalLabel(l10n.tioCoverageCost),
            currency: _currency,
            isRequired: false,
            allowZero: true,
          ),
        ],
        SelectorField(
          label: l10n.optionalLabel(l10n.tioCoverageLinkTx),
          value: _transactionId == null
              ? null
              : (_transactionLabel ?? l10n.tioLinkedTransaction),
          placeholder: l10n.tioCoverageLinkTxHelp,
          icon: Icons.link,
          onTap: _linkTransaction,
          onClear: _transactionId == null
              ? null
              : () => setState(() {
                  _transactionId = null;
                  _transactionLabel = null;
                }),
        ),
      ],
    );
  }
}

/// A service schedule as typed in the sheet.
typedef ScheduleDraft = ({
  String label,
  int? everyMonths,
  int? everyUsage,
  String? lastServiceOn,
  int? lastReading,
});

/// Asks for a service schedule ([original] to edit one). [unit] is the
/// item's usage unit (`km` or `hours`), or null when it has none (then a
/// schedule can only be by time).
Future<ScheduleDraft?> showScheduleSheet(
  BuildContext context, {
  String? unit,
  OwnedSchedule? original,
}) => showOwnedSheet<ScheduleDraft>(
  context,
  _ScheduleSheet(unit: unit, original: original),
);

class _ScheduleSheet extends StatefulWidget {
  const _ScheduleSheet({this.unit, this.original});

  final String? unit;
  final OwnedSchedule? original;

  @override
  State<_ScheduleSheet> createState() => _ScheduleSheetState();
}

class _ScheduleSheetState extends State<_ScheduleSheet> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _label = TextEditingController();
  final TextEditingController _months = TextEditingController();
  final TextEditingController _usage = TextEditingController();
  final TextEditingController _lastReading = TextEditingController();
  String? _lastServiceOn;
  String? _error;

  @override
  void initState() {
    super.initState();
    final OwnedSchedule? o = widget.original;
    if (o != null) {
      _label.text = o.label;
      _months.text = o.everyMonths?.toString() ?? '';
      _usage.text = o.everyUsage?.toString() ?? '';
      _lastReading.text = o.lastReading?.toString() ?? '';
      _lastServiceOn = o.lastServiceOn;
    }
  }

  @override
  void dispose() {
    _label.dispose();
    _months.dispose();
    _usage.dispose();
    _lastReading.dispose();
    super.dispose();
  }

  String? _positive(String? v) {
    final String t = (v ?? '').trim();
    if (t.isEmpty) {
      return null;
    }
    final int? n = int.tryParse(t);
    return n == null || n <= 0 ? context.l10n.tioWholeNumber : null;
  }

  void _save() {
    final AppLocalizations l10n = context.l10n;
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final int? months = _int(_months);
    final int? usage = widget.unit == null ? null : _int(_usage);
    if (months == null && usage == null) {
      setState(() => _error = l10n.tioScheduleNeedsEvery);
      return;
    }
    Navigator.of(context).pop<ScheduleDraft>((
      label: _label.text.trim(),
      everyMonths: months,
      everyUsage: usage,
      lastServiceOn: _lastServiceOn,
      lastReading: widget.unit == null ? null : _int(_lastReading),
    ));
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? unit = widget.unit;
    final String unitName = usageUnitLabel(l10n, unit);
    return OwnedSheetFrame(
      title: widget.original == null
          ? l10n.tioScheduleAdd
          : l10n.tioScheduleEdit,
      formKey: _form,
      onSave: _save,
      children: <Widget>[
        TextFormField(
          controller: _label,
          maxLength: 80,
          decoration: InputDecoration(
            labelText: l10n.tioScheduleLabel,
            helperText: l10n.tioScheduleLabelHelp,
            counterText: '',
          ),
          validator: (String? v) =>
              (v ?? '').trim().isEmpty ? l10n.validationRequired : null,
        ),
        const SizedBox(height: Insets.md),
        TextFormField(
          controller: _months,
          keyboardType: TextInputType.number,
          decoration: InputDecoration(
            labelText: l10n.optionalLabel(l10n.tioScheduleEveryMonths),
          ),
          validator: _positive,
        ),
        if (unit != null) ...<Widget>[
          const SizedBox(height: Insets.md),
          TextFormField(
            controller: _usage,
            keyboardType: TextInputType.number,
            decoration: InputDecoration(
              labelText: l10n.optionalLabel(
                l10n.tioScheduleEveryUsage(unitName),
              ),
              helperText: l10n.tioScheduleWhicheverFirst,
              helperMaxLines: 2,
            ),
            validator: _positive,
          ),
        ] else
          Padding(
            padding: const EdgeInsets.only(top: Insets.sm),
            child: Text(
              l10n.tioScheduleNoUnit,
              style: Theme.of(context).textTheme.bodySmall,
            ),
          ),
        if (_error case final String e)
          Padding(
            padding: const EdgeInsets.only(top: Insets.sm),
            child: Text(
              e,
              style: TextStyle(color: Theme.of(context).colorScheme.error),
            ),
          ),
        const SizedBox(height: Insets.md),
        DateSelectorField(
          label: l10n.optionalLabel(l10n.tioScheduleLastService),
          value: _lastServiceOn,
          emptyLabel: l10n.tioSchedulePurchaseDate,
          clearable: true,
          firstDate: DateTime(2000),
          onChanged: (String? d) => setState(() => _lastServiceOn = d),
        ),
        if (unit != null) ...<Widget>[
          const SizedBox(height: Insets.md),
          TextFormField(
            controller: _lastReading,
            keyboardType: TextInputType.number,
            decoration: InputDecoration(
              labelText: l10n.optionalLabel(
                l10n.tioScheduleLastReading(unitName),
              ),
            ),
            validator: _positive,
          ),
        ],
      ],
    );
  }
}

/// How a service's cost is recorded.
enum ServiceCostMode {
  /// No cost.
  none,

  /// A typed amount.
  typed,

  /// One of the user's expenses.
  linked,

  /// A new expense in one of the user's accounts.
  newExpense,
}

/// A service or repair as typed in the sheet.
typedef ServiceDraft = ({
  String kind,
  String? servicedOn,
  String? provider,
  ServiceCostMode costMode,
  String? cost,
  String? costCurrency,
  String? transactionId,
  String? accountId,
  bool underWarranty,
  String? notes,
  int? reading,
  String? scheduleId,
  List<String> jobCardFileIds,
});

/// Asks for a service or repair.
Future<ServiceDraft?> showServiceSheet(
  BuildContext context, {
  required String currency,
  required List<OwnedSchedule> schedules,
  String? unit,
}) => showOwnedSheet<ServiceDraft>(
  context,
  _ServiceSheet(currency: currency, schedules: schedules, unit: unit),
);

class _ServiceSheet extends ConsumerStatefulWidget {
  const _ServiceSheet({
    required this.currency,
    required this.schedules,
    this.unit,
  });

  final String currency;
  final List<OwnedSchedule> schedules;
  final String? unit;

  @override
  ConsumerState<_ServiceSheet> createState() => _ServiceSheetState();
}

class _ServiceSheetState extends ConsumerState<_ServiceSheet> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _provider = TextEditingController();
  final TextEditingController _cost = TextEditingController();
  final TextEditingController _notes = TextEditingController();
  final TextEditingController _reading = TextEditingController();
  String _kind = 'scheduled_service';
  String? _servicedOn;
  ServiceCostMode _mode = ServiceCostMode.none;
  late String _currency = widget.currency;
  String? _transactionId;
  String? _transactionLabel;
  String? _accountId;
  String? _accountName;
  bool _underWarranty = false;
  String? _scheduleId;
  String? _pickError;
  final List<({String id, String name})> _jobCards =
      <({String id, String name})>[];

  @override
  void dispose() {
    _provider.dispose();
    _cost.dispose();
    _notes.dispose();
    _reading.dispose();
    super.dispose();
  }

  Future<void> _pickTransaction() async {
    final TransactionDto? tx = await showTransactionPicker(
      context,
      filter: const TransactionFilter(types: <String>{'expense'}),
      title: context.l10n.tioServiceLinkTx,
    );
    if (tx != null && mounted) {
      setState(() {
        _transactionId = tx.id;
        _transactionLabel = tx.description ?? tx.amount.amount;
      });
    }
  }

  Future<void> _pickAccount() async {
    final AccountDto? a = await showAccountPicker(
      context,
      currency: _currency,
      selectedId: _accountId,
    );
    if (a != null && mounted) {
      setState(() {
        _accountId = a.id;
        _accountName = a.name;
      });
    }
  }

  /// Picks a photo or document of the job card and uploads it (photos
  /// are scaled down and stripped of location and other metadata first).
  Future<void> _addJobCard() async {
    final PickedFile? picked = await pickFileFor(
      context,
      ref,
      purpose: UploadPurpose.ownedItemDocument,
    );
    if (picked == null || !mounted) {
      return;
    }
    final FileDto? file = await uploadWithProgress(
      context,
      file: picked,
      purpose: UploadPurpose.ownedItemDocument,
    );
    if (file == null || !mounted) {
      return;
    }
    final String name = file.originalFilename ?? picked.name;
    setState(
      () => _jobCards.add((
        id: file.id,
        name: name.isEmpty ? context.l10n.tioServiceJobCardUnnamed : name,
      )),
    );
  }

  void _save() {
    final AppLocalizations l10n = context.l10n;
    setState(() => _pickError = null);
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    String? cost;
    if (_mode == ServiceCostMode.typed || _mode == ServiceCostMode.newExpense) {
      cost = readAmount(context, ref, _cost.text, currency: _currency).value;
      if (cost == null) {
        return;
      }
    }
    if (_mode == ServiceCostMode.linked && _transactionId == null ||
        _mode == ServiceCostMode.newExpense && _accountId == null) {
      setState(() => _pickError = l10n.validationRequired);
      return;
    }
    Navigator.of(context).pop<ServiceDraft>((
      kind: _kind,
      servicedOn: _servicedOn,
      provider: _trim(_provider),
      costMode: _mode,
      cost: cost,
      costCurrency: cost == null ? null : _currency,
      transactionId: _mode == ServiceCostMode.linked ? _transactionId : null,
      accountId: _mode == ServiceCostMode.newExpense ? _accountId : null,
      underWarranty: _underWarranty,
      notes: _trim(_notes),
      reading: widget.unit == null ? null : _int(_reading),
      scheduleId: _scheduleId,
      jobCardFileIds: <String>[
        for (final ({String id, String name}) j in _jobCards) j.id,
      ],
    ));
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? unit = widget.unit;
    return OwnedSheetFrame(
      title: l10n.tioServiceAdd,
      formKey: _form,
      onSave: _save,
      children: <Widget>[
        ChoiceRow<String>(
          label: l10n.tioServiceKindLabel,
          options: <(String, String)>[
            for (final String k in const <String>[
              'scheduled_service',
              'repair',
              'part_replacement',
              'cleaning',
            ])
              (k, serviceKindLabel(l10n, k)),
          ],
          selected: _kind,
          onSelected: (String v) => setState(() => _kind = v),
        ),
        const SizedBox(height: Insets.md),
        DateSelectorField(
          label: l10n.tioServiceDate,
          value: _servicedOn,
          emptyLabel: l10n.dateToday,
          firstDate: DateTime(2000),
          onChanged: (String? d) => setState(() => _servicedOn = d),
        ),
        const SizedBox(height: Insets.md),
        TextFormField(
          controller: _provider,
          maxLength: 120,
          decoration: InputDecoration(
            labelText: l10n.optionalLabel(l10n.tioServiceProvider),
            counterText: '',
          ),
        ),
        if (widget.schedules.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          ChoiceRow<String?>(
            label: l10n.tioServiceSchedule,
            options: <(String?, String)>[
              (null, l10n.tioServiceNoSchedule),
              for (final OwnedSchedule s in widget.schedules) (s.id, s.label),
            ],
            selected: _scheduleId,
            onSelected: (String? v) => setState(() => _scheduleId = v),
          ),
        ],
        const SizedBox(height: Insets.md),
        ChoiceRow<ServiceCostMode>(
          label: l10n.tioServiceCostLabel,
          options: <(ServiceCostMode, String)>[
            (ServiceCostMode.none, l10n.tioServiceCostNone),
            (ServiceCostMode.typed, l10n.tioServiceCostTyped),
            (ServiceCostMode.linked, l10n.tioServiceCostLinked),
            (ServiceCostMode.newExpense, l10n.tioServiceCostNew),
          ],
          selected: _mode,
          onSelected: (ServiceCostMode v) => setState(() => _mode = v),
        ),
        if (_mode == ServiceCostMode.typed ||
            _mode == ServiceCostMode.newExpense) ...<Widget>[
          const SizedBox(height: Insets.md),
          SelectorField(
            label: l10n.currencyFieldLabel,
            value: _currency,
            icon: Icons.currency_exchange,
            onTap: () async {
              final String? code = await showCurrencyPicker(
                context,
                selected: _currency,
              );
              if (code != null && mounted) {
                setState(() {
                  _currency = code;
                  _accountId = null;
                  _accountName = null;
                });
              }
            },
          ),
          const SizedBox(height: Insets.md),
          AmountField(
            controller: _cost,
            label: l10n.tioServiceCost,
            currency: _currency,
          ),
        ],
        if (_mode == ServiceCostMode.linked) ...<Widget>[
          const SizedBox(height: Insets.md),
          SelectorField(
            label: l10n.tioServiceLinkTx,
            value: _transactionLabel,
            placeholder: l10n.tioChoose,
            icon: Icons.link,
            errorText: _pickError,
            onTap: _pickTransaction,
          ),
        ],
        if (_mode == ServiceCostMode.newExpense) ...<Widget>[
          const SizedBox(height: Insets.md),
          SelectorField(
            label: l10n.tioServiceAccount,
            value: _accountName,
            placeholder: l10n.tioChoose,
            icon: Icons.account_balance_wallet_outlined,
            errorText: _pickError,
            onTap: _pickAccount,
          ),
        ],
        SwitchListTile(
          contentPadding: EdgeInsets.zero,
          title: Text(l10n.tioServiceUnderWarranty),
          value: _underWarranty,
          onChanged: (bool v) => setState(() => _underWarranty = v),
        ),
        if (unit != null) ...<Widget>[
          TextFormField(
            controller: _reading,
            keyboardType: TextInputType.number,
            decoration: InputDecoration(
              labelText: l10n.optionalLabel(
                l10n.tioReadingLabel(usageUnitLabel(l10n, unit)),
              ),
            ),
          ),
          const SizedBox(height: Insets.md),
        ],
        TextFormField(
          controller: _notes,
          maxLength: 2000,
          minLines: 1,
          maxLines: 4,
          decoration: InputDecoration(
            labelText: l10n.optionalLabel(l10n.tioNotesLabel),
            helperText: l10n.tioNoSecretsHelp,
            helperMaxLines: 2,
            counterText: '',
          ),
        ),
        const SizedBox(height: Insets.sm),
        for (final ({String id, String name}) j in _jobCards)
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const ExcludeSemantics(
              child: Icon(Icons.description_outlined),
            ),
            title: Text(l10n.tioServiceJobCardAttached(j.name)),
            trailing: IconButton(
              tooltip: l10n.tioServiceJobCardRemove(j.name),
              icon: const Icon(Icons.close),
              onPressed: () => setState(() => _jobCards.remove(j)),
            ),
          ),
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: OutlinedButton.icon(
            // The contract takes up to 10 documents per service.
            onPressed: _jobCards.length >= 10 ? null : _addJobCard,
            icon: const Icon(Icons.attach_file),
            label: Text(l10n.tioServiceJobCardAdd),
          ),
        ),
        const SizedBox(height: Insets.xs),
        Text(
          l10n.tioServiceJobCardHelp,
          style: Theme.of(context).textTheme.bodySmall,
        ),
      ],
    );
  }
}

/// Asks for a usage reading in [unit]; returns the reading and its date.
Future<({int reading, String? on})?> showReadingSheet(
  BuildContext context, {
  required String unit,
  int? latest,
}) => showOwnedSheet<({int reading, String? on})>(
  context,
  _ReadingSheet(unit: unit, latest: latest),
);

class _ReadingSheet extends StatefulWidget {
  const _ReadingSheet({required this.unit, this.latest});

  final String unit;
  final int? latest;

  @override
  State<_ReadingSheet> createState() => _ReadingSheetState();
}

class _ReadingSheetState extends State<_ReadingSheet> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _reading = TextEditingController();
  String? _on;

  @override
  void dispose() {
    _reading.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final int? latest = widget.latest;
    return OwnedSheetFrame(
      title: l10n.tioReadingAdd,
      formKey: _form,
      onSave: () {
        if (_form.currentState?.validate() ?? false) {
          Navigator.of(context).pop<({int reading, String? on})>((
            reading: int.parse(_reading.text.trim()),
            on: _on,
          ));
        }
      },
      children: <Widget>[
        TextFormField(
          controller: _reading,
          keyboardType: TextInputType.number,
          autofocus: true,
          decoration: InputDecoration(
            labelText: l10n.tioReadingLabel(usageUnitLabel(l10n, widget.unit)),
            helperText: latest == null
                ? null
                : l10n.tioReadingLatest('$latest'),
          ),
          validator: (String? v) {
            final int? n = int.tryParse((v ?? '').trim());
            return n == null || n < 0 ? l10n.tioWholeNumber : null;
          },
        ),
        const SizedBox(height: Insets.md),
        DateSelectorField(
          label: l10n.tioReadingDate,
          value: _on,
          emptyLabel: l10n.dateToday,
          firstDate: DateTime(2000),
          onChanged: (String? d) => setState(() => _on = d),
        ),
      ],
    );
  }
}

/// A claim as typed in the sheet (log a new one, or change [original]).
typedef ClaimDraft = ({
  String kind,
  String? openedOn,
  String? referenceLabel,
  String? issueDescription,
  String? status,
  String? closedOn,
  String? outcome,
});

/// Logs a claim, or changes [original].
Future<ClaimDraft?> showClaimSheet(
  BuildContext context, {
  OwnedClaim? original,
}) => showOwnedSheet<ClaimDraft>(context, _ClaimSheet(original: original));

class _ClaimSheet extends StatefulWidget {
  const _ClaimSheet({this.original});

  final OwnedClaim? original;

  @override
  State<_ClaimSheet> createState() => _ClaimSheetState();
}

class _ClaimSheetState extends State<_ClaimSheet> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _reference = TextEditingController();
  final TextEditingController _issue = TextEditingController();
  final TextEditingController _outcome = TextEditingController();
  String _kind = 'warranty';
  String? _openedOn;
  String _status = 'open';
  String? _closedOn;

  @override
  void initState() {
    super.initState();
    final OwnedClaim? o = widget.original;
    if (o != null) {
      _kind = o.kind.json;
      _openedOn = o.openedOn;
      _reference.text = o.referenceLabel ?? '';
      _issue.text = o.issueDescription ?? '';
      _outcome.text = o.outcome ?? '';
      _status = o.status.json;
      _closedOn = o.closedOn;
    }
  }

  @override
  void dispose() {
    _reference.dispose();
    _issue.dispose();
    _outcome.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final bool editing = widget.original != null;
    return OwnedSheetFrame(
      title: editing ? l10n.tioClaimUpdate : l10n.tioClaimLog,
      formKey: _form,
      onSave: () {
        if (!(_form.currentState?.validate() ?? false)) {
          return;
        }
        Navigator.of(context).pop<ClaimDraft>((
          kind: _kind,
          openedOn: _openedOn,
          referenceLabel: _trim(_reference),
          issueDescription: _trim(_issue),
          status: editing ? _status : null,
          closedOn: editing ? _closedOn : null,
          outcome: editing ? _trim(_outcome) : null,
        ));
      },
      children: <Widget>[
        if (!editing) ...<Widget>[
          ChoiceRow<String>(
            label: l10n.tioClaimKindLabel,
            options: <(String, String)>[
              ('warranty', l10n.tioClaimKindWarranty),
              ('insurance', l10n.tioClaimKindInsurance),
            ],
            selected: _kind,
            onSelected: (String v) => setState(() => _kind = v),
          ),
          const SizedBox(height: Insets.md),
          DateSelectorField(
            label: l10n.tioClaimOpenedOn,
            value: _openedOn,
            emptyLabel: l10n.dateToday,
            firstDate: DateTime(2000),
            onChanged: (String? d) => setState(() => _openedOn = d),
          ),
          const SizedBox(height: Insets.md),
        ] else ...<Widget>[
          ChoiceRow<String>(
            label: l10n.tioClaimStatusLabel,
            options: <(String, String)>[
              for (final String s in const <String>[
                'open',
                'approved',
                'rejected',
                'repaired',
              ])
                (s, claimStatusLabel(l10n, s)),
            ],
            selected: _status,
            onSelected: (String v) => setState(() => _status = v),
          ),
          const SizedBox(height: Insets.md),
          DateSelectorField(
            label: l10n.optionalLabel(l10n.tioClaimClosedOn),
            value: _closedOn,
            emptyLabel: l10n.notSetLabel,
            clearable: true,
            firstDate: DateTime(2000),
            onChanged: (String? d) => setState(() => _closedOn = d),
          ),
          const SizedBox(height: Insets.md),
        ],
        TextFormField(
          controller: _reference,
          maxLength: 40,
          decoration: InputDecoration(
            labelText: l10n.optionalLabel(l10n.tioClaimReference),
            helperText: l10n.tioNoSecretsHelp,
            helperMaxLines: 2,
            counterText: '',
          ),
        ),
        const SizedBox(height: Insets.md),
        TextFormField(
          controller: _issue,
          maxLength: 2000,
          minLines: 2,
          maxLines: 5,
          decoration: InputDecoration(
            labelText: l10n.optionalLabel(l10n.tioClaimIssue),
            counterText: '',
          ),
        ),
        if (editing) ...<Widget>[
          const SizedBox(height: Insets.md),
          TextFormField(
            controller: _outcome,
            maxLength: 500,
            decoration: InputDecoration(
              labelText: l10n.optionalLabel(l10n.tioClaimOutcome),
              counterText: '',
            ),
          ),
        ],
      ],
    );
  }
}

/// The replacement item a claim ended with.
typedef ReplacementDraft = ({
  String? name,
  String? model,
  String? serialNumber,
  String? receivedOn,
  String? outcome,
});

/// Asks for the replacement's details (the warranty carries over).
Future<ReplacementDraft?> showReplacementSheet(
  BuildContext context, {
  required String itemName,
}) => showOwnedSheet<ReplacementDraft>(
  context,
  _ReplacementSheet(itemName: itemName),
);

class _ReplacementSheet extends StatefulWidget {
  const _ReplacementSheet({required this.itemName});

  final String itemName;

  @override
  State<_ReplacementSheet> createState() => _ReplacementSheetState();
}

class _ReplacementSheetState extends State<_ReplacementSheet> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late final TextEditingController _name = TextEditingController(
    text: widget.itemName,
  );
  final TextEditingController _model = TextEditingController();
  final TextEditingController _serial = TextEditingController();
  final TextEditingController _outcome = TextEditingController();
  String? _receivedOn;

  @override
  void dispose() {
    _name.dispose();
    _model.dispose();
    _serial.dispose();
    _outcome.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return OwnedSheetFrame(
      title: l10n.tioReplacementTitle,
      formKey: _form,
      saveLabel: l10n.tioReplacementSave,
      onSave: () {
        if (!(_form.currentState?.validate() ?? false)) {
          return;
        }
        Navigator.of(context).pop<ReplacementDraft>((
          name: _trim(_name),
          model: _trim(_model),
          serialNumber: _trim(_serial),
          receivedOn: _receivedOn,
          outcome: _trim(_outcome),
        ));
      },
      children: <Widget>[
        Text(l10n.tioReplacementHelp),
        const SizedBox(height: Insets.md),
        TextFormField(
          controller: _name,
          maxLength: 120,
          decoration: InputDecoration(
            labelText: l10n.tioNameLabel,
            counterText: '',
          ),
          validator: (String? v) =>
              (v ?? '').trim().isEmpty ? l10n.validationRequired : null,
        ),
        const SizedBox(height: Insets.md),
        TextFormField(
          controller: _model,
          maxLength: 80,
          decoration: InputDecoration(
            labelText: l10n.optionalLabel(l10n.tioModelLabel),
            counterText: '',
          ),
        ),
        const SizedBox(height: Insets.md),
        TextFormField(
          controller: _serial,
          maxLength: 80,
          decoration: InputDecoration(
            labelText: l10n.optionalLabel(l10n.tioSerialLabel),
            counterText: '',
          ),
        ),
        const SizedBox(height: Insets.md),
        DateSelectorField(
          label: l10n.tioReplacementReceived,
          value: _receivedOn,
          emptyLabel: l10n.dateToday,
          firstDate: DateTime(2000),
          onChanged: (String? d) => setState(() => _receivedOn = d),
        ),
        const SizedBox(height: Insets.md),
        TextFormField(
          controller: _outcome,
          maxLength: 500,
          decoration: InputDecoration(
            labelText: l10n.optionalLabel(l10n.tioClaimOutcome),
            counterText: '',
          ),
        ),
      ],
    );
  }
}

/// How a sale is recorded in the user's money.
enum SaleIncomeMode {
  /// Not recorded.
  none,

  /// A new income ("Sale of personal items") in an account.
  newIncome,

  /// One of the user's incomes.
  linked,
}

/// The end of an item's life as typed in the sheet.
typedef EndDraft = ({
  String kind,
  String? on,
  String? salePrice,
  String? saleCurrency,
  String? buyerLabel,
  String? accountId,
  String? incomeTransactionId,
  String? notes,
  String? insuranceClaimId,
  EndGiftDraft? gift,
});

/// A given-away item recorded as a gift given in the user's own Gift
/// Register: a family card ([familyId]) or a typed name, the estimated
/// value in the item's currency and an optional note.
typedef EndGiftDraft = ({
  String? familyId,
  String familyName,
  String estimatedValue,
  String? note,
});

/// Asks how the item's life ended. [claims] are the item's insurance
/// claims a loss or theft can point at; [price] (the purchase price)
/// pre-fills a gift's estimated value.
Future<EndDraft?> showEndSheet(
  BuildContext context, {
  required String currency,
  required List<OwnedClaim> claims,
  String? price,
}) => showOwnedSheet<EndDraft>(
  context,
  _EndSheet(currency: currency, claims: claims, price: price),
);

class _EndSheet extends ConsumerStatefulWidget {
  const _EndSheet({required this.currency, required this.claims, this.price});

  final String currency;
  final List<OwnedClaim> claims;
  final String? price;

  @override
  ConsumerState<_EndSheet> createState() => _EndSheetState();
}

class _EndSheetState extends ConsumerState<_EndSheet> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _price = TextEditingController();
  final TextEditingController _buyer = TextEditingController();
  final TextEditingController _notes = TextEditingController();
  late final TextEditingController _giftValue = TextEditingController(
    text: widget.price,
  );
  final TextEditingController _giftNote = TextEditingController();
  bool _recordGift = false;
  FamilyChoice? _family;
  String? _familyError;
  String _kind = 'sold';
  String? _on;
  SaleIncomeMode _income = SaleIncomeMode.none;
  String? _accountId;
  String? _accountName;
  String? _incomeId;
  String? _incomeLabel;
  String? _claimId;
  String? _pickError;

  @override
  void dispose() {
    _price.dispose();
    _buyer.dispose();
    _notes.dispose();
    _giftValue.dispose();
    _giftNote.dispose();
    super.dispose();
  }

  void _save() {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _pickError = null;
      _familyError = null;
    });
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final bool sold = _kind == 'sold';
    final bool gift = _kind == 'given_away' && _recordGift;
    String? giftValue;
    if (gift) {
      if (_family == null) {
        setState(() => _familyError = l10n.tioErrGiftFamily);
        return;
      }
      giftValue = readAmount(
        context,
        ref,
        _giftValue.text,
        currency: widget.currency,
      ).value;
      if (giftValue == null) {
        return;
      }
    }
    String? price;
    if (sold) {
      price = readAmount(
        context,
        ref,
        _price.text,
        currency: widget.currency,
        allowZero: true,
      ).value;
      if (price == null) {
        return;
      }
      if (_income == SaleIncomeMode.newIncome && _accountId == null ||
          _income == SaleIncomeMode.linked && _incomeId == null) {
        setState(() => _pickError = l10n.validationRequired);
        return;
      }
    }
    Navigator.of(context).pop<EndDraft>((
      kind: _kind,
      on: _on,
      salePrice: price,
      saleCurrency: sold ? widget.currency : null,
      buyerLabel: sold ? _trim(_buyer) : null,
      accountId: sold && _income == SaleIncomeMode.newIncome
          ? _accountId
          : null,
      incomeTransactionId: sold && _income == SaleIncomeMode.linked
          ? _incomeId
          : null,
      notes: sold ? null : _trim(_notes),
      insuranceClaimId: _kind == 'lost' || _kind == 'stolen' ? _claimId : null,
      gift: gift
          ? (
              familyId: _family!.id,
              familyName: _family!.name,
              estimatedValue: giftValue!,
              note: _trim(_giftNote),
            )
          : null,
    ));
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final bool sold = _kind == 'sold';
    final List<OwnedClaim> insurance = <OwnedClaim>[
      for (final OwnedClaim c in widget.claims)
        if (c.kind.json == 'insurance') c,
    ];
    return OwnedSheetFrame(
      title: l10n.tioEndTitle,
      formKey: _form,
      saveLabel: l10n.tioEndSave,
      onSave: _save,
      children: <Widget>[
        Text(l10n.tioEndHelp),
        const SizedBox(height: Insets.md),
        ChoiceRow<String>(
          label: l10n.tioEndKindLabel,
          options: <(String, String)>[
            for (final String k in const <String>[
              'sold',
              'given_away',
              'discarded',
              'lost',
              'stolen',
            ])
              (k, disposalKindLabel(l10n, k)),
          ],
          selected: _kind,
          onSelected: (String v) => setState(() => _kind = v),
        ),
        const SizedBox(height: Insets.md),
        DateSelectorField(
          label: l10n.tioEndDate,
          value: _on,
          emptyLabel: l10n.dateToday,
          firstDate: DateTime(2000),
          onChanged: (String? d) => setState(() => _on = d),
        ),
        const SizedBox(height: Insets.md),
        if (sold) ...<Widget>[
          AmountField(
            controller: _price,
            label: l10n.tioEndSalePrice,
            currency: widget.currency,
            allowZero: true,
          ),
          const SizedBox(height: Insets.md),
          TextFormField(
            controller: _buyer,
            maxLength: 120,
            decoration: InputDecoration(
              labelText: l10n.optionalLabel(l10n.tioEndBuyer),
              counterText: '',
            ),
          ),
          const SizedBox(height: Insets.md),
          ChoiceRow<SaleIncomeMode>(
            label: l10n.tioEndIncomeLabel,
            options: <(SaleIncomeMode, String)>[
              (SaleIncomeMode.none, l10n.tioEndIncomeNone),
              (SaleIncomeMode.newIncome, l10n.tioEndIncomeNew),
              (SaleIncomeMode.linked, l10n.tioEndIncomeLinked),
            ],
            selected: _income,
            onSelected: (SaleIncomeMode v) => setState(() => _income = v),
          ),
          if (_income == SaleIncomeMode.newIncome) ...<Widget>[
            const SizedBox(height: Insets.md),
            SelectorField(
              label: l10n.tioServiceAccount,
              value: _accountName,
              placeholder: l10n.tioChoose,
              icon: Icons.account_balance_wallet_outlined,
              errorText: _pickError,
              onTap: () async {
                final AccountDto? a = await showAccountPicker(
                  context,
                  currency: widget.currency,
                  selectedId: _accountId,
                );
                if (a != null && mounted) {
                  setState(() {
                    _accountId = a.id;
                    _accountName = a.name;
                  });
                }
              },
            ),
          ],
          if (_income == SaleIncomeMode.linked) ...<Widget>[
            const SizedBox(height: Insets.md),
            SelectorField(
              label: l10n.tioEndIncomeLinked,
              value: _incomeLabel,
              placeholder: l10n.tioChoose,
              icon: Icons.link,
              errorText: _pickError,
              onTap: () async {
                final TransactionDto? tx = await showTransactionPicker(
                  context,
                  filter: TransactionFilter(
                    types: const <String>{'income'},
                    currency: widget.currency,
                  ),
                  title: l10n.tioEndIncomeLinked,
                );
                if (tx != null && mounted) {
                  setState(() {
                    _incomeId = tx.id;
                    _incomeLabel = tx.description ?? tx.amount.amount;
                  });
                }
              },
            ),
          ],
        ] else ...<Widget>[
          TextFormField(
            controller: _notes,
            maxLength: 2000,
            minLines: 1,
            maxLines: 4,
            decoration: InputDecoration(
              labelText: l10n.optionalLabel(l10n.tioNotesLabel),
              helperText: l10n.tioNoSecretsHelp,
              helperMaxLines: 2,
              counterText: '',
            ),
          ),
          if ((_kind == 'lost' || _kind == 'stolen') &&
              insurance.isNotEmpty) ...<Widget>[
            const SizedBox(height: Insets.md),
            ChoiceRow<String?>(
              label: l10n.tioEndInsuranceClaim,
              options: <(String?, String)>[
                (null, l10n.tioEndNoClaim),
                for (final OwnedClaim c in insurance)
                  (c.id, c.referenceLabel ?? c.openedOn),
              ],
              selected: _claimId,
              onSelected: (String? v) => setState(() => _claimId = v),
            ),
          ],
          if (_kind == 'given_away') ...<Widget>[
            const SizedBox(height: Insets.sm),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              value: _recordGift,
              title: Text(l10n.tioEndRecordGift),
              subtitle: Text(l10n.tioEndRecordGiftHelp),
              onChanged: (bool v) => setState(() => _recordGift = v),
            ),
            if (_recordGift) ...<Widget>[
              const SizedBox(height: Insets.sm),
              SelectorField(
                label: l10n.tioEndGiftFamily,
                value: _family?.name,
                placeholder: l10n.tioChoose,
                icon: Icons.family_restroom,
                errorText: _familyError,
                onTap: () async {
                  final FamilyChoice? f = await showGiftFamilyPicker(
                    context,
                    ownRegister: true,
                  );
                  if (f != null && mounted) {
                    setState(() {
                      _family = f;
                      _familyError = null;
                    });
                  }
                },
              ),
              const SizedBox(height: Insets.md),
              AmountField(
                controller: _giftValue,
                label: l10n.tioEndGiftValue,
                helperText: l10n.tioEndGiftValueHelp,
                currency: widget.currency,
              ),
              const SizedBox(height: Insets.md),
              TextFormField(
                controller: _giftNote,
                maxLength: 500,
                minLines: 1,
                maxLines: 3,
                decoration: InputDecoration(
                  labelText: l10n.optionalLabel(l10n.tioEndGiftNote),
                  helperText: l10n.tioNoSecretsHelp,
                  helperMaxLines: 2,
                  counterText: '',
                ),
              ),
            ],
          ],
        ],
      ],
    );
  }
}

/// Asks which kind of document to add, then picks and uploads it (photos
/// are scaled down and stripped of location and other metadata first).
/// Returns the ready file and its kind, or null.
Future<({String fileId, String kind})?> pickOwnedDocument(
  BuildContext context,
  WidgetRef ref,
) async {
  final AppLocalizations l10n = context.l10n;
  final String? kind = await showOwnedSheet<String>(
    context,
    Builder(
      builder: (BuildContext sheetContext) => SingleChildScrollView(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Semantics(
                header: true,
                child: Text(
                  l10n.tioDocAdd,
                  style: Theme.of(sheetContext).textTheme.titleLarge,
                ),
              ),
            ),
            for (final String k in const <String>[
              'photo',
              'invoice',
              'warranty_card',
              'job_card',
              'other',
            ])
              ListTile(
                leading: Icon(documentKindIcon(k)),
                title: Text(documentKindLabel(l10n, k)),
                onTap: () => Navigator.of(sheetContext).pop(k),
              ),
            const SizedBox(height: Insets.md),
          ],
        ),
      ),
    ),
  );
  if (kind == null || !context.mounted) {
    return null;
  }
  final UploadPurpose purpose = kind == 'photo'
      ? UploadPurpose.ownedItemPhoto
      : UploadPurpose.ownedItemDocument;
  final PickedFile? picked = await pickFileFor(context, ref, purpose: purpose);
  if (picked == null || !context.mounted) {
    return null;
  }
  // The uploader prepares photos first: scaled down, re-encoded and
  // stripped of location and other metadata.
  final FileDto? file = await uploadWithProgress(
    context,
    file: picked,
    purpose: purpose,
  );
  if (file == null) {
    return null;
  }
  return (fileId: file.id, kind: kind);
}
