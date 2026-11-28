import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/hero_surface.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/investments/application/investments_providers.dart';
import 'package:montra_mobile/features/investments/data/investments_api.dart';
import 'package:montra_mobile/features/investments/domain/investments_display.dart';
import 'package:montra_mobile/features/investments/presentation/investments_widgets.dart';

/// One holding: value (with its date, "at cost" or a stale badge), gain,
/// XIRR or "not enough data", the maturity with its calculation, the
/// maturity schedule, a PPF/EPF estimate, values (line and list), flows,
/// SIP suggestions and the renewal chain. Someone else's holding answers
/// 404 (shown as not found).
class HoldingDetailScreen extends ConsumerWidget {
  /// Creates the screen for holding [id].
  const HoldingDetailScreen({required this.id, super.key});

  /// The holding's ID.
  final String id;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<HoldingDetailDto> detail = ref.watch(holdingProvider(id));
    return Scaffold(
      appBar: AppBar(
        title: Text(detail.value?.holding.label ?? l10n.invHoldingTitle),
      ),
      body: AsyncValueView<HoldingDetailDto>(
        value: detail,
        onRetry: () => ref.invalidate(holdingProvider(id)),
        data: (HoldingDetailDto d) => _Body(detail: d),
      ),
    );
  }
}

class _Body extends ConsumerWidget {
  const _Body({required this.detail});

  final HoldingDetailDto detail;

