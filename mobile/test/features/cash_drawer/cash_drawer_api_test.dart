import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';

import '../../helpers/cash_drawer_fakes.dart';
import '../../helpers/fakes.dart';

/// Request shapes of every Cash Drawer operation (method, path, query,
/// body and the Idempotency-Key of creates), answered with live-shaped JSON
/// that the generated models decode.
void main() {
  late FakeHttpAdapter adapter;
  late CashDrawerApi api;

  Map<String, Object?> drawerJson() => cashDrawer().toJson();
  Map<String, Object?> countJson() => cashCount().toJson();
  Map<String, Object?> boardJson() => cashBoard().toJson();

  Object? answer(RequestOptions o) {
    final String m = o.method;
    final String p = o.uri.path.replaceFirst('/api/v1', '');
    bool is_(String method, String pattern) =>
        m == method && RegExp('^$pattern\$').hasMatch(p);
    if (is_('GET', '/cash-drawer')) {
      return envelope(<Object?>[drawerJson()]);
    }
    if (is_('GET', '/cash-drawer/accounts/[^/]+') ||
        is_('PATCH', '/cash-drawer/accounts/[^/]+/settings')) {
      return envelope(drawerJson());
    }
    if (p.startsWith('/cash-denominations')) {
      return envelope(cashDenominations().toJson());
    }
    if (is_('GET', '/cash-drawer/accounts/[^/]+/counts')) {
      return <String, Object?>{
        'data': <Object?>[countJson()],
        'meta': <String, Object?>{
          'request_id': 'req-ok',
          'timestamp': '2026-11-04T10:00:00Z',
          'has_more': true,
          'next_cursor': 'c2',
        },
      };
    }
    if (p.contains('/counts')) {
      return envelope(countJson());
    }
    if (is_('POST', '/cash-drawer/accounts/[^/]+/envelopes')) {
      return envelope(cashEnvelopeJson());
    }
    if (is_('PATCH', '/cash-drawer/envelopes/[^/]+')) {
      return envelope(cashEnvelopeJson());
    }
    if (p.endsWith('/envelopes') ||
        p.endsWith('/split') ||
        p.endsWith('/archive') ||
        p.endsWith('/envelope-moves')) {
      return envelope(boardJson());
    }
    if (p.endsWith('/expenses') || p.endsWith('/envelope')) {
      return envelope(cashSpend().toJson());
    }
    if (p.endsWith('/envelope-transactions')) {
      return envelope(<Object?>[cashEnvelopeTx().toJson()]);
    }
    if (p.endsWith('/atm-withdrawals') || p.endsWith('/deposits')) {
      return envelope(cashTransfer().toJson());
    }
    if (is_('GET', '/cash-drawer/leak')) {
      return envelope(cashLeak().toJson());
    }
    throw StateError('unexpected $m $p');
  }

  setUp(() {
    adapter = FakeHttpAdapter(
      (RequestOptions o) async =>
          jsonResponse(o.method == 'POST' ? 201 : 200, answer(o)),
    );
    api = CashDrawerApi(
      ApiClient(
        createApiDio(testConfig, adapter: adapter, enableLogging: false),
      ),
    );
  });

  ({
    String method,
    String path,
    Map<String, String> query,
    Object? body,
    String? key,
  })
  last() {
    final RequestOptions o = adapter.requests.last;
    final Object? data = o.data;
    return (
      method: o.method,
      path: o.uri.path.replaceFirst('/api/v1', ''),
      query: o.uri.queryParameters,
      body: data is String ? jsonDecode(data) : data,
      key: o.headers['Idempotency-Key'] as String?,
    );
  }

  test(
    'reads drawers, one drawer, denominations, history and the leak',
    () async {
      final List<CashDrawerDto> drawers = await api.drawers();
      expect(drawers.single.accountName, 'Wallet');
      expect(last().path, '/cash-drawer');

      final CashDrawerDto drawer = await api.drawer('cash-1');
      expect(drawer.unassigned.amount, '400.00');
      expect(last().path, '/cash-drawer/accounts/cash-1');

      final CashDenominationSetDto set = await api.denominations('INR');
      expect(set.denominations, hasLength(5));
      expect(last().path, '/cash-denominations');
      expect(last().query, <String, String>{'currency': 'INR'});

      final CursorPage<CashCountDto> page = await api.counts(
        'cash-1',
        cursor: 'c1',
      );
      expect(page.items.single.status, CashCountDtoStatus.open);
      expect(page.nextCursor, 'c2');
      expect(last().query, <String, String>{'cursor': 'c1', 'limit': '20'});

      await api.getCount('count-1');
      expect(last().path, '/cash-drawer/counts/count-1');

      final CashEnvelopeBoardDto board = await api.board('cash-1');
      expect(board.envelopes, hasLength(2));
      expect(last().path, '/cash-drawer/accounts/cash-1/envelopes');

      final List<CashEnvelopeTransactionDto> txs = await api
          .envelopeTransactions('cash-1');
      expect(txs.single.transactionId, 'tx-1');
      expect(last().query, <String, String>{'limit': '30'});

      final CashLeakReport leak = await api.leak(accountId: 'cash-1');
      expect(leak.accounts.single.months, hasLength(2));
      expect(last().path, '/cash-drawer/leak');
      expect(last().query, <String, String>{
        'months': '6',
        'account_id': 'cash-1',
      });
    },
  );

  test('a count and its resolution carry an idempotency key', () async {
    await api.count(
      'cash-1',
      const CashCountInput(
        envelopeId: 'env-rent',
        lines: <CashCountLineInput>[
          CashCountLineInput(
            kind: CashCountLineInputKind.note,
            value: '500.00',
            quantity: 2,
          ),
        ],
      ),
      key: 'key-count-1',
    );
    expect(last().method, 'POST');
    expect(last().path, '/cash-drawer/accounts/cash-1/counts');
    expect(last().key, 'key-count-1');
    expect(last().body, <String, Object?>{
      'envelope_id': 'env-rent',
      'lines': <Object?>[
        <String, Object?>{'kind': 'note', 'quantity': 2, 'value': '500.00'},
      ],
    });

    await api.resolve(
      'count-1',
      const CashResolveInput(
        version: 1,
        remainder: CashResolveInputRemainder.unexplained,
        items: <CashForgottenItemInput>[
          CashForgottenItemInput(
            typeValue: CashForgottenItemInputType.expense,
            amount: '40.00',
            categoryId: 'cat-1',
          ),
        ],
      ),
      key: 'key-resolve-1',
    );
    expect(last().path, '/cash-drawer/counts/count-1/resolve');
    expect(last().key, 'key-resolve-1');
    expect(last().body, <String, Object?>{
      'items': <Object?>[
        <String, Object?>{
          'amount': '40.00',
          'category_id': 'cat-1',
          'type': 'expense',
        },
      ],
      'remainder': 'unexplained',
      'version': 1,
    });
  });

  test('envelope writes', () async {
    await api.createEnvelope(
      'cash-1',
      const CashEnvelopeInput(name: 'Rent', color: '#1565C0'),
      key: 'k1',
    );
    expect(last().path, '/cash-drawer/accounts/cash-1/envelopes');
    expect(last().key, 'k1');

    await api.updateEnvelope(
      'env-rent',
      const CashEnvelopePatch(version: 2, monthlyTarget: ''),
    );
    expect(last().method, 'PATCH');
    expect(last().path, '/cash-drawer/envelopes/env-rent');
    expect(last().body, <String, Object?>{'monthly_target': '', 'version': 2});
    expect(last().key, isNull);

    await api.archiveEnvelope('env-rent', version: 2);
    expect(last().path, '/cash-drawer/envelopes/env-rent/archive');
    expect(last().query, <String, String>{'version': '2'});

    await api.split(
      'cash-1',
      const CashSplitInput(
        balance: '1000.00',
        unassigned: '300.00',
        envelopes: <CashSplitShare>[
          CashSplitShare(envelopeId: 'env-rent', amount: '700.00'),
        ],
      ),
      key: 'k2',
    );
    expect(last().path, '/cash-drawer/accounts/cash-1/envelopes/split');
    expect(last().key, 'k2');

    await api.move(
      'cash-1',
      const CashMoveInput(amount: '50.00', toEnvelopeId: 'env-rent'),
      key: 'k3',
    );
    expect(last().path, '/cash-drawer/accounts/cash-1/envelope-moves');
    expect(last().body, <String, Object?>{
      'amount': '50.00',
      'to_envelope_id': 'env-rent',
    });

    final CashEnvelopeSpendDto spend = await api.expense(
      'cash-1',
      const CashExpenseInput(
        amount: '60.00',
        envelope: CashEnvelopeChoice(mode: CashEnvelopeChoiceMode.defaultValue),
      ),
      key: 'k4',
    );
    expect(spend.envelopeName, 'Groceries');
    expect(last().path, '/cash-drawer/accounts/cash-1/expenses');
    expect(last().body, <String, Object?>{
      'amount': '60.00',
      'envelope': <String, Object?>{'mode': 'default'},
    });

    await api.assignEnvelope(
      'tx-1',
      const CashEnvelopeAssignInput(
        envelope: CashEnvelopeChoice(
          mode: CashEnvelopeChoiceMode.envelope,
          envelopeId: 'env-rent',
        ),
      ),
    );
    expect(last().method, 'PUT');
    expect(last().path, '/cash-drawer/transactions/tx-1/envelope');
  });

  test('settings, denominations and the ATM shortcuts', () async {
    await api.updateSettings(
      'cash-1',
      const CashDrawerSettingsPatch(
        version: 3,
        reminderFrequency: CashDrawerSettingsPatchReminderFrequency.weekly,
      ),
    );
    expect(last().path, '/cash-drawer/accounts/cash-1/settings');
    expect(last().body, <String, Object?>{
      'reminder_frequency': 'weekly',
      'version': 3,
    });

    await api.saveDenominations(
      'INR',
      const CashDenominationsInput(
        denominations: <CashDenominationPrefInput>[
          CashDenominationPrefInput(
            kind: CashDenominationPrefInputKind.note,
            value: '1000.00',
          ),
        ],
      ),
    );
    expect(last().method, 'PUT');
    expect(last().path, '/cash-denominations/INR');

    await api.withdraw(
      'cash-1',
      const CashWithdrawalInput(
        bankAccountId: 'bank-1',
        amount: '2000.00',
        fee: '20.00',
      ),
      key: 'k5',
    );
    expect(last().path, '/cash-drawer/accounts/cash-1/atm-withdrawals');
    expect(last().key, 'k5');
    expect(last().body, <String, Object?>{
      'amount': '2000.00',
      'bank_account_id': 'bank-1',
      'fee': '20.00',
    });

    await api.deposit(
      'cash-1',
      const CashDepositInput(bankAccountId: 'bank-1', amount: '500.00'),
      key: 'k6',
    );
    expect(last().path, '/cash-drawer/accounts/cash-1/deposits');
    expect(last().key, 'k6');
  });

  test('a coded rule answer becomes an ApiException with its params', () async {
    adapter.handler = (RequestOptions o) async =>
        jsonResponse(422, <String, Object?>{
          'error': <String, Object?>{
            'code': 'DOMAIN_RULE_VIOLATION',
            'message': 'Envelope would go below zero',
            'request_id': 'req-1',
            'details': <Object?>[
              <String, Object?>{
                'code': 'envelope_would_go_negative',
                'message': 'Envelope would go below zero',
                'params': <String, Object?>{
                  'available': '20.00',
                  'shortfall': '40.00',
                },
              },
            ],
          },
        });
    await expectLater(
      api.expense('cash-1', const CashExpenseInput(amount: '60.00'), key: 'k7'),
      throwsA(
        isA<ApiException>()
            .having(
              (ApiException e) => e.code,
              'code',
              ErrorObjectCode.domainRuleViolation,
            )
            .having(
              (ApiException e) => e.details.single.params?['shortfall'],
              'shortfall',
              '40.00',
            ),
      ),
    );
  });
}
