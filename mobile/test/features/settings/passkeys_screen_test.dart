import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/settings/data/account_security_api.dart';
import 'package:montra_mobile/features/settings/presentation/passkeys_screen.dart';

import '../../helpers/test_app.dart';

class MockAccountSecurityApi extends Mock implements AccountSecurityApi {}

final DateTime now = DateTime.utc(2026, 11, 16, 10);

PasskeyDto passkey({
  String id = 'pk-1',
  String nickname = 'Work laptop',
  bool synced = true,
  String? lastUsedAt = '2026-11-16T09:00:00Z',
}) => PasskeyDto.fromJson(<String, Object?>{
  'id': id,
  'nickname': nickname,
  'transports': <String>['internal'],
  'backup_eligible': synced,
  'created_at': '2026-11-01T09:00:00Z',
  'last_used_at': ?lastUsedAt,
});

void main() {
  late MockAccountSecurityApi api;

  setUp(() => api = MockAccountSecurityApi());

  Future<void> pump(WidgetTester tester) async {
    await tester.pumpWidget(
      testApp(
        PasskeysScreen(now: () => now),
        overrides: [accountSecurityApiProvider.overrideWithValue(api)],
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('lists passkeys with sync status and last use', (
    WidgetTester tester,
  ) async {
    when(() => api.listPasskeys()).thenAnswer(
      (Invocation _) async => <PasskeyDto>[
        passkey(),
        passkey(id: 'pk-2', nickname: 'Key', synced: false, lastUsedAt: null),
      ],
    );
    await pump(tester);

    expect(find.text('Work laptop'), findsOneWidget);
    expect(find.text('Syncs across your devices'), findsOneWidget);
    expect(find.text('Key'), findsOneWidget);
    expect(find.text('This device only'), findsOneWidget);
    expect(find.textContaining('Not used yet'), findsOneWidget);
    await expectLater(tester, meetsGuideline(textContrastGuideline));
    await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
  });

  testWidgets('shows where to add a passkey when there are none', (
    WidgetTester tester,
  ) async {
    when(() => api.listPasskeys())
        .thenAnswer((Invocation _) async => <PasskeyDto>[]);
    await pump(tester);
    expect(find.text("You haven't added any passkeys yet."), findsOneWidget);
  });

  testWidgets('renames a passkey', (WidgetTester tester) async {
    List<PasskeyDto> current = <PasskeyDto>[passkey()];
    when(() => api.listPasskeys()).thenAnswer((Invocation _) async => current);
    when(() => api.renamePasskey('pk-1', 'Laptop'))
        .thenAnswer((Invocation _) async {
          current = <PasskeyDto>[passkey(nickname: 'Laptop')];
          return current.first;
        });
    await pump(tester);

    await tester.tap(find.byIcon(Icons.more_vert));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('passkey.rename.pk-1')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const Key('passkey.name')), '   ');
    await tester.tap(find.widgetWithText(FilledButton, 'Rename'));
    await tester.pumpAndSettle();
    expect(find.text('Give the passkey a name.'), findsOneWidget);

    await tester.enterText(find.byKey(const Key('passkey.name')), 'Laptop');
    await tester.tap(find.widgetWithText(FilledButton, 'Rename'));
    await tester.pumpAndSettle();
    verify(() => api.renamePasskey('pk-1', 'Laptop')).called(1);
    expect(find.text('Laptop'), findsOneWidget);
    expect(find.text('Passkey renamed.'), findsOneWidget);
  });

  testWidgets(
    'removes a passkey after confirming, and explains the last-method refusal',
    (WidgetTester tester) async {
      List<PasskeyDto> current = <PasskeyDto>[passkey()];
      int attempts = 0;
      when(() => api.listPasskeys())
          .thenAnswer((Invocation _) async => current);
      when(() => api.deletePasskey('pk-1')).thenAnswer((Invocation _) async {
        attempts++;
        if (attempts == 1) {
          throw const ApiException(
            kind: ApiErrorKind.server,
            code: ErrorObjectCode.conflict,
            statusCode: 409,
            details: <Detail>[
              Detail(
                message: 'Set a password first.',
                code: 'last_sign_in_method',
              ),
            ],
          );
        }
        current = <PasskeyDto>[];
      });
      await pump(tester);

      Future<void> removeOnce() async {
        await tester.tap(find.byIcon(Icons.more_vert));
        await tester.pumpAndSettle();
        await tester.tap(find.byKey(const Key('passkey.remove.pk-1')));
        await tester.pumpAndSettle();
        expect(find.text('Remove this passkey?'), findsOneWidget);
        await tester.tap(find.text('Remove passkey'));
        await tester.pumpAndSettle();
      }

      await removeOnce();
      expect(
        find.text(
          'This passkey is the only way to sign in to this account. Set a password first.',
        ),
        findsOneWidget,
      );
      await removeOnce();
      expect(find.text('Passkey removed.'), findsOneWidget);
      expect(find.text("You haven't added any passkeys yet."), findsOneWidget);
    },
  );
}
