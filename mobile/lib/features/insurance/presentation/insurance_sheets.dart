import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/api/partial_patch.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/features/accounts/application/accounts_providers.dart';
import 'package:montra_mobile/features/insurance/application/insurance_providers.dart';
import 'package:montra_mobile/features/insurance/data/insurance_api.dart';
import 'package:montra_mobile/features/insurance/domain/insurance_display.dart';
import 'package:montra_mobile/features/insurance/presentation/insurance_widgets.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_filter.dart';
import 'package:montra_mobile/features/transactions/presentation/transaction_picker.dart';

/// Pays one premium (R2), two ways: link the transaction that paid it
/// (posted expenses in the policy's currency near the due date, exact
/// amounts first; a transaction pays at most one premium), or record the
/// expense now from the due row, prefilled.
class PaySheet extends ConsumerStatefulWidget {
  /// Creates the sheet.
  const PaySheet({required this.policy, required this.due, super.key});

  /// The policy.
  final InsurancePolicy policy;

  /// The premium.
  final InsurancePremiumDue due;

  @override
  ConsumerState<PaySheet> createState() => _PaySheetState();
}

class _PaySheetState extends ConsumerState<PaySheet>
    with InsuranceSheetSave<PaySheet> {
  final IdempotentSubmission _submission = IdempotentSubmission();
  late final TextEditingController _amount = TextEditingController(
    text: widget.due.amount.amount,
  );
  String _mode = 'link';
  String _transactionId = '';
  String _accountId = '';
  String? _paidOn = LocalDates.format(DateTime.now());

  @override
  void dispose() {
    _amount.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final bool link = _mode == 'link';
    if (link && _transactionId.isEmpty) {
      setState(() => error = l10n.insPickTransaction);
      return;
    }
    if (!link && _accountId.isEmpty) {
      setState(() => error = l10n.insPickAccount);
      return;
    }
    final InsurancePremiumPayInput input = InsurancePremiumPayInput(
      dueOn: widget.due.dueOn,
      transactionId: link ? _transactionId : null,
      expense: link
          ? null
          : InsurancePremiumExpenseInput(
              accountId: _accountId,
              paidOn: _paidOn,
              amount: _amount.text.trim().isEmpty ? null : _amount.text.trim(),
            ),
    );
    final bool ok = await save(
      (InsuranceApi api) => api.pay(
        widget.policy.id,
        input,
        key: _submission.keyFor(input.toJson()),
      ),
      financeChanged: !link,
    );
    if (ok) {
      _submission.reset();
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return InsuranceSheetFrame(
      title: l10n.insPayTitle(
        LocalDates.display(widget.due.dueOn, locale: locale),
      ),
      error: error,
      busy: busy,
      saveLabel: l10n.insPay,
      onSave: _save,
      children: <Widget>[
        SegmentedButton<String>(
          segments: <ButtonSegment<String>>[
            ButtonSegment<String>(value: 'link', label: Text(l10n.insPayLink)),
            ButtonSegment<String>(
              value: 'record',
              label: Text(l10n.insPayRecord),
            ),
          ],
          selected: <String>{_mode},
          onSelectionChanged: (Set<String> s) => setState(() {
            _mode = s.first;
            error = null;
          }),
        ),
        const SizedBox(height: Insets.sm),
        if (_mode == 'link') _candidates(context) else ..._expense(context),
      ],
    );
  }

  Widget _candidates(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final AsyncValue<List<InsurancePremiumCandidate>> found = ref.watch(
      insuranceCandidatesProvider((
        policyId: widget.policy.id,
        dueOn: widget.due.dueOn,
      )),
    );
    final List<InsurancePremiumCandidate>? list = found.value;
    if (list == null) {
      return found.hasError
          ? Text(insuranceErrorText(l10n, found.error!))
          : Semantics(
              label: l10n.loadingLabel,
              child: const LinearProgressIndicator(),
            );
    }
    if (list.isEmpty) {
      return Text(l10n.insNoCandidates);
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Text(l10n.insCandidatesHelp),
        for (final InsurancePremiumCandidate c in list)
          Semantics(
            selected: c.transactionId == _transactionId,
            child: ListTile(
              contentPadding: EdgeInsets.zero,
              selected: c.transactionId == _transactionId,
              leading: Icon(
                c.transactionId == _transactionId
                    ? Icons.radio_button_checked
                    : Icons.radio_button_unchecked,
              ),
              title: Text(
                <String>[
                  LocalDates.display(c.localDate, locale: locale),
                  c.accountName,
                ].join(' · '),
              ),
              subtitle: Text(
                <String>[
                  if ((c.merchantName ?? '').isNotEmpty) c.merchantName!,
                  if ((c.description ?? '').isNotEmpty) c.description!,
                  if (c.exactAmount) l10n.insExactAmount,
                ].join(' · '),
              ),
              trailing: MoneyText(c.amount),
              onTap: () => setState(() => _transactionId = c.transactionId),
            ),
          ),
      ],
    );
  }

  List<Widget> _expense(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final List<AccountDto> accounts = <AccountDto>[
      for (final AccountDto a
          in ref.watch(accountsProvider(false)).value ?? const <AccountDto>[])
        if (a.owned &&
            a.status != AccountDtoStatus.closed &&
            a.currency == widget.policy.currency)
          a,
    ];
    return <Widget>[
      Text(l10n.insRecordHelp),
      DropdownButtonFormField<String>(
        initialValue: accounts.any((AccountDto a) => a.id == _accountId)
            ? _accountId
            : '',
        isExpanded: true,
        decoration: InputDecoration(
          labelText: l10n.insAccount,
          helperText: accounts.isEmpty ? l10n.insNoAccounts : null,
          helperMaxLines: 3,
          errorText: fieldErrors['expense'],
        ),
        items: <DropdownMenuItem<String>>[
          DropdownMenuItem<String>(value: '', child: Text(l10n.insPickAccount)),
          for (final AccountDto a in accounts)
            DropdownMenuItem<String>(value: a.id, child: Text(a.name)),
        ],
        onChanged: (String? id) => setState(() => _accountId = id ?? ''),
      ),
      DateSelectorField(
        label: l10n.insPaidOnLabel,
        value: _paidOn,
        firstDate: DateTime(1950),
        lastDate: LocalDates.today(),
        onChanged: (String? v) => setState(() => _paidOn = v),
      ),
      TextField(
        controller: _amount,
        keyboardType: const TextInputType.numberWithOptions(decimal: true),
        decoration: InputDecoration(
          labelText: l10n.insPremiumAmount(widget.policy.currency),
        ),
      ),
    ];
  }
}

