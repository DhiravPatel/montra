import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/formatting/amount_input.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/gift_register/application/gift_register_providers.dart';
import 'package:montra_mobile/features/gift_register/data/gift_register_api.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_form_screen.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_sheet.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_widgets.dart';

/// Envelope counting mode for one of our events: full screen and
/// keyboard-first. Type the family (autocomplete from the address book; a
/// new name creates a card on the fly), press the keyboard's next action,
/// type the amount and press Enter: the envelope is saved and the cursor is
/// back on the family for the next one. The envelope number is filled in
/// and counts up by itself (it can be changed). The running total and count
/// stay at the top. An item is entered with its estimated value and a
/// photo. An entry made by mistake is voided (kept, marked voided and left
/// out of the totals) and can be restored. Finish compares the entries with
/// the cash counted.
class GiftEnvelopeScreen extends ConsumerStatefulWidget {
  /// Creates the screen for event [eventId].
  const GiftEnvelopeScreen({required this.eventId, super.key});

  /// Our event.
  final String eventId;

  @override
  ConsumerState<GiftEnvelopeScreen> createState() => _GiftEnvelopeScreenState();
}

class _GiftEnvelopeScreenState extends ConsumerState<GiftEnvelopeScreen> {
  final TextEditingController _family = TextEditingController();
  final TextEditingController _amount = TextEditingController();
  final TextEditingController _envelope = TextEditingController();
  final TextEditingController _item = TextEditingController();
  final FocusNode _familyFocus = FocusNode(debugLabel: 'envelope-family');
  final FocusNode _amountFocus = FocusNode(debugLabel: 'envelope-amount');
  final FocusNode _itemFocus = FocusNode(debugLabel: 'envelope-item');

  GiftEnvelopeSession? _seed;
  List<Gift> _entries = <Gift>[];
  List<GiftEnvelopeTotals> _totals = <GiftEnvelopeTotals>[];
  int _count = 0;
  final List<GiftFamily> _created = <GiftFamily>[];
  String? _pickedFamilyId;
  String? _currency;
  bool _isItem = false;
  String? _photoId;
  Uint8List? _photo;
  String _key = Idempotency.generateKey();
  bool _saving = false;
  bool _dirty = false;
  String? _error;
  late final GiftRevision _revision;

