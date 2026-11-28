import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/files/file_uploader.dart';
import 'package:montra_mobile/core/files/file_widgets.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/accounts/presentation/account_picker.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/gift_register/application/gift_register_providers.dart';
import 'package:montra_mobile/features/gift_register/data/gift_register_api.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';
import 'package:montra_mobile/features/gift_register/presentation/family_picker.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_payment.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_sheet.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_widgets.dart';

/// Uploads a gift photo (purpose `gift_photo`): the uploader scales it and
/// strips location and other metadata first; the server refuses any image
/// that still records where it was taken. Returns the file and its bytes,
/// or null when cancelled or failed (a message is shown).
Future<(String, Uint8List)?> pickGiftPhoto(
  BuildContext context,
  WidgetRef ref,
) async {
  final AppLocalizations l10n = context.l10n;
  final FileOrigin? origin = await showFileOriginSheet(
    context,
    purpose: UploadPurpose.giftPhoto,
    title: l10n.giftPhotoAdd,
  );
  if (origin == null || !context.mounted) {
    return null;
  }
  final PickedFile? picked;
  try {
    picked = await ref
        .read(fileSourceProvider)
        .pick(origin, UploadPurpose.giftPhoto);
  } on CameraUnavailable {
    if (context.mounted) {
      showSnack(context, l10n.fileCameraUnavailable);
    }
    return null;
  } on Exception {
    if (context.mounted) {
      showSnack(context, l10n.errorGenericBody);
    }
    return null;
  }
  if (picked == null) {
    return null;
  }
  try {
    final FileDto file = await ref
        .read(fileUploaderProvider)
        .upload(picked, UploadPurpose.giftPhoto);
    return (file.id, picked.bytes);
  } on Object catch (error) {
    if (context.mounted) {
      showSnack(context, giftError(l10n, error));
    }
    return null;
  }
}

/// Record a gift given or received: family (picked or typed), optional
/// event (picked, or created on the spot), cash or an item (its value
/// labelled estimated), currency, date, photo, note and, optionally, a
/// transaction: one the user already recorded (linked) or a new one in an
/// account. With [giftId] it edits that gift instead (its version guards
/// against a stale edit: one changed elsewhere meanwhile is read again and
/// the user is told).
class GiftFormScreen extends ConsumerStatefulWidget {
  /// Creates the form.
  const GiftFormScreen({
    this.direction,
    this.eventId,
    this.familyId,
    this.giftId,
    super.key,
  });

  /// `given` or `received`.
  final String? direction;

  /// Event to start with.
  final String? eventId;

  /// Family to start with.
  final String? familyId;

  /// The gift to edit (null: a new one).
  final String? giftId;

  @override
  ConsumerState<GiftFormScreen> createState() => _GiftFormScreenState();
}

class _GiftFormScreenState extends ConsumerState<GiftFormScreen> {
  /// A stale edit was rejected and the gift read again.
  bool _reloaded = false;
  bool _restoring = false;

  Future<void> _restore(Gift g) async {
    setState(() => _restoring = true);
    await restoreVoidedGift(context, ref, g);
    if (mounted) {
      setState(() => _restoring = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final String? id = widget.giftId;
    if (id == null) {
      return _GiftForm(
        direction: widget.direction,
        eventId: widget.eventId,
        familyId: widget.familyId,
      );
    }
    final AppLocalizations l10n = context.l10n;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.giftEditTitle)),
      body: GiftValueView<Gift>(
        value: ref.watch(giftProvider(id)),
        onRetry: () => ref.invalidate(giftProvider(id)),
        data: (Gift g) => g.voided
            ? MessageStateView(
                icon: Icons.block_outlined,
                title: giftVoidedText(l10n, g),
                body: l10n.giftEditVoided,
                action: FilledButton.icon(
                  onPressed: _restoring ? null : () => _restore(g),
                  icon: const Icon(Icons.restore),
                  label: Text(l10n.giftRestore),
                ),
              )
            : _GiftForm(
                key: ValueKey<int>(g.version),
                existing: g,
                reloaded: _reloaded,
                onStale: () {
                  setState(() => _reloaded = true);
                  ref.invalidate(giftProvider(id));
                },
              ),
      ),
    );
  }
}

