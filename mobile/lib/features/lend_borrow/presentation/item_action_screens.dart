import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/files/file_uploader.dart';
import 'package:montra_mobile/core/files/file_widgets.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/lend_borrow/application/lend_borrow_providers.dart';
import 'package:montra_mobile/features/lend_borrow/data/lend_borrow_api.dart';
import 'package:montra_mobile/features/lend_borrow/domain/lend_borrow_display.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/lend_borrow_widgets.dart';

/// Loads item loan [itemId] and builds [form] for it.
class _ItemLoader extends ConsumerWidget {
  const _ItemLoader({
    required this.itemId,
    required this.title,
    required this.allowed,
    required this.form,
  });

  final String itemId;
  final String title;
  final bool Function(ItemLoanDto item) allowed;
  final Widget Function(ItemLoanDto item) form;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<ItemLoanDto> item = ref.watch(
      itemLoanDetailProvider(itemId),
    );
    final ItemLoanDto? x = item.value;
    if (x != null) {
      if (!allowed(x)) {
        return Scaffold(
          appBar: AppBar(title: Text(title)),
          body: MessageStateView(
            icon: Icons.lock_outline,
            title: l10n.lbActionNotAllowedTitle,
            body: l10n.lbActionNotAllowedBody,
          ),
        );
      }
      return form(x);
    }
    return Scaffold(
      appBar: AppBar(title: Text(title)),
      body: item.hasError && !item.isLoading
          ? ErrorStateView(
              error: item.error!,
              onRetry: () => ref.invalidate(itemLoanDetailProvider(itemId)),
            )
          : const LoadingStateView(),
    );
  }
}

/// Condition chips (good, fair, worn).
class _ConditionChips extends StatelessWidget {
  const _ConditionChips({required this.value, required this.onChanged});

  final String value;
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Semantics(
      container: true,
      label: l10n.lbConditionReturnedLabel,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          ExcludeSemantics(
            child: Text(
              l10n.lbConditionReturnedLabel,
              style: Theme.of(context).textTheme.labelLarge,
            ),
          ),
          Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            children: <Widget>[
              for (final String c in const <String>['good', 'fair', 'worn'])
                ChoiceChip(
                  label: Text(conditionLabel(l10n, c)),
                  selected: value == c,
                  onSelected: (_) => onChanged(c),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

/// The lender marks the thing returned, with its condition; the borrower
/// is told.
class ReturnItemScreen extends StatelessWidget {
  /// Creates the screen for item loan [itemId].
  const ReturnItemScreen({required this.itemId, super.key});

  /// The item loan.
  final String itemId;

  @override
  Widget build(BuildContext context) => _ItemLoader(
    itemId: itemId,
    title: context.l10n.lbMarkReturned,
    allowed: (ItemLoanDto x) => x.actions.markReturned,
    form: (ItemLoanDto x) => _ReturnForm(item: x),
  );
}

class _ReturnForm extends ConsumerStatefulWidget {
  const _ReturnForm({required this.item});

  final ItemLoanDto item;

  @override
  ConsumerState<_ReturnForm> createState() => _ReturnFormState();
}

class _ReturnFormState extends ConsumerState<_ReturnForm> {
  late String _condition = widget.item.conditionLent.json;
  final TextEditingController _note = TextEditingController();
  String? _returnedOn;
  ServerFormErrors _errors = ServerFormErrors.none;

  @override
  void dispose() {
    _note.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _errors = ServerFormErrors.none);
    final String note = _note.text.trim();
    try {
      await ref
          .read(itemLoanDetailProvider(widget.item.id).notifier)
          .markReturned(
            ItemLoanReturnInputCondition.fromJson(_condition),
            note: note.isEmpty ? null : note,
            returnedOn: _returnedOn,
          );
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.lbReturnedDone);
      context.pop();
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        ref.invalidate(itemLoanDetailProvider(widget.item.id));
      }
      setState(
        () => _errors = lendBorrowFormErrors(
          l10n,
          error,
          fieldMap: const <String, String>{
            'condition_note': 'note',
            'returned_on': 'returnedOn',
          },
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? general = _errors.general;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.lbMarkReturned)),
      body: ScrollableContent(
        children: <Widget>[
          Text(
            widget.item.itemName,
            style: Theme.of(context).textTheme.titleMedium,
          ),
          Text(
            l10n.lbConditionWhenLent(
              conditionLabel(l10n, widget.item.conditionLent.json),
            ),
          ),
          const SizedBox(height: Insets.md),
          if (general != null) ...<Widget>[
            NoticeBanner(
              tone: NoticeTone.error,
              message: general,
              requestId: _errors.requestId,
            ),
            const SizedBox(height: Insets.md),
          ],
          _ConditionChips(
            value: _condition,
            onChanged: (String c) => setState(() => _condition = c),
          ),
          const SizedBox(height: Insets.md),
          TextField(
            controller: _note,
            maxLength: 300,
            decoration: InputDecoration(
              labelText: l10n.optionalLabel(l10n.lbConditionNoteLabel),
              errorText: _errors['note'],
              counterText: '',
            ),
          ),
          const SizedBox(height: Insets.md),
          DateSelectorField(
            label: l10n.lbReturnedOnLabel,
            value: _returnedOn,
            emptyLabel: l10n.dateToday,
            errorText: _errors['returnedOn'],
            onChanged: (String? d) => setState(() => _returnedOn = d),
          ),
          const SizedBox(height: Insets.lg),
          SubmitButton(label: l10n.lbMarkReturned, onPressed: _submit),
        ],
      ),
    );
  }
}

/// The lender records the thing as lost or damaged, with a note both
/// people see, and can ask for compensation (a money IOU the borrower
/// confirms).
class CloseItemScreen extends StatelessWidget {
  /// Creates the screen for item loan [itemId].
  const CloseItemScreen({required this.itemId, super.key});

