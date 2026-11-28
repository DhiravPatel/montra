import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/price_book/application/price_book_providers.dart';
import 'package:montra_mobile/features/price_book/presentation/price_book_widgets.dart';

/// Price Book settings: how far above the usual price a new price must be
/// for the "You usually pay …" hint (5–50 %, default 15 %), and whether the
/// hint also shows in Insights (`price_above_usual`).
class PriceBookSettingsScreen extends ConsumerWidget {
  /// Creates the screen.
  const PriceBookSettingsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<PriceBookSettings> settings = ref.watch(
      priceBookSettingsProvider,
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.pbSettingsTitle)),
      body: AsyncValueView<PriceBookSettings>(
        value: settings,
        onRetry: () => ref.invalidate(priceBookSettingsProvider),
        data: (PriceBookSettings s) => _SettingsForm(settings: s),
      ),
    );
  }
}

class _SettingsForm extends ConsumerStatefulWidget {
  const _SettingsForm({required this.settings});

  final PriceBookSettings settings;

  @override
  ConsumerState<_SettingsForm> createState() => _SettingsFormState();
}

class _SettingsFormState extends ConsumerState<_SettingsForm> {
  late int _threshold;
  late bool _insights;
  ServerFormErrors _errors = ServerFormErrors.none;
  bool _conflictReloaded = false;

  static const int _min = 5;
  static const int _max = 50;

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

  void _load(PriceBookSettings s) {
    _threshold = s.hintThresholdPct.clamp(_min, _max);
    _insights = s.hintInsights;
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _errors = ServerFormErrors.none;
      _conflictReloaded = false;
    });
    try {
      await ref
          .read(priceBookSettingsProvider.notifier)
          .save(threshold: _threshold, insights: _insights);
      if (mounted) {
        showSnack(context, l10n.pbSaved);
      }
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        await ref.read(priceBookSettingsProvider.notifier).reload();
        if (mounted) {
          setState(() => _conflictReloaded = true);
        }
        return;
      }
      setState(
        () => _errors = priceBookFormErrors(
          l10n,
          error,
          fieldMap: const <String, String>{
            'hint_threshold_pct': 'threshold',
            'hint_insights': 'insights',
          },
        ),
      );
    }
  }

  void _step(int delta) =>
      setState(() => _threshold = (_threshold + delta).clamp(_min, _max));

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String? general = _errors.general;
    return ScrollableContent(
      children: <Widget>[
        if (_conflictReloaded) ...<Widget>[
          NoticeBanner(
            tone: NoticeTone.warning,
            message: l10n.versionConflictReloaded,
          ),
          const SizedBox(height: Insets.md),
        ],
        Text(l10n.pbHintSettingsIntro, style: theme.textTheme.bodyMedium),
        const SizedBox(height: Insets.md),
        Semantics(
          header: true,
          child: Text(
            l10n.pbThresholdLabel,
            style: theme.textTheme.titleMedium,
          ),
        ),
        const SizedBox(height: Insets.sm),
        Row(
          children: <Widget>[
            IconButton.outlined(
              tooltip: l10n.pbThresholdDown,
              onPressed: _threshold > _min ? () => _step(-1) : null,
              icon: const Icon(Icons.remove),
            ),
            Expanded(
              child: Semantics(
                liveRegion: true,
                child: Text(
                  l10n.pbThresholdValue(_threshold),
                  textAlign: TextAlign.center,
                  style: theme.textTheme.headlineSmall,
                ),
              ),
            ),
            IconButton.outlined(
              tooltip: l10n.pbThresholdUp,
              onPressed: _threshold < _max ? () => _step(1) : null,
              icon: const Icon(Icons.add),
            ),
          ],
        ),
        Slider(
          value: _threshold.toDouble(),
          min: _min.toDouble(),
          max: _max.toDouble(),
          divisions: _max - _min,
          label: l10n.pbThresholdValue(_threshold),
          semanticFormatterCallback: (double v) =>
              l10n.pbThresholdValue(v.round()),
          onChanged: (double v) => setState(() => _threshold = v.round()),
        ),
        Text(
          _errors['threshold'] ?? l10n.pbThresholdHelp(_threshold),
          style: theme.textTheme.bodySmall,
        ),
        const SizedBox(height: Insets.md),
        SwitchListTile(
          contentPadding: EdgeInsets.zero,
          value: _insights,
          onChanged: (bool v) => setState(() => _insights = v),
          title: Text(l10n.pbHintInsights),
          subtitle: Text(_errors['insights'] ?? l10n.pbHintInsightsHelp),
        ),
        if (general != null) ...<Widget>[
          const SizedBox(height: Insets.md),
          NoticeBanner(
            tone: NoticeTone.error,
            message: general,
            requestId: _errors.requestId,
          ),
        ],
        const SizedBox(height: Insets.lg),
        SubmitButton(label: l10n.pbSave, onPressed: _save),
      ],
    );
  }
}
