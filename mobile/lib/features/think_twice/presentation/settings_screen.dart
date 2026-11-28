import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selection_sheet.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/labels/application/labels_providers.dart';
import 'package:montra_mobile/features/labels/presentation/label_pickers.dart';
import 'package:montra_mobile/features/think_twice/application/think_twice_providers.dart';
import 'package:montra_mobile/features/think_twice/domain/think_twice_display.dart';
import 'package:montra_mobile/features/think_twice/presentation/think_twice_widgets.dart';

/// The cooling-off rules: waits by price tier, the regret-check delay and
/// minimum waits by category. Items already added keep their wait.
class ThinkTwiceSettingsScreen extends ConsumerWidget {
  /// Creates the screen.
  const ThinkTwiceSettingsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<WishlistSettings> settings = ref.watch(
      thinkTwiceSettingsProvider,
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.ttSettingsTitle)),
      body: AsyncValueView<WishlistSettings>(
        value: settings,
        onRetry: () => ref.invalidate(thinkTwiceSettingsProvider),
        data: (WishlistSettings s) => _SettingsForm(settings: s),
      ),
    );
  }
}

class _TierRow {
  _TierRow({required String amount, required this.hours})
    : amount = TextEditingController(text: amount);

  final TextEditingController amount;
  int hours;
}

class _SettingsForm extends ConsumerStatefulWidget {
  const _SettingsForm({required this.settings});

  final WishlistSettings settings;

  @override
  ConsumerState<_SettingsForm> createState() => _SettingsFormState();
}

