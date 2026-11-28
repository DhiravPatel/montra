import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/loans/application/loans_providers.dart';
import 'package:montra_mobile/features/loans/data/loans_api.dart';
import 'package:montra_mobile/features/loans/domain/loans_codes.dart';
import 'package:montra_mobile/features/loans/domain/loans_display.dart';
import 'package:montra_mobile/features/loans/presentation/event_fields.dart';
import 'package:montra_mobile/features/loans/presentation/loans_widgets.dart';

/// Loads loan [loanId] and builds [body] with it; loading, error and
/// archived/closed states are shown here.
class _WithLoan extends ConsumerWidget {
  const _WithLoan({
    required this.loanId,
    required this.title,
    required this.body,
  });

  final String loanId;
  final String title;
  final Widget Function(LoanDetail loan) body;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return Scaffold(
      appBar: AppBar(title: Text(title)),
      body: LoanValueView<LoanDetail>(
        value: ref.watch(loanProvider(loanId)),
        onRetry: () => ref.invalidate(loanProvider(loanId)),
        loadingLabel: l10n.loansLoadingOne,
        data: (LoanDetail loan) => switch (loan.state) {
          LoanDetailState.archived => MessageStateView(
            icon: Icons.archive_outlined,
            title: l10n.loansEditArchivedTitle,
            body: l10n.loansErrArchived,
          ),
          LoanDetailState.closed => MessageStateView(
            icon: Icons.lock_outline,
            title: l10n.loansClosedTitle,
            body: l10n.loansErrClosed,
          ),
          _ => body(loan),
        },
      ),
    );
  }
}

/// Records a prepayment, rate change, moratorium or foreclosure ([kind]).
/// The old and new schedules are shown side by side BEFORE the person
/// confirms; the record button only works for the change previewed.
class LoanEventScreen extends StatelessWidget {
  /// Creates the screen.
  const LoanEventScreen({required this.loanId, required this.kind, super.key});

  /// The loan.
  final String loanId;

  /// `prepayment`, `rate_change`, `moratorium` or `foreclosure`.
  final String kind;

  @override
  Widget build(BuildContext context) => _WithLoan(
    loanId: loanId,
    title: context.l10n.loansRecordTitle(eventKindLabel(context.l10n, kind)),
    body: (LoanDetail loan) => _RecordEvent(loan: loan, kind: kind),
  );
}

class _RecordEvent extends ConsumerStatefulWidget {
  const _RecordEvent({required this.loan, required this.kind});

  final LoanDetail loan;
  final String kind;

  @override
  ConsumerState<_RecordEvent> createState() => _RecordEventState();
}

