import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/currency_catalog.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/calendar/presentation/calendar_screen.dart';
import 'package:montra_mobile/features/dashboard/domain/widget_info.dart';
import 'package:montra_mobile/features/investments/data/investments_api.dart';
import 'package:montra_mobile/features/investments/domain/investments_codes.dart';
import 'package:montra_mobile/features/investments/domain/investments_display.dart';
import 'package:montra_mobile/features/investments/presentation/net_worth_dashboard_card.dart';
import 'package:montra_mobile/features/notifications/domain/notification_display.dart';
import 'package:montra_mobile/features/search/domain/search_display.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/test_app.dart';

const String _id = '11111111-1111-4111-8111-111111111111';
const String _next = '22222222-2222-4222-8222-222222222222';

Map<String, Object?> _m(String amount) => <String, Object?>{
  'amount': amount,
  'amount_minor': (double.parse(amount) * 100).round(),
  'currency': 'INR',
};

final Map<String, Object?> _noData = <String, Object?>{
  'available': false,
  'reason': 'no_value',
  'formula': 'Σ CFᵢ ÷ (1 + x)^((dᵢ − d₀) ÷ 365) = 0',
  'flows': <Object?>[],
  'excluded_after_value': 0,
  'holdings_without_value': 1,
};

final Map<String, Object?> _holding = <String, Object?>{
  'id': _id,
  'holding_type': 'fd',
  'label': 'SBI FD',
  'currency': 'INR',
  'counted_in_account': false,
  'started_on': '2026-11-01',
  'status': 'active',
  'archived': false,
  'value': <String, Object?>{
    'amount': _m('100000.00'),
    'source': 'cost',
    'stale': false,
  },
  'net_invested': _m('100000.00'),
  'gain': _m('0.00'),
  'version': 1,
  'created_at': '2026-11-01T00:00:00Z',
};

Portfolio _portfolio({bool empty = false}) =>
    Portfolio.fromJson(<String, Object?>{
      'as_of': '2026-11-18',
      'currencies': empty
          ? <Object?>[]
          : <Object?>[
              <String, Object?>{
                'currency': 'INR',
                'value': _m('100000.00'),
                'net_invested': _m('100000.00'),
                'gain': _m('0.00'),
                'xirr': _noData,
                'holding_count': 1,
                'by_type': <Object?>[
                  <String, Object?>{
                    'holding_type': 'fd',
                    'value': _m('100000.00'),
                    'count': 1,
                    'share_basis_points': 10000,
                    'share_percent': '100.00',
                  },
                ],
              },
            ],
      'by_currency': <Object?>[],
      'stale': <Object?>[],
      'maturities': <Object?>[],
      'holdings': empty ? <Object?>[] : <Object?>[_holding],
      'ended_count': 0,
      'archived_count': 0,
      'limit': 500,
      'used': empty ? 0 : 1,
      'not_advice': 'x',
    });

HoldingDetailDto _detail({
  Map<String, Object?>? holding,
  bool withMaturity = true,
  Map<String, Object?>? projection,
  List<Object?> series = const <Object?>[],
}) => HoldingDetailDto.fromJson(<String, Object?>{
  'holding': holding ?? _holding,
  'projection': ?projection,
  'notes': 'n',
  'terms': <String, Object?>{
    'rate_percent': '7',
    'tenure_months': 60,
    'tenure_days': 0,
    'compounding': 'quarterly',
  },
  'maturity': !withMaturity
      ? null
      : <String, Object?>{
          'date': '2031-11-01',
          'value': _m('141477.82'),
          'basis': 'terms',
          'label_code': 'as_per_terms',
          'label': 'As per these terms',
          'as_per_terms': _m('141477.82'),
          'calculation': <String, Object?>{
            'formula': 'P × (1 + r ÷ n)^q × (1 + r × (m ÷ 12 + d ÷ 365))',
            'inputs': <String, Object?>{
              'rate_percent': '7',
              'compounding': 'quarterly',
              'tenure_months': 60,
              'tenure_days': 0,
              'started_on': '2026-11-01',
            },
            'periods': 20,
            'per_year': 4,
            'rem_months': 0,
            'rem_days': 0,
            'exact': <String, Object?>{
              'rounded': _m('141477.82'),
              'decimal': '141477.819576',
              'rounding_difference': '0.000424',
              'exact': false,
            },
            'invested': _m('100000.00'),
            'interest': _m('41477.82'),
            'precision': 'exact',
          },
        },
  'schedule': <Object?>[],
  'flows': <Object?>[],
  'values': <Object?>[],
  'value_series': series,
  'xirr': _noData,
  'put_in': _m('100000.00'),
  'taken_out': _m('0.00'),
  'renewal_chain': <Object?>[],
  'actions': <String, Object?>{
    'edit': true,
    'add_flow': true,
    'add_value': true,
    'record_maturity': true,
    'renew': true,
    'close': true,
    'archive': true,
    'restore': false,
  },
  'not_advice': 'x',
});