class _SettingsFormState extends ConsumerState<_SettingsForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late String _currency = widget.settings.currency;
  late int _regretDays = widget.settings.regretCheckDays;
  late bool _purchaseAlerts = widget.settings.purchaseMatchAlerts;
  late final List<_TierRow> _tiers = <_TierRow>[
    for (final WishlistTier t in widget.settings.tiers)
      _TierRow(amount: t.minAmount.amount, hours: t.waitHours),
  ];
  String? _error;
  bool _conflict = false;

  static const int _maxTiers = 8;

  @override
  void didUpdateWidget(_SettingsForm oldWidget) {
    super.didUpdateWidget(oldWidget);
    // After a version conflict the rules were read again: start the form
    // over from them. (Other updates come from this form's own saves.)
    if (_conflict && oldWidget.settings.version != widget.settings.version) {
      for (final _TierRow t in _tiers) {
        t.amount.dispose();
      }
      _tiers
        ..clear()
        ..addAll(<_TierRow>[
          for (final WishlistTier t in widget.settings.tiers)
            _TierRow(amount: t.minAmount.amount, hours: t.waitHours),
        ]);
      _currency = widget.settings.currency;
      _regretDays = widget.settings.regretCheckDays;
      _purchaseAlerts = widget.settings.purchaseMatchAlerts;
    }
  }

  @override
  void dispose() {
    for (final _TierRow t in _tiers) {
      t.amount.dispose();
    }
    super.dispose();
  }

  Future<void> _pickCurrency() async {
    final String? code = await showCurrencyPicker(context, selected: _currency);
    if (code != null && mounted) {
      setState(() => _currency = code);
    }
  }

  Future<void> _pickWait(_TierRow row) async {
    final int? hours = await showWaitSheet(
      context,
      title: context.l10n.ttTierWait,
      initialHours: row.hours,
    );
    if (hours != null && mounted) {
      setState(() => row.hours = hours);
    }
  }

  void _addTier() {
    final _TierRow? last = _tiers.isEmpty ? null : _tiers.last;
    setState(() => _tiers.add(_TierRow(amount: '', hours: last?.hours ?? 24)));
  }

  void _removeTier(_TierRow row) {
    setState(() => _tiers.remove(row));
    row.amount.dispose();
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _error = null;
      _conflict = false;
    });
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final List<WishlistTierInput> tiers = <WishlistTierInput>[];
    for (int i = 0; i < _tiers.length; i++) {
      final String amount = i == 0
          ? '0'
          : readAmount(
                  context,
                  ref,
                  _tiers[i].amount.text,
                  currency: _currency,
                ).value ??
                '';
      if (amount.isEmpty) {
        return;
      }
      tiers.add(
        WishlistTierInput(minAmount: amount, waitHours: _tiers[i].hours),
      );
    }
    for (int i = 1; i < _tiers.length; i++) {
      if (_tiers[i].hours < _tiers[i - 1].hours) {
        setState(() => _error = l10n.ttTierOrderWait);
        return;
      }
    }
    try {
      await ref
          .read(thinkTwiceSettingsProvider.notifier)
          .save(
            WishlistSettingsInput(
              version: widget.settings.version,
              currency: _currency == widget.settings.currency
                  ? null
                  : _currency,
              tiers: tiers,
              regretCheckDays: _regretDays,
              purchaseMatchAlerts: _purchaseAlerts,
            ),
          );
      if (mounted) {
        showSnack(context, l10n.ttSettingsSaved);
      }
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        ref.invalidate(thinkTwiceSettingsProvider);
        setState(() => _conflict = true);
        return;
      }
      setState(() => _error = thinkTwiceError(l10n, error));
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? error = _error;
    return Form(
      key: _form,
      child: ScrollableContent(
        children: <Widget>[
          if (_conflict) ...<Widget>[
            NoticeBanner(
              tone: NoticeTone.warning,
              message: l10n.versionConflictReloaded,
            ),
            const SizedBox(height: Insets.md),
          ],
          Text(l10n.ttSettingsExisting),
          FormSectionHeader(l10n.ttTiersTitle),
          Text(l10n.ttTiersHelp),
          const SizedBox(height: Insets.sm),
          SelectorField(
            label: l10n.ttSettingsCurrency,
            value: _currency,
            icon: Icons.currency_exchange,
            onTap: _pickCurrency,
          ),
          const SizedBox(height: Insets.sm),
          for (int i = 0; i < _tiers.length; i++)
            Card(
              margin: const EdgeInsets.symmetric(vertical: Insets.xs),
              child: Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: <Widget>[
                    if (i == 0)
                      Text(l10n.ttTierFirst)
                    else
                      AmountField(
                        controller: _tiers[i].amount,
                        label: l10n.ttTierFrom,
                        currency: _currency,
                      ),
                    const SizedBox(height: Insets.sm),
                    Wrap(
                      spacing: Insets.sm,
                      runSpacing: Insets.xs,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      children: <Widget>[
                        Text(
                          l10n.ttTierWaitValue(waitText(l10n, _tiers[i].hours)),
                        ),
                        TextButton(
                          onPressed: () => _pickWait(_tiers[i]),
                          child: Text(
                            l10n.ttTierChangeWait,
                            semanticsLabel: l10n.ttTierChangeWaitSemantics(
                              i + 1,
                            ),
                          ),
                        ),
                        if (i > 0)
                          TextButton.icon(
                            onPressed: () => _removeTier(_tiers[i]),
                            icon: const Icon(Icons.delete_outline),
                            label: Text(
                              l10n.ttTierRemove,
                              semanticsLabel: l10n.ttTierRemoveSemantics(i + 1),
                            ),
                          ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
          if (_tiers.length < _maxTiers)
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextButton.icon(
                onPressed: _addTier,
                icon: const Icon(Icons.add),
                label: Text(l10n.ttTierAdd),
              ),
            ),
          FormSectionHeader(l10n.ttRegretDaysTitle),
          Semantics(
            container: true,
            label: l10n.ttRegretDaysTitle,
            child: Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.xs,
              children: <Widget>[
                for (final int d in regretCheckDayChoices)
                  ChoiceChip(
                    label: Text(l10n.ttWaitDays(d)),
                    selected: _regretDays == d,
                    onSelected: (_) => setState(() => _regretDays = d),
                  ),
              ],
            ),
          ),
          const SizedBox(height: Insets.md),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            value: _purchaseAlerts,
            title: Text(l10n.ttSettingsPurchaseAlerts),
            subtitle: Text(l10n.ttSettingsPurchaseAlertsHelp),
            onChanged: (bool v) => setState(() => _purchaseAlerts = v),
          ),
          if (error != null) ...<Widget>[
            const SizedBox(height: Insets.md),
            NoticeBanner(tone: NoticeTone.error, message: error),
          ],
          const SizedBox(height: Insets.lg),
          SubmitButton(label: l10n.ttSettingsSave, onPressed: _save),
          FormSectionHeader(l10n.ttCategoryWaitsTitle),
          _CategoryWaits(settings: widget.settings),
        ],
      ),
    );
  }
}

