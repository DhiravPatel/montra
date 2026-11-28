import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/health_check/application/health_check_providers.dart';
import 'package:montra_mobile/features/health_check/data/health_check_api.dart';
import 'package:montra_mobile/features/health_check/domain/health_check_display.dart';

/// Health check settings: every threshold (a measure left alone keeps the
/// rule of thumb), liquid accounts, essential categories, hidden measures
/// and the monthly notice (off by default). Saving sends the version shown.
class HealthCheckSettingsScreen extends ConsumerWidget {
  /// Creates the screen.
  const HealthCheckSettingsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.hcSettingsTitle)),
      body: AsyncValueView<HealthCheckSettings>(
        value: ref.watch(healthSettingsProvider),
        loadingLabel: l10n.hcSettingsLoading,
        onRetry: () => ref.invalidate(healthSettingsProvider),
        data: (HealthCheckSettings s) =>
            _Form(key: ValueKey<int>(s.version), settings: s),
      ),
    );
  }
}

/// One measure's typed fields and whether the person changed them.
class _Draft {
  _Draft(HealthThresholdSet th)
    : custom = !th.isDefault,
      good = TextEditingController(text: _good(th)),
      attention = TextEditingController(text: _attention(th)),
      share = TextEditingController(
        text: th.goodUncategorizedBp == null
            ? ''
            : _bpText(th.goodUncategorizedBp!),
      ),
      health =
          th.requiredValue?.contains(HealthThresholdSetRequiredItem.health) ??
          false,
      life =
          th.requiredValue?.contains(HealthThresholdSetRequiredItem.life) ??
          false;

  bool custom;
  final TextEditingController good;
  final TextEditingController attention;
  final TextEditingController share;
  bool health;
  bool life;

  void reset(HealthThresholdSet th) {
    custom = false;
    good.text = _good(th);
    attention.text = _attention(th);
    share.text = th.goodUncategorizedBp == null
        ? ''
        : _bpText(th.goodUncategorizedBp!);
    health =
        th.requiredValue?.contains(HealthThresholdSetRequiredItem.health) ??
        false;
    life =
        th.requiredValue?.contains(HealthThresholdSetRequiredItem.life) ??
        false;
  }

  void dispose() {
    good.dispose();
    attention.dispose();
    share.dispose();
  }

  static String _bpText(int bp) {
    final String sign = bp < 0 ? '-' : '';
    final int abs = bp.abs();
    return '$sign${abs ~/ 100}.${(abs % 100).toString().padLeft(2, '0')}';
  }

  static String _good(HealthThresholdSet th) => switch (th.unit) {
    HealthThresholdSetUnit.months => th.goodMonths ?? '',
    HealthThresholdSetUnit.daysAndShare => '${th.goodDays ?? ''}',
    HealthThresholdSetUnit.coverKinds => '',
    _ => th.goodBp == null ? '' : _bpText(th.goodBp!),
  };

  static String _attention(HealthThresholdSet th) => switch (th.unit) {
    HealthThresholdSetUnit.months => th.attentionMonths ?? '',
    HealthThresholdSetUnit.daysAndShare => '${th.attentionDays ?? ''}',
    HealthThresholdSetUnit.coverKinds => '',
    _ => th.attentionBp == null ? '' : _bpText(th.attentionBp!),
  };
}

/// "30", "30.5" or "-5" as basis points, or null.
int? _toBP(String text, {bool allowNegative = false}) {
  final String t = text.trim().replaceAll(',', '.');
  final RegExpMatch? m = RegExp(r'^(-?)(\d{1,5})(?:\.(\d{1,2}))?$')
      .firstMatch(t);
  if (m == null || (m.group(1) == '-' && !allowNegative)) {
    return null;
  }
  final int whole = int.parse(m.group(2)!);
  final int frac = int.parse((m.group(3) ?? '').padRight(2, '0'));
  final int bp = whole * 100 + frac;
  return m.group(1) == '-' ? -bp : bp;
}

/// Months with at most two decimals ("4.5" → "4.50"), or null.
String? _toMonths(String text) {
  final String t = text.trim().replaceAll(',', '.');
  final RegExpMatch? m = RegExp(r'^(\d{1,3})(?:\.(\d{1,2}))?$').firstMatch(t);
  if (m == null) {
    return null;
  }
  return '${int.parse(m.group(1)!)}.${(m.group(2) ?? '').padRight(2, '0')}';
}

