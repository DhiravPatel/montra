import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/money_map/application/money_map_providers.dart';
import 'package:montra_mobile/features/money_map/data/money_map_api.dart';
import 'package:montra_mobile/features/money_map/domain/money_map_display.dart';
import 'package:montra_mobile/features/money_map/presentation/money_map_widgets.dart';
import 'package:montra_mobile/features/settings/presentation/reauth_sheet.dart';

/// The letter to the trusted contacts (checked for secrets like every
/// field; encrypted on the server), with "Relevant to me" like every other
/// section.
class MoneyMapLetterScreen extends ConsumerWidget {
  /// Creates the screen.
  const MoneyMapLetterScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<MoneyMapLetter> value = ref.watch(moneyMapLetterProvider);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.mmSecLetter)),
      body: MoneyMapAsyncView<MoneyMapLetter>(
        value: value,
        onRetry: () => ref.invalidate(moneyMapLetterProvider),
        data: (MoneyMapLetter l) => _LetterForm(letter: l),
      ),
    );
  }
}

class _LetterForm extends ConsumerStatefulWidget {
  const _LetterForm({required this.letter});

  final MoneyMapLetter letter;

  @override
  ConsumerState<_LetterForm> createState() => _LetterFormState();
}

class _LetterFormState extends ConsumerState<_LetterForm> {
  late final TextEditingController _text = TextEditingController(
    text: widget.letter.letter ?? '',
  );
  String? _error;

  /// The letter changed somewhere else: says so (the field shows what is
  /// stored now).
  bool _conflict = false;

  /// The version a save refused as stale (`VERSION_CONFLICT`) sent: the
  /// newer letter replaces the text once it arrives.
  int? _staleVersion;

  @override
  void didUpdateWidget(covariant _LetterForm oldWidget) {
    super.didUpdateWidget(oldWidget);
    final MoneyMapLetter next = widget.letter;
    if (next.version == oldWidget.letter.version) {
      return;
    }
    final String shown = oldWidget.letter.letter ?? '';
    if (_staleVersion != null || _text.text == shown) {
      // After a stale save, or with nothing typed: show what is stored now.
      _takeStored();
    } else if ((next.letter ?? '') != shown) {
      // The letter changed somewhere else while it was being edited here
      // (the relevance switch only moves the version).
      _takeStored();
      _conflict = true;
    }
  }

  void _takeStored() {
    _text.text = widget.letter.letter ?? '';
    _staleVersion = null;
  }

  @override
  void dispose() {
    _text.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final int version = widget.letter.version;
    final MoneyMapRevision revision = ref.read(
      moneyMapRevisionProvider.notifier,
    );
    setState(() {
      _error = null;
      _conflict = false;
    });
    try {
      await revision.reloadOnConflict(
        () => ref
            .read(moneyMapApiProvider)
            .setLetter(_text.text, version: version),
      );
      revision.bump();
      if (mounted) {
        showSnack(context, l10n.mmLetterSaved);
        moneyMapLeave(context);
      }
    } on Object catch (error) {
      if (!mounted) {
        return;
      }
      if (isMoneyMapVersionConflict(error)) {
        // The map is being reloaded; the stored letter may already be here.
        setState(() {
          _conflict = true;
          _staleVersion = version;
          if (widget.letter.version != version) {
            _takeStored();
          }
        });
        return;
      }
      final (Map<String, String> fields, String? general) = moneyMapFormErrors(
        l10n,
        error,
      );
      setState(() => _error = fields['letter'] ?? general);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return ScrollableContent(
      children: <Widget>[
        Text(l10n.mmSecLetterHint),
        const _LetterRelevance(),
        const MoneyMapSecretHint(),
        TextField(
          key: const Key('moneyMap.letter'),
          controller: _text,
          minLines: 8,
          maxLines: null,
          maxLength: 8000,
          keyboardType: TextInputType.multiline,
          decoration: InputDecoration(
            labelText: l10n.mmLetterLabel,
            alignLabelWithHint: true,
            errorText: _error,
          ),
        ),
        const SizedBox(height: Insets.md),
        const MoneyMapDisclaimer(),
        if (_conflict) ...<Widget>[
          const SizedBox(height: Insets.md),
          NoticeBanner(
            key: const Key('moneyMap.conflict'),
            message: l10n.mmVersionConflict,
            tone: NoticeTone.warning,
          ),
        ],
        const SizedBox(height: Insets.md),
        SubmitButton(
          key: const Key('moneyMap.letter.save'),
          label: l10n.actionSave,
          onPressed: _save,
        ),
      ],
    );
  }
}

/// "Relevant to me" for the letter, as on every other section: a letter
/// that is not relevant doesn't count towards completeness and is never
/// shared. It reads the home (which holds every section's relevance) and
/// shows once the home is loaded.
class _LetterRelevance extends ConsumerWidget {
  const _LetterRelevance();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final MoneyMapSectionSummary? letter = ref
        .watch(moneyMapHomeProvider)
        .value
        ?.sections
        .where(
          (MoneyMapSectionSummary s) =>
              s.key == MoneyMapSectionSummaryKey.letter,
        )
        .firstOrNull;
    if (letter == null) {
      return const SizedBox.shrink();
    }
    return SwitchListTile(
      key: const Key('moneyMap.section.relevant'),
      contentPadding: EdgeInsets.zero,
      value: letter.relevant,
      title: Text(l10n.mmRelevant),
      subtitle: Text(l10n.mmRelevantHint),
      onChanged: (bool v) => runMoneyMapAction(
        context,
        () => ref
            .read(moneyMapHomeProvider.notifier)
            .setRelevant('letter', relevant: v),
      ),
    );
  }
}