  @override
  void initState() {
    super.initState();
    _revision = ref.read(giftRevisionProvider.notifier);
    // Focus the family with the keyboard open, ready for the first
    // envelope (autofocus alone does not open the on-screen keyboard).
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted && _familyFocus.context != null) {
        _familyFocus.requestFocus();
      }
    });
  }

  @override
  void dispose() {
    if (_dirty) {
      // Lists, pages and the Home widget read again once this screen is
      // closed (not after every envelope, to keep entry fast).
      final GiftRevision revision = _revision;
      unawaited(Future<void>.microtask(revision.bumpIfAlive));
    }
    _family.dispose();
    _amount.dispose();
    _envelope.dispose();
    _item.dispose();
    _familyFocus.dispose();
    _amountFocus.dispose();
    _itemFocus.dispose();
    super.dispose();
  }

  void _adopt(GiftEnvelopeSession s) {
    if (identical(s, _seed)) {
      return;
    }
    _seed = s;
    _entries = List<Gift>.of(s.entries);
    _totals = s.totals;
    _count = s.count;
    final String next = '${s.nextEnvelopeNumber}';
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) {
        _envelope.text = next;
      }
    });
  }

  /// Family cards matching what was typed (name starts with it first).
  List<GiftFamily> _matches(List<GiftFamily> all) {
    final String q = _family.text.trim().toLowerCase();
    if (q.isEmpty || _pickedFamilyId != null) {
      return const <GiftFamily>[];
    }
    final List<GiftFamily> pool = <GiftFamily>[..._created, ...all];
    final Set<String> seen = <String>{};
    final List<GiftFamily> starts = <GiftFamily>[];
    final List<GiftFamily> contains = <GiftFamily>[];
    for (final GiftFamily f in pool) {
      if (!seen.add(f.id)) {
        continue;
      }
      final String n = f.name.toLowerCase();
      if (n.startsWith(q)) {
        starts.add(f);
      } else if (n.contains(q)) {
        contains.add(f);
      }
    }
    return <GiftFamily>[...starts, ...contains].take(5).toList();
  }

  /// Moves the focus once the field that was submitted has finished its
  /// own keyboard handling (it restarts its input connection after
  /// `onSubmitted`), so the keyboard stays open on the next field.
  void _focusNext(FocusNode node) {
    WidgetsBinding.instance
      ..addPostFrameCallback((_) {
        if (mounted) {
          node.requestFocus();
        }
      })
      ..scheduleFrame();
  }

  void _pick(GiftFamily f) {
    setState(() {
      _family.text = f.name;
      _pickedFamilyId = f.id;
    });
    _focusNext(_isItem ? _itemFocus : _amountFocus);
  }

  /// Enter on the family field: take the one card that matches exactly or
  /// is the only suggestion, then move on.
  void _familyDone(List<GiftFamily> suggestions) {
    final String q = _family.text.trim().toLowerCase();
    if (_pickedFamilyId == null && q.isNotEmpty) {
      final GiftFamily? exact = suggestions
          .where((GiftFamily f) => f.name.toLowerCase() == q)
          .firstOrNull;
      final GiftFamily? only = suggestions.length == 1
          ? suggestions.first
          : null;
      final GiftFamily? f = exact ?? only;
      if (f != null) {
        _pick(f);
        return;
      }
    }
    _focusNext(_isItem ? _itemFocus : _amountFocus);
  }

  Future<void> _save(GiftRegister register) async {
    final AppLocalizations l10n = context.l10n;
    if (_saving) {
      return;
    }
    final String name = _family.text.trim();
    final String currency = _currency ?? register.defaultCurrency;
    if (name.isEmpty) {
      setState(() => _error = l10n.giftFamilyRequired);
      _familyFocus.requestFocus();
      return;
    }
    if (_isItem && _item.text.trim().isEmpty) {
      setState(() => _error = l10n.giftItemRequired);
      _itemFocus.requestFocus();
      return;
    }
    final AmountParseResult amount = readAmount(
      context,
      ref,
      _amount.text,
      currency: currency,
    );
    if (!amount.isValid) {
      setState(
        () => _error = amountErrorText(
          l10n,
          amount.error!,
          exponent: exponentFor(currency),
        ),
      );
      _amountFocus.requestFocus();
      return;
    }
    final int? envelope = int.tryParse(_envelope.text.trim());
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      final GiftEnvelopeEntryResult r = await ref
          .read(giftRegisterApiProvider)
          .addEnvelope(
            widget.eventId,
            GiftEnvelopeInput(
              familyId: _pickedFamilyId,
              familyName: _pickedFamilyId == null ? name : null,
              amount: amount.value!,
              currency: currency,
              envelopeNumber: envelope,
              kind: _isItem ? GiftEnvelopeInputKind.item : null,
              itemName: _isItem ? _item.text.trim() : null,
              photoFileId: _isItem ? _photoId : null,
            ),
            key: _key,
          );
      if (!mounted) {
        return;
      }
      setState(() {
        _dirty = true;
        _entries = <Gift>[r.gift, ..._entries];
        _totals = r.totals;
        _count = r.count;
        if (r.familyCreated) {
          _created.add(
            GiftFamily(
              addedBy: r.gift.addedBy,
              createdAt: r.gift.createdAt,
              giftCount: 1,
              id: r.gift.family.id,
              members: const <GiftFamilyMember>[],
              name: r.gift.family.name,
              registerId: r.gift.registerId,
              status: GiftFamilyStatus.active,
              updatedAt: r.gift.createdAt,
              version: 1,
            ),
          );
        }
        _key = Idempotency.generateKey();
        _family.clear();
        _amount.clear();
        _item.clear();
        _pickedFamilyId = null;
        _photoId = null;
        _photo = null;
        _envelope.text = '${r.nextEnvelopeNumber}';
        _saving = false;
      });
      _familyFocus.requestFocus();
    } on Object catch (error) {
      if (mounted) {
        setState(() {
          _saving = false;
          _error = giftError(l10n, error);
        });
      }
    }
  }

  /// Voids an entry made by mistake (kept, marked voided, out of the
  /// totals); the session is read again with the new totals.
  Future<void> _void(Gift g) async {
    if (await confirmVoidGift(context, ref, g)) {
      _dirty = true;
    }
  }

  /// Restores a voided entry so it counts again.
  Future<void> _restore(Gift g) async {
    if (await restoreVoidedGift(context, ref, g)) {
      _dirty = true;
    }
  }

  Future<void> _addPhoto() async {
    final (String, Uint8List)? p = await pickGiftPhoto(context, ref);
    if (p != null && mounted) {
      setState(() {
        _photoId = p.$1;
        _photo = p.$2;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<GiftEnvelopeSession> session = ref.watch(
      giftEnvelopeSessionProvider(widget.eventId),
    );
    final AsyncValue<GiftRegister> register = ref.watch(giftSettingsProvider);
    final GiftEnvelopeSession? s = session.value;
    if (s != null) {
      _adopt(s);
    }
    return Scaffold(
      appBar: AppBar(
        title: Text(s?.event.title ?? l10n.giftEnvelopesTitle),
        actions: <Widget>[
          TextButton(
            onPressed: s == null
                ? null
                : () => context.push(
                    AppRoutes.giftEnvelopesFinish(widget.eventId),
                  ),
            child: Text(l10n.giftFinish),
          ),
        ],
      ),
      body: GiftValueView<GiftEnvelopeSession>(
        value: session,
        onRetry: () =>
            ref.invalidate(giftEnvelopeSessionProvider(widget.eventId)),
        data: (GiftEnvelopeSession _) => GiftValueView<GiftRegister>(
          value: register,
          onRetry: () => ref.invalidate(giftSettingsProvider),
          data: (GiftRegister r) => _body(context, r),
        ),
      ),
    );
  }

  Widget _body(BuildContext context, GiftRegister register) {
    final AppLocalizations l10n = context.l10n;
    final String locale = giftLocale(context);
    final ThemeData theme = Theme.of(context);
    final String currency = _currency ?? register.defaultCurrency;
    final List<GiftFamily> all =
        ref.watch(giftAutocompleteFamiliesProvider).value ?? <GiftFamily>[];
    final List<GiftFamily> suggestions = _matches(all);
    final String totalsText = _totals.isEmpty
        ? formatMoneyText(
            Money(amount: '0', amountMinor: 0, currency: currency),
            locale,
          )
        : _totals
              .map(
                (GiftEnvelopeTotals t) => <String>[
                  formatMoneyText(t.cash, locale),
                  if (t.itemCount > 0)
                    l10n.giftItemsEstimated(
                      formatMoneyText(t.itemsEstimated, locale),
                    ),
                ].join(' + '),
              )
              .join(' · ');
    return Column(
      children: <Widget>[
        // The running total and count stay at the top.
        Material(
          color: theme.colorScheme.primaryContainer,
          child: Semantics(
            liveRegion: true,
            container: true,
            label: l10n.giftRunningTotal(totalsText, _count),
            child: ExcludeSemantics(
              child: Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Row(
                  children: <Widget>[
                    Expanded(
                      child: Text(
                        totalsText,
                        key: const Key('envelope-total'),
                        style: theme.textTheme.headlineSmall?.copyWith(
                          color: theme.colorScheme.onPrimaryContainer,
                        ),
                      ),
                    ),
                    Text(
                      l10n.giftEnvelopeCount(_count),
                      key: const Key('envelope-count'),
                      style: theme.textTheme.titleMedium?.copyWith(
                        color: theme.colorScheme.onPrimaryContainer,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
        Expanded(
          child: ListView(
            padding: const EdgeInsets.all(Insets.md),
            children: <Widget>[
              Row(
                children: <Widget>[
                  SizedBox(
                    width: 120,
                    child: TextField(
                      controller: _envelope,
                      keyboardType: TextInputType.number,
                      inputFormatters: <TextInputFormatter>[
                        FilteringTextInputFormatter.digitsOnly,
                      ],
                      textInputAction: TextInputAction.done,
                      onSubmitted: (_) => _save(register),
                      decoration: InputDecoration(
                        labelText: l10n.giftEnvelopeNumber,
                      ),
                    ),
                  ),
                  const SizedBox(width: Insets.md),
                  Expanded(
                    child: SwitchListTile(
                      contentPadding: EdgeInsets.zero,
                      title: Text(l10n.giftEnvelopeItem),
                      value: _isItem,
                      onChanged: (bool v) => setState(() => _isItem = v),
                    ),
                  ),
                ],
              ),
              TextField(
                key: const Key('envelope-family'),
                controller: _family,
                focusNode: _familyFocus,
                autofocus: true,
                textInputAction: TextInputAction.next,
                textCapitalization: TextCapitalization.words,
                style: theme.textTheme.titleLarge,
                decoration: InputDecoration(
                  labelText: l10n.giftFamily,
                  helperText:
                      _pickedFamilyId == null &&
                          _family.text.trim().isNotEmpty &&
                          suggestions.isEmpty
                      ? l10n.giftNewCard(_family.text.trim())
                      : null,
                ),
                onChanged: (_) => setState(() => _pickedFamilyId = null),
                // The screen moves the focus itself (keeping the keyboard
                // open): no default "next field" or unfocus.
                onEditingComplete: () {},
                onSubmitted: (_) => _familyDone(suggestions),
              ),
              for (final GiftFamily f in suggestions)
                ListTile(
                  dense: true,
                  minTileHeight: 48,
                  leading: const ExcludeSemantics(
                    child: Icon(Icons.family_restroom),
                  ),
                  title: Text(f.name),
                  subtitle: f.city == null ? null : Text(f.city!),
                  onTap: () => _pick(f),
                ),
              if (_isItem) ...<Widget>[
                TextField(
                  key: const Key('envelope-item'),
                  controller: _item,
                  focusNode: _itemFocus,
                  textInputAction: TextInputAction.next,
                  decoration: InputDecoration(labelText: l10n.giftItemName),
                  onEditingComplete: () {},
                  onSubmitted: (_) => _focusNext(_amountFocus),
                ),
                Row(
                  children: <Widget>[
                    if (_photo != null)
                      Padding(
                        padding: const EdgeInsets.only(right: Insets.sm),
                        child: Image.memory(
                          _photo!,
                          width: 48,
                          height: 48,
                          fit: BoxFit.cover,
                          semanticLabel: l10n.giftPhoto,
                        ),
                      ),
                    TextButton.icon(
                      onPressed: _addPhoto,
                      icon: const Icon(Icons.photo_camera_outlined),
                      label: Text(l10n.giftPhotoAdd),
                    ),
                  ],
                ),
              ],
              Row(
                crossAxisAlignment: CrossAxisAlignment.end,
                children: <Widget>[
                  Expanded(
                    child: TextField(
                      key: const Key('envelope-amount'),
                      controller: _amount,
                      focusNode: _amountFocus,
                      keyboardType: TextInputType.numberWithOptions(
                        decimal: exponentFor(currency) > 0,
                      ),
                      inputFormatters: <TextInputFormatter>[
                        AmountInput.formatter(),
                      ],
                      textInputAction: TextInputAction.done,
                      style: theme.textTheme.titleLarge,
                      decoration: InputDecoration(
                        labelText: _isItem
                            ? l10n.giftEstimatedValue
                            : l10n.giftAmount,
                        suffixText: currency,
                      ),
                      onEditingComplete: () {},
                      onSubmitted: (_) => _save(register),
                    ),
                  ),
                  const SizedBox(width: Insets.sm),
                  SizedBox(
                    height: 56,
                    child: FilledButton(
                      onPressed: _saving ? null : () => _save(register),
                      child: Text(l10n.giftEnvelopeSave),
                    ),
                  ),
                ],
              ),
              if (_error != null)
                Padding(
                  padding: const EdgeInsets.only(top: Insets.sm),
                  child: Text(
                    _error!,
                    style: TextStyle(color: theme.colorScheme.error),
                  ),
                ),
              Padding(
                padding: const EdgeInsets.only(top: Insets.sm),
                child: Text(
                  l10n.giftEnvelopeHint,
                  style: theme.textTheme.bodySmall,
                ),
              ),
              const SizedBox(height: Insets.md),
              Semantics(
                header: true,
                child: Text(
                  l10n.giftEntriesTitle,
                  style: theme.textTheme.titleMedium,
                ),
              ),
              if (_entries.isEmpty)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: Insets.md),
                  child: Text(
                    l10n.giftEntriesEmpty,
                    style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
              for (final Gift g in _entries)
                GiftTile(
                  gift: g,
                  onTap: () => showGiftSheet(context, g),
                  trailing: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: <Widget>[
                      Text(
                        giftAmountText(
                          l10n,
                          g.amount,
                          estimated: g.estimated,
                          locale: locale,
                        ),
                        style: g.voided
                            ? const TextStyle(
                                decoration: TextDecoration.lineThrough,
                              )
                            : null,
                      ),
                      if (g.voided)
                        IconButton(
                          tooltip: l10n.giftEntryRestore,
                          icon: const Icon(Icons.restore),
                          onPressed: () => _restore(g),
                        )
                      else
                        IconButton(
                          tooltip: l10n.giftEntryVoid,
                          icon: const Icon(Icons.block_outlined),
                          onPressed: () => _void(g),
                        ),
                    ],
                  ),
                ),
            ],
          ),
        ),
      ],
    );
  }
}