  Future<void> _run(
    BuildContext context,
    WidgetRef ref,
    Future<HoldingDetailDto> Function(InvestmentsApi api) call,
  ) async {
    final AppLocalizations l10n = context.l10n;
    try {
      await call(ref.read(investmentsApiProvider));
      ref.read(investmentsRevisionProvider.notifier).bump();
    } on Object catch (error) {
      if (context.mounted) {
        showSnack(context, investmentsErrorText(l10n, error));
      }
      ref.read(investmentsRevisionProvider.notifier).bump();
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final HoldingDto h = detail.holding;
    final HoldingValueDto v = h.value;
    final HoldingActions actions = detail.actions;
    const Widget gap = SizedBox(height: Insets.md);
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    return ScrollableContent(
      children: <Widget>[
        HeroSurface(
          child: ValueHero(
            value: v.amount,
            netInvested: h.netInvested,
            gain: h.gain,
          ),
        ),
        gap,
        SectionCard(
          children: <Widget>[
            DetailRow(
              label: l10n.invValueSource,
              value: <String>[
                if (v.source == HoldingValueDtoSource.recorded &&
                    v.asOf != null)
                  l10n.invValueAsOf(LocalDates.display(v.asOf!, locale: locale))
                else
                  l10n.invValueAtCost,
                if (v.stale) l10n.invStale,
              ].join(' · '),
            ),
            DetailRow(
              label: l10n.invType,
              value: <String>[
                holdingTypeLabel(l10n, h.holdingType.json),
                if (h.goldForm != null) goldFormLabel(l10n, h.goldForm!.json),
              ].join(' · '),
            ),
            if ((h.institutionLabel ?? '').isNotEmpty)
              DetailRow(
                label: l10n.invInstitutionRow,
                value: h.institutionLabel,
              ),
            if ((h.refLast4 ?? '').isNotEmpty)
              DetailRow(label: l10n.invRefRow, value: '•••• ${h.refLast4}'),
            DetailRow(
              label: l10n.invStatus,
              value: holdingStatusLabel(l10n, h.status.json),
            ),
            if (h.linkedAccount != null)
              DetailRow(
                label: l10n.invLinkedAccount,
                value:
                    '${h.linkedAccount!.name} · '
                    '${h.countedInAccount ? l10n.invCountedInAccount : l10n.invCashPart}',
              ),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: XirrView(xirr: detail.xirr),
            ),
          ],
        ),
        gap,
        Wrap(
          spacing: Insets.sm,
          runSpacing: Insets.sm,
          children: <Widget>[
            if (actions.addValue)
              FilledButton(
                onPressed: () => _valueSheet(context, ref),
                child: Text(l10n.invUpdateValue),
              ),
            if (actions.addFlow)
              OutlinedButton(
                onPressed: () => _flowSheet(context, ref),
                child: Text(l10n.invRecordFlow),
              ),
            if (actions.recordMaturity)
              OutlinedButton(
                onPressed: () => _matureSheet(context),
                child: Text(l10n.invRecordMaturity),
              ),
            if (actions.edit)
              OutlinedButton(
                onPressed: () => _sheet(context, _EditSheet(detail: detail)),
                child: Text(l10n.invEdit),
              ),
            if (actions.close)
              OutlinedButton(
                onPressed: () => _sheet(context, _CloseSheet(holding: h)),
                child: Text(l10n.invClose),
              ),
            if (actions.archive)
              TextButton(
                onPressed: () => _run(
                  context,
                  ref,
                  (InvestmentsApi api) =>
                      api.archive(h.id, h.version, restore: false),
                ),
                child: Text(l10n.invArchive),
              ),
            if (actions.restore)
              TextButton(
                onPressed: () => _run(
                  context,
                  ref,
                  (InvestmentsApi api) =>
                      api.archive(h.id, h.version, restore: true),
                ),
                child: Text(l10n.invRestore),
              ),
          ],
        ),
        if (detail.maturity != null) ...<Widget>[
          gap,
          SectionCard(
            title: l10n.invMaturity,
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: MaturityView(maturity: detail.maturity!),
              ),
              if (detail.schedule.isNotEmpty)
                ExpansionTile(
                  title: Text(l10n.invSchedule),
                  children: <Widget>[
                    for (final InvestmentScheduleRow r in detail.schedule)
                      DetailRow(
                        label:
                            '${r.n} · ${LocalDates.display(r.date, locale: locale)}'
                            ' · ${scheduleKindLabel(l10n, r.kind.json)}',
                        child: MoneyText(r.balance),
                      ),
                  ],
                ),
            ],
          ),
        ],
        if (detail.projection != null) ...<Widget>[
          gap,
          SectionCard(
            title: l10n.invEstimateAt(detail.projection!.ratePercent),
            children: <Widget>[ProjectionView(projection: detail.projection!)],
          ),
        ],
        gap,
        SectionCard(
          title: l10n.invValuesTitle,
          children: <Widget>[
            if (detail.valueSeries.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(l10n.invNoValues, style: muted),
              )
            else ...<Widget>[
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: ValueLine(
                  label: chartSummary(l10n, <String>[
                    for (final HoldingValuePoint p in detail.valueSeries)
                      p.date,
                  ], locale: locale),
                  points: <int>[
                    for (final HoldingValuePoint p in detail.valueSeries)
                      p.value.amountMinor,
                  ],
                ),
              ),
              for (final InvestmentValueDto val in detail.values)
                ListTile(
                  title: MoneyText(
                    val.value,
                    style: theme.textTheme.titleMedium,
                  ),
                  subtitle: Text(
                    <String>[
                      LocalDates.display(val.date, locale: locale),
                      if (val.quantity != null && val.unitPrice != null)
                        '${val.quantity} × ${val.unitPrice}',
                      if (val.voided) l10n.invVoided,
                    ].join(' · '),
                  ),
                  trailing: val.voided
                      ? null
                      : TextButton(
                          onPressed: () => _run(
                            context,
                            ref,
                            (InvestmentsApi api) => api.voidValue(h.id, val.id),
                          ),
                          child: Text(l10n.invVoid),
                        ),
                ),
            ],
          ],
        ),
        gap,
        SectionCard(
          title: l10n.invFlowsTitle,
          children: <Widget>[
            if (detail.flows.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(l10n.invNoFlows, style: muted),
              ),
            for (final InvestmentFlowDto f in detail.flows)
              ListTile(
                title: Text(flowKindLabel(l10n, f.kind.json)),
                subtitle: Text(
                  <String>[
                    LocalDates.display(f.date, locale: locale),
                    if (f.transaction != null) l10n.invLinked,
                    if (f.voided) l10n.invVoided,
                  ].join(' · '),
                ),
                trailing: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: <Widget>[
                    MoneyText(f.signed, style: theme.textTheme.titleSmall),
                    if (!f.voided)
                      IconButton(
                        tooltip: l10n.invVoid,
                        icon: const Icon(Icons.block),
                        onPressed: () => _run(
                          context,
                          ref,
                          (InvestmentsApi api) => api.voidFlow(h.id, f.id),
                        ),
                      ),
                  ],
                ),
              ),
          ],
        ),
        if (h.sip != null) ...<Widget>[gap, _SipSection(holding: h)],
        if (detail.renewalChain.length > 1) ...<Widget>[
          gap,
          SectionCard(
            title: l10n.invRenewals,
            children: <Widget>[
              for (final HoldingChainLink link in detail.renewalChain)
                ListTile(
                  title: Text(link.label),
                  subtitle: Text(
                    LocalDates.display(link.startedOn, locale: locale),
                  ),
                  selected: link.current,
                  onTap: link.current
                      ? null
                      : () => context.push(AppRoutes.holding(link.id)),
                ),
            ],
          ),
        ],
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Text(l10n.invNotAdvice, style: muted),
        ),
      ],
    );
  }

  Future<void> _flowSheet(BuildContext context, WidgetRef ref) =>
      _sheet(context, _AmountSheet(holding: detail.holding, flow: true));

  Future<void> _valueSheet(BuildContext context, WidgetRef ref) =>
      _sheet(context, _AmountSheet(holding: detail.holding, flow: false));

  Future<HoldingDetailDto?> _sheet(BuildContext context, Widget sheet) =>
      showModalBottomSheet<HoldingDetailDto>(
        context: context,
        isScrollControlled: true,
        builder: (BuildContext _) => sheet,
      );

  Future<void> _matureSheet(BuildContext context) async {
    final HoldingDetailDto? next = await _sheet(
      context,
      _MatureSheet(detail: detail),
    );
    final String? renewedTo = next?.holding.renewedToId;
    if (renewedTo != null && context.mounted) {
      await context.push(AppRoutes.holding(renewedTo));
    }
  }
}

