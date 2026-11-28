import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/labels/domain/label_display.dart';
import 'package:montra_mobile/features/quick_add/application/quick_add_providers.dart';
import 'package:montra_mobile/features/quick_add/data/quick_add_api.dart';
import 'package:montra_mobile/features/quick_add/domain/quick_add_display.dart';

/// The name a template saved from [t] starts with: its merchant, else its
/// category, else its description, else its type.
String saveAsTemplateName(AppLocalizations l10n, TransactionDto t) {
  final String? description = t.description?.trim();
  final CategoryRef? category = t.category;
  return quickAddClipName(
    t.merchant?.name ??
        (category == null ? null : categoryRefDisplay(l10n, category)) ??
        (description == null || description.isEmpty ? null : description) ??
        switch (t.typeValue) {
          TransactionDtoType.income => l10n.txTypeIncome,
          TransactionDtoType.transfer => l10n.txTypeTransfer,
          _ => l10n.txTypeExpense,
        },
  );
}

/// "Save as template" for one of the person's own transactions (an
/// expense, an income or either side of a transfer): asks for the name,
/// whether to keep the amount and whether to pin it. Returns the template,
/// or null when dismissed.
Future<QuickAddTemplate?> showSaveAsTemplateSheet(
  BuildContext context,
  TransactionDto transaction,
) => showModalBottomSheet<QuickAddTemplate>(
  context: context,
  isScrollControlled: true,
  useSafeArea: true,
  showDragHandle: true,
  builder: (BuildContext context) =>
      SaveAsTemplateSheet(transaction: transaction),
);

/// See [showSaveAsTemplateSheet].
class SaveAsTemplateSheet extends ConsumerStatefulWidget {
  /// Creates the sheet.
  const SaveAsTemplateSheet({required this.transaction, super.key});

  /// The transaction to save as a template.
  final TransactionDto transaction;

  @override
  ConsumerState<SaveAsTemplateSheet> createState() =>
      _SaveAsTemplateSheetState();
}

class _SaveAsTemplateSheetState extends ConsumerState<SaveAsTemplateSheet> {
  final IdempotentSubmission _submission = IdempotentSubmission();
  final TextEditingController _name = TextEditingController();
  bool _named = false;
  bool _keepAmount = true;
  bool _pin = false;
  String? _error;
  String? _nameError;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (!_named) {
      _named = true;
      _name.text = saveAsTemplateName(context.l10n, widget.transaction);
    }
  }

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final QuickAddApi api = ref.read(quickAddApiProvider);
    final QuickAddRevision revision = ref.read(
      quickAddRevisionProvider.notifier,
    );
    final String name = quickAddClipName(_name.text);
    setState(() {
      _error = null;
      _nameError = name.isEmpty ? l10n.qaddNameRequired : null;
    });
    if (name.isEmpty) {
      return;
    }
    final QuickAddFromTransactionInput input = QuickAddFromTransactionInput(
      transactionId: widget.transaction.id,
      name: name,
      includeAmount: _keepAmount,
      pin: _pin ? true : null,
    );
    try {
      final QuickAddTemplate saved = await api.createFromTransaction(
        input,
        key: _submission.keyFor(input.toJson()),
      );
      _submission.reset();
      revision.bump();
      if (!mounted) {
        return;
      }
      showSnack(
        context,
        saved.state == QuickAddTemplateState.ready
            ? (saved.pinned ? l10n.qaddSavedFavourite : l10n.qaddSavedTemplate)
            : l10n.qaddSavedNeedsFixing,
      );
      Navigator.of(context).pop(saved);
    } on Object catch (error) {
      if (error is ApiException &&
          error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (mounted) {
        final Map<String, String> fields = quickAddFieldErrors(l10n, error);
        setState(() {
          _nameError = fields['name'];
          _error = fields['name'] == null
              ? quickAddErrorText(l10n, error)
              : null;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String? error = _error;
    return Padding(
      padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.md),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Semantics(
              header: true,
              child: Text(
                l10n.qaddSaveAsTemplate,
                style: theme.textTheme.titleLarge,
              ),
            ),
            const SizedBox(height: Insets.xs),
            Text(l10n.qaddSaveAsTemplateBody),
            const SizedBox(height: Insets.md),
            if (error != null) ...<Widget>[
              Semantics(
                liveRegion: true,
                child: Text(
                  error,
                  key: const Key('quickAdd.save.error'),
                  style: TextStyle(color: theme.colorScheme.error),
                ),
              ),
              const SizedBox(height: Insets.sm),
            ],
            TextField(
              key: const Key('quickAdd.save.name'),
              controller: _name,
              maxLength: quickAddNameMax,
              decoration: InputDecoration(
                labelText: l10n.qaddNameLabel,
                helperText: l10n.qaddNameHelp,
                helperMaxLines: 3,
                errorText: _nameError,
                errorMaxLines: 3,
              ),
            ),
            SwitchListTile(
              key: const Key('quickAdd.save.keepAmount'),
              contentPadding: EdgeInsets.zero,
              title: Text(l10n.qaddKeepAmount),
              subtitle: Text(l10n.qaddKeepAmountHelp),
              value: _keepAmount,
              onChanged: (bool v) => setState(() => _keepAmount = v),
            ),
            SwitchListTile(
              key: const Key('quickAdd.save.pin'),
              contentPadding: EdgeInsets.zero,
              title: Text(l10n.qaddPinSwitch),
              subtitle: Text(l10n.qaddPinSwitchHelp),
              value: _pin,
              onChanged: (bool v) => setState(() => _pin = v),
            ),
            const SizedBox(height: Insets.md),
            SubmitButton(
              key: const Key('quickAdd.save.submit'),
              label: l10n.actionSave,
              onPressed: _save,
            ),
          ],
        ),
      ),
    );
  }
}
