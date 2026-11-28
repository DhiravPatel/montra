import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/money_map/data/money_map_api.dart';

/// Mock of the Money Map API.
class MockMoneyMapApi extends Mock implements MoneyMapApi {}

/// Fallback values for mocktail matchers.
void registerMoneyMapFallbacks() {
  registerFallbackValue(
    const MoneyMapEntryInput(
      section: MoneyMapEntryInputSection.accounts,
      fields: MoneyMapFields(),
    ),
  );
  registerFallbackValue(
    const MoneyMapEntryPatch(fields: MoneyMapFields(), version: 1),
  );
  registerFallbackValue(
    const MoneyMapRulesInput(
      version: 1,
      enabled: true,
      inactivityDays: 90,
      waitingDays: 7,
      requestMode: MoneyMapRulesInputRequestMode.anyOne,
      notifyContacts: false,
    ),
  );
  registerFallbackValue(
    const MoneyMapContactPatch(
      sections: <MoneyMapContactPatchSectionsItem>[],
      version: 1,
    ),
  );
  registerFallbackValue(
    const MoneyMapContactInput(
      userId: 'u',
      sections: <MoneyMapContactInputSectionsItem>[],
    ),
  );
}

const List<String> _sections = <String>[
  'accounts',
  'insurance',
  'investments',
  'liabilities',
  'owed_to_me',
  'recurring',
  'valuables',
  'people',
  'letter',
];

/// A home screen JSON object: accounts is the one filled section and the
/// sections in [notRelevant] don't count; [requestMode] is who can ask
/// (`any_one` or `two_required`).
Map<String, Object?> moneyMapHomeJson({
  bool started = true,
  String state = 'active_owner',
  String? waitingEndsAt,
  String? releasedAt,
  List<Map<String, Object?>> contacts = const <Map<String, Object?>>[],
  List<Map<String, Object?>> requests = const <Map<String, Object?>>[],
  bool consentRecorded = false,
  bool rulesSaved = false,
  int version = 3,
  String requestMode = 'any_one',
  int inactivityDays = 90,
  List<String> notRelevant = const <String>['investments'],
}) => <String, Object?>{
  'started': started,
  'sections': <Object?>[
    for (final String s in _sections)
      <String, Object?>{
        'key': s,
        'relevant': !notRelevant.contains(s),
        'filled': s == 'accounts',
        'entries': s == 'accounts' ? 2 : 0,
        'automatic': 0,
      },
  ],
  'completeness': <String, Object?>{
    'filled': started ? 1 : 0,
    'relevant': _sections.length - notRelevant.length,
    'percent': started ? 100 ~/ (_sections.length - notRelevant.length) : 0,
  },
  'letter_written': false,
  if (started) 'last_reviewed_at': '2026-11-18T10:00:00Z',
  if (started) 'next_review_on': '2027-05-18',
  'rules': <String, Object?>{
    'enabled': rulesSaved,
    'inactivity_days': inactivityDays,
    'waiting_days': 7,
    'request_mode': requestMode,
    'notify_contacts': false,
    'check_ins': 3,
    'grace_days': 14,
    if (rulesSaved) 'saved_at': '2026-11-18T10:00:00Z',
  },
  'consent': <String, Object?>{
    'type': 'money_map_release',
    'version': '2026-11-18',
    'recorded': consentRecorded,
  },
  'release': <String, Object?>{
    'state': state,
    'state_changed_at': '2026-11-18T10:00:00Z',
    'check_ins_sent': state == 'active_owner' ? 0 : 3,
    'waiting_ends_at': ?waitingEndsAt,
    'released_at': ?releasedAt,
  },
  'contacts': contacts,
  'pending_requests': requests,
  'disclaimer':
      'This is not a will or a legal nomination. Update nominations with '
      'your bank and insurer too.',
  'version': version,
};

/// A home screen.
MoneyMapHome moneyMapHome({
  bool started = true,
  String state = 'active_owner',
  String? waitingEndsAt,
  String? releasedAt,
  List<Map<String, Object?>> contacts = const <Map<String, Object?>>[],
  List<Map<String, Object?>> requests = const <Map<String, Object?>>[],
  bool consentRecorded = false,
  bool rulesSaved = false,
  int version = 3,
  String requestMode = 'any_one',
  int inactivityDays = 90,
  List<String> notRelevant = const <String>['investments'],
}) => MoneyMapHome.fromJson(
  moneyMapHomeJson(
    started: started,
    state: state,
    waitingEndsAt: waitingEndsAt,
    releasedAt: releasedAt,
    contacts: contacts,
    requests: requests,
    consentRecorded: consentRecorded,
    rulesSaved: rulesSaved,
    version: version,
    requestMode: requestMode,
    inactivityDays: inactivityDays,
    notRelevant: notRelevant,
  ),
);