/// A bottom sheet with a title, the error of the last attempt and a save
/// button.
class _SheetFrame extends StatelessWidget {
  const _SheetFrame({
    required this.title,
    required this.error,
    required this.busy,
    required this.onSave,
    required this.saveLabel,
    required this.children,
  });

  final String title;
  final String? error;
  final bool busy;
  final VoidCallback onSave;
  final String saveLabel;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) => Padding(
    padding: EdgeInsets.only(
      left: Insets.md,
      right: Insets.md,
      top: Insets.md,
      bottom: MediaQuery.viewInsetsOf(context).bottom + Insets.md,
    ),
    child: SingleChildScrollView(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Text(title, style: Theme.of(context).textTheme.titleLarge),
          if (error != null)
            Semantics(
              liveRegion: true,
              child: Text(
                error!,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
            ),
          ...children,
          const SizedBox(height: Insets.md),
          FilledButton(onPressed: busy ? null : onSave, child: Text(saveLabel)),
        ],
      ),
    ),
  );
}

/// Shared save logic for the holding sheets: on success the sheet closes
/// with the new detail; on failure it shows the error, and a stale
/// version (or a state changed elsewhere) reloads the holding.
mixin _SheetSave<T extends ConsumerStatefulWidget> on ConsumerState<T> {
  String? error;
  Map<String, String> fieldErrors = const <String, String>{};
  bool busy = false;

  Future<void> save(
    Future<HoldingDetailDto> Function(InvestmentsApi api) call,
  ) async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      busy = true;
      error = null;
      fieldErrors = const <String, String>{};
    });
    try {
      final HoldingDetailDto d = await call(ref.read(investmentsApiProvider));
      ref.read(investmentsRevisionProvider.notifier).bump();
      if (mounted) {
        Navigator.of(context).pop(d);
      }
    } on Object catch (e) {
      if (isStaleInvestmentError(e)) {
        ref.read(investmentsRevisionProvider.notifier).bump();
      }
      if (mounted) {
        setState(() {
          error = investmentsErrorText(l10n, e);
          fieldErrors = investmentsFieldErrors(l10n, e);
        });
      }
    } finally {
      if (mounted) {
        setState(() => busy = false);
      }
    }
  }
}

/// Closes the holding (redeemed or sold) on a date.
class _CloseSheet extends ConsumerStatefulWidget {
  const _CloseSheet({required this.holding});

  final HoldingDto holding;

  @override
  ConsumerState<_CloseSheet> createState() => _CloseSheetState();
}

class _CloseSheetState extends ConsumerState<_CloseSheet>
    with _SheetSave<_CloseSheet> {
  final TextEditingController _date = TextEditingController(
    text: LocalDates.format(DateTime.now()),
  );

  @override
  void dispose() {
    _date.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return _SheetFrame(
      title: l10n.invCloseTitle,
      error: error,
      busy: busy,
      saveLabel: l10n.invClose,
      onSave: () => save(
        (InvestmentsApi api) => api.close(
          widget.holding.id,
          widget.holding.version,
          _date.text.trim(),
        ),
      ),
      children: <Widget>[
        Text(l10n.invCloseHelp),
        TextField(
          controller: _date,
          decoration: InputDecoration(
            labelText: l10n.invCloseDate,
            errorText: fieldErrors['date'],
          ),
        ),
      ],
    );
  }
}

/// Edits the labels, notes, maturity date, the PPF/EPF estimate, an
/// active FD's or RD's terms (rate, tenure, an FD's compounding) and a
/// SIP schedule (amount, day, start and end; switched off it is cleared).
class _EditSheet extends ConsumerStatefulWidget {
  const _EditSheet({required this.detail});

  final HoldingDetailDto detail;

  @override
  ConsumerState<_EditSheet> createState() => _EditSheetState();
}

