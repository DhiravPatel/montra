import type { NamespaceTranslation } from '../../types';
import type en from '../en/calendar';

/** Hindi `calendar` messages; missing keys fall back to English. */
const messages = {
  'calendar.title': 'आने वाले',
  'calendar.description':
    'बिल, आवर्ती पैसा, सब्सक्रिप्शन का नवीनीकरण और लक्ष्य की तारीखें एक ही जगह।',
  'calendar.loading': 'आने वाली चीज़ें लोड हो रही हैं…',
  'calendar.error': 'हम आपका कैलेंडर लोड नहीं कर सके',
  'calendar.empty.title': '{month} के लिए कुछ तय नहीं है',
  'calendar.empty.body':
    'अपने बिल और नियमित आय या खर्च जोड़ें, ताकि देय होने से पहले वे यहाँ दिखें।',
  'calendar.previous': 'पिछला महीना',
  'calendar.next': 'अगला महीना',
  'calendar.thisMonth': 'यह महीना',
  'calendar.showing': '{month} दिखाया जा रहा है',
  'calendar.today': 'आज',
  'calendar.projectedNote': 'अनुमानित आइटम शेड्यूल से निकाले गए हैं और अभी बने नहीं हैं।',
  'calendar.kind.recurring': 'आवर्ती',
  'calendar.kind.bill': 'बिल',
  'calendar.kind.group_expense': 'साझा खर्च',
  'calendar.kind.subscription_renewal': 'सब्सक्रिप्शन नवीनीकरण',
  'calendar.kind.trial_end': 'फ़्री ट्रायल खत्म',
  'calendar.kind.goal_target': 'लक्ष्य की तारीख',
  'calendar.kind.think_twice_decision': 'दो बार सोचें: फ़ैसला',
  'calendar.kind.iou_promise': 'उधार लौटाने की तारीख',
  'calendar.kind.item_due_back': 'चीज़ लौटाने की तारीख',
  'calendar.kind.gift_event': 'उपहार का अवसर',
  'calendar.kind.warranty_end': 'वारंटी खत्म',
  'calendar.kind.return_window_end': 'वापसी की अवधि खत्म',
  'calendar.kind.service_due': 'सर्विस बाकी',
  'calendar.kind.money_map_review': 'मनी मैप की समीक्षा',
  'calendar.kind.emi_due': 'EMI देय',
  'calendar.kind.card_due': 'कार्ड भुगतान देय',
  'calendar.kind.card_statement': 'कार्ड स्टेटमेंट की तारीख',
  'calendar.kind.premium_due': 'बीमा प्रीमियम देय',
  'calendar.kind.policy_ends': 'बीमा पॉलिसी समाप्त',
  'calendar.kind.low_balance': 'आगे कम बैलेंस',
  'calendar.kind.document_expires': 'दस्तावेज़ की मियाद ख़त्म',
  'calendar.kind.deposit_maturity': 'जमा की परिपक्वता',
  'calendar.status.projected': 'अनुमानित',
  'calendar.status.expected': 'अपेक्षित',
  'calendar.status.target': 'लक्ष्य',
  'calendar.status.decision': 'फ़ैसले का दिन',
  'calendar.movedFrom': '{date} से आगे बढ़ाया गया',
  'calendar.commitments.title': 'नियमित प्रतिबद्धताएँ',
  'calendar.commitments.description':
    'आपके चालू शेड्यूल हर महीने कितने होते हैं, हर मुद्रा के हिसाब से।',
  'calendar.commitments.loading': 'प्रतिबद्धताएँ लोड हो रही हैं…',
  'calendar.commitments.error': 'हम आपकी नियमित प्रतिबद्धताएँ लोड नहीं कर सके',
  'calendar.commitments.empty': 'अभी कोई नियमित प्रतिबद्धता नहीं।',
  'calendar.commitments.kind.expense': 'आवर्ती खर्च',
  'calendar.commitments.kind.income': 'आवर्ती आय',
  'calendar.commitments.kind.transfer': 'आवर्ती ट्रांसफ़र',
  'calendar.commitments.kind.bill': 'बिल',
  'calendar.commitments.kind.subscription': 'सब्सक्रिप्शन',
  'calendar.commitments.kind.group_expense': 'साझा खर्च',
  'calendar.commitments.count': { one: '{count} शेड्यूल', other: '{count} शेड्यूल' },
  'calendar.commitments.monthly': 'हर महीने',
  'calendar.commitments.next30': 'अगले 30 दिन',
  'calendar.commitments.variable': {
    one: '{count} शेड्यूल की राशि बदलती है, इसलिए वह शामिल नहीं है।',
    other: '{count} शेड्यूल की राशि बदलती है, इसलिए वे शामिल नहीं हैं।',
  },
  'calendar.commitments.note.fixed_amounts_expectations':
    'केवल तय राशियाँ गिनी गई हैं। बिल और आय अनुमान हैं, अभी दर्ज पैसा नहीं।',
  'calendar.export.open': 'कैलेंडर में एक्सपोर्ट करें',
  'calendar.export.title': 'अपने कैलेंडर में एक्सपोर्ट करें',
  'calendar.export.body':
    'एक .ics फ़ाइल डाउनलोड करें और इन तारीखों को अपने कैलेंडर में जोड़ने के लिए उसे फ़ोन या कंप्यूटर पर खोलें। यह इसी डिवाइस पर बनती है; Montra इसे किसी से साझा नहीं करता।',
  'calendar.export.range': 'कितना आगे तक',
  'calendar.export.range.30': 'अगले 30 दिन',
  'calendar.export.range.90': 'अगले 3 महीने',
  'calendar.export.range.365': 'अगले 12 महीने',
  'calendar.export.amounts': 'रकम भी शामिल करें',
  'calendar.export.amountsHelp':
    'कैलेंडर अक्सर लॉक स्क्रीन पर इवेंट के नाम दिखाते हैं, इसलिए रकम तभी शामिल होती है जब आप चुनें।',
  'calendar.export.download': '.ics डाउनलोड करें',
  'calendar.export.nothing':
    'उस समय में कुछ आने वाला नहीं है, इसलिए एक्सपोर्ट करने को कुछ नहीं है।',
  'calendar.export.done': {
    one: '1 तारीख डाउनलोड हुई। इसे कैलेंडर में जोड़ने के लिए फ़ाइल खोलें।',
    other: '{count} तारीखें डाउनलोड हुईं। इन्हें कैलेंडर में जोड़ने के लिए फ़ाइल खोलें।',
  },
  'calendar.export.calendarName': 'Montra',
  'calendar.export.summary': '{kind}: {title}',
  'calendar.export.summaryAmount': '{summary} ({amount})',
  'calendar.export.description':
    'Montra से। नया एक्सपोर्ट इम्पोर्ट करने पर ये तारीखें अपडेट हो जाती हैं।',
  'calendar.export.kindOther': 'रिमाइंडर',
} as const satisfies NamespaceTranslation<typeof en>;

export default messages;