class _RecordEventState extends ConsumerState<_RecordEvent> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late final EventDraft _draft = EventDraft(widget.kind);
  final IdempotentSubmission _submission = IdempotentSubmission();
  LoanComparison? _comparison;
  String? _previewed;
  Object? _error;
  bool _planned = false;

  @override
  void dispose() {
    _draft.dispose();
    super.dispose();
  }

  void _changed() => setState(() {
    _comparison = null;
    _previewed = null;
    _error = null;
  });

  Future<void> _useChangeEmi() async {
    _draft.mode = 'change_emi';
    _changed();
    await _preview();
  }

  Future<void> _preview() async {
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final LoanEventInput? input = eventInputOf(
      context,
      ref,
      _draft,
      widget.loan.currency,
    );
    if (input == null) {
      setState(() => _error = null);
      return;
    }
    final LoansApi api = ref.read(loansApiProvider);
    try {
      final LoanComparison c = await api.whatIf(
        widget.loan.id,
        <LoanEventInput>[input],
      );
      if (mounted) {
        setState(() {
          _comparison = c;
          _previewed = jsonEncode(input.toJson());
          _error = null;
        });
      }
    } on Object catch (error) {
      if (mounted) {
        setState(() {
          _error = error;
          if (isVersionConflict(error)) {
            // The loan changed elsewhere: preview again on what is stored.
            _comparison = null;
            _previewed = null;
          }
        });
      }
    }
  }

  Future<void> _record() async {
    final AppLocalizations l10n = context.l10n;
    final LoanEventInput? input = eventInputOf(
      context,
      ref,
      _draft,
      widget.loan.currency,
    );
    if (input == null || jsonEncode(input.toJson()) != _previewed) {
      _changed();
      return;
    }
    final LoanController c = ref.read(loanProvider(widget.loan.id).notifier);
    try {
      await c.recordEvent(
        (int version) =>
            eventCreateOf(input, version: version, planned: _planned),
        key: _submission.keyFor(<String, Object?>{
          ...input.toJson(),
          'planned': _planned,
        }),
      );
      _submission.reset();
      if (mounted) {
        showSnack(context, l10n.loansEventRecorded);
        leaveTo(context, AppRoutes.loan(widget.loan.id));
      }
    } on Object catch (error) {
      if (isVersionConflict(error)) {
        await c.reload();
      }
      if (error is ApiException &&
          error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (mounted) {
        setState(() {
          _error = error;
          if (isVersionConflict(error)) {
            // The loan changed elsewhere: preview again on what is stored.
            _comparison = null;
            _previewed = null;
          }
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final LoanComparison? c = _comparison;
    final Object? e = _error;
    return Form(
      key: _form,
      child: ScrollableContent(
        children: <Widget>[
          Text(switch (widget.kind) {
            'prepayment' => l10n.loansPrepaymentIntro,
            'rate_change' => l10n.loansRateChangeIntro,
            'moratorium' => l10n.loansMoratoriumIntro,
            _ => l10n.loansForeclosureIntro,
          }),
          const SizedBox(height: Insets.md),
          EventFields(
            draft: _draft,
            currency: widget.loan.currency,
            onChanged: _changed,
            allowTransaction: true,
          ),
          if (widget.kind == 'prepayment')
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(l10n.loansPlannedLabel),
              subtitle: Text(l10n.loansPlannedHelp),
              value: _planned,
              onChanged: (bool v) => setState(() => _planned = v),
            ),
          const SizedBox(height: Insets.md),
          if (e != null) ...<Widget>[
            NoticeBanner(
              tone: NoticeTone.error,
              message: loansError(l10n, e),
              action: offersChangeEmi(_draft, e)
                  ? TextButton(
                      onPressed: _useChangeEmi,
                      child: Text(l10n.loansUseChangeEmi),
                    )
                  : null,
            ),
            const SizedBox(height: Insets.md),
          ],
          SubmitButton(
            kind: SubmitButtonKind.outlined,
            icon: Icons.compare_arrows,
            label: l10n.loansPreviewChange,
            onPressed: _preview,
          ),
          if (c != null) ...<Widget>[
            const SizedBox(height: Insets.md),
            Card(child: ComparisonView(comparison: c)),
            const SizedBox(height: Insets.md),
            Text(
              widget.kind == 'foreclosure'
                  ? l10n.loansForeclosureCloses
                  : l10n.loansRecordNote,
            ),
            const SizedBox(height: Insets.md),
            SubmitButton(label: l10n.loansRecordConfirm, onPressed: _record),
          ] else
            Padding(
              padding: const EdgeInsets.only(top: Insets.sm),
              child: Text(l10n.loansPreviewFirst),
            ),
        ],
      ),
    );
  }
}

/// The what-if panel: "pay ₹50,000 extra in March", "pay ₹5,000 more every
/// month", a rate change or a moratorium. The API's answer is shown side by
/// side and is NEVER saved; only Apply records it (a prepayment as a
/// planned event).
class LoanWhatIfScreen extends StatelessWidget {
  /// Creates the screen.
  const LoanWhatIfScreen({required this.loanId, super.key});

  /// The loan.
  final String loanId;

  @override
  Widget build(BuildContext context) => _WithLoan(
    loanId: loanId,
    title: context.l10n.loansWhatIfTitle,
    body: (LoanDetail loan) => _WhatIf(loan: loan),
  );
}

enum _Scenario { once, monthly, rate, moratorium }

class _WhatIf extends ConsumerStatefulWidget {
  const _WhatIf({required this.loan});

  final LoanDetail loan;

  @override
  ConsumerState<_WhatIf> createState() => _WhatIfState();
}

class _WhatIfState extends ConsumerState<_WhatIf> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final EventDraft _draft = EventDraft('prepayment');
  final IdempotentSubmission _submission = IdempotentSubmission();
  _Scenario _scenario = _Scenario.once;
  LoanComparison? _comparison;
  String? _previewed;
  Object? _error;
  bool _running = false;

  @override
  void dispose() {
    _draft.dispose();
    super.dispose();
  }

  void _changed() => setState(() {
    _comparison = null;
    _previewed = null;
    _error = null;
  });

  void _setScenario(_Scenario s) {
    _scenario = s;
    _draft.setKind(switch (s) {
      _Scenario.once || _Scenario.monthly => 'prepayment',
      _Scenario.rate => 'rate_change',
      _Scenario.moratorium => 'moratorium',
    });
    _draft.monthly = s == _Scenario.monthly;
    _changed();
  }

  Future<void> _useChangeEmi() async {
    _draft.mode = 'change_emi';
    _changed();
    await _run();
  }

  Future<void> _run() async {
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final LoanEventInput? input = eventInputOf(
      context,
      ref,
      _draft,
      widget.loan.currency,
    );
    if (input == null) {
      return;
    }
    setState(() => _running = true);
    try {
      final LoanComparison c = await ref.read(loansApiProvider).whatIf(
        widget.loan.id,
        <LoanEventInput>[input],
      );
      if (mounted) {
        setState(() {
          _comparison = c;
          _previewed = jsonEncode(input.toJson());
          _error = null;
          _running = false;
        });
      }
    } on Object catch (error) {
      if (mounted) {
        setState(() {
          _error = error;
          _running = false;
        });
      }
    }
  }

  Future<void> _apply() async {
    final AppLocalizations l10n = context.l10n;
    final LoanEventInput? input = eventInputOf(
      context,
      ref,
      _draft,
      widget.loan.currency,
    );
    if (input == null || jsonEncode(input.toJson()) != _previewed) {
      _changed();
      return;
    }
    final bool prepayment = input.kind == LoanEventInputKind.prepayment;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.loansApplyTitle,
      body: prepayment ? l10n.loansApplyPlannedBody : l10n.loansApplyBody,
      confirmLabel: l10n.loansApply,
    );
    if (!ok || !mounted) {
      return;
    }
    final LoanController c = ref.read(loanProvider(widget.loan.id).notifier);
    try {
      await c.recordEvent(
        (int version) =>
            eventCreateOf(input, version: version, planned: prepayment),
        key: _submission.keyFor(input.toJson()),
      );
      _submission.reset();
      if (mounted) {
        showSnack(
          context,
          prepayment ? l10n.loansAppliedPlanned : l10n.loansEventRecorded,
        );
        leaveTo(context, AppRoutes.loan(widget.loan.id));
      }
    } on Object catch (error) {
      if (isVersionConflict(error)) {
        await c.reload();
      }
      if (error is ApiException &&
          error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (mounted) {
        setState(() {
          _error = error;
          if (isVersionConflict(error)) {
            // The loan changed elsewhere: preview again on what is stored.
            _comparison = null;
            _previewed = null;
          }
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final LoanComparison? c = _comparison;
    final Object? e = _error;
    final bool lender = widget.loan.method == LoanDetailMethod.lenderSchedule;
    return Form(
      key: _form,
      child: ScrollableContent(
        children: <Widget>[
          NoticeBanner(tone: NoticeTone.info, message: l10n.loansWhatIfNever),
          if (lender) ...<Widget>[
            const SizedBox(height: Insets.sm),
            NoticeBanner(
              tone: NoticeTone.info,
              title: l10n.loansEstimateBadge,
              message: l10n.loansEstimateBecause(
                l10n.loansEstimateLenderBalance,
              ),
            ),
          ],
          const SizedBox(height: Insets.md),
          Semantics(
            container: true,
            label: l10n.loansScenarioLabel,
            child: Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.sm,
              children: <Widget>[
                for (final _Scenario s in _Scenario.values)
                  ChoiceChip(
                    label: Text(switch (s) {
                      _Scenario.once => l10n.loansScenarioOnce,
                      _Scenario.monthly => l10n.loansScenarioMonthly,
                      _Scenario.rate => l10n.loansScenarioRate,
                      _Scenario.moratorium => l10n.loansScenarioMoratorium,
                    }),
                    selected: _scenario == s,
                    onSelected: (_) => _setScenario(s),
                  ),
              ],
            ),
          ),
          const SizedBox(height: Insets.md),
          EventFields(
            draft: _draft,
            currency: widget.loan.currency,
            onChanged: _changed,
          ),
          const SizedBox(height: Insets.md),
          if (e != null) ...<Widget>[
            NoticeBanner(
              tone: NoticeTone.error,
              message: loansError(l10n, e),
              action: offersChangeEmi(_draft, e)
                  ? TextButton(
                      onPressed: _useChangeEmi,
                      child: Text(l10n.loansUseChangeEmi),
                    )
                  : null,
            ),
            const SizedBox(height: Insets.md),
          ],
          FilledButton.icon(
            onPressed: _running ? null : _run,
            icon: const Icon(Icons.science_outlined),
            label: Text(l10n.loansWhatIfRun),
          ),
          if (_running)
            Padding(
              padding: const EdgeInsets.only(top: Insets.sm),
              child: Semantics(
                label: l10n.loansPreviewLoading,
                child: const LinearProgressIndicator(),
              ),
            ),
          if (c != null) ...<Widget>[
            const SizedBox(height: Insets.md),
            Card(child: ComparisonView(comparison: c)),
            const SizedBox(height: Insets.sm),
            Text(l10n.loansNotAdvice),
            const SizedBox(height: Insets.md),
            OutlinedButton.icon(
              onPressed: _apply,
              icon: const Icon(Icons.check),
              label: Text(l10n.loansApply),
            ),
          ],
        ],
      ),
    );
  }
}
