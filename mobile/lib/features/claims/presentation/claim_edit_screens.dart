import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/claims/application/claims_providers.dart';
import 'package:montra_mobile/features/claims/data/claims_api.dart';
import 'package:montra_mobile/features/claims/domain/claims_display.dart';
import 'package:montra_mobile/features/claims/presentation/claim_detail_screen.dart'
    show isClaimNotFound;
import 'package:montra_mobile/features/claims/presentation/claims_widgets.dart';

const String _newPayer = '__new__';

/// Whether [error] is the server's `VERSION_CONFLICT` (the claim changed
/// elsewhere since it was shown).
bool _isConflict(Object error) =>
    error is ApiException && error.code == ErrorObjectCode.versionConflict;

/// Back to the claim: the previous screen, or the claim itself when this
/// screen was opened from a link.
void _backToClaim(BuildContext context, String id) {
  if (context.canPop()) {
    context.pop();
  } else {
    context.go(AppRoutes.claim(id));
  }
}

/// The claim screens' frame: loading, not found (or not yours), a failed
/// load with retry, and the form once the claim is here (kept on screen
/// while it reloads).
class _ClaimFrame extends ConsumerWidget {
  const _ClaimFrame({
    required this.claimId,
    required this.title,
    required this.form,
  });

  final String claimId;
  final String title;
  final Widget Function(ClaimDto claim) form;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<ClaimDto> claim = ref.watch(claimProvider(claimId));
    final bool notFound =
        claim is AsyncError<ClaimDto> &&
        !claim.isLoading &&
        isClaimNotFound(claim.error);
    return Scaffold(
      appBar: AppBar(title: Text(title)),
      body: notFound
          ? MessageStateView(
              icon: Icons.receipt_long_outlined,
              title: l10n.claimsNotFoundTitle,
              body: l10n.claimsNotFoundBody,
              action: OutlinedButton(
                onPressed: () => context.go(AppRoutes.claims),
                child: Text(l10n.claimsBackToList),
              ),
            )
          : AsyncValueView<ClaimDto>(
              value: claim,
              onRetry: () => ref.invalidate(claimProvider(claimId)),
              data: form,
            ),
    );
  }
}

/// An error line read out when it appears.
class _ErrorLine extends StatelessWidget {
  const _ErrorLine(this.text);

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: Insets.sm),
    child: Semantics(
      liveRegion: true,
      child: Text(
        text,
        style: TextStyle(color: Theme.of(context).colorScheme.error),
      ),
    ),
  );
}

/// Edits a claim (`PATCH /claims/{id}`): title, period, reference and
/// notes; the payer (an existing one, or a new name) and the currency only
/// while it is a draft without expenses. Sends the version shown: a change
/// made elsewhere (409) reloads the claim into the form and says so.
class ClaimEditScreen extends StatelessWidget {
  /// Creates the screen for [claimId].
  const ClaimEditScreen({required this.claimId, super.key});

  /// The claim.
  final String claimId;

  @override
  Widget build(BuildContext context) => _ClaimFrame(
    claimId: claimId,
    title: context.l10n.claimsEditTitle,
    // Every claim but a cancelled one can be edited (`actions`).
    form: (ClaimDto c) => c.actions.contains(ClaimDtoActionsItem.edit)
        ? _ClaimEditForm(claim: c)
        : MessageStateView(
            icon: Icons.lock_outline,
            title: context.l10n.claimsEditNotAllowed,
            action: OutlinedButton(
              onPressed: () => _backToClaim(context, c.id),
              child: Text(context.l10n.claimsBackToList),
            ),
          ),
  );
}

class _ClaimEditForm extends ConsumerStatefulWidget {
  const _ClaimEditForm({required this.claim});

  final ClaimDto claim;

  @override
  ConsumerState<_ClaimEditForm> createState() => _ClaimEditFormState();
}

class _ClaimEditFormState extends ConsumerState<_ClaimEditForm> {
  final TextEditingController _title = TextEditingController();
  final TextEditingController _payerName = TextEditingController();
  final TextEditingController _currency = TextEditingController();
  final TextEditingController _reference = TextEditingController();
  final TextEditingController _notes = TextEditingController();
  String? _payer;
  String? _periodFrom;
  String? _periodTo;
  Map<String, String> _problems = <String, String>{};
  String? _error;
  bool _conflictReloaded = false;
  bool _saving = false;

