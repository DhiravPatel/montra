import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/files/file_widgets.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/receipts/presentation/file_actions.dart';
import 'package:montra_mobile/features/tax_saver/application/tax_saver_providers.dart';
import 'package:montra_mobile/features/tax_saver/data/tax_saver_api.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_codes.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_display.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_saver_widgets.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_filter.dart';
import 'package:montra_mobile/features/transactions/presentation/transaction_picker.dart';

/// JSON member -> form field, for server errors.
const Map<String, String> _fieldMap = <String, String>{
  'category': 'category',
  'description': 'description',
  'amount': 'amount',
  'date': 'date',
  'checkup_for': 'checkup_for',
  'donation_eligibility': 'eligibility',
  'reference_last4': 'reference',
  'notes': 'notes',
  'transaction_id': 'transaction',
  'proof_file_ids': 'proofs',
};

/// The most proofs an entry can have.
const int _maxProofs = 10;

/// Adds an entry to a financial year (by hand, or from a transaction) or
/// edits one ([entryId]). Never asks for a PAN or Aadhaar: a reference
/// keeps only its last 4 letters or digits. Shows the year's FY, Act,
/// disclaimer and review status; a locked year cannot change.
class TaxEntryFormScreen extends ConsumerWidget {
  /// Creates the form: a new entry of [year] (optionally in [category]),
  /// or the edit form of [entryId].
  const TaxEntryFormScreen({
    this.year,
    this.category,
    this.entryId,
    this.transactionId,
    this.transactionLabel,
    super.key,
  }) : assert(year != null || entryId != null, 'a year or an entry');

  /// The financial year's start year (new entries).
  final int? year;

  /// The category to start with (new entries).
  final String? category;

  /// The entry to edit.
  final String? entryId;

  /// A new entry from this transaction (for example a premium paid in
  /// Insurance); nothing is added until the form is saved.
  final String? transactionId;

  /// How the form shows [transactionId].
  final String? transactionLabel;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String? id = entryId;
    if (id != null) {
      final AsyncValue<TaxEntryDetail> entry = ref.watch(taxEntryProvider(id));
      return Scaffold(
        appBar: AppBar(title: Text(l10n.taxEntryEditTitle)),
        body: TaxAsyncView<TaxEntryDetail>(
          value: entry,
          onRetry: () => ref.invalidate(taxEntryProvider(id)),
          loadingLabel: l10n.taxLoading,
          data: (TaxEntryDetail e) => _EntryForm(
            key: ValueKey<String>('${e.id}/${e.version}'),
            year: e.startYear,
            limits: e.limits,
            locked: e.yearLocked || e.removed,
            entry: e,
          ),
        ),
      );
    }
    final int y = year!;
    final AsyncValue<TaxYearOverview> overview = ref.watch(taxYearProvider(y));
    return Scaffold(
      appBar: AppBar(title: Text(l10n.taxEntryNewTitle)),
      body: TaxAsyncView<TaxYearOverview>(
        value: overview,
        onRetry: () => ref.invalidate(taxYearProvider(y)),
        loadingLabel: l10n.taxLoading,
        data: (TaxYearOverview o) => _EntryForm(
          year: y,
          limits: o.limits,
          locked: o.locked,
          initialCategory: category,
          initialTransactionId: transactionId,
          initialTransactionLabel: transactionLabel,
        ),
      ),
    );
  }
}

class _EntryForm extends ConsumerStatefulWidget {
  const _EntryForm({
    required this.year,
    required this.limits,
    required this.locked,
    this.entry,
    this.initialCategory,
    this.initialTransactionId,
    this.initialTransactionLabel,
    super.key,
  });

  final int year;
  final TaxLimitsInfo limits;
  final bool locked;
  final TaxEntryDetail? entry;
  final String? initialCategory;
  final String? initialTransactionId;
  final String? initialTransactionLabel;

  @override
  ConsumerState<_EntryForm> createState() => _EntryFormState();
}

