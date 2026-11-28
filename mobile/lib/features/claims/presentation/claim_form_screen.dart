import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/features/claims/application/claims_providers.dart';
import 'package:montra_mobile/features/claims/data/claims_api.dart';
import 'package:montra_mobile/features/claims/domain/claims_display.dart';
import 'package:montra_mobile/features/claims/presentation/claims_widgets.dart';

const String _newPayer = '__new__';

/// The claim builder: title, payer, currency, period, reference, notes and
/// the payer's unclaimed reimbursable expenses, chosen by hand or every one
/// dated in a range. An expense in another currency needs the exchange
/// rate the claim uses: one rate per currency, shown with each converted
/// amount (a preview; the server stores and shows the result).
class ClaimFormScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const ClaimFormScreen({super.key});

  @override
  ConsumerState<ClaimFormScreen> createState() => _ClaimFormScreenState();
}

class _ClaimFormScreenState extends ConsumerState<ClaimFormScreen> {
  final TextEditingController _title = TextEditingController();
  final TextEditingController _payerName = TextEditingController();
  final TextEditingController _currency = TextEditingController();
  final TextEditingController _reference = TextEditingController();
  final TextEditingController _notes = TextEditingController();
  final Map<String, TextEditingController> _rates =
      <String, TextEditingController>{};
  final Set<String> _selected = <String>{};
  String? _payer;
  bool _byRange = false;
  String? _rangeFrom;
  String? _rangeTo;
  String? _periodFrom;
  String? _periodTo;
  Map<String, String> _problems = <String, String>{};
  String? _error;
  bool _saving = false;
  final String _key = Idempotency.generateKey();

  @override
  void initState() {
    super.initState();
    final AuthState auth = ref.read(authControllerProvider);
    _currency.text = auth is SignedIn ? auth.user.baseCurrency : 'INR';
  }

  @override
  void dispose() {
    for (final TextEditingController c in <TextEditingController>[
      _title,
      _payerName,
      _currency,
      _reference,
      _notes,
      ..._rates.values,
    ]) {
      c.dispose();
    }
    super.dispose();
  }

  TextEditingController _rate(String currency) =>
      _rates.putIfAbsent(currency, TextEditingController.new);

  String get _claimCurrency => _currency.text.trim().toUpperCase();

  bool get _rangeReady =>
      _rangeFrom != null &&
      _rangeTo != null &&
      _rangeFrom!.compareTo(_rangeTo!) <= 0;

  /// The expenses that go in the claim (ticked, or all previewed in range).
  List<ReimbursableExpenseDto> _chosen(List<ReimbursableExpenseDto> list) =>
      _byRange
      ? list
      : <ReimbursableExpenseDto>[
          for (final ReimbursableExpenseDto e in list)
            if (_selected.contains(e.transactionId)) e,
        ];

  Future<void> _save(List<ReimbursableExpenseDto> list) async {
    final AppLocalizations l10n = context.l10n;
    final String currency = _claimCurrency;
    final List<ReimbursableExpenseDto> chosen = _chosen(list);
    final Map<String, String> problems = <String, String>{
      if (_title.text.trim().isEmpty) 'title': l10n.claimsTitleRequired,
      if (_payer == null) 'payer': l10n.claimsPayerRequired,
      if (_payer == _newPayer && _payerName.text.trim().isEmpty)
        'payerName': l10n.claimsPayerRequired,
      if (!RegExp(r'^[A-Z]{3}$').hasMatch(currency))
        'currency': l10n.claimsCurrencyRequired,
      if (_byRange && (_rangeFrom == null || _rangeTo == null))
        'range': l10n.claimsRangeRequired
      else if (_byRange && !_rangeReady)
        'range': l10n.claimsRangeOrder,
      for (final String c in foreignCurrencies(chosen, currency))
        if (!isValidClaimRate(_rate(c).text))
          'rate:$c': _rate(c).text.trim().isEmpty
              ? l10n.claimsRateRequired
              : l10n.claimsRateInvalid,
    };
    setState(() {
      _problems = problems;
      _error = null;
    });
    if (problems.isNotEmpty) {
      return;
    }
    setState(() => _saving = true);
    try {
      final ClaimDto claim = await ref
          .read(claimsApiProvider)
          .create(
            buildClaimInput(
              title: _title.text,
              currency: currency,
              payerId: _payer == _newPayer ? null : _payer,
              payerName: _payer == _newPayer ? _payerName.text : null,
              chosen: chosen,
              rates: <String, String>{
                for (final MapEntry<String, TextEditingController> r
                    in _rates.entries)
                  r.key: r.value.text,
              },
              range: _byRange
                  ? ClaimRangeInput(from: _rangeFrom!, to: _rangeTo!)
                  : null,
              periodFrom: _periodFrom,
              periodTo: _periodTo,
              reference: _reference.text,
              notes: _notes.text,
            ),
            key: _key,
          );
      ref.financeChanged();
      if (mounted) {
        ScaffoldMessenger.of(context)
            .showSnackBar(SnackBar(content: Text(l10n.claimsSaved)));
        context.pushReplacement(AppRoutes.claim(claim.id));
      }
    } on Object catch (e) {
      if (mounted) {
        setState(() => _error = claimsError(l10n, e));
      }
    } finally {
      if (mounted) {
        setState(() => _saving = false);
      }
    }
  }

