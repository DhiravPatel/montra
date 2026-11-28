import type { NamespaceTranslation } from '../../types';
import type en from '../en/cashCounter';

/** Hindi `cashCounter` messages; missing keys fall back to English. */
const messages = {
  'cashCounter.total': 'कुल गिनती',
  'cashCounter.empty': 'अभी कोई मूल्यवर्ग नहीं। अपने पास के नोट और सिक्के जोड़ें।',
  'cashCounter.note': 'नोट',
  'cashCounter.coin': 'सिक्का',
  'cashCounter.noteName': '{value} का नोट',
  'cashCounter.coinName': '{value} का सिक्का',
  'cashCounter.less': 'एक {name} कम',
  'cashCounter.more': 'एक {name} और',
  'cashCounter.quantity': 'कितने {name}',
  'cashCounter.subtotal': 'उप-योग',
  'cashCounter.addKind': 'नोट या सिक्का',
  'cashCounter.addValue': 'मूल्यवर्ग जोड़ें',
  'cashCounter.add': 'जोड़ें',
  'cashCounter.added': 'मूल्यवर्ग जोड़ा गया।',
  'cashCounter.addInvalid': 'नोट या सिक्के पर छपा मूल्य लिखें।',
  'cashCounter.addDuplicate': 'यह मूल्यवर्ग काउंटर पर पहले से है।',
} as const satisfies NamespaceTranslation<typeof en>;

export default messages;