class _EntryFormState extends ConsumerState<_EntryForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late final TextEditingController _description = TextEditingController(
    text: widget.entry?.description ?? '',
  );
  late final TextEditingController _amount = TextEditingController(
    text: widget.entry?.amount.amount ?? '',
  );
  late final TextEditingController _reference = TextEditingController(
    text: widget.entry?.referenceLast4 ?? '',
  );
  late final TextEditingController _notes = TextEditingController(
    text: widget.entry?.notes ?? '',
  );
  late String? _category =
      widget.entry?.category.json ??
      (taxCategories.contains(widget.initialCategory)
          ? widget.initialCategory
          : null);
  late String? _date = widget.entry?.date;
  late String? _checkupFor = widget.entry?.checkupFor?.json;
  late int? _eligibility = widget.entry?.donationEligibility;
  late bool _fromTransaction =
      widget.entry?.source == TaxEntryDetailSource.transaction ||
      (widget.entry == null && widget.initialTransactionId != null);
  late String? _transactionId = widget.entry == null
      ? widget.initialTransactionId
      : null;
  late String? _transactionLabel = widget.entry == null
      ? widget.initialTransactionLabel
      : null;
  final List<({String id, String name})> _proofs =
      <({String id, String name})>[];
  ServerFormErrors _errors = ServerFormErrors.none;
  String? _localError;
  bool _saving = false;
  final String _key = Idempotency.generateKey();

  bool get _editing => widget.entry != null;

  @override
  void dispose() {
    _description.dispose();
    _amount.dispose();
    _reference.dispose();
    _notes.dispose();
    super.dispose();
  }

  String? _trim(TextEditingController c) {
    final String v = c.text.trim();
    return v.isEmpty ? null : v;
  }

  Future<void> _pickTransaction() async {
    final AppLocalizations l10n = context.l10n;
    final TransactionDto? tx = await showTransactionPicker(
      context,
      filter: TransactionFilter(
        types: <String>{
          if (_category == taxSavingsInterestCategory) 'income' else 'expense',
        },
        currency: taxCurrency,
        from: LocalDates.format(taxYearStart(widget.year)),
        to: LocalDates.format(taxYearEnd(widget.year)),
      ),
      title: l10n.taxPickTransaction,
    );
    if (tx != null && mounted) {
      final String locale = Localizations.localeOf(context).toString();
      setState(() {
        _transactionId = tx.id;
        _transactionLabel = <String>[
          tx.description ?? tx.merchant?.name ?? l10n.taxFromTransaction,
          LocalDates.display(tx.localDate, locale: locale),
          formatMoneyText(tx.amount, locale),
        ].join(' · ');
      });
    }
  }

  Future<void> _addProof() async {
    final PickedFile? picked = await pickFileFor(
      context,
      ref,
      purpose: UploadPurpose.taxProof,
    );
    if (picked == null || !mounted) {
      return;
    }
    final FileDto? file = await uploadWithProgress(
      context,
      file: picked,
      purpose: UploadPurpose.taxProof,
    );
    if (file == null || !mounted) {
      return;
    }
    final String name = file.originalFilename ?? picked.name;
    setState(() => _proofs.add((id: file.id, name: name)));
  }

  String? _validateLocal(AppLocalizations l10n) {
    if (_category == null) {
      return l10n.taxCategoryRequired;
    }
    final bool tx = _fromTransaction;
    if (!_editing && tx && _transactionId == null) {
      return l10n.taxTransactionRequired;
    }
    if (!tx && _date == null) {
      return l10n.taxDateRequired;
    }
    if (_category == taxCheckupCategory && _checkupFor == null) {
      return l10n.taxCheckupForRequired;
    }
    if (_category == taxDonationsCategory && _eligibility == null) {
      return l10n.taxEligibilityRequired;
    }
    return null;
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _errors = ServerFormErrors.none;
      _localError = null;
    });
    final bool valid = _form.currentState?.validate() ?? false;
    final String? local = _validateLocal(l10n);
    if (!valid || local != null) {
      setState(() => _localError = local);
      return;
    }
    final String? amount = _amount.text.trim().isEmpty
        ? null
        : readAmount(context, ref, _amount.text, currency: taxCurrency).value;
    final String category = _category!;
    final String? checkup = category == taxCheckupCategory ? _checkupFor : null;
    final int? eligibility = category == taxDonationsCategory
        ? _eligibility
        : null;
    setState(() => _saving = true);
    try {
      final TaxEntryDetail entry = widget.entry == null
          ? await ref
                .read(taxSaverApiProvider)
                .createEntry(
                  widget.year,
                  TaxEntryInput(
                    category: TaxEntryInputCategory.fromJson(category),
                    description: _trim(_description),
                    amount: amount,
                    date: _fromTransaction ? null : _date,
                    transactionId: _fromTransaction ? _transactionId : null,
                    checkupFor: checkup == null
                        ? null
                        : TaxEntryInputCheckupFor.fromJson(checkup),
                    donationEligibility: eligibility,
                    referenceLast4: _trim(_reference),
                    notes: _trim(_notes),
                    proofFileIds: _proofs.isEmpty
                        ? null
                        : <String>[
                            for (final ({String id, String name}) p in _proofs)
                              p.id,
                          ],
                  ),
                  key: _key,
                )
          : await ref
                .read(taxEntryProvider(widget.entry!.id).notifier)
                .save(
                  (int version) => TaxEntryUpdate(
                    version: version,
                    category: TaxEntryUpdateCategory.fromJson(category),
                    description: _description.text.trim(),
                    amount: amount ?? widget.entry!.amount.amount,
                    date: _fromTransaction ? null : _date,
                    checkupFor: checkup == null
                        ? null
                        : TaxEntryUpdateCheckupFor.fromJson(checkup),
                    donationEligibility: eligibility,
                    referenceLast4: _trim(_reference),
                    notes: _trim(_notes),
                  ),
                );
      ref.read(taxSaverRevisionProvider.notifier).bump();
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.taxEntrySaved);
      if (_editing) {
        context.pop();
      } else {
        context.pushReplacement(AppRoutes.taxSaverEntry(entry.id));
      }
    } on Object catch (e) {
      if (isTaxStale(e)) {
        // The form is out of date (a stale version, or the year was locked
        // or the entry removed elsewhere): read it again, which rebuilds
        // the form with the latest values or the locked state, and say so
        // in a snack bar, which outlives the rebuilt form.
        final ScaffoldMessengerState? messenger = ScaffoldMessenger.maybeOf(
          context,
        );
        final String message = taxError(l10n, e);
        final TaxEntryDetail? entry = widget.entry;
        if (entry != null) {
          await ref.read(taxEntryProvider(entry.id).notifier).reload();
        } else {
          ref.invalidate(taxYearProvider(widget.year));
        }
        messenger
          ?..hideCurrentSnackBar()
          ..showSnackBar(SnackBar(content: Text(message)));
        return;
      }
      if (mounted) {
        setState(() => _errors = taxFormErrors(l10n, e, fieldMap: _fieldMap));
      }
    } finally {
      if (mounted) {
        setState(() => _saving = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final String from = LocalDates.display(
      LocalDates.format(taxYearStart(widget.year)),
      locale: locale,
    );
    final String to = LocalDates.display(
      LocalDates.format(taxYearEnd(widget.year)),
      locale: locale,
    );
    final String? general = _localError ?? _errors.general;
    return Form(
      key: _form,
      child: ListView(
        padding: const EdgeInsets.only(bottom: Insets.xl),
        children: <Widget>[
          TaxLimitsHeader(limits: widget.limits),
          if (widget.entry?.removed ?? false)
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: NoticeBanner(message: l10n.taxErrEntryRemoved),
            )
          else if (widget.locked)
            const TaxLockedNotice()
          else
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: <Widget>[
                  if (general != null)
                    Padding(
                      padding: const EdgeInsets.only(bottom: Insets.sm),
                      child: Semantics(
                        liveRegion: true,
                        child: NoticeBanner(
                          message: general,
                          tone: NoticeTone.error,
                          requestId: _errors.requestId,
                        ),
                      ),
                    ),
                  DropdownButtonFormField<String>(
                    initialValue: _category,
                    isExpanded: true,
                    decoration: InputDecoration(
                      labelText: l10n.taxFieldCategory,
                      errorText: _errors['category'],
                    ),
                    items: <DropdownMenuItem<String>>[
                      for (final String c in taxCategories)
                        DropdownMenuItem<String>(
                          value: c,
                          child: Text(taxCategoryLabel(l10n, c)),
                        ),
                    ],
                    onChanged: (String? v) => setState(() => _category = v),
                  ),
                  const SizedBox(height: Insets.sm),
                  if (!_editing)
                    SwitchListTile(
                      contentPadding: EdgeInsets.zero,
                      value: _fromTransaction,
                      title: Text(l10n.taxFromTransaction),
                      subtitle: Text(l10n.taxFromTransactionHint),
                      onChanged: (bool v) => setState(() {
                        _fromTransaction = v;
                        if (!v) {
                          _transactionId = null;
                          _transactionLabel = null;
                        }
                      }),
                    )
                  else if (_fromTransaction)
                    Text(l10n.taxFromTransactionKept),
                  if (_fromTransaction && !_editing)
                    SelectorField(
                      label: l10n.taxPickTransaction,
                      icon: Icons.receipt_long_outlined,
                      value: _transactionLabel,
                      errorText: _errors['transaction'],
                      onTap: _pickTransaction,
                    ),
                  TextFormField(
                    controller: _description,
                    maxLength: 200,
                    decoration: InputDecoration(
                      labelText: l10n.taxFieldDescription,
                      helperText: _fromTransaction && !_editing
                          ? l10n.taxFieldDescriptionFromTx
                          : null,
                      errorText: _errors['description'],
                    ),
                    validator: (String? v) =>
                        (_fromTransaction && !_editing) ||
                            (v ?? '').trim().isNotEmpty
                        ? null
                        : l10n.taxDescriptionRequired,
                  ),
                  AmountField(
                    controller: _amount,
                    label: l10n.taxFieldAmount,
                    currency: taxCurrency,
                    isRequired: !(_fromTransaction && !_editing),
                    helperText: _fromTransaction && !_editing
                        ? l10n.taxFieldAmountFromTx
                        : null,
                    errorText: _errors['amount'],
                  ),
                  const SizedBox(height: Insets.sm),
                  if (!_fromTransaction)
                    DateSelectorField(
                      label: l10n.taxFieldDate,
                      value: _date,
                      firstDate: taxYearStart(widget.year),
                      lastDate: taxYearEnd(widget.year),
                      helperText: l10n.taxDateBetween(from, to),
                      errorText: _errors['date'],
                      onChanged: (String? v) => setState(() => _date = v),
                    ),
                  if (_category == taxCheckupCategory) ...<Widget>[
                    const SizedBox(height: Insets.sm),
                    _Choice<String>(
                      label: l10n.taxFieldCheckupFor,
                      value: _checkupFor,
                      errorText: _errors['checkup_for'],
                      options: <(String, String)>[
                        ('self_family', l10n.taxCheckupSelf),
                        ('parents', l10n.taxCheckupParents),
                      ],
                      onChanged: (String v) => setState(() => _checkupFor = v),
                    ),
                  ],
                  if (_category == taxDonationsCategory) ...<Widget>[
                    const SizedBox(height: Insets.sm),
                    _Choice<int>(
                      label: l10n.taxFieldEligibility,
                      value: _eligibility,
                      errorText: _errors['eligibility'],
                      options: <(int, String)>[
                        (100, l10n.taxEligibility100),
                        (50, l10n.taxEligibility50),
                      ],
                      onChanged: (int v) => setState(() => _eligibility = v),
                    ),
                    Text(
                      l10n.taxDonationNote,
                      style: theme.textTheme.bodySmall,
                    ),
                  ],
                  if (_category == 'rent_paid')
                    Padding(
                      padding: const EdgeInsets.only(top: Insets.sm),
                      child: Text(l10n.taxRentTrackedOnly),
                    ),
                  const SizedBox(height: Insets.sm),
                  TextFormField(
                    controller: _reference,
                    maxLength: 4,
                    autocorrect: false,
                    enableSuggestions: false,
                    decoration: InputDecoration(
                      labelText: l10n.taxFieldReference,
                      helperText: l10n.taxFieldReferenceHint,
                      helperMaxLines: 3,
                      errorText: _errors['reference'],
                    ),
                    validator: (String? v) {
                      final String t = (v ?? '').trim();
                      return t.isEmpty ||
                              RegExp(r'^[A-Za-z0-9]{1,4}$').hasMatch(t)
                          ? null
                          : l10n.taxErrMaskedOnly;
                    },
                  ),
                  TextFormField(
                    controller: _notes,
                    maxLength: 1000,
                    maxLines: 3,
                    decoration: InputDecoration(
                      labelText: l10n.taxFieldNotes,
                      helperText: l10n.taxFieldNotesHint,
                      helperMaxLines: 3,
                      errorText: _errors['notes'],
                    ),
                  ),
                  if (!_editing) ...<Widget>[
                    const SizedBox(height: Insets.sm),
                    Text(
                      l10n.taxProofsTitle,
                      style: theme.textTheme.titleSmall,
                    ),
                    Text(
                      acceptedFilesText(l10n, UploadPurpose.taxProof),
                      style: theme.textTheme.bodySmall,
                    ),
                    for (final ({String id, String name}) p in _proofs)
                      ListTile(
                        contentPadding: EdgeInsets.zero,
                        leading: const Icon(Icons.attach_file),
                        title: Text(
                          p.name.isEmpty ? l10n.taxProofUnnamed : p.name,
                        ),
                        trailing: IconButton(
                          tooltip: l10n.taxProofRemoveNamed(p.name),
                          icon: const Icon(Icons.close),
                          onPressed: () => setState(() => _proofs.remove(p)),
                        ),
                      ),
                    if (_errors['proofs'] != null)
                      Text(
                        _errors['proofs']!,
                        style: TextStyle(color: theme.colorScheme.error),
                      ),
                    Align(
                      alignment: AlignmentDirectional.centerStart,
                      child: OutlinedButton.icon(
                        onPressed: _proofs.length >= _maxProofs
                            ? null
                            : _addProof,
                        icon: const Icon(Icons.upload_file_outlined),
                        label: Text(l10n.taxAddProof),
                      ),
                    ),
                  ],
                  const SizedBox(height: Insets.md),
                  SubmitButton(
                    label: l10n.taxSaveEntry,
                    busy: _saving,
                    onPressed: _saving ? null : _save,
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}

/// A labelled single choice as chips (wraps at 200 % text).
class _Choice<T> extends StatelessWidget {
  const _Choice({
    required this.label,
    required this.value,
    required this.options,
    required this.onChanged,
    this.errorText,
  });

  final String label;
  final T? value;
  final List<(T, String)> options;
  final ValueChanged<T> onChanged;
  final String? errorText;

  @override
  Widget build(BuildContext context) {
    final ThemeData theme = Theme.of(context);
    return Semantics(
      container: true,
      label: label,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(label, style: theme.textTheme.bodyMedium),
          const SizedBox(height: Insets.xs),
          Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            children: <Widget>[
              for (final (T v, String text) in options)
                ChoiceChip(
                  label: Text(text),
                  selected: value == v,
                  onSelected: (_) => onChanged(v),
                ),
            ],
          ),
          if (errorText != null)
            Text(errorText!, style: TextStyle(color: theme.colorScheme.error)),
        ],
      ),
    );
  }
}
