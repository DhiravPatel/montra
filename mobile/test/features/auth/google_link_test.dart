import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/core/auth/google_flow.dart';
import 'package:montra_mobile/features/auth/domain/google_link.dart';

void main() {
  group('GoogleCallbackLink', () {
    test('parses the callback URL from either client origin', () {
      final GoogleCallbackLink? link = GoogleCallbackLink.parse(
        'https://app.montra.example/auth/google/callback?code=4%2Fabc&state=state-1234567890abcdef',
      );
      expect(
        link,
        const GoogleCallbackLink(
          code: '4/abc',
          state: 'state-1234567890abcdef',
        ),
      );
      expect(
        GoogleCallbackLink.parse(
          ' http://localhost:5173/auth/google/callback/?code=x\n&state=state-1234567890abcdef ',
        )?.code,
        'x',
      );
    });

    test('rejects other links and links without code or state', () {
      expect(GoogleCallbackLink.parse(''), isNull);
      expect(
        GoogleCallbackLink.parse('https://app.example/verify-email#token=abc'),
        isNull,
      );
      expect(
        GoogleCallbackLink.parse(
          'https://app.example/auth/google/callback?state=state-1234567890abcdef',
        ),
        isNull,
      );
      expect(
        GoogleCallbackLink.parse(
          'https://app.example/auth/google/callback?code=x&state=short',
        ),
        isNull,
      );
      // A cancelled consent comes back with an error and no code.
      expect(
        GoogleCallbackLink.parse(
          'https://app.example/auth/google/callback?error=access_denied&state=state-1234567890abcdef',
        ),
        isNull,
      );
    });

    test('never prints the code', () {
      const GoogleCallbackLink link = GoogleCallbackLink(
        code: 'secret-code',
        state: 'state-1234567890abcdef',
      );
      expect(link.toString(), isNot(contains('secret-code')));
    });
  });

  group('GoogleFlow', () {
    test('matches only its own state before it expires', () {
      final DateTime now = DateTime.utc(2026, 11, 16, 10);
      final GoogleFlow flow = GoogleFlow(
        state: 'state-1234567890abcdef',
        intent: GoogleIntent.signIn,
        expiresAt: now.add(const Duration(minutes: 10)),
      );
      expect(flow.matches('state-1234567890abcdef', now: now), isTrue);
      expect(flow.matches('other-state-1234567890', now: now), isFalse);
      expect(
        flow.matches(
          'state-1234567890abcdef',
          now: now.add(const Duration(minutes: 11)),
        ),
        isFalse,
      );
    });
  });
}
