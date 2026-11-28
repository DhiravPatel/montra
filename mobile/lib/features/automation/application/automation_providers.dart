import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show FutureProviderFamily;
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/automation/data/automation_api.dart';

/// A counter bumped after Automation writes (rules, runs, proposals).
/// Automation providers watch it together with [financeRevisionProvider],
/// so every screen re-reads the server's state after a change.
final NotifierProvider<AutomationRevision, int> automationRevisionProvider =
    NotifierProvider<AutomationRevision, int>(AutomationRevision.new);

/// See [automationRevisionProvider].
class AutomationRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Automation data as changed.
  void bump() => state++;
}

void _watch(Ref ref) {
  ref
    ..watch(currentUserIdProvider)
    ..watch(financeRevisionProvider)
    ..watch(automationRevisionProvider);
}

/// Refreshes Automation data after a write; [transactions] also refreshes
/// finance data (an undo or a confirmed proposal changes transactions).
void automationChanged(WidgetRef ref, {bool transactions = false}) {
  ref.read(automationRevisionProvider.notifier).bump();
  if (transactions) {
    ref.read(financeRevisionProvider.notifier).bump();
  }
}

/// Every rule in order, the cap and the actions not available here.
final FutureProvider<AutomationRulesDto> automationRulesProvider =
    FutureProvider.autoDispose<AutomationRulesDto>((Ref ref) {
      _watch(ref);
      return ref.read(automationApiProvider).rules();
    });

/// One rule by ID.
final FutureProviderFamily<AutomationRuleDto, String> automationRuleProvider =
    FutureProvider.autoDispose.family<AutomationRuleDto, String>((
      Ref ref,
      String id,
    ) {
      _watch(ref);
      return ref.read(automationApiProvider).rule(id);
    });

/// The latest apply-to-past runs.
final FutureProvider<List<AutomationRunDto>> automationRunsProvider =
    FutureProvider.autoDispose<List<AutomationRunDto>>((Ref ref) {
      _watch(ref);
      return ref.read(automationApiProvider).runs();
    });

/// One run by ID (its screen polls by invalidating it).
final FutureProviderFamily<AutomationRunDto, String> automationRunProvider =
    FutureProvider.autoDispose.family<AutomationRunDto, String>((
      Ref ref,
      String id,
    ) {
      _watch(ref);
      return ref.read(automationApiProvider).run(id);
    });

/// Pending group proposals (the suggestions inbox).
final FutureProvider<List<AutomationSuggestionDto>>
automationSuggestionsProvider =
    FutureProvider.autoDispose<List<AutomationSuggestionDto>>((Ref ref) {
      _watch(ref);
      return ref.read(automationApiProvider).suggestions();
    });

/// The automation history of a transaction, newest first.
final FutureProviderFamily<List<AutomationHistoryEntryDto>, String>
automationHistoryProvider = FutureProvider.autoDispose
    .family<List<AutomationHistoryEntryDto>, String>((
      Ref ref,
      String transactionId,
    ) {
      _watch(ref);
      return ref.read(automationApiProvider).history(transactionId);
    });