Map<String, Object?> _parts() => <String, Object?>{
  'currency': 'INR',
  'accounts_assets': _m('254000.00'),
  'accounts_liabilities': _m('2000.00'),
  'accounts_net': _m('252000.00'),
  'holdings': _m('6500.00'),
  'recorded_owed_to_me': _m('1000.00'),
  'recorded_i_owe': _m('0.00'),
  'claims_receivable': _m('0.00'),
  'total': _m('259500.00'),
};

final Map<String, Object?> _converted = <String, Object?>{
  'currency': 'USD',
  'total': <String, Object?>{
    'amount': '3110.00',
    'amount_minor': 311000,
    'currency': 'USD',
  },
  'rates': <Object?>[
    <String, Object?>{
      'as_of': '2026-11-18T00:00:00Z',
      'base': 'INR',
      'inverted': false,
      'quote': 'USD',
      'rate': '0.012000000000',
      'source': 'ecb',
    },
  ],
  'unconverted': <Object?>['AED'],
  'rate_policy_code': 'latest_on_or_before',
  'rate_policy_params': <String, Object?>{'date': '2026-11-18'},
};

const ApiException _conflict = ApiException(
  kind: ApiErrorKind.server,
  code: ErrorObjectCode.versionConflict,
  message: 'stale',
);

class _FakeApi implements InvestmentsApi {
  _FakeApi({
    this.emptyPortfolio = false,
    HoldingDetailDto? detail,
    this.failWith,
    this.netWorthError,
    this.emptyNetWorth = false,
  }) : detail = detail ?? _detail();

  final bool emptyPortfolio;
  final bool emptyNetWorth;
  HoldingDetailDto detail;

  /// Thrown by every holding write when set.
  final ApiException? failWith;

  /// Thrown by the net-worth timeline when set.
  final ApiException? netWorthError;

  int gets = 0;
  final List<Object> writes = <Object>[];

  Future<HoldingDetailDto> _write(Object call) async {
    writes.add(call);
    if (failWith != null) {
      throw failWith!;
    }
    return detail;
  }

  @override
  Future<HoldingDetailDto> close(String id, int version, String date) =>
      _write(<Object>['close', version, date]);

  @override
  Future<HoldingDetailDto> update(String id, HoldingPatch patch) =>
      _write(patch);

  /// Transactions offered for a recorded flow, and the queries asked.
  List<InvestmentLinkCandidate> linkCandidates = <InvestmentLinkCandidate>[];
  final List<String> candidateQueries = <String>[];

  @override
  Future<List<InvestmentLinkCandidate>> candidates(
    String id, {
    required String kind,
    required String amount,
    required String date,
  }) async {
    candidateQueries.add('$kind $amount $date');
    return linkCandidates;
  }

  @override
  Future<HoldingDetailDto> addFlow(
    String id,
    InvestmentFlowInput input, {
    required String key,
  }) => _write(input);

  @override
  Future<HoldingDetailDto> create(HoldingInput input, {required String key}) =>
      _write(input);

  @override
  Future<HoldingDetailDto> mature(String id, HoldingMatureInput input) async {
    final HoldingDetailDto d = await _write(input);
    return input.action == HoldingMatureInputAction.renewal
        ? HoldingDetailDto.fromJson(<String, Object?>{
            ...d.toJson(),
            'holding': <String, Object?>{..._holding, 'renewed_to_id': _next},
          })
        : d;
  }

  @override
  Future<Portfolio> portfolio({String? displayCurrency}) async =>
      _portfolio(empty: emptyPortfolio);