/// A trusted contact (owner side).
Map<String, Object?> moneyMapContactJson({
  String id = 'mc-1',
  String status = 'accepted',
  String name = 'Asha',
  String? respondedAt,
}) => <String, Object?>{
  'id': id,
  'user_id': 'user-$id',
  'display_name': name,
  'status': status,
  'sections': <Object?>['accounts', 'letter'],
  'invited_at': '2026-11-18T10:00:00Z',
  'responded_at': ?respondedAt,
  'version': 2,
};

/// A pending request (owner side).
Map<String, Object?> moneyMapRequestJson({String id = 'rq-1'}) =>
    <String, Object?>{
      'id': id,
      'contact_id': 'mc-1',
      'contact_name': 'Asha',
      'status': 'pending',
      'note': "He's in hospital",
      'requested_at': '2026-11-18T10:00:00Z',
    };

/// Someone who trusts the user (contact side).
MoneyMapTrustedPerson trustedPerson({
  String contactId = 'mc-1',
  String status = 'accepted',
  String state = 'nothing_visible',
  bool canRequest = false,
  String? snapshotId,
  String owner = 'Ravi',
  int version = 1,
  bool? requested,
  String? blockedUntil,
}) => MoneyMapTrustedPerson.fromJson(<String, Object?>{
  'contact_id': contactId,
  'owner_user_id': 'owner-1',
  'owner_name': owner,
  'status': status,
  'state': state,
  'can_request': canRequest,
  'requested': requested ?? state == 'waiting',
  'request_blocked_until': ?blockedUntil,
  'invited_at': '2026-11-18T10:00:00Z',
  'version': version,
  'snapshot_id': ?snapshotId,
  if (snapshotId != null) 'snapshot_kind': 'release',
  if (snapshotId != null) 'snapshot_at': '2026-11-18T10:00:00Z',
});

/// A released copy (`kind` preview for the owner's preview). With
/// [masked] the server masked text that looked like a full number: the
/// accounts section also holds an account pulled from Montra whose name
/// was "SBI 30012345678901" and shows as "SBI ••••8901".
MoneyMapDocument moneyMapDocument({
  String kind = 'release',
  bool masked = false,
}) => MoneyMapDocument.fromJson(<String, Object?>{
  'owner_name': 'Ravi',
  'kind': kind,
  'snapshot_at': '2026-11-18T10:00:00Z',
  'disclaimer': 'This is not a will or a legal nomination.',
  'masked': masked,
  'sections': <Object?>[
    <String, Object?>{
      'key': 'accounts',
      'masked': masked,
      'items': <Object?>[
        <String, Object?>{
          'fields': <String, Object?>{
            'type': 'savings',
            'label': 'HDFC savings',
            'last4': '1234',
            'nominee': 'Asha',
          },
        },
        if (masked)
          <String, Object?>{
            'source_type': 'account',
            'record': <String, Object?>{
              'id': 'acc-sbi',
              'kind': 'account',
              'name': 'SBI ••••8901',
              'account_type': 'savings',
              'available': true,
            },
            'fields': <String, Object?>{'nominee': 'Asha'},
          },
      ],
    },
    <String, Object?>{
      'key': 'letter',
      'masked': false,
      'items': <Object?>[],
      'letter': 'The papers are in the blue file.',
    },
  ],
});

/// A section with one typed entry (`en-1`, a savings account called
/// [label] at [entryVersion]).
MoneyMapSection moneyMapSection({
  String key = 'accounts',
  String label = 'HDFC',
  int entryVersion = 1,
  bool relevant = true,
}) => MoneyMapSection.fromJson(<String, Object?>{
  'key': key,
  'relevant': relevant,
  'filled': true,
  'version': 3,
  'automatic': <Object?>[],
  'entries': <Object?>[
    <String, Object?>{
      'id': 'en-1',
      'section': key,
      'fields': <String, Object?>{'type': 'savings', 'label': label},
      'version': entryVersion,
      'created_at': '2026-11-18T10:00:00Z',
      'updated_at': '2026-11-18T10:00:00Z',
    },
  ],
});
