import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/api/partial_patch.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/insurance/application/insurance_providers.dart';
import 'package:montra_mobile/features/insurance/domain/insurance_display.dart';
import 'package:montra_mobile/features/insurance/presentation/insurance_widgets.dart';
import 'package:montra_mobile/features/things_i_own/application/things_i_own_providers.dart';

/// Text members a PATCH clears with `""`.
const Set<String> _textFields = <String>{
  'label',
  'insurer_label',
  'ref_last4',
  'agent_label',
  'agent_phone',
  'notes',
  'top_up_note',
  'room_rent_note',
  'owned_item_id',
  'end_on',
  'cover',
  'premium',
};

/// Adds a policy ([id] null) or edits one (WAVE4 §2). Never a full policy
/// number: the reference keeps the last 4 characters and the form says
/// why. Covered people and nominees are labels; the agent's phone is the
/// only contact detail. Health policies keep a top-up and a room-rent
/// note; a motor policy links to a vehicle in Things I Own. Server
/// problems show under their fields, localized by code.
class PolicyFormScreen extends ConsumerWidget {
  /// Creates the form.
  const PolicyFormScreen({this.id, super.key});

  /// The policy to edit (null: a new policy).
  final String? id;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String? policyId = id;
    if (policyId == null) {
      return Scaffold(
        appBar: AppBar(title: Text(l10n.insNewTitle)),
        body: const _PolicyForm(),
      );
    }
    final AsyncValue<InsurancePolicyDetail> detail = ref.watch(
      insurancePolicyProvider(policyId),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.insEditTitle)),
      body: AsyncValueView<InsurancePolicyDetail>(
        value: detail,
        loadingLabel: l10n.insLoading,
        onRetry: () => ref.invalidate(insurancePolicyProvider(policyId)),
        data: (InsurancePolicyDetail d) => _PolicyForm(
          key: ValueKey<String>('${d.policy.id}/${d.policy.version}'),
          detail: d,
        ),
      ),
    );
  }
}

class _PolicyForm extends ConsumerStatefulWidget {
  const _PolicyForm({this.detail, super.key});

  final InsurancePolicyDetail? detail;

  @override
  ConsumerState<_PolicyForm> createState() => _PolicyFormState();
}

class _PolicyFormState extends ConsumerState<_PolicyForm> {
  final IdempotentSubmission _submission = IdempotentSubmission();
  late final InsurancePolicyDetail? _d = widget.detail;
  late final InsurancePolicy? _p = _d?.policy;
  late final TextEditingController _label = _c(_p?.label);
  late final TextEditingController _insurer = _c(_p?.insurerLabel);
  late final TextEditingController _ref = _c(_p?.refLast4);
  late final TextEditingController _cover = _c(_p?.term.cover?.amount);
  late final TextEditingController _premium = _c(_p?.term.premium?.amount);
  late final TextEditingController _grace = _c('${_p?.term.graceDays ?? 30}');
  late final TextEditingController _agent = _c(_d?.agentLabel);
  late final TextEditingController _phone = _c(_d?.agentPhone);
  late final TextEditingController _notes = _c(_d?.notes);
  late final TextEditingController _topUp = _c(_d?.topUpNote);
  late final TextEditingController _roomRent = _c(_d?.roomRentNote);
  late String _kind = _p?.kind.json ?? 'term_life';
  late String _currency = _p?.currency ?? _baseCurrency();
  late String? _start = _p?.term.startOn ?? LocalDates.format(DateTime.now());
  late String? _end = _p?.term.endOn;
  late bool _noEnd = _p != null && _p.term.endOn == null;
  late bool _paysPremium = _p == null || _p.term.premium != null;
  late String _frequency = _p?.term.frequency?.json ?? 'yearly';
  late String? _firstDue = _p?.term.firstDueOn;
  String? _nextDue;
  late List<String> _covered = List<String>.of(_p?.coveredPeople ?? <String>[]);
  late List<String> _nominees = List<String>.of(_p?.nominees ?? <String>[]);
  late String _vehicle = _p?.vehicle?.id ?? '';
  String? _error;
  Map<String, String> _fieldErrors = const <String, String>{};
  bool _busy = false;