  @override
  Future<HoldingDetailDto> get(String id) async {
    gets++;
    return detail;
  }

  @override
  Future<InvestmentSettings> settings() async =>
      const InvestmentSettings(valueReminder: false, version: 0);

  @override
  Future<NetWorthTimeline> netWorth({
    int days = 90,
    String? displayCurrency,
  }) async {
    if (netWorthError != null) {
      throw netWorthError!;
    }
    return NetWorthTimeline.fromJson(<String, Object?>{
      'from': '2026-08-20',
      'to': '2026-11-18',
      'points': <Object?>[
        <String, Object?>{
          'date': '2026-11-18',
          'live': true,
          'currencies': <Object?>[_parts()],
        },
      ],
      'current': <String, Object?>{
        'date': '2026-11-18',
        'live': true,
        'currencies': emptyNetWorth ? <Object?>[] : <Object?>[_parts()],
        'converted': _converted,
      },
      'rule_code': 'no_double_counting',
      'rule': 'x',
      'recorded_label_code': 'recorded_not_guaranteed',
      'recorded_label': 'Recorded, not guaranteed.',
    });
  }

  @override
  Future<NetWorthBreakdown> breakdown({
    String? date,
    String? displayCurrency,
  }) async => NetWorthBreakdown.fromJson(<String, Object?>{
    'date': '2026-11-18',
    'live': true,
    'currencies': <Object?>[_parts()],
    'holdings': <Object?>[],
    'rule_code': 'no_double_counting',
    'rule': 'x',
  });

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

/// Investments & Net Worth: the shared sites (calendar kind, search
/// section, notification category, dashboard widget, coded errors) in
/// English and Hindi, and the portfolio, holding detail and net-worth
/// screens (empty state, maturity "as per these terms" with its
/// calculation, "not enough data" XIRR, the no-double-counting rule).
void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
  });

  test(
    'shared sites know deposit_maturity, holdings, investments and net_worth',
    () {
      for (final AppLocalizations l in <AppLocalizations>[en, hi]) {
        expect(
          calendarKindLabel(l, CalendarItemKind.depositMaturity),
          isNot(l.calendarKindOther),
        );
        expect(searchSectionLabel(l, SearchSection.holdings), isNotEmpty);
        expect(
          notificationCategoryLabel(l, 'investments'),
          isNot('investments'),
        );
        expect(widgetTitle(l, DashboardWidgetKind.of('net_worth')), isNotEmpty);
      }
      expect(DashboardWidgetKind.of('net_worth'), DashboardWidgetKind.netWorth);
      expect(AppRoutes.holding(_id), '/investments/holdings/$_id');
      for (final String code in <String>[
        'account_not_eligible',
        'transaction_mismatch',
        'sip_installment_recorded',
        'holding_archived',
        'holding_ended',
        'already_voided',
        'renewal_not_supported',
      ]) {
        final String text = detailMessage(
          hi,
          const Detail(code: 'x', message: 'server text').copyWithCode(code),
        );
        expect(text, isNot('server text'), reason: code);
      }
      // Shared codes keep their shared wording; Investments screens use their own.
      for (final String code in <String>[
        'masked_only',
        'transaction_already_linked',
      ]) {
        final Detail d = Detail(code: code, message: 'm');
        expect(investmentsDetailMessage(en, d), isNull, reason: code);
        expect(investmentsScreenDetail(hi, d), isNotNull, reason: code);
      }
      expect(
        investmentsScreenDetail(
          en,
          const Detail(code: 'masked_only', message: 'm'),
        ),
        en.invErrMaskedOnly,
      );
      expect(holdingTypeLabel(hi, 'mutual_fund'), hi.invTypeMutualFund);
    },
  );

  List<Override> overrides(_FakeApi api) => <Override>[
    investmentsApiProvider.overrideWithValue(api),
  ];

  Future<void> pump(WidgetTester tester, String location, _FakeApi api) async {
    tester.view.physicalSize = const Size(1200, 6000);
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    final ({Widget app, dynamic router}) r = routedApp(
      location,
      overrides: overrides(api),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
  }

  testWidgets('portfolio shows holdings and "not enough data"', (
    WidgetTester tester,
  ) async {
    await pump(tester, AppRoutes.investments, _FakeApi());
    expect(find.text('SBI FD'), findsWidgets);
    expect(find.text('Not enough data'), findsWidgets);
    expect(find.text('Allocation by type'), findsOneWidget);
  });

  testWidgets('portfolio empty state', (WidgetTester tester) async {
    await pump(tester, AppRoutes.investments, _FakeApi(emptyPortfolio: true));
    expect(find.text('No investments yet'), findsOneWidget);
  });

  testWidgets('holding detail shows the maturity as per these terms', (
    WidgetTester tester,
  ) async {
    await pump(tester, AppRoutes.holding(_id), _FakeApi());
    expect(find.text('As per these terms'), findsOneWidget);
    await tester.tap(find.text('Show the calculation'));
    await tester.pumpAndSettle();
    expect(find.text('141477.819576'), findsOneWidget);
  });

  testWidgets('net worth shows the rule and its parts', (
    WidgetTester tester,
  ) async {
    await pump(tester, AppRoutes.netWorth, _FakeApi());
    expect(find.text('Nothing is counted twice'), findsOneWidget);
    expect(find.text('Investments (not in an account)'), findsOneWidget);
  });

  test('a stale version and fair-use limits read in the user language', () {
    expect(investmentsErrorText(hi, _conflict), hi.versionConflictReloaded);
    expect(isStaleInvestmentError(_conflict), isTrue);
    const ApiException archived = ApiException(
      kind: ApiErrorKind.server,
      code: ErrorObjectCode.conflict,
      details: <Detail>[Detail(code: 'holding_archived', message: 'm')],
    );
    expect(isStaleInvestmentError(archived), isTrue);
    expect(investmentsErrorText(en, archived), en.invErrArchived);
    const ApiException limit = ApiException(
      kind: ApiErrorKind.server,
      code: ErrorObjectCode.domainRuleViolation,
      details: <Detail>[
        Detail(
          code: 'record_limit_reached',
          message: 'm',
          params: <String, String>{'resource': 'holdings', 'limit': '500'},
        ),
      ],
    );
    expect(investmentsErrorText(en, limit), contains('500 investments'));
    expect(investmentsErrorText(hi, limit), contains('500'));
    expect(compoundingLabel(hi, 'half_yearly'), hi.invCompHalfYearly);
    expect(scheduleKindLabel(en, 'installment'), en.invSchedInstallment);
  });

  testWidgets('close records the date with the shown version', (
    WidgetTester tester,
  ) async {
    final _FakeApi api = _FakeApi();
    await pump(tester, AppRoutes.holding(_id), api);
    await tester.tap(find.widgetWithText(OutlinedButton, 'Close'));
    await tester.pumpAndSettle();
    expect(find.text('Close this investment'), findsOneWidget);
    await tester.enterText(
      find.widgetWithText(TextField, 'Closing date (YYYY-MM-DD)'),
      '2026-11-19',
    );
    await tester.tap(find.widgetWithText(FilledButton, 'Close'));
    await tester.pumpAndSettle();
    expect(api.writes.single, <Object>['close', 1, '2026-11-19']);
    expect(find.text('Close this investment'), findsNothing);
  });

  testWidgets('a stale version reloads the holding and says so', (
    WidgetTester tester,
  ) async {
    final _FakeApi api = _FakeApi(failWith: _conflict);
    await pump(tester, AppRoutes.holding(_id), api);
    final int before = api.gets;
    await tester.tap(find.widgetWithText(OutlinedButton, 'Close'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, 'Close'));
    await tester.pumpAndSettle();
    expect(find.text(en.versionConflictReloaded), findsOneWidget);
    expect(api.gets, greaterThan(before));
  });

  testWidgets('edit sends only the changes with the version', (
    WidgetTester tester,
  ) async {
    final _FakeApi api = _FakeApi();
    await pump(tester, AppRoutes.holding(_id), api);
    await tester.tap(find.widgetWithText(OutlinedButton, 'Edit'));
    await tester.pumpAndSettle();
    await tester.enterText(find.widgetWithText(TextField, 'Label'), 'HDFC FD');
    await tester.tap(find.widgetWithText(FilledButton, 'Save'));
    await tester.pumpAndSettle();
    final HoldingPatch patch = api.writes.single as HoldingPatch;
    expect(patch.version, 1);
    expect(patch.label, 'HDFC FD');
    expect(patch.notes, isNull);
    expect(patch.institutionLabel, isNull);
  });

  testWidgets('a recorded flow can be linked to one of your transactions', (
    WidgetTester tester,
  ) async {
    final _FakeApi api = _FakeApi()
      ..linkCandidates = <InvestmentLinkCandidate>[
        InvestmentLinkCandidate.fromJson(<String, Object?>{
          'transaction_id': 'tx-9',
          'account_id': 'acc-1',
          'account_name': 'HDFC Savings',
          'amount': _m('5000.00'),
          'description': 'FD top-up',
          'in_linked_account': false,
          'local_date': '2026-11-10',
          'type': 'expense',
        }),
      ];
    await pump(tester, AppRoutes.holding(_id), api);
    await tester.tap(find.widgetWithText(OutlinedButton, en.invRecordFlow));
    await tester.pumpAndSettle();
    // Nothing is asked before the amount is a plain decimal.
    expect(api.candidateQueries, isEmpty);
    expect(find.text(en.invTransactionHelp), findsOneWidget);
    await tester.enterText(
      find.widgetWithText(TextField, en.invDate),
      '2026-11-10',
    );
    await tester.enterText(
      find.widgetWithText(TextField, en.invAmount),
      '5000',
    );
    await tester.pumpAndSettle();
    expect(api.candidateQueries.last, 'invest 5000 2026-11-10');
    await tester.tap(find.text(en.invNoTransaction));
    await tester.pumpAndSettle();
    await tester.tap(find.textContaining('HDFC Savings · FD top-up').last);
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, en.invSave));
    await tester.pumpAndSettle();
    final InvestmentFlowInput sent = api.writes.single as InvestmentFlowInput;
    expect(sent.transactionId, 'tx-9');
    expect(sent.amount, '5000');
    expect(sent.kind, InvestmentFlowInputKind.invest);
  });

  testWidgets('no matching transaction: said, and the flow is unlinked', (
    WidgetTester tester,
  ) async {
    final _FakeApi api = _FakeApi();
    await pump(tester, AppRoutes.holding(_id), api);
    await tester.tap(find.widgetWithText(OutlinedButton, en.invRecordFlow));
    await tester.pumpAndSettle();
    await tester.enterText(find.widgetWithText(TextField, en.invAmount), '250');
    await tester.pumpAndSettle();
    expect(find.text(en.invNoCandidates), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, en.invSave));
    await tester.pumpAndSettle();
    expect((api.writes.single as InvestmentFlowInput).transactionId, isNull);
  });

  testWidgets('an active FD edits its rate, tenure and compounding', (
    WidgetTester tester,
  ) async {
    final _FakeApi api = _FakeApi();
    await pump(tester, AppRoutes.holding(_id), api);
    await tester.tap(find.widgetWithText(OutlinedButton, 'Edit'));
    await tester.pumpAndSettle();
    expect(find.text(en.invTermsTitle), findsOneWidget);
    // An FD has no SIP.
    expect(find.text(en.invSipSchedule), findsNothing);
    await tester.enterText(
      find.widgetWithText(TextField, en.invRatePercent),
      '7.25',
    );
    await tester.enterText(find.widgetWithText(TextField, en.invMonths), '36');
    await tester.tap(find.text(en.invCompQuarterly));
    await tester.pumpAndSettle();
    await tester.tap(find.text(en.invCompMonthly).last);
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, 'Save'));
    await tester.pumpAndSettle();
    final HoldingPatch patch = api.writes.single as HoldingPatch;
    expect(patch.version, 1);
    expect(patch.ratePercent, '7.25');
    expect(patch.tenureMonths, 36);
    expect(patch.tenureDays, isNull);
    expect(patch.compounding, HoldingPatchCompounding.monthly);
    expect(patch.sip, isNull);
    expect(patch.clearSip, isNull);
  });

  testWidgets('a matured FD keeps its terms (not offered)', (
    WidgetTester tester,
  ) async {
    final _FakeApi api = _FakeApi(
      detail: _detail(
        holding: <String, Object?>{..._holding, 'status': 'matured'},
      ),
    );
    await pump(tester, AppRoutes.holding(_id), api);
    await tester.tap(find.widgetWithText(OutlinedButton, 'Edit'));
    await tester.pumpAndSettle();
    expect(find.text(en.invTermsTitle), findsNothing);
  });

  group('SIP schedule', () {
    final Map<String, Object?> fund = <String, Object?>{
      ..._holding,
      'holding_type': 'mutual_fund',
      'label': 'Index fund',
      'sip': <String, Object?>{
        'amount': _m('5000.00'),
        'day': 5,
        'start': '2026-11-05',
      },
    };

    testWidgets('a changed day sends the whole schedule', (
      WidgetTester tester,
    ) async {
      final _FakeApi api = _FakeApi(
        detail: _detail(holding: fund, withMaturity: false),
      );
      await pump(tester, AppRoutes.holding(_id), api);
      await tester.tap(find.widgetWithText(OutlinedButton, 'Edit'));
      await tester.pumpAndSettle();
      // Deposit terms are for FD and RD only.
      expect(find.text(en.invTermsTitle), findsNothing);
      await tester.enterText(
        find.widgetWithText(TextField, en.invSipDay),
        '10',
      );
      await tester.tap(find.widgetWithText(FilledButton, 'Save'));
      await tester.pumpAndSettle();
      final HoldingPatch patch = api.writes.single as HoldingPatch;
      expect(patch.sip?.toJson(), <String, Object?>{
        'amount': '5000.00',
        'day': 10,
        'start': '2026-11-05',
      });
      expect(patch.ratePercent, isNull);
    });

    testWidgets('a day outside 1–28 is caught; switched off it clears', (
      WidgetTester tester,
    ) async {
      final _FakeApi api = _FakeApi(
        detail: _detail(holding: fund, withMaturity: false),
      );
      await pump(tester, AppRoutes.holding(_id), api);
      await tester.tap(find.widgetWithText(OutlinedButton, 'Edit'));
      await tester.pumpAndSettle();
      await tester.enterText(
        find.widgetWithText(TextField, en.invSipDay),
        '30',
      );
      await tester.tap(find.widgetWithText(FilledButton, 'Save'));
      await tester.pumpAndSettle();
      expect(find.text(en.invSipDayInvalid), findsOneWidget);
      expect(api.writes, isEmpty);
      await tester.tap(find.byKey(const Key('holdingEdit.sip')));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Save'));
      await tester.pumpAndSettle();
      final HoldingPatch patch = api.writes.single as HoldingPatch;
      expect(patch.clearSip, isTrue);
      expect(patch.sip, isNull);
    });

    testWidgets('a fund without a SIP can start one', (
      WidgetTester tester,
    ) async {
      final _FakeApi api = _FakeApi(
        detail: _detail(
          holding: <String, Object?>{...fund}..remove('sip'),
          withMaturity: false,
        ),
      );
      await pump(tester, AppRoutes.holding(_id), api);
      await tester.tap(find.widgetWithText(OutlinedButton, 'Edit'));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('holdingEdit.sip')));
      await tester.pumpAndSettle();
      await tester.enterText(
        find.widgetWithText(TextField, en.invSipEditAmount),
        '2500',
      );
      await tester.enterText(find.widgetWithText(TextField, en.invSipDay), '1');
      await tester.enterText(
        find.widgetWithText(TextField, en.invSipStart),
        '2026-12-01',
      );
      await tester.tap(find.widgetWithText(FilledButton, 'Save'));
      await tester.pumpAndSettle();
      final HoldingPatch patch = api.writes.single as HoldingPatch;
      expect(patch.sip?.toJson(), <String, Object?>{
        'amount': '2500',
        'day': 1,
        'start': '2026-12-01',
      });
      expect(patch.clearSip, isNull);
    });
  });

  testWidgets('a new holding picks its currency from the list', (
    WidgetTester tester,
  ) async {
    final _FakeApi api = _FakeApi();
    tester.view.physicalSize = const Size(1200, 6000);
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    final ({Widget app, dynamic router}) r = routedApp(
      AppRoutes.investmentsNew,
      overrides: <Override>[
        ...overrides(api),
        currencyCatalogProvider.overrideWith(
          (_) async => CurrencyCatalog(const <CurrencyDto>[
            CurrencyDto(
              code: 'INR',
              name: 'Indian Rupee',
              exponent: 2,
              selectable: true,
            ),
            CurrencyDto(
              code: 'USD',
              name: 'US Dollar',
              exponent: 2,
              selectable: true,
            ),
          ]),
        ),
      ],
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    // A picker, not free text.
    expect(find.widgetWithText(TextField, en.invCurrency), findsNothing);
    await tester.tap(find.byKey(const Key('holding.currency')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('USD · US Dollar'));
    await tester.pumpAndSettle();
    expect(find.text('USD'), findsWidgets);
    await tester.enterText(
      find.widgetWithText(TextField, en.invLabel),
      'US FD',
    );
    await tester.tap(find.widgetWithText(FilledButton, en.invAdd));
    await tester.pumpAndSettle();
    expect((api.writes.single as HoldingInput).currency, 'USD');
  });

  testWidgets('masked_only shows under the label field as localized text', (
    WidgetTester tester,
  ) async {
    final _FakeApi api = _FakeApi(
      failWith: const ApiException(
        kind: ApiErrorKind.server,
        code: ErrorObjectCode.validationError,
        details: <Detail>[
          Detail(
            code: 'masked_only',
            field: 'body.label',
            message: 'server text',
          ),
        ],
      ),
    );
    await pump(tester, AppRoutes.holding(_id), api);
    await tester.tap(find.widgetWithText(OutlinedButton, 'Edit'));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.widgetWithText(TextField, 'Label'),
      'FD 12345678',
    );
    await tester.tap(find.widgetWithText(FilledButton, 'Save'));
    await tester.pumpAndSettle();
    // At the top of the sheet and under the field; never the server text.
    expect(find.text(en.invErrMaskedOnly), findsNWidgets(2));
    expect(find.text('server text'), findsNothing);
  });

  testWidgets('a renewal opens the next deposit', (WidgetTester tester) async {
    final _FakeApi api = _FakeApi();
    tester.view.physicalSize = const Size(1200, 6000);
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = routedApp(
      AppRoutes.holding(_id),
      overrides: overrides(api),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(OutlinedButton, 'Record maturity'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Renewed'));
    await tester.pumpAndSettle();
    expect(find.text(en.invRenewHelp), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Save'));
    await tester.pumpAndSettle();
    final HoldingMatureInput input = api.writes.single as HoldingMatureInput;
    expect(input.action, HoldingMatureInputAction.renewal);
    expect(input.version, 1);
    expect(input.renewal?.ratePercent, '7');
    expect(input.renewal?.tenureMonths, 60);
    expect(
      input.renewal?.compounding,
      HoldingRenewalInputCompounding.quarterly,
    );
    expect(locationOf(r.router), AppRoutes.holding(_next));
  });

  testWidgets('gold values are grams × price per gram', (
    WidgetTester tester,
  ) async {
    final _FakeApi api = _FakeApi(
      detail: _detail(
        holding: <String, Object?>{
          ..._holding,
          'holding_type': 'gold',
          'gold_form': 'sgb',
          'institution_label': 'RBI',
          'ref_last4': '4821',
        },
        withMaturity: false,
      ),
    );
    await pump(tester, AppRoutes.holding(_id), api);
    expect(find.text('Gold · Sovereign gold bonds'), findsOneWidget);
    expect(find.text('•••• 4821'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Update value'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Grams × price per gram'));
    await tester.pumpAndSettle();
    expect(find.text('Grams (up to 4 decimals)'), findsOneWidget);
    expect(find.text('Price per gram'), findsOneWidget);
  });

  testWidgets('a PPF estimate is labelled and its calculation shown', (
    WidgetTester tester,
  ) async {
    final _FakeApi api = _FakeApi(
      detail: _detail(
        holding: <String, Object?>{..._holding, 'holding_type': 'ppf'},
        withMaturity: false,
        projection: <String, Object?>{
          'label_code': 'estimate_at_rate',
          'label': 'Estimate at 7.1 %',
          'rate_percent': '7.1',
          'formula': 'B(y+1) = (B(y) + C) × (1 + r)',
          'from': _m('100000.00'),
          'contribution': _m('150000.00'),
          'years': 1,
          'to_date': '2027-03-31',
          'value': _m('267750.00'),
          'exact': <String, Object?>{
            'rounded': _m('267750.00'),
            'decimal': '267750.0000',
            'rounding_difference': '0',
            'exact': true,
          },
          'rows': <Object?>[
            <String, Object?>{
              'year': 1,
              'opening': _m('100000.00'),
              'added': _m('150000.00'),
              'closing': _m('267750.00'),
            },
          ],
        },
      ),
    );
    await pump(tester, AppRoutes.holding(_id), api);
    expect(find.text('Estimate at 7.1 %'), findsOneWidget);
    await tester.tap(find.text('Show the calculation'));
    await tester.pumpAndSettle();
    expect(find.text('B(y+1) = (B(y) + C) × (1 + r)'), findsOneWidget);
    expect(find.text('Year 1'), findsOneWidget);
    expect(find.text('Yearly contribution'), findsOneWidget);
  });

  testWidgets('the values chart has a spoken summary and a list', (
    WidgetTester tester,
  ) async {
    final SemanticsHandle semantics = tester.ensureSemantics();
    final _FakeApi api = _FakeApi(
      detail: _detail(
        series: <Object?>[
          <String, Object?>{'date': '2026-09-01', 'value': _m('100.00')},
          <String, Object?>{'date': '2026-10-01', 'value': _m('120.00')},
        ],
      ),
    );
    await pump(tester, AppRoutes.holding(_id), api);
    expect(find.bySemanticsLabel(RegExp(r'^Chart: 2 values')), findsOneWidget);
    semantics.dispose();
  });

  testWidgets('maturity calculation lists its inputs', (
    WidgetTester tester,
  ) async {
    await pump(tester, AppRoutes.holding(_id), _FakeApi());
    await tester.tap(find.text('Show the calculation'));
    await tester.pumpAndSettle();
    expect(find.text('Quarterly'), findsOneWidget);
    expect(find.text('60 months, 0 days'), findsOneWidget);
    expect(find.text('20 (4 a year)'), findsOneWidget);
  });

  testWidgets('a converted total names its rates and what is left out', (
    WidgetTester tester,
  ) async {
    await pump(tester, AppRoutes.netWorth, _FakeApi());
    expect(find.text('Converted total in USD'), findsOneWidget);
    expect(find.textContaining('1 INR = 0.012 USD'), findsOneWidget);
    expect(find.text('Left out (no rate): AED'), findsOneWidget);
    expect(find.text('Range'), findsOneWidget);
    expect(find.text('Converted total'), findsOneWidget);
  });

  group('net-worth Home card', () {
    Future<void> card(WidgetTester tester, _FakeApi api) async {
      await tester.pumpWidget(
        testApp(
          const Scaffold(body: NetWorthDashboardCard(title: 'Net worth')),
          overrides: <Override>[
            ...signedInOverrides(),
            investmentsApiProvider.overrideWithValue(api),
          ],
        ),
      );
      await tester.pumpAndSettle();
    }

    testWidgets('data', (WidgetTester tester) async {
      await card(tester, _FakeApi());
      expect(find.text('INR'), findsOneWidget);
      expect(find.text(en.invRecordedNote), findsOneWidget);
    });

    testWidgets('empty', (WidgetTester tester) async {
      await card(tester, _FakeApi(emptyNetWorth: true));
      expect(find.text(en.invNetWorthEmpty), findsOneWidget);
    });

    testWidgets('permission denied', (WidgetTester tester) async {
      await card(
        tester,
        _FakeApi(
          netWorthError: const ApiException(
            kind: ApiErrorKind.server,
            code: ErrorObjectCode.forbidden,
          ),
        ),
      );
      expect(find.text(en.errorPermissionTitle), findsOneWidget);
      expect(find.text(en.actionRetry), findsOneWidget);
    });

    testWidgets('error', (WidgetTester tester) async {
      await card(
        tester,
        _FakeApi(netWorthError: const ApiException(kind: ApiErrorKind.network)),
      );
      expect(find.text(en.errorOfflineBody), findsOneWidget);
      expect(find.text(en.actionRetry), findsOneWidget);
    });
  });
}

extension on Detail {
  Detail copyWithCode(String code) => Detail(code: code, message: message);
}