/// Release rules: inactivity period, waiting period, who can ask, telling
/// contacts when they can ask; the first save records the
/// money_map_release consent. Saving needs a recent re-authentication.
class MoneyMapReleaseSettingsScreen extends ConsumerWidget {
  /// Creates the screen.
  const MoneyMapReleaseSettingsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<MoneyMapHome> value = ref.watch(moneyMapHomeProvider);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.mmRulesTitle)),
      body: AsyncValueView<MoneyMapHome>(
        value: value,
        onRetry: () => ref.invalidate(moneyMapHomeProvider),
        data: (MoneyMapHome h) => h.started
            ? MoneyMapRulesForm(home: h)
            : const MoneyMapStartExplainer(),
      ),
    );
  }
}

/// The release rules form.
class MoneyMapRulesForm extends ConsumerStatefulWidget {
  /// Creates the form for [home].
  const MoneyMapRulesForm({required this.home, super.key});

  /// The home data.
  final MoneyMapHome home;

  @override
  ConsumerState<MoneyMapRulesForm> createState() => _MoneyMapRulesFormState();
}

class _MoneyMapRulesFormState extends ConsumerState<MoneyMapRulesForm> {
  late bool _enabled;
  late int _inactivity;
  late int _waiting;
  late bool _two;
  late bool _notify;
  bool _consent = false;
  String? _error;

  /// Why the consent was refused (`consent_version_outdated`), shown on the
  /// consent checkbox.
  String? _consentError;

  /// The rules changed somewhere else: says so (the form shows the rules
  /// stored now).
  bool _conflict = false;

  /// The map version a save refused as stale (`VERSION_CONFLICT`) sent: the
  /// newer rules replace the form once they arrive.
  int? _staleVersion;

  bool get _needsConsent => !widget.home.consent.recorded;

  @override
  void initState() {
    super.initState();
    _load(widget.home.rules);
  }

  @override
  void didUpdateWidget(covariant MoneyMapRulesForm oldWidget) {
    super.didUpdateWidget(oldWidget);
    _takeStored();
  }

  void _load(MoneyMapRules r) {
    _enabled = r.savedAt == null ? true : r.enabled;
    _inactivity = r.inactivityDays;
    _waiting = r.waitingDays;
    _two = r.requestMode == MoneyMapRulesRequestMode.twoRequired;
    _notify = r.notifyContacts;
  }