class _CategoryWaits extends ConsumerWidget {
  const _CategoryWaits({required this.settings});

  final WishlistSettings settings;

  Future<void> _run(
    BuildContext context,
    Future<Object?> Function() action,
    String done,
  ) async {
    final AppLocalizations l10n = context.l10n;
    try {
      await action();
      if (context.mounted) {
        showSnack(context, done);
      }
    } on ApiException catch (error) {
      if (context.mounted) {
        showSnack(context, thinkTwiceError(l10n, error));
      }
    }
  }

  Future<void> _add(BuildContext context, WidgetRef ref) async {
    final Picked<CategoryDto>? picked = await showCategoryPicker(
      context,
      kind: CategoryKindFilter.spending,
      allowNone: false,
    );
    final CategoryDto? category = picked?.value;
    if (category == null || !context.mounted) {
      return;
    }
    await _edit(context, ref, category.id, category.name, 168);
  }

  Future<void> _edit(
    BuildContext context,
    WidgetRef ref,
    String categoryId,
    String name,
    int initial,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final int? hours = await showWaitSheet(
      context,
      title: l10n.ttCategoryWaitEditTitle(name),
      initialHours: initial,
    );
    if (hours == null || !context.mounted) {
      return;
    }
    await _run(
      context,
      () => ref
          .read(thinkTwiceSettingsProvider.notifier)
          .setCategoryWait(categoryId, hours),
      l10n.ttSettingsSaved,
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Text(l10n.ttCategoryWaitsHelp),
        if (settings.categoryWaits.isEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: Insets.sm),
            child: Text(
              l10n.ttCategoryWaitEmpty,
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        for (final WishlistCategoryWait w in settings.categoryWaits)
          SectionCard(
            title: w.categoryName,
            children: <Widget>[
              DetailRow(
                label: l10n.ttCategoryWaitMin,
                value: waitText(l10n, w.minWaitHours),
              ),
              if (w.source == WishlistCategoryWaitSource.regretSuggestion)
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                  child: Text(
                    l10n.ttCategoryWaitFromSuggestion,
                    style: Theme.of(context).textTheme.bodySmall,
                  ),
                ),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
                child: Wrap(
                  spacing: Insets.sm,
                  children: <Widget>[
                    TextButton(
                      onPressed: () => _edit(
                        context,
                        ref,
                        w.categoryId,
                        w.categoryName,
                        w.minWaitHours,
                      ),
                      child: Text(
                        l10n.ttTierChangeWait,
                        semanticsLabel: l10n.ttCategoryWaitEditTitle(
                          w.categoryName,
                        ),
                      ),
                    ),
                    TextButton(
                      onPressed: () async {
                        final bool ok = await showConfirmDialog(
                          context,
                          title: l10n.ttCategoryWaitRemoveTitle(w.categoryName),
                          body: l10n.ttCategoryWaitRemoveBody,
                          confirmLabel: l10n.ttCategoryWaitRemove,
                          destructive: true,
                        );
                        if (ok && context.mounted) {
                          await _run(
                            context,
                            () => ref
                                .read(thinkTwiceSettingsProvider.notifier)
                                .deleteCategoryWait(w.categoryId),
                            l10n.ttSettingsSaved,
                          );
                        }
                      },
                      child: Text(
                        l10n.ttCategoryWaitRemove,
                        semanticsLabel: l10n.ttCategoryWaitRemoveTitle(
                          w.categoryName,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: TextButton.icon(
            onPressed: () => _add(context, ref),
            icon: const Icon(Icons.add),
            label: Text(l10n.ttCategoryWaitAdd),
          ),
        ),
      ],
    );
  }
}
