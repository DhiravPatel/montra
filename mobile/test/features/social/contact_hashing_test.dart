import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/features/social/domain/contact_hashing.dart';

void main() {
  group('contact normalization (mirrors backend/internal/domain/contact)', () {
    test('emails are lowercased and trimmed; anything else is refused', () {
      expect(normalizeEmail('  Asha.R@Example.COM '), 'asha.r@example.com');
      expect(normalizeEmail('x@y.z'), 'x@y.z');
      for (final String bad in <String>[
        'nope',
        '@example.com',
        'a@b',
        'a b@example.com',
      ]) {
        expect(normalizeEmail(bad), isNull, reason: bad);
      }
    });

    test(
      'numbers become E.164 using the account country, India by default',
      () {
        expect(normalizePhone('98765 43210', 'IN'), '+919876543210');
        expect(normalizePhone('098765-43210', 'IN'), '+919876543210');
        expect(normalizePhone('+91 98765 43210', null), '+919876543210');
        expect(normalizePhone('0091 9876543210', 'IN'), '+919876543210');
        expect(normalizePhone('91 9876543210', 'IN'), '+919876543210');
        expect(normalizePhone('(415) 555-2671', 'US'), '+14155552671');
        expect(normalizePhone('07911 123456', 'GB'), '+447911123456');
        expect(normalizePhone('98765 43210', null), '+919876543210');
        expect(normalizePhone('98765 43210', 'XX'), '+919876543210');
        for (final String bad in <String>[
          '12345',
          '5876543210',
          '98765 43210 x12',
          '+0123456789',
          '',
          'call me',
        ]) {
          expect(normalizePhone(bad, 'IN'), isNull, reason: bad);
        }
        expect(callingCode('gb'), '44');
        expect(callingCode(null), '91');
      },
    );

    test(
      'a raw value is read as email or phone and duplicates are dropped',
      () {
        expect(
          normalizeContact(' Asha@Example.com ', 'IN'),
          const NormalizedContact(ContactKind.email, 'asha@example.com'),
        );
        expect(
          normalizeContact('98765 43210', 'IN'),
          const NormalizedContact(ContactKind.phone, '+919876543210'),
        );
        expect(normalizeContact('Ben', 'IN'), isNull);
        expect(
          dedupeContacts(const <NormalizedContact>[
            NormalizedContact(ContactKind.phone, '+919876543210'),
            NormalizedContact(ContactKind.phone, '+919876543210'),
            NormalizedContact(ContactKind.email, 'a@b.co'),
          ]),
          hasLength(2),
        );
      },
    );
  });

  group('hashing', () {
    test('is SHA-256 of the normalized value (backend test vectors)', () {
      expect(
        sha256Hex('asha@example.com'),
        'ea4e36a829983d27e865b649cd10fcb61f2f1bcd857b47ab709e7adbe941ab68',
      );
      expect(
        sha256Hex('+919876543210'),
        'f3a47ce5ce3d4ca8ad15225a245b2759022f79489f5c62719b8c9490f7aab90e',
      );
    });

    test('sends distinct hashes only and never more than the cap', () {
      final List<NormalizedContact> many = <NormalizedContact>[
        for (int i = 0; i < contactHashLimit + 20; i++)
          NormalizedContact(
            ContactKind.phone,
            '+9198765${i.toString().padLeft(5, '0')}',
          ),
      ];
      final List<String> hashes = hashContacts(<NormalizedContact>[
        ...many,
        many.first,
      ]);
      expect(hashes, hasLength(contactHashLimit));
      expect(hashes.toSet(), hasLength(contactHashLimit));
      expect(hashes.first, matches(RegExp(r'^[0-9a-f]{64}$')));
    });
  });
}
