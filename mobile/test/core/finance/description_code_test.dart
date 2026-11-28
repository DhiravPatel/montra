import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/description_code.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_display.dart';

import '../../helpers/finance_fakes.dart';

/// Transactions Montra records for the person (Cash Drawer) carry a
/// description code instead of stored English, named in the interface
/// language.
void main() {
  final AppLocalizations en = lookupAppLocalizations(const Locale('en'));
  final AppLocalizations hi = lookupAppLocalizations(const Locale('hi'));

  TransactionDto coded(String code, {String? description, String? merchant}) =>
      TransactionDto.fromJson(<String, Object?>{
        ...transaction(
          type: code == 'cash_count_unexplained' ? 'adjustment' : 'transfer',
          merchant: merchant,
          description: description,
          categoryId: null,
          categoryName: null,
        ).toJson(),
        'description_code': code,
      });

  test('every code has an English and a different Hindi name', () {
    for (final String code in <String>[
      'atm_withdrawal',
      'cash_deposit',
      'atm_fee',
      'cash_count_unexplained',
    ]) {
      final String? e = descriptionCodeLabel(en, code);
      final String? h = descriptionCodeLabel(hi, code);
      expect(e, isNotNull, reason: code);
      expect(h, isNotNull, reason: code);
      expect(h, isNot(e), reason: code);
    }
    expect(descriptionCodeLabel(en, null), isNull);
    expect(descriptionCodeLabel(en, 'from_a_newer_server'), isNull);
  });

  test('the title names a coded transaction in the interface language', () {
    expect(transactionTitle(en, coded('atm_withdrawal')), 'ATM withdrawal');
    expect(transactionTitle(hi, coded('atm_withdrawal')), 'ATM निकासी');
    expect(
      transactionTitle(hi, coded('cash_count_unexplained')),
      'नकदी का अस्पष्ट अंतर',
    );
  });

  test('a merchant or the person\'s own description comes first', () {
    expect(
      transactionTitle(hi, coded('atm_withdrawal', description: 'SBI ATM')),
      'SBI ATM',
    );
    expect(transactionTitle(hi, coded('atm_fee', merchant: 'HDFC')), 'HDFC');
  });
}
