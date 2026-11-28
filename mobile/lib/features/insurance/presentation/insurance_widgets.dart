import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/insurance/application/insurance_providers.dart';
import 'package:montra_mobile/features/insurance/data/insurance_api.dart';
import 'package:montra_mobile/features/insurance/domain/insurance_display.dart';

/// Opens [sheet] as a scroll-controlled bottom sheet; it closes with the
/// policy's new detail on success.
Future<InsurancePolicyDetail?> showInsuranceSheet(
  BuildContext context,
  Widget sheet,
) => showModalBottomSheet<InsurancePolicyDetail>(
  context: context,
  isScrollControlled: true,
  useSafeArea: true,
  showDragHandle: true,
  builder: (BuildContext _) => sheet,
);

/// A bottom sheet with a title, the error of the last attempt and a save
/// button.
class InsuranceSheetFrame extends StatelessWidget {
  /// Creates the frame.
  const InsuranceSheetFrame({
    required this.title,
    required this.error,
    required this.busy,
    required this.onSave,
    required this.saveLabel,
    required this.children,
    this.destructive = false,
    super.key,
  });

  /// Title.
  final String title;

  /// The last attempt's error.
  final String? error;

  /// Whether a request is running.
  final bool busy;

  /// Saves.
  final VoidCallback onSave;

  /// The save button's text.
  final String saveLabel;

  /// Fields.
  final List<Widget> children;

  /// Whether the save button is destructive.
  final bool destructive;

  @override
  Widget build(BuildContext context) {
    final ColorScheme scheme = Theme.of(context).colorScheme;
    return Padding(
      padding: EdgeInsets.only(
        left: Insets.md,
        right: Insets.md,
        bottom: MediaQuery.viewInsetsOf(context).bottom + Insets.md,
      ),
      child: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Semantics(
              header: true,
              child: Text(title, style: Theme.of(context).textTheme.titleLarge),
            ),
            if (error != null)
              Padding(
                padding: const EdgeInsets.only(top: Insets.sm),
                child: Semantics(
                  liveRegion: true,
                  child: Text(error!, style: TextStyle(color: scheme.error)),
                ),
              ),
            const SizedBox(height: Insets.sm),
            ...children,
            const SizedBox(height: Insets.md),
            FilledButton(
              style: destructive
                  ? FilledButton.styleFrom(
                      backgroundColor: scheme.error,
                      foregroundColor: scheme.onError,
                    )
                  : null,
              onPressed: busy ? null : onSave,
              child: Text(saveLabel),
            ),
          ],
        ),
      ),
    );
  }
}

/// Shared save logic for the policy sheets: on success the sheet closes
/// with the new detail; on failure it shows the error, and a stale version
/// (or a state changed elsewhere) reloads the policy through the
/// controller.
mixin InsuranceSheetSave<T extends ConsumerStatefulWidget> on ConsumerState<T> {
  /// The last attempt's error.
  String? error;

  /// Field problems of the last attempt, by body member.
  Map<String, String> fieldErrors = const <String, String>{};

  /// Whether a request is running.
  bool busy = false;

  /// Runs [call]; true on success (the sheet is closed with its result).
  Future<bool> save(
    Future<InsurancePolicyDetail> Function(InsuranceApi api) call, {
    bool financeChanged = false,
  }) async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      busy = true;
      error = null;
      fieldErrors = const <String, String>{};
    });
    try {
      final InsurancePolicyDetail d = await ref
          .read(insuranceControllerProvider)
          .run(call, financeChanged: financeChanged);
      if (mounted) {
        Navigator.of(context).pop(d);
      }
      return true;
    } on Object catch (e) {
      if (mounted) {
        setState(() {
          error = insuranceErrorText(l10n, e);
          fieldErrors = insuranceFieldErrors(l10n, e);
        });
      }
      return false;
    } finally {
      if (mounted) {
        setState(() => busy = false);
      }
    }
  }
}

/// Edits a list of name labels (who is covered, nominees): a text field
/// to add one and a removable chip per name. Names are labels only.
class NameListField extends StatefulWidget {
  /// Creates the field.
  const NameListField({
    required this.label,
    required this.names,
    required this.onChanged,
    this.helperText,
    this.errorText,
    super.key,
  });

  /// Field label.
  final String label;

  /// The names.
  final List<String> names;

  /// Called with the new list.
  final ValueChanged<List<String>> onChanged;

  /// Helper text.
  final String? helperText;

  /// Error text.
  final String? errorText;

