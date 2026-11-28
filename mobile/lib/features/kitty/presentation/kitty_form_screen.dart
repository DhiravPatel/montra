import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/kitty/application/kitty_providers.dart';
import 'package:montra_mobile/features/kitty/data/kitty_api.dart';
import 'package:montra_mobile/features/kitty/domain/kitty_display.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_widgets.dart';
import 'package:montra_mobile/features/people/application/people_providers.dart';

/// Starts a kitty in a group ([kittyId] null; with an `Idempotency-Key`,
/// so a retry never starts two) or edits one's settings (with its
/// `version`). The holder and pledges change only while it is a draft;
/// nobody becomes a holder without accepting.
class KittyFormScreen extends ConsumerWidget {
  /// Creates the form for group [groupId]; [kittyId] switches to editing.
  const KittyFormScreen({required this.groupId, this.kittyId, super.key});

  /// The group.
  final String groupId;

  /// The kitty to edit, or null to start one.
  final String? kittyId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String title = kittyId == null ? l10n.ktNew : l10n.ktSettingsTitle;
    final AsyncValue<GroupDetail> group = ref.watch(
      groupDetailProvider(groupId),
    );
    final String? id = kittyId;
    final AsyncValue<KittyDetailDto>? kitty = id == null
        ? null
        : ref.watch(kittyDetailProvider(id));
    final GroupDetail? g = group.value;
    final KittyDetailDto? k = kitty?.value;
    if (g != null && (id == null || k != null)) {
      if (k != null && !k.permissions.canEdit) {
        return Scaffold(
          appBar: AppBar(title: Text(title)),
          body: KittyPermissionDenied(message: l10n.ktCannotEdit),
        );
      }
      return _KittyForm(group: g, original: k);
    }
    final Object? error = group.hasError && !group.isLoading
        ? group.error
        : (kitty != null && kitty.hasError && !kitty.isLoading)
        ? kitty.error
        : null;
    return Scaffold(
      appBar: AppBar(title: Text(title)),
      body: error != null
          ? KittyLoadError(
              groupId: groupId,
              error: error,
              onRetry: () {
                ref.invalidate(groupDetailProvider(groupId));
                if (id != null) {
                  ref.invalidate(kittyDetailProvider(id));
                }
              },
            )
          : const LoadingStateView(),
    );
  }
}

class _MemberDraft {
  _MemberDraft({required this.included, String amount = '', String shares = ''})
    : amount = TextEditingController(text: amount),
      shares = TextEditingController(text: shares);

  bool included;
  final TextEditingController amount;
  final TextEditingController shares;

  void dispose() {
    amount.dispose();
    shares.dispose();
  }
}

class _KittyForm extends ConsumerStatefulWidget {
  const _KittyForm({required this.group, this.original});

  final GroupDetail group;
  final KittyDetailDto? original;

  @override
  ConsumerState<_KittyForm> createState() => _KittyFormState();
}

