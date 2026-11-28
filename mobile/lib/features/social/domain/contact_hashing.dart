/// Privacy-preserving contact discovery (FRND-003), device side.
///
/// Contacts never leave the device. Each address or number is normalized
/// here (lowercase email; E.164 phone number using the account country,
/// India by default), hashed with SHA-256, and only the hashes go to
/// `POST /social/contacts/match`, at most [contactHashLimit] per call. The
/// server re-hashes them with a secret key before comparing and never
/// stores them.
///
/// The normalization mirrors `backend/internal/domain/contact` and the web
/// portal's `features/social/contacts.ts`; the three must agree or nothing
/// matches.
library;

import 'dart:convert';

import 'package:crypto/crypto.dart';

/// Most hashes one match request may carry (the API refuses more).
const int contactHashLimit = 500;

/// The region assumed when the account has no country.
const String defaultContactRegion = 'IN';

/// What kind of identifier a contact value is.
enum ContactKind { email, phone }

/// A normalized identifier ready to hash.
final class NormalizedContact {
  /// Creates the contact.
  const NormalizedContact(this.kind, this.value);

  /// Email or phone.
  final ContactKind kind;

  /// Lowercase email or E.164 number: what gets hashed.
  final String value;

  @override
  bool operator ==(Object other) =>
      other is NormalizedContact && other.kind == kind && other.value == value;

  @override
  int get hashCode => Object.hash(kind, value);

  @override
  String toString() => 'NormalizedContact(${kind.name}, $value)';
}

const Map<String, String> _callingCodes = <String, String>{
  'IN': '91', 'US': '1', 'CA': '1', 'GB': '44', 'AE': '971', 'SG': '65', //
  'AU': '61', 'NZ': '64', 'DE': '49', 'FR': '33', 'NL': '31', 'IE': '353',
  'ES': '34', 'IT': '39', 'PT': '351', 'CH': '41', 'AT': '43', 'BE': '32',
  'SE': '46', 'NO': '47', 'DK': '45', 'FI': '358', 'PL': '48', 'JP': '81',
  'KR': '82', 'HK': '852', 'MY': '60', 'TH': '66', 'ID': '62', 'PH': '63',
  'VN': '84', 'LK': '94', 'BD': '880', 'NP': '977', 'PK': '92', 'SA': '966',
  'QA': '974', 'KW': '965', 'OM': '968', 'BH': '973', 'ZA': '27', 'KE': '254',
  'NG': '234', 'BR': '55', 'MX': '52', 'MU': '230', 'IL': '972', 'TR': '90',
};

/// The calling code of an ISO 3166-1 alpha-2 region; India's when unknown.
String callingCode(String? region) =>
    _callingCodes[(region ?? '').trim().toUpperCase()] ??
    _callingCodes[defaultContactRegion]!;

/// Lowercase, trimmed; null when it is not shaped like one address.
String? normalizeEmail(String raw) {
  final String s = raw.trim().toLowerCase();
  final int at = s.lastIndexOf('@');
  if (at < 1 ||
      at == s.length - 1 ||
      s.length > 320 ||
      RegExp(r'[\s,;<>]').hasMatch(s)) {
    return null;
  }
  if (!s.substring(at + 1).contains('.')) {
    return null;
  }
  return s;
}

bool _isDigit(int code) => code >= 0x30 && code <= 0x39;

/// E.164 from what people type or store: separators ignored, "00" means
/// "+", a number without a country code takes the region's after any trunk
/// "0"; Indian national numbers must be 10 digits starting 6-9. Null when
/// the number cannot be read (it is then skipped, never sent).
String? normalizePhone(String raw, String? region) {
  final String s = raw.trim();
  if (s.isEmpty) {
    return null;
  }
  bool plus = false;
  final StringBuffer buffer = StringBuffer();
  for (int i = 0; i < s.length; i++) {
    final int code = s.codeUnitAt(i);
    if (_isDigit(code)) {
      buffer.writeCharCode(code);
    } else if (code == 0x2B && i == 0) {
      plus = true;
    } else if (!' -.() '.contains(s[i])) {
      return null;
    }
  }
  String digits = buffer.toString();
  if (!plus && digits.startsWith('00')) {
    plus = true;
    digits = digits.substring(2);
  }
  if (!plus) {
    final String cc = callingCode(region);
    String national = digits.replaceFirst(RegExp(r'^0+'), '');
    if (cc == '91') {
      if (national.length == 12 &&
          national.startsWith('91') &&
          national.codeUnitAt(2) >= 0x36) {
        national = national.substring(2);
      }
      if (national.length != 10 || national.codeUnitAt(0) < 0x36) {
        return null;
      }
    } else if (national.length < 6) {
      return null;
    }
    digits = cc + national;
  }
  if (digits.length < 8 || digits.length > 15 || digits.startsWith('0')) {
    return null;
  }
  return '+$digits';
}

/// One raw value as an email or a phone number, or null when unreadable.
NormalizedContact? normalizeContact(String raw, String? region) {
  final String token = raw.trim();
  if (token.isEmpty) {
    return null;
  }
  if (token.contains('@')) {
    final String? email = normalizeEmail(token);
    return email == null ? null : NormalizedContact(ContactKind.email, email);
  }
  final String? phone = normalizePhone(token, region);
  return phone == null ? null : NormalizedContact(ContactKind.phone, phone);
}

/// Removes duplicates by value, keeping the first occurrence.
List<NormalizedContact> dedupeContacts(Iterable<NormalizedContact> contacts) {
  final Set<String> seen = <String>{};
  return <NormalizedContact>[
    for (final NormalizedContact c in contacts)
      if (seen.add(c.value)) c,
  ];
}

/// SHA-256 of a UTF-8 string as lowercase hex.
String sha256Hex(String value) => sha256.convert(utf8.encode(value)).toString();

/// The hashes to send: distinct values, hashed, capped at [contactHashLimit].
List<String> hashContacts(Iterable<NormalizedContact> contacts) =>
    dedupeContacts(contacts)
        .take(contactHashLimit)
        .map((NormalizedContact c) => sha256Hex(c.value))
        .toList(growable: false);