  bool get _editing => _d != null;
  bool get _editTerms => _d == null || _d.actions.editTerms;

  static TextEditingController _c(String? text) =>
      TextEditingController(text: text ?? '');

  String _baseCurrency() {
    final AuthState auth = ref.read(authControllerProvider);
    return auth is SignedIn ? auth.user.baseCurrency : 'INR';
  }

  @override
  void dispose() {
    for (final TextEditingController c in <TextEditingController>[
      _label,
      _insurer,
      _ref,
      _cover,
      _premium,
      _grace,
      _agent,
      _phone,
      _notes,
      _topUp,
      _roomRent,
    ]) {
      c.dispose();
    }
    super.dispose();
  }

  static String? _opt(TextEditingController c) {
    final String v = c.text.trim();
    return v.isEmpty ? null : v;
  }

  bool get _health => _kind == 'health';
  bool get _motor => _kind == 'motor';

  /// The form as request JSON, with the same members for a new policy and
  /// an edit (an edit compares it with the loaded policy).
  Map<String, Object?> _json() => <String, Object?>{
    'label': _opt(_label),
    'insurer_label': _opt(_insurer),
    'ref_last4': _opt(_ref),
    'covered_people': _covered,
    'nominees': _nominees,
    'agent_label': _opt(_agent),
    'agent_phone': _opt(_phone),
    'notes': _opt(_notes),
    'top_up_note': _health ? _opt(_topUp) : null,
    'room_rent_note': _health ? _opt(_roomRent) : null,
    'owned_item_id': _motor && _vehicle.isNotEmpty ? _vehicle : null,
    if (_editTerms) ...<String, Object?>{
      'start_on': _start,
      'end_on': _noEnd ? null : _end,
      'cover': _opt(_cover),
      'premium': _paysPremium ? _opt(_premium) : null,
      'frequency': _paysPremium ? _frequency : null,
      // Grace days belong to the premium: hidden (and not sent) without one.
      'grace_days': _paysPremium ? int.tryParse(_grace.text.trim()) : null,
    },
  };

