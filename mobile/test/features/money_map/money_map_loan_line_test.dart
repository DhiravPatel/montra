import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations_en.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations_hi.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/money_map/domain/money_map_display.dart';

/// An open loan (Loans & EMI Planner) is included automatically in Loans
/// and liabilities: its kind, type, what is owed and the next EMI, in
/// words (never a loan or account number).
void main() {
  final MoneyMapLive loan = MoneyMapLive.fromJson(<String, dynamic>{
    'kind': 'loan',
    'id': '00000000-0000-4000-8000-000000000001',
    'available': true,
    'name': 'HDFC Home Loan',
    'loan_type': 'home',
    'amount': <String, dynamic>{
      'amount': '300000.00',
      'amount_minor': 30000000,
      'currency': 'INR',
    },
    'frequency': 'monthly',
    'next_date': '2026-12-10',
    'status': 'active',
  });

  test('a loan reads as a loan with its type and next EMI', () {
    expect(loan.kind, MoneyMapLiveKind.loan);
    final String line = moneyMapLiveLine(AppLocalizationsEn(), loan);
    expect(line, startsWith('Loan · Home loan'));
    expect(line, contains('300000.00 INR'));
    expect(line, contains('next EMI 2026-12-10'));
  });

  test('in Hindi', () {
    final String line = moneyMapLiveLine(AppLocalizationsHi(), loan);
    expect(line, startsWith('लोन'));
    expect(line, contains('अगली EMI'));
  });

  group('pulled account types and frequencies read as words', () {
    MoneyMapLive live(Map<String, dynamic> extra) =>
        MoneyMapLive.fromJson(<String, dynamic>{
          'id': '00000000-0000-4000-8000-000000000002',
          'available': true,
          'name': 'Record',
          ...extra,
        });

    test('in English', () {
      final String account = moneyMapLiveLine(
        AppLocalizationsEn(),
        live(<String, dynamic>{
          'kind': 'account',
          'account_type': 'digital_wallet',
        }),
      );
      expect(account, contains('Digital wallet'));
      expect(account, isNot(contains('digital_wallet')));
      final String bill = moneyMapLiveLine(
        AppLocalizationsEn(),
        live(<String, dynamic>{'kind': 'bill', 'frequency': 'semiannual'}),
      );
      expect(bill, contains('Every 6 months'));
      expect(bill, isNot(contains('semiannual')));
    });

    test('in Hindi', () {
      final AppLocalizationsHi hi = AppLocalizationsHi();
      expect(
        moneyMapLiveLine(
          hi,
          live(<String, dynamic>{'kind': 'account', 'account_type': 'savings'}),
        ),
        contains(hi.accountTypeSavings),
      );
      expect(
        moneyMapLiveLine(
          hi,
          live(<String, dynamic>{
            'kind': 'subscription',
            'frequency': 'yearly',
          }),
        ),
        contains(hi.frequencyYearly),
      );
    });

    test('a value this app does not know keeps its words', () {
      final AppLocalizationsEn en = AppLocalizationsEn();
      expect(moneyMapLiveAccountType(en, 'brokerage_cash'), 'brokerage cash');
      expect(moneyMapLiveFrequency(en, 'every_fortnight'), 'every fortnight');
      for (final String t in <String>[
        'cash',
        'bank',
        'savings',
        'credit_card',
        'debit_card',
        'prepaid_card',
        'digital_wallet',
        'upi',
        'loan',
        'investment',
        'household_ledger',
        'custom',
      ]) {
        expect(moneyMapLiveAccountType(en, t), isNot(contains('_')), reason: t);
      }
    });
  });

  test('every loan type has a label', () {
    for (final MoneyMapLiveLoanType t in MoneyMapLiveLoanType.values) {
      expect(moneyMapLoanTypeLabel(AppLocalizationsEn(), t), isNotEmpty);
    }
  });
}
