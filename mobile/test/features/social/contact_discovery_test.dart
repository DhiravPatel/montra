import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/groups/data/groups_api.dart';
import 'package:montra_mobile/features/people/data/people_api.dart';
import 'package:montra_mobile/features/privacy/data/privacy_api.dart';
import 'package:montra_mobile/features/social/data/contacts_source.dart';
import 'package:montra_mobile/features/social/data/social_api.dart';
import 'package:montra_mobile/features/social/domain/contact_hashing.dart';

import '../../helpers/people_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/social_fakes.dart';
import '../../helpers/support_fakes.dart';

/// An address book that answers as the test says; nothing is read from the
/// device.
class FakeContactsSource implements ContactsSource {
  FakeContactsSource({
    this.access = ContactsAccess.granted,
    this.contacts = const <NormalizedContact>[],
    this.skipped = 0,
  });

  ContactsAccess access;
  List<NormalizedContact> contacts;
  int skipped;
  int accessRequests = 0;
  int reads = 0;
  int settingsOpened = 0;

  @override
  Future<ContactsAccess> requestAccess() async {
    accessRequests++;
    return access;
  }

  @override
  Future<({List<NormalizedContact> contacts, int skipped})> read(
    String? region,
  ) async {
    reads++;
    return (contacts: contacts, skipped: skipped);
  }

  @override
  Future<void> openSettings() async {
    settingsOpened++;
  }
}

ContactDiscoveryDto discovery({
  bool available = true,
  bool consented = false,
  String? phone,
  List<String> findableBy = const <String>[],
  int remaining = 5,
}) => ContactDiscoveryDto.fromJson(<String, Object?>{
  'available': available,
  'consented': consented,
  'consent_version': '2026-11-16',
  'phone_number': ?phone,
  'findable_by': findableBy,
  'max_hashes': 500,
  'daily_limit': 5,
  'remaining_today': remaining,
});

ContactMatchDto match({String matchedBy = 'phone'}) =>
    ContactMatchDto.fromJson(<String, Object?>{
      ...profileJson(id: 'u-meera', name: 'Meera Shah', connection: 'none'),
      'matched_by': matchedBy,
    });

