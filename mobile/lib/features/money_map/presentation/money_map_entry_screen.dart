import 'package:flutter/material.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/money_map/application/money_map_providers.dart';
import 'package:montra_mobile/features/money_map/data/money_map_api.dart';
import 'package:montra_mobile/features/money_map/domain/money_map_display.dart';
import 'package:montra_mobile/features/money_map/presentation/money_map_widgets.dart';

/// Adds (no [entryId]) or edits an entry of [section]. Pulled entries show
/// their live record and take only the fields that add to it. A save or
/// delete of an entry that changed somewhere else (`VERSION_CONFLICT`)
/// reloads the section, and the form shows what is stored now.
class MoneyMapEntryScreen extends ConsumerWidget {
  /// Creates the screen.
  const MoneyMapEntryScreen({required this.section, this.entryId, super.key});

  /// Section key.
  final String section;

  /// The entry being edited.
  final String? entryId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String? id = entryId;
    if (id == null) {
      return Scaffold(
        appBar: AppBar(title: Text(l10n.mmAddEntryTo(_title(l10n)))),
        body: MoneyMapEntryForm(section: section),
      );
    }
    final AsyncValue<MoneyMapSection> value = ref.watch(
      moneyMapSectionProvider(section),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.mmEditEntry)),
      body: MoneyMapAsyncView<MoneyMapSection>(
        value: value,
        onRetry: () => ref.invalidate(moneyMapSectionProvider(section)),
        data: (MoneyMapSection s) {
          final MoneyMapEntry? e = s.entries
              .where((MoneyMapEntry x) => x.id == id)
              .firstOrNull;
          if (e == null) {
            return MoneyMapNotFoundView(title: l10n.mmEntryGone);
          }
          return MoneyMapEntryForm(section: section, entry: e);
        },
      ),
    );
  }

  String _title(AppLocalizations l10n) => moneyMapSectionTitle(l10n, section);
}

/// The entry form.
class MoneyMapEntryForm extends ConsumerStatefulWidget {
  /// Creates the form for [section], editing [entry] when given.
  const MoneyMapEntryForm({required this.section, this.entry, super.key});

  /// Section key.
  final String section;

  /// The entry being edited.
  final MoneyMapEntry? entry;

  @override
  ConsumerState<MoneyMapEntryForm> createState() => _MoneyMapEntryFormState();
}

