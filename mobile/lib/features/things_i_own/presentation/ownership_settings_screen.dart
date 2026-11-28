import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/labels/application/labels_providers.dart';
import 'package:montra_mobile/features/things_i_own/application/things_i_own_providers.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_display.dart';
import 'package:montra_mobile/features/things_i_own/presentation/owned_item_sheets.dart';

/// Things I Own settings: the gentle "Track warranty?" prompt on large
/// expenses (on or off, the amount it starts at, and the categories it
/// looks at: the default names or ones the user chooses).
class OwnershipSettingsScreen extends ConsumerWidget {
  /// Creates the screen.
  const OwnershipSettingsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<OwnershipSettings> settings = ref.watch(
      ownershipSettingsProvider,
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.tioSettingsTitle)),
      body: AsyncValueView<OwnershipSettings>(
        value: settings,
        onRetry: () => ref.invalidate(ownershipSettingsProvider),
        data: (OwnershipSettings s) => _SettingsForm(settings: s),
      ),
    );
  }
}

class _SettingsForm extends ConsumerStatefulWidget {
  const _SettingsForm({required this.settings});

  final OwnershipSettings settings;

  @override
  ConsumerState<_SettingsForm> createState() => _SettingsFormState();
}

class _SettingsFormState extends ConsumerState<_SettingsForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _threshold = TextEditingController();
  late bool _enabled;
  late String _currency;
  late String _rule;
  late Set<String> _categoryIds;
  ServerFormErrors _errors = ServerFormErrors.none;
  bool _conflictReloaded = false;

  @override
  void initState() {
    super.initState();
    _load(widget.settings);
  }

  @override
  void didUpdateWidget(covariant _SettingsForm oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.settings.version != oldWidget.settings.version) {
      _load(widget.settings);
    }
  }

  void _load(OwnershipSettings s) {
    _enabled = s.promptEnabled;
    _threshold.text = s.promptThreshold.amount;
    _currency = s.promptThreshold.currency;
    _rule = s.categoryRule.json == 'chosen' ? 'chosen' : 'default_names';
    _categoryIds = s.categoryIds.toSet();
  }

  @override
  void dispose() {
    _threshold.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _errors = ServerFormErrors.none;
      _conflictReloaded = false;
    });
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final String? threshold = readAmount(
      context,
      ref,
      _threshold.text,
      currency: _currency,
      allowZero: true,
    ).value;
    if (threshold == null) {
      return;
    }
    try {
      await ref
          .read(ownershipSettingsProvider.notifier)
          .save(
            OwnershipSettingsInput(
              version: widget.settings.version,
              promptEnabled: _enabled,
              promptThreshold: threshold,
              promptCurrency: _currency,
              categoryRule: OwnershipSettingsInputCategoryRule.fromJson(_rule),
              categoryIds: _rule == 'chosen' ? _categoryIds.toList() : null,
            ),
          );
      if (mounted) {
        showSnack(context, l10n.tioSaved);
      }
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        await ref.read(ownershipSettingsProvider.notifier).reload();
        if (mounted) {
          setState(() => _conflictReloaded = true);
        }
        return;
      }
      setState(
        () => _errors = thingsIOwnFormErrors(
          l10n,
          error,
          fieldMap: const <String, String>{
            'prompt_threshold': 'threshold',
            'prompt_currency': 'threshold',
            'category_ids': 'categories',
          },
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? general = _errors.general;
    final List<CategoryDto> categories = <CategoryDto>[
      for (final CategoryDto c
          in ref.watch(categoriesProvider).value ?? const <CategoryDto>[])
        if (c.kind != CategoryDtoKind.income) c,
    ];
    return Form(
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
          Text(l10n.tioPromptSettingsHelp),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(l10n.tioPromptEnabled),
            value: _enabled,
            onChanged: (bool v) => setState(() => _enabled = v),
          ),
          const SizedBox(height: Insets.sm),
          SelectorField(
            label: l10n.currencyFieldLabel,
            value: _currency,
            icon: Icons.currency_exchange,
            onTap: () async {
              final String? code = await showCurrencyPicker(
                context,
                selected: _currency,
              );
              if (code != null && mounted) {
                setState(() => _currency = code);
              }
            },
          ),
          const SizedBox(height: Insets.md),
          AmountField(
            controller: _threshold,
            label: l10n.tioPromptThreshold,
            currency: _currency,
            allowZero: true,
            errorText: _errors['threshold'],
            helperText: l10n.tioPromptThresholdHelp,
          ),
          const SizedBox(height: Insets.md),
          ChoiceRow<String>(
            label: l10n.tioPromptCategories,
            options: <(String, String)>[
              ('default_names', l10n.tioPromptDefaultCategories),
              ('chosen', l10n.tioPromptChosenCategories),
            ],
            selected: _rule,
            onSelected: (String v) => setState(() => _rule = v),
          ),
          const SizedBox(height: Insets.sm),
          if (_rule == 'default_names')
            Text(
              l10n.tioPromptDefaultList(
                widget.settings.defaultCategories.join(', '),
              ),
              style: Theme.of(context).textTheme.bodySmall,
            )
          else ...<Widget>[
            if (categories.isEmpty)
              Text(
                l10n.tioPromptNoCategories,
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              )
            else
              for (final CategoryDto c in categories)
                CheckboxListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(c.name),
                  value: _categoryIds.contains(c.id),
                  onChanged: (bool? on) => setState(() {
                    if (on ?? false) {
                      _categoryIds.add(c.id);
                    } else {
                      _categoryIds.remove(c.id);
                    }
                  }),
                ),
            if (_errors['categories'] case final String e)
              Text(
                e,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
          ],
          const SizedBox(height: Insets.lg),
          SubmitButton(label: l10n.actionSave, onPressed: _save),
        ],
      ),
    );
  }
}
