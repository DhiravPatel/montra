import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/insights/data/insights_api.dart';
import 'package:montra_mobile/features/insights/domain/insight_explanations.dart';
import 'package:montra_mobile/features/insights/domain/insight_messages.dart';

import '../../helpers/insights_feature_fakes.dart';
import '../../helpers/router_app.dart';

Map<String, Object?> _m(String amount) => <String, Object?>{
  'amount_minor': (double.parse(amount) * 100).round(),
  'amount': amount,
  'currency': 'INR',
};

/// The overlapping-subscriptions suggestion as the API sends it (round 9).
InsightDto overlapInsight() => InsightDto.fromJson(<String, Object?>{
  ...insightJson(id: 'ins-save'),
  'kind': 'savings',
  'subtype': 'overlapping_subscriptions',
  'severity': 'info',
  'title': '2 Entertainment subscriptions may overlap',
  'message_code': 'overlapping_subscriptions',
  'rule_code': '2_renewing_subscriptions_same_category',
  'message_params': <String, Object?>{
    'category_id': 'cat-ent',
    'category_name': 'Entertainment',
    'count': 2,
    'monthly_total': _m('773.92'),
    'cheapest_name': 'Prime',
    'cheapest_subscription_id': 'sub-prime',
    'monthly': _m('124.92'),
    'six_months': _m('749.50'),
    'twelve_months': _m('1499.00'),
  },
  'evidence': <String, Object?>{
    'category_id': 'cat-ent',
    'subscription_ids': <String>['sub-netflix', 'sub-prime'],
    'rule': 'at least 2 renewing subscriptions in the same category',
    'amounts': <String, Object?>{
      'monthly_total': _m('773.92'),
      'monthly': _m('124.92'),
    },
  },
  'period_start': null,
  'period_end': null,
  'savings': <String, Object?>{
    'projection': 'saving',
    'monthly': _m('124.92'),
    'horizon': <Object?>[
      <String, Object?>{'months': 1, 'amount': _m('124.92')},
      <String, Object?>{'months': 6, 'amount': _m('749.50')},
      <String, Object?>{'months': 12, 'amount': _m('1499.00')},
    ],
    'calculation': <String, Object?>{
      'inputs': <Object?>[
        <String, Object?>{
          'code': 'subscription_price',
          'amount': _m('649.00'),
          'ref': <String, Object?>{'type': 'subscription', 'id': 'sub-netflix'},
          'params': <String, Object?>{
            'name': 'Netflix',
            'billing_frequency': 'monthly',
          },
        },
        <String, Object?>{
          'code': 'subscription_price',
          'amount': _m('1499.00'),
          'ref': <String, Object?>{'type': 'subscription', 'id': 'sub-prime'},
          'params': <String, Object?>{
            'name': 'Prime',
            'billing_frequency': 'yearly',
          },
        },
      ],
      'steps': <Object?>[
        <String, Object?>{
          'code': 'monthly_equivalent',
          'op': 'multiply_ratio',
          'operands': <Object?>[_m('1499.00')],
          'numerator': 1,
          'denominator': 12,
          'result': _m('124.92'),
        },
        <String, Object?>{
          'code': 'saving',
          'op': 'minimum',
          'operands': <Object?>[_m('649.00'), _m('124.92')],
          'result': _m('124.92'),
        },
      ],
      'rates': <Object?>[
        <String, Object?>{
          'base': _m('1499.00'),
          'numerator': 1,
          'denominator': 12,
        },
      ],
      'result': _m('124.92'),
      'rounding': 'half_away_from_zero',
    },
    'assumptions': <Object?>[
      <String, Object?>{
        'code': 'cancel_cheapest_only',
        'params': <String, Object?>{'name': 'Prime'},
      },
      <String, Object?>{'code': 'not_guaranteed'},
    ],
    'trade_offs': <Object?>[
      <String, Object?>{
        'code': 'lose_access_to_service',
        'params': <String, Object?>{'name': 'Prime'},
      },
      <String, Object?>{'code': 'cancellation_fees_unknown'},
    ],
  },
  'evidence_refs': <Object?>[
    <String, Object?>{'type': 'category', 'id': 'cat-ent'},
    <String, Object?>{'type': 'subscription', 'id': 'sub-netflix'},
    <String, Object?>{'type': 'subscription', 'id': 'sub-prime'},
  ],
});

