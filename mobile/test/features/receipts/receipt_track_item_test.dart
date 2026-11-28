import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/features/receipts/data/receipts_api.dart';
import 'package:montra_mobile/features/things_i_own/data/things_i_own_api.dart';

import '../../helpers/files_fakes.dart';
import '../../helpers/finance_fakes.dart';
import '../../helpers/receipts_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/things_i_own_fakes.dart';

/// A receipt's "Track this item" opens the Things I Own form pre-filled
/// from it (its pages become the invoice).
void main() {
  setUpAll(() {
    registerFinanceFallbacks();
    registerReceiptFallbacks();
    registerFileFallbacks();
    registerThingsIOwnFallbacks();
  });

  testWidgets('a receipt offers "Track this item"', (
    WidgetTester tester,
  ) async {
    final MockReceiptsApi api = MockReceiptsApi();
    final MockFileDownloader downloader = MockFileDownloader();
    final MockThingsIOwnApi owned = MockThingsIOwnApi();
    when(() => api.get('rc-1')).thenAnswer((_) async => receiptView());
    when(() => downloader.download(any(), variant: any(named: 'variant')))
        .thenAnswer(
          (_) async => downloadedFile(name: 'r.png', mimeType: 'image/png'),
        );
    when(
      () => owned.prefill(
        transactionId: any(named: 'transactionId'),
        receiptId: 'rc-1',
        wishlistItemId: any(named: 'wishlistItemId'),
      ),
    ).thenAnswer((_) async => prefillFromTransaction());
    when(owned.rooms).thenAnswer((_) async => <String>[]);
    final ({Widget app, GoRouter router}) r = routedApp(
      '/receipts/rc-1',
      overrides: [
        receiptsApiProvider.overrideWithValue(api),
        fileDownloaderProvider.overrideWithValue(downloader),
        thingsIOwnApiProvider.overrideWithValue(owned),
      ],
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('More options'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Track this item'));
    await tester.pumpAndSettle();
    expect(locationOf(r.router), '/things-i-own/new?receipt_id=rc-1');
    expect(find.text('Track an item'), findsOneWidget);
  });
}
