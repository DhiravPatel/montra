import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/core/analytics/product_analytics.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';

import '../../helpers/test_app.dart';

void main() {
  testWidgets('the full-page error state reports its code once, never the '
      'message', (WidgetTester tester) async {
    final ProductAnalytics analytics = ProductAnalytics(
      send: (AnalyticsBatchInput b) async {},
      clientVersion: '1.0.0+1',
    )..setEnabled(true);
    final List<Override> overrides = <Override>[
      productAnalyticsProvider.overrideWithValue(analytics),
    ];
    Widget view(Object error) => testApp(
      Scaffold(
        body: ErrorStateView(error: error, onRetry: () {}),
      ),
      overrides: overrides,
    );

    const ApiException offline = ApiException(kind: ApiErrorKind.network);
    await tester.pumpWidget(view(offline));
    await tester.pumpWidget(view(offline));
    await tester.pumpAndSettle();
    const ApiException missing = ApiException(
      kind: ApiErrorKind.server,
      code: ErrorObjectCode.notFound,
      statusCode: 404,
      message: 'Budget "Goa trip" not found',
    );
    await tester.pumpWidget(view(missing));
    await tester.pumpAndSettle();

    expect(
      analytics.pending.map((AnalyticsEventInput e) => e.toJson()),
      <Map<String, Object?>>[
        <String, Object?>{'name': 'error_shown', 'code': 'NETWORK_ERROR'},
        <String, Object?>{'name': 'error_shown', 'code': 'NOT_FOUND'},
      ],
    );
    analytics.setEnabled(false);
  });

  testWidgets('nothing is reported while opted out', (
    WidgetTester tester,
  ) async {
    final ProductAnalytics analytics = ProductAnalytics(
      send: (AnalyticsBatchInput b) async {},
      clientVersion: '1.0.0+1',
    );
    await tester.pumpWidget(
      testApp(
        Scaffold(
          body: ErrorStateView(
            error: const ApiException(kind: ApiErrorKind.network),
            onRetry: () {},
          ),
        ),
        overrides: <Override>[
          productAnalyticsProvider.overrideWithValue(analytics),
        ],
      ),
    );
    expect(analytics.pending, isEmpty);
  });
}
