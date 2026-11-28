import 'dart:async';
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
import 'package:montra_mobile/core/api/partial_patch.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/files/file_policy.dart';
import 'package:montra_mobile/core/files/file_source.dart';
import 'package:montra_mobile/core/files/file_uploader.dart';
import 'package:montra_mobile/core/files/file_widgets.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/share/shared_link.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selection_sheet.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/labels/application/labels_providers.dart';
import 'package:montra_mobile/features/labels/presentation/label_pickers.dart';
import 'package:montra_mobile/features/think_twice/application/think_twice_providers.dart';
import 'package:montra_mobile/features/think_twice/data/think_twice_api.dart';
import 'package:montra_mobile/features/think_twice/domain/think_twice_display.dart';
import 'package:montra_mobile/features/think_twice/presentation/think_twice_widgets.dart';

/// Add an item ([itemId] null) or edit one. [initialLink] is an https link
/// shared into Montra from another app; it is only filled in, never
/// opened or fetched.
class ThinkTwiceItemFormScreen extends ConsumerWidget {
  /// Creates the screen.
  const ThinkTwiceItemFormScreen({this.itemId, this.initialLink, super.key});

  /// The item to edit; null to add one.
  final String? itemId;

  /// A link to fill in (add only).
  final String? initialLink;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final String? id = itemId;
    if (id == null) {
      return _ItemForm(initialLink: initialLink);
    }
    final AppLocalizations l10n = context.l10n;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.ttEditTitle)),
      body: ThinkTwiceValueView<WishlistItemDetail>(
        value: ref.watch(thinkTwiceItemProvider(id)),
        onRetry: () => ref.invalidate(thinkTwiceItemProvider(id)),
        data: (WishlistItemDetail item) =>
            ThinkTwiceStatus.of(item.status.json).isOpen
            ? _ItemForm(original: item, embedded: true)
            : MessageStateView(
                icon: Icons.lock_clock_outlined,
                title: l10n.ttEditClosedTitle,
                body: l10n.ttEditClosedBody,
              ),
      ),
    );
  }
}

/// How the wait is chosen when adding.
enum _WaitMode { rule, custom }

class _ItemForm extends ConsumerStatefulWidget {
  const _ItemForm({this.original, this.initialLink, this.embedded = false});

  final WishlistItemDetail? original;
  final String? initialLink;
  final bool embedded;

  @override
  ConsumerState<_ItemForm> createState() => _ItemFormState();
}

