import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show FutureProviderFamily;
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/quick_add/data/quick_add_api.dart';

/// Bumped after every Quick Add write so the favourites row and the
/// template list are read again. Starts over for each user.
final NotifierProvider<QuickAddRevision, int> quickAddRevisionProvider =
    NotifierProvider<QuickAddRevision, int>(QuickAddRevision.new);

/// See [quickAddRevisionProvider].
class QuickAddRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Quick Add data as stale.
  void bump() => state++;
}

/// The favourites row: pinned templates in order, and suggestions. Read
/// again after any finance write too: an archived account or a deleted
/// category changes a template's state, and suggestions follow the
/// transactions.
final FutureProvider<QuickAddFavourites> quickAddFavouritesProvider =
    FutureProvider.autoDispose<QuickAddFavourites>((Ref ref) {
      ref
        ..watch(quickAddRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(quickAddApiProvider).favourites();
    });

/// Every template, in the given sort (`pinned`, `most_used`, `recent`,
/// `name`).
final FutureProviderFamily<QuickAddTemplateList, String>
quickAddTemplatesProvider = FutureProvider.autoDispose
    .family<QuickAddTemplateList, String>((Ref ref, String sort) {
      ref
        ..watch(quickAddRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(quickAddApiProvider).list(sort: sort);
    });

/// One template (the edit screen).
final FutureProviderFamily<QuickAddTemplate, String> quickAddTemplateProvider =
    FutureProvider.autoDispose.family<QuickAddTemplate, String>((
      Ref ref,
      String id,
    ) {
      ref.watch(quickAddRevisionProvider);
      return ref.read(quickAddApiProvider).get(id);
    });

/// One `Idempotency-Key` per tap intent on a template.
///
/// The key for a template and the amounts entered stays the same until the
/// use succeeds or the server refuses it, so tapping again after a lost
/// connection retries the same request (the server answers the first
/// result) instead of recording a second transaction. A finished or
/// refused use forgets the key: the next tap is a new intent.
class QuickAddTapKeys {
  final Map<String, IdempotentSubmission> _keys =
      <String, IdempotentSubmission>{};

  /// The key for using [templateId] with [body].
  String keyFor(String templateId, Map<String, Object?> body) => _keys
      .putIfAbsent(templateId, IdempotentSubmission.new)
      .keyFor(<String, Object?>{'template_id': templateId, ...body});

  /// Forgets [templateId]'s key (after success or a server refusal).
  void done(String templateId) => _keys.remove(templateId);
}

/// See [QuickAddTapKeys]. Starts over for each user.
final Provider<QuickAddTapKeys> quickAddTapKeysProvider =
    Provider<QuickAddTapKeys>((Ref ref) {
      ref.watch(currentUserIdProvider);
      return QuickAddTapKeys();
    });