/// An off-season premium with its time-of-year note.
InsightDto seasonalInsight() => InsightDto.fromJson(<String, Object?>{
  ...insightJson(id: 'ins-season'),
  'seasonality': <String, Object?>{
    'code': 'no_seasonal_pattern',
    'params': <String, Object?>{
      'years_compared': 1,
      'window_days': 30,
      'compared': _m('12500.00'),
      'reference_months': <String>['2025-11'],
    },
  },
  'evidence_refs': <Object?>[
    <String, Object?>{'type': 'transaction', 'id': 'tx-1'},
    <String, Object?>{'type': 'category', 'id': 'cat-1'},
  ],
});

const List<String> _assumptions = <String>[
  'past_records_only',
  'not_guaranteed',
  'same_currency_only',
  'monthly_equivalent_from_billing_frequency',
  'prices_as_recorded',
  'no_price_changes',
  'trial_counted_at_post_trial_price',
  'future_periods_like_average',
  'monthly_equivalent_from_budget_period',
  'spending_kept_within_limit',
  'overlap_by_category_only',
  'cancel_cheapest_only',
  'usual_is_median_of_months',
  'spending_returns_to_usual',
  'earlier_amount_obtainable',
  'increase_continues',
  'monthly_equivalent_from_frequency',
  'fees_continue_at_average',
  'fees_avoidable_unknown',
];

const List<String> _tradeOffs = <String>[
  'stops_future_renewals_only',
  'lose_access_to_service',
  'cancellation_fees_unknown',
  'spending_less_means_doing_without',
  'raising_limit_instead_removes_prompt',
  'services_may_differ',
  'shared_plan_unknown',
  'one_off_costs_may_explain',
  'switching_provider_effort',
  'lower_plan_fewer_features',
  'some_fees_unavoidable',
  'may_need_balance_or_plan_change',
];

/// Params every assumption may refer to.
const Map<String, Object?> _noteParams = <String, Object?>{
  'currency': 'INR',
  'periods': 3,
  'months': 3,
  'budget_period': 'monthly',
  'category_name': 'Entertainment',
  'name': 'Prime',
  'frequency': 'biweekly',
  'month': '2026-10',
};

