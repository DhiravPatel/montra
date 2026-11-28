import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selection_sheet.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/accounts/application/accounts_providers.dart';
import 'package:montra_mobile/features/accounts/presentation/account_picker.dart';
import 'package:montra_mobile/features/labels/application/labels_providers.dart';
import 'package:montra_mobile/features/labels/domain/label_display.dart';
import 'package:montra_mobile/features/labels/presentation/label_pickers.dart';
import 'package:montra_mobile/features/payment_methods/application/payment_methods_providers.dart';
import 'package:montra_mobile/features/payment_methods/presentation/payment_method_picker.dart';
import 'package:montra_mobile/features/quick_add/application/quick_add_providers.dart';
import 'package:montra_mobile/features/quick_add/data/quick_add_api.dart';
import 'package:montra_mobile/features/quick_add/domain/quick_add_display.dart';
import 'package:montra_mobile/features/quick_add/presentation/quick_add_use.dart';

/// Adds a Quick Add template from scratch, or edits one.
///
/// A template holds only what a transaction could: type, account (both
/// accounts of a transfer), category, merchant, payment method, tags,
/// description, notes and an optional amount. Creating sends an
/// `Idempotency-Key`; editing sends the shown `version` and every field,
/// because an edit must leave every reference usable: that is how a
/// template that needs fixing is fixed. The parts that can no longer be
/// used start empty.
class QuickAddTemplateFormScreen extends ConsumerWidget {
  /// Creates the form; [templateId] switches to edit mode.
  const QuickAddTemplateFormScreen({this.templateId, super.key});

  /// The template to edit.
  final String? templateId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String? id = templateId;
    if (id == null) {
      return const _TemplateForm();
    }
    final AsyncValue<QuickAddTemplate> template = ref.watch(
      quickAddTemplateProvider(id),
    );
    return template.when(
      skipLoadingOnReload: true,
      data: (QuickAddTemplate t) => _TemplateForm(original: t),
      loading: () => Scaffold(
        appBar: AppBar(title: Text(l10n.qaddEditTitle)),
        body: LoadingStateView(label: l10n.qaddLoading),
      ),
      error: (Object error, StackTrace _) => Scaffold(
        appBar: AppBar(title: Text(l10n.qaddEditTitle)),
        body: error is ApiException && error.code == ErrorObjectCode.notFound
            ? MessageStateView(
                icon: Icons.search_off,
                title: l10n.qaddErrNotFound,
              )
            : ErrorStateView(
                error: error,
                onRetry: () => ref.invalidate(quickAddTemplateProvider(id)),
              ),
      ),
    );
  }
}

class _TemplateForm extends ConsumerStatefulWidget {
  const _TemplateForm({this.original});

  final QuickAddTemplate? original;

  @override
  ConsumerState<_TemplateForm> createState() => _TemplateFormState();
}

