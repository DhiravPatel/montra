import 'package:flutter/foundation.dart';

/// The code and state from a Google callback link
/// (`https://<web>/auth/google/callback?code=…&state=…`), opened as an app
/// link or pasted from the browser page that asked to finish in the app.
@immutable
class GoogleCallbackLink {
  /// Creates the link.
  const GoogleCallbackLink({required this.code, required this.state});

  /// Authorization code (single use; never logged).
  final String code;

  /// The flow state (must match the one this app started).
  final String state;

  /// Path of the callback on both clients.
  static const String path = '/auth/google/callback';

  /// Parses a callback [uri]; null when it is not one or lacks code/state.
  static GoogleCallbackLink? fromUri(Uri uri) {
    final String p = uri.path.length > 1 && uri.path.endsWith('/')
        ? uri.path.substring(0, uri.path.length - 1)
        : uri.path;
    if (!p.endsWith(path)) {
      return null;
    }
    final String? code = uri.queryParameters['code'];
    final String? state = uri.queryParameters['state'];
    if (code == null || code.isEmpty || state == null || state.length < 16) {
      return null;
    }
    return GoogleCallbackLink(code: code, state: state);
  }

  /// Parses pasted text (whitespace from wrapping removed).
  static GoogleCallbackLink? parse(String input) {
    final String compact = input.replaceAll(RegExp(r'\s+'), '');
    if (compact.isEmpty) {
      return null;
    }
    final Uri? uri = Uri.tryParse(compact);
    return uri == null ? null : fromUri(uri);
  }

  @override
  bool operator ==(Object other) =>
      other is GoogleCallbackLink && other.code == code && other.state == state;

  @override
  int get hashCode => Object.hash(code, state);

  @override
  String toString() => 'GoogleCallbackLink(state: $state)';
}
