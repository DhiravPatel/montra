import type { NamespaceTranslation } from '../../types';
import type en from '../en/yearInReview';

/** Hindi `yearInReview` messages; missing keys fall back to English. */
const messages = {
  // Shared
  'yearInReview.title': 'साल की झलक',
  'yearInReview.description':
    'किसी साल, वित्त वर्ष या महीने के आपके पैसों की झलक। हर संख्या आपके अपने रिकॉर्ड से आती है, और आप देख सकते हैं कि हर एक कैसे गिनी गई।',
  'yearInReview.backToOverview': 'साल की झलक पर वापस',
  'yearInReview.soFar': 'अब तक',
  'yearInReview.loading': 'आपकी झलकियाँ लोड हो रही हैं…',
  'yearInReview.error': 'हम आपकी झलकियाँ लोड नहीं कर सके',
  'yearInReview.transactions': { one: '{count} लेन-देन', other: '{count} लेन-देन' },
  'yearInReview.uncategorized': 'बिना श्रेणी',

  // Periods
  'yearInReview.period.calendarYear': '{year}',
  'yearInReview.period.financialYear': 'वित्त वर्ष {from}-{to}',

  // Overview
  'yearInReview.empty.title': 'अभी झलक के लिए कुछ नहीं',
  'yearInReview.empty.body':
    'झलकियाँ सिर्फ़ आपके अपने लेन-देन से बनती हैं। कुछ लेन-देन दर्ज करें, और आपकी पहली मासिक झलक अगले महीने की 1 तारीख को खुलेगी।',
  'yearInReview.empty.action': 'लेन-देन जोड़ें',
  'yearInReview.featured.title': 'आपके लिए तैयार',
  'yearInReview.featured.body': 'आपकी {period} की झलक तैयार है।',
  'yearInReview.featured.bodySoFar': 'आपकी {period} की अब तक की झलक।',
  'yearInReview.featured.open': '{period} खोलें',
  'yearInReview.picker.title': 'सभी झलकियाँ',
  'yearInReview.picker.description':
    'कोई कैलेंडर वर्ष, वित्त वर्ष (अप्रैल से मार्च) या महीना चुनें।',
  'yearInReview.picker.years': 'कैलेंडर वर्ष',
  'yearInReview.picker.financialYears': 'वित्त वर्ष',
  'yearInReview.picker.months': 'महीने',
  'yearInReview.picker.none': 'अभी कोई नहीं खुला।',
  'yearInReview.picker.soFarLabel': '{period} (अब तक)',
  'yearInReview.picker.nextYear': 'इस साल की झलक {date} को खुलेगी।',

  // Settings
  'yearInReview.settings.title': 'झलक की सेटिंग',
  'yearInReview.settings.yearly': 'मेरी साल की झलक तैयार होने पर मुझे बताएँ',
  'yearInReview.settings.yearlyHelp': '1 जनवरी को एक सूचना। सूचनाओं में कभी रकम नहीं दिखती।',
  'yearInReview.settings.monthly': 'मेरी मासिक झलक तैयार होने पर मुझे बताएँ',
  'yearInReview.settings.monthlyHelp':
    'हर महीने की 1 तारीख को पिछले महीने के लिए एक सूचना। जब तक आप इसे चालू न करें, यह बंद रहती है।',
  'yearInReview.settings.pinned': 'झलक का कार्ड पूरे साल मेरे डैशबोर्ड पर रखें',
  'yearInReview.settings.pinnedHelp': 'नहीं तो यह 1 दिसंबर से 31 जनवरी तक दिखता है।',
  'yearInReview.settings.save': 'सेटिंग सहेजें',
  'yearInReview.settings.saved': 'झलक की सेटिंग सहेजी गई',
  'yearInReview.settings.changedElsewhere':
    'ये सेटिंग कहीं और बदली गई थीं। हमने नई सेटिंग लोड कर दी हैं: इन्हें जाँचें और फिर से सहेजें।',

  // A recap
  'yearInReview.recap.title': 'आपके {period} की झलक',
  'yearInReview.recap.loading': 'आपकी झलक लोड हो रही है…',
  'yearInReview.recap.error': 'हम यह झलक लोड नहीं कर सके',
  'yearInReview.recap.timezone': 'दिन {timezone} समय क्षेत्र में गिने जाते हैं।',
  'yearInReview.recap.notOpen.title': 'यह झलक अभी नहीं खुली',
  'yearInReview.recap.notOpen.body': 'यह {date} को खुलेगी। तब तक इसके आँकड़े पूरे नहीं होंगे।',
  'yearInReview.recap.notOpen.bodyNoDate': 'यह अवधि ख़त्म होने के बाद खुलेगी।',
  'yearInReview.recap.unknown.title': 'हम यह अवधि नहीं पहचानते',
  'yearInReview.recap.unknown.body':
    'झलक किसी साल (2025), वित्त वर्ष (FY2025) या महीने (2025-10) की होती है। इसके बजाय सूची से कोई चुनें।',
  'yearInReview.recap.empty.title': 'इस अवधि में कुछ दर्ज नहीं',
  'yearInReview.recap.empty.body': '{period} के लिए दिखाने को कोई आँकड़े नहीं हैं।',
  'yearInReview.view.label': 'झलक कैसे दिखाएँ',
  'yearInReview.view.story': 'कहानी',
  'yearInReview.view.summary': 'सारांश',
  'yearInReview.view.reducedMotion':
    'कम गति (रिड्यूस मोशन) चालू है, इसलिए झलक कहानी के बजाय एक ही पेज पर दिखाई जाती है।',

  // Story
  'yearInReview.story.label': 'कहानी की स्क्रीन',
  'yearInReview.story.position': '{total} में से स्क्रीन {current}',
  'yearInReview.story.announce': '{total} में से स्क्रीन {current}: {title}',
  'yearInReview.story.previous': 'पिछली',
  'yearInReview.story.next': 'अगली',
  'yearInReview.story.keys':
    'स्क्रीन बदलने के लिए अगली और पिछली, बाएँ और दाएँ तीर कुंजियाँ, या स्वाइप का इस्तेमाल करें।',
  'yearInReview.intro.title': 'आपका {period}',
  'yearInReview.intro.body':
    '{period} के बारे में आपके अपने रिकॉर्ड यह कहते हैं। किसी आँकड़े के पास “हमने कैसे गिना” खोलकर उसका नियम देखें।',
  'yearInReview.intro.soFar': 'अब तक: यह अवधि अभी ख़त्म नहीं हुई, इसलिए आँकड़े आज तक के हैं।',
  'yearInReview.outro.title': 'यह था आपका {period}',
  'yearInReview.outro.body': 'शेयर कार्ड बनाएँ, सब कुछ एक पेज पर देखें, या कोई और अवधि चुनें।',
  'yearInReview.outro.summary': 'सारांश देखें',

  // Sections
  'yearInReview.section.money': 'आया और गया पैसा',
  'yearInReview.section.top_categories': 'सबसे बड़ी श्रेणियाँ',
  'yearInReview.section.top_merchants': 'सबसे बड़े व्यापारी',
  'yearInReview.section.months': 'सबसे ज़्यादा और सबसे कम ख़र्च वाले महीने',
  'yearInReview.section.no_spend': 'बिना ख़र्च के दिन',
  'yearInReview.section.subscriptions': 'सब्सक्रिप्शन',
  'yearInReview.section.goals': 'लक्ष्य',
  'yearInReview.section.think_twice': 'थिंक ट्वाइस',
  'yearInReview.section.groups': 'ग्रुप',
  'yearInReview.section.cash_drawer': 'कैश ड्रॉअर',
  'yearInReview.section.loan_interest': 'लोन का ब्याज',
  'yearInReview.section.card_interest': 'कार्ड का ब्याज',
  'yearInReview.section.net_worth': 'कुल संपत्ति',
  'yearInReview.section.reimbursements': 'प्रतिपूर्ति',

  // Figures
  'yearInReview.figure.money_in': 'आया पैसा',
  'yearInReview.figure.money_out': 'गया पैसा',
  'yearInReview.figure.savings_rate': 'बचत दर',
  'yearInReview.figure.top_categories': 'सबसे बड़ी श्रेणियाँ',
  'yearInReview.figure.top_merchants': 'सबसे बड़े व्यापारी',
  'yearInReview.figure.biggest_month': 'सबसे ज़्यादा ख़र्च वाला महीना',
  'yearInReview.figure.quietest_month': 'सबसे कम ख़र्च वाला महीना',
  'yearInReview.figure.no_spend_days': 'बिना ख़र्च के दिन',
  'yearInReview.figure.longest_streak': 'सबसे लंबा सिलसिला',
  'yearInReview.figure.subscription_cost': 'सब्सक्रिप्शन का ख़र्च',
  'yearInReview.figure.subscriptions_cancelled': 'रद्द किए गए सब्सक्रिप्शन',
  'yearInReview.figure.goals_reached': 'पूरे हुए लक्ष्य',
  'yearInReview.figure.kept': 'थिंक ट्वाइस से बचाया',
  'yearInReview.figure.group_expenses': 'बाँटे गए ग्रुप ख़र्च',
  'yearInReview.figure.settle_ups': 'हिसाब चुकता',
  'yearInReview.figure.unexplained_cash': 'बेहिसाब नकद',
  'yearInReview.figure.loan_interest': 'चुकाया गया लोन ब्याज',
  'yearInReview.figure.card_interest': 'चुकाया गया कार्ड ब्याज',
  'yearInReview.figure.net_worth_change': 'कुल संपत्ति में बदलाव',
  'yearInReview.figure.reimbursements_recovered': 'वापस मिली प्रतिपूर्ति',

  // How we counted
  'yearInReview.how.button': 'हमने कैसे गिना',
  'yearInReview.how.buttonFor': 'हमने कैसे गिना: {figure}',
  'yearInReview.rule.money_in':
    'अवधि में दर्ज आय, और प्रतिपूर्ति का वह हिस्सा जो क्लेम का भुगतान नहीं है। आपके खातों के बीच ट्रांसफ़र, बैलेंस समायोजन और शुरुआती बैलेंस कभी नहीं गिने जाते। हर मुद्रा अलग दिखाई जाती है और कभी दूसरी में नहीं जोड़ी जाती।',
  'yearInReview.rule.money_out':
    'अवधि में दर्ज ख़र्च और ग्रुप ख़र्चों में आपका हिस्सा, रिफ़ंड और प्रतिपूर्ति घटाकर (आपके प्रतिपूर्ति व्यू में शुद्ध ख़र्च)। ट्रांसफ़र कभी नहीं गिने जाते। हर मुद्रा अलग दिखाई जाती है।',
  'yearInReview.rule.savings_rate':
    '(आया पैसा − गया पैसा) ÷ आया पैसा, एक ही मुद्रा में, प्रतिशत के दो दशमलव स्थानों तक। सिर्फ़ तब दिखाई जाती है जब कोई आय हो।',
  'yearInReview.rule.top_categories':
    'हर मुद्रा में सबसे ज़्यादा शुद्ध ख़र्च वाली आपकी पाँच श्रेणियाँ, उप-श्रेणियाँ अपनी मूल श्रेणी में गिनी जाती हैं, और हर एक का उस मुद्रा के ख़र्च में हिस्सा।',
  'yearInReview.rule.top_merchants':
    'हर मुद्रा में सबसे ज़्यादा शुद्ध ख़र्च वाले आपके पाँच व्यापारी।',
  'yearInReview.rule.biggest_month':
    'हर मुद्रा में सबसे ज़्यादा शुद्ध ख़र्च वाला महीना (बराबरी पर पहले वाला महीना)।',
  'yearInReview.rule.quietest_month':
    'हर मुद्रा में ख़र्च वाले महीनों में से सबसे कम शुद्ध ख़र्च वाला महीना।',
  'yearInReview.rule.no_spend_days':
    'आपके समय क्षेत्र में वे दिन जिनमें किसी भी मुद्रा में न कोई ख़र्च हुआ और न किसी ग्रुप ख़र्च में हिस्सा, अवधि के पहले दिन (या आपके पहले दर्ज लेन-देन) से उसके आख़िरी दिन या आज तक। ट्रांसफ़र, रिफ़ंड और समायोजन ख़र्च नहीं हैं।',
  'yearInReview.rule.longest_streak':
    'लगातार बिना ख़र्च के दिनों का सबसे लंबा सिलसिला (दो बराबर हों तो पहले वाला)।',
  'yearInReview.rule.subscription_cost':
    'आपके सब्सक्रिप्शन से जुड़े और अवधि में दर्ज भुगतान, हर मुद्रा में अलग।',
  'yearInReview.rule.subscriptions_cancelled':
    'वे सब्सक्रिप्शन जिनकी रद्द होने की तारीख़ इस अवधि में है।',
  'yearInReview.rule.goals_reached':
    'अवधि के दौरान पूरे हुए चिह्नित आपके लक्ष्य (रद्द किए गए लक्ष्य नहीं गिने जाते)।',
  'yearInReview.rule.kept':
    'थिंक ट्वाइस की वे चीज़ें जिन्हें आपने अवधि के दौरान न ख़रीदने का फ़ैसला किया, फ़ैसले के समय की उनकी क़ीमत पर। बचाया गया पैसा कहीं और आय या बचत नहीं गिना जाता।',
  'yearInReview.rule.group_expenses':
    'अवधि में दर्ज वे ग्रुप ख़र्च जिनमें आपका हिस्सा था या जिनका भुगतान आपने किया (हटाए गए ख़र्च नहीं गिने जाते)।',
  'yearInReview.rule.settle_ups': 'अवधि में दर्ज पुष्टि किए गए हिसाब चुकता, जो आपने दिए या पाए।',
  'yearInReview.rule.unexplained_cash':
    'कैश ड्रॉअर की गिनतियाँ जो बेहिसाब दर्ज हुईं: ग़ायब नकद, मिले अतिरिक्त नकद को घटाकर। यह कभी ख़र्च का हिस्सा नहीं है।',
  'yearInReview.rule.loan_interest':
    'अवधि में देय लोन किस्तों का चुकाया गया ब्याज (भुगतान पहले ब्याज चुकाते हैं), जैसा हर लोन के वित्त वर्ष दिखाते हैं।',
  'yearInReview.rule.card_interest':
    'अवधि में आपके क्रेडिट कार्ड पर लगा ब्याज, जैसा क्रेडिट कार्ड मैनेजर दर्ज करता है।',
  'yearInReview.rule.net_worth_change':
    'अंत में कुल संपत्ति (अवधि चलते समय आज की, नहीं तो उसमें आख़िरी दैनिक स्नैपशॉट की) घटा अवधि में आपके पहले दैनिक स्नैपशॉट की कुल संपत्ति, हर मुद्रा में अलग।',
  'yearInReview.rule.reimbursements_recovered':
    'अवधि के दौरान आपके प्रतिपूर्ति क्लेम पर मिले भुगतान, हर मुद्रा में अलग।',

  // Section details
  'yearInReview.money.currency': '{currency} में',
  'yearInReview.ranked.share': 'ख़र्च का {share}',
  'yearInReview.noSpend.days': {
    one: '{count} दिन बिना ख़र्च के',
    other: '{count} दिन बिना ख़र्च के',
  },
  'yearInReview.noSpend.share': {
    one: 'गिने गए {count} दिन का {share}',
    other: 'गिने गए {count} दिनों का {share}',
  },
  'yearInReview.noSpend.streak': { one: 'लगातार {count} दिन', other: 'लगातार {count} दिन' },
  'yearInReview.noSpend.counted': '{from} से {to} तक गिना गया।',
  'yearInReview.subscriptions.payments': { one: '{count} भुगतान', other: '{count} भुगतान' },
  'yearInReview.subscriptions.count': {
    one: '{count} सब्सक्रिप्शन के लिए',
    other: '{count} सब्सक्रिप्शन के लिए',
  },
  'yearInReview.subscriptions.cancelled': {
    one: '{count} सब्सक्रिप्शन रद्द किया',
    other: '{count} सब्सक्रिप्शन रद्द किए',
  },
  'yearInReview.goals.count': { one: '{count} लक्ष्य पूरा हुआ', other: '{count} लक्ष्य पूरे हुए' },
  'yearInReview.thinkTwice.items': {
    one: '{count} चीज़ नहीं ख़रीदी',
    other: '{count} चीज़ें नहीं ख़रीदीं',
  },
  'yearInReview.thinkTwice.note':
    'बचाया गया पैसा वह है जो आपने ख़र्च न करने का फ़ैसला किया। यह आय या बचत नहीं है।',
  'yearInReview.groups.expenses': {
    one: '{count} ग्रुप ख़र्च बाँटा',
    other: '{count} ग्रुप ख़र्च बाँटे',
  },
  'yearInReview.groups.settleUps': { one: '{count} हिसाब चुकता', other: '{count} हिसाब चुकता' },
  'yearInReview.cash.note':
    'आपके कैश ड्रॉअर की गिनतियों में ग़ायब नकद, मिले अतिरिक्त नकद को घटाकर। यह कभी ख़र्च का हिस्सा नहीं है।',
  'yearInReview.interest.loans': { one: '{count} लोन पर', other: '{count} लोन पर' },
  'yearInReview.interest.cards': { one: '{count} कार्ड पर', other: '{count} कार्ड पर' },
  'yearInReview.netWorth.changeShare': 'शुरुआत से {share}',
  'yearInReview.netWorth.start': 'शुरुआत ({date}):',
  'yearInReview.netWorth.end': 'अंत ({date}):',
  'yearInReview.netWorth.endLive': 'आज ({date}):',
  'yearInReview.reimbursements.claims': { one: '{count} क्लेम से', other: '{count} क्लेम से' },

  // Share card
  'yearInReview.share.title': 'शेयर कार्ड',
  'yearInReview.share.description':
    'इसी डिवाइस पर बनी एक तस्वीर: कुछ भी अपलोड नहीं होता। इसमें सिर्फ़ गिनती और प्रतिशत दिखते हैं, जब तक आप रकम न जोड़ें।',
  'yearInReview.share.make': 'शेयर कार्ड बनाएँ',
  'yearInReview.share.showAmounts': 'इस कार्ड पर रकम दिखाएँ',
  'yearInReview.share.showAmountsHelp':
    'हर मुद्रा के लिए आया और गया पैसा जोड़ता है। सिर्फ़ इस कार्ड के लिए: यह सहेजा नहीं जाता।',
  'yearInReview.share.download': 'PNG डाउनलोड करें',
  'yearInReview.share.share': 'शेयर करें',
  'yearInReview.share.image': 'शेयर कार्ड की तस्वीर',
  'yearInReview.share.textTitle': 'कार्ड पर क्या लिखा है',
  'yearInReview.share.failed': 'हम इस डिवाइस पर तस्वीर नहीं बना सके।',
  'yearInReview.share.unsupported':
    'यह ब्राउज़र तस्वीर नहीं बना सकता। नीचे की सूची वही है जो कार्ड पर लिखा होता।',
  'yearInReview.card.heading': 'Montra के साथ मेरा {period}',
  'yearInReview.card.soFar': 'अब तक',
  'yearInReview.card.saved': 'आय का {share} बचाया',
  'yearInReview.card.noSpend': { one: '{count} दिन बिना ख़र्च', other: '{count} दिन बिना ख़र्च' },
  'yearInReview.card.streak': {
    one: 'सबसे लंबा सिलसिला: {count} दिन',
    other: 'सबसे लंबा सिलसिला: {count} दिन',
  },
  'yearInReview.card.goals': { one: '{count} लक्ष्य पूरा हुआ', other: '{count} लक्ष्य पूरे हुए' },
  'yearInReview.card.cancelled': {
    one: '{count} सब्सक्रिप्शन रद्द किया',
    other: '{count} सब्सक्रिप्शन रद्द किए',
  },
  'yearInReview.card.skipped': {
    one: '{count} चीज़ नहीं ख़रीदी (थिंक ट्वाइस)',
    other: '{count} चीज़ें नहीं ख़रीदीं (थिंक ट्वाइस)',
  },
  'yearInReview.card.groupExpenses': {
    one: '{count} ग्रुप ख़र्च बाँटा',
    other: '{count} ग्रुप ख़र्च बाँटे',
  },
  'yearInReview.card.settleUps': { one: '{count} हिसाब चुकता', other: '{count} हिसाब चुकता' },
  'yearInReview.card.transactions': {
    one: '{count} लेन-देन दर्ज',
    other: '{count} लेन-देन दर्ज',
  },
  'yearInReview.card.moneyIn': 'आया पैसा: {amount}',
  'yearInReview.card.moneyOut': 'गया पैसा: {amount}',
  'yearInReview.card.footer': 'Montra के साथ मेरे डिवाइस पर बना',

  // Dashboard entry card
  'yearInReview.dashboard.title': 'साल की झलक',
  'yearInReview.dashboard.body': 'आपकी {period} की झलक तैयार है।',
  'yearInReview.dashboard.bodySoFar': 'आपकी {period} की अब तक की झलक।',
  'yearInReview.dashboard.open': 'अपनी {period} की झलक खोलें',
} as const satisfies NamespaceTranslation<typeof en>;

export default messages;