  void _changed(VoidCallback change) => setState(() {
    change();
    _problems = <String, String>{};
  });

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final List<ClaimPayerDto> payers =
        ref.watch(claimPayersProvider).value ?? <ClaimPayerDto>[];
    final bool existing = _payer != null && _payer != _newPayer;
    final bool listing = existing && (!_byRange || _rangeReady);
    final UnclaimedQuery? query = listing
        ? (
            payerId: _payer!,
            from: _byRange ? _rangeFrom : null,
            to: _byRange ? _rangeTo : null,
          )
        : null;
    final AsyncValue<List<ReimbursableExpenseDto>>? expenses = query == null
        ? null
        : ref.watch(unclaimedExpensesProvider(query));
    final List<ReimbursableExpenseDto> list =
        expenses?.value ?? <ReimbursableExpenseDto>[];
    final String currency = _claimCurrency;
    final List<ReimbursableExpenseDto> chosen = _chosen(list);
    final List<String> foreign = foreignCurrencies(chosen, currency);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.claimsBuilderTitle)),
      body: ListView(
        padding: const EdgeInsets.all(Insets.md),
        children: <Widget>[
          if (_error != null)
            Padding(
              padding: const EdgeInsets.only(bottom: Insets.sm),
              child: Semantics(
                liveRegion: true,
                child: Text(
                  _error!,
                  style: TextStyle(color: Theme.of(context).colorScheme.error),
                ),
              ),
            ),
          TextField(
            controller: _title,
            maxLength: 120,
            decoration: InputDecoration(
              labelText: l10n.claimsFieldTitle,
              errorText: _problems['title'],
            ),
          ),
          DropdownButtonFormField<String>(
            initialValue: _payer,
            isExpanded: true,
            decoration: InputDecoration(
              labelText: l10n.claimsFieldPayer,
              errorText: _problems['payer'],
            ),
            items: <DropdownMenuItem<String>>[
              for (final ClaimPayerDto p in payers.where(
                (ClaimPayerDto p) => !p.archived,
              ))
                DropdownMenuItem<String>(value: p.id, child: Text(p.name)),
              DropdownMenuItem<String>(
                value: _newPayer,
                child: Text(l10n.claimsFieldNewPayer),
              ),
            ],
            onChanged: (String? v) => _changed(() {
              _payer = v;
              _selected.clear();
            }),
          ),
          if (_payer == _newPayer)
            TextField(
              controller: _payerName,
              maxLength: 80,
              decoration: InputDecoration(
                labelText: l10n.claimsFieldNewPayer,
                errorText: _problems['payerName'],
              ),
            ),
          TextField(
            controller: _currency,
            maxLength: 3,
            textCapitalization: TextCapitalization.characters,
            decoration: InputDecoration(
              labelText: l10n.claimsFieldCurrency,
              errorText: _problems['currency'],
            ),
            onChanged: (_) => _changed(() {}),
          ),
          DateSelectorField(
            label: l10n.claimsFieldPeriodFrom,
            value: _periodFrom,
            clearable: true,
            onChanged: (String? v) => setState(() => _periodFrom = v),
          ),
          DateSelectorField(
            label: l10n.claimsFieldPeriodTo,
            value: _periodTo,
            clearable: true,
            onChanged: (String? v) => setState(() => _periodTo = v),
          ),
          TextField(
            controller: _reference,
            maxLength: 40,
            decoration: InputDecoration(labelText: l10n.claimsFieldReference),
          ),
          TextField(
            controller: _notes,
            maxLength: 2000,
            maxLines: 3,
            decoration: InputDecoration(labelText: l10n.claimsFieldNotes),
          ),
          const SizedBox(height: Insets.md),
          Semantics(
            header: true,
            child: Text(
              l10n.claimsItems,
              style: Theme.of(context).textTheme.titleMedium,
            ),
          ),
          const SizedBox(height: Insets.sm),
          SegmentedButton<bool>(
            segments: <ButtonSegment<bool>>[
              ButtonSegment<bool>(
                value: false,
                label: Text(l10n.claimsModeHand),
              ),
              ButtonSegment<bool>(
                value: true,
                label: Text(l10n.claimsModeRange),
              ),
            ],
            selected: <bool>{_byRange},
            onSelectionChanged: (Set<bool> s) => _changed(() {
              _byRange = s.first;
              _selected.clear();
            }),
          ),
          if (_byRange) ...<Widget>[
            DateSelectorField(
              label: l10n.claimsRangeFrom,
              value: _rangeFrom,
              errorText: _problems['range'],
              onChanged: (String? v) => _changed(() => _rangeFrom = v),
            ),
            DateSelectorField(
              label: l10n.claimsRangeTo,
              value: _rangeTo,
              onChanged: (String? v) => _changed(() => _rangeTo = v),
            ),
          ],
          if (!existing)
            Text(l10n.claimsChoosePayer)
          else if (expenses == null)
            const SizedBox.shrink()
          else if (expenses.hasError && !expenses.isLoading)
            Semantics(
              liveRegion: true,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(l10n.claimsExpensesError),
                  Text(describeError(l10n, expenses.error!)),
                  TextButton(
                    onPressed: () =>
                        ref.invalidate(unclaimedExpensesProvider(query!)),
                    child: Text(l10n.actionRetry),
                  ),
                ],
              ),
            )
          else if (expenses.isLoading && list.isEmpty)
            Semantics(
              label: l10n.loadingLabel,
              child: const LinearProgressIndicator(),
            )
          else if (list.isEmpty)
            Text(l10n.claimsNoUnclaimed)
          else ...<Widget>[
            if (_byRange)
              Semantics(
                liveRegion: true,
                child: Text(l10n.claimsRangeCount(list.length)),
              ),
            for (final ReimbursableExpenseDto e in list)
              ClaimExpenseRow(
                expense: e,
                locale: locale,
                selectable: !_byRange,
                selected: _byRange || _selected.contains(e.transactionId),
                converted: e.amount.currency == currency
                    ? null
                    : claimRatePreview(
                        context,
                        ref,
                        e,
                        currency,
                        _rates[e.amount.currency]?.text ?? '',
                      ),
                onChanged: (bool v) => setState(() {
                  if (v) {
                    _selected.add(e.transactionId);
                  } else {
                    _selected.remove(e.transactionId);
                  }
                }),
              ),
          ],
          if (foreign.isNotEmpty) ...<Widget>[
            const SizedBox(height: Insets.md),
            Semantics(
              header: true,
              child: Text(
                l10n.claimsRatesTitle,
                style: Theme.of(context).textTheme.titleSmall,
              ),
            ),
            for (final String c in foreign)
              TextField(
                controller: _rate(c),
                keyboardType: const TextInputType.numberWithOptions(
                  decimal: true,
                ),
                decoration: InputDecoration(
                  labelText: l10n.claimsRateLabel(currency, c),
                  errorText: _problems['rate:$c'],
                ),
                onChanged: (_) => setState(() {}),
              ),
          ],
          const SizedBox(height: Insets.md),
          FilledButton(
            onPressed: _saving || (_byRange && expenses?.isLoading == true)
                ? null
                : () => _save(list),
            child: Text(l10n.claimsSave),
          ),
        ],
      ),
    );
  }
}