class _EditSheetState extends ConsumerState<_EditSheet>
    with _SheetSave<_EditSheet> {
  late final HoldingDto _h = widget.detail.holding;
  late final HoldingTermsDto _terms = widget.detail.terms;
  late final TextEditingController _label = TextEditingController(
    text: _h.label,
  );
  late final TextEditingController _institution = TextEditingController(
    text: _h.institutionLabel ?? '',
  );
  late final TextEditingController _ref = TextEditingController(
    text: _h.refLast4 ?? '',
  );
  late final TextEditingController _notes = TextEditingController(
    text: widget.detail.notes ?? '',
  );
  late final TextEditingController _maturity = TextEditingController(
    text: _terms.maturityDate ?? '',
  );
  late final TextEditingController _projRate = TextEditingController(
    text: _terms.projectionRatePercent ?? '',
  );
  late final TextEditingController _projContrib = TextEditingController(
    text: _terms.projectionContribution?.amount ?? '',
  );
  late final TextEditingController _rate = TextEditingController(
    text: _terms.ratePercent ?? '',
  );
  late final TextEditingController _months = TextEditingController(
    text: _terms.tenureMonths?.toString() ?? '',
  );
  late final TextEditingController _days = TextEditingController(
    text: _terms.tenureDays?.toString() ?? '',
  );
  late String _compounding = _terms.compounding?.json ?? 'quarterly';
  late bool _sipOn = _h.sip != null;
  late final TextEditingController _sipAmount = TextEditingController(
    text: _h.sip?.amount.amount ?? '',
  );
  late final TextEditingController _sipDay = TextEditingController(
    text: _h.sip == null ? '' : '${_h.sip!.day}',
  );
  late final TextEditingController _sipStart = TextEditingController(
    text: _h.sip?.start ?? LocalDates.format(DateTime.now()),
  );
  late final TextEditingController _sipEnd = TextEditingController(
    text: _h.sip?.end ?? '',
  );

  bool get _deposit => isDepositType(_h.holdingType.json);
  bool get _projectable => isProjectableType(_h.holdingType.json);
  bool get _fd => _h.holdingType.json == 'fd';

  /// An FD's or RD's terms change while it is active (the server answers
  /// `holding_ended` afterwards); an RD compounds quarterly and runs in
  /// whole months.
  bool get _termsEditable => _deposit && _h.status == HoldingDtoStatus.active;

  /// A whole number when it differs from [was]; null when unchanged.
  int? _changedInt(TextEditingController c, int? was) {
    final int? v = int.tryParse(c.text.trim());
    return v == was ? null : v;
  }

  /// Checks the terms and SIP before sending: whole numbers, a SIP day
  /// from 1 to 28 and the SIP's amount and start.
  Map<String, String> _problems(AppLocalizations l10n) {
    bool notWhole(TextEditingController c) =>
        c.text.trim().isNotEmpty && int.tryParse(c.text.trim()) == null;
    final int? day = int.tryParse(_sipDay.text.trim());
    return <String, String>{
      if (_termsEditable && notWhole(_months))
        'tenure_months': l10n.invWholeNumber,
      if (_termsEditable && _fd && notWhole(_days))
        'tenure_days': l10n.invWholeNumber,
      if (!_deposit && _sipOn) ...<String, String>{
        if (_sipAmount.text.trim().isEmpty)
          'sip.amount': l10n.validationRequired,
        if (day == null || day < 1 || day > 28)
          'sip.day': l10n.invSipDayInvalid,
        if (_sipStart.text.trim().isEmpty) 'sip.start': l10n.validationRequired,
      },
    };
  }

  /// The SIP to send: a new or changed schedule, or null (unchanged or
  /// none); [_sipOn] off with a schedule clears it (`clear_sip`).
  HoldingSipInput? _sipChange() {
    if (_deposit || !_sipOn) {
      return null;
    }
    final HoldingSipInput next = HoldingSipInput(
      amount: _sipAmount.text.trim(),
      day: int.parse(_sipDay.text.trim()),
      start: _sipStart.text.trim(),
      end: _sipEnd.text.trim().isEmpty ? null : _sipEnd.text.trim(),
    );
    final HoldingSipdto? was = _h.sip;
    final bool same =
        was != null &&
        was.amount.amount == next.amount &&
        was.day == next.day &&
        was.start == next.start &&
        was.end == next.end;
    return same ? null : next;
  }

  @override
  void dispose() {
    for (final TextEditingController c in <TextEditingController>[
      _label,
      _institution,
      _ref,
      _notes,
      _maturity,
      _projRate,
      _projContrib,
      _rate,
      _months,
      _days,
      _sipAmount,
      _sipDay,
      _sipStart,
      _sipEnd,
    ]) {
      c.dispose();
    }
    super.dispose();
  }

  /// The text when it differs from [was] (only changes are sent).
  String? _changed(TextEditingController c, String? was) {
    final String v = c.text.trim();
    return v == (was ?? '') ? null : v;
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    TextField field(
      TextEditingController c,
      String label,
      String key, {
      String? help,
      bool number = false,
    }) => TextField(
      controller: c,
      keyboardType: number
          ? const TextInputType.numberWithOptions(decimal: true)
          : null,
      decoration: InputDecoration(
        labelText: label,
        helperText: help,
        errorText: fieldErrors[key],
      ),
    );
    return _SheetFrame(
      title: l10n.invEditTitle,
      error: error,
      busy: busy,
      saveLabel: l10n.invSave,
      onSave: () {
        if (_label.text.trim().isEmpty) {
          setState(() => error = l10n.invLabelRequired);
          return;
        }
        final Map<String, String> problems = _problems(l10n);
        if (problems.isNotEmpty) {
          setState(() {
            error = null;
            fieldErrors = problems;
          });
          return;
        }
        final String? compounding =
            _termsEditable && _fd && _compounding != _terms.compounding?.json
            ? _compounding
            : null;
        final HoldingPatch patch = HoldingPatch(
          version: _h.version,
          label: _changed(_label, _h.label),
          institutionLabel: _changed(_institution, _h.institutionLabel),
          refLast4: _changed(_ref, _h.refLast4),
          notes: _changed(_notes, widget.detail.notes),
          maturityDate: _deposit
              ? null
              : _changed(_maturity, _terms.maturityDate),
          projectionRatePercent: _projectable
              ? _changed(_projRate, _terms.projectionRatePercent)
              : null,
          projectionContribution: _projectable
              ? _changed(_projContrib, _terms.projectionContribution?.amount)
              : null,
          ratePercent: _termsEditable
              ? _changed(_rate, _terms.ratePercent)
              : null,
          tenureMonths: _termsEditable
              ? _changedInt(_months, _terms.tenureMonths)
              : null,
          tenureDays: _termsEditable && _fd
              ? _changedInt(_days, _terms.tenureDays)
              : null,
          compounding: compounding == null
              ? null
              : HoldingPatchCompounding.fromJson(compounding),
          sip: _sipChange(),
          clearSip: !_deposit && !_sipOn && _h.sip != null ? true : null,
        );
        save((InvestmentsApi api) => api.update(_h.id, patch));
      },
      children: <Widget>[
        field(_label, l10n.invLabel, 'label', help: l10n.invLabelHelp),
        field(_institution, l10n.invInstitution, 'institution_label'),
        field(_ref, l10n.invRef, 'ref_last4', help: l10n.invRefHelp),
        if (!_deposit) field(_maturity, l10n.invMaturityDate, 'maturity_date'),
        if (_projectable) ...<Widget>[
          field(
            _projRate,
            l10n.invProjectionRate,
            'projection_rate_percent',
            help: l10n.invProjectionRateHelp,
            number: true,
          ),
          field(
            _projContrib,
            l10n.invProjectionContrib,
            'projection_contribution',
            number: true,
          ),
        ],
        if (_termsEditable) ...<Widget>[
          const SizedBox(height: Insets.md),
          SectionHeading(l10n.invTermsTitle),
          Text(l10n.invTermsHelp),
          field(_rate, l10n.invRatePercent, 'rate_percent', number: true),
          field(_months, l10n.invMonths, 'tenure_months', number: true),
          if (_fd) ...<Widget>[
            field(_days, l10n.invTenureDays, 'tenure_days', number: true),
            DropdownButtonFormField<String>(
              initialValue: _compounding,
              decoration: InputDecoration(
                labelText: l10n.invCompounding,
                errorText: fieldErrors['compounding'],
              ),
              items: <DropdownMenuItem<String>>[
                for (final String c in compoundings)
                  DropdownMenuItem<String>(
                    value: c,
                    child: Text(compoundingLabel(l10n, c)),
                  ),
              ],
              onChanged: (String? c) =>
                  setState(() => _compounding = c ?? _compounding),
            ),
          ],
        ],
        if (!_deposit) ...<Widget>[
          const SizedBox(height: Insets.sm),
          SwitchListTile(
            key: const Key('holdingEdit.sip'),
            contentPadding: EdgeInsets.zero,
            title: Text(l10n.invSipSchedule),
            subtitle: Text(l10n.invSipHelp),
            value: _sipOn,
            onChanged: (bool on) => setState(() => _sipOn = on),
          ),
          if (_sipOn) ...<Widget>[
            TextField(
              controller: _sipAmount,
              keyboardType: const TextInputType.numberWithOptions(
                decimal: true,
              ),
              decoration: InputDecoration(
                labelText: l10n.invSipEditAmount,
                errorText: fieldErrors['sip.amount'] ?? fieldErrors['sip'],
              ),
            ),
            field(_sipDay, l10n.invSipDay, 'sip.day', number: true),
            field(_sipStart, l10n.invSipStart, 'sip.start'),
            field(_sipEnd, l10n.invSipEnd, 'sip.end'),
          ],
        ],
        field(_notes, l10n.invNotes, 'notes'),
      ],
    );
  }
}