/// Renews a yearly-renewed policy for a new term (R3): new dates, premium
/// and cover; the earlier term and its payments stay as history.
class RenewSheet extends ConsumerStatefulWidget {
  /// Creates the sheet.
  const RenewSheet({required this.detail, super.key});

  /// The policy.
  final InsurancePolicyDetail detail;

  @override
  ConsumerState<RenewSheet> createState() => _RenewSheetState();
}

class _RenewSheetState extends ConsumerState<RenewSheet>
    with InsuranceSheetSave<RenewSheet> {
  final IdempotentSubmission _submission = IdempotentSubmission();
  late final InsurancePolicy _p = widget.detail.policy;
  late String? _start = widget.detail.renewalDefaults?.startOn;
  late String? _end = widget.detail.renewalDefaults?.endOn;
  late final TextEditingController _cover = TextEditingController(
    text: _p.term.cover?.amount ?? '',
  );
  late final TextEditingController _premium = TextEditingController(
    text: _p.term.premium?.amount ?? '',
  );
  late final TextEditingController _grace = TextEditingController(
    text: '${_p.term.graceDays}',
  );
  late String _frequency = _p.term.frequency?.json ?? 'yearly';

  @override
  void dispose() {
    _cover.dispose();
    _premium.dispose();
    _grace.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    if (_start == null || _end == null) {
      setState(() => error = l10n.insRenewDatesRequired);
      return;
    }
    final String premium = _premium.text.trim();
    final InsurancePolicyRenewInput input = InsurancePolicyRenewInput(
      version: _p.version,
      startOn: _start!,
      endOn: _end!,
      cover: _cover.text.trim().isEmpty ? null : _cover.text.trim(),
      premium: premium.isEmpty ? null : premium,
      frequency: premium.isEmpty
          ? null
          : InsurancePolicyRenewInputFrequency.fromJson(_frequency),
      graceDays: int.tryParse(_grace.text.trim()),
    );
    final bool ok = await save(
      (InsuranceApi api) =>
          api.renew(_p.id, input, key: _submission.keyFor(input.toJson())),
    );
    if (ok) {
      _submission.reset();
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String cur = _p.currency;
    return InsuranceSheetFrame(
      title: l10n.insRenewTitle,
      error: error,
      busy: busy,
      saveLabel: l10n.insRenew,
      onSave: _save,
      children: <Widget>[
        Text(l10n.insRenewHelp),
        DateSelectorField(
          label: l10n.insStartOn,
          value: _start,
          firstDate: DateTime(1950),
          lastDate: DateTime(2199, 12, 31),
          errorText: fieldErrors['start_on'],
          onChanged: (String? v) => setState(() => _start = v),
        ),
        DateSelectorField(
          label: l10n.insEndOn,
          value: _end,
          firstDate: DateTime(1950),
          lastDate: DateTime(2199, 12, 31),
          errorText: fieldErrors['end_on'],
          onChanged: (String? v) => setState(() => _end = v),
        ),
        TextField(
          controller: _cover,
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          decoration: InputDecoration(
            labelText: l10n.insCoverAmount(cur),
            errorText: fieldErrors['cover'],
          ),
        ),
        TextField(
          controller: _premium,
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          decoration: InputDecoration(
            labelText: l10n.insPremiumAmount(cur),
            errorText: fieldErrors['premium'],
          ),
        ),
        DropdownButtonFormField<String>(
          initialValue: _frequency,
          isExpanded: true,
          decoration: InputDecoration(labelText: l10n.insFrequency),
          items: <DropdownMenuItem<String>>[
            for (final String f in premiumFrequencies)
              DropdownMenuItem<String>(
                value: f,
                child: Text(premiumFrequencyLabel(l10n, f)),
              ),
          ],
          onChanged: (String? f) =>
              setState(() => _frequency = f ?? _frequency),
        ),
        TextField(
          controller: _grace,
          keyboardType: TextInputType.number,
          inputFormatters: <TextInputFormatter>[
            FilteringTextInputFormatter.digitsOnly,
          ],
          decoration: InputDecoration(
            labelText: l10n.insGraceDays,
            errorText: fieldErrors['grace_days'],
          ),
        ),
      ],
    );
  }
}

/// Records how a policy ended (matured, surrendered, claimed out or
/// closed) on a date; its history stays and it can be reopened.
class EndSheet extends ConsumerStatefulWidget {
  /// Creates the sheet.
  const EndSheet({required this.policy, super.key});

  /// The policy.
  final InsurancePolicy policy;

  @override
  ConsumerState<EndSheet> createState() => _EndSheetState();
}

class _EndSheetState extends ConsumerState<EndSheet>
    with InsuranceSheetSave<EndSheet> {
  String _status = 'matured';
  String? _date = LocalDates.format(DateTime.now());

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return InsuranceSheetFrame(
      title: l10n.insEndTitle,
      error: error,
      busy: busy,
      saveLabel: l10n.insEnd,
      onSave: () {
        if (_date == null) {
          setState(() => error = l10n.insDateRequired);
          return;
        }
        save(
          (InsuranceApi api) => api.end(
            widget.policy.id,
            InsurancePolicyEndInput(
              date: _date!,
              status: InsurancePolicyEndInputStatus.fromJson(_status),
              version: widget.policy.version,
            ),
          ),
        );
      },
      children: <Widget>[
        Text(l10n.insEndHelp),
        DropdownButtonFormField<String>(
          initialValue: _status,
          isExpanded: true,
          decoration: InputDecoration(labelText: l10n.insEndHow),
          items: <DropdownMenuItem<String>>[
            for (final String s in policyEndStatuses)
              DropdownMenuItem<String>(
                value: s,
                child: Text(policyEndLabel(l10n, s)),
              ),
          ],
          onChanged: (String? s) => setState(() => _status = s ?? _status),
        ),
        DateSelectorField(
          label: l10n.insEndDate,
          value: _date,
          firstDate: DateTime(1950),
          lastDate: LocalDates.today(),
          errorText: fieldErrors['date'],
          onChanged: (String? v) => setState(() => _date = v),
        ),
      ],
    );
  }
}