int? _toDays(String text) =>
    RegExp(r'^\d{1,3}$').hasMatch(text.trim()) ? int.parse(text.trim()) : null;

class _Form extends ConsumerStatefulWidget {
  const _Form({required this.settings, super.key});

  final HealthCheckSettings settings;

  @override
  ConsumerState<_Form> createState() => _FormState();
}

class _FormState extends ConsumerState<_Form> {
  late final Map<String, _Draft> _drafts;
  late String _liquidSource;
  late final Set<String> _liquid;
  late final Set<String> _essential;
  late final Set<String> _hidden;
  late bool _notify;
  bool _busy = false;
  String? _error;

  HealthThresholdSet _th(HealthThresholds t, String key) => switch (key) {
    'cushion' => t.cushion,
    'savings_rate' => t.savingsRate,
    'debt_load' => t.debtLoad,
    'card_utilization' => t.cardUtilization,
    'budgets_kept' => t.budgetsKept,
    'bills_on_time' => t.billsOnTime,
    'cover_on_record' => t.coverOnRecord,
    _ => t.recordsUpToDate,
  };

  @override
  void initState() {
    super.initState();
    final HealthCheckSettings s = widget.settings;
    _drafts = <String, _Draft>{
      for (final String k in healthMeasureKeys) k: _Draft(_th(s.thresholds, k)),
    };
    _liquidSource = s.liquidSource.json;
    _liquid = <String>{
      for (final HealthAccountOption a in s.accounts)
        if (a.liquid && !a.isLiability) a.accountId,
    };
    _essential = <String>{
      for (final HealthCategoryOption c in s.categories)
        if (c.essential) c.categoryId,
    };
    _hidden = <String>{
      for (final HealthCheckSettingsHiddenMeasuresItem h in s.hiddenMeasures)
        h.json,
    };
    _notify = s.notifyMonthly;
  }

  @override
  void dispose() {
    for (final _Draft d in _drafts.values) {
      d.dispose();
    }
    super.dispose();
  }