  @override
  State<NameListField> createState() => _NameListFieldState();
}

class _NameListFieldState extends State<NameListField> {
  final TextEditingController _text = TextEditingController();

  @override
  void dispose() {
    _text.dispose();
    super.dispose();
  }

  void _add() {
    final String name = _text.text.trim();
    if (name.isEmpty || widget.names.length >= maxPolicyNames) {
      return;
    }
    final bool known = widget.names.any(
      (String n) => n.toLowerCase() == name.toLowerCase(),
    );
    _text.clear();
    if (!known) {
      widget.onChanged(<String>[...widget.names, name]);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final bool full = widget.names.length >= maxPolicyNames;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        TextField(
          controller: _text,
          enabled: !full,
          textInputAction: TextInputAction.done,
          onSubmitted: (_) => _add(),
          decoration: InputDecoration(
            labelText: widget.label,
            helperText: full ? l10n.insNamesFull : widget.helperText,
            helperMaxLines: 3,
            errorText: widget.errorText,
            errorMaxLines: 3,
            suffixIcon: IconButton(
              tooltip: l10n.insNameAdd(widget.label),
              icon: const Icon(Icons.add),
              onPressed: full ? null : _add,
            ),
          ),
        ),
        if (widget.names.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(top: Insets.xs),
            child: Wrap(
              spacing: Insets.xs,
              runSpacing: Insets.xs,
              children: <Widget>[
                for (final String n in widget.names)
                  InputChip(
                    label: Text(n),
                    onDeleted: () => widget.onChanged(<String>[
                      for (final String x in widget.names)
                        if (x != n) x,
                    ]),
                    deleteButtonTooltipMessage: l10n.insNameRemove(n),
                  ),
              ],
            ),
          ),
      ],
    );
  }
}

/// One cover figure (life or health) of a currency: the total, the parts
/// it adds up and the person's own target ("Target met" / "Below your
/// target by X"); with no target, no judgement is shown.
class CoverFigureView extends StatelessWidget {
  /// Creates the view.
  const CoverFigureView({
    required this.title,
    required this.figure,
    required this.formula,
    required this.onSetTarget,
    super.key,
  });

  /// "Life cover" or "Health cover".
  final String title;

  /// The figure.
  final InsuranceCoverFigure figure;

  /// How it is added up.
  final String formula;

  /// Opens the target sheet.
  final VoidCallback onSetTarget;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodySmall?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final Money? target = figure.target;
    final Money? shortfall = figure.shortfall;
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.sm,
      ),
      child: Container(
        padding: const EdgeInsets.all(Insets.md),
        decoration: BoxDecoration(
          color: theme.colorScheme.surfaceContainerHighest,
          borderRadius: BorderRadius.circular(16),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(title, style: theme.textTheme.titleSmall),
            const SizedBox(height: Insets.xs),
            MoneyText(figure.total, style: theme.textTheme.headlineSmall),
            const SizedBox(height: Insets.xs),
            switch (figure.targetState) {
              InsuranceCoverFigureTargetState.met => StatusLabel(
                text: l10n.insTargetMet,
                tone: StatusTone.positive,
              ),
              InsuranceCoverFigureTargetState.below when shortfall != null =>
                StatusLabel(
                  text: l10n.insTargetBelow(
                    formatMoneyText(
                      shortfall,
                      Localizations.localeOf(context).toString(),
                    ),
                  ),
                  tone: StatusTone.caution,
                  icon: Icons.info_outline,
                ),
              _ => Text(l10n.insNoTarget, style: muted),
            },
            if (target != null) ...<Widget>[
              const SizedBox(height: Insets.xs),
              Text(
                l10n.insYourTarget(
                  formatMoneyText(
                    target,
                    Localizations.localeOf(context).toString(),
                  ),
                ),
                style: muted,
              ),
            ],
            if (figure.parts.isNotEmpty) ...<Widget>[
              const SizedBox(height: Insets.sm),
              for (final InsuranceCoverPart p in figure.parts)
                DetailRow(
                  label: <String>[
                    p.label,
                    if (p.status == InsuranceCoverPartStatus.inGrace)
                      l10n.insStatusInGrace,
                  ].join(' · '),
                  child: MoneyText(p.cover),
                ),
            ],
            const SizedBox(height: Insets.xs),
            Text(formula, style: muted),
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextButton(
                onPressed: onSetTarget,
                child: Text(
                  target == null ? l10n.insSetTarget : l10n.insChangeTarget,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