/// Logs a claim or edits one (R5): date, what for, amount claimed, status
/// and, once settled or partly settled, the amount settled and the income
/// transaction that received it.
class ClaimSheet extends ConsumerStatefulWidget {
  /// Creates the sheet; [claim] null logs a new one.
  const ClaimSheet({required this.policy, this.claim, super.key});

  /// The policy.
  final InsurancePolicy policy;

  /// The claim to edit.
  final InsuranceClaim? claim;

  @override
  ConsumerState<ClaimSheet> createState() => _ClaimSheetState();
}

class _ClaimSheetState extends ConsumerState<ClaimSheet>
    with InsuranceSheetSave<ClaimSheet> {
  final IdempotentSubmission _submission = IdempotentSubmission();
  late final InsuranceClaim? _c = widget.claim;
  late String? _date = _c?.claimDate ?? LocalDates.format(DateTime.now());
  late final TextEditingController _what = TextEditingController(
    text: _c?.whatFor ?? '',
  );
  late final TextEditingController _claimed = TextEditingController(
    text: _c?.claimed.amount ?? '',
  );
  late final TextEditingController _settled = TextEditingController(
    text: _c?.settled?.amount ?? '',
  );
  late String _status = _c?.status.json ?? 'filed';
  late String? _transactionId = _c?.transaction?.id;
  String? _transactionLabel;

  @override
  void dispose() {
    _what.dispose();
    _claimed.dispose();
    _settled.dispose();
    super.dispose();
  }

  Future<void> _pickTransaction() async {
    final AppLocalizations l10n = context.l10n;
    final TransactionDto? tx = await showTransactionPicker(
      context,
      filter: TransactionFilter(
        types: const <String>{'income'},
        currency: widget.policy.currency,
      ),
      title: l10n.insClaimTransaction,
    );
    if (tx != null && mounted) {
      final String locale = Localizations.localeOf(context).toString();
      setState(() {
        _transactionId = tx.id;
        _transactionLabel = <String>[
          LocalDates.display(tx.localDate, locale: locale),
          formatMoneyText(tx.amount, locale),
        ].join(' · ');
      });
    }
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    if (_what.text.trim().isEmpty || _claimed.text.trim().isEmpty) {
      setState(() => error = l10n.insClaimRequired);
      return;
    }
    final bool pays = claimPaysOut(_status);
    final String? settled = pays && _settled.text.trim().isNotEmpty
        ? _settled.text.trim()
        : null;
    final String? tx = pays ? _transactionId : null;
    final InsuranceClaim? c = _c;
    if (c == null) {
      final InsuranceClaimInput input = InsuranceClaimInput(
        claimDate: _date ?? '',
        whatFor: _what.text.trim(),
        claimed: _claimed.text.trim(),
        status: InsuranceClaimInputStatus.fromJson(_status),
        settled: settled,
        transactionId: tx,
      );
      final bool ok = await save(
        (InsuranceApi api) => api.addClaim(
          widget.policy.id,
          input,
          key: _submission.keyFor(input.toJson()),
        ),
      );
      if (ok) {
        _submission.reset();
      }
      return;
    }
    final Map<String, Object?> body = partialPatch(
      before: <String, Object?>{
        'claim_date': c.claimDate,
        'what_for': c.whatFor,
        'claimed': c.claimed.amount,
        'status': c.status.json,
        'settled': c.settled?.amount,
        'transaction_id': c.transaction?.id,
      },
      after: <String, Object?>{
        'claim_date': _date,
        'what_for': _what.text.trim(),
        'claimed': _claimed.text.trim(),
        'status': _status,
        'settled': settled,
        'transaction_id': tx,
        'version': c.version,
      },
      textFields: const <String>{'settled', 'transaction_id'},
    );
    await save((InsuranceApi api) => api.updateClaim(c.id, body));
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String cur = widget.policy.currency;
    final bool pays = claimPaysOut(_status);
    return InsuranceSheetFrame(
      title: _c == null ? l10n.insAddClaim : l10n.insEditClaim,
      error: error,
      busy: busy,
      saveLabel: l10n.insSave,
      onSave: _save,
      children: <Widget>[
        DateSelectorField(
          label: l10n.insClaimDate,
          value: _date,
          firstDate: DateTime(1950),
          lastDate: LocalDates.today(),
          errorText: fieldErrors['claim_date'],
          onChanged: (String? v) => setState(() => _date = v),
        ),
        TextField(
          controller: _what,
          decoration: InputDecoration(
            labelText: l10n.insClaimWhatFor,
            errorText: fieldErrors['what_for'],
            errorMaxLines: 3,
          ),
        ),
        TextField(
          controller: _claimed,
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          decoration: InputDecoration(
            labelText: l10n.insClaimedAmount(cur),
            errorText: fieldErrors['claimed'],
          ),
        ),
        DropdownButtonFormField<String>(
          initialValue: _status,
          isExpanded: true,
          decoration: InputDecoration(
            labelText: l10n.insClaimStatus,
            errorText: fieldErrors['status'],
          ),
          items: <DropdownMenuItem<String>>[
            for (final String s in claimStatuses)
              DropdownMenuItem<String>(
                value: s,
                child: Text(insuranceClaimStatusLabel(l10n, s)),
              ),
          ],
          onChanged: (String? s) => setState(() => _status = s ?? _status),
        ),
        if (pays) ...<Widget>[
          TextField(
            controller: _settled,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            decoration: InputDecoration(
              labelText: l10n.insSettledAmount(cur),
              errorText: fieldErrors['settled'],
              errorMaxLines: 3,
            ),
          ),
          SelectorField(
            label: l10n.insClaimTransaction,
            value: _transactionId == null
                ? null
                : (_transactionLabel ?? l10n.insClaimTransactionLinked),
            placeholder: l10n.insClaimTransactionNone,
            helperText: l10n.insClaimTransactionHelp,
            icon: Icons.receipt_long_outlined,
            errorText: fieldErrors['transaction_id'],
            onClear: _transactionId == null
                ? null
                : () => setState(() {
                    _transactionId = null;
                    _transactionLabel = null;
                  }),
            onTap: _pickTransaction,
          ),
        ],
      ],
    );
  }
}