void main() {
  setUpAll(initializeDateFormatting);

  group('savings and seasonality codes', () {
    for (final String lang in <String>['en', 'hi']) {
      test('every code has its own text ($lang)', () {
        final AppLocalizations l10n = lookupAppLocalizations(Locale(lang));
        for (final String code in _assumptions) {
          final String text = savingsAssumptionText(
            l10n,
            CodedNoteDto.fromJson(<String, Object?>{
              'code': code,
              'params': _noteParams,
            }),
          );
          expect(text, isNot(humanizeInsightCode(code)), reason: code);
        }
        for (final String code in _tradeOffs) {
          final String text = savingsTradeOffText(
            l10n,
            CodedNoteDto.fromJson(<String, Object?>{
              'code': code,
              'params': _noteParams,
            }),
            locale: lang,
          );
          expect(text, isNot(humanizeInsightCode(code)), reason: code);
        }
        for (final String code in <String>[
          'subscription_price',
          'period_overspend',
          'month_total',
          'usual_month_total',
          'payment',
          'previous_payment',
        ]) {
          // English names can read like the code itself; Hindi proves a translation.
          expect(
            savingsInputLabel(l10n, code),
            lang == 'hi' ? isNot(humanizeInsightCode(code)) : isNotEmpty,
          );
        }
        for (final String code in <String>[
          'monthly_equivalent',
          'total',
          'monthly_total',
          'saving',
          'total_overspend',
          'per_period_average',
          'usual_month',
          'increase',
          'monthly_average',
        ]) {
          expect(
            savingsStepLabel(l10n, code),
            lang == 'hi' ? isNot(humanizeInsightCode(code)) : isNotEmpty,
          );
        }
        for (final String code in <String>[
          'overlapping_subscriptions',
          'category_above_median',
          'recurring_bill_increase',
          'fees_paid',
        ]) {
          expect(insightSubtypeLabel(l10n, code), isNot(code), reason: code);
        }
        for (final String code in <String>[
          '2_renewing_subscriptions_same_category',
          'last_month_30_above_3_month_median',
          'latest_payment_5_above_previous',
          'fees_category_last_3_months',
        ]) {
          expect(insightRuleText(l10n, code), isNotNull, reason: code);
        }
        final String seasonal = seasonalityText(
          l10n,
          SeasonalityDto.fromJson(<String, Object?>{
            'code': 'seasonal_history_insufficient',
            'params': <String, Object?>{
              'history_months': 8,
              'required_months': 12,
            },
          }),
          numberLocale: lang,
        );
        expect(seasonal, isNot(l10n.insightSeasonUnknown));
        expect(seasonal, contains('12'));
      });
    }

    test('unknown codes read as words, never fail', () {
      final AppLocalizations l10n = lookupAppLocalizations(const Locale('en'));
      expect(
        savingsAssumptionText(
          l10n,
          CodedNoteDto.fromJson(<String, Object?>{'code': 'brand_new_one'}),
        ),
        'Brand new one',
      );
      expect(savingsStepLabel(l10n, 'divide_all'), 'Divide all');
      expect(
        seasonalityText(
          l10n,
          SeasonalityDto.fromJson(<String, Object?>{
            'code': 'leap_year',
            'params': <String, Object?>{},
          }),
          numberLocale: 'en',
        ),
        l10n.insightSeasonUnknown,
      );
    });

    test('the overlap message is localized from its params', () {
      final AppLocalizations l10n = lookupAppLocalizations(const Locale('en'));
      final InsightText text = insightText(
        l10n,
        overlapInsight(),
        locale: 'en',
      );
      expect(text.title, '2 Entertainment subscriptions may overlap');
      expect(text.body, contains('Prime'));
      expect(text.body, contains('1,499.00'));
    });
  });

  group('insight detail', () {
    late MockInsightsApi api;

    setUpAll(registerInsightFeatureFallbacks);
    setUp(() => api = MockInsightsApi());

    List<Override> overrides() => <Override>[
      insightsApiProvider.overrideWithValue(api),
    ];

    Future<void> scrollTo(WidgetTester tester, Finder finder) async {
      await tester.scrollUntilVisible(
        finder,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();
    }

    testWidgets('shows the savings horizon, calculation, assumptions, '
        'trade-offs and why', (WidgetTester tester) async {
      final InsightDto item = overlapInsight();
      when(() => api.get(item.id)).thenAnswer((_) async => item);
      final ({Widget app, GoRouter router}) r = routedApp(
        '/insights/${item.id}',
        overrides: overrides(),
      );
      await tester.pumpWidget(r.app);
      await tester.pumpAndSettle();

      expect(
        find.text('2 Entertainment subscriptions may overlap'),
        findsOneWidget,
      );
      await scrollTo(tester, find.text('Savings estimate'));
      expect(find.text('6 months'), findsOneWidget);
      expect(find.textContaining('749.50'), findsWidgets);
      expect(find.text('12 months'), findsOneWidget);
      expect(find.textContaining('1,499.00 × 1 ÷ 12'), findsWidgets);
      await scrollTo(tester, find.textContaining('cheapest one (Prime)'));
      await scrollTo(tester, find.textContaining('lose access to Prime'));
      await scrollTo(tester, find.text('Records this is based on'));
      expect(find.textContaining('Subscription'), findsWidgets);
      // Feedback and the actions are unchanged.
      await scrollTo(tester, find.text('Dismiss'));
      expect(tester.takeException(), isNull);
    });

    testWidgets('notes the time-of-year check of an anomaly', (
      WidgetTester tester,
    ) async {
      final InsightDto item = seasonalInsight();
      when(() => api.get(item.id)).thenAnswer((_) async => item);
      final ({Widget app, GoRouter router}) r = routedApp(
        '/insights/${item.id}',
        overrides: overrides(),
      );
      await tester.pumpWidget(r.app);
      await tester.pumpAndSettle();
      await scrollTo(tester, find.textContaining('nothing similar'));
      await scrollTo(tester, find.text('November 2025'));
      expect(find.text('Savings estimate'), findsNothing);
    });

    for (final Locale locale in <Locale>[
      const Locale('en'),
      const Locale('hi'),
    ]) {
      testWidgets('savings and seasonal details fit at 200% text ($locale)', (
        WidgetTester tester,
      ) async {
        tester.view.physicalSize = const Size(1080, 2340);
        tester.view.devicePixelRatio = 3;
        tester.platformDispatcher.textScaleFactorTestValue = 2;
        addTearDown(tester.view.reset);
        addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
        for (final InsightDto item in <InsightDto>[
          overlapInsight(),
          seasonalInsight(),
        ]) {
          when(() => api.get(item.id)).thenAnswer((_) async => item);
          final ({Widget app, GoRouter router}) r = routedApp(
            '/insights/${item.id}',
            overrides: overrides(),
            locale: locale,
          );
          await tester.pumpWidget(r.app);
          await tester.pumpAndSettle();
          expect(tester.takeException(), isNull);
          for (int i = 0; i < 25; i++) {
            await tester.drag(
              find.byType(Scrollable).first,
              const Offset(0, -500),
            );
            await tester.pumpAndSettle();
          }
          expect(tester.takeException(), isNull);
        }
      });
    }
  });
}
