import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/gift_register/application/gift_register_providers.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';
import 'package:montra_mobile/features/gift_register/presentation/family_picker.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_widgets.dart';

/// Adds an event (ours or theirs, with type, date, host family and planned
/// amount) or edits [eventId]. Condolence events start with suggestions
/// off. Their events can use the register's suggestion rule or a different
/// one for this event only. An edit made stale elsewhere is read again and
/// the user is told.
class GiftEventFormScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const GiftEventFormScreen({
    this.eventId,
    this.side,
    this.familyId,
    super.key,
  });

  /// The event to edit (null: a new one).
  final String? eventId;

  /// `ours` or `theirs` to start with.
  final String? side;

  /// Host family to start with.
  final String? familyId;

  @override
  ConsumerState<GiftEventFormScreen> createState() =>
      _GiftEventFormScreenState();
}

class _GiftEventFormScreenState extends ConsumerState<GiftEventFormScreen> {
  /// A stale edit was rejected and the event read again.
  bool _reloaded = false;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? id = widget.eventId;
    if (id == null) {
      return _EventForm(side: widget.side, familyId: widget.familyId);
    }
    return Scaffold(
      appBar: AppBar(title: Text(l10n.giftEventEdit)),
      body: GiftValueView<GiftEventDetail>(
        value: ref.watch(giftEventProvider(id)),
        onRetry: () => ref.invalidate(giftEventProvider(id)),
        data: (GiftEventDetail e) => _EventForm(
          key: ValueKey<int>(e.version),
          existing: e,
          embedded: true,
          reloaded: _reloaded,
          onStale: () {
            setState(() => _reloaded = true);
            ref.invalidate(giftEventProvider(id));
          },
        ),
      ),
    );
  }
}

class _EventForm extends ConsumerStatefulWidget {
  const _EventForm({
    this.existing,
    this.side,
    this.familyId,
    this.embedded = false,
    this.reloaded = false,
    this.onStale,
    super.key,
  });

  final GiftEventDetail? existing;
  final String? side;
  final String? familyId;
  final bool embedded;
  final bool reloaded;
  final VoidCallback? onStale;

  @override
  ConsumerState<_EventForm> createState() => _EventFormState();
}

