import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/automation/application/automation_providers.dart';
import 'package:montra_mobile/features/automation/data/automation_api.dart';
import 'package:montra_mobile/features/automation/domain/automation_display.dart';
import 'package:montra_mobile/features/automation/presentation/automation_widgets.dart';

/// Apply a saved rule to past transactions: choose a date range (default
/// the last 90 days), preview exactly what would change, confirm with the
/// counts, then follow the run.
class ApplyToPastScreen extends ConsumerWidget {
  /// Creates the screen for the rule [ruleId].
  const ApplyToPastScreen({required this.ruleId, super.key});

  /// The saved rule.
  final String ruleId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<AutomationRuleDto> rule = ref.watch(
      automationRuleProvider(ruleId),
    );
    if (rule.value case final AutomationRuleDto r) {
      return _ApplyForm(rule: r);
    }
    return Scaffold(
      appBar: AppBar(title: Text(l10n.autoApplyTitle)),
      body: rule.hasError && !rule.isLoading
          ? AutomationErrorState(
              error: rule.error!,
              notFoundTitle: l10n.autoRuleNotFound,
              onRetry: () => ref.invalidate(automationRuleProvider(ruleId)),
            )
          : LoadingStateView(label: l10n.autoLoadingRule),
    );
  }
}

class _ApplyForm extends ConsumerStatefulWidget {
  const _ApplyForm({required this.rule});

  final AutomationRuleDto rule;

  @override
  ConsumerState<_ApplyForm> createState() => _ApplyFormState();
}

class _ApplyFormState extends ConsumerState<_ApplyForm> {
  late String _from;
  late String _to;
  bool _previewing = false;
  bool _starting = false;
  AutomationPreviewDto? _preview;
  // The rule version and range the preview was made for.
  int? _previewVersion;
  String? _previewRange;
  String? _message;
  final IdempotentSubmission _submission = IdempotentSubmission();

  @override
  void initState() {
    super.initState();
    final ({String from, String to}) range = defaultRange();
    _from = range.from;
    _to = range.to;
  }

  String get _range => '$_from/$_to';

  bool get _previewCurrent =>
      _preview != null &&
      _previewRange == _range &&
      _previewVersion == widget.rule.version;

  Future<void> _runPreview() async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _previewing = true;
      _message = null;
    });
    try {
      final AutomationPreviewDto p = await ref
          .read(automationApiProvider)
          .preview(
            AutomationPreviewInput(
              ruleId: widget.rule.id,
              from: _from,
              to: _to,
            ),
          );
      if (!mounted) {
        return;
      }
      setState(() {
        _preview = p;
        _previewVersion = widget.rule.version;
        _previewRange = _range;
      });
    } on Object catch (e) {
      if (mounted) {
        setState(() => _message = automationError(l10n, e));
      }
    } finally {
      if (mounted) {
        setState(() => _previewing = false);
      }
    }
  }

  Future<void> _start() async {
    final AppLocalizations l10n = context.l10n;
    final AutomationPreviewDto? p = _preview;
    final int? version = _previewVersion;
    if (p == null || version == null || !_previewCurrent) {
      return;
    }
    final String locale = Localizations.localeOf(context).toString();
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.autoApplyConfirmTitle(widget.rule.name),
      body: l10n.autoApplyConfirmBody(
        p.changed,
        p.matched,
        LocalDates.displayRange(p.from, p.to, locale: locale),
      ),
      confirmLabel: l10n.autoApplyConfirm,
    );
    if (!ok || !mounted) {
      return;
    }
    setState(() {
      _starting = true;
      _message = null;
    });
    try {
      final AutomationRunInput input = AutomationRunInput(
        from: _from,
        to: _to,
        version: version,
      );
      final AutomationRunDto run = await ref
          .read(automationApiProvider)
          .startRun(
            widget.rule.id,
            input,
            key: _submission.keyFor(<String, Object?>{
              'rule': widget.rule.id,
              ...input.toJson(),
            }),
          );
      _submission.reset();
      if (!mounted) {
        return;
      }
      automationChanged(ref);
      context.pushReplacement(AppRoutes.automationRun(run.id));
    } on Object catch (e) {
      if (!mounted) {
        return;
      }
      if (e is ApiException && e.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (isVersionConflict(e)) {
        setState(() {
          _preview = null;
          _message = l10n.autoErrRuleChangedPreviewAgain;
        });
        ref.invalidate(automationRuleProvider(widget.rule.id));
        return;
      }
      setState(() => _message = automationError(l10n, e));
    } finally {
      if (mounted) {
        setState(() => _starting = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AutomationPreviewDto? p = _preview;
    final bool current = _previewCurrent;
    final bool rangeOk = _from.compareTo(_to) <= 0;
    final DateTime today = LocalDates.today();
    return Scaffold(
      appBar: AppBar(title: Text(l10n.autoApplyTitle)),
      body: ListView(
        padding: const EdgeInsets.all(Insets.md),
        children: <Widget>[
          Semantics(
            header: true,
            child: Text(
              widget.rule.name,
              style: Theme.of(context).textTheme.titleLarge,
            ),
          ),
          const SizedBox(height: Insets.sm),
          Text(l10n.autoApplyIntro),
          const SizedBox(height: Insets.md),
          DateSelectorField(
            label: l10n.autoApplyFrom,
            value: _from,
            lastDate: today,
            onChanged: (String? v) {
              if (v != null) {
                setState(() => _from = v);
              }
            },
          ),
          const SizedBox(height: Insets.sm),
          DateSelectorField(
            label: l10n.autoApplyTo,
            value: _to,
            lastDate: today,
            errorText: rangeOk ? null : l10n.autoErrRangeOrder,
            onChanged: (String? v) {
              if (v != null) {
                setState(() => _to = v);
              }
            },
          ),
          const SizedBox(height: Insets.md),
          if (_message != null) ...<Widget>[
            NoticeBanner(tone: NoticeTone.warning, message: _message!),
            const SizedBox(height: Insets.md),
          ],
          OutlinedButton.icon(
            style: OutlinedButton.styleFrom(minimumSize: const Size(48, 48)),
            onPressed: _previewing || !rangeOk ? null : _runPreview,
            icon: const Icon(Icons.preview_outlined),
            label: Text(l10n.autoApplyPreview),
          ),
          if (_previewing) ...<Widget>[
            const SizedBox(height: Insets.sm),
            Semantics(
              label: l10n.autoPreviewLoading,
              liveRegion: true,
              // Reduced motion: a still bar instead of the moving one.
              child: LinearProgressIndicator(
                value: MediaQuery.disableAnimationsOf(context) ? 0 : null,
              ),
            ),
          ],
          if (p != null) ...<Widget>[
            const SizedBox(height: Insets.md),
            if (!current) ...<Widget>[
              NoticeBanner(message: l10n.autoApplyPreviewStale),
              const SizedBox(height: Insets.sm),
            ],
            AutomationPreviewView(preview: p),
            const SizedBox(height: Insets.md),
            FilledButton(
              style: FilledButton.styleFrom(minimumSize: const Size(48, 52)),
              onPressed: !current || _starting || p.matched == 0
                  ? null
                  : _start,
              child: Text(
                _starting
                    ? l10n.autoApplyStarting
                    : l10n.autoApplyStart(p.changed),
              ),
            ),
          ],
          const SizedBox(height: Insets.lg),
        ],
      ),
    );
  }
}
