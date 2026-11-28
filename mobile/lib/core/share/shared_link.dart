/// Reading links out of text: what a person types or pastes into a link
/// field, and what another app shares into Montra (Think Twice's share
/// target). Links are only read here; Montra never opens or fetches them.
library;

/// Longest link the API accepts (`WishlistItemInput.link_url`).
const int maxSharedLinkLength = 2048;

/// The first `https` link in [text], or null.
///
/// Shared text often wraps the link in a sentence ("Look at this:
/// https://shop.example/p/1."), so trailing punctuation is dropped. Plain
/// `http` links and anything else are ignored, as are links carrying a
/// user name or password and links longer than [maxLength].
String? firstHttpsLink(String? text, {int maxLength = maxSharedLinkLength}) {
  if (text == null || text.isEmpty) {
    return null;
  }
  for (final Match m in _httpsPattern.allMatches(text)) {
    String candidate = m.group(0)!;
    while (candidate.isNotEmpty &&
        _trailing.contains(candidate[candidate.length - 1])) {
      candidate = candidate.substring(0, candidate.length - 1);
    }
    final String? link = normalizeHttpsLink(candidate, maxLength: maxLength);
    if (link != null) {
      return link;
    }
  }
  return null;
}

/// [value] trimmed when it is exactly one https link with a host (no user
/// name or password, no spaces, at most [maxLength] characters);
/// otherwise null.
String? normalizeHttpsLink(
  String value, {
  int maxLength = maxSharedLinkLength,
}) {
  final String v = value.trim();
  if (v.isEmpty || v.length > maxLength || _space.hasMatch(v)) {
    return null;
  }
  final Uri? uri = Uri.tryParse(v);
  if (uri == null ||
      uri.scheme.toLowerCase() != 'https' ||
      uri.host.isEmpty ||
      uri.userInfo.isNotEmpty) {
    return null;
  }
  return v;
}

final RegExp _httpsPattern = RegExp(r'https://[^\s<>"]+', caseSensitive: false);
final RegExp _space = RegExp(r'\s');
const String _trailing = '.,;:!?)]}\'"»”’>';
