import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/gift_register/application/gift_register_providers.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_widgets.dart';
import 'package:montra_mobile/features/people/presentation/people_pickers.dart';

/// Register settings: the suggestion rule (match last received, last + X %,
/// fixed by relation, average), shagun rounding, the relation table, the
/// default currency, and the one co-editor. The owner invites a friend
/// (they get access only once they accept), sees "Invitation pending" with
/// Cancel until then, and can remove the co-editor (access ends at once);
/// a co-editor can leave. A change made stale elsewhere is read again.
class GiftSettingsScreen extends ConsumerWidget {
  /// Creates the screen.
  const GiftSettingsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.giftSettingsTitle)),
      body: GiftValueView<GiftRegister>(
        value: ref.watch(giftSettingsProvider),
        onRetry: () => ref.invalidate(giftSettingsProvider),
        data: (GiftRegister r) =>
            _SettingsForm(key: ValueKey<int>(r.version), register: r),
      ),
    );
  }
}

class _SettingsForm extends ConsumerStatefulWidget {
  const _SettingsForm({required this.register, super.key});

  final GiftRegister register;

  @override
  ConsumerState<_SettingsForm> createState() => _SettingsFormState();
}

class _SettingsFormState extends ConsumerState<_SettingsForm> {
  late final GiftRegister _r = widget.register;
  late String _currency = _r.defaultCurrency;
  late String _kind = _r.rule.kind.json;
  late double _percent = _r.rule.percent.toDouble();
  late bool _rounding = _r.rule.shagunRounding;
  late final Map<String, TextEditingController> _amounts =
      <String, TextEditingController>{
        for (final String rel in giftRelations)
          rel: TextEditingController(
            text: _r.relationAmounts
                .where(
                  (GiftRelationAmount a) =>
                      a.relation.json == rel && a.amount.currency == _currency,
                )
                .firstOrNull
                ?.amount
                .amount,
          ),
      };
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    for (final TextEditingController c in _amounts.values) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final List<GiftRelationAmountItem> items = <GiftRelationAmountItem>[
      // Amounts in other currencies are kept as they are.
      for (final GiftRelationAmount a in _r.relationAmounts)
        if (a.amount.currency != _currency)
          GiftRelationAmountItem(
            relation: GiftRelationAmountItemRelation.fromJson(a.relation.json),
            amount: a.amount.amount,
            currency: a.amount.currency,
          ),
    ];
    for (final MapEntry<String, TextEditingController> e in _amounts.entries) {
      if (e.value.text.trim().isEmpty) {
        continue;
      }
      final String? v = readAmount(
        context,
        ref,
        e.value.text,
        currency: _currency,
      ).value;
      if (v == null) {
        setState(() => _error = l10n.amountInvalid);
        return;
      }
      items.add(
        GiftRelationAmountItem(
          relation: GiftRelationAmountItemRelation.fromJson(e.key),
          amount: v,
          currency: _currency,
        ),
      );
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref
          .read(giftActionsProvider)
          .updateSettings(
            GiftRegisterPatch(
              registerId: _r.role.json == 'owner' ? null : _r.id,
              version: _r.version,
              defaultCurrency: _currency,
              rule: GiftRule(
                kind: GiftRuleKind.fromJson(_kind),
                percent: _percent.round(),
                shagunRounding: _rounding,
              ),
              relationAmounts: items,
            ),
          );
      if (mounted) {
        showSnack(context, l10n.giftSettingsSaved);
      }
    } on Object catch (error) {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = giftError(l10n, error);
        });
      }
    }
  }

  /// A failed co-editor change: a stale register or an invitation answered
  /// meanwhile is read again; anything else is said.
  void _failed(Object error) {
    if (!mounted) {
      return;
    }
    final AppLocalizations l10n = context.l10n;
    if (giftStale(error) || giftNotFound(error)) {
      ref.invalidate(giftSettingsProvider);
      showSnack(
        context,
        giftStale(error) ? l10n.versionConflictReloaded : l10n.giftInviteGone,
      );
      return;
    }
    showSnack(context, giftError(l10n, error));
  }

  Future<void> _invite() async {
    final AppLocalizations l10n = context.l10n;
    final PersonChoice? p = await showPersonPicker(context);
    if (p == null || !mounted) {
      return;
    }
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.giftCoEditorInviteTitle(p.displayName),
      body: l10n.giftCoEditorInviteBody(p.displayName),
      confirmLabel: l10n.giftCoEditorInviteSend,
    );
    if (!ok || !mounted) {
      return;
    }
    try {
      await ref.read(giftActionsProvider).setCoEditor(p.userId, _r.version);
      if (mounted) {
        showSnack(context, l10n.giftInviteSent(p.displayName));
      }
    } on Object catch (error) {
      _failed(error);
    }
  }

  Future<void> _cancelInvitation(GiftOwnerInvitation inv) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.giftInviteCancelTitle,
      body: l10n.giftInviteCancelBody(
        inv.invitee.displayName ?? l10n.giftSomeoneElse,
      ),
      confirmLabel: l10n.giftInviteCancel,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    try {
      await ref.read(giftActionsProvider).cancelInvitation(_r.version);
      if (mounted) {
        showSnack(context, l10n.giftInviteCancelled);
      }
    } on Object catch (error) {
      _failed(error);
    }
  }

  Future<void> _removeCoEditor() async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.giftCoEditorRemoveTitle,
      body: l10n.giftCoEditorRemoveBody,
      confirmLabel: l10n.giftCoEditorRemove,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    try {
      await ref.read(giftActionsProvider).removeCoEditor(_r.version);
      if (mounted) {
        showSnack(context, l10n.giftCoEditorRemoved);
      }
    } on Object catch (error) {
      _failed(error);
    }
  }

  Future<void> _leave() async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.giftLeaveTitle,
      body: l10n.giftLeaveBody,
      confirmLabel: l10n.giftLeave,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    try {
      await ref.read(giftActionsProvider).leave(_r.id);
      if (mounted) {
        showSnack(context, l10n.giftLeft);
        context.go(AppRoutes.gifts);
      }
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, giftError(l10n, error));
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final bool owner = _r.role.json == 'owner';
    final GiftCoEditor? co = _r.coEditor;
    final GiftOwnerInvitation? invitation = _r.invitation;
    final String locale = giftLocale(context);
    return ListView(
      padding: const EdgeInsets.all(Insets.md),
      children: <Widget>[
        FormSectionHeader(l10n.giftRuleTitle),
        RadioGroup<String>(
          groupValue: _kind,
          onChanged: (String? v) => setState(() => _kind = v ?? _kind),
          child: Column(
            children: <Widget>[
              for (final String k in giftRuleKinds)
                RadioListTile<String>(
                  value: k,
                  title: Text(
                    giftRuleLabel(l10n, k, percent: _percent.round()),
                  ),
                ),
            ],
          ),
        ),
        if (_kind == 'last_plus_percent')
          Row(
            children: <Widget>[
              Expanded(
                child: Slider(
                  value: _percent,
                  max: 100,
                  divisions: 100,
                  label: '${_percent.round()} %',
                  semanticFormatterCallback: (double v) =>
                      l10n.giftPercentValue(v.round()),
                  onChanged: (double v) => setState(() => _percent = v),
                ),
              ),
              Text('${_percent.round()} %'),
            ],
          ),
        SwitchListTile(
          contentPadding: EdgeInsets.zero,
          title: Text(l10n.giftShagunRounding),
          subtitle: Text(l10n.giftShagunRoundingHelp),
          value: _rounding,
          onChanged: (bool v) => setState(() => _rounding = v),
        ),
        SelectorField(
          label: l10n.giftDefaultCurrency,
          value: _currency,
          icon: Icons.currency_exchange,
          onTap: () async {
            final String? c = await showCurrencyPicker(
              context,
              selected: _currency,
            );
            if (c != null && mounted) {
              setState(() {
                _currency = c;
                for (final MapEntry<String, TextEditingController> e
                    in _amounts.entries) {
                  e.value.text =
                      _r.relationAmounts
                          .where(
                            (GiftRelationAmount a) =>
                                a.relation.json == e.key &&
                                a.amount.currency == c,
                          )
                          .firstOrNull
                          ?.amount
                          .amount ??
                      '';
                }
              });
            }
          },
        ),
        FormSectionHeader(l10n.giftRelationTableTitle),
        Text(l10n.giftRelationTableHelp, style: theme.textTheme.bodySmall),
        for (final String rel in giftRelations)
          AmountField(
            controller: _amounts[rel]!,
            label: giftRelationLabel(l10n, rel),
            currency: _currency,
            isRequired: false,
          ),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.only(top: Insets.sm),
            child: Text(
              _error!,
              style: TextStyle(color: theme.colorScheme.error),
            ),
          ),
        const SizedBox(height: Insets.md),
        FilledButton(
          onPressed: _busy ? null : _save,
          child: Text(l10n.actionSave),
        ),
        FormSectionHeader(l10n.giftCoEditorTitle),
        Text(l10n.giftCoEditorHelp, style: theme.textTheme.bodySmall),
        const SizedBox(height: Insets.sm),
        if (owner && co == null && invitation == null)
          OutlinedButton.icon(
            onPressed: _invite,
            icon: const Icon(Icons.person_add_alt),
            label: Text(l10n.giftCoEditorInvite),
          ),
        if (owner && co == null && invitation != null) ...<Widget>[
          MergeSemantics(
            child: ListTile(
              contentPadding: EdgeInsets.zero,
              leading: const ExcludeSemantics(
                child: Icon(Icons.schedule_send_outlined),
              ),
              title: Text(
                l10n.giftInvitePendingTo(
                  invitation.invitee.displayName ?? l10n.giftSomeoneElse,
                ),
              ),
              subtitle: Text(
                l10n.giftInvitedOn(
                  LocalDates.displayDay(
                    invitation.invitedAt.toLocal(),
                    locale: locale,
                  ),
                ),
              ),
            ),
          ),
          Align(
            alignment: AlignmentDirectional.centerEnd,
            child: TextButton(
              onPressed: () => _cancelInvitation(invitation),
              child: Text(l10n.giftInviteCancel),
            ),
          ),
        ],
        // The co-editor shows only once they have accepted.
        if (owner && co != null) ...<Widget>[
          MergeSemantics(
            child: ListTile(
              contentPadding: EdgeInsets.zero,
              leading: InitialsAvatar(name: co.displayName ?? '?'),
              title: Text(co.displayName ?? l10n.giftSomeoneElse),
              subtitle: Text(
                l10n.giftCoEditorSince(
                  LocalDates.displayDay(co.since.toLocal(), locale: locale),
                ),
              ),
            ),
          ),
          Align(
            alignment: AlignmentDirectional.centerEnd,
            child: TextButton(
              onPressed: _removeCoEditor,
              child: Text(l10n.giftCoEditorRemove),
            ),
          ),
        ],
        if (!owner) ...<Widget>[
          Text(
            l10n.giftYouCoEdit(_r.owner.displayName ?? l10n.giftSomeoneElse),
          ),
          const SizedBox(height: Insets.sm),
          OutlinedButton(onPressed: _leave, child: Text(l10n.giftLeave)),
        ],
        FormSectionHeader(l10n.giftLimitsTitle),
        DetailRow(
          label: l10n.giftFamiliesTitle,
          value: l10n.giftLimitOf(_r.familyCount, _r.maxFamilies),
        ),
        DetailRow(
          label: l10n.giftGiftsLabel,
          value: l10n.giftLimitOf(_r.giftCount, _r.maxGifts),
        ),
        const SizedBox(height: Insets.sm),
        Text(_recordNotice(l10n), style: theme.textTheme.bodySmall),
      ],
    );
  }

  String _recordNotice(AppLocalizations l10n) => l10n.giftRecordNotice;
}
