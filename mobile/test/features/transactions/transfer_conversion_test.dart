import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations_en.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations_hi.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/transactions/application/transfer_conversion_providers.dart';
import 'package:montra_mobile/features/transactions/data/transactions_api.dart';
import 'package:montra_mobile/features/transactions/domain/transfer_conversion_display.dart';
import 'package:montra_mobile/features/transactions/presentation/transfer_conversion_screens.dart';

import '../../helpers/fakes.dart';
import '../../helpers/finance_fakes.dart';
import '../../helpers/transfer_conversion_fakes.dart';

/// Convert to transfer: request shapes against the contract, paging,
/// dismissal, finance refresh and the localized refusals.
void main() {
  setUpAll(() {
    registerFinanceFallbacks();
    registerFallbackValue(
      const ConvertTransferInput(
        fromTransactionId: 'a',
        fromVersion: 1,
        toTransactionId: 'b',
        toVersion: 1,
      ),
    );
  });

  group('TransactionsApi', () {
    late FakeHttpAdapter adapter;
    late TransactionsApi api;

    setUp(() {
      adapter = FakeHttpAdapter((RequestOptions o) async {
        final String path = o.uri.path;
        if (path.endsWith('/transfer-suggestions') ||
            path.endsWith('/transfer-counterparts')) {
          return jsonResponse(200, <String, Object?>{
            'data': <Object?>[suggestionJson()],
            'meta': <String, Object?>{
              'request_id': 'r',
              'timestamp': '2026-11-17T06:00:00Z',
              'next_cursor': 'c2',
              'has_more': true,
            },
          });
        }
        if (path.endsWith('/dismissals')) {
          return jsonResponse(
            201,
            envelope(<String, Object?>{
              'from_transaction_id': 'tx-out',
              'to_transaction_id': 'tx-in',
              'dismissed_at': '2026-11-17T06:00:00Z',
            }),
          );
        }
        if (path.endsWith('/undo-conversion')) {
          return jsonResponse(
            200,
            envelope(conversionJson(status: 'undone', transfer: 'unconverted')),
          );
        }
        return jsonResponse(201, envelope(conversionJson()));
      });
      api = TransactionsApi(
        ApiClient(
          createApiDio(testConfig, adapter: adapter, enableLogging: false),
        ),
      );
    });

    test('suggestions page with a cursor and an account filter', () async {
      final CursorPage<TransferPairSuggestion> first = await api
          .transferSuggestions();
      await api.transferSuggestions(accountId: 'acc-1', cursor: 'c2');
      expect(first.items.single.from.transactionId, 'tx-out');
      expect(
        first.items.single.reasonCodes,
        contains(TransferPairSuggestionReasonCodesItem.oneDayApart),
      );
      expect(first.nextCursor, 'c2');
      expect(
        adapter.requests[0].uri.path,
        '/api/v1/transactions/transfer-suggestions',
      );
      expect(adapter.requests[0].uri.queryParameters, <String, String>{
        'limit': '${TransactionsApi.suggestionsPageSize}',
      });
      expect(adapter.requests[1].uri.queryParameters, <String, String>{
        'account_id': 'acc-1',
        'cursor': 'c2',
        'limit': '${TransactionsApi.suggestionsPageSize}',
      });
    });

    test('convert sends the Idempotency-Key, both versions and the '
        'origin; undo, dismiss and counterparts hit their paths', () async {
      final TransferConversionDto c = await api.convertToTransfer(
        TransferConversionActions.inputFor(
          suggestion(),
          origin: ConvertTransferInputOrigin.suggestion,
        ),
        key: 'key-12345678',
      );
      expect(c.transfer.conversionId, 'conv-1');
      final RequestOptions convert = adapter.requests.last;
      expect(convert.method, 'POST');
      expect(convert.uri.path, '/api/v1/transactions/transfers/convert');
      expect(convert.headers['Idempotency-Key'], 'key-12345678');
      expect(convert.data, <String, Object?>{
        'from_transaction_id': 'tx-out',
        'from_version': 3,
        'origin': 'suggestion',
        'to_transaction_id': 'tx-in',
        'to_version': 2,
      });

      final TransferConversionDto undone = await api.undoConversion('tr-1');
      expect(undone.status, TransferConversionDtoStatus.undone);
      expect(undone.transfer.status, TransferDtoStatus.unconverted);
      expect(
        adapter.requests.last.uri.path,
        '/api/v1/transactions/transfers/tr-1/undo-conversion',
      );
      expect(adapter.requests.last.headers['Idempotency-Key'], isNull);

      await api.dismissTransferPair(
        fromTransactionId: 'tx-out',
        toTransactionId: 'tx-in',
      );
      expect(adapter.requests.last.data, <String, Object?>{
        'from_transaction_id': 'tx-out',
        'to_transaction_id': 'tx-in',
      });

      final List<TransferPairSuggestion> cps = await api.transferCounterparts(
        'tx-out',
      );
      expect(cps, hasLength(1));
      expect(
        adapter.requests.last.uri.path,
        '/api/v1/transactions/tx-out/transfer-counterparts',
      );
    });

    test('a refused pair keeps its code and reason', () async {
      adapter.handler = (RequestOptions o) async => jsonResponse(
        422,
        errorBody(
          ErrorObjectCode.domainRuleViolation,
          details: <Map<String, Object?>>[
            <String, Object?>{
              'code': 'transfer_pair_ineligible',
              'message': 'These transactions cannot become a transfer.',
              'params': <String, String>{
                'reason': 'has_linked_refunds',
                'side': 'from',
              },
            },
          ],
        ),
      );
      final ApiException error = await api
          .transferCounterparts('tx-out')
          .then<ApiException>(
            (_) => fail('expected a refusal'),
            onError: (Object e) => e as ApiException,
          );
      expect(
        transferConversionError(AppLocalizationsEn(), error),
        'This transaction has refunds or reimbursements linked to it.',
      );
    });
  });

  group('providers', () {
    late MockTransactionsApi api;
    late ProviderContainer container;

    setUp(() {
      api = MockTransactionsApi();
      container = ProviderContainer(
        retry: (int retryCount, Object error) => null,
        overrides: <Override>[
          transactionsApiProvider.overrideWithValue(api),
          ...signedInOverrides(),
        ],
      );
      addTearDown(container.dispose);
    });

    Future<TransferSuggestionsState> load() async {
      final ProviderSubscription<AsyncValue<TransferSuggestionsState>> sub =
          container.listen(transferSuggestionsProvider, (_, _) {});
      addTearDown(sub.close);
      return container.read(transferSuggestionsProvider.future);
    }

    test('pages without duplicates and dismissal removes the pair', () async {
      when(() => api.transferSuggestions()).thenAnswer(
        (_) async => CursorPage<TransferPairSuggestion>(
          <TransferPairSuggestion>[suggestion()],
          'c2',
        ),
      );
      when(() => api.transferSuggestions(cursor: 'c2')).thenAnswer(
        (_) async =>
            CursorPage<TransferPairSuggestion>(<TransferPairSuggestion>[
              suggestion(),
              suggestion(from: 'tx-out-2', to: 'tx-in-2'),
            ], null),
      );
      when(
        () => api.dismissTransferPair(
          fromTransactionId: 'tx-out',
          toTransactionId: 'tx-in',
        ),
      ).thenAnswer(
        (_) async => TransferPairDismissalDto.fromJson(<String, Object?>{
          'from_transaction_id': 'tx-out',
          'to_transaction_id': 'tx-in',
          'dismissed_at': '2026-11-17T06:00:00Z',
        }),
      );
      expect((await load()).hasMore, isTrue);
      final TransferSuggestionsController c = container.read(
        transferSuggestionsProvider.notifier,
      );
      await c.loadMore();
      TransferSuggestionsState s = container
          .read(transferSuggestionsProvider)
          .requireValue;
      expect(s.items.map(suggestionKey), <String>[
        'tx-out:tx-in',
        'tx-out-2:tx-in-2',
      ]);
      expect(s.hasMore, isFalse);
      final int revision = container.read(financeRevisionProvider);
      await c.dismiss(s.items.first);
      s = container.read(transferSuggestionsProvider).requireValue;
      expect(s.items.map(suggestionKey), <String>['tx-out-2:tx-in-2']);
      // Dismissing changes no figure: nothing is re-read.
      expect(container.read(financeRevisionProvider), revision);
    });

    test('convert and undo refresh every finance view', () async {
      when(() => api.convertToTransfer(any(), key: any(named: 'key')))
          .thenAnswer(
            (_) async => TransferConversionDto.fromJson(conversionJson()),
          );
      when(() => api.undoConversion('tr-1')).thenAnswer(
        (_) async => TransferConversionDto.fromJson(
          conversionJson(status: 'undone', transfer: 'unconverted'),
        ),
      );
      final TransferConversionActions actions = container.read(
        transferConversionActionsProvider,
      );
      final int before = container.read(financeRevisionProvider);
      await actions.convert(
        TransferConversionActions.inputFor(
          suggestion(),
          origin: ConvertTransferInputOrigin.manual,
        ),
        key: 'key-12345678',
      );
      await actions.undo('tr-1');
      expect(container.read(financeRevisionProvider), before + 2);
      final ConvertTransferInput sent =
          verify(() => api.convertToTransfer(captureAny(), key: 'key-12345678'))
                  .captured
                  .single
              as ConvertTransferInput;
      expect(sent.origin, ConvertTransferInputOrigin.manual);
      expect(sent.fromVersion, 3);
      expect(sent.toVersion, 2);
    });
  });

  group('display', () {
    test('confidence is read from its decimal digits', () {
      expect(confidencePercent('0.880'), 88);
      expect(confidencePercent('0.990'), 99);
      expect(confidencePercent('1.000'), 100);
      expect(confidencePercent('0.5'), 50);
      expect(confidencePercent('x'), 0);
    });

    test('every reason and refusal is localized in English and Hindi', () {
      for (final AppLocalizationsEn l10n in <AppLocalizationsEn>[
        AppLocalizationsEn(),
      ]) {
        for (final TransferPairSuggestionReasonCodesItem code
            in TransferPairSuggestionReasonCodesItem.values) {
          if (code != TransferPairSuggestionReasonCodesItem.unrecognized) {
            expect(transferReasonLabel(l10n, code), isNotEmpty);
          }
        }
      }
      for (final String reason in <String>[
        'voided',
        'not_posted',
        'already_transfer',
        'type_not_convertible',
        'wrong_direction',
        'group_linked',
        'has_linked_refunds',
        'subscription_linked',
        'goal_linked',
        'recurring_linked',
        'account_inactive',
        'dates_too_far_apart',
      ]) {
        final String? en = transferIneligibleReason(
          AppLocalizationsEn(),
          reason,
        );
        final String? hi = transferIneligibleReason(
          AppLocalizationsHi(),
          reason,
        );
        expect(en, isNotNull, reason: reason);
        expect(hi, isNot(en), reason: reason);
      }
      for (final String code in <String>[
        'transfer_pair_ineligible',
        'transfer_pair_currency_mismatch',
        'transfer_pair_amount_mismatch',
        'same_account',
        'transfer_voided',
        'transfer_not_converted',
        'transfer_unconverted',
      ]) {
        expect(
          transferConversionDetailMessage(
            AppLocalizationsHi(),
            Detail(code: code, message: 'x'),
          ),
          isNotNull,
          reason: code,
        );
      }
      expect(
        transferConversionDetailMessage(
          AppLocalizationsEn(),
          const Detail(code: 'other', message: 'x'),
        ),
        isNull,
      );
      // An unknown reason code falls back to the server's English text.
      final TransferPairSuggestion s = TransferPairSuggestion.fromJson(
        <String, Object?>{
          ...suggestionJson(),
          'reason_codes': <String>['same_date', 'brand_new_reason'],
          'reasons': <String>['Same date', 'Something new'],
        },
      );
      expect(transferReasons(AppLocalizationsEn(), s), <String>[
        'Same date',
        'Something new',
      ]);
    });
  });
}