class _TemplateFormState extends ConsumerState<_TemplateForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final IdempotentSubmission _submission = IdempotentSubmission();
  final TextEditingController _name = TextEditingController();
  final TextEditingController _amount = TextEditingController();
  final TextEditingController _description = TextEditingController();
  final TextEditingController _notes = TextEditingController();

  QuickAddTemplateType _type = QuickAddTemplateType.expense;
  String? _accountId;
  String? _accountName;
  String? _currency;
  String? _toId;
  String? _toName;
  String? _categoryId;
  String? _categoryLabel;
  String? _categorySystemKey;
  MerchantChoice? _merchant;
  String? _paymentMethodId;
  String? _paymentMethodLabel;
  final List<TagRef> _tags = <TagRef>[];
  bool _pin = false;
  String? _error;
  Map<String, String> _fieldErrors = const <String, String>{};

  QuickAddTemplate? get _original => widget.original;
  bool get _editing => _original != null;
  bool get _transfer => _type == QuickAddTemplateType.transfer;

  @override
  void initState() {
    super.initState();
    _load(_original);
  }

  @override
  void didUpdateWidget(covariant _TemplateForm oldWidget) {
    super.didUpdateWidget(oldWidget);
    final QuickAddTemplate? next = widget.original;
    if (next != null && next.version != oldWidget.original?.version) {
      setState(() => _load(next));
    }
  }

  /// Starts from the valid parts of [t]: an archived account, and whatever
  /// the API no longer lists, are left for the person to choose again.
  void _load(QuickAddTemplate? t) {
    if (t == null) {
      return;
    }
    final bool accountGone = t.problems.any(
      (QuickAddProblem p) =>
          p.field == QuickAddProblemField.account &&
          p.code == QuickAddProblemCode.accountInactive,
    );
    final bool currencyChanged = t.problems.any(
      (QuickAddProblem p) => p.code == QuickAddProblemCode.currencyChanged,
    );
    final bool toGone = quickAddHasProblem(t, QuickAddProblemField.toAccount);
    _type = t.typeValue;
    _name.text = t.name;
    _accountId = accountGone ? null : t.account.id;
    _accountName = accountGone ? null : t.account.name;
    _currency = accountGone ? null : t.account.currency;
    _toId = toGone ? null : t.toAccount?.id;
    _toName = toGone ? null : t.toAccount?.name;
    _categoryId = t.category?.id;
    _categoryLabel = t.category?.name;
    _categorySystemKey = t.category?.systemKey;
    _merchant = t.merchant == null
        ? null
        : MerchantChoice(id: t.merchant!.id, name: t.merchant!.name);
    _paymentMethodId = t.paymentMethod?.id;
    _paymentMethodLabel = t.paymentMethod?.label;
    _tags
      ..clear()
      ..addAll(t.tags);
    _description.text = t.description ?? '';
    _notes.text = t.notes ?? '';
    // An amount kept in the account's old currency must be typed again.
    _amount.text = accountGone || currencyChanged
        ? ''
        : (t.amount?.amount ?? '');
  }

  @override
  void dispose() {
    _name.dispose();
    _amount.dispose();
    _description.dispose();
    _notes.dispose();
    super.dispose();
  }

  CategoryKindFilter get _kind => _type == QuickAddTemplateType.income
      ? CategoryKindFilter.income
      : CategoryKindFilter.spending;

  Future<void> _pickAccount({required bool destination}) async {
    final AppLocalizations l10n = context.l10n;
    final AccountDto? a = await showAccountPicker(
      context,
      selectedId: destination ? _toId : _accountId,
      exclude: <String>{?(destination ? _accountId : _toId)},
      title: !_transfer
          ? null
          : (destination ? l10n.transferToLabel : l10n.transferFromLabel),
    );
    if (a == null || !mounted) {
      return;
    }
    setState(() {
      if (destination) {
        _toId = a.id;
        _toName = a.name;
      } else {
        if (_currency != null && _currency != a.currency) {
          // The amount was typed in the other currency.
          _amount.clear();
        }
        _accountId = a.id;
        _accountName = a.name;
        _currency = a.currency;
      }
    });
  }

  Future<void> _pickCategory() async {
    final Picked<CategoryDto>? picked = await showCategoryPicker(
      context,
      kind: _kind,
      selectedId: _categoryId,
    );
    if (picked != null && mounted) {
      setState(() {
        _categoryId = picked.value?.id;
        _categoryLabel = picked.value?.name;
        _categorySystemKey = picked.value?.systemKey;
      });
    }
  }

  Future<void> _pickMerchant() async {
    final Picked<MerchantChoice>? picked = await showMerchantPicker(
      context,
      selectedId: _merchant?.id,
    );
    if (picked != null && mounted) {
      setState(() => _merchant = picked.value);
    }
  }

  Future<void> _pickPaymentMethod() async {
    final Picked<PaymentMethodDto>? picked = await showPaymentMethodPicker(
      context,
      selectedId: _paymentMethodId,
    );
    if (picked != null && mounted) {
      setState(() {
        _paymentMethodId = picked.value?.id;
        _paymentMethodLabel = picked.value?.label;
      });
    }
  }

  /// Existing tags only: a template points at tags, it does not make them.
  Future<void> _pickTags() async {
    final Set<String>? ids = await showTagMultiPicker(
      context,
      selectedIds: <String>{for (final TagRef t in _tags) t.id},
    );
    if (ids == null || !mounted) {
      return;
    }
    final List<TagDto> all = ref.read(tagsProvider).value ?? const <TagDto>[];
    setState(() {
      final List<TagRef> kept = <TagRef>[
        for (final TagRef t in _tags)
          if (ids.contains(t.id)) t,
      ];
      final Set<String> have = <String>{for (final TagRef t in kept) t.id};
      _tags
        ..clear()
        ..addAll(kept)
        ..addAll(<TagRef>[
          for (final TagDto t in all)
            if (ids.contains(t.id) && !have.contains(t.id))
              TagRef(id: t.id, name: t.name, color: t.color),
        ]);
      if (_tags.length > 20) {
        _tags.removeRange(20, _tags.length);
      }
    });
  }

  static String? _text(TextEditingController c) {
    final String v = c.text.trim();
    return v.isEmpty ? null : v;
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    final QuickAddApi api = ref.read(quickAddApiProvider);
    final QuickAddRevision revision = ref.read(
      quickAddRevisionProvider.notifier,
    );
    final bool valid = _form.currentState?.validate() ?? false;
    final String? accountId = _accountId;
    final String? toId = _toId;
    final Map<String, String> missing = <String, String>{
      if (_name.text.trim().isEmpty) 'name': l10n.qaddNameRequired,
      if (accountId == null) 'account_id': l10n.validationAccountRequired,
      if (_transfer && toId == null)
        'to_account_id': l10n.validationAccountRequired,
    };
    setState(() {
      _error = null;
      _fieldErrors = missing;
    });
    if (!valid || missing.isNotEmpty || accountId == null) {
      return;
    }
    final String? amount = _amount.text.trim().isEmpty
        ? null
        : readAmount(context, ref, _amount.text, currency: _currency).value;
    final String name = quickAddClipName(_name.text);
    final MerchantChoice? merchant = _transfer ? null : _merchant;
    final List<String> tagIds = <String>[
      if (!_transfer)
        for (final TagRef t in _tags) t.id,
    ];
    try {
      final QuickAddTemplate? original = _original;
      final QuickAddTemplate saved;
      if (original == null) {
        final QuickAddTemplateInput input = QuickAddTemplateInput(
          name: name,
          typeValue: QuickAddTemplateInputType.fromJson(_type.json),
          accountId: accountId,
          toAccountId: _transfer ? toId : null,
          categoryId: _transfer ? null : _categoryId,
          merchantId: merchant?.id,
          merchantName: merchant != null && merchant.id == null
              ? merchant.name
              : null,
          paymentMethodId: _transfer ? null : _paymentMethodId,
          tagIds: tagIds.isEmpty ? null : tagIds,
          description: _text(_description),
          notes: _text(_notes),
          amount: amount,
          pin: _pin ? true : null,
        );
        saved = await api.create(
          input,
          key: _submission.keyFor(input.toJson()),
        );
        _submission.reset();
      } else {
        saved = await api.update(
          original.id,
          QuickAddTemplatePatch(
            version: original.version,
            name: name,
            accountId: accountId,
            toAccountId: _transfer ? toId : null,
            categoryId: _transfer ? null : _categoryId,
            merchantId: merchant?.id,
            merchantName: merchant != null && merchant.id == null
                ? merchant.name
                : null,
            paymentMethodId: _transfer ? null : _paymentMethodId,
            tagIds: tagIds,
            description: _description.text.trim(),
            notes: _notes.text.trim(),
            amount: amount,
            clear: <QuickAddTemplatePatchClearItem>[
              if (!_transfer && _categoryId == null)
                QuickAddTemplatePatchClearItem.categoryId,
              if (!_transfer && merchant == null)
                QuickAddTemplatePatchClearItem.merchantId,
              if (!_transfer && _paymentMethodId == null)
                QuickAddTemplatePatchClearItem.paymentMethodId,
              if (amount == null) QuickAddTemplatePatchClearItem.amount,
            ],
          ),
        );
      }
      revision.bump();
      if (!mounted) {
        return;
      }
      showSnack(
        context,
        saved.state == QuickAddTemplateState.ready
            ? l10n.qaddSaved
            : l10n.qaddSavedNeedsFixing,
      );
      context.pop(saved);
    } on Object catch (error) {
      if (error is ApiException) {
        if (error.code == ErrorObjectCode.idempotencyConflict) {
          _submission.reset();
        }
        if (error.code == ErrorObjectCode.versionConflict) {
          // Load the latest version; the fields follow it.
          revision.bump();
        }
      }
      if (mounted) {
        setState(() {
          _fieldErrors = quickAddFieldErrors(l10n, error);
          _error = _fieldErrors.isEmpty ? quickAddErrorText(l10n, error) : null;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final QuickAddTemplate? o = _original;
    final Map<String, AccountDto> accounts = ref.watch(accountIndexProvider);
    final Map<String, PaymentMethodDto> methods = ref.watch(
      paymentMethodIndexProvider,
    );
    final String? currency = _currency ?? accounts[_accountId]?.currency;
    final String? toCurrency =
        accounts[_toId]?.currency ??
        (o?.toAccount?.id == _toId ? o?.toAccount?.currency : null);
    final bool crossCurrency =
        _transfer &&
        currency != null &&
        toCurrency != null &&
        currency != toCurrency;
    final String? categoryText = _categoryId == null
        ? null
        : categoryDisplayName(
            l10n,
            name: _categoryLabel ?? '',
            systemKey: _categorySystemKey,
          );
    final String? error = _error;
    return Scaffold(
      appBar: AppBar(
        title: Text(_editing ? l10n.qaddEditTitle : l10n.qaddNewTitle),
      ),
      body: Form(
        key: _form,
        child: ScrollableContent(
          children: <Widget>[
            if (o != null &&
                o.state != QuickAddTemplateState.ready) ...<Widget>[
              NoticeBanner(
                key: const Key('quickAdd.form.needsFixing'),
                tone: NoticeTone.warning,
                title: l10n.qaddNeedsFixing,
                message: l10n.qaddFixHelp,
              ),
              const SizedBox(height: Insets.sm),
              QuickAddProblemList(problems: o.problems),
              const SizedBox(height: Insets.sm),
            ],
            if (error != null) ...<Widget>[
              NoticeBanner(
                key: const Key('quickAdd.form.error'),
                tone: NoticeTone.error,
                message: error,
              ),
              const SizedBox(height: Insets.md),
            ],
            if (o == null)
              DropdownButtonFormField<QuickAddTemplateType>(
                key: const Key('quickAdd.form.type'),
                initialValue: _type,
                isExpanded: true,
                decoration: InputDecoration(labelText: l10n.qaddTypeLabel),
                items: <DropdownMenuItem<QuickAddTemplateType>>[
                  for (final QuickAddTemplateType t
                      in QuickAddTemplateType.values)
                    if (t != QuickAddTemplateType.unrecognized)
                      DropdownMenuItem<QuickAddTemplateType>(
                        value: t,
                        child: Text(quickAddTypeLabel(l10n, t)),
                      ),
                ],
                onChanged: (QuickAddTemplateType? t) => setState(() {
                  _type = t ?? _type;
                  // A category of the other kind no longer fits.
                  _categoryId = null;
                  _categoryLabel = null;
                  _categorySystemKey = null;
                }),
              )
            else
              Text(
                quickAddTypeLabel(l10n, o.typeValue),
                style: theme.textTheme.titleMedium,
              ),
            const SizedBox(height: Insets.md),
            TextFormField(
              key: const Key('quickAdd.form.name'),
              controller: _name,
              maxLength: quickAddNameMax,
              textInputAction: TextInputAction.next,
              decoration: InputDecoration(
                labelText: l10n.qaddNameLabel,
                helperText: l10n.qaddNameHelp,
                helperMaxLines: 3,
                errorText: _fieldErrors['name'],
                errorMaxLines: 3,
              ),
            ),
            const SizedBox(height: Insets.md),
            SelectorField(
              key: const Key('quickAdd.form.account'),
              label: _transfer
                  ? l10n.transferFromLabel
                  : l10n.accountFieldLabel,
              icon: Icons.account_balance_wallet_outlined,
              value: accounts[_accountId]?.name ?? _accountName,
              placeholder: l10n.accountFieldPlaceholder,
              errorText: _fieldErrors['account_id'],
              onTap: () => _pickAccount(destination: false),
            ),
            const SizedBox(height: Insets.md),
            if (_transfer) ...<Widget>[
              SelectorField(
                key: const Key('quickAdd.form.toAccount'),
                label: l10n.transferToLabel,
                icon: Icons.account_balance_wallet_outlined,
                value: accounts[_toId]?.name ?? _toName,
                placeholder: l10n.accountFieldPlaceholder,
                errorText: _fieldErrors['to_account_id'],
                onTap: () => _pickAccount(destination: true),
              ),
              const SizedBox(height: Insets.md),
            ],
            AmountField(
              key: const Key('quickAdd.form.amount'),
              controller: _amount,
              label: l10n.optionalLabel(
                _transfer ? l10n.transferAmountLabel : l10n.amountLabel,
              ),
              currency: currency,
              isRequired: false,
              errorText: _fieldErrors['amount'],
              helperText: currency == null
                  ? l10n.amountChooseAccountFirst
                  : (crossCurrency
                        ? l10n.qaddAmountHelpCrossCurrency
                        : l10n.qaddAmountHelp),
            ),
            const SizedBox(height: Insets.md),
            if (!_transfer) ...<Widget>[
              SelectorField(
                key: const Key('quickAdd.form.category'),
                label: l10n.categoryFieldLabel,
                icon: Icons.category_outlined,
                value: categoryText,
                placeholder: l10n.categoryNone,
                errorText: _fieldErrors['category_id'],
                onTap: _pickCategory,
                onClear: () => setState(() {
                  _categoryId = null;
                  _categoryLabel = null;
                  _categorySystemKey = null;
                }),
              ),
              const SizedBox(height: Insets.md),
              SelectorField(
                key: const Key('quickAdd.form.merchant'),
                label: l10n.merchantFieldLabel,
                icon: Icons.storefront_outlined,
                value: _merchant?.name,
                placeholder: l10n.merchantNone,
                errorText:
                    _fieldErrors['merchant_id'] ??
                    _fieldErrors['merchant_name'],
                helperText: _merchant != null && _merchant!.id == null
                    ? l10n.merchantNewHelp
                    : null,
                onTap: _pickMerchant,
                onClear: () => setState(() => _merchant = null),
              ),
              const SizedBox(height: Insets.md),
              SelectorField(
                key: const Key('quickAdd.form.payment'),
                label: l10n.paymentMethodFieldLabel,
                icon: Icons.credit_card_outlined,
                value: _paymentMethodId == null
                    ? null
                    : (methods[_paymentMethodId]?.label ??
                          _paymentMethodLabel ??
                          l10n.paymentAccountUnknown),
                placeholder: l10n.paymentNone,
                errorText: _fieldErrors['payment_method_id'],
                onTap: _pickPaymentMethod,
                onClear: () => setState(() {
                  _paymentMethodId = null;
                  _paymentMethodLabel = null;
                }),
              ),
              FormSectionHeader(l10n.tagsLabel),
              Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                children: <Widget>[
                  for (final TagRef t in _tags)
                    InputChip(
                      label: Text(t.name),
                      onDeleted: () => setState(() => _tags.remove(t)),
                      deleteButtonTooltipMessage: l10n.tagRemove(t.name),
                    ),
                  ActionChip(
                    key: const Key('quickAdd.form.tags'),
                    avatar: const Icon(Icons.sell_outlined, size: 18),
                    label: Text(l10n.qaddChooseTags),
                    onPressed: _pickTags,
                  ),
                ],
              ),
              if (_fieldErrors['tag_ids'] case final String tagError)
                Padding(
                  padding: const EdgeInsets.only(top: Insets.xs),
                  child: Text(
                    tagError,
                    style: TextStyle(color: theme.colorScheme.error),
                  ),
                ),
              const SizedBox(height: Insets.md),
            ],
            TextFormField(
              controller: _description,
              maxLength: 500,
              textInputAction: TextInputAction.next,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.descriptionLabel),
                errorText: _fieldErrors['description'],
                errorMaxLines: 3,
                counterText: '',
              ),
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _notes,
              maxLength: 4000,
              minLines: 1,
              maxLines: 4,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.notesLabel),
                helperText: l10n.notesPrivacyHelp,
                helperMaxLines: 3,
                errorText: _fieldErrors['notes'],
                errorMaxLines: 3,
                counterText: '',
              ),
            ),
            if (o == null)
              SwitchListTile(
                key: const Key('quickAdd.form.pin'),
                contentPadding: EdgeInsets.zero,
                title: Text(l10n.qaddPinSwitch),
                subtitle: Text(l10n.qaddPinSwitchHelp),
                value: _pin,
                onChanged: (bool v) => setState(() => _pin = v),
              ),
            const SizedBox(height: Insets.lg),
            SubmitButton(
              key: const Key('quickAdd.form.save'),
              label: l10n.actionSave,
              onPressed: _submit,
            ),
            const SizedBox(height: Insets.lg),
          ],
        ),
      ),
    );
  }
}