  ClaimDto get _claim => widget.claim;

  @override
  void initState() {
    super.initState();
    _load(_claim);
  }

  @override
  void didUpdateWidget(covariant _ClaimEditForm oldWidget) {
    super.didUpdateWidget(oldWidget);
    // A reload after a change made elsewhere shows the stored claim.
    if (widget.claim.version != oldWidget.claim.version) {
      _load(widget.claim);
    }
  }

  void _load(ClaimDto c) {
    _title.text = c.title;
    _reference.text = c.referenceLabel ?? '';
    _notes.text = c.notes ?? '';
    _currency.text = c.currency;
    _payerName.clear();
    _payer = c.payerId;
    _periodFrom = c.periodFrom;
    _periodTo = c.periodTo;
    _problems = <String, String>{};
  }

  @override
  void dispose() {
    for (final TextEditingController c in <TextEditingController>[
      _title,
      _payerName,
      _currency,
      _reference,
      _notes,
    ]) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final bool payerOpen = claimPayerEditable(_claim);
    final String currency = _currency.text.trim().toUpperCase();
    final Map<String, String> problems = <String, String>{
      if (_title.text.trim().isEmpty) 'title': l10n.claimsTitleRequired,
      if (payerOpen && _payer == _newPayer && _payerName.text.trim().isEmpty)
        'payerName': l10n.claimsPayerRequired,
      if (payerOpen && !RegExp(r'^[A-Z]{3}$').hasMatch(currency))
        'currency': l10n.claimsCurrencyRequired,
      if (_periodFrom != null &&
          _periodTo != null &&
          _periodTo!.compareTo(_periodFrom!) < 0)
        'period': l10n.claimsRangeOrder,
    };
    setState(() {
      _problems = problems;
      _error = null;
    });
    if (problems.isNotEmpty) {
      return;
    }
    final ClaimPatch? patch = buildClaimPatch(
      _claim,
      title: _title.text,
      notes: _notes.text,
      reference: _reference.text,
      periodFrom: _periodFrom,
      periodTo: _periodTo,
      payerId: _payer == _newPayer ? null : _payer,
      payerName: _payer == _newPayer ? _payerName.text : null,
      currency: payerOpen ? currency : null,
    );
    if (patch == null) {
      _backToClaim(context, _claim.id);
      return;
    }
    setState(() => _saving = true);
    try {
      await ref.read(claimsApiProvider).update(_claim.id, patch);
      ref.financeChanged();
      if (mounted) {
        showSnack(context, l10n.claimsEditSaved);
        _backToClaim(context, _claim.id);
      }
    } on Object catch (e) {
      // A stale version (or a status changed elsewhere) reloads the claim.
      ref.invalidate(claimProvider(_claim.id));
      if (mounted) {
        setState(() {
          if (_isConflict(e)) {
            _conflictReloaded = true;
          } else {
            _error = claimsError(l10n, e);
          }
        });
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
    final ClaimDto c = _claim;
    final bool payerOpen = claimPayerEditable(c);
    final List<ClaimPayerDto> payers =
        ref.watch(claimPayersProvider).value ?? <ClaimPayerDto>[];
    // The claim's own payer is always offered (even archived, or before
    // the payer labels load).
    final Map<String, String> payerChoices = <String, String>{
      c.payerId: c.payerName,
      for (final ClaimPayerDto p in payers)
        if (!p.archived) p.id: p.name,
    };
    return ScrollableContent(
      children: <Widget>[
        TextField(
          key: const Key('claimEdit.title'),
          controller: _title,
          maxLength: 120,
          decoration: InputDecoration(
            labelText: l10n.claimsFieldTitle,
            errorText: _problems['title'],
          ),
        ),
        if (payerOpen) ...<Widget>[
          DropdownButtonFormField<String>(
            key: ValueKey<String>('claimEdit.payer.${c.version}'),
            initialValue: _payer,
            isExpanded: true,
            decoration: InputDecoration(labelText: l10n.claimsFieldPayer),
            items: <DropdownMenuItem<String>>[
              for (final MapEntry<String, String> p in payerChoices.entries)
                DropdownMenuItem<String>(value: p.key, child: Text(p.value)),
              DropdownMenuItem<String>(
                value: _newPayer,
                child: Text(l10n.claimsFieldNewPayer),
              ),
            ],
            onChanged: (String? v) => setState(() => _payer = v),
          ),
          if (_payer == _newPayer)
            TextField(
              key: const Key('claimEdit.payerName'),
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
          ),
        ] else
          ListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(l10n.claimsFieldPayer),
            subtitle: Text(
              '${c.payerName} · ${c.currency}\n${l10n.claimsPayerLocked}',
            ),
          ),
        DateSelectorField(
          label: l10n.claimsFieldPeriodFrom,
          value: _periodFrom,
          clearable: true,
          errorText: _problems['period'],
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
          key: const Key('claimEdit.notes'),
          controller: _notes,
          maxLength: 2000,
          maxLines: 3,
          decoration: InputDecoration(labelText: l10n.claimsFieldNotes),
        ),
        const SizedBox(height: Insets.md),
        // Said next to the button, where the person is when it happens.
        if (_conflictReloaded)
          Padding(
            padding: const EdgeInsets.only(bottom: Insets.sm),
            child: NoticeBanner(
              tone: NoticeTone.warning,
              message: l10n.versionConflictReloaded,
            ),
          ),
        if (_error != null) _ErrorLine(_error!),
        FilledButton(
          key: const Key('claimEdit.save'),
          onPressed: _saving ? null : _save,
          child: Text(l10n.claimsSave),
        ),
      ],
    );
  }
}

/// Adds expenses to a draft claim (`POST /claims/{id}/items`): the payer's
/// unclaimed reimbursable expenses, ticked by hand or every one dated in a
/// range, with one exchange rate per other currency. Sends the version
/// shown: a change made elsewhere (409) reloads the claim and says so.
class ClaimAddItemsScreen extends StatelessWidget {
  /// Creates the screen for [claimId].
  const ClaimAddItemsScreen({required this.claimId, super.key});

