import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/share_handlers.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/share/share_intents.dart';
import 'package:montra_mobile/core/share/shared_link.dart';

import '../../helpers/finance_fakes.dart';

/// Shared text handed over by a fake platform side.
class FakeShareIntents implements ShareIntents {
  final List<String> pending = <String>[];
  final StreamController<void> _arrivals = StreamController<void>.broadcast();

  @override
  Future<String?> take() async => pending.isEmpty ? null : pending.removeAt(0);

  @override
  Stream<void> get arrivals => _arrivals.stream;

  /// A share arrives while the app runs.
  void share(String text) {
    pending.add(text);
    _arrivals.add(null);
  }
}

class _SignedOutController extends AuthController {
  @override
  AuthState build() => const SignedOut();
}

void main() {
  group('firstHttpsLink', () {
    test('finds the first https link in shared text', () {
      expect(
        firstHttpsLink('Look at this: https://shop.example/p/42?ref=app.'),
        'https://shop.example/p/42?ref=app',
      );
      expect(
        firstHttpsLink('(https://a.example/x) and https://b.example/y'),
        'https://a.example/x',
      );
      expect(
        firstHttpsLink('HTTPS://Shop.Example/Item'),
        'HTTPS://Shop.Example/Item',
      );
      expect(
        firstHttpsLink('“https://shop.example/q”'),
        'https://shop.example/q',
      );
    });

    test('ignores http, other schemes and links with credentials', () {
      expect(firstHttpsLink('http://shop.example/p/1'), isNull);
      expect(firstHttpsLink('ftp://x.example https://'), isNull);
      expect(firstHttpsLink('javascript:alert(1)'), isNull);
      expect(firstHttpsLink('https://user:pass@shop.example/p'), isNull);
      expect(
        firstHttpsLink('https://user:pw@a.example/p then https://b.example/q'),
        'https://b.example/q',
      );
      expect(firstHttpsLink('no link here'), isNull);
      expect(firstHttpsLink(''), isNull);
      expect(firstHttpsLink(null), isNull);
    });

    test('refuses links longer than the API accepts', () {
      final String long = 'https://shop.example/${'a' * 2100}';
      expect(firstHttpsLink(long), isNull);
      expect(normalizeHttpsLink('https://shop.example/ok'), isNotNull);
      expect(
        normalizeHttpsLink(' https://shop.example/ok '),
        'https://shop.example/ok',
      );
      expect(normalizeHttpsLink('https://a b.example'), isNull);
    });
  });

  test('shared text routes to Think Twice → Add with the link only', () {
    final String? route = sharedTextRoute(
      'Shared from Shop: Great phone https://shop.example/p/42?x=1&y=2',
    );
    final Uri uri = Uri.parse(route!);
    expect(uri.path, '/think-twice/new');
    expect(uri.queryParameters, <String, String>{
      'link': 'https://shop.example/p/42?x=1&y=2',
    });
    expect(sharedTextRoute('just words'), isNull);
    expect(sharedTextRoute('http://insecure.example'), isNull);
  });

  test(
    'the Android channel hands over text once and tolerates no plugin',
    () async {
      TestWidgetsFlutterBinding.ensureInitialized();
      const MethodChannel channel = MethodChannel('test/share');
      final List<String> calls = <String>[];
      String? pending = 'https://shop.example/p';
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, (MethodCall call) async {
            calls.add(call.method);
            final String? text = pending;
            pending = null;
            return text;
          });
      final ChannelShareIntents intents = ChannelShareIntents(channel: channel);
      expect(await intents.take(), 'https://shop.example/p');
      expect(await intents.take(), isNull);
      expect(calls, <String>['takeSharedText', 'takeSharedText']);
      intents.dispose();
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, null);

      final ChannelShareIntents none = ChannelShareIntents(
        channel: const MethodChannel('test/missing'),
      );
      expect(await none.take(), isNull);
      none.dispose();
    },
  );

  group('ShareHandlers', () {
    Future<GoRouter> pump(
      WidgetTester tester,
      FakeShareIntents intents, {
      bool signedIn = true,
    }) async {
      final GoRouter router = GoRouter(
        initialLocation: '/home',
        routes: <RouteBase>[
          GoRoute(
            path: '/home',
            builder: (BuildContext context, GoRouterState state) =>
                const Scaffold(body: Text('Home')),
          ),
          GoRoute(
            path: '/think-twice/new',
            builder: (BuildContext context, GoRouterState state) => Scaffold(
              body: Text('Add ${state.uri.queryParameters['link']}'),
            ),
          ),
        ],
      );
      await tester.pumpWidget(
        ProviderScope(
          overrides: <Override>[
            shareIntentsProvider.overrideWithValue(intents),
            if (signedIn)
              ...signedInOverrides()
            else
              authControllerProvider.overrideWith(_SignedOutController.new),
          ],
          child: MaterialApp.router(
            theme: AppTheme.light(),
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            routerConfig: router,
            builder: (BuildContext context, Widget? child) => ShareHandlers(
              router: router,
              child: child ?? const SizedBox.shrink(),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      return router;
    }

    testWidgets('a share that launched the app opens Add with the link', (
      WidgetTester tester,
    ) async {
      final FakeShareIntents intents = FakeShareIntents()
        ..pending.add('Check https://shop.example/p/42 now');
      final GoRouter router = await pump(tester, intents);
      expect(
        router.state.uri.toString(),
        '/think-twice/new?link=https%3A%2F%2Fshop.example%2Fp%2F42',
      );
      expect(find.text('Add https://shop.example/p/42'), findsOneWidget);
    });

    testWidgets('a share while running is pushed; text without a link is '
        'ignored with a note', (WidgetTester tester) async {
      final FakeShareIntents intents = FakeShareIntents();
      final GoRouter router = await pump(tester, intents);
      expect(router.state.uri.path, '/home');

      intents.share('nothing to see');
      await tester.pumpAndSettle();
      expect(router.state.uri.path, '/home');
      expect(
        find.text('There was no https link in what you shared.'),
        findsOneWidget,
      );

      intents.share('https://shop.example/x');
      await tester.pumpAndSettle();
      expect(router.state.uri.path, '/think-twice/new');
      expect(router.canPop(), isTrue);
    });

    testWidgets('signed out, the router is sent to Add (the auth guard keeps '
        'it as next)', (WidgetTester tester) async {
      final FakeShareIntents intents = FakeShareIntents()
        ..pending.add('https://shop.example/y');
      final GoRouter router = await pump(tester, intents, signedIn: false);
      expect(router.state.uri.path, '/think-twice/new');
      expect(router.canPop(), isFalse);
    });
  });
}
