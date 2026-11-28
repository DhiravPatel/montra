import 'package:montra_mobile/core/api/generated/models.dart';

import 'finance_fakes.dart';

/// A `TransferPairLeg` JSON object.
Map<String, Object?> pairLegJson({
  required String id,
  required bool out,
  String accountId = 'acc-1',
  String accountName = 'HDFC Bank',
  String amount = '25000.00',
  String localDate = '2026-11-12',
  String? description = 'NEFT TRF TO ICICI',
  int version = 1,
}) => <String, Object?>{
  'transaction_id': id,
  'account_id': accountId,
  'account_name': accountName,
  'type': out ? 'expense' : 'income',
  'direction': out ? 'outflow' : 'inflow',
  'amount': moneyJson(amount),
  'local_date': localDate,
  'description': ?description,
  'source': 'import',
  'version': version,
};

/// A `TransferPairSuggestion` JSON object (HDFC → ICICI, one day apart).
Map<String, Object?> suggestionJson({
  String from = 'tx-out',
  String to = 'tx-in',
}) => <String, Object?>{
  'from': pairLegJson(id: from, out: true, version: 3),
  'to': pairLegJson(
    id: to,
    out: false,
    accountId: 'acc-2',
    accountName: 'ICICI Savings',
    localDate: '2026-11-13',
    description: 'NEFT CR HDFC',
    version: 2,
  ),
  'amount': moneyJson('25000.00'),
  'days_apart': 1,
  'confidence': '0.880',
  'reason_codes': <String>[
    'same_amount_and_currency',
    'one_day_apart',
    'transfer_wording',
  ],
  'reasons': <String>[
    'Same amount and currency on two of your accounts',
    'One day apart',
    'The description reads like a transfer',
  ],
};

/// A `TransferPairSuggestion`.
TransferPairSuggestion suggestion({
  String from = 'tx-out',
  String to = 'tx-in',
}) => TransferPairSuggestion.fromJson(suggestionJson(from: from, to: to));

/// A converted transfer's `TransferDTO` JSON object.
Map<String, Object?> convertedTransferJson({String status = 'posted'}) =>
    <String, Object?>{
      'id': 'tr-1',
      'from_account_id': 'acc-1',
      'to_account_id': 'acc-2',
      'from_transaction_id': 'tx-out',
      'to_transaction_id': 'tx-in',
      'from_amount': moneyJson('25000.00'),
      'to_amount': moneyJson('25000.00'),
      'status': status,
      'local_date': '2026-11-12',
      'description': 'NEFT TRF TO ICICI',
      'conversion_id': 'conv-1',
      'created_at': '2026-11-17T06:00:00Z',
    };

/// A `TransferConversionDTO` JSON object.
Map<String, Object?> conversionJson({
  String status = 'active',
  String transfer = 'posted',
}) => <String, Object?>{
  'id': 'conv-1',
  'transfer_id': 'tr-1',
  'from_transaction_id': 'tx-out',
  'to_transaction_id': 'tx-in',
  'origin': 'suggestion',
  'status': status,
  'transfer': convertedTransferJson(status: transfer),
  'created_at': '2026-11-17T06:00:00Z',
  if (status == 'undone') 'undone_at': '2026-11-17T07:00:00Z',
};