class _EventFormState extends ConsumerState<_EventForm> {
  late final GiftEventDetail? _e = widget.existing;
  late final TextEditingController _title = TextEditingController(
    text: _e?.title,
  );
  late final TextEditingController _notes = TextEditingController(
    text: _e?.notes,
  );
  late final TextEditingController _planned = TextEditingController(
    text: _e?.planned?.amount,
  );
  late String _type = _e?.eventType.json ?? 'wedding';
  late String _side = _e?.side.json ?? widget.side ?? 'theirs';
  late String? _date = _e?.eventDate;
  late FamilyChoice? _host = _e?.hostFamily == null
      ? null
      : FamilyChoice(id: _e!.hostFamily!.id, name: _e.hostFamily!.name);
  late String? _currency = _e?.planned?.currency;
  late bool _suggestions = _e?.suggestionsEnabled ?? true;
  bool _suggestionsTouched = false;
  // This event's own suggestion rule (otherwise the register's).
  late bool _override = _e?.ruleOverride != null;
  late String _ruleKind = _e?.ruleOverride?.kind.json ?? 'match_last';
  late double _rulePercent = (_e?.ruleOverride?.percent ?? 10).toDouble();
  late bool _ruleRounding = _e?.ruleOverride?.shagunRounding ?? false;
  bool _ruleTouched = false;
  late final String _key = ref.read(giftActionsProvider).newKey();
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    final String? fid = widget.familyId;
    if (_e == null && fid != null) {
      ref.read(giftFamilyProvider(fid).future).then((GiftFamilyDetail f) {
        if (mounted && _host == null) {
          setState(() => _host = FamilyChoice(id: f.id, name: f.name));
        }
      }, onError: (Object _) {});
    }
  }

  @override
  void dispose() {
    _title.dispose();
    _notes.dispose();
    _planned.dispose();
    super.dispose();
  }

  /// The event's own rule, when it has one.
  GiftRule? get _rule => _override
      ? GiftRule(
          kind: GiftRuleKind.fromJson(_ruleKind),
          percent: _rulePercent.round(),
          shagunRounding: _ruleRounding,
        )
      : null;

  /// Turns the event's own rule on or off; it starts as a copy of the
  /// register's rule.
  void _setOverride(bool on, GiftRule? registerRule) => setState(() {
    _override = on;
    if (on && !_ruleTouched && _e?.ruleOverride == null) {
      final GiftRule? r = registerRule;
      if (r != null) {
        _ruleKind = r.kind.json;
        _rulePercent = r.percent.toDouble();
        _ruleRounding = r.shagunRounding;
      }
    }
    _ruleTouched = true;
  });

  Future<void> _pickHost() async {
    final FamilyChoice? c = await showGiftFamilyPicker(context);
    if (c != null && mounted) {
      setState(() => _host = c);
    }
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final String? date = _date;
    if (_title.text.trim().isEmpty || date == null) {
      setState(() => _error = l10n.giftEventRequired);
      return;
    }
    String? planned;
    if (_side == 'theirs' && _planned.text.trim().isNotEmpty) {
      final String cur =
          _currency ??
          ref.read(giftSettingsProvider).value?.defaultCurrency ??
          'INR';
      planned = readAmount(context, ref, _planned.text, currency: cur).value;
      if (planned == null) {
        setState(() => _error = l10n.amountInvalid);
        return;
      }
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    // The rule matters only while suggestions are on for their event.
    final bool ruled = _side == 'theirs' && _suggestions;
    try {
      final GiftActions a = ref.read(giftActionsProvider);
      final GiftEventDetail? e = _e;
      final GiftEventDetail saved;
      if (e == null) {
        final FamilyChoice? host = _side == 'theirs' ? _host : null;
        saved = await a.createEvent(
          GiftEventInput(
            registerId: ref.read(giftRegisterSelectionProvider),
            title: _title.text.trim(),
            eventType: GiftEventInputEventType.fromJson(_type),
            eventDate: date,
            side: GiftEventInputSide.fromJson(_side),
            hostFamilyId: host?.id,
            hostFamilyName: host != null && host.id == null ? host.name : null,
            notes: _notes.text.trim().isEmpty ? null : _notes.text.trim(),
            plannedAmount: planned,
            plannedCurrency: planned == null ? null : _currency,
            suggestionsEnabled: _suggestionsTouched ? _suggestions : null,
            ruleOverride: ruled ? _rule : null,
          ),
          _key,
        );
      } else {
        final List<GiftEventPatchClearItem> clear = <GiftEventPatchClearItem>[
          if (_notes.text.trim().isEmpty && e.notes != null)
            GiftEventPatchClearItem.notes,
          if (planned == null && e.planned != null)
            GiftEventPatchClearItem.plannedAmount,
          if (_host == null && e.hostFamily != null)
            GiftEventPatchClearItem.hostFamilyId,
          if (ruled && !_override && e.ruleOverride != null)
            GiftEventPatchClearItem.ruleOverride,
        ];
        saved = await a.updateEvent(
          e.id,
          GiftEventPatch(
            version: e.version,
            title: _title.text.trim(),
            eventType: GiftEventPatchEventType.fromJson(_type),
            eventDate: date,
            hostFamilyId: _host?.id != e.hostFamily?.id ? _host?.id : null,
            notes: _notes.text.trim().isEmpty ? null : _notes.text.trim(),
            plannedAmount: planned,
            plannedCurrency: planned == null ? null : _currency,
            suggestionsEnabled: _suggestions,
            ruleOverride: ruled ? _rule : null,
            clear: clear.isEmpty ? null : clear,
          ),
        );
      }
      if (!mounted) {
        return;
      }
      if (e == null) {
        context.pushReplacement(AppRoutes.giftEvent(saved.id));
      } else {
        context.pop();
      }
    } on Object catch (error) {
      if (!mounted) {
        return;
      }
      if (_e != null && giftStale(error)) {
        widget.onStale?.call();
        setState(() => _busy = false);
        return;
      }
      setState(() {
        _busy = false;
        _error = giftError(l10n, error);
      });
    }
  }

  List<Widget> _ruleFields(AppLocalizations l10n, GiftRule? registerRule) =>
      <Widget>[
        FormSectionHeader(l10n.giftRuleTitle),
        RadioGroup<bool>(
          groupValue: _override,
          onChanged: (bool? v) => _setOverride(v ?? false, registerRule),
          child: Column(
            children: <Widget>[
              RadioListTile<bool>(
                contentPadding: EdgeInsets.zero,
                value: false,
                title: Text(l10n.giftRuleOverrideRegister),
                subtitle: registerRule == null
                    ? null
                    : Text(
                        l10n.giftRuleOverrideRegisterNow(
                          giftRuleText(l10n, registerRule),
                        ),
                      ),
              ),
              RadioListTile<bool>(
                contentPadding: EdgeInsets.zero,
                value: true,
                title: Text(l10n.giftRuleOverrideEvent),
              ),
            ],
          ),
        ),
        if (_override) ...<Widget>[
          RadioGroup<String>(
            groupValue: _ruleKind,
            onChanged: (String? v) => setState(() {
              _ruleKind = v ?? _ruleKind;
              _ruleTouched = true;
            }),
            child: Column(
              children: <Widget>[
                for (final String k in giftRuleKinds)
                  RadioListTile<String>(
                    contentPadding: const EdgeInsetsDirectional.only(
                      start: Insets.md,
                    ),
                    value: k,
                    title: Text(
                      giftRuleLabel(l10n, k, percent: _rulePercent.round()),
                    ),
                  ),
              ],
            ),
          ),
          if (_ruleKind == 'last_plus_percent')
            Row(
              children: <Widget>[
                Expanded(
                  child: Slider(
                    value: _rulePercent,
                    max: 100,
                    divisions: 100,
                    label: '${_rulePercent.round()} %',
                    semanticFormatterCallback: (double v) =>
                        l10n.giftPercentValue(v.round()),
                    onChanged: (double v) => setState(() {
                      _rulePercent = v;
                      _ruleTouched = true;
                    }),
                  ),
                ),
                ExcludeSemantics(child: Text('${_rulePercent.round()} %')),
              ],
            ),
          SwitchListTile(
            contentPadding: const EdgeInsetsDirectional.only(start: Insets.md),
            title: Text(l10n.giftShagunRounding),
            subtitle: Text(l10n.giftShagunRoundingHelp),
            value: _ruleRounding,
            onChanged: (bool v) => setState(() {
              _ruleRounding = v;
              _ruleTouched = true;
            }),
          ),
        ],
      ];

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final GiftRegister? register = ref.watch(giftSettingsProvider).value;
    final String defaultCurrency = register?.defaultCurrency ?? 'INR';
    final String currency = _currency ?? defaultCurrency;
    final Widget form = ListView(
      padding: const EdgeInsets.all(Insets.md),
      children: <Widget>[
        if (widget.reloaded) ...<Widget>[
          NoticeBanner(
            tone: NoticeTone.warning,
            message: l10n.versionConflictReloaded,
          ),
          const SizedBox(height: Insets.md),
        ],
        if (_e == null)
          SegmentedButton<String>(
            segments: <ButtonSegment<String>>[
              ButtonSegment<String>(
                value: 'theirs',
                label: Text(l10n.giftSideTheirs),
              ),
              ButtonSegment<String>(
                value: 'ours',
                label: Text(l10n.giftSideOurs),
              ),
            ],
            selected: <String>{_side},
            onSelectionChanged: (Set<String> s) =>
                setState(() => _side = s.first),
          ),
        const SizedBox(height: Insets.md),
        TextField(
          controller: _title,
          maxLength: 120,
          textInputAction: TextInputAction.next,
          decoration: InputDecoration(
            labelText: l10n.giftEventName,
            hintText: l10n.giftEventNameHint,
          ),
        ),
        DropdownButtonFormField<String>(
          initialValue: _type,
          decoration: InputDecoration(labelText: l10n.giftEventType),
          items: <DropdownMenuItem<String>>[
            for (final String t in giftEventTypes)
              DropdownMenuItem<String>(
                value: t,
                child: Text(giftEventTypeLabel(l10n, t)),
              ),
          ],
          onChanged: (String? v) => setState(() {
            _type = v ?? 'other';
            if (!_suggestionsTouched) {
              _suggestions = !giftQuiet(_type);
            }
          }),
        ),
        const SizedBox(height: Insets.md),
        DateSelectorField(
          label: l10n.giftEventDate,
          value: _date,
          firstDate: DateTime(1970),
          lastDate: DateTime(LocalDates.today().year + 5),
          onChanged: (String? v) => setState(() => _date = v),
        ),
        if (_side == 'theirs') ...<Widget>[
          const SizedBox(height: Insets.md),
          SelectorField(
            label: l10n.giftHostFamily,
            value: _host?.id == null && _host != null
                ? l10n.giftNewCard(_host!.name)
                : _host?.name,
            placeholder: l10n.giftHostFamilyNone,
            icon: Icons.family_restroom,
            onTap: _pickHost,
            onClear: _host == null ? null : () => setState(() => _host = null),
          ),
          const SizedBox(height: Insets.md),
          Row(
            children: <Widget>[
              Expanded(
                child: AmountField(
                  controller: _planned,
                  label: l10n.giftPlannedAmount,
                  currency: currency,
                  isRequired: false,
                ),
              ),
              TextButton(
                onPressed: () async {
                  final String? c = await showCurrencyPicker(
                    context,
                    selected: currency,
                  );
                  if (c != null && mounted) {
                    setState(() => _currency = c);
                  }
                },
                child: Text(currency, semanticsLabel: l10n.giftCurrency),
              ),
            ],
          ),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(l10n.giftSuggestionsSwitch),
            subtitle: giftQuiet(_type) ? Text(l10n.giftQuietHint) : null,
            value: _suggestions,
            onChanged: (bool v) => setState(() {
              _suggestions = v;
              _suggestionsTouched = true;
            }),
          ),
          if (_suggestions) ..._ruleFields(l10n, register?.rule),
        ],
        TextField(
          controller: _notes,
          maxLength: 2000,
          minLines: 1,
          maxLines: 4,
          decoration: InputDecoration(labelText: l10n.giftNotes),
        ),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.only(bottom: Insets.sm),
            child: Text(
              _error!,
              style: TextStyle(color: Theme.of(context).colorScheme.error),
            ),
          ),
        FilledButton(
          onPressed: _busy ? null : _save,
          child: Text(l10n.actionSave),
        ),
      ],
    );
    if (widget.embedded) {
      return form;
    }
    return Scaffold(
      appBar: AppBar(title: Text(l10n.giftAddEvent)),
      body: form,
    );
  }
}
