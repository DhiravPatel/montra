import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/files/file_uploader.dart';
import 'package:montra_mobile/core/files/file_widgets.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/lend_borrow/application/lend_borrow_providers.dart';
import 'package:montra_mobile/features/lend_borrow/data/lend_borrow_api.dart';
import 'package:montra_mobile/features/lend_borrow/domain/lend_borrow_display.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/lend_borrow_widgets.dart';
import 'package:montra_mobile/features/people/presentation/people_pickers.dart';
import 'package:montra_mobile/features/things_i_own/presentation/owned_item_picker.dart';

/// Records a thing lent or borrowed (with an `Idempotency-Key`), or edits
/// one when [itemId] is given (only what changed, with the `version`).
///
/// With a friend on Montra it is shared and the friend confirms it (that
/// they have it, or, for a thing the user borrowed, that they lent it);
/// once confirmed, its details change only when the other person accepts
/// a proposal. With a typed name, or "keep private", only the user sees it.
/// A photo is optional and is scaled down and stripped of location and
/// other metadata before it is uploaded.
class ItemFormScreen extends ConsumerWidget {
  /// Creates the form.
  const ItemFormScreen({this.itemId, this.direction, super.key});

  /// Item loan to edit, or null to record one.
  final String? itemId;

  /// `lent` or `borrowed` (create only).
  final String? direction;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final String? id = itemId;
    if (id == null) {
      return _ItemForm(direction: direction);
    }
    final AppLocalizations l10n = context.l10n;
    return ref
        .watch(itemLoanDetailProvider(id))
        .when(
          skipLoadingOnReload: true,
          data: (ItemLoanDto item) => item.actions.edit
              ? _ItemForm(original: item)
              : Scaffold(
                  appBar: AppBar(title: Text(l10n.lbItemEditTitle)),
                  body: MessageStateView(
                    icon: Icons.lock_outline,
                    title: l10n.lbEditNotAllowedTitle,
                    body: l10n.lbEditNotAllowedBody,
                  ),
                ),
          loading: () => Scaffold(
            appBar: AppBar(title: Text(l10n.lbItemEditTitle)),
            body: const LoadingStateView(),
          ),
          error: (Object error, StackTrace _) => Scaffold(
            appBar: AppBar(title: Text(l10n.lbItemEditTitle)),
            body: ErrorStateView(
              error: error,
              onRetry: () => ref.invalidate(itemLoanDetailProvider(id)),
            ),
          ),
        );
  }
}

class _ItemForm extends ConsumerStatefulWidget {
  const _ItemForm({this.original, this.direction});

  final ItemLoanDto? original;
  final String? direction;

  @override
  ConsumerState<_ItemForm> createState() => _ItemFormState();
}