class _GiftForm extends ConsumerStatefulWidget {
  const _GiftForm({
    this.existing,
    this.direction,
    this.eventId,
    this.familyId,
    this.reloaded = false,
    this.onStale,
    super.key,
  });

  final Gift? existing;
  final String? direction;
  final String? eventId;
  final String? familyId;
  final bool reloaded;
  final VoidCallback? onStale;

  @override
  ConsumerState<_GiftForm> createState() => _GiftFormState();
}

class _GiftFormState extends ConsumerState<_GiftForm> {
  late final Gift? _e = widget.existing;
  late final String _direction =
      _e?.direction.json ??
      (widget.direction == 'received' ? 'received' : 'given');
  late String _directionChoice = _direction;
  late String _kind = _e?.kind.json ?? 'cash';
  late FamilyChoice? _family = _e == null
      ? null
      : FamilyChoice(id: _e.family.id, name: _e.family.name);
  late String? _eventId = _e?.event?.id ?? widget.eventId;
  late String? _eventTitle = _e?.event?.title;
  late String? _currency = _e?.amount.currency;
  late String? _date = _e?.giftDate;
  late String? _photoId = _e?.photoFileId;
  Uint8List? _photo;
  bool _uploading = false;
  late GiftPaymentMode _mode = _e?.linkedTransactionId != null
      ? GiftPaymentMode.link
      : GiftPaymentMode.none;
  AccountDto? _account;
  TransactionDto? _transaction;
  late final TextEditingController _amount = TextEditingController(
    text: _e?.amount.amount,
  );
  late final TextEditingController _item = TextEditingController(
    text: _e?.itemName,
  );
  late final TextEditingController _note = TextEditingController(
    text: _e?.note,
  );
  late final TextEditingController _envelope = TextEditingController(
    text: _e?.envelopeNumber?.toString(),
  );
  late final String _key = ref.read(giftActionsProvider).newKey();
  late final String _familyKey = ref.read(giftActionsProvider).newKey();
  bool _busy = false;
  String? _error;
  String? _paymentError;

  bool get _editing => _e != null;

  String get _dir => _editing ? _direction : _directionChoice;

  @override
  void initState() {
    super.initState();
    if (_editing) {
      return;
    }
    final String? fid = widget.familyId;
    if (fid != null) {
      ref.read(giftFamilyProvider(fid).future).then((GiftFamilyDetail f) {
        if (mounted && _family == null) {
          setState(() => _family = FamilyChoice(id: f.id, name: f.name));
        }
      }, onError: (Object _) {});
    }
    final String? eid = widget.eventId;
    if (eid != null) {
      ref.read(giftEventProvider(eid).future).then((GiftEventDetail e) {
        if (mounted) {
          setState(() {
            _eventTitle = e.title;
            if (_amount.text.isEmpty && e.planned != null) {
              _amount.text = e.planned!.amount;
              _currency = e.planned!.currency;
            }
          });
        }
      }, onError: (Object _) {});
    }
  }

  @override
  void dispose() {
    _amount.dispose();
    _item.dispose();
    _note.dispose();
    _envelope.dispose();
    super.dispose();
  }