  /// The claim.
  final String claimId;

  @override
  Widget build(BuildContext context) => _ClaimFrame(
    claimId: claimId,
    title: context.l10n.claimsAddItemsTitle,
    form: (ClaimDto c) => c.actions.contains(ClaimDtoActionsItem.addItems)
        ? _AddItemsForm(claim: c)
        : MessageStateView(
            icon: Icons.lock_outline,
            title: context.l10n.claimsAddItemsNotDraft,
            action: OutlinedButton(
              onPressed: () => _backToClaim(context, c.id),
              child: Text(context.l10n.claimsBackToList),
            ),
          ),
  );
}

class _AddItemsForm extends ConsumerStatefulWidget {
  const _AddItemsForm({required this.claim});

  final ClaimDto claim;

  @override
  ConsumerState<_AddItemsForm> createState() => _AddItemsFormState();
}

class _AddItemsFormState extends ConsumerState<_AddItemsForm> {
  final Map<String, TextEditingController> _rates =
      <String, TextEditingController>{};
  final Set<String> _selected = <String>{};
  bool _byRange = false;
  String? _rangeFrom;
  String? _rangeTo;
  Map<String, String> _problems = <String, String>{};
  String? _error;
  bool _conflictReloaded = false;
  bool _saving = false;

  ClaimDto get _claim => widget.claim;

  @override
  void dispose() {
    for (final TextEditingController c in _rates.values) {
      c.dispose();
    }
    super.dispose();
  }

  TextEditingController _rate(String currency) =>
      _rates.putIfAbsent(currency, TextEditingController.new);

  bool get _rangeReady =>
      _rangeFrom != null &&
      _rangeTo != null &&
      _rangeFrom!.compareTo(_rangeTo!) <= 0;

  UnclaimedQuery? get _query => !_byRange || _rangeReady
      ? (
          payerId: _claim.payerId,
          from: _byRange ? _rangeFrom : null,
          to: _byRange ? _rangeTo : null,
        )
      : null;

  List<ReimbursableExpenseDto> _chosen(List<ReimbursableExpenseDto> list) =>
      _byRange
      ? list
      : <ReimbursableExpenseDto>[
          for (final ReimbursableExpenseDto e in list)
            if (_selected.contains(e.transactionId)) e,
        ];