class _ItemFormState extends ConsumerState<_ItemForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _name = TextEditingController();
  final TextEditingController _price = TextEditingController();
  final TextEditingController _link = TextEditingController();
  final TextEditingController _merchant = TextEditingController();
  final TextEditingController _reason = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();

  static const Map<String, String> _fields = <String, String>{
    'name': 'name',
    'price': 'price',
    'currency': 'currency',
    'link_url': 'link',
    'merchant_name': 'merchant',
    'category_id': 'category',
    'reason': 'reason',
    'photo_file_id': 'photo',
    'wait_hours': 'wait',
  };

  ServerFormErrors _errors = ServerFormErrors.none;
  String? _currency;
  String? _categoryId;
  String? _categoryName;
  String? _photoFileId;
  Uint8List? _photoBytes;
  bool _uploading = false;
  bool _sharedLink = false;
  bool _conflictReloaded = false;
  _WaitMode _waitMode = _WaitMode.rule;
  int? _customHours;
  WaitPreviewQuery? _previewQuery;
  Timer? _debounce;

  WishlistItemDetail? get _original => widget.original;
  bool get _editing => _original != null;

  @override
  void initState() {
    super.initState();
    final WishlistItemDetail? o = _original;
    if (o != null) {
      _name.text = o.name;
      _price.text = o.price.amount;
      _currency = o.price.currency;
      _link.text = o.linkUrl ?? '';
      _merchant.text = o.merchantName ?? '';
      _reason.text = o.reason ?? '';
      _categoryId = o.categoryId;
      _categoryName = o.categoryName;
      _photoFileId = o.photoFileId;
    } else {
      final AuthState auth = ref.read(authControllerProvider);
      _currency = auth is SignedIn ? auth.user.baseCurrency : null;
      final String? shared = widget.initialLink == null
          ? null
          : firstHttpsLink(widget.initialLink);
      if (shared != null) {
        _link.text = shared;
        _sharedLink = true;
      }
    }
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _name.dispose();
    _price.dispose();
    _link.dispose();
    _merchant.dispose();
    _reason.dispose();
    super.dispose();
  }

  String? _trimmed(TextEditingController c) {
    final String v = c.text.trim();
    return v.isEmpty ? null : v;
  }

  /// Re-asks for the wait preview shortly after the price, currency or
  /// category changes (adding only).
  void _schedulePreview() {
    if (_editing) {
      return;
    }
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 400), () {
      if (!mounted) {
        return;
      }
      final String? currency = _currency;
      final String? price = _price.text.trim().isEmpty || currency == null
          ? null
          : readAmount(context, ref, _price.text, currency: currency).value;
      setState(
        () => _previewQuery = price == null || currency == null
            ? null
            : (price: price, currency: currency, categoryId: _categoryId),
      );
    });
  }

  Future<void> _pickCurrency() async {
    final String? code = await showCurrencyPicker(context, selected: _currency);
    if (code != null && mounted) {
      setState(() => _currency = code);
      _schedulePreview();
    }
  }

  Future<void> _pickCategory() async {
    final Picked<CategoryDto>? picked = await showCategoryPicker(
      context,
      kind: CategoryKindFilter.spending,
      selectedId: _categoryId,
    );
    if (picked != null && mounted) {
      setState(() {
        _categoryId = picked.value?.id;
        _categoryName = picked.value?.name;
      });
      _schedulePreview();
    }
  }

  Future<void> _addPhoto() async {
    final AppLocalizations l10n = context.l10n;
    final FileOrigin? origin = await showFileOriginSheet(
      context,
      purpose: UploadPurpose.wishlistPhoto,
      title: l10n.ttPhotoAdd,
    );
    if (origin == null || !mounted) {
      return;
    }
    final PickedFile? picked;
    try {
      picked = await ref
          .read(fileSourceProvider)
          .pick(origin, UploadPurpose.wishlistPhoto);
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
          .upload(picked, UploadPurpose.wishlistPhoto);
      if (!mounted) {
        return;
      }
      setState(() {
        _photoFileId = file.id;
        _photoBytes = picked!.bytes;
      });
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, thinkTwiceError(l10n, error));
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
    final String? currency = _currency;
    if (currency == null) {
      setState(
        () => _errors = ServerFormErrors(
          fields: <String, String>{'currency': l10n.validationCurrencyRequired},
        ),
      );
      return;
    }
    final String? price = readAmount(
      context,
      ref,
      _price.text,
      currency: currency,
    ).value;
    if (price == null) {
      return;
    }
    final WishlistItemDetail? original = _original;
    if (original != null) {
      await _saveEdit(original, price);
      return;
    }
    final WishlistWaitPreview? preview = _previewQuery == null
        ? null
        : ref.read(waitPreviewProvider(_previewQuery!)).value;
    final int? rule = preview?.ruleHours;
    final bool noRate = preview != null && rule == null;
    int? waitHours;
    bool confirmShorter = false;
    if (_waitMode == _WaitMode.custom || noRate) {
      waitHours = _customHours;
      if (waitHours == null) {
        setState(
          () => _errors = ServerFormErrors(
            fields: <String, String>{'wait': l10n.ttWaitInvalid},
          ),
        );
        return;
      }
      if (rule != null && waitHours < rule) {
        if (!await confirmShorterWait(
              context,
              chosenHours: waitHours,
              ruleHours: rule,
            ) ||
            !mounted) {
          return;
        }
        confirmShorter = true;
      }
    }
    await _create(
      WishlistItemInput(
        name: _name.text.trim(),
        price: price,
        currency: currency,
        linkUrl: _trimmed(_link),
        merchantName: _trimmed(_merchant),
        categoryId: _categoryId,
        reason: _trimmed(_reason),
        photoFileId: _photoFileId,
        waitHours: waitHours,
        confirmShorterWait: confirmShorter ? true : null,
      ),
    );
  }

  Future<void> _create(WishlistItemInput input) async {
    final AppLocalizations l10n = context.l10n;
    final ThinkTwiceApi api = ref.read(thinkTwiceApiProvider);
    final ThinkTwiceRevision revision = ref.read(
      thinkTwiceRevisionProvider.notifier,
    );
    try {
      final WishlistItemDetail saved = await api.create(
        input,
        key: _submission.keyFor(input.toJson()),
      );
      _submission.reset();
      revision.bump();
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.ttAdded);
      context.pushReplacement(AppRoutes.thinkTwiceItem(saved.id));
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.idempotencyConflict ||
          error.kind == ApiErrorKind.server) {
        _submission.reset();
      }
      // The rules changed meanwhile: the chosen wait is now shorter.
      if (errorDetail(error, 'shorter_wait_needs_confirmation') != null &&
          input.waitHours != null) {
        final bool ok = await showConfirmDialog(
          context,
          title: l10n.ttShorterWaitTitle,
          body: l10n.ttErrShorterWait,
          confirmLabel: l10n.ttShorterWaitConfirm,
        );
        if (ok && mounted) {
          await _create(_withConfirm(input));
        }
        return;
      }
      if (errorDetail(error, 'wait_required_no_rate') != null) {
        setState(() {
          _waitMode = _WaitMode.custom;
          _errors = ServerFormErrors(
            fields: <String, String>{'wait': l10n.ttErrNoRate},
          );
        });
        return;
      }
      setState(
        () => _errors = ServerFormErrors.from(
          l10n,
          error,
          fieldMap: _fields,
          generalMessage: (ApiException e) => thinkTwiceError(l10n, e),
        ),
      );
    }
  }

  static WishlistItemInput _withConfirm(WishlistItemInput i) =>
      WishlistItemInput(
        name: i.name,
        price: i.price,
        currency: i.currency,
        linkUrl: i.linkUrl,
        merchantName: i.merchantName,
        categoryId: i.categoryId,
        reason: i.reason,
        photoFileId: i.photoFileId,
        waitHours: i.waitHours,
        confirmShorterWait: true,
      );

  Future<void> _saveEdit(WishlistItemDetail original, String price) async {
    final AppLocalizations l10n = context.l10n;
    Map<String, Object?> fields(
      String name,
      String price,
      String? link,
      String? merchant,
      String? category,
      String? reason,
      String? photo,
    ) => <String, Object?>{
      'name': name,
      'price': price,
      'link_url': ?link,
      'merchant_name': ?merchant,
      'category_id': ?category,
      'reason': ?reason,
      'photo_file_id': ?photo,
      'version': original.version,
    };
    final Map<String, Object?> body = partialPatch(
      before: fields(
        original.name,
        original.price.amount,
        original.linkUrl,
        original.merchantName,
        original.categoryId,
        original.reason,
        original.photoFileId,
      ),
      after: fields(
        _name.text.trim(),
        price,
        _trimmed(_link),
        _trimmed(_merchant),
        _categoryId,
        _trimmed(_reason),
        _photoFileId,
      ),
      clearable: const <String>{
        'link_url',
        'merchant_name',
        'category_id',
        'reason',
        'photo_file_id',
      },
    );
    if (!patchHasChanges(body)) {
      showSnack(context, l10n.ttNothingChanged);
      context.pop();
      return;
    }
    try {
      await ref
          .read(thinkTwiceItemProvider(original.id).notifier)
          .edit(WishlistItemPatch.fromJson(body));
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.ttSaved);
      context.pop();
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        ref.invalidate(thinkTwiceItemProvider(original.id));
        setState(() => _conflictReloaded = true);
        return;
      }
      setState(
        () => _errors = ServerFormErrors.from(
          l10n,
          error,
          fieldMap: _fields,
          generalMessage: (ApiException e) => thinkTwiceError(l10n, e),
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? general = _errors.general;
    final String? categoryName = _categoryId == null
        ? null
        : ref.watch(categoryIndexProvider)[_categoryId]?.name ?? _categoryName;
    final Widget form = Form(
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
            Text(l10n.ttIntro),
            const SizedBox(height: Insets.md),
          ],
          TextFormField(
            controller: _name,
            textInputAction: TextInputAction.next,
            maxLength: WishlistItemInput.nameMaxLength,
            decoration: InputDecoration(
              labelText: l10n.ttNameLabel,
              errorText: _errors['name'],
              counterText: '',
            ),
            validator: (String? v) =>
                (v ?? '').trim().isEmpty ? l10n.validationRequired : null,
          ),
          const SizedBox(height: Insets.md),
          SelectorField(
            label: l10n.currencyFieldLabel,
            value: _currency,
            icon: Icons.currency_exchange,
            helperText: _editing ? l10n.ttCurrencyFixed : null,
            errorText: _errors['currency'],
            enabled: !_editing,
            onTap: _editing ? null : _pickCurrency,
          ),
          const SizedBox(height: Insets.md),
          AmountField(
            controller: _price,
            label: l10n.ttPriceLabel,
            currency: _currency,
            errorText: _errors['price'],
            helperText: _editing ? l10n.ttPriceEditHelp : null,
            onChanged: (_) => _schedulePreview(),
          ),
          const SizedBox(height: Insets.md),
          SelectorField(
            label: l10n.optionalLabel(l10n.ttCategoryLabel),
            value: categoryName,
            placeholder: l10n.categoryNone,
            icon: Icons.category_outlined,
            helperText: _editing ? l10n.ttCategoryEditHelp : null,
            errorText: _errors['category'],
            onTap: _pickCategory,
            onClear: _categoryId == null
                ? null
                : () {
                    setState(() {
                      _categoryId = null;
                      _categoryName = null;
                    });
                    _schedulePreview();
                  },
          ),
          const SizedBox(height: Insets.md),
          if (_sharedLink) ...<Widget>[
            NoticeBanner(message: l10n.ttSharedLinkNotice),
            const SizedBox(height: Insets.sm),
          ],
          TextFormField(
            controller: _link,
            keyboardType: TextInputType.url,
            textInputAction: TextInputAction.next,
            maxLength: WishlistItemInput.linkUrlMaxLength,
            autocorrect: false,
            decoration: InputDecoration(
              labelText: l10n.optionalLabel(l10n.ttLinkLabel),
              helperText: l10n.ttLinkHelp,
              helperMaxLines: 3,
              errorText: _errors['link'],
              counterText: '',
            ),
            validator: (String? v) {
              final String t = (v ?? '').trim();
              return t.isEmpty || normalizeHttpsLink(t) != null
                  ? null
                  : l10n.ttLinkInvalid;
            },
          ),
          const SizedBox(height: Insets.md),
          TextFormField(
            controller: _merchant,
            textInputAction: TextInputAction.next,
            maxLength: WishlistItemInput.merchantNameMaxLength,
            decoration: InputDecoration(
              labelText: l10n.optionalLabel(l10n.ttMerchantLabel),
              helperText: l10n.ttMerchantHelp,
              errorText: _errors['merchant'],
              counterText: '',
            ),
          ),
          const SizedBox(height: Insets.md),
          TextFormField(
            controller: _reason,
            minLines: 2,
            maxLines: 5,
            maxLength: 1000,
            decoration: InputDecoration(
              labelText: l10n.optionalLabel(l10n.ttReasonLabel),
              errorText: _errors['reason'],
            ),
          ),
          FormSectionHeader(l10n.ttPhotoLabel),
          _PhotoField(
            fileId: _photoFileId,
            bytes: _photoBytes,
            uploading: _uploading,
            errorText: _errors['photo'],
            onAdd: _addPhoto,
            onRemove: () => setState(() {
              _photoFileId = null;
              _photoBytes = null;
            }),
          ),
          if (!_editing) ...<Widget>[
            FormSectionHeader(l10n.ttWaitSection),
            _WaitSection(
              query: _previewQuery,
              mode: _waitMode,
              customHours: _customHours,
              errorText: _errors['wait'],
              onMode: (_WaitMode m) => setState(() => _waitMode = m),
              onCustom: (int? h) => setState(() => _customHours = h),
            ),
          ],
          const SizedBox(height: Insets.lg),
          SubmitButton(
            label: _editing ? l10n.ttSave : l10n.ttAdd,
            onPressed: _uploading ? null : _submit,
          ),
        ],
      ),
    );
    if (widget.embedded) {
      return form;
    }
    return Scaffold(
      appBar: AppBar(title: Text(l10n.ttAddTitle)),
      body: form,
    );
  }
}