  Future<void> _pickEvent() async {
    final _PickedEvent? e = await showModalBottomSheet<_PickedEvent>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (BuildContext context) =>
          _EventPicker(direction: _dir, family: _family),
    );
    if (e != null && mounted) {
      setState(() {
        _eventId = e.id;
        _eventTitle = e.title;
      });
    }
  }

  Future<void> _pickTransaction(String currency) async {
    final TransactionDto? t = await showGiftTransactionPicker(
      context,
      direction: _dir,
      currency: currency,
    );
    if (t != null && mounted) {
      setState(() {
        _transaction = t;
        _paymentError = null;
      });
    }
  }

  Future<void> _pickAccount(String currency) async {
    final AccountDto? a = await showAccountPicker(context, currency: currency);
    if (a != null && mounted) {
      setState(() {
        _account = a;
        _paymentError = null;
      });
    }
  }

  Future<void> _addPhoto() async {
    setState(() => _uploading = true);
    final (String, Uint8List)? p = await pickGiftPhoto(context, ref);
    if (!mounted) {
      return;
    }
    setState(() {
      _uploading = false;
      if (p != null) {
        _photoId = p.$1;
        _photo = p.$2;
      }
    });
  }

  /// The payment part of the input, or null with [_paymentError] set when
  /// the chosen transaction or account is missing.
  ({String? link, GiftPaymentInput? payment})? _paymentInput(
    AppLocalizations l10n,
  ) {
    switch (_mode) {
      case GiftPaymentMode.none:
        return (link: null, payment: null);
      case GiftPaymentMode.link:
        final String? id = _transaction?.id ?? _e?.linkedTransactionId;
        if (id == null) {
          setState(() => _paymentError = l10n.giftLinkRequired);
          return null;
        }
        return (link: id, payment: null);
      case GiftPaymentMode.record:
        final AccountDto? a = _account;
        if (a == null) {
          setState(() => _paymentError = l10n.giftAccountRequired);
          return null;
        }
        return (link: null, payment: GiftPaymentInput(accountId: a.id));
    }
  }

  Future<void> _save(String currency) async {
    final AppLocalizations l10n = context.l10n;
    final FamilyChoice? family = _family;
    if (family == null) {
      setState(() => _error = l10n.giftFamilyRequired);
      return;
    }
    if (_kind == 'item' && _item.text.trim().isEmpty) {
      setState(() => _error = l10n.giftItemRequired);
      return;
    }
    final String? amount = readAmount(
      context,
      ref,
      _amount.text,
      currency: currency,
    ).value;
    if (amount == null) {
      setState(() => _error = l10n.amountInvalid);
      return;
    }
    final ({String? link, GiftPaymentInput? payment})? pay = _paymentInput(
      l10n,
    );
    if (pay == null) {
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
      _paymentError = null;
    });
    try {
      final Gift? e = _e;
      if (e == null) {
        await ref
            .read(giftActionsProvider)
            .createGift(
              GiftInput(
                registerId: ref.read(giftRegisterSelectionProvider),
                direction: GiftInputDirection.fromJson(_directionChoice),
                kind: GiftInputKind.fromJson(_kind),
                familyId: family.id,
                familyName: family.id == null ? family.name : null,
                eventId: _eventId,
                amount: amount,
                currency: currency,
                itemName: _kind == 'item' ? _item.text.trim() : null,
                note: _note.text.trim().isEmpty ? null : _note.text.trim(),
                photoFileId: _photoId,
                giftDate: _date,
                linkTransactionId: pay.link,
                payment: pay.payment,
              ),
              _key,
            );
        if (mounted) {
          showSnack(context, l10n.giftSaved);
          context.pop();
        }
        return;
      }
      final GiftPatch? patch = await _patch(e, family, amount, currency, pay);
      if (patch != null) {
        await ref.read(giftActionsProvider).updateGift(e.id, patch);
      }
      if (mounted) {
        // Nothing to send when nothing changed.
        if (patch != null) {
          showSnack(context, l10n.giftUpdated);
        }
        context.pop();
      }
    } on Object catch (error) {
      if (!mounted) {
        return;
      }
      if (_editing && giftStale(error)) {
        widget.onStale?.call();
        setState(() => _busy = false);
        return;
      }
      setState(() {
        _busy = false;
        _error = giftError(l10n, error);
      });
    }
  }

  /// The changes to [e] (only what changed is sent), or null when nothing
  /// changed. A typed new family card is created first.
  Future<GiftPatch?> _patch(
    Gift e,
    FamilyChoice family,
    String amount,
    String currency,
    ({String? link, GiftPaymentInput? payment}) pay,
  ) async {
    String? familyId;
    if (family.id == null) {
      final GiftFamilyDetail created = await ref
          .read(giftActionsProvider)
          .createFamily(
            GiftFamilyInput(
              registerId: ref.read(giftRegisterSelectionProvider),
              name: family.name,
            ),
            _familyKey,
          );
      familyId = created.id;
    } else if (family.id != e.family.id) {
      familyId = family.id;
    }
    final String note = _note.text.trim();
    final String item = _item.text.trim();
    final bool clearEvent = _eventId == null && e.event != null;
    final String envelopeText = _envelope.text.trim();
    final int? envelope = int.tryParse(envelopeText);
    final bool amountChanged =
        amount != e.amount.amount || currency != e.amount.currency;
    final List<GiftPatchClearItem> clear = <GiftPatchClearItem>[
      if (clearEvent) GiftPatchClearItem.eventId,
      if (note.isEmpty && e.note != null) GiftPatchClearItem.note,
      if (_photoId == null && e.photoFileId != null)
        GiftPatchClearItem.photoFileId,
      if (!clearEvent &&
          _eventId != null &&
          envelopeText.isEmpty &&
          e.envelopeNumber != null)
        GiftPatchClearItem.envelopeNumber,
      if (pay.link == null && e.linkedTransactionId != null)
        GiftPatchClearItem.linkTransactionId,
    ];
    final GiftPatch patch = GiftPatch(
      version: e.version,
      kind: _kind != e.kind.json ? GiftPatchKind.fromJson(_kind) : null,
      familyId: familyId,
      eventId: _eventId != null && _eventId != e.event?.id ? _eventId : null,
      amount: amountChanged ? amount : null,
      currency: amountChanged ? currency : null,
      itemName: _kind == 'item' && item != (e.itemName ?? '') ? item : null,
      note: note.isNotEmpty && note != e.note ? note : null,
      photoFileId: _photoId != null && _photoId != e.photoFileId
          ? _photoId
          : null,
      giftDate: _date != null && _date != e.giftDate ? _date : null,
      envelopeNumber:
          !clearEvent &&
              _eventId != null &&
              envelope != null &&
              envelope != e.envelopeNumber
          ? envelope
          : null,
      linkTransactionId: pay.link != null && pay.link != e.linkedTransactionId
          ? pay.link
          : null,
      clear: clear.isEmpty ? null : clear,
    );
    final Map<String, Object?> body = patch.toJson()..remove('version');
    return body.isEmpty ? null : patch;
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String currency =
        _currency ??
        ref.watch(giftSettingsProvider).value?.defaultCurrency ??
        'INR';
    final bool given = _dir == 'given';
    final Widget form = ListView(
      padding: const EdgeInsets.all(Insets.md),
      children: <Widget>[
        if (widget.reloaded) ...<Widget>[
          NoticeBanner(
            tone: NoticeTone.warning,
            message: l10n.versionConflictReloaded,
          ),
          const SizedBox(height: Insets.md),
        ],
        if (_editing)
          Text(
            giftDirectionLabel(l10n, _direction),
            style: theme.textTheme.titleMedium,
          )
        else
          SegmentedButton<String>(
            segments: <ButtonSegment<String>>[
              ButtonSegment<String>(
                value: 'given',
                label: Text(l10n.giftDirectionGiven),
              ),
              ButtonSegment<String>(
                value: 'received',
                label: Text(l10n.giftDirectionReceived),
              ),
            ],
            selected: <String>{_directionChoice},
            onSelectionChanged: (Set<String> s) => setState(() {
              _directionChoice = s.first;
              // A link is to an expense (given) or an income (received).
              _transaction = null;
            }),
          ),
        const SizedBox(height: Insets.md),
        SelectorField(
          label: l10n.giftFamily,
          value: _family == null
              ? null
              : (_family!.id == null
                    ? l10n.giftNewCard(_family!.name)
                    : _family!.name),
          placeholder: l10n.giftPickFamily,
          icon: Icons.family_restroom,
          onTap: () async {
            final FamilyChoice? c = await showGiftFamilyPicker(context);
            if (c != null && mounted) {
              setState(() => _family = c);
            }
          },
        ),
        const SizedBox(height: Insets.md),
        SelectorField(
          key: const Key('gift-event'),
          label: l10n.giftEvent,
          value: _eventTitle,
          placeholder: l10n.giftEventNone,
          icon: Icons.event_outlined,
          onTap: _pickEvent,
          onClear: _eventId == null
              ? null
              : () => setState(() {
                  _eventId = null;
                  _eventTitle = null;
                }),
        ),
        const SizedBox(height: Insets.md),
        SegmentedButton<String>(
          segments: <ButtonSegment<String>>[
            ButtonSegment<String>(
              value: 'cash',
              label: Text(l10n.giftKindCash),
            ),
            ButtonSegment<String>(
              value: 'item',
              label: Text(l10n.giftKindItem),
            ),
          ],
          selected: <String>{_kind},
          onSelectionChanged: (Set<String> s) =>
              setState(() => _kind = s.first),
        ),
        if (_kind == 'item')
          TextField(
            controller: _item,
            maxLength: 120,
            decoration: InputDecoration(labelText: l10n.giftItemName),
          ),
        const SizedBox(height: Insets.sm),
        Row(
          children: <Widget>[
            Expanded(
              child: AmountField(
                controller: _amount,
                label: _kind == 'item'
                    ? l10n.giftEstimatedValue
                    : l10n.giftAmount,
                currency: currency,
                helperText: _kind == 'item' ? l10n.giftEstimatedHelp : null,
              ),
            ),
            TextButton(
              onPressed: () async {
                final String? c = await showCurrencyPicker(
                  context,
                  selected: currency,
                );
                if (c != null && mounted) {
                  setState(() {
                    _currency = c;
                    // Links and accounts are in the gift's currency.
                    _account = null;
                    _transaction = null;
                  });
                }
              },
              child: Text(currency, semanticsLabel: l10n.giftCurrency),
            ),
          ],
        ),
        const SizedBox(height: Insets.sm),
        DateSelectorField(
          label: l10n.giftDate,
          value: _date,
          emptyLabel: _eventId == null
              ? l10n.giftDateToday
              : l10n.giftDateEvent,
          clearable: !_editing,
          onChanged: (String? v) => setState(() => _date = v),
        ),
        if (_editing && _eventId != null) ...<Widget>[
          const SizedBox(height: Insets.sm),
          TextField(
            controller: _envelope,
            keyboardType: TextInputType.number,
            inputFormatters: <TextInputFormatter>[
              FilteringTextInputFormatter.digitsOnly,
            ],
            decoration: InputDecoration(
              labelText: l10n.optionalLabel(l10n.giftEnvelopeNumber),
            ),
          ),
        ],
        const SizedBox(height: Insets.sm),
        Wrap(
          crossAxisAlignment: WrapCrossAlignment.center,
          spacing: Insets.sm,
          runSpacing: Insets.sm,
          children: <Widget>[
            if (_photo != null)
              Image.memory(
                _photo!,
                width: 64,
                height: 64,
                fit: BoxFit.cover,
                semanticLabel: l10n.giftPhoto,
              )
            else if (_photoId != null)
              Text(l10n.giftPhotoAttached),
            OutlinedButton.icon(
              onPressed: _uploading ? null : _addPhoto,
              icon: const Icon(Icons.photo_camera_outlined),
              label: Text(
                _uploading
                    ? l10n.giftPhotoUploading
                    : (_photoId == null
                          ? l10n.giftPhotoAdd
                          : l10n.giftPhotoReplace),
              ),
            ),
            if (_photoId != null && !_uploading)
              TextButton(
                onPressed: () => setState(() {
                  _photoId = null;
                  _photo = null;
                }),
                child: Text(l10n.giftPhotoRemove),
              ),
          ],
        ),
        const SizedBox(height: Insets.sm),
        TextField(
          controller: _note,
          maxLength: 500,
          decoration: InputDecoration(
            labelText: l10n.giftNote,
            hintText: l10n.giftNoteHint,
          ),
        ),
        GiftPaymentFields(
          direction: _dir,
          currency: currency,
          mode: _mode,
          allowRecord: !_editing,
          transaction: _transaction,
          linkedId: _e?.linkedTransactionId,
          account: _account,
          errorText: _paymentError,
          onMode: (GiftPaymentMode m) => setState(() {
            _mode = m;
            _paymentError = null;
          }),
          onPickTransaction: () => _pickTransaction(currency),
          onPickAccount: () => _pickAccount(currency),
        ),
        const SizedBox(height: Insets.md),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.only(bottom: Insets.sm),
            child: Semantics(
              liveRegion: true,
              child: Text(
                _error!,
                style: TextStyle(color: theme.colorScheme.error),
              ),
            ),
          ),
        FilledButton(
          onPressed: _busy || _uploading ? null : () => _save(currency),
          child: Text(l10n.actionSave),
        ),
      ],
    );
    if (_editing) {
      return form;
    }
    return Scaffold(
      appBar: AppBar(
        title: Text(given ? l10n.giftAddGave : l10n.giftAddReceived),
      ),
      body: form,
    );
  }
}

