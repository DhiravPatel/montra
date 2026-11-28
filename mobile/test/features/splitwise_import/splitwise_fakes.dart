import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/splitwise_import/data/splitwise_import_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/group_money_fakes.dart';

// Splitwise import fixtures for the Goa trip (Asha, Ravi and Meera).

class MockSplitwiseImportApi extends Mock implements SplitwiseImportApi {}

/// The import.
const String kBatch = 'swb-1';

/// Registers fallback values for `any()`.
void registerSplitwiseFallbacks() {
  registerFallbackValue(const SplitwiseUpdateInput(version: 1));
  registerFallbackValue(SplitwiseImportStep.confirm);
}

/// A member check row.
Map<String, Object?> memberCheckJson(
  String name, {
  String? userId,
  String imported = '1500.00',
  String total = '1500.00',
  String currency = 'INR',
}) {
  final int diffMinor =
      (double.parse(imported) * 100).round() -
      (double.parse(total) * 100).round();
  final String diff = (diffMinor / 100).toStringAsFixed(2);
  return <String, Object?>{
    'name': name,
    'user_id': ?userId,
    'imported': moneyJson(imported, currency: currency),
    'file_total': moneyJson(total, currency: currency),
    'difference': moneyJson(diff, currency: currency),
    'equal': diffMinor == 0,
  };
}

/// A `SplitwiseBatchDTO`. By default a draft of three names, all mapped
/// (Asha suggested), balanced and with nothing blocking confirm.
Map<String, Object?> batchJson({
  String id = kBatch,
  String status = 'draft',
  List<Map<String, Object?>>? members,
  List<String> unmapped = const <String>[],
  List<Map<String, Object?>> rates = const <Map<String, Object?>>[],
  List<String> blockers = const <String>[],
  bool balanced = true,
  List<Map<String, Object?>>? checkMembers,
  List<Map<String, Object?>> skipped = const <Map<String, Object?>>[],
  int skippedCount = 0,
  int importedCount = 0,
  bool canUndo = false,
  String? undoBlocked,
  String? duplicateOf,
  int version = 3,
}) => <String, Object?>{
  'id': id,
  'group_id': gid,
  'status': status,
  'file_name': 'goa-trip_2026-11-18_export.csv',
  'parser_version': 'splitwise-csv/1',
  'created_at': '2026-11-18T08:00:00Z',
  'created_by': me,
  'members':
      members ??
      <Object?>[
        <String, Object?>{'name': 'Asha', 'user_id': me, 'suggested': true},
        <String, Object?>{
          'name': 'Ravi K',
          'user_id': ravi,
          'suggested': false,
        },
        <String, Object?>{
          'name': 'Meera',
          'user_id': meera,
          'suggested': false,
        },
      ],
  'unmapped': unmapped,
  'rates': rates,
  'preview': <String, Object?>{
    'group_currency': 'INR',
    'expenses': 12,
    'net_expenses': 1,
    'payments': 3,
    'already_imported': 0,
    'date_from': '2026-10-01',
    'date_to': '2026-11-10',
    'currencies': <String>['INR'],
    'checks': <Object?>[
      <String, Object?>{
        'currency': 'INR',
        'equal': balanced,
        'missing_total': false,
        'members':
            checkMembers ??
            <Object?>[
              memberCheckJson('Asha', userId: me),
              memberCheckJson(
                'Ravi K',
                userId: ravi,
                imported: '-500.00',
                total: '-500.00',
              ),
              memberCheckJson(
                'Meera',
                userId: meera,
                imported: '-1000.00',
                total: '-1000.00',
              ),
            ],
      },
    ],
    'group_change': <Object?>[
      <String, Object?>{
        'name': 'Asha',
        'user_id': me,
        'change': moneyJson('1500.00'),
      },
      <String, Object?>{
        'name': 'Ravi K',
        'user_id': ravi,
        'change': moneyJson('-500.00'),
      },
    ],
    'skipped': skipped,
    'skipped_count': skippedCount,
    'balanced': balanced,
  },
  'duplicate_of': ?duplicateOf,
  'blockers': blockers,
  'imported_count': importedCount,
  if (status == 'imported' || status == 'undone')
    'imported_at': '2026-11-18T09:00:00Z',
  if (status == 'imported' || status == 'undone') 'imported_by': me,
  if (status == 'undone') 'undone_at': '2026-11-18T10:00:00Z',
  if (status == 'undone') 'undone_by': me,
  'can_undo': canUndo,
  'undo_blocked': ?undoBlocked,
  'version': version,
};

/// A decoded [batchJson].
SplitwiseBatchDto batch({
  String status = 'draft',
  List<Map<String, Object?>>? members,
  List<String> unmapped = const <String>[],
  List<Map<String, Object?>> rates = const <Map<String, Object?>>[],
  List<String> blockers = const <String>[],
  bool balanced = true,
  List<Map<String, Object?>>? checkMembers,
  List<Map<String, Object?>> skipped = const <Map<String, Object?>>[],
  int skippedCount = 0,
  int importedCount = 0,
  bool canUndo = false,
  String? undoBlocked,
  String? duplicateOf,
  int version = 3,
}) => SplitwiseBatchDto.fromJson(
  batchJson(
    status: status,
    members: members,
    unmapped: unmapped,
    rates: rates,
    blockers: blockers,
    balanced: balanced,
    checkMembers: checkMembers,
    skipped: skipped,
    skippedCount: skippedCount,
    importedCount: importedCount,
    canUndo: canUndo,
    undoBlocked: undoBlocked,
    duplicateOf: duplicateOf,
    version: version,
  ),
);

/// A `SplitwiseBatchSummaryDTO` (history row).
SplitwiseBatchSummaryDto summary({
  String id = kBatch,
  String status = 'imported',
  bool canUndo = true,
  String? undoBlocked,
  int importedCount = 15,
  int version = 4,
}) => SplitwiseBatchSummaryDto.fromJson(<String, Object?>{
  'id': id,
  'status': status,
  'file_name': 'goa-trip_2026-11-18_export.csv',
  'created_by': me,
  'created_at': '2026-11-18T08:00:00Z',
  'expenses': 12,
  'payments': 3,
  'skipped': 2,
  'imported_count': importedCount,
  if (status == 'imported' || status == 'undone')
    'imported_at': '2026-11-18T09:00:00Z',
  if (status == 'undone') 'undone_at': '2026-11-18T10:00:00Z',
  'can_undo': canUndo,
  'undo_blocked': ?undoBlocked,
  'version': version,
});

/// A coded server refusal.
ApiException splitwiseError(
  ErrorObjectCode code, {
  String? detail,
  Map<String, String>? params,
  int status = 422,
}) => ApiException(
  kind: ApiErrorKind.server,
  code: code,
  statusCode: status,
  message: 'Server message',
  details: <Detail>[
    if (detail != null)
      Detail(code: detail, message: 'Server message', params: params),
  ],
  requestId: 'req-err',
);