class _PhotoField extends StatelessWidget {
  const _PhotoField({
    required this.fileId,
    required this.bytes,
    required this.uploading,
    required this.onAdd,
    required this.onRemove,
    this.errorText,
  });

  final String? fileId;
  final Uint8List? bytes;
  final bool uploading;
  final String? errorText;
  final VoidCallback onAdd;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? id = fileId;
    final Uint8List? local = bytes;
    final String? error = errorText;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(l10n.ttPhotoHelp, style: Theme.of(context).textTheme.bodySmall),
        const SizedBox(height: Insets.sm),
        if (uploading)
          Semantics(
            liveRegion: true,
            label: l10n.ttPhotoUploading,
            child: const LinearProgressIndicator(),
          )
        else if (id != null) ...<Widget>[
          if (local != null)
            Semantics(
              image: true,
              label: l10n.ttPhotoLabel,
              child: ClipRRect(
                borderRadius: BorderRadius.circular(16),
                child: Image.memory(local, height: 160, fit: BoxFit.contain),
              ),
            )
          else
            WishlistPhoto(fileId: id, height: 160),
          TextButton.icon(
            onPressed: onRemove,
            icon: const Icon(Icons.delete_outline),
            label: Text(l10n.ttPhotoRemove),
          ),
        ] else
          OutlinedButton.icon(
            onPressed: onAdd,
            icon: const Icon(Icons.add_a_photo_outlined),
            label: Text(l10n.ttPhotoAdd),
          ),
        if (error != null)
          Padding(
            padding: const EdgeInsets.only(top: Insets.xs),
            child: Text(
              error,
              style: TextStyle(color: Theme.of(context).colorScheme.error),
            ),
          ),
      ],
    );
  }
}

