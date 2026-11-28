import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/loans/application/loans_providers.dart';
import 'package:montra_mobile/features/loans/data/loans_api.dart';
import 'package:montra_mobile/features/loans/domain/loans_codes.dart';
import 'package:montra_mobile/features/loans/domain/loans_display.dart';
import 'package:montra_mobile/features/loans/presentation/loans_widgets.dart';

/// "As per lender schedule": paste the lender's table (CSV, semicolon or
/// tab separated), review the rows Montra read and any lines it could not,
/// then save them as the schedule. Montra's own formula is then shown next
/// to each row. Nothing is saved until Save; "Use Montra's formula" goes
/// back (the lender's tables are kept).
class LenderScheduleScreen extends ConsumerStatefulWidget {
  /// Creates the screen for [loanId].
  const LenderScheduleScreen({required this.loanId, super.key});

  /// The loan.
  final String loanId;

  @override
  ConsumerState<LenderScheduleScreen> createState() =>
      _LenderScheduleScreenState();
}

class _LenderScheduleScreenState extends ConsumerState<LenderScheduleScreen> {
  final TextEditingController _csv = TextEditingController();
  LoanLenderCsvResult? _result;
  Object? _error;
  bool _reading = false;

  @override
  void dispose() {
    _csv.dispose();
    super.dispose();
  }

  Future<void> _parse(String currency) async {
    final String text = _csv.text.trim();
    if (text.isEmpty) {
      setState(() => _error = null);
      return;
    }
    setState(() {
      _reading = true;
      _error = null;
      _result = null;
    });
    final LoansApi api = ref.read(loansApiProvider);
    try {
      final LoanLenderCsvResult r = await api.parseLenderCsv(
        LoanLenderCsvInput(currency: currency, csv: text),
      );
      if (mounted) {
        setState(() {
          _result = r;
          _reading = false;
        });
      }
    } on Object catch (error) {
      if (mounted) {
        setState(() {
          _error = error;
          _reading = false;
        });
      }
    }
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final LoanLenderCsvResult? r = _result;
    if (r == null || r.rows.isEmpty) {
      return;
    }
    final LoanController c = ref.read(loanProvider(widget.loanId).notifier);
    try {
      await c.useLenderSchedule(<LoanLenderRowInput>[
        for (final LoanLenderParsedRow row in r.rows)
          LoanLenderRowInput(
            number: row.number,
            dueOn: row.dueOn,
            installment: row.installment.amount,
            interest: row.interest.amount,
            principal: row.principal.amount,
          ),
      ]);
      if (mounted) {
        showSnack(context, l10n.loansLenderSaved);
        leaveTo(context, AppRoutes.loan(widget.loanId));
      }
    } on Object catch (error) {
      if (isVersionConflict(error)) {
        await c.reload();
      }
      if (mounted) {
        setState(() => _error = error);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<LoanDetail> loan = ref.watch(loanProvider(widget.loanId));
    return Scaffold(
      appBar: AppBar(title: Text(l10n.loansLenderTitle)),
      body: LoanValueView<LoanDetail>(
        value: loan,
        onRetry: () => ref.invalidate(loanProvider(widget.loanId)),
        loadingLabel: l10n.loansLoadingOne,
        data: (LoanDetail x) => x.state == LoanDetailState.archived
            ? MessageStateView(
                icon: Icons.archive_outlined,
                title: l10n.loansEditArchivedTitle,
                body: l10n.loansErrArchived,
              )
            : _body(context, x),
      ),
    );
  }

  Widget _body(BuildContext context, LoanDetail x) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String numbers = numberLocaleOf(context, ref);
    final LoanLenderCsvResult? r = _result;
    final Object? e = _error;
    return ScrollableContent(
      children: <Widget>[
        Text(l10n.loansLenderIntro),
        const SizedBox(height: Insets.md),
        if (x.method == LoanDetailMethod.lenderSchedule) ...<Widget>[
          NoticeBanner(
            tone: NoticeTone.info,
            message: l10n.loansLenderInUse,
            action: TextButton(
              onPressed: () => runLoanAction(
                context,
                ref,
                x.id,
                ref.read(loanProvider(x.id).notifier).useFormula,
                done: l10n.loansFormulaUsed,
              ),
              child: Text(l10n.loansUseFormula),
            ),
          ),
          const SizedBox(height: Insets.md),
        ],
        TextField(
          controller: _csv,
          minLines: 6,
          maxLines: 14,
          keyboardType: TextInputType.multiline,
          autocorrect: false,
          enableSuggestions: false,
          decoration: InputDecoration(
            labelText: l10n.loansLenderPasteLabel,
            helperText: l10n.loansLenderPasteHelp,
            helperMaxLines: 4,
            alignLabelWithHint: true,
          ),
          onChanged: (_) => setState(() => _result = null),
        ),
        const SizedBox(height: Insets.md),
        OutlinedButton.icon(
          onPressed: _reading ? null : () => _parse(x.currency),
          icon: const Icon(Icons.table_chart_outlined),
          label: Text(l10n.loansLenderRead),
        ),
        if (_reading)
          Padding(
            padding: const EdgeInsets.only(top: Insets.sm),
            child: Semantics(
              label: l10n.loansLenderReading,
              child: const LinearProgressIndicator(),
            ),
          ),
        if (e != null) ...<Widget>[
          const SizedBox(height: Insets.md),
          NoticeBanner(tone: NoticeTone.error, message: loansError(l10n, e)),
        ],
        if (r != null) ...<Widget>[
          const SizedBox(height: Insets.md),
          if (r.problems.isNotEmpty)
            NoticeBanner(
              tone: NoticeTone.warning,
              title: l10n.loansLenderProblems(r.problems.length),
              message: r.problems
                  .map(
                    (LoanLenderCsvProblem p) => l10n.loansLenderProblemLine(
                      p.line,
                      csvProblemLabel(l10n, p.problem),
                    ),
                  )
                  .join('\n'),
            ),
          const SizedBox(height: Insets.md),
          Text(
            l10n.loansLenderRowsRead(r.rows.length),
            style: Theme.of(context).textTheme.titleMedium,
          ),
          for (final LoanLenderParsedRow row in r.rows)
            Card(
              child: ListTile(
                title: Text(
                  l10n.loansRowTitle(
                    row.number,
                    LocalDates.display(row.dueOn, locale: locale),
                  ),
                ),
                subtitle: Text(
                  <String>[
                    l10n.loansRowDue(formatMoneyText(row.installment, numbers)),
                    l10n.loansRowInterestShort(
                      formatMoneyText(row.interest, numbers),
                    ),
                    l10n.loansRowPrincipal(
                      formatMoneyText(row.principal, numbers),
                    ),
                  ].join(' · '),
                ),
              ),
            ),
          const SizedBox(height: Insets.md),
          if (r.rows.isEmpty)
            Text(l10n.loansLenderNothingRead)
          else ...<Widget>[
            Text(l10n.loansLenderSaveNote),
            const SizedBox(height: Insets.md),
            SubmitButton(label: l10n.loansLenderSave, onPressed: _save),
          ],
        ],
        const SizedBox(height: Insets.lg),
      ],
    );
  }
}