void main() {
  late MockSocialApi social;
  late MockGroupsApi groups;
  late MockPeopleApi people;
  late MockPrivacyApi privacy;
  late FakeContactsSource contacts;

  setUpAll(() {
    registerSocialFallbacks();
    registerFallbackValue(MeConsentsGrantRequestConsentType.contactsDiscovery);
  });

  setUp(() {
    social = MockSocialApi();
    groups = MockGroupsApi();
    people = MockPeopleApi();
    privacy = MockPrivacyApi();
    contacts = FakeContactsSource();
    stubSocialReads(social);
    stubGroupReads(groups);
    stubPeople(people);
    when(() => privacy.legal()).thenAnswer(
      (_) async => LegalDto.fromJson(<String, Object?>{
        'terms_version': '2026-11-01',
        'privacy_version': '2026-11-01',
        'consents': <Object?>[
          <String, Object?>{
            'type': 'contacts_discovery',
            'version': '2026-11-16',
            'required': false,
          },
        ],
      }),
    );
    when(() => privacy.consents()).thenAnswer((_) async => <ConsentDto>[]);
  });

  List<Override> overrides() => <Override>[
    socialApiProvider.overrideWithValue(social),
    groupsApiProvider.overrideWithValue(groups),
    peopleApiProvider.overrideWithValue(people),
    privacyApiProvider.overrideWithValue(privacy),
    contactsSourceProvider.overrideWithValue(contacts),
  ];

  Future<void> pump(WidgetTester tester) async {
    final ({Widget app, dynamic router}) r = routedApp(
      '/friends?tab=find',
      overrides: overrides(),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
  }

  Future<void> tapText(WidgetTester tester, String text) async {
    await tester.ensureVisible(find.text(text).last);
    await tester.tap(find.text(text).last);
    await tester.pumpAndSettle();
  }

  group('Find friends from your contacts', () {
    testWidgets('states the scheme; the consent is needed first and is '
        'granted at the current version', (WidgetTester tester) async {
      when(() => social.contactDiscovery())
          .thenAnswer((_) async => discovery());
      when(() => privacy.grant(any(), any())).thenAnswer(
        (_) async => ConsentDto.fromJson(<String, Object?>{
          'id': 'c1',
          'consent_type': 'contacts_discovery',
          'version': '2026-11-16',
          'granted_at': '2026-11-16T09:00:00Z',
        }),
      );
      await pump(tester);

      expect(find.text('Find friends from your contacts'), findsOneWidget);
      expect(
        find.textContaining('turned into a fingerprint (a SHA-256 hash)'),
        findsOneWidget,
      );
      expect(find.textContaining('Matching works both ways'), findsOneWidget);
      expect(
        find.textContaining('fingerprints are deleted at once'),
        findsOneWidget,
      );
      expect(
        find.text('Nobody can find you by contact right now.'),
        findsOneWidget,
      );
      expect(
        find.text('Turn on contact discovery above to search your contacts.'),
        findsOneWidget,
      );
      // Nothing was asked of the address book before consent.
      expect(contacts.accessRequests, 0);

      await tester.ensureVisible(find.byType(SwitchListTile).last);
      await tester.tap(find.byType(SwitchListTile).last);
      await tester.pumpAndSettle();
      verify(
        () => privacy.grant(
          MeConsentsGrantRequestConsentType.contactsDiscovery,
          '2026-11-16',
        ),
      ).called(1);
      expect(find.textContaining('Contact discovery is on.'), findsOneWidget);
    });

    testWidgets('asks for the permission only on Find, hashes on the device, '
        'sends only hashes and shows matches', (WidgetTester tester) async {
      when(() => social.contactDiscovery()).thenAnswer(
        (_) async => discovery(
          consented: true,
          findableBy: <String>['email'],
          remaining: 4,
        ),
      );
      when(() => social.matchContacts(any()))
          .thenAnswer((_) async => <ContactMatchDto>[match()]);
      contacts.contacts = const <NormalizedContact>[
        NormalizedContact(ContactKind.email, 'asha@example.com'),
        NormalizedContact(ContactKind.phone, '+919876543210'),
      ];
      contacts.skipped = 1;
      await pump(tester);

      expect(find.text('People can find you by: email.'), findsOneWidget);
      expect(find.text('You can run this 4 more times today.'), findsOneWidget);
      expect(contacts.accessRequests, 0);

      await tapText(tester, 'Find friends from contacts');
      expect(contacts.accessRequests, 1);
      expect(contacts.reads, 1);
      final List<String> sent =
          verify(() => social.matchContacts(captureAny())).captured.single
              as List<String>;
      expect(sent, <String>[
        'ea4e36a829983d27e865b649cd10fcb61f2f1bcd857b47ab709e7adbe941ab68',
        'f3a47ce5ce3d4ca8ad15225a245b2759022f79489f5c62719b8c9490f7aab90e',
      ]);
      expect(sent.join(), isNot(contains('example.com')));
      expect(find.text('Meera Shah'), findsOneWidget);
      expect(find.textContaining('Matched by phone number'), findsOneWidget);
      expect(find.textContaining('Compared 2 fingerprints.'), findsOneWidget);
      expect(find.textContaining('1 entry could not be read'), findsOneWidget);
      expect(
        find.text(
          'Nobody is told that they matched unless you send them a request.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('a refused permission is explained and nothing is sent', (
      WidgetTester tester,
    ) async {
      when(() => social.contactDiscovery()).thenAnswer(
        (_) async => discovery(consented: true, findableBy: <String>['email']),
      );
      contacts.access = ContactsAccess.permanentlyDenied;
      await pump(tester);

      await tapText(tester, 'Find friends from contacts');
      expect(find.text('Contacts access was not allowed'), findsOneWidget);
      verifyNever(() => social.matchContacts(any()));
      expect(contacts.reads, 0);
      await tapText(tester, 'Open settings');
      expect(contacts.settingsOpened, 1);
    });

    testWidgets('the server can have the feature off', (
      WidgetTester tester,
    ) async {
      when(() => social.contactDiscovery())
          .thenAnswer((_) async => discovery(available: false));
      await pump(tester);
      expect(
        find.textContaining('not available on this Montra server'),
        findsOneWidget,
      );
      expect(find.byType(SwitchListTile), findsNothing);
    });
  });
}