  /// The item loan.
  final String itemId;

  @override
  Widget build(BuildContext context) => _ItemLoader(
    itemId: itemId,
    title: context.l10n.lbCloseItem,
    allowed: (ItemLoanDto x) => x.actions.close,
    form: (ItemLoanDto x) => _CloseForm(item: x),
  );
}

class _CloseForm extends ConsumerStatefulWidget {
  const _CloseForm({required this.item});

  final ItemLoanDto item;

  @override
  ConsumerState<_CloseForm> createState() => _CloseFormState();
}

class _CloseFormState extends ConsumerState<_CloseForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _note = TextEditingController();
  final TextEditingController _amount = TextEditingController();
  bool _lost = true;
  bool _compensation = false;
  String? _currency;
  ServerFormErrors _errors = ServerFormErrors.none;

  @override
  void initState() {
    super.initState();
    final AuthState auth = ref.read(authControllerProvider);
    _currency = auth is SignedIn ? auth.user.baseCurrency : null;
  }

  @override
  void dispose() {
    _note.dispose();
    _amount.dispose();
    super.dispose();
  }

  Future<void> _pickCurrency() async {
    final String? code = await showCurrencyPicker(context, selected: _currency);
    if (code != null && mounted) {
      setState(() => _currency = code);
    }
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _errors = ServerFormErrors.none);
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    String? amount;
    final String? currency = _compensation ? _currency : null;
    if (_compensation) {
      if (currency == null) {
        setState(
          () => _errors = ServerFormErrors(
            fields: <String, String>{
              'currency': l10n.validationCurrencyRequired,
            },
          ),
        );
        return;
      }
      amount = readAmount(context, ref, _amount.text, currency: currency).value;
      if (amount == null) {
        return;
      }
    }
    final String note = _note.text.trim();
    try {
      await ref
          .read(itemLoanDetailProvider(widget.item.id).notifier)
          .close(
            _lost
                ? ItemLoanCloseInputOutcome.lost
                : ItemLoanCloseInputOutcome.damaged,
            note: note.isEmpty ? null : note,
            compensationAmount: amount,
            compensationCurrency: currency,
          );
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.lbClosedDone);
      context.pop();
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        ref.invalidate(itemLoanDetailProvider(widget.item.id));
      }
      setState(
        () => _errors = lendBorrowFormErrors(
          l10n,
          error,
          fieldMap: const <String, String>{
            'note': 'note',
            'compensation_amount': 'amount',
            'compensation_currency': 'currency',
          },
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? general = _errors.general;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.lbCloseItem)),
      body: Form(
        key: _form,
        child: ScrollableContent(
          children: <Widget>[
            Text(
              widget.item.itemName,
              style: Theme.of(context).textTheme.titleMedium,
            ),
            const SizedBox(height: Insets.md),
            if (general != null) ...<Widget>[
              NoticeBanner(
                tone: NoticeTone.error,
                message: general,
                requestId: _errors.requestId,
              ),
              const SizedBox(height: Insets.md),
            ],
            Semantics(
              container: true,
              label: l10n.lbOutcomeLabel,
              child: Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                children: <Widget>[
                  ChoiceChip(
                    label: Text(l10n.lbOutcomeLost),
                    selected: _lost,
                    onSelected: (_) => setState(() => _lost = true),
                  ),
                  ChoiceChip(
                    label: Text(l10n.lbOutcomeDamaged),
                    selected: !_lost,
                    onSelected: (_) => setState(() => _lost = false),
                  ),
                ],
              ),
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _note,
              minLines: 1,
              maxLines: 4,
              maxLength: 500,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.lbSharedNoteLabel),
                helperText: l10n.lbCloseNoteHelp,
                errorText: _errors['note'],
                counterText: '',
              ),
            ),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(l10n.lbCompensationAsk),
              subtitle: Text(l10n.lbCompensationHelp),
              value: _compensation,
              onChanged: (bool v) => setState(() => _compensation = v),
            ),
            if (_compensation) ...<Widget>[
              SelectorField(
                label: l10n.currencyFieldLabel,
                value: _currency,
                icon: Icons.currency_exchange,
                errorText: _errors['currency'],
                onTap: _pickCurrency,
              ),
              const SizedBox(height: Insets.md),
              AmountField(
                controller: _amount,
                label: l10n.lbCompensationAmountLabel,
                currency: _currency,
                errorText: _errors['amount'],
              ),
            ],
            const SizedBox(height: Insets.lg),
            SubmitButton(label: l10n.lbCloseItem, onPressed: _submit),
          ],
        ),
      ),
    );
  }
}