/// At maturity: the payout (date, amount) or a renewal (new terms), which
/// creates the next deposit linked to this one.
class _MatureSheet extends ConsumerStatefulWidget {
  const _MatureSheet({required this.detail});

  final HoldingDetailDto detail;

  @override
  ConsumerState<_MatureSheet> createState() => _MatureSheetState();
}

class _MatureSheetState extends ConsumerState<_MatureSheet>
    with _SheetSave<_MatureSheet> {
  late final HoldingDto _h = widget.detail.holding;
  late final HoldingTermsDto _terms = widget.detail.terms;
  late final TextEditingController _date = TextEditingController(
    text: _h.maturity?.date ?? '',
  );
  late final TextEditingController _amount = TextEditingController(
    text: widget.detail.maturity?.value.amount ?? '',
  );
  late final TextEditingController _rate = TextEditingController(
    text: _terms.ratePercent ?? '',
  );
  late final TextEditingController _months = TextEditingController(
    text: '${_terms.tenureMonths ?? 12}',
  );
  late final TextEditingController _days = TextEditingController(
    text: '${_terms.tenureDays ?? 0}',
  );
  late String _compounding = _terms.compounding?.json ?? 'quarterly';
  bool _renew = false;

  @override
  void dispose() {
    for (final TextEditingController c in <TextEditingController>[
      _date,
      _amount,
      _rate,
      _months,
      _days,
    ]) {
      c.dispose();
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final bool fd = _h.holdingType.json == 'fd';
    final bool canRenew = widget.detail.actions.renew;
    return _SheetFrame(
      title: l10n.invRecordMaturity,
      error: error,
      busy: busy,
      saveLabel: l10n.invSave,
      onSave: () {
        final String amount = _amount.text.trim();
        final String date = _date.text.trim();
        final HoldingMatureInput input = HoldingMatureInput(
          version: _h.version,
          action: _renew
              ? HoldingMatureInputAction.renewal
              : HoldingMatureInputAction.payout,
          date: date.isEmpty ? null : date,
          amount: !_renew && amount.isNotEmpty ? amount : null,
          renewal: _renew
              ? HoldingRenewalInput(
                  ratePercent: _rate.text.trim(),
                  tenureMonths: int.tryParse(_months.text.trim()) ?? 0,
                  tenureDays: fd ? int.tryParse(_days.text.trim()) ?? 0 : null,
                  compounding: fd
                      ? HoldingRenewalInputCompounding.fromJson(_compounding)
                      : null,
                  amount: amount.isEmpty ? null : amount,
                )
              : null,
        );
        save((InvestmentsApi api) => api.mature(_h.id, input));
      },
      children: <Widget>[
        if (canRenew)
          SegmentedButton<bool>(
            segments: <ButtonSegment<bool>>[
              ButtonSegment<bool>(
                value: false,
                label: Text(l10n.invMaturePayout),
              ),
              ButtonSegment<bool>(
                value: true,
                label: Text(l10n.invMatureRenewal),
              ),
            ],
            selected: <bool>{_renew},
            onSelectionChanged: (Set<bool> v) =>
                setState(() => _renew = v.first),
          ),
        if (_renew) Text(l10n.invRenewHelp),
        TextField(
          controller: _date,
          decoration: InputDecoration(
            labelText: l10n.invMatureDate,
            errorText: fieldErrors['date'],
          ),
        ),
        TextField(
          controller: _amount,
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          decoration: InputDecoration(
            labelText: _renew ? l10n.invRenewAmount : l10n.invMatureAmount,
            errorText: fieldErrors['amount'],
          ),
        ),
        if (_renew) ...<Widget>[
          TextField(
            controller: _rate,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            decoration: InputDecoration(
              labelText: l10n.invRatePercent,
              errorText: fieldErrors['renewal'],
            ),
          ),
          TextField(
            controller: _months,
            keyboardType: TextInputType.number,
            decoration: InputDecoration(labelText: l10n.invMonths),
          ),
          if (fd) ...<Widget>[
            TextField(
              controller: _days,
              keyboardType: TextInputType.number,
              decoration: InputDecoration(labelText: l10n.invTenureDays),
            ),
            DropdownButtonFormField<String>(
              initialValue: _compounding,
              decoration: InputDecoration(labelText: l10n.invCompounding),
              items: <DropdownMenuItem<String>>[
                for (final String c in compoundings)
                  DropdownMenuItem<String>(
                    value: c,
                    child: Text(compoundingLabel(l10n, c)),
                  ),
              ],
              onChanged: (String? c) =>
                  setState(() => _compounding = c ?? _compounding),
            ),
          ],
        ],
      ],
    );
  }
}

/// Records a flow (kind, date, amount) or a value (date, amount, or
/// units × NAV/price; grams × price per gram for gold).
class _AmountSheet extends ConsumerStatefulWidget {
  const _AmountSheet({required this.holding, required this.flow});

  final HoldingDto holding;
  final bool flow;

  @override
  ConsumerState<_AmountSheet> createState() => _AmountSheetState();
}

class _AmountSheetState extends ConsumerState<_AmountSheet>
    with _SheetSave<_AmountSheet> {
  final IdempotentSubmission _submission = IdempotentSubmission();
  final TextEditingController _date = TextEditingController(
    text: LocalDates.format(DateTime.now()),
  );
  final TextEditingController _amount = TextEditingController();
  final TextEditingController _quantity = TextEditingController();
  final TextEditingController _price = TextEditingController();
  String _kind = 'invest';
  bool _byUnits = false;
  String _transactionId = '';

  bool get _gold => widget.holding.holdingType.json == 'gold';

  @override
  void dispose() {
    _date.dispose();
    _amount.dispose();
    _quantity.dispose();
    _price.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final String id = widget.holding.id;
    if (widget.flow) {
      final InvestmentFlowInput input = InvestmentFlowInput(
        amount: _amount.text.trim(),
        date: _date.text.trim(),
        kind: InvestmentFlowInputKind.fromJson(_kind),
        transactionId: _transactionId.isEmpty ? null : _transactionId,
      );
      await save(
        (InvestmentsApi api) =>
            api.addFlow(id, input, key: _submission.keyFor(input.toJson())),
      );
    } else {
      final InvestmentValueInput input = _byUnits
          ? InvestmentValueInput(
              date: _date.text.trim(),
              quantity: _quantity.text.trim(),
              unitPrice: _price.text.trim(),
            )
          : InvestmentValueInput(
              date: _date.text.trim(),
              amount: _amount.text.trim(),
            );
      await save(
        (InvestmentsApi api) =>
            api.addValue(id, input, key: _submission.keyFor(input.toJson())),
      );
    }
    if (error == null) {
      _submission.reset();
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    const TextInputType decimal = TextInputType.numberWithOptions(
      decimal: true,
    );
    return _SheetFrame(
      title: widget.flow ? l10n.invRecordFlow : l10n.invUpdateValue,
      error: error,
      busy: busy,
      saveLabel: l10n.invSave,
      onSave: _save,
      children: <Widget>[
        if (widget.flow)
          DropdownButtonFormField<String>(
            initialValue: _kind,
            decoration: InputDecoration(labelText: l10n.invFlowKind),
            items: <DropdownMenuItem<String>>[
              for (final String k in flowKinds)
                DropdownMenuItem<String>(
                  value: k,
                  child: Text(flowKindLabel(l10n, k)),
                ),
            ],
            onChanged: (String? k) => setState(() {
              _kind = k ?? _kind;
              _transactionId = '';
            }),
          )
        else
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(_gold ? l10n.invByGrams : l10n.invByUnits),
            value: _byUnits,
            onChanged: (bool on) => setState(() => _byUnits = on),
          ),
        TextField(
          controller: _date,
          decoration: InputDecoration(
            labelText: l10n.invDate,
            errorText: fieldErrors['date'],
          ),
          onChanged: widget.flow ? (_) => setState(() {}) : null,
        ),
        if (!widget.flow && _byUnits) ...<Widget>[
          TextField(
            controller: _quantity,
            keyboardType: decimal,
            decoration: InputDecoration(
              labelText: _gold ? l10n.invGrams : l10n.invUnitsDecimals,
              errorText: fieldErrors['quantity'],
            ),
          ),
          TextField(
            controller: _price,
            keyboardType: decimal,
            decoration: InputDecoration(
              labelText: _gold ? l10n.invPricePerGram : l10n.invNavPrice,
              errorText: fieldErrors['unit_price'],
            ),
          ),
        ] else
          TextField(
            controller: _amount,
            keyboardType: decimal,
            decoration: InputDecoration(
              labelText: l10n.invAmount,
              errorText: fieldErrors['amount'],
            ),
            onChanged: widget.flow ? (_) => setState(() {}) : null,
          ),
        if (widget.flow) _transactionPicker(context),
      ],
    );
  }

  /// The query for transactions this flow could be backed by, once the
  /// amount is a plain decimal and the date a full date.
  LinkCandidatesQuery? get _linkQuery {
    final String amount = _amount.text.trim();
    final String date = _date.text.trim();
    if (!RegExp(r'^\d+(\.\d+)?$').hasMatch(amount) ||
        !RegExp(r'^\d{4}-\d{2}-\d{2}$').hasMatch(date)) {
      return null;
    }
    return (
      holdingId: widget.holding.id,
      kind: _kind,
      amount: amount,
      date: date,
    );
  }

  /// Links the flow to one of your transactions (as on the web): optional,
  /// offered once the amount and date are filled in.
  Widget _transactionPicker(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final LinkCandidatesQuery? query = _linkQuery;
    final AsyncValue<List<InvestmentLinkCandidate>>? found = query == null
        ? null
        : ref.watch(investmentLinkCandidatesProvider(query));
    final List<InvestmentLinkCandidate> candidates =
        found?.value ?? <InvestmentLinkCandidate>[];
    final String chosen =
        candidates.any(
          (InvestmentLinkCandidate c) => c.transactionId == _transactionId,
        )
        ? _transactionId
        : '';
    String? note;
    if (found != null && !found.isLoading) {
      if (found.hasError) {
        note = l10n.invCandidatesError;
      } else if (candidates.isEmpty) {
        note = l10n.invNoCandidates;
      }
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        DropdownButtonFormField<String>(
          key: ValueKey<LinkCandidatesQuery?>(query),
          initialValue: chosen,
          isExpanded: true,
          decoration: InputDecoration(
            labelText: l10n.invTransaction,
            helperText: note ?? l10n.invTransactionHelp,
            helperMaxLines: 3,
            errorText: fieldErrors['transaction_id'],
          ),
          items: <DropdownMenuItem<String>>[
            DropdownMenuItem<String>(
              value: '',
              child: Text(l10n.invNoTransaction),
            ),
            for (final InvestmentLinkCandidate c in candidates)
              DropdownMenuItem<String>(
                value: c.transactionId,
                child: Text(
                  <String>[
                    LocalDates.display(c.localDate, locale: locale),
                    c.accountName,
                    if ((c.description ?? '').isNotEmpty) c.description!,
                  ].join(' · '),
                  overflow: TextOverflow.ellipsis,
                ),
              ),
          ],
          onChanged: (String? id) => setState(() => _transactionId = id ?? ''),
        ),
        if (found?.isLoading ?? false)
          Semantics(
            label: l10n.loadingLabel,
            child: const LinearProgressIndicator(),
          ),
      ],
    );
  }
}