  String? _validate(AppLocalizations l10n) {
    if (_label.text.trim().isEmpty) {
      _fieldErrors = <String, String>{'label': l10n.insLabelRequired};
      return l10n.insLabelRequired;
    }
    if (_editTerms && _start == null) {
      _fieldErrors = <String, String>{'start_on': l10n.insStartRequired};
      return l10n.insStartRequired;
    }
    if (_editTerms && _paysPremium && _premium.text.trim().isEmpty) {
      _fieldErrors = <String, String>{'premium': l10n.insPremiumRequired};
      return l10n.insPremiumRequired;
    }
    final int? grace = int.tryParse(_grace.text.trim());
    if (_editTerms &&
        _paysPremium &&
        (grace == null || grace < 0 || grace > 365)) {
      _fieldErrors = <String, String>{'grace_days': l10n.insGraceInvalid};
      return l10n.insGraceInvalid;
    }
    return null;
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _error = null;
      _fieldErrors = const <String, String>{};
    });
    final String? local = _validate(l10n);
    if (local != null) {
      setState(() => _error = local);
      return;
    }
    setState(() => _busy = true);
    try {
      if (_editing) {
        await _update();
      } else {
        await _create();
      }
    } on Object catch (e) {
      if (!mounted) {
        return;
      }
      if (isStaleInsuranceError(e)) {
        // The form is out of date: the controller reloaded the policy,
        // which rebuilds the form with the latest values; the snack bar
        // outlives the rebuilt form.
        showSnackOver(context, insuranceErrorText(l10n, e));
        return;
      }
      setState(() {
        _error = insuranceErrorText(l10n, e);
        _fieldErrors = insuranceFieldErrors(l10n, e);
      });
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  Future<void> _create() async {
    final InsurancePolicyInput input = InsurancePolicyInput(
      kind: InsurancePolicyInputKind.fromJson(_kind),
      label: _label.text.trim(),
      currency: _currency,
      startOn: _start!,
      insurerLabel: _opt(_insurer),
      refLast4: _opt(_ref),
      coveredPeople: _covered.isEmpty ? null : _covered,
      nominees: _nominees.isEmpty ? null : _nominees,
      agentLabel: _opt(_agent),
      agentPhone: _opt(_phone),
      notes: _opt(_notes),
      topUpNote: _health ? _opt(_topUp) : null,
      roomRentNote: _health ? _opt(_roomRent) : null,
      ownedItemId: _motor && _vehicle.isNotEmpty ? _vehicle : null,
      endOn: _noEnd ? null : _end,
      cover: _opt(_cover),
      premium: _paysPremium ? _opt(_premium) : null,
      frequency: _paysPremium
          ? InsurancePolicyInputFrequency.fromJson(_frequency)
          : null,
      firstDueOn: _paysPremium ? _firstDue : null,
      graceDays: _paysPremium ? int.tryParse(_grace.text.trim()) : null,
    );
    final InsurancePolicyDetail d = await ref
        .read(insuranceControllerProvider)
        .run(
          (api) => api.create(input, key: _submission.keyFor(input.toJson())),
        );
    _submission.reset();
    if (mounted) {
      context.pushReplacement(AppRoutes.insurancePolicy(d.policy.id));
    }
  }

  /// Sends only what changed, with the shown version.
  Future<void> _update() async {
    final InsurancePolicyDetail d = _d!;
    final InsurancePolicy p = d.policy;
    final Map<String, Object?> before = <String, Object?>{
      'label': p.label,
      'insurer_label': p.insurerLabel,
      'ref_last4': p.refLast4,
      'covered_people': p.coveredPeople,
      'nominees': p.nominees,
      'agent_label': d.agentLabel,
      'agent_phone': d.agentPhone,
      'notes': d.notes,
      'top_up_note': d.topUpNote,
      'room_rent_note': d.roomRentNote,
      'owned_item_id': p.vehicle?.id,
      if (_editTerms) ...<String, Object?>{
        'start_on': p.term.startOn,
        'end_on': p.term.endOn,
        'cover': p.term.cover?.amount,
        'premium': p.term.premium?.amount,
        'frequency': p.term.frequency?.json,
        'grace_days': p.term.graceDays,
      },
    };
    final Map<String, Object?> after = <String, Object?>{
      ..._json(),
      if (_editTerms && _paysPremium && _nextDue != null)
        'next_due_on': _nextDue,
      'version': p.version,
    };
    final Map<String, Object?> body = partialPatch(
      before: before,
      after: after,
      textFields: _textFields,
    );
    await ref
        .read(insuranceControllerProvider)
        .run((api) => api.update(p.id, body));
    if (mounted) {
      context.pop();
    }
  }

  Future<void> _pickCurrency() async {
    final String? code = await showCurrencyPicker(context, selected: _currency);
    if (code != null && mounted) {
      setState(() => _currency = code);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    TextField field(
      TextEditingController c,
      String label,
      String key, {
      bool number = false,
      bool integer = false,
      String? help,
      int? maxLength,
      List<TextInputFormatter>? formatters,
      TextInputType? keyboard,
      int maxLines = 1,
    }) => TextField(
      key: ValueKey<String>('insurance.$key'),
      controller: c,
      maxLength: maxLength,
      maxLines: maxLines,
      inputFormatters: formatters,
      keyboardType:
          keyboard ??
          (integer
              ? TextInputType.number
              : number
              ? const TextInputType.numberWithOptions(decimal: true)
              : null),
      decoration: InputDecoration(
        labelText: label,
        helperText: help,
        helperMaxLines: 4,
        errorText: _fieldErrors[key],
        errorMaxLines: 4,
      ),
    );
    final DateTime first = DateTime(1950);
    final DateTime last = DateTime(2199, 12, 31);
    return ScrollableContent(
      children: <Widget>[
        if (_error != null)
          Padding(
            padding: const EdgeInsets.only(bottom: Insets.sm),
            child: Semantics(
              liveRegion: true,
              child: NoticeBanner(message: _error!, tone: NoticeTone.error),
            ),
          ),
        if (_editing && !_editTerms)
          Padding(
            padding: const EdgeInsets.only(bottom: Insets.sm),
            child: NoticeBanner(message: l10n.insTermsLocked),
          ),
        if (!_editing) ...<Widget>[
          DropdownButtonFormField<String>(
            initialValue: _kind,
            isExpanded: true,
            decoration: InputDecoration(labelText: l10n.insKind),
            items: <DropdownMenuItem<String>>[
              for (final String k in insuranceKinds)
                DropdownMenuItem<String>(
                  value: k,
                  child: Text(insuranceKindLabel(l10n, k)),
                ),
            ],
            onChanged: (String? k) => setState(() => _kind = k ?? _kind),
          ),
          SelectorField(
            key: const Key('insurance.currency'),
            label: l10n.insCurrency,
            value: _currency,
            icon: Icons.currency_exchange,
            helperText: l10n.insCurrencyHelp,
            errorText: _fieldErrors['currency'],
            onTap: _pickCurrency,
          ),
        ] else
          Padding(
            padding: const EdgeInsets.only(bottom: Insets.sm),
            child: Text(
              '${insuranceKindLabel(l10n, _kind)} · $_currency',
              style: Theme.of(context).textTheme.titleMedium,
            ),
          ),
        field(_label, l10n.insLabel, 'label', help: l10n.insLabelHelp),
        field(_insurer, l10n.insInsurer, 'insurer_label'),
        field(
          _ref,
          l10n.insRefLast4,
          'ref_last4',
          help: l10n.insRefLast4Help,
          maxLength: 4,
          formatters: <TextInputFormatter>[
            FilteringTextInputFormatter.allow(RegExp('[A-Za-z0-9]')),
          ],
        ),
        NameListField(
          label: l10n.insCoveredPeople,
          names: _covered,
          helperText: l10n.insNamesHelp,
          errorText: _fieldErrors['covered_people'],
          onChanged: (List<String> v) => setState(() => _covered = v),
        ),
        NameListField(
          label: l10n.insNominees,
          names: _nominees,
          helperText: l10n.insNamesHelp,
          errorText: _fieldErrors['nominees'],
          onChanged: (List<String> v) => setState(() => _nominees = v),
        ),
        if (_editTerms) ...<Widget>[
          FormSectionHeader(l10n.insTermSection),
          DateSelectorField(
            label: l10n.insStartOn,
            value: _start,
            firstDate: first,
            lastDate: last,
            errorText: _fieldErrors['start_on'],
            onChanged: (String? v) => setState(() => _start = v),
          ),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(l10n.insNoEndDate),
            subtitle: Text(l10n.insNoEndDateHelp),
            value: _noEnd,
            onChanged: (bool on) => setState(() => _noEnd = on),
          ),
          if (!_noEnd)
            DateSelectorField(
              label: l10n.insEndOn,
              value: _end,
              firstDate: first,
              lastDate: last,
              errorText: _fieldErrors['end_on'],
              onChanged: (String? v) => setState(() => _end = v),
            ),
          field(
            _cover,
            l10n.insCoverAmount(_currency),
            'cover',
            number: true,
            help: l10n.insCoverHelp,
          ),
          FormSectionHeader(l10n.insPremiumSection),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(l10n.insPaysPremium),
            subtitle: Text(l10n.insPaysPremiumHelp),
            value: _paysPremium,
            onChanged: (bool on) => setState(() => _paysPremium = on),
          ),
          if (_paysPremium) ...<Widget>[
            field(
              _premium,
              l10n.insPremiumAmount(_currency),
              'premium',
              number: true,
            ),
            DropdownButtonFormField<String>(
              initialValue: _frequency,
              isExpanded: true,
              decoration: InputDecoration(
                labelText: l10n.insFrequency,
                helperText: _editing ? l10n.insFrequencyChangeHelp : null,
                helperMaxLines: 3,
                errorText: _fieldErrors['frequency'],
              ),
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
            if (_editing)
              DateSelectorField(
                label: l10n.insNextDueOn,
                value: _nextDue,
                emptyLabel: l10n.insNextDueKeep,
                helperText: l10n.insNextDueHelp,
                firstDate: first,
                lastDate: last,
                clearable: true,
                errorText: _fieldErrors['next_due_on'],
                onChanged: (String? v) => setState(() => _nextDue = v),
              )
            else
              DateSelectorField(
                label: l10n.insFirstDueOn,
                value: _firstDue,
                emptyLabel: l10n.insFirstDueDefault,
                helperText: l10n.insFirstDueHelp,
                firstDate: first,
                lastDate: last,
                clearable: true,
                errorText: _fieldErrors['first_due_on'],
                onChanged: (String? v) => setState(() => _firstDue = v),
              ),
            field(
              _grace,
              l10n.insGraceDays,
              'grace_days',
              integer: true,
              help: l10n.insGraceHelp,
              formatters: <TextInputFormatter>[
                FilteringTextInputFormatter.digitsOnly,
              ],
            ),
          ],
        ],
        FormSectionHeader(l10n.insContactSection),
        field(_agent, l10n.insAgentLabel, 'agent_label'),
        field(
          _phone,
          l10n.insAgentPhone,
          'agent_phone',
          keyboard: TextInputType.phone,
          help: l10n.insAgentPhoneHelp,
        ),
        if (_health) ...<Widget>[
          field(_topUp, l10n.insTopUpNote, 'top_up_note', maxLines: 3),
          field(_roomRent, l10n.insRoomRentNote, 'room_rent_note', maxLines: 3),
        ],
        if (_motor)
          _VehiclePicker(
            value: _vehicle,
            errorText: _fieldErrors['owned_item_id'],
            onChanged: (String v) => setState(() => _vehicle = v),
          ),
        field(_notes, l10n.insNotes, 'notes', maxLines: 4),
        const SizedBox(height: Insets.md),
        FilledButton(
          onPressed: _busy ? null : _save,
          child: Text(_editing ? l10n.insSave : l10n.insAddPolicy),
        ),
      ],
    );
  }
}