/// The wait the rules give (with why), or a wait the person chooses.
class _WaitSection extends ConsumerWidget {
  const _WaitSection({
    required this.query,
    required this.mode,
    required this.customHours,
    required this.onMode,
    required this.onCustom,
    this.errorText,
  });

  final WaitPreviewQuery? query;
  final _WaitMode mode;
  final int? customHours;
  final String? errorText;
  final ValueChanged<_WaitMode> onMode;
  final ValueChanged<int?> onCustom;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final WaitPreviewQuery? q = query;
    final String? error = errorText;
    if (q == null) {
      return Text(l10n.ttWaitEnterPrice);
    }
    final AsyncValue<WishlistWaitPreview> preview = ref.watch(
      waitPreviewProvider(q),
    );
    final WishlistWaitPreview? p = preview.value;
    if (p == null) {
      if (preview.hasError && !preview.isLoading) {
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            NoticeBanner(
              tone: NoticeTone.warning,
              message: l10n.ttWaitPreviewFailed,
              action: TextButton(
                onPressed: () => ref.invalidate(waitPreviewProvider(q)),
                child: Text(l10n.actionRetry),
              ),
            ),
            const SizedBox(height: Insets.sm),
            WaitChooser(initialHours: customHours, onChanged: onCustom),
            if (error != null) _ErrorLine(error),
          ],
        );
      }
      return Semantics(
        liveRegion: true,
        label: l10n.ttWaitPreviewLoading,
        child: const LinearProgressIndicator(),
      );
    }
    final int? rule = p.ruleHours;
    final DateTime now = ref.watch(thinkTwiceClockProvider)();
    final int? custom = customHours;
    final bool choosing = rule == null || mode == _WaitMode.custom;
    final DateTime? decideAt = choosing
        ? (custom == null ? null : now.add(Duration(hours: custom)))
        : (p.decideAt == null ? null : DateTime.tryParse(p.decideAt!));
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        if (decideAt != null)
          Semantics(
            liveRegion: true,
            child: Text(
              l10n.ttDecideOn(decideAtText(decideAt, locale)),
              style: theme.textTheme.titleMedium,
            ),
          ),
        const SizedBox(height: Insets.xs),
        _WaitBasis(basis: p.basis, ruleHours: rule),
        const SizedBox(height: Insets.sm),
        if (rule != null)
          RadioGroup<_WaitMode>(
            groupValue: mode,
            onChanged: (_WaitMode? m) {
              if (m == null) {
                return;
              }
              onMode(m);
              if (m == _WaitMode.custom && custom == null) {
                onCustom(rule);
              }
            },
            child: Column(
              children: <Widget>[
                RadioListTile<_WaitMode>(
                  value: _WaitMode.rule,
                  contentPadding: EdgeInsets.zero,
                  title: Text(l10n.ttWaitUseRule(waitText(l10n, rule))),
                ),
                RadioListTile<_WaitMode>(
                  value: _WaitMode.custom,
                  contentPadding: EdgeInsets.zero,
                  title: Text(l10n.ttWaitCustom),
                  subtitle: Text(l10n.ttWaitCustomHelp),
                ),
              ],
            ),
          ),
        if (choosing)
          WaitChooser(initialHours: custom ?? rule, onChanged: onCustom),
        if (error != null) _ErrorLine(error),
      ],
    );
  }
}