class _KittyFormState extends ConsumerState<_KittyForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _name = TextEditingController();
  final TextEditingController _perPerson = TextEditingController();
  final TextEditingController _total = TextEditingController();
  final TextEditingController _alert = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  final Map<String, _MemberDraft> _members = <String, _MemberDraft>{};

  late String _currency = widget.group.baseCurrency;
  String? _holderId;
  String _method = 'equal';
  bool _byTotal = false;
  String _rule = 'return_by_usage';
  String _treatment = 'holder_absorbs';
  String _basis = 'pledge_method';
  bool _monthly = false;
  String _leftover = 'carry_over';
  bool _start = true;
  bool _changePledges = false;
  ServerFormErrors _errors = ServerFormErrors.none;
  bool _conflictReloaded = false;

  static const Map<String, String> _fields = <String, String>{
    'name': 'name',
    'currency': 'currency',
    'holder_user_id': 'holder',
    'pledge_method': 'pledge',
    'pledge_total': 'pledge',
    'pledge_per_person': 'pledge',
    'members': 'pledge',
    'pledges': 'pledge',
    'alert_level': 'alert',
    'close_rule': 'rule',
    'unexplained_treatment': 'rule',
    'top_up_basis': 'rule',
    'repeat': 'repeat',
    'repeat_leftover': 'repeat',
  };

  KittyDetailDto? get _original => widget.original;
  bool get _editing => _original != null;
  bool get _draft =>
      _original == null || _original!.state == KittyDetailDtoState.draft;
  bool get _pledgesEditable => !_editing || (_draft && _changePledges);

  List<GroupMemberDto> get _active => <GroupMemberDto>[
    for (final GroupMemberDto m in widget.group.members)
      if (m.status == GroupMemberDtoStatus.active) m,
  ];

  @override
  void initState() {
    super.initState();
    final KittyDetailDto? k = _original;
    final Map<String, KittyMemberDto> current = <String, KittyMemberDto>{
      for (final KittyMemberDto m in k?.members ?? const <KittyMemberDto>[])
        if (m.inKitty) m.person.userId: m,
    };
    for (final GroupMemberDto m in _active) {
      final KittyMemberDto? km = current[m.userId];
      _members[m.userId] = _MemberDraft(
        included: k == null || km != null,
        amount: km?.pledged?.amount ?? '',
        shares: km?.pledgeShares?.toString() ?? '',
      );
    }
    if (k == null) {
      return;
    }
    _name.text = k.name;
    _currency = k.currency;
    _holderId = k.holder.userId;
    _method = k.pledgeMethod.json;
    _rule = k.closeRule.json;
    _treatment = k.unexplainedTreatment.json;
    _basis = k.topUpBasis.json;
    _monthly = k.repeat == KittyDetailDtoRepeat.monthly;
    _leftover = k.repeatLeftover.json;
    _alert.text = k.alertLevel?.amount ?? '';
  }

  @override
  void dispose() {
    _name.dispose();
    _perPerson.dispose();
    _total.dispose();
    _alert.dispose();
    for (final _MemberDraft d in _members.values) {
      d.dispose();
    }
    super.dispose();
  }

  String _memberName(String userId) {
    final String? me = ref.read(currentUserIdProvider);
    for (final GroupMemberDto m in widget.group.members) {
      if (m.userId == userId) {
        return userId == me
            ? context.l10n.groupMemberYou(m.displayName)
            : m.displayName;
      }
    }
    return context.l10n.ktSomeone;
  }

  String? _amount(String text) {
    if (text.trim().isEmpty) {
      return null;
    }
    return readAmount(context, ref, text, currency: _currency).value;
  }

  Future<void> _pickCurrency() async {
    final String? code = await showCurrencyPicker(context, selected: _currency);
    if (code != null && mounted) {
      setState(() => _currency = code);
    }
  }

  Future<void> _pickHolder() async {
    final AppLocalizations l10n = context.l10n;
    final String? me = ref.read(currentUserIdProvider);
    final String? picked = await showOptionSheet<String>(
      context,
      title: l10n.ktHolderLabel,
      selected: _holderId ?? me,
      options: <SheetOption<String>>[
        for (final GroupMemberDto m in _active)
          SheetOption<String>(
            value: m.userId,
            label: _memberName(m.userId),
            icon: Icons.person_outline,
          ),
      ],
    );
    if (picked != null && mounted) {
      setState(() {
        _holderId = picked;
        _members[picked]?.included = true;
      });
    }
  }

  KittyPledgeInput _pledges() => KittyPledgeInput(
    pledgeMethod: KittyPledgeInputPledgeMethod.fromJson(_method),
    pledgeTotal: _method == 'shares' || (_method == 'equal' && _byTotal)
        ? _amount(_total.text)
        : null,
    pledgePerPerson: _method == 'equal' && !_byTotal
        ? _amount(_perPerson.text)
        : null,
    members: <KittyMemberInput>[
      for (final MapEntry<String, _MemberDraft> e in _members.entries)
        if (e.value.included)
          KittyMemberInput(
            userId: e.key,
            amount: _method == 'custom'
                ? (_amount(e.value.amount.text) ?? '0')
                : null,
            shares: _method == 'shares'
                ? int.tryParse(e.value.shares.text.trim())
                : null,
          ),
    ],
  );

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _errors = ServerFormErrors.none;
      _conflictReloaded = false;
    });
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    if (_pledgesEditable &&
        !_members.values.any((_MemberDraft d) => d.included)) {
      setState(
        () => _errors = ServerFormErrors(
          fields: <String, String>{'pledge': l10n.ktNeedMembers},
        ),
      );
      return;
    }
    final KittyApi api = ref.read(kittyApiProvider);
    final GoRouter router = GoRouter.of(context);
    final KittyDetailDto? original = _original;
    final String groupId = widget.group.id;
    try {
      if (original == null) {
        final KittyPledgeInput p = _pledges();
        final KittyInput input = KittyInput(
          name: _name.text.trim(),
          currency: _currency,
          holderUserId: _holderId,
          pledgeMethod: KittyInputPledgeMethod.fromJson(_method),
          pledgeTotal: p.pledgeTotal,
          pledgePerPerson: p.pledgePerPerson,
          members: p.members,
          alertLevel: _amount(_alert.text),
          closeRule: KittyInputCloseRule.fromJson(_rule),
          unexplainedTreatment: KittyInputUnexplainedTreatment.fromJson(
            _treatment,
          ),
          topUpBasis: KittyInputTopUpBasis.fromJson(_basis),
          repeat: _monthly ? KittyInputRepeat.monthly : KittyInputRepeat.none,
          repeatLeftover: _monthly
              ? KittyInputRepeatLeftover.fromJson(_leftover)
              : null,
          start: _start,
        );
        final KittyDetailDto saved = await api.create(
          groupId,
          input,
          key: _submission.keyFor(input.toJson()),
        );
        _submission.reset();
        if (!mounted) {
          return;
        }
        ref.read(kittyRevisionProvider.notifier).bump();
        showSnack(context, l10n.ktCreated);
        unawaited(
          router.pushReplacement(AppRoutes.groupKitty(groupId, saved.id)),
        );
        return;
      }
      final String alert = _alert.text.trim();
      final String? holder = _draft && _holderId != original.holder.userId
          ? _holderId
          : null;
      final KittyPatch patch = KittyPatch(
        version: original.version,
        name: _name.text.trim() == original.name ? null : _name.text.trim(),
        alertLevel: alert.isEmpty
            ? (original.alertLevel == null ? null : '')
            : _amount(alert),
        closeRule: KittyPatchCloseRule.fromJson(_rule),
        unexplainedTreatment: KittyPatchUnexplainedTreatment.fromJson(
          _treatment,
        ),
        topUpBasis: KittyPatchTopUpBasis.fromJson(_basis),
        repeatLeftover: original.repeat == KittyDetailDtoRepeat.monthly
            ? KittyPatchRepeatLeftover.fromJson(_leftover)
            : null,
        holderUserId: holder,
        pledges: _pledgesEditable ? _pledges() : null,
      );
      await ref
          .read(kittyDetailProvider(original.id).notifier)
          .apply(() => api.update(original.id, patch));
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.ktSaved);
      if (router.canPop()) {
        router.pop();
      } else {
        router.go(AppRoutes.groupKitty(groupId, original.id));
      }
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (error.code == ErrorObjectCode.versionConflict && original != null) {
        ref.invalidate(kittyDetailProvider(original.id));
        setState(() => _conflictReloaded = true);
        return;
      }
      setState(() => _errors = kittyFormErrors(l10n, error, fieldMap: _fields));
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String? general = _errors.general;
    final String? me = ref.watch(currentUserIdProvider);
    final String holderId = _holderId ?? me ?? '';
    return Scaffold(
      appBar: AppBar(title: Text(_editing ? l10n.ktSettingsTitle : l10n.ktNew)),
      body: Form(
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
            if (!_editing) ...<Widget>[
              Text(l10n.ktFormIntro, style: theme.textTheme.bodyMedium),
              const SizedBox(height: Insets.md),
            ],
            TextFormField(
              controller: _name,
              maxLength: 60,
              textInputAction: TextInputAction.next,
              decoration: InputDecoration(
                labelText: l10n.ktNameLabel,
                helperText: l10n.ktNameHelp,
                errorText: _errors['name'],
                counterText: '',
              ),
              validator: (String? v) =>
                  (v ?? '').trim().isEmpty ? l10n.validationRequired : null,
            ),
            const SizedBox(height: Insets.md),
            SelectorField(
              label: l10n.currencyFieldLabel,
              value: _currency,
              icon: Icons.currency_exchange,
              helperText: l10n.ktCurrencyHelp,
              errorText: _errors['currency'],
              onTap: _editing ? null : _pickCurrency,
            ),
            const SizedBox(height: Insets.md),
            SelectorField(
              label: l10n.ktHolderLabel,
              value: _memberName(holderId),
              icon: Icons.front_hand_outlined,
              helperText: holderId == me
                  ? l10n.ktHolderHelpMe
                  : l10n.ktHolderHelpOther,
              errorText: _errors['holder'],
              onTap: _draft ? _pickHolder : null,
            ),
            FormSectionHeader(l10n.ktPledgeSection),
            if (_editing && _draft)
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(l10n.ktChangePledges),
                value: _changePledges,
                onChanged: (bool v) => setState(() => _changePledges = v),
              ),
            if (_editing && !_draft)
              Text(l10n.ktPledgesLocked, style: theme.textTheme.bodySmall),
            if (_pledgesEditable) ..._pledgeEditor(l10n, theme),
            FormSectionHeader(l10n.ktAlertSection),
            AmountField(
              controller: _alert,
              label: l10n.optionalLabel(l10n.ktAlertLabel),
              currency: _currency,
              isRequired: false,
              helperText: l10n.ktAlertHelp,
              errorText: _errors['alert'],
            ),
            FormSectionHeader(l10n.ktCloseRuleLabel),
            _Radios(
              value: _rule,
              options: <(String, String, String?)>[
                for (final String r in kittyCloseRules)
                  (r, closeRuleLabel(l10n, r), closeRuleHelp(l10n, r)),
              ],
              onChanged: (String v) => setState(() => _rule = v),
            ),
            if (_errors['rule'] case final String e)
              Text(
                e,
                style: theme.textTheme.bodySmall?.copyWith(
                  color: theme.colorScheme.error,
                ),
              ),
            FormSectionHeader(l10n.ktTreatmentLabel),
            _Radios(
              value: _treatment,
              options: <(String, String, String?)>[
                (
                  'holder_absorbs',
                  l10n.ktTreatmentHolder,
                  l10n.ktTreatmentHolderHelp,
                ),
                (
                  'split_equally',
                  l10n.ktTreatmentSplit,
                  l10n.ktTreatmentSplitHelp,
                ),
              ],
              onChanged: (String v) => setState(() => _treatment = v),
            ),
            FormSectionHeader(l10n.ktBasisLabel),
            _Radios(
              value: _basis,
              options: <(String, String, String?)>[
                ('pledge_method', l10n.ktBasisPledge, null),
                ('spend_so_far', l10n.ktBasisSpend, null),
              ],
              onChanged: (String v) => setState(() => _basis = v),
            ),
            FormSectionHeader(l10n.ktRepeatSection),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(l10n.ktRepeatMonthly),
              subtitle: Text(l10n.ktRepeatHelp),
              value: _monthly,
              onChanged: _editing
                  ? null
                  : (bool v) => setState(() => _monthly = v),
            ),
            if (_monthly)
              _Radios(
                value: _leftover,
                options: <(String, String, String?)>[
                  ('carry_over', l10n.ktLeftoverCarry, null),
                  ('return', l10n.ktLeftoverReturn, null),
                ],
                onChanged: (String v) => setState(() => _leftover = v),
              ),
            if (_errors['repeat'] case final String e)
              Text(
                e,
                style: theme.textTheme.bodySmall?.copyWith(
                  color: theme.colorScheme.error,
                ),
              ),
            if (!_editing) ...<Widget>[
              const SizedBox(height: Insets.md),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(l10n.ktStartNow),
                subtitle: Text(
                  holderId == me
                      ? l10n.ktStartNowHelp
                      : l10n.ktStartNowHelpOther(_memberName(holderId)),
                ),
                value: _start,
                onChanged: (bool v) => setState(() => _start = v),
              ),
            ],
            const SizedBox(height: Insets.lg),
            SubmitButton(
              label: _editing ? l10n.actionSave : l10n.ktCreate,
              onPressed: _submit,
            ),
            const SizedBox(height: Insets.sm),
            Text(l10n.ktNeverMovesMoney, style: theme.textTheme.bodySmall),
            const SizedBox(height: Insets.lg),
          ],
        ),
      ),
    );
  }

  List<Widget> _pledgeEditor(AppLocalizations l10n, ThemeData theme) {
    return <Widget>[
      Wrap(
        spacing: Insets.xs,
        runSpacing: Insets.xs,
        children: <Widget>[
          for (final String m in const <String>['equal', 'custom', 'shares'])
            ChoiceChip(
              label: Text(pledgeMethodLabel(l10n, m)),
              selected: _method == m,
              onSelected: (_) => setState(() => _method = m),
            ),
        ],
      ),
      const SizedBox(height: Insets.sm),
      if (_method == 'equal') ...<Widget>[
        _Radios(
          value: _byTotal ? 'total' : 'each',
          options: <(String, String, String?)>[
            ('each', l10n.ktEqualEach, null),
            ('total', l10n.ktEqualTotal, null),
          ],
          onChanged: (String v) => setState(() => _byTotal = v == 'total'),
        ),
        AmountField(
          controller: _byTotal ? _total : _perPerson,
          label: _byTotal ? l10n.ktPledgeTotal : l10n.ktPledgeEach,
          currency: _currency,
          isRequired: false,
          allowZero: true,
        ),
      ],
      if (_method == 'shares')
        AmountField(
          controller: _total,
          label: l10n.ktPledgeTotal,
          currency: _currency,
          isRequired: false,
          allowZero: true,
          helperText: l10n.ktSharesHelp,
        ),
      const SizedBox(height: Insets.sm),
      Text(l10n.ktMembersIncluded, style: theme.textTheme.titleSmall),
      for (final MapEntry<String, _MemberDraft> e
          in _members.entries) ...<Widget>[
        CheckboxListTile(
          contentPadding: EdgeInsets.zero,
          value: e.value.included,
          title: Text(_memberName(e.key)),
          onChanged: e.key == (_holderId ?? ref.read(currentUserIdProvider))
              ? null
              : (bool? v) => setState(() => e.value.included = v ?? false),
        ),
        if (e.value.included && _method == 'custom')
          Padding(
            padding: const EdgeInsetsDirectional.only(start: Insets.lg),
            child: AmountField(
              controller: e.value.amount,
              label: l10n.ktPledgeFor(_memberName(e.key)),
              currency: _currency,
              isRequired: false,
              allowZero: true,
            ),
          ),
        if (e.value.included && _method == 'shares')
          Padding(
            padding: const EdgeInsetsDirectional.only(start: Insets.lg),
            child: TextFormField(
              controller: e.value.shares,
              keyboardType: TextInputType.number,
              decoration: InputDecoration(
                labelText: l10n.ktSharesFor(_memberName(e.key)),
                hintText: '1',
              ),
              validator: (String? v) {
                final String t = (v ?? '').trim();
                if (t.isEmpty) {
                  return null;
                }
                final int? n = int.tryParse(t);
                return n == null || n < 0 || n > 1000
                    ? l10n.ktSharesInvalid
                    : null;
              },
            ),
          ),
      ],
      if (_errors['pledge'] case final String e)
        Text(
          e,
          style: theme.textTheme.bodySmall?.copyWith(
            color: theme.colorScheme.error,
          ),
        ),
    ];
  }
}

class _Radios extends StatelessWidget {
  const _Radios({
    required this.value,
    required this.options,
    required this.onChanged,
  });

  final String value;
  final List<(String, String, String?)> options;
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context) => RadioGroup<String>(
    groupValue: value,
    onChanged: (String? v) {
      if (v != null) {
        onChanged(v);
      }
    },
    child: Column(
      children: <Widget>[
        for (final (String v, String label, String? help) in options)
          RadioListTile<String>(
            contentPadding: EdgeInsets.zero,
            value: v,
            title: Text(label),
            subtitle: help == null || help.isEmpty ? null : Text(help),
          ),
      ],
    ),
  );
}