/// Shows [message] in the nearest messenger, even when the form rebuilds.
void showSnackOver(BuildContext context, String message) {
  ScaffoldMessenger.maybeOf(context)
    ?..hideCurrentSnackBar()
    ..showSnackBar(SnackBar(content: Text(message)));
}

/// Motor only: the vehicle in Things I Own this policy covers.
class _VehiclePicker extends ConsumerWidget {
  const _VehiclePicker({
    required this.value,
    required this.onChanged,
    this.errorText,
  });

  final String value;
  final ValueChanged<String> onChanged;
  final String? errorText;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<OwnedItem>> items = ref.watch(
      accessoryChoicesProvider,
    );
    final List<OwnedItem> list = items.value ?? const <OwnedItem>[];
    final String chosen = list.any((OwnedItem i) => i.id == value) ? value : '';
    return DropdownButtonFormField<String>(
      key: ValueKey<int>(list.length),
      initialValue: chosen,
      isExpanded: true,
      decoration: InputDecoration(
        labelText: l10n.insVehicle,
        helperText: items.hasError ? l10n.insVehicleError : l10n.insVehicleHelp,
        helperMaxLines: 3,
        errorText: errorText,
      ),
      items: <DropdownMenuItem<String>>[
        DropdownMenuItem<String>(value: '', child: Text(l10n.insVehicleNone)),
        for (final OwnedItem i in list)
          DropdownMenuItem<String>(
            value: i.id,
            child: Text(i.name, overflow: TextOverflow.ellipsis),
          ),
      ],
      onChanged: (String? v) => onChanged(v ?? ''),
    );
  }
}