/// Proposes a change to a confirmed shared item loan: its name, photo,
/// condition note and due-back date change only when the other person
/// accepts. Only what changed is sent, with the item loan's `version`.
/// Private notes are not part of it (they stay free to edit).
class ItemProposalFormScreen extends StatelessWidget {
  /// Creates the form for item loan [itemId].
  const ItemProposalFormScreen({required this.itemId, super.key});

  /// The item loan.
  final String itemId;

  @override
  Widget build(BuildContext context) => _ItemLoader(
    itemId: itemId,
    title: context.l10n.lbProposeChange,
    allowed: (ItemLoanDto x) => x.actions.proposeChange,
    form: (ItemLoanDto x) => _ItemProposalForm(item: x),
  );
}

class _ItemProposalForm extends ConsumerStatefulWidget {
  const _ItemProposalForm({required this.item});

  final ItemLoanDto item;

  @override
  ConsumerState<_ItemProposalForm> createState() => _ItemProposalFormState();
}

class _ItemProposalFormState extends ConsumerState<_ItemProposalForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late final TextEditingController _name = TextEditingController(
    text: widget.item.itemName,
  );
  late final TextEditingController _note = TextEditingController(
    text: widget.item.conditionLentNote ?? '',
  );
  final TextEditingController _message = TextEditingController();
  late String? _dueBackOn = widget.item.dueBackOn;
  String? _newPhotoId;
  Uint8List? _newPhotoBytes;
  bool _removePhoto = false;
  bool _uploading = false;
  bool _stale = false;
  ServerFormErrors _errors = ServerFormErrors.none;

  static const Map<String, String> _fields = <String, String>{
    'item_name': 'name',
    'condition_note': 'note',
    'due_back_on': 'dueBackOn',
    'photo_file_id': 'photo',
    'message': 'message',
  };

  @override
  void dispose() {
    _name.dispose();
    _note.dispose();
    _message.dispose();
    super.dispose();
  }

  Future<void> _addPhoto() async {
    final AppLocalizations l10n = context.l10n;
    final FileOrigin? origin = await showFileOriginSheet(
      context,
      purpose: UploadPurpose.itemLoanPhoto,
      title: l10n.lbPhotoAdd,
    );
    if (origin == null || !mounted) {
      return;
    }
    final PickedFile? picked;
    try {
      picked = await ref
          .read(fileSourceProvider)
          .pick(origin, UploadPurpose.itemLoanPhoto);
    } on CameraUnavailable {
      if (mounted) {
        showSnack(context, l10n.fileCameraUnavailable);
      }
      return;
    } on Exception {
      if (mounted) {
        showSnack(context, l10n.errorGenericBody);
      }
      return;
    }
    if (picked == null || !mounted) {
      return;
    }
    setState(() => _uploading = true);
    try {
      // Scaled down, re-encoded and stripped of location first.
      final FileDto file = await ref
          .read(fileUploaderProvider)
          .upload(picked, UploadPurpose.itemLoanPhoto);
      if (mounted) {
        setState(() {
          _newPhotoId = file.id;
          _newPhotoBytes = picked!.bytes;
          _removePhoto = false;
        });
      }
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, lendBorrowError(l10n, error));
      }
    } finally {
      if (mounted) {
        setState(() => _uploading = false);
      }
    }
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _errors = ServerFormErrors.none;
      _stale = false;
    });
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final ItemLoanDto x = widget.item;
    final String name = _name.text.trim();
    final String note = _note.text.trim();
    final bool nameChanged = name != x.itemName;
    final bool noteChanged = note != (x.conditionLentNote ?? '');
    final bool dueCleared = _dueBackOn == null && x.dueBackOn != null;
    final bool dueChanged = _dueBackOn != null && _dueBackOn != x.dueBackOn;
    final bool photoRemoved = _removePhoto && x.photoFileId != null;
    final bool photoChanged = _newPhotoId != null;
    if (!(nameChanged ||
        noteChanged ||
        dueCleared ||
        dueChanged ||
        photoRemoved ||
        photoChanged)) {
      showSnack(context, l10n.lbNothingChanged);
      return;
    }
    final String message = _message.text.trim();
    final ItemLoanProposalInput input = ItemLoanProposalInput(
      version: x.version,
      itemName: nameChanged ? name : null,
      conditionNote: noteChanged ? note : null,
      dueBackOn: dueChanged ? _dueBackOn : null,
      clearDueBackOn: dueCleared ? true : null,
      photoFileId: photoChanged ? _newPhotoId : null,
      removePhoto: photoRemoved && !photoChanged ? true : null,
      message: message.isEmpty ? null : message,
    );
    try {
      final ItemLoanController controller = ref.read(
        itemLoanDetailProvider(x.id).notifier,
      );
      await controller.apply(
        () => ref.read(lendBorrowApiProvider).proposeItemChange(x.id, input),
      );
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.lbProposalSentDone);
      context.pop();
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        ref.invalidate(itemLoanDetailProvider(x.id));
        setState(() => _stale = true);
        return;
      }
      setState(
        () => _errors = lendBorrowFormErrors(l10n, error, fieldMap: _fields),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ItemLoanDto x = widget.item;
    final String? general = _errors.general;
    final Uint8List? local = _newPhotoBytes;
    final String? current = _removePhoto ? null : x.photoFileId;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.lbProposeChange)),
      body: Form(
        key: _form,
        child: ScrollableContent(
          children: <Widget>[
            Text(l10n.lbItemProposeHelp(personName(l10n, x.person))),
            const SizedBox(height: Insets.md),
            if (_stale) ...<Widget>[
              NoticeBanner(
                tone: NoticeTone.warning,
                message: l10n.versionConflictReloaded,
              ),
              const SizedBox(height: Insets.md),
            ],
            if (general != null) ...<Widget>[
              NoticeBanner(
                tone: NoticeTone.error,
                message: general,
                requestId: _errors.requestId,
              ),
              const SizedBox(height: Insets.md),
            ],
            TextFormField(
              controller: _name,
              maxLength: 120,
              decoration: InputDecoration(
                labelText: l10n.lbItemNameLabel,
                errorText: _errors['name'],
                counterText: '',
              ),
              validator: (String? v) =>
                  (v ?? '').trim().isEmpty ? l10n.validationRequired : null,
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _note,
              minLines: 1,
              maxLines: 4,
              maxLength: 500,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.lbConditionNoteLabel),
                helperText: l10n.lbCloseNoteHelp,
                errorText: _errors['note'],
                counterText: '',
              ),
            ),
            const SizedBox(height: Insets.md),
            DateSelectorField(
              label: l10n.optionalLabel(l10n.lbDueBackLabel),
              value: _dueBackOn,
              emptyLabel: l10n.notSetLabel,
              clearable: true,
              errorText: _errors['dueBackOn'],
              lastDate: DateTime(DateTime.now().year + 10),
              onChanged: (String? d) => setState(() => _dueBackOn = d),
            ),
            const SizedBox(height: Insets.md),
            FormSectionHeader(l10n.lbPhotoSection),
            Text(
              l10n.lbPhotoHelp,
              style: Theme.of(context).textTheme.bodySmall,
            ),
            const SizedBox(height: Insets.sm),
            if (local != null)
              Semantics(
                image: true,
                label: l10n.lbPhotoLabel,
                child: Image.memory(local, height: 160, fit: BoxFit.contain),
              )
            else if (current != null)
              ItemLoanPhoto(fileId: current, height: 160),
            if (_uploading)
              Padding(
                padding: const EdgeInsets.all(Insets.sm),
                child: Semantics(
                  label: l10n.lbPhotoUploading,
                  child: const LinearProgressIndicator(),
                ),
              ),
            if (_errors['photo'] case final String e)
              Text(
                e,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
            Wrap(
              spacing: Insets.sm,
              children: <Widget>[
                TextButton.icon(
                  onPressed: _uploading ? null : _addPhoto,
                  icon: const Icon(Icons.add_a_photo_outlined),
                  label: Text(
                    local != null || current != null
                        ? l10n.lbPhotoReplace
                        : l10n.lbPhotoAdd,
                  ),
                ),
                if (local != null || current != null)
                  TextButton.icon(
                    onPressed: _uploading
                        ? null
                        : () => setState(() {
                            _newPhotoId = null;
                            _newPhotoBytes = null;
                            _removePhoto = true;
                          }),
                    icon: const Icon(Icons.delete_outline),
                    label: Text(l10n.lbPhotoRemove),
                  ),
              ],
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _message,
              minLines: 1,
              maxLines: 4,
              maxLength: 500,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.lbProposalMessageLabel),
                helperText: l10n.lbProposalMessageHelp,
                errorText: _errors['message'],
                counterText: '',
              ),
            ),
            const SizedBox(height: Insets.lg),
            SubmitButton(
              label: l10n.lbProposeChange,
              onPressed: _uploading ? null : _submit,
            ),
          ],
        ),
      ),
    );
  }
}