/// An event chosen in the picker.
typedef _PickedEvent = ({String id, String title});

/// Picks an event of the selected register, or creates one on the spot
/// (title, type, date, ours or theirs and the host family) and picks it.
/// The new event is created once, whatever the retries (Idempotency-Key).
class _EventPicker extends ConsumerStatefulWidget {
  const _EventPicker({required this.direction, this.family});

  /// The gift's direction: a gift received starts as "our event", a gift
  /// given as "their event".
  final String direction;

  /// The gift's family, the host of their event to start with.
  final FamilyChoice? family;

  @override
  ConsumerState<_EventPicker> createState() => _EventPickerState();
}

class _EventPickerState extends ConsumerState<_EventPicker> {
  bool _creating = false;
  final TextEditingController _title = TextEditingController();
  String _type = 'wedding';
  String? _date;
  late String _side = widget.direction == 'received' ? 'ours' : 'theirs';
  late FamilyChoice? _host = widget.family;
  late final String _key = ref.read(giftActionsProvider).newKey();
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _title.dispose();
    super.dispose();
  }

  Future<void> _create() async {
    final AppLocalizations l10n = context.l10n;
    final String? date = _date;
    if (_title.text.trim().isEmpty || date == null) {
      setState(() => _error = l10n.giftEventRequired);
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final FamilyChoice? host = _side == 'theirs' ? _host : null;
      final GiftEventDetail e = await ref
          .read(giftActionsProvider)
          .createEvent(
            GiftEventInput(
              registerId: ref.read(giftRegisterSelectionProvider),
              title: _title.text.trim(),
              eventType: GiftEventInputEventType.fromJson(_type),
              eventDate: date,
              side: GiftEventInputSide.fromJson(_side),
              hostFamilyId: host?.id,
              hostFamilyName: host != null && host.id == null
                  ? host.name
                  : null,
            ),
            _key,
          );
      if (mounted) {
        Navigator.of(context).pop((id: e.id, title: e.title));
      }
    } on Object catch (error) {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = giftError(l10n, error);
        });
      }
    }
  }

  List<Widget> _form(AppLocalizations l10n, ThemeData theme) => <Widget>[
    Semantics(
      header: true,
      child: Text(l10n.giftEventNew, style: theme.textTheme.titleMedium),
    ),
    const SizedBox(height: Insets.sm),
    SegmentedButton<String>(
      segments: <ButtonSegment<String>>[
        ButtonSegment<String>(
          value: 'theirs',
          label: Text(l10n.giftSideTheirs),
        ),
        ButtonSegment<String>(value: 'ours', label: Text(l10n.giftSideOurs)),
      ],
      selected: <String>{_side},
      onSelectionChanged: (Set<String> s) => setState(() => _side = s.first),
    ),
    const SizedBox(height: Insets.sm),
    TextField(
      key: const Key('gift-new-event-title'),
      controller: _title,
      autofocus: true,
      maxLength: GiftEventInput.titleMaxLength,
      textInputAction: TextInputAction.next,
      decoration: InputDecoration(
        labelText: l10n.giftEventName,
        hintText: l10n.giftEventNameHint,
      ),
    ),
    DropdownButtonFormField<String>(
      initialValue: _type,
      decoration: InputDecoration(labelText: l10n.giftEventType),
      items: <DropdownMenuItem<String>>[
        for (final String t in giftEventTypes)
          DropdownMenuItem<String>(
            value: t,
            child: Text(giftEventTypeLabel(l10n, t)),
          ),
      ],
      onChanged: (String? v) => setState(() => _type = v ?? 'other'),
    ),
    const SizedBox(height: Insets.sm),
    DateSelectorField(
      label: l10n.giftEventDate,
      value: _date,
      firstDate: DateTime(1970),
      lastDate: DateTime(LocalDates.today().year + 5),
      onChanged: (String? v) => setState(() => _date = v),
    ),
    if (_side == 'theirs') ...<Widget>[
      const SizedBox(height: Insets.sm),
      SelectorField(
        label: l10n.giftHostFamily,
        value: _host?.id == null && _host != null
            ? l10n.giftNewCard(_host!.name)
            : _host?.name,
        placeholder: l10n.giftHostFamilyNone,
        icon: Icons.family_restroom,
        onTap: () async {
          final FamilyChoice? c = await showGiftFamilyPicker(context);
          if (c != null && mounted) {
            setState(() => _host = c);
          }
        },
        onClear: _host == null ? null : () => setState(() => _host = null),
      ),
    ],
    if (_error != null)
      Padding(
        padding: const EdgeInsets.only(top: Insets.sm),
        child: Semantics(
          liveRegion: true,
          child: Text(
            _error!,
            style: TextStyle(color: theme.colorScheme.error),
          ),
        ),
      ),
    const SizedBox(height: Insets.sm),
    Wrap(
      alignment: WrapAlignment.end,
      spacing: Insets.sm,
      runSpacing: Insets.sm,
      children: <Widget>[
        TextButton(
          onPressed: _busy
              ? null
              : () => setState(() {
                  _creating = false;
                  _error = null;
                }),
          child: Text(l10n.actionCancel),
        ),
        FilledButton(
          onPressed: _busy ? null : _create,
          child: Text(l10n.giftEventCreateAndChoose),
        ),
      ],
    ),
  ];

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = giftLocale(context);
    final AsyncValue<CursorPage<GiftEvent>> events = ref.watch(
      _pickerEventsProvider,
    );
    final List<GiftEvent> items = events.value?.items ?? <GiftEvent>[];
    return Padding(
      padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
      child: ListView(
        shrinkWrap: true,
        padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.md),
        children: <Widget>[
          Semantics(
            header: true,
            child: Text(l10n.giftPickEvent, style: theme.textTheme.titleLarge),
          ),
          const SizedBox(height: Insets.sm),
          if (_creating)
            ..._form(l10n, theme)
          else
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: OutlinedButton.icon(
                onPressed: () => setState(() => _creating = true),
                icon: const Icon(Icons.add),
                label: Text(l10n.giftEventNew),
              ),
            ),
          const SizedBox(height: Insets.sm),
          if (events.isLoading && items.isEmpty)
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Center(
                child: Semantics(
                  label: l10n.giftLoading,
                  child: const CircularProgressIndicator(),
                ),
              ),
            ),
          if (events.hasError && !events.isLoading) ...<Widget>[
            Text(giftError(l10n, events.error!)),
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextButton.icon(
                onPressed: () => ref.invalidate(_pickerEventsProvider),
                icon: const Icon(Icons.refresh),
                label: Text(l10n.actionRetry),
              ),
            ),
          ],
          if (events.hasValue && items.isEmpty && !_creating)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: Insets.sm),
              child: Text(
                l10n.giftPickEventEmpty,
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            ),
          for (final GiftEvent e in items)
            ListTile(
              contentPadding: EdgeInsets.zero,
              leading: ExcludeSemantics(
                child: Icon(giftEventTypeIcon(e.eventType.json)),
              ),
              title: Text(e.title),
              subtitle: Text(
                <String>[
                  LocalDates.display(e.eventDate, locale: locale),
                  giftSideLabel(l10n, e.side.json),
                ].join(' · '),
              ),
              onTap: () =>
                  Navigator.of(context).pop((id: e.id, title: e.title)),
            ),
        ],
      ),
    );
  }
}

final FutureProvider<CursorPage<GiftEvent>> _pickerEventsProvider =
    FutureProvider.autoDispose<CursorPage<GiftEvent>>((Ref ref) {
      ref.watch(giftRevisionProvider);
      return ref
          .read(giftRegisterApiProvider)
          .events(
            registerId: ref.watch(giftRegisterSelectionProvider),
            tab: 'all',
            limit: 100,
          );
    });
