import type { NamespaceTranslation } from '../../types';
import type en from '../en/adminProductAnalytics';

/** Hindi `adminProductAnalytics` messages; missing keys fall back to English. */
const messages = {
  // Product analytics staff view (PA-001, platform admins)
  'adminProductAnalytics.title': 'उत्पाद विश्लेषण',
  'adminProductAnalytics.description':
    'जिन लोगों ने अनुमति दी है, उनकी स्क्रीन, सुविधाओं, ऑनबोर्डिंग चरणों और त्रुटि कोड की दैनिक गिनती।',
  'adminProductAnalytics.privacy.title': 'केवल कुल गिनती',
  'adminProductAnalytics.privacy.body':
    'गिनती केवल उन लोगों से आती है जिन्होंने गुमनाम उपयोग गिनती चालू की है। ये दैनिक कुल के रूप में रखी जाती हैं और किसी व्यक्ति से जुड़ी नहीं होतीं। {threshold} से कम घटनाओं वाले समूह छिपाए जाते हैं ताकि किसी की पहचान न हो सके।',
  'adminProductAnalytics.loading': 'उत्पाद विश्लेषण लोड हो रहा है…',
  'adminProductAnalytics.error': 'हम उत्पाद विश्लेषण लोड नहीं कर सके',
  'adminProductAnalytics.forbidden.title': 'यह पेज Montra एडमिन के लिए है',
  'adminProductAnalytics.forbidden.body': 'आपके खाते के पास एडमिन पहुँच नहीं है।',
  'adminProductAnalytics.windowLegend': 'अवधि',
  'adminProductAnalytics.lastDays': { one: 'पिछला {count} दिन', other: 'पिछले {count} दिन' },
  'adminProductAnalytics.eventFilter': 'घटना',
  'adminProductAnalytics.allEvents': 'सभी घटनाएँ',
  'adminProductAnalytics.split': 'डिवाइस के प्रकार और ऐप संस्करण के अनुसार बाँटें',
  'adminProductAnalytics.splitHelp': 'समूह छोटे होंगे, इसलिए ज़्यादा छिपेंगे।',
  'adminProductAnalytics.event.screen_view': 'स्क्रीन देखी गई',
  'adminProductAnalytics.event.feature_used': 'सुविधा इस्तेमाल हुई',
  'adminProductAnalytics.event.onboarding_step': 'ऑनबोर्डिंग चरण',
  'adminProductAnalytics.event.error_shown': 'त्रुटि दिखाई गई',
  'adminProductAnalytics.table.caption': 'घटना और विवरण के अनुसार दैनिक गिनती, नया दिन पहले',
  'adminProductAnalytics.table.day': 'दिन (UTC)',
  'adminProductAnalytics.table.event': 'घटना',
  'adminProductAnalytics.table.dimension': 'विवरण',
  'adminProductAnalytics.table.client': 'डिवाइस का प्रकार',
  'adminProductAnalytics.table.version': 'ऐप संस्करण',
  'adminProductAnalytics.table.count': 'गिनती',
  'adminProductAnalytics.range': '{from} से {to} (UTC)',
  'adminProductAnalytics.noneSuppressed': 'कोई समूह छिपाया नहीं गया।',
  'adminProductAnalytics.suppressed': {
    one: '{threshold} से कम घटनाओं वाला {count} समूह छिपाया गया है।',
    other: '{threshold} से कम घटनाओं वाले {count} समूह छिपाए गए हैं।',
  },
  'adminProductAnalytics.truncated':
    'केवल पहले 5,000 समूह दिखाए गए हैं। छोटी अवधि या एक घटना चुनें।',
  'adminProductAnalytics.empty':
    'इस अवधि में किसी समूह में {threshold} या ज़्यादा घटनाएँ नहीं हैं।',
} as const satisfies NamespaceTranslation<typeof en>;

export default messages;