  /// After a stale save, shows the rules stored now once they are here.
  void _takeStored() {
    final int? stale = _staleVersion;
    if (stale != null && widget.home.version != stale) {
      _load(widget.home.rules);
      _staleVersion = null;
    }
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    if (_needsConsent && !_consent) {
      setState(() => _consentError = l10n.mmConsentRequired);
      return;
    }
    final int version = widget.home.version;
    setState(() {
      _error = null;
      _consentError = null;
      _conflict = false;
    });
    try {
      final MoneyMapHome? done = await runWithReauth<MoneyMapHome>(
        context,
        () => ref
            .read(moneyMapHomeProvider.notifier)
            .saveRules(
              (int version) => MoneyMapRulesInput(
                version: version,
                enabled: _enabled,
                inactivityDays: _inactivity,
                waitingDays: _waiting,
                requestMode: _two
                    ? MoneyMapRulesInputRequestMode.twoRequired
                    : MoneyMapRulesInputRequestMode.anyOne,
                notifyContacts: _notify,
                consentVersion: _needsConsent
                    ? widget.home.consent.version
                    : null,
              ),
            ),
      );
      if (done != null && mounted) {
        showSnack(context, l10n.mmRulesSaved);
        moneyMapLeave(context);
      }
    } on Object catch (error) {
      if (!mounted) {
        return;
      }
      if (isMoneyMapVersionConflict(error)) {
        // The map is being reloaded; the stored rules may already be here.
        setState(() {
          _conflict = true;
          _staleVersion = version;
          _takeStored();
        });
        return;
      }
      final (Map<String, String> f, String? g) = moneyMapFormErrors(
        l10n,
        error,
      );
      final Map<String, String> fields = Map<String, String>.of(f);
      final String? consent = fields.remove('consent_version');
      if (consent != null) {
        // A newer consent text: reload it, to be agreed to again.
        ref.read(moneyMapRevisionProvider.notifier).bump();
      }
      setState(() {
        _consentError = consent;
        if (consent != null) {
          _consent = false;
        }
        final List<String> rest = <String>[...fields.values, ?g];
        _error = rest.isEmpty ? null : rest.join('\n');
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final MoneyMapRules r = widget.home.rules;
    return ScrollableContent(
      children: <Widget>[
        Text(l10n.mmRulesIntro(r.checkIns, r.graceDays)),
        const SizedBox(height: Insets.md),
        SwitchListTile(
          key: const Key('moneyMap.rules.enabled'),
          contentPadding: EdgeInsets.zero,
          value: _enabled,
          title: Text(l10n.mmRulesEnabled),
          subtitle: Text(l10n.mmRulesEnabledHint),
          onChanged: (bool v) => setState(() => _enabled = v),
        ),
        SectionHeading(l10n.mmRulesInactivity),
        Wrap(
          spacing: Insets.sm,
          children: <Widget>[
            for (final int d in const <int>[30, 60, 90, 180])
              ChoiceChip(
                label: Text(l10n.mmDays(d)),
                selected: _inactivity == d,
                onSelected: (_) => setState(() => _inactivity = d),
              ),
          ],
        ),
        const SizedBox(height: Insets.md),
        SectionHeading(l10n.mmRulesWaiting),
        Text(l10n.mmRulesWaitingHint),
        Wrap(
          spacing: Insets.sm,
          children: <Widget>[
            for (final int d in const <int>[3, 7, 14])
              ChoiceChip(
                label: Text(l10n.mmDays(d)),
                selected: _waiting == d,
                onSelected: (_) => setState(() => _waiting = d),
              ),
          ],
        ),
        const SizedBox(height: Insets.md),
        SwitchListTile(
          key: const Key('moneyMap.rules.two'),
          contentPadding: EdgeInsets.zero,
          value: _two,
          title: Text(l10n.mmRulesTwo),
          subtitle: Text(l10n.mmRulesTwoHint),
          onChanged: (bool v) => setState(() => _two = v),
        ),
        SwitchListTile(
          key: const Key('moneyMap.rules.notify'),
          contentPadding: EdgeInsets.zero,
          value: _notify,
          title: Text(l10n.mmRulesNotify),
          subtitle: Text(l10n.mmRulesNotifyHint),
          onChanged: (bool v) => setState(() => _notify = v),
        ),
        const SizedBox(height: Insets.sm),
        NoticeBanner(
          message: l10n.mmDownloadsWarning,
          tone: NoticeTone.warning,
        ),
        if (_needsConsent)
          CheckboxListTile(
            key: const Key('moneyMap.rules.consent'),
            contentPadding: EdgeInsets.zero,
            value: _consent,
            title: Text(l10n.mmConsentLabel),
            subtitle: Text(l10n.mmConsentVersion(widget.home.consent.version)),
            isError: _consentError != null,
            onChanged: (bool? v) => setState(() {
              _consent = v ?? false;
              _consentError = null;
            }),
          ),
        if (_needsConsent && _consentError != null)
          NoticeBanner(
            key: const Key('moneyMap.rules.consentError'),
            message: _consentError!,
            tone: NoticeTone.error,
          ),
        const MoneyMapDisclaimer(),
        if (_conflict) ...<Widget>[
          const SizedBox(height: Insets.sm),
          NoticeBanner(
            key: const Key('moneyMap.conflict'),
            message: l10n.mmVersionConflict,
            tone: NoticeTone.warning,
          ),
        ],
        if (_error != null) ...<Widget>[
          const SizedBox(height: Insets.sm),
          NoticeBanner(message: _error!, tone: NoticeTone.error),
        ],
        const SizedBox(height: Insets.md),
        SubmitButton(
          key: const Key('moneyMap.rules.save'),
          label: l10n.actionSave,
          onPressed: _save,
        ),
      ],
    );
  }
}