  HealthThresholdsInput? _thresholds() {
    final _Draft c = _drafts['cushion']!;
    MonthsThresholdInput? cushion;
    if (c.custom) {
      final String? good = _toMonths(c.good.text);
      final String? attention = _toMonths(c.attention.text);
      if (good == null || attention == null) {
        return null;
      }
      cushion = MonthsThresholdInput(
        goodMonths: good,
        attentionMonths: attention,
      );
    }
    RatioThresholdInput? ratio(String key) {
      final _Draft d = _drafts[key]!;
      if (!d.custom) {
        return null;
      }
      final bool neg = key == 'savings_rate';
      final int? good = _toBP(d.good.text, allowNegative: neg);
      final int? attention = _toBP(d.attention.text, allowNegative: neg);
      if (good == null || attention == null) {
        throw const FormatException();
      }
      return RatioThresholdInput(goodBp: good, attentionBp: attention);
    }

    final _Draft cv = _drafts['cover_on_record']!;
    final _Draft r = _drafts['records_up_to_date']!;
    RecordsThresholdInput? records;
    if (r.custom) {
      final int? gd = _toDays(r.good.text);
      final int? ad = _toDays(r.attention.text);
      final int? share = _toBP(r.share.text);
      if (gd == null || ad == null || share == null) {
        return null;
      }
      records = RecordsThresholdInput(
        goodDays: gd,
        attentionDays: ad,
        goodUncategorizedBp: share,
      );
    }
    try {
      return HealthThresholdsInput(
        cushion: cushion,
        savingsRate: ratio('savings_rate'),
        debtLoad: ratio('debt_load'),
        cardUtilization: ratio('card_utilization'),
        budgetsKept: ratio('budgets_kept'),
        billsOnTime: ratio('bills_on_time'),
        coverOnRecord: cv.custom
            ? CoverThresholdInput(
                requiredValue: <CoverThresholdInputRequiredItem>[
                  if (cv.health) CoverThresholdInputRequiredItem.health,
                  if (cv.life) CoverThresholdInputRequiredItem.life,
                ],
              )
            : null,
        recordsUpToDate: records,
      );
    } on FormatException {
      return null;
    }
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final HealthThresholdsInput? thresholds = _thresholds();
    if (thresholds == null) {
      setState(() => _error = l10n.hcSettingsInvalid);
      return;
    }
    if (thresholds.coverOnRecord != null &&
        thresholds.coverOnRecord!.requiredValue.isEmpty) {
      setState(() => _error = l10n.hcErrorCoverRequired);
      return;
    }
    final HealthCheckSettings s = widget.settings;
    final HealthCheckSettingsInput input = HealthCheckSettingsInput(
      thresholds: thresholds,
      liquidSource: HealthCheckSettingsInputLiquidSource.fromJson(
        _liquidSource,
      ),
      liquidAccountIds: _liquidSource == 'chosen'
          ? <String>[
              for (final HealthAccountOption a in s.accounts)
                if (_liquid.contains(a.accountId)) a.accountId,
            ]
          : <String>[],
      essentialCategoryIds: <String>[
        for (final HealthCategoryOption c in s.categories)
          if (_essential.contains(c.categoryId)) c.categoryId,
      ],
      hiddenMeasures: <HealthCheckSettingsInputHiddenMeasuresItem>[
        for (final String k in healthMeasureKeys)
          if (_hidden.contains(k))
            HealthCheckSettingsInputHiddenMeasuresItem.fromJson(k),
      ],
      notifyMonthly: _notify,
      version: s.version,
    );
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref.read(healthCheckApiProvider).saveSettings(input);
      ref.read(healthCheckRevisionProvider.notifier).bump();
      if (mounted) {
        showSnack(context, l10n.hcSettingsSaved);
      }
    } on Object catch (error) {
      if (!mounted) {
        return;
      }
      setState(() => _error = healthErrorText(l10n, error));
      if (error is ApiException &&
          error.code == ErrorObjectCode.versionConflict) {
        ref.read(healthCheckRevisionProvider.notifier).bump();
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final HealthCheckSettings s = widget.settings;
    const Widget gap = SizedBox(height: Insets.md);
    final List<HealthCategoryOption> parents = <HealthCategoryOption>[
      for (final HealthCategoryOption c in s.categories)
        if (c.parentId == null) c,
    ];
    return ScrollableContent(
      children: <Widget>[
        if (_error != null) ...<Widget>[
          Semantics(
            liveRegion: true,
            child: Text(
              _error!,
              style: TextStyle(color: theme.colorScheme.error),
            ),
          ),
          gap,
        ],
        SectionCard(
          title: l10n.hcSettingsThresholds,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(l10n.hcSettingsThresholdsHelp, style: muted),
            ),
            for (final String k in healthMeasureKeys)
              _thresholdFields(context, k),
          ],
        ),
        gap,
        SectionCard(
          title: l10n.hcSettingsLiquid,
          children: <Widget>[
            RadioGroup<String>(
              groupValue: _liquidSource,
              onChanged: (String? v) =>
                  setState(() => _liquidSource = v ?? 'default'),
              child: Column(
                children: <Widget>[
                  RadioListTile<String>(
                    value: 'default',
                    title: Text(l10n.hcSettingsLiquidDefault),
                    subtitle: Text(l10n.hcLiquidDefault),
                  ),
                  RadioListTile<String>(
                    value: 'chosen',
                    title: Text(l10n.hcSettingsLiquidChosen),
                  ),
                ],
              ),
            ),
            if (_liquidSource == 'chosen')
              for (final HealthAccountOption a in s.accounts)
                if (!a.isLiability)
                  CheckboxListTile(
                    value: _liquid.contains(a.accountId),
                    title: Text('${a.name} · ${a.currency}'),
                    onChanged: (bool? v) => setState(() {
                      v == true
                          ? _liquid.add(a.accountId)
                          : _liquid.remove(a.accountId);
                    }),
                  ),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(l10n.hcSettingsLiabilities, style: muted),
            ),
          ],
        ),
        gap,
        SectionCard(
          title: l10n.hcSettingsEssential,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(l10n.hcSettingsEssentialHelp, style: muted),
            ),
            if (parents.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(l10n.hcSettingsNoCategories),
              ),
            for (final HealthCategoryOption c in parents) ...<Widget>[
              CheckboxListTile(
                value: _essential.contains(c.categoryId),
                title: Text(c.name),
                onChanged: (bool? v) => setState(() {
                  v == true
                      ? _essential.add(c.categoryId)
                      : _essential.remove(c.categoryId);
                }),
              ),
              for (final HealthCategoryOption child in s.categories)
                if (child.parentId == c.categoryId)
                  Padding(
                    padding: const EdgeInsetsDirectional.only(start: Insets.lg),
                    child: CheckboxListTile(
                      value:
                          _essential.contains(child.categoryId) ||
                          _essential.contains(c.categoryId),
                      title: Text(child.name),
                      onChanged: _essential.contains(c.categoryId)
                          ? null
                          : (bool? v) => setState(() {
                              v == true
                                  ? _essential.add(child.categoryId)
                                  : _essential.remove(child.categoryId);
                            }),
                    ),
                  ),
            ],
          ],
        ),
        gap,
        SectionCard(
          title: l10n.hcHiddenTitle,
          children: <Widget>[
            for (final String k in healthMeasureKeys)
              CheckboxListTile(
                value: _hidden.contains(k),
                title: Text(l10n.hcSettingsHide(healthMeasureName(l10n, k))),
                onChanged: (bool? v) => setState(() {
                  v == true ? _hidden.add(k) : _hidden.remove(k);
                }),
              ),
          ],
        ),
        gap,
        SectionCard(
          children: <Widget>[
            SwitchListTile(
              value: _notify,
              title: Text(l10n.hcSettingsNotify),
              subtitle: Text(l10n.hcSettingsNotifyHelp),
              onChanged: (bool v) => setState(() => _notify = v),
            ),
          ],
        ),
        gap,
        FilledButton(
          onPressed: _busy ? null : _save,
          child: Text(l10n.hcSettingsSave),
        ),
      ],
    );
  }

  Widget _thresholdFields(BuildContext context, String key) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final _Draft d = _drafts[key]!;
    final HealthThresholdSet def = _th(widget.settings.defaults, key);
    final String name = healthMeasureName(l10n, key);
    void touch() => setState(() => d.custom = true);
    final List<Widget> fields;
    if (key == 'cover_on_record') {
      fields = <Widget>[
        CheckboxListTile(
          contentPadding: EdgeInsets.zero,
          value: d.health,
          title: Text(l10n.hcSettingsRequireHealth),
          onChanged: (bool? v) => setState(() {
            d.health = v ?? false;
            d.custom = true;
          }),
        ),
        CheckboxListTile(
          contentPadding: EdgeInsets.zero,
          value: d.life,
          title: Text(l10n.hcSettingsRequireLife),
          onChanged: (bool? v) => setState(() {
            d.life = v ?? false;
            d.custom = true;
          }),
        ),
      ];
    } else {
      final bool records = key == 'records_up_to_date';
      fields = <Widget>[
        TextField(
          controller: d.good,
          keyboardType: const TextInputType.numberWithOptions(
            decimal: true,
            signed: true,
          ),
          decoration: InputDecoration(
            labelText:
                '$name: ${records ? l10n.hcSettingsGoodDays : l10n.hcSettingsGood}',
          ),
          onChanged: (_) => touch(),
        ),
        if (records) ...<Widget>[
          const SizedBox(height: Insets.sm),
          TextField(
            controller: d.share,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            decoration: InputDecoration(
              labelText: '$name: ${l10n.hcSettingsGoodShare}',
            ),
            onChanged: (_) => touch(),
          ),
        ],
        const SizedBox(height: Insets.sm),
        TextField(
          controller: d.attention,
          keyboardType: const TextInputType.numberWithOptions(
            decimal: true,
            signed: true,
          ),
          decoration: InputDecoration(
            labelText:
                '$name: ${records ? l10n.hcSettingsAttentionDays : l10n.hcSettingsAttention}',
          ),
          onChanged: (_) => touch(),
        ),
      ];
    }
    return Padding(
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.md, Insets.md, 0),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Semantics(
            header: true,
            child: Text(name, style: theme.textTheme.titleSmall),
          ),
          Text(l10n.hcSettingsRuleIs(healthThresholdsText(l10n, def))),
          const SizedBox(height: Insets.xs),
          ...fields,
          if (d.custom)
            TextButton(
              onPressed: () => setState(() => d.reset(def)),
              child: Text(l10n.hcSettingsUseRule),
            )
          else
            Text(l10n.hcRuleOfThumb),
        ],
      ),
    );
  }
}