class _SipSection extends ConsumerWidget {
  const _SipSection({required this.holding});

  final HoldingDto holding;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final InvestmentSipSuggestions? sip = ref
        .watch(sipProvider(holding.id))
        .value;
    if (sip == null) {
      return const SizedBox.shrink();
    }
    return SectionCard(
      title: l10n.invSipTitle,
      children: <Widget>[
        for (final InvestmentSipDue due in sip.due)
          ExpansionTile(
            title: Text(
              l10n.invSipDue(LocalDates.display(due.dueOn, locale: locale)),
            ),
            subtitle: Text(
              due.recorded
                  ? l10n.invSipRecorded
                  : l10n.invSipMatches(due.candidates.length),
            ),
            children: <Widget>[
              for (final InvestmentLinkCandidate c in due.candidates)
                ListTile(
                  title: Text(
                    '${LocalDates.display(c.localDate, locale: locale)} · ${c.accountName}',
                  ),
                  trailing: TextButton(
                    onPressed: () async {
                      final InvestmentFlowInput input = InvestmentFlowInput(
                        amount: c.amount.amount,
                        date: c.localDate,
                        kind: InvestmentFlowInputKind.sip,
                        sipDueOn: due.dueOn,
                        transactionId: c.transactionId,
                      );
                      try {
                        await ref
                            .read(investmentsApiProvider)
                            .addFlow(
                              holding.id,
                              input,
                              key: Idempotency.generateKey(),
                            );
                      } on Object catch (error) {
                        if (context.mounted) {
                          showSnack(context, investmentsErrorText(l10n, error));
                        }
                      }
                      ref.read(investmentsRevisionProvider.notifier).bump();
                    },
                    child: Text(l10n.invSipAccept),
                  ),
                ),
            ],
          ),
      ],
    );
  }
}