/// Why the rules give this wait ("Why am I seeing this").
class _WaitBasis extends ConsumerWidget {
  const _WaitBasis({required this.basis, required this.ruleHours});

  final WishlistWaitBasis basis;
  final int? ruleHours;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final TextStyle? small = Theme.of(context).textTheme.bodyMedium;
    final Rate? rate = basis.rate;
    final Money? compared = basis.comparedPrice;
    final Money? tierMin = basis.tierMin;
    final int? tierHours = basis.tierWaitHours;
    final int? categoryHours = basis.categoryMinWaitHours;
    final int? rule = ruleHours;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        if (basis.noRate || rule == null)
          Text(l10n.ttWaitNoRate(basis.rulesCurrency), style: small)
        else ...<Widget>[
          Text(l10n.ttWaitRule(waitText(l10n, rule)), style: small),
          if (tierMin != null && tierHours != null)
            Text(
              l10n.ttWaitTier(
                formatMoney(context, ref, tierMin),
                waitText(l10n, tierHours),
              ),
              style: small,
            ),
          if (basis.categoryRaised && categoryHours != null)
            Text(
              l10n.ttWaitCategoryRaised(waitText(l10n, categoryHours)),
              style: small,
            ),
        ],
        if (rate != null && compared != null)
          Text(
            l10n.ttWaitRate(
              formatMoney(context, ref, compared),
              rate.baseValue,
              rate.rate,
              rate.quote,
              rateSourceLabel(l10n, rate.source),
              LocalDates.displayDay(rate.asOf.toLocal(), locale: locale),
            ),
            style: small,
          ),
      ],
    );
  }
}

class _ErrorLine extends StatelessWidget {
  const _ErrorLine(this.text);

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: Insets.xs),
    child: Text(
      text,
      style: TextStyle(color: Theme.of(context).colorScheme.error),
    ),
  );
}