class _ItemFormState extends ConsumerState<_ItemForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _item = TextEditingController();
  final TextEditingController _name = TextEditingController();
  final TextEditingController _conditionNote = TextEditingController();
  final TextEditingController _note = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();

  bool _lent = true;
  bool _friend = true;
  PersonChoice? _person;
  bool _keepPrivate = false;
  String _condition = 'good';
  String? _lentOn;
  String? _dueBackOn;
  String? _photoFileId;
  String? _ownedItemId;
  String? _ownedItemName;
  Uint8List? _photoBytes;
  bool _photoRemoved = false;
  bool _uploading = false;
  ServerFormErrors _errors = ServerFormErrors.none;
  bool _conflictReloaded = false;

  static const Map<String, String> _fields = <String, String>{
    'item_name': 'item',
    'counterpart_user_id': 'person',
    'counterpart_name': 'name',
    'condition': 'condition',
    'condition_note': 'conditionNote',
    'lent_on': 'lentOn',
    'due_back_on': 'dueBackOn',
    'note': 'note',
    'photo_file_id': 'photo',
    'owned_item_id': 'ownedItem',
  };

  bool get _editing => widget.original != null;

  @override
  void initState() {
    super.initState();
    final ItemLoanDto? original = widget.original;
    if (original != null) {
      _load(original);
    } else {
      _lent = widget.direction != 'borrowed';
    }
  }

  @override
  void didUpdateWidget(covariant _ItemForm oldWidget) {
    super.didUpdateWidget(oldWidget);
    final ItemLoanDto? next = widget.original;
    if (next != null && next.version != oldWidget.original?.version) {
      _load(next);
    }
  }

  void _load(ItemLoanDto x) {
    _lent = x.myRole == ItemLoanDtoMyRole.lender;
    _friend = x.person.onMontra;
    _name.text = x.person.onMontra ? '' : (x.person.name ?? '');
    _item.text = x.itemName;
    _condition = x.conditionLent.json;
    _conditionNote.text = x.conditionLentNote ?? '';
    _dueBackOn = x.dueBackOn;
    _photoFileId = x.photoFileId;
    _photoBytes = null;
    _photoRemoved = false;
  }

  @override
  void dispose() {
    _item.dispose();
    _name.dispose();
    _conditionNote.dispose();
    _note.dispose();
    super.dispose();
  }

  String? _trimmed(TextEditingController c) {
    final String v = c.text.trim();
    return v.isEmpty ? null : v;
  }

  Future<void> _pickPerson() async {
    final PersonChoice? picked = await showPersonPicker(context);
    if (picked != null && mounted) {
      setState(() => _person = picked);
    }
  }

  Future<void> _pickOwnedItem() async {
    final OwnedItem? picked = await showOwnedItemPicker(context);
    if (picked != null && mounted) {
      setState(() {
        _ownedItemId = picked.id;
        _ownedItemName = picked.name;
        if (_item.text.trim().isEmpty) {
          _item.text = picked.name;
        }
      });
    }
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
      // The uploader prepares photos first: scaled down, re-encoded and
      // stripped of location and other metadata.
      final FileDto file = await ref
          .read(fileUploaderProvider)
          .upload(picked, UploadPurpose.itemLoanPhoto);
      if (!mounted) {
        return;
      }
      setState(() {
        _photoFileId = file.id;
        _photoBytes = picked!.bytes;
        _photoRemoved = false;
      });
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
      _conflictReloaded = false;
    });
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final PersonChoice? person = _person;
    if (!_editing && _friend && person == null) {
      setState(
        () => _errors = ServerFormErrors(
          fields: <String, String>{'person': l10n.lbPersonRequired},
        ),
      );
      return;
    }
    final ItemLoanDto? original = widget.original;
    final LendBorrowApi api = ref.read(lendBorrowApiProvider);
    final LendBorrowRevision revision = ref.read(
      lendBorrowRevisionProvider.notifier,
    );
    try {
      final ItemLoanDto saved;
      if (original == null) {
        final ItemLoanInput input = ItemLoanInput(
          direction: _lent
              ? ItemLoanInputDirection.lent
              : ItemLoanInputDirection.borrowed,
          counterpartUserId: _friend ? person!.userId : null,
          counterpartName: _friend ? null : _name.text.trim(),
          keepPrivate: _friend && _keepPrivate ? true : null,
          itemName: _item.text.trim(),
          photoFileId: _photoFileId,
          condition: ItemLoanInputCondition.fromJson(_condition),
          conditionNote: _trimmed(_conditionNote),
          lentOn: _lentOn,
          dueBackOn: _dueBackOn,
          note: _trimmed(_note),
          ownedItemId: _lent ? _ownedItemId : null,
        );
        saved = await api.createItem(
          input,
          key: _submission.keyFor(input.toJson()),
        );
      } else {
        final ItemLoanPatch? patch = _patchOf(original);
        if (patch == null) {
          showSnack(context, l10n.lbNothingChanged);
          context.pop();
          return;
        }
        saved = await api.updateItem(original.id, patch);
      }
      _submission.reset();
      revision.bump();
      if (original == null && _lent && _ownedItemId != null) {
        // The owned item is now lent.
        ownedItemsChanged(ref);
      }
      if (!mounted) {
        return;
      }
      showSnack(context, original == null ? l10n.lbItemCreated : l10n.lbSaved);
      if (original == null) {
        context.pushReplacement(AppRoutes.lendBorrowItem(saved.id));
      } else {
        context.pop();
      }
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict && original != null) {
        ref.invalidate(itemLoanDetailProvider(original.id));
        setState(() => _conflictReloaded = true);
        return;
      }
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      setState(
        () => _errors = lendBorrowFormErrors(l10n, error, fieldMap: _fields),
      );
    }
  }

  ItemLoanPatch? _patchOf(ItemLoanDto o) {
    final String item = _item.text.trim();
    final String conditionNote = _conditionNote.text.trim();
    final String typed = _name.text.trim();
    final bool itemChanged = item != o.itemName;
    final bool noteChanged = conditionNote != (o.conditionLentNote ?? '');
    final bool nameChanged =
        !o.person.onMontra && typed.isNotEmpty && typed != o.person.name;
    final bool dueCleared = _dueBackOn == null && o.dueBackOn != null;
    final bool dueChanged = _dueBackOn != null && _dueBackOn != o.dueBackOn;
    final bool photoRemoved = _photoRemoved && o.photoFileId != null;
    final bool photoChanged =
        _photoFileId != null && _photoFileId != o.photoFileId;
    if (!(itemChanged ||
        noteChanged ||
        nameChanged ||
        dueCleared ||
        dueChanged ||
        photoRemoved ||
        photoChanged)) {
      return null;
    }
    return ItemLoanPatch(
      version: o.version,
      itemName: itemChanged ? item : null,
      conditionNote: noteChanged ? conditionNote : null,
      counterpartName: nameChanged ? typed : null,
      dueBackOn: dueChanged ? _dueBackOn : null,
      clearDueBackOn: dueCleared ? true : null,
      photoFileId: photoChanged ? _photoFileId : null,
      removePhoto: photoRemoved && !photoChanged ? true : null,
    );
  }

  Widget _photo(AppLocalizations l10n) {
    final Uint8List? local = _photoBytes;
    final String? fileId = _photoFileId;
    final bool has = local != null || (fileId != null && !_photoRemoved);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        FormSectionHeader(l10n.lbPhotoSection),
        Text(l10n.lbPhotoHelp, style: Theme.of(context).textTheme.bodySmall),
        const SizedBox(height: Insets.sm),
        if (local != null)
          Semantics(
            image: true,
            label: l10n.lbPhotoLabel,
            child: Image.memory(local, height: 160, fit: BoxFit.contain),
          )
        else if (fileId != null && !_photoRemoved)
          ItemLoanPhoto(fileId: fileId, height: 160),
        if (_uploading)
          Padding(
            padding: const EdgeInsets.all(Insets.sm),
            child: Semantics(
              label: l10n.lbPhotoUploading,
              child: const LinearProgressIndicator(),
            ),
          ),
        Wrap(
          spacing: Insets.sm,
          children: <Widget>[
            TextButton.icon(
              onPressed: _uploading ? null : _addPhoto,
              icon: const Icon(Icons.add_a_photo_outlined),
              label: Text(has ? l10n.lbPhotoReplace : l10n.lbPhotoAdd),
            ),
            if (has)
              TextButton.icon(
                onPressed: _uploading
                    ? null
                    : () => setState(() {
                        _photoBytes = null;
                        _photoFileId = widget.original?.photoFileId;
                        _photoRemoved = true;
                      }),
                icon: const Icon(Icons.delete_outline),
                label: Text(l10n.lbPhotoRemove),
              ),
          ],
        ),
      ],
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? general = _errors.general;
    final ItemLoanDto? original = widget.original;
    return Scaffold(
      appBar: AppBar(
        title: Text(
          _editing
              ? l10n.lbItemEditTitle
              : _lent
              ? l10n.lbNewLentThing
              : l10n.lbNewBorrowedThing,
        ),
      ),
      body: Form(
        key: _form,
        child: ScrollableContent(
          children: <Widget>[
            if (_conflictReloaded) ...<Widget>[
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
            if (!_editing) ...<Widget>[
              TwoWayChoice(
                label: l10n.lbDirectionLabel,
                first: l10n.lbItemDirectionLent,
                second: l10n.lbItemDirectionBorrowed,
                firstSelected: _lent,
                onChanged: (bool v) => setState(() => _lent = v),
              ),
              const SizedBox(height: Insets.md),
              TwoWayChoice(
                label: l10n.lbWhoLabel,
                first: l10n.lbWhoFriend,
                second: l10n.lbWhoSomeoneElse,
                firstSelected: _friend,
                onChanged: (bool v) => setState(() => _friend = v),
              ),
              const SizedBox(height: Insets.md),
              if (_friend) ...<Widget>[
                SelectorField(
                  label: l10n.lbFriendLabel,
                  value: _person?.displayName,
                  placeholder: l10n.lbFriendPlaceholder,
                  icon: Icons.person_outline,
                  errorText: _errors['person'],
                  onTap: _pickPerson,
                ),
                SwitchListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(l10n.lbKeepPrivateLabel),
                  subtitle: Text(
                    _keepPrivate
                        ? l10n.lbKeepPrivateHelp
                        : _lent
                        ? l10n.lbItemSharedHelp
                        : l10n.lbItemSharedHelpBorrowed,
                  ),
                  value: _keepPrivate,
                  onChanged: (bool v) => setState(() => _keepPrivate = v),
                ),
              ],
            ] else
              Padding(
                padding: const EdgeInsets.only(bottom: Insets.md),
                child: Text(
                  _lent
                      ? l10n.lbLentTo(personName(l10n, original!.person))
                      : l10n.lbBorrowedFrom(personName(l10n, original!.person)),
                  style: Theme.of(context).textTheme.titleMedium,
                ),
              ),
            if (!_friend) ...<Widget>[
              TextFormField(
                controller: _name,
                maxLength: 80,
                decoration: InputDecoration(
                  labelText: l10n.lbNameLabel,
                  helperText: l10n.lbNameHelp,
                  errorText: _errors['name'],
                  counterText: '',
                ),
                validator: (String? v) =>
                    (v ?? '').trim().isEmpty ? l10n.validationRequired : null,
              ),
              const SizedBox(height: Insets.md),
            ],
            if (!_editing && _lent) ...<Widget>[
              SelectorField(
                label: l10n.optionalLabel(l10n.lbFromThingsIOwn),
                value: _ownedItemName,
                placeholder: l10n.lbFromThingsIOwnPlaceholder,
                icon: Icons.inventory_2_outlined,
                helperText: l10n.lbFromThingsIOwnHelp,
                errorText: _errors['ownedItem'],
                onTap: _pickOwnedItem,
                onClear: _ownedItemId == null
                    ? null
                    : () => setState(() {
                        _ownedItemId = null;
                        _ownedItemName = null;
                      }),
              ),
              const SizedBox(height: Insets.md),
            ],
            TextFormField(
              controller: _item,
              maxLength: 120,
              decoration: InputDecoration(
                labelText: l10n.lbItemNameLabel,
                helperText: l10n.lbItemNameHelp,
                errorText: _errors['item'],
                counterText: '',
              ),
              validator: (String? v) =>
                  (v ?? '').trim().isEmpty ? l10n.validationRequired : null,
            ),
            const SizedBox(height: Insets.md),
            if (!_editing) ...<Widget>[
              Semantics(
                container: true,
                label: l10n.lbConditionLabel,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    ExcludeSemantics(
                      child: Text(
                        l10n.lbConditionLabel,
                        style: Theme.of(context).textTheme.labelLarge,
                      ),
                    ),
                    Wrap(
                      spacing: Insets.sm,
                      runSpacing: Insets.xs,
                      children: <Widget>[
                        for (final String c in const <String>[
                          'good',
                          'fair',
                          'worn',
                        ])
                          ChoiceChip(
                            label: Text(conditionLabel(l10n, c)),
                            selected: _condition == c,
                            onSelected: (_) => setState(() => _condition = c),
                          ),
                      ],
                    ),
                  ],
                ),
              ),
              const SizedBox(height: Insets.md),
            ] else
              Padding(
                padding: const EdgeInsets.only(bottom: Insets.md),
                child: Text(
                  '${l10n.lbConditionLabel}: '
                  '${conditionLabel(l10n, _condition)}',
                ),
              ),
            TextFormField(
              controller: _conditionNote,
              maxLength: 300,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.lbConditionNoteLabel),
                errorText: _errors['conditionNote'],
                counterText: '',
              ),
            ),
            const SizedBox(height: Insets.md),
            if (!_editing) ...<Widget>[
              DateSelectorField(
                label: _lent ? l10n.lbLentOnLabel : l10n.lbBorrowedOnLabel,
                value: _lentOn,
                emptyLabel: l10n.dateToday,
                errorText: _errors['lentOn'],
                onChanged: (String? d) => setState(() => _lentOn = d),
              ),
              const SizedBox(height: Insets.md),
            ],
            DateSelectorField(
              label: l10n.optionalLabel(l10n.lbDueBackLabel),
              value: _dueBackOn,
              emptyLabel: l10n.notSetLabel,
              clearable: true,
              errorText: _errors['dueBackOn'],
              lastDate: DateTime(DateTime.now().year + 10),
              onChanged: (String? d) => setState(() => _dueBackOn = d),
            ),
            if (!_editing) ...<Widget>[
              const SizedBox(height: Insets.md),
              TextFormField(
                controller: _note,
                minLines: 1,
                maxLines: 4,
                maxLength: 1000,
                decoration: InputDecoration(
                  labelText: l10n.optionalLabel(l10n.lbPrivateNoteLabel),
                  helperText: l10n.lbPrivateNoteHelp,
                  errorText: _errors['note'],
                  counterText: '',
                ),
              ),
            ],
            _photo(l10n),
            if (_errors['photo'] case final String e)
              Text(
                e,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
            const SizedBox(height: Insets.lg),
            SubmitButton(
              label: _editing ? l10n.actionSave : l10n.lbSaveRecord,
              onPressed: _uploading ? null : _submit,
            ),
          ],
        ),
      ),
    );
  }
}
