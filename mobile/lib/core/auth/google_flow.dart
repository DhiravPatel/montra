import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Why a Google flow was started.
enum GoogleIntent {
  /// Sign in to a linked account.
  signIn,

  /// Create an account (consents given on the sign-up screen).
  signUp,

  /// Link Google to the signed-in account.
  link,
}

/// A Google flow this app started: the browser was opened and the callback
/// link (app link or pasted) must carry the same state. Kept in memory only.
@immutable
class GoogleFlow {
  /// Creates the record.
  const GoogleFlow({
    required this.state,
    required this.intent,
    required this.expiresAt,
  });

  /// The `state` the API issued for this attempt.
  final String state;

  /// Why it was started.
  final GoogleIntent intent;

  /// When the API stops accepting the attempt.
  final DateTime expiresAt;

  /// Whether [candidate] is this flow's state and the attempt is still valid.
  bool matches(String candidate, {DateTime? now}) =>
      candidate == state && (now ?? DateTime.now()).isBefore(expiresAt);
}

/// The Google flow in progress, if any (set when the browser opens, cleared
/// when the callback is handled).
final NotifierProvider<GoogleFlowController, GoogleFlow?> googleFlowProvider =
    NotifierProvider<GoogleFlowController, GoogleFlow?>(
      GoogleFlowController.new,
    );

/// Holds the pending Google flow.
class GoogleFlowController extends Notifier<GoogleFlow?> {
  @override
  GoogleFlow? build() => null;

  /// Records a started flow.
  void begin(GoogleFlow flow) => state = flow;

  /// Forgets the pending flow.
  void clear() => state = null;
}