  void _changed(VoidCallback change) => setState(() {
    change();
    _problems = <String, String>{};
  });

  Future<void> _save(List<ReimbursableExpenseDto> list) async {
    final AppLocalizations l10n = context.l10n;
    final String currency = _claim.currency;
    final List<ReimbursableExpenseDto> chosen = _chosen(list);
    final Map<String, String> problems = <String, String>{
      if (!_byRange && chosen.isEmpty) 'items': l10n.claimsChooseItems,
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
      await ref
          .read(claimsApiProvider)
          .addItems(
            _claim.id,
            buildClaimItemsInput(
              version: _claim.version,
              currency: currency,
              chosen: chosen,
              rates: <String, String>{
                for (final MapEntry<String, TextEditingController> r
                    in _rates.entries)
                  r.key: r.value.text,
              },
              range: _byRange
                  ? ClaimRangeInput(from: _rangeFrom!, to: _rangeTo!)
                  : null,
            ),
          );
      ref.financeChanged();
      if (mounted) {
        showSnack(context, l10n.claimsItemsAdded);
        _backToClaim(context, _claim.id);
      }
    } on Object catch (e) {
      // A stale version (or a status changed elsewhere) reloads the claim
      // and the expenses still unclaimed.
      ref.invalidate(claimProvider(_claim.id));
      final UnclaimedQuery? q = _query;
      if (q != null) {
        ref.invalidate(unclaimedExpensesProvider(q));
      }
      if (mounted) {
        setState(() {
          if (_isConflict(e)) {
            _conflictReloaded = true;
          } else {
            _error = claimsError(l10n, e);
          }
        });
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
    final String locale = Localizations.localeOf(context).toString();
    final ClaimDto c = _claim;
    final UnclaimedQuery? query = _query;
    final AsyncValue<List<ReimbursableExpenseDto>>? expenses = query == null
        ? null
        : ref.watch(unclaimedExpensesProvider(query));
    final List<ReimbursableExpenseDto> list =
        expenses?.value ?? <ReimbursableExpenseDto>[];
    final List<String> foreign = foreignCurrencies(_chosen(list), c.currency);
    return ScrollableContent(
      children: <Widget>[
        Semantics(
          header: true,
          child: Text(c.title, style: Theme.of(context).textTheme.titleMedium),
        ),
        Text('${c.payerName} · ${c.currency}'),
        const SizedBox(height: Insets.sm),
        SegmentedButton<bool>(
          segments: <ButtonSegment<bool>>[
            ButtonSegment<bool>(value: false, label: Text(l10n.claimsModeHand)),
            ButtonSegment<bool>(value: true, label: Text(l10n.claimsModeRange)),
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
        if (_problems['items'] case final String p) _ErrorLine(p),
        if (expenses == null)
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
              converted: e.amount.currency == c.currency
                  ? null
                  : claimRatePreview(
                      context,
                      ref,
                      e,
                      c.currency,
                      _rates[e.amount.currency]?.text ?? '',
                    ),
              onChanged: (bool v) => _changed(() {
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
          for (final String cur in foreign)
            TextField(
              controller: _rate(cur),
              keyboardType: const TextInputType.numberWithOptions(
                decimal: true,
              ),
              decoration: InputDecoration(
                labelText: l10n.claimsRateLabel(c.currency, cur),
                errorText: _problems['rate:$cur'],
              ),
              onChanged: (_) => setState(() {}),
            ),
        ],
        const SizedBox(height: Insets.md),
        // Said next to the button, where the person is when it happens.
        if (_conflictReloaded)
          Padding(
            padding: const EdgeInsets.only(bottom: Insets.sm),
            child: NoticeBanner(
              tone: NoticeTone.warning,
              message: l10n.versionConflictReloaded,
            ),
          ),
        if (_error != null) _ErrorLine(_error!),
        FilledButton(
          key: const Key('claimAdd.save'),
          onPressed: _saving || (_byRange && expenses?.isLoading == true)
              ? null
              : () => _save(list),
          child: Text(l10n.claimsAddItemsSave),
        ),
      ],
    );
  }
}