class _MoneyMapEntryFormState extends ConsumerState<MoneyMapEntryForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final Map<String, TextEditingController> _text =
      <String, TextEditingController>{};
  final IdempotentSubmission _submission = IdempotentSubmission();
  String? _type;
  MoneyMapFieldsDecision? _decision;
  Map<String, String> _errors = const <String, String>{};
  String? _general;

  /// A longer value pasted into "Last 4" was cut to its last 4 characters.
  bool _last4Cut = false;

  /// The entry changed somewhere else: says so (the form shows what is
  /// stored now).
  bool _conflict = false;

  static const Set<String> _choiceFields = <String>{'type', 'role', 'decision'};

  List<String> get _fields {
    final MoneyMapEntry? e = widget.entry;
    final String? source = e?.sourceType?.json;
    if (source != null) {
      return moneyMapPulledFields[source] ?? const <String>[];
    }
    return moneyMapManualFields[widget.section] ?? const <String>[];
  }

  @override
  void initState() {
    super.initState();
    for (final String name in _fields) {
      if (!_choiceFields.contains(name)) {
        _text[name] = TextEditingController();
      }
    }
    _load(widget.entry?.fields ?? const MoneyMapFields());
  }

  @override
  void didUpdateWidget(covariant MoneyMapEntryForm oldWidget) {
    super.didUpdateWidget(oldWidget);
    final MoneyMapEntry? next = widget.entry;
    if (next != null && next.version != oldWidget.entry?.version) {
      // A newer version arrived (after a stale save or delete): show what
      // is stored now, so the next save sends it.
      _load(next.fields);
    }
  }

  /// Fills the form with [f].
  void _load(MoneyMapFields f) {
    final Map<String, String?> values = <String, String?>{
      'label': f.label,
      'institution': f.institution,
      'branch': f.branch,
      'last4': f.last4,
      'nominee': f.nominee,
      'sum_assured': f.sumAssured,
      'renewal_on': f.renewalOn,
      'location': f.location,
      'phone': f.phone,
      'email': f.email,
      'frequency': f.frequency,
      'note': f.note,
    };
    for (final MapEntry<String, TextEditingController> c in _text.entries) {
      c.value.text = values[c.key] ?? '';
    }
    _type = widget.section == 'people' ? f.role : f.typeValue;
    _decision = f.decision;
  }

  @override
  void dispose() {
    for (final TextEditingController c in _text.values) {
      c.dispose();
    }
    super.dispose();
  }

  String? _value(String name) {
    final String? v = _text[name]?.text.trim();
    return v == null || v.isEmpty ? null : v;
  }

  MoneyMapFields _fieldsValue() => MoneyMapFields(
    typeValue: widget.section == 'people' ? null : _type,
    role: widget.section == 'people' ? _type : null,
    label: _value('label'),
    institution: _value('institution'),
    branch: _value('branch'),
    last4: _value('last4'),
    nominee: _value('nominee'),
    sumAssured: _value('sum_assured'),
    renewalOn: _value('renewal_on'),
    location: _value('location'),
    phone: _value('phone'),
    email: _value('email'),
    frequency: _value('frequency'),
    decision: _fields.contains('decision') ? _decision : null,
    note: _value('note'),
  );

  Future<void> _save() async {
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final AppLocalizations l10n = context.l10n;
    final MoneyMapApi api = ref.read(moneyMapApiProvider);
    final MoneyMapRevision revision = ref.read(
      moneyMapRevisionProvider.notifier,
    );
    final MoneyMapEntry? e = widget.entry;
    setState(() {
      _errors = const <String, String>{};
      _general = null;
      _conflict = false;
    });
    try {
      if (e == null) {
        final MoneyMapEntryInput input = MoneyMapEntryInput(
          section: MoneyMapEntryInputSection.fromJson(widget.section),
          fields: _fieldsValue(),
        );
        await api.createEntry(input, key: _submission.keyFor(input.toJson()));
        _submission.reset();
      } else {
        await revision.reloadOnConflict(
          () => api.updateEntry(
            e.id,
            MoneyMapEntryPatch(fields: _fieldsValue(), version: e.version),
          ),
        );
      }
      revision.bump();
      if (mounted) {
        showSnack(context, l10n.mmEntrySaved);
        moneyMapLeave(context);
      }
    } on Object catch (error) {
      if (!mounted) {
        return;
      }
      if (isMoneyMapVersionConflict(error)) {
        // The section is being reloaded; the stored entry may already be
        // here (otherwise didUpdateWidget shows it when it arrives).
        final MoneyMapEntry? stored = widget.entry;
        setState(() {
          _conflict = true;
          if (stored != null && stored.version != e?.version) {
            _load(stored.fields);
          }
        });
        return;
      }
      final (Map<String, String> fields, String? general) = moneyMapFormErrors(
        l10n,
        error,
      );
      setState(() {
        _errors = fields;
        _general = general;
      });
    }
  }

  Future<void> _delete() async {
    final AppLocalizations l10n = context.l10n;
    final MoneyMapEntry e = widget.entry!;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.mmDeleteEntryTitle,
      body: l10n.mmDeleteEntryBody,
      confirmLabel: l10n.actionDelete,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    final MoneyMapRevision revision = ref.read(
      moneyMapRevisionProvider.notifier,
    );
    final bool done = await runMoneyMapAction(context, () async {
      await revision.reloadOnConflict(
        () =>
            ref.read(moneyMapApiProvider).deleteEntry(e.id, version: e.version),
      );
      revision.bump();
      return null;
    }, success: l10n.mmEntryDeleted);
    if (done && mounted) {
      moneyMapLeave(context);
    }
  }

  void _onLast4Cut() {
    if (!mounted) {
      return;
    }
    if (!_last4Cut) {
      setState(() => _last4Cut = true);
    }
    SemanticsService.sendAnnouncement(
      View.of(context),
      context.l10n.mmLast4Kept,
      Directionality.of(context),
    );
  }

  Future<void> _pickDate(TextEditingController c) async {
    final DateTime now = DateTime.now();
    final DateTime? picked = await showDatePicker(
      context: context,
      initialDate: DateTime.tryParse(c.text) ?? now,
      firstDate: DateTime(now.year - 50),
      lastDate: DateTime(now.year + 50),
    );
    if (picked != null) {
      c.text =
          '${picked.year.toString().padLeft(4, '0')}-'
          '${picked.month.toString().padLeft(2, '0')}-'
          '${picked.day.toString().padLeft(2, '0')}';
    }
  }

  Widget _field(AppLocalizations l10n, String name) {
    final String? error = _errors[name];
    switch (name) {
      case 'type':
      case 'role':
        final List<String> options = name == 'role'
            ? moneyMapRoles
            : (moneyMapSectionTypes[widget.section] ?? const <String>[]);
        // A role is optional (as on the server); some sections need a kind.
        final bool required =
            name == 'type' && moneyMapNeedsType(widget.section);
        return DropdownButtonFormField<String>(
          key: Key('moneyMap.field.$name'),
          initialValue: options.contains(_type) ? _type : null,
          isExpanded: true,
          decoration: InputDecoration(
            labelText: moneyMapFieldLabel(l10n, name),
            errorText: error,
          ),
          items: <DropdownMenuItem<String>>[
            for (final String o in options)
              DropdownMenuItem<String>(
                value: o,
                child: Text(moneyMapTypeLabel(l10n, o)),
              ),
          ],
          validator: (String? v) =>
              required && v == null ? l10n.fieldRequired : null,
          onChanged: (String? v) => setState(() => _type = v),
        );
      case 'decision':
        return DropdownButtonFormField<MoneyMapFieldsDecision>(
          key: const Key('moneyMap.field.decision'),
          initialValue: _decision ?? MoneyMapFieldsDecision.decideLater,
          isExpanded: true,
          decoration: InputDecoration(
            labelText: moneyMapFieldLabel(l10n, name),
            errorText: error,
          ),
          items: <DropdownMenuItem<MoneyMapFieldsDecision>>[
            for (final MoneyMapFieldsDecision d in <MoneyMapFieldsDecision>[
              MoneyMapFieldsDecision.continueValue,
              MoneyMapFieldsDecision.cancel,
              MoneyMapFieldsDecision.decideLater,
            ])
              DropdownMenuItem<MoneyMapFieldsDecision>(
                value: d,
                child: Text(moneyMapDecisionLabel(l10n, d)),
              ),
          ],
          onChanged: (MoneyMapFieldsDecision? v) =>
              setState(() => _decision = v),
        );
    }
    final TextEditingController c = _text[name]!;
    final bool isDate = name == 'renewal_on';
    final bool requiredLabel =
        name == 'label' &&
        widget.entry?.sourceType == null &&
        !moneyMapNeedsType(widget.section);
    return TextFormField(
      key: Key('moneyMap.field.$name'),
      controller: c,
      readOnly: isDate,
      onTap: isDate ? () => _pickDate(c) : null,
      maxLength: switch (name) {
        'last4' => 4,
        'note' => 1000,
        'location' => 200,
        'sum_assured' || 'frequency' => 60,
        'email' => 254,
        'phone' => 24,
        _ => 120,
      },
      // A pasted full number keeps its last 4 letters or digits, and the
      // field says so.
      inputFormatters: name == 'last4'
          ? <TextInputFormatter>[MoneyMapLast4Formatter(onCut: _onLast4Cut)]
          : null,
      onChanged: name == 'last4' && _last4Cut
          ? (_) => setState(() => _last4Cut = false)
          : null,
      maxLines: name == 'note' ? null : 1,
      minLines: name == 'note' ? 3 : 1,
      keyboardType: switch (name) {
        'phone' => TextInputType.phone,
        'email' => TextInputType.emailAddress,
        'note' => TextInputType.multiline,
        _ => TextInputType.text,
      },
      decoration: InputDecoration(
        labelText: name == 'label'
            ? moneyMapLabelFor(l10n, widget.section)
            : moneyMapFieldLabel(l10n, name),
        // Every free-text field says never to enter passwords or full
        // numbers; the reference, phone, email and date fields say what
        // they take instead.
        helperText: switch (name) {
          'last4' => _last4Cut ? l10n.mmLast4Kept : l10n.mmLast4Help,
          'phone' => l10n.mmPhoneHelp,
          'email' || 'renewal_on' => null,
          _ => l10n.mmSecretFieldHint,
        },
        errorText: error,
        suffixIcon: isDate ? const Icon(Icons.event) : null,
      ),
      validator: (String? v) {
        final String text = (v ?? '').trim();
        if (requiredLabel && text.isEmpty) {
          return l10n.fieldRequired;
        }
        if (name == 'last4' && text.isNotEmpty && !moneyMapLast4Valid(text)) {
          return l10n.mmErrMaskedOnly;
        }
        // A person to contact needs a way to reach them.
        if (name == 'phone' &&
            widget.section == 'people' &&
            widget.entry?.sourceType == null &&
            text.isEmpty &&
            (_value('email') == null)) {
          return l10n.mmPeopleReachHint;
        }
        return null;
      },
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final MoneyMapEntry? e = widget.entry;
    return Form(
      key: _form,
      child: ScrollableContent(
        children: <Widget>[
          const MoneyMapDisclaimer(),
          const MoneyMapSecretHint(),
          if (e?.live != null) ...<Widget>[
            SectionHeading(l10n.mmFromMontra),
            MoneyMapLiveTile(record: e!.live!),
            Text(l10n.mmLiveHint),
            const SizedBox(height: Insets.md),
          ],
          for (final String name in _fields) ...<Widget>[
            _field(l10n, name),
            const SizedBox(height: Insets.sm),
          ],
          if (widget.section == 'people') Text(l10n.mmPeopleReachHint),
          if (_conflict) ...<Widget>[
            const SizedBox(height: Insets.sm),
            NoticeBanner(
              key: const Key('moneyMap.conflict'),
              message: l10n.mmVersionConflict,
              tone: NoticeTone.warning,
            ),
          ],
          if (_general != null) ...<Widget>[
            const SizedBox(height: Insets.sm),
            NoticeBanner(message: _general!, tone: NoticeTone.error),
          ],
          const SizedBox(height: Insets.md),
          SubmitButton(
            key: const Key('moneyMap.entry.save'),
            label: l10n.actionSave,
            onPressed: _save,
          ),
          if (e != null) ...<Widget>[
            const SizedBox(height: Insets.sm),
            SubmitButton(
              key: const Key('moneyMap.entry.delete'),
              kind: SubmitButtonKind.outlined,
              icon: Icons.delete_outline,
              label: l10n.mmDeleteEntry,
              onPressed: _delete,
            ),
          ],
        ],
      ),
    );
  }
}
