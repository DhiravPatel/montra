import type { NamespaceTranslation } from '../../types';
import type en from '../en/creditCards';

/** Hindi `creditCards` messages; missing keys fall back to English. */
const messages = {
  // Shared
  'creditCards.title': 'क्रेडिट कार्ड',
  'creditCards.description':
    'बिलिंग साइकिल, आपका स्टेटमेंट और Montra में दर्ज रकम आमने-सामने, देय तारीखें, न्यूनतम देय और हर लिमिट का कितना इस्तेमाल हुआ। सब आपके अपने स्टेटमेंट से: Montra कभी पैसे नहीं भेजता और कभी कार्ड नंबर नहीं रखता।',
  'creditCards.backToList': 'कार्डों पर वापस',
  'creditCards.notFound': 'कार्ड नहीं मिला',
  'creditCards.notFoundBody': 'हो सकता है यह अब यहाँ प्रबंधित न हो, या लिंक गलत हो।',
  'creditCards.nameLast4': '{name}, आख़िरी अंक {last4}',
  'creditCards.last4Label': 'आख़िरी अंक {last4}',
  'creditCards.balance': 'आज का बैलेंस:',
  'creditCards.needsDays':
    'इस कार्ड का बिलिंग साइकिल और देय तारीखें देखने के लिए स्टेटमेंट का दिन और देय दिन भरें।',
  'creditCards.openSettings': 'कार्ड की सेटिंग खोलें',
  'creditCards.nextDue': 'अगली देय तारीख {date}',
  'creditCards.nextDueEstimated': 'अगली देय तारीख {date} (देय दिन से अनुमान)',
  'creditCards.interestFree': {
    one: 'आज खर्च करें, {date} तक चुकाएँ — {count} दिन',
    other: 'आज खर्च करें, {date} तक चुकाएँ — {count} दिन',
  },
  'creditCards.privacyNote':
    'सिर्फ़ आख़िरी 4 अंक लेबल के रूप में रखे जाते हैं। Montra कभी पूरा कार्ड नंबर, CVV, PIN या OTP नहीं माँगता।',
  'creditCards.restore': 'फिर से प्रबंधित करें',
  'creditCards.restoreLabel': '{name} को फिर से प्रबंधित करें',
  'creditCards.restored': 'कार्ड फिर से यहाँ प्रबंधित हो रहा है।',

  // Statuses
  'creditCards.status.paid_in_full': 'पूरा चुकाया',
  'creditCards.status.minimum_paid': 'न्यूनतम चुकाया',
  'creditCards.status.partially_paid': 'कुछ चुकाया',
  'creditCards.status.unpaid': 'नहीं चुकाया',
  'creditCards.status.overdue': 'समय निकल गया',
  'creditCards.status.paid_late': 'देर से चुकाया',
  'creditCards.status.paid_lateHelp':
    'देय तारीख के बाद चुकाया गया। आपका बैंक लेट फ़ीस और ब्याज ले सकता है।',
  'creditCards.status.not_recorded': 'स्टेटमेंट दर्ज नहीं',

  // Estimates
  'creditCards.estimate.badge': 'अनुमान',
  'creditCards.estimate.note': 'अनुमान — सटीक आँकड़ों के लिए अपना स्टेटमेंट दर्ज करें।',
  'creditCards.estimate.noMinimum':
    'न्यूनतम देय का कभी अनुमान नहीं लगाया जाता: यह सिर्फ़ आपके स्टेटमेंट से आता है।',

  // Utilization
  'creditCards.utilization.label': '{name} पर इस्तेमाल हुई क्रेडिट लिमिट',
  'creditCards.utilization.used': 'लिमिट का {percent} % इस्तेमाल हुआ',
  'creditCards.utilization.valueText':
    'लिमिट का {percent} % इस्तेमाल हुआ: {limit} में से {outstanding}',
  'creditCards.utilization.ofLimit': '{limit} में से {outstanding}',
  'creditCards.utilization.note':
    'लिमिट का 30 % से ज़्यादा इस्तेमाल करने से क्रेडिट स्कोर कम हो सकता है।',
  'creditCards.utilization.noLimit': 'क्रेडिट लिमिट नहीं भरी गई, इसलिए इस्तेमाल नहीं दिखाया गया।',
  'creditCards.utilization.setLimit': 'लिमिट भरें',
  'creditCards.utilization.how': 'यह कैसे निकाला गया?',
  'creditCards.utilization.howBody':
    'बकाया ÷ क्रेडिट लिमिट × 100 = {outstanding} ÷ {limit} × 100 = {percent} %।',
  'creditCards.utilization.rounding':
    'बकाया वह रकम है जो आज कार्ड खाते पर देय है। 2 दशमलव तक, आधा ऊपर गोल किया गया।',
  'creditCards.explain.formula': 'फ़ॉर्मूला:',

  // List
  'creditCards.list.title': 'आपके कार्ड',
  'creditCards.list.count': {
    one: 'ज़्यादा से ज़्यादा {max} में से {count} कार्ड प्रबंधित',
    other: 'ज़्यादा से ज़्यादा {max} में से {count} कार्ड प्रबंधित',
  },
  'creditCards.list.loading': 'आपके कार्ड लोड हो रहे हैं…',
  'creditCards.list.error': 'हम आपके कार्ड लोड नहीं कर सके',
  'creditCards.list.empty': 'अभी कोई कार्ड प्रबंधित नहीं',
  'creditCards.list.emptyBody':
    'अपने किसी क्रेडिट कार्ड खाते को चुनें, ताकि उसका बिलिंग साइकिल, देय तारीखें और लिमिट का इस्तेमाल दिखे।',
  'creditCards.list.emptyNoAccounts':
    'पहले खातों में एक क्रेडिट कार्ड खाता जोड़ें, फिर उसे यहाँ प्रबंधित करें।',
  'creditCards.archived.title': 'अब प्रबंधित नहीं',
  'creditCards.archived.description':
    'इनके स्टेटमेंट, फ़ीस टैग और EMI रखे गए हैं। ऊपर देखने के लिए कार्ड को फिर से प्रबंधित करें।',
  'creditCards.archived.badge': 'प्रबंधित नहीं',
  'creditCards.archived.notice':
    'यह कार्ड अब यहाँ प्रबंधित नहीं है। इसका इतिहास रखा गया है; स्टेटमेंट दर्ज करने या सेटिंग बदलने के लिए इसे फिर से प्रबंधित करें।',
  'creditCards.archived.archive': 'प्रबंधन बंद करें',
  'creditCards.archived.archiveTitle': 'इस कार्ड का प्रबंधन बंद करें?',
  'creditCards.archived.archiveBody':
    'यह ओवरव्यू, रिमाइंडर, कैलेंडर और कर्ज़-मुक्ति प्लानर से हट जाएगा। स्टेटमेंट, फ़ीस टैग और EMI रखे रहेंगे, और खाता नहीं बदलेगा।',
  'creditCards.archived.restoreTitle': 'इस कार्ड को फिर से प्रबंधित करें?',
  'creditCards.archived.restoreBody':
    'यह ओवरव्यू, रिमाइंडर और कैलेंडर में लौट आएगा और फिर से आपकी कार्ड सीमा में गिना जाएगा।',
  'creditCards.archived.done': 'कार्ड अब यहाँ प्रबंधित नहीं है।',

  // Manage a card
  'creditCards.manage.open': 'कार्ड प्रबंधित करें',
  'creditCards.manage.title': 'कार्ड प्रबंधित करें',
  'creditCards.manage.description':
    'अपना कोई क्रेडिट कार्ड खाता चुनें। Montra स्टेटमेंट के दिन और देय दिन से इसका साइकिल निकालता है।',
  'creditCards.manage.account': 'क्रेडिट कार्ड खाता',
  'creditCards.manage.accountOption': '{name} ({currency})',
  'creditCards.manage.accountOptionLast4': '{name}, आख़िरी अंक {last4} ({currency})',
  'creditCards.manage.createAccount': 'खातों में क्रेडिट कार्ड खाता बनाएँ',
  'creditCards.manage.daysNeeded':
    'इस खाते में अभी स्टेटमेंट का दिन या देय दिन नहीं है। इन्हें अपने स्टेटमेंट से भरें।',
  'creditCards.manage.noAccounts':
    'आपके सभी क्रेडिट कार्ड खाते पहले से यहाँ प्रबंधित हैं, या अभी कोई खाता नहीं है।',
  'creditCards.manage.submit': 'कार्ड प्रबंधित करें',
  'creditCards.manage.done': 'कार्ड अब यहाँ प्रबंधित है।',

  // Card detail
  'creditCards.detail.title': 'कार्ड',
  'creditCards.detail.loading': 'कार्ड लोड हो रहा है…',
  'creditCards.detail.error': 'हम यह कार्ड लोड नहीं कर सके',
  'creditCards.detail.overview': 'एक नज़र में',
  'creditCards.actions.recordStatement': 'स्टेटमेंट दर्ज करें',
  'creditCards.actions.recordPayment': 'भुगतान दर्ज करें',
  'creditCards.actions.addFee': 'फ़ीस जोड़ें',
  'creditCards.actions.emi': 'खरीद को EMI में बदलें',
  'creditCards.actions.settings': 'सेटिंग',

  // Current cycle: billed vs unbilled
  'creditCards.current.title': 'बिल हुआ और बिना बिल का',
  'creditCards.current.description':
    'बिल हुआ आपका पिछला स्टेटमेंट है (या Montra का अनुमान)। बिना बिल का वह खर्च है जो उसके बाद हुआ और अगले स्टेटमेंट में आएगा।',
  'creditCards.current.transactions': 'बिना बिल के लेन-देन',
  'creditCards.current.caption': 'मौजूदा साइकिल के बिना बिल के लेन-देन, पुराने पहले',
  'creditCards.current.empty': 'मौजूदा साइकिल में अभी इस कार्ड पर कुछ नहीं।',
  'creditCards.billed.title': 'बिल हुआ (पिछला स्टेटमेंट)',
  'creditCards.billed.cycle': 'साइकिल {range}',
  'creditCards.billed.estimate': 'Montra का साइकिल कुल',
  'creditCards.billed.dueEstimated': 'देय तारीख (देय दिन से)',
  'creditCards.billed.paidOnTime': 'देय तारीख तक चुकाया',
  'creditCards.billed.paidAfterDue': 'देय तारीख के बाद चुकाया',
  'creditCards.billed.remaining': 'चुकाना बाकी',
  'creditCards.billed.montraTotal': 'Montra का साइकिल कुल',
  'creditCards.billed.difference': 'स्टेटमेंट − Montra',
  'creditCards.billed.compare': 'इस स्टेटमेंट की Montra से तुलना करें',
  'creditCards.unbilled.title': 'बिना बिल का (मौजूदा साइकिल)',
  'creditCards.unbilled.cycle': 'साइकिल {range}',
  'creditCards.unbilled.total': 'बिना बिल का कुल',
  'creditCards.unbilled.spends': 'खर्च',
  'creditCards.unbilled.credits': 'रिफ़ंड और क्रेडिट',
  'creditCards.unbilled.payments': 'भुगतान (गिने नहीं जाते)',
  'creditCards.unbilled.statementOn': 'स्टेटमेंट की तारीख',
  'creditCards.unbilled.dueOn': 'देय तारीख (देय दिन से अनुमान)',
  'creditCards.cycleTotal.how': 'साइकिल का कुल कैसे निकाला गया?',
  'creditCards.cycleTotal.howBody': {
    one: 'खर्च − रिफ़ंड और क्रेडिट = {spends} − {credits} = {total}, {count} लेन-देन से।',
    other: 'खर्च − रिफ़ंड और क्रेडिट = {spends} − {credits} = {total}, {count} लेन-देन से।',
  },
  'creditCards.cycleTotal.payments':
    'कार्ड पर भुगतान ({payments}) दिखाए जाते हैं, पर खर्च में कभी नहीं गिने जाते।',

  // Transactions
  'creditCards.txn.date': 'तारीख',
  'creditCards.txn.description': 'लेन-देन',
  'creditCards.txn.kind': 'कैसे गिना गया',
  'creditCards.txn.amount': 'रकम',
  'creditCards.txn.counted': 'गिनी गई रकम',
  'creditCards.txn.total': 'कुल',
  'creditCards.txn.untitled': 'बिना नाम का लेन-देन',
  'creditCards.txn.pending': 'लंबित',
  'creditCards.txnKind.spend': 'खर्च',
  'creditCards.txnKind.credit': 'रिफ़ंड या क्रेडिट',
  'creditCards.txnKind.payment': 'भुगतान (गिना नहीं जाता)',
  'creditCards.txnKind.not_counted': 'गिना नहीं जाता',

  // Statements list
  'creditCards.statements.title': 'स्टेटमेंट',
  'creditCards.statements.description':
    'पिछले 12 बंद साइकिल। आपके दर्ज किए स्टेटमेंट की तुलना Montra के साइकिल कुल से होती है; स्टेटमेंट न हो तो Montra अपना अनुमान दिखाता है।',
  'creditCards.statements.caption': 'स्टेटमेंट, नए पहले',
  'creditCards.statements.empty': 'अभी कोई बंद साइकिल नहीं।',
  'creditCards.statements.date': 'स्टेटमेंट की तारीख',
  'creditCards.statements.statement': 'स्टेटमेंट',
  'creditCards.statements.montra': 'Montra',
  'creditCards.statements.difference': 'अंतर',
  'creditCards.statements.status': 'स्थिति',
  'creditCards.statements.actions': 'कार्रवाई',
  'creditCards.statements.noDifference': 'कोई नहीं दिखाया गया',
  'creditCards.statements.compare': 'तुलना करें',
  'creditCards.statements.compareLabel': '{date} के स्टेटमेंट की Montra से तुलना करें',
  'creditCards.statements.edit': 'बदलें',
  'creditCards.statements.editLabel': '{date} का स्टेटमेंट बदलें',
  'creditCards.statements.history': 'इतिहास',
  'creditCards.statements.historyLabel': '{date} के स्टेटमेंट का इतिहास',
  'creditCards.statements.void': 'रद्द करें',
  'creditCards.statements.voidLabel': '{date} का स्टेटमेंट रद्द करें',
  'creditCards.statements.record': 'दर्ज करें',
  'creditCards.statements.recordLabel': '{date} का स्टेटमेंट दर्ज करें',
  'creditCards.voided.title': 'रद्द किए गए स्टेटमेंट',
  'creditCards.voided.description': 'आपके रद्द किए गए स्टेटमेंट। इनका इतिहास रखा जाता है।',
  'creditCards.voided.statement': '{date} का स्टेटमेंट',
  'creditCards.voided.at': '{when} को रद्द किया',
  'creditCards.voided.historyLabel': '{date} के रद्द स्टेटमेंट का इतिहास',

  // Record a statement
  'creditCards.statement.title': 'स्टेटमेंट दर्ज करें',
  'creditCards.statement.editTitle': 'स्टेटमेंट बदलें',
  'creditCards.statement.description':
    'अपने बैंक के स्टेटमेंट PDF या SMS से आँकड़े लिखें। बदलाव करने पर पुराने आँकड़े इतिहास में रहते हैं।',
  'creditCards.statement.date': 'स्टेटमेंट की तारीख',
  'creditCards.statement.dateHelp': 'बंद साइकिल जिनका स्टेटमेंट दर्ज नहीं है।',
  'creditCards.statement.dateOption': '{date} (साइकिल {range})',
  'creditCards.statement.dateRequired': 'स्टेटमेंट की तारीख चुनें।',
  'creditCards.statement.amount': 'स्टेटमेंट की रकम',
  'creditCards.statement.amountHelp': 'स्टेटमेंट पर कुल देय रकम।',
  'creditCards.statement.minimum': 'न्यूनतम देय',
  'creditCards.statement.minimumHelp':
    'जैसा स्टेटमेंट पर छपा है; स्टेटमेंट की रकम से ज़्यादा नहीं।',
  'creditCards.statement.dueDate': 'देय तारीख',
  'creditCards.statement.dueDateHelp':
    'स्टेटमेंट पर लिखी भुगतान की तारीख (स्टेटमेंट की तारीख के बाद, 90 दिन के अंदर)।',
  'creditCards.statement.dueRequired': 'देय तारीख भरें।',
  'creditCards.statement.points': 'रिवॉर्ड पॉइंट',
  'creditCards.statement.pointsInvalid': 'पूरे पॉइंट लिखें, या खाली छोड़ दें।',
  'creditCards.statement.submit': 'स्टेटमेंट दर्ज करें',
  'creditCards.statement.save': 'बदलाव सहेजें',
  'creditCards.statement.recorded': 'स्टेटमेंट दर्ज हो गया।',
  'creditCards.statement.edited': 'स्टेटमेंट बदल गया। पुराने आँकड़े इसके इतिहास में हैं।',
  'creditCards.statement.gone': 'यह स्टेटमेंट अब दर्ज नहीं है। इसे बंद करके फिर से कोशिश करें।',
  'creditCards.statement.nothingToRecord':
    'हर बंद साइकिल का स्टेटमेंट पहले से दर्ज है। स्टेटमेंट की सूची से किसी को बदलें।',
  'creditCards.statement.voidTitle': 'यह स्टेटमेंट रद्द करें?',
  'creditCards.statement.voidBody':
    'यह इतिहास में रहेगा, और जब तक आप स्टेटमेंट दर्ज नहीं करते, साइकिल में फिर से Montra का अनुमान दिखेगा।',
  'creditCards.statement.voided': 'स्टेटमेंट रद्द हो गया।',
  'creditCards.history.title': 'स्टेटमेंट का इतिहास',
  'creditCards.history.description': 'हर संस्करण, नए पहले।',
  'creditCards.history.loading': 'इतिहास लोड हो रहा है…',
  'creditCards.history.error': 'हम इतिहास लोड नहीं कर सके',
  'creditCards.history.for': '{date} का स्टेटमेंट।',
  'creditCards.history.voided': 'यह रद्द है।',
  'creditCards.history.revision': 'संस्करण {number}: {change}',
  'creditCards.history.change.recorded': 'दर्ज किया',
  'creditCards.history.change.edited': 'बदला',
  'creditCards.history.change.voided': 'रद्द किया',

  // Record a payment
  'creditCards.payment.title': 'कार्ड भुगतान दर्ज करें',
  'creditCards.payment.description':
    'आपके किसी खाते से इस कार्ड पर किया गया भुगतान ट्रांसफ़र के रूप में दर्ज करता है। Montra कभी पैसे नहीं भेजता।',
  'creditCards.payment.from': 'किस खाते से चुकाया',
  'creditCards.payment.fromHelp': 'कार्ड की मुद्रा वाले आपके खाते।',
  'creditCards.payment.fromRequired': 'वह खाता चुनें जिससे आपने चुकाया।',
  'creditCards.payment.noSources':
    'भुगतान दर्ज करने के लिए कार्ड की मुद्रा में एक बैंक या बचत खाता जोड़ें।',
  'creditCards.payment.amount': 'चुकाई गई रकम',
  'creditCards.payment.date': 'चुकाने की तारीख',
  'creditCards.payment.dateRequired': 'चुकाने की तारीख भरें।',
  'creditCards.payment.noMoneyMoves':
    'यह सिर्फ़ भुगतान दर्ज करता है। स्थिति स्टेटमेंट की तारीख और देय तारीख के बीच के भुगतानों से तय होती है।',
  'creditCards.payment.submit': 'भुगतान दर्ज करें',
  'creditCards.payment.done': 'भुगतान दर्ज हो गया।',
  'creditCards.payment.transferDescription': 'कार्ड भुगतान: {name}',

  // Fees
  'creditCards.fees.title': 'फ़ीस और ब्याज',
  'creditCards.fees.description':
    'जिन शुल्कों को आपने फ़ीस के रूप में टैग किया, हर साइकिल में (पिछले 12 महीने), प्रकार के अनुसार।',
  'creditCards.fees.empty': 'कोई फ़ीस दर्ज नहीं।',
  'creditCards.fees.cycle': 'साइकिल {range}',
  'creditCards.feeKind.finance_charge': 'फ़ाइनेंस चार्ज',
  'creditCards.feeKind.late_fee': 'देरी की फ़ीस',
  'creditCards.feeKind.gst': 'GST',
  'creditCards.feeKind.annual_fee': 'सालाना फ़ीस',
  'creditCards.feeKind.other': 'अन्य फ़ीस',
  'creditCards.fee.title': 'फ़ीस जोड़ें',
  'creditCards.fee.description':
    'कार्ड पर पहले से लगे किसी शुल्क को टैग करें, या अपने स्टेटमेंट से नया शुल्क दर्ज करें।',
  'creditCards.fee.kind': 'फ़ीस का प्रकार',
  'creditCards.fee.mode': 'शुल्क',
  'creditCards.fee.modeTag': 'यह कार्ड पर पहले से है',
  'creditCards.fee.modeNew': 'नया शुल्क दर्ज करें',
  'creditCards.fee.charge': 'कार्ड पर शुल्क',
  'creditCards.fee.chargeHelp': 'मौजूदा और पिछले साइकिल के खर्च।',
  'creditCards.fee.loading': 'शुल्क लोड हो रहे हैं…',
  'creditCards.fee.noCharges': 'मौजूदा या पिछले साइकिल में कोई बिना टैग का शुल्क नहीं।',
  'creditCards.fee.pickRequired': 'शुल्क चुनें।',
  'creditCards.fee.amount': 'लगाई गई रकम',
  'creditCards.fee.date': 'लगाने की तारीख',
  'creditCards.fee.dateRequired': 'शुल्क लगने की तारीख भरें।',
  'creditCards.fee.note': 'नोट',
  'creditCards.fee.noteHelp': 'कभी कार्ड नंबर नहीं।',
  'creditCards.fee.submit': 'फ़ीस जोड़ें',
  'creditCards.fee.done': 'फ़ीस दर्ज हो गई।',
  'creditCards.fee.remove': 'टैग हटाएँ',
  'creditCards.fee.removeLabel': '{amount} का {kind} टैग हटाएँ',
  'creditCards.fee.removeTitle': 'यह फ़ीस टैग हटाएँ?',
  'creditCards.fee.removeBody':
    'लेन-देन कार्ड पर बना रहेगा; सिर्फ़ फ़ीस का टैग हटेगा (और इतिहास में रहेगा)।',
  'creditCards.fee.removed': 'फ़ीस टैग हटाया गया।',

  // EMIs
  'creditCards.emis.title': 'कार्ड EMI',
  'creditCards.emis.description':
    'EMI में बदली गई खरीदें। हर एक लोन और EMI में एक लोन है; बैलेंस कभी नहीं बदलते।',
  'creditCards.emis.empty': 'कोई कार्ड EMI नहीं।',
  'creditCards.emis.months': { one: '{count} महीना', other: '{count} महीने' },
  'creditCards.emis.openLoan': 'लोन खोलें',
  'creditCards.emi.title': 'खरीद को EMI में बदलें',
  'creditCards.emi.description':
    'लोन और EMI में खरीद से जुड़ा एक लोन बनाता है, जिसकी पहली EMI उस स्टेटमेंट की देय तारीख पर होगी जिसमें यह खरीद आती है।',
  'creditCards.emi.purchase': 'खरीद',
  'creditCards.emi.kindLabel': 'EMI का प्रकार',
  'creditCards.emi.kind.no_cost': 'नो-कॉस्ट EMI',
  'creditCards.emi.kind.standard': 'सामान्य EMI (ब्याज के साथ)',
  'creditCards.emi.tenure': 'EMI की संख्या (महीने)',
  'creditCards.emi.tenureInvalid': '1 से {max} महीने लिखें।',
  'creditCards.emi.tenureHelp':
    'ज़्यादा से ज़्यादा {max} महीने: नो-कॉस्ट EMI अधिकतम 60 महीने और सामान्य EMI अधिकतम 120 महीने चलती है।',
  'creditCards.emi.firstDue': 'पहली EMI की तारीख',
  'creditCards.emi.firstDueHelp':
    'खरीद वाले स्टेटमेंट की देय तारीख पहले से भरी है। खाली छोड़ें तो Montra इसे खुद तय करेगा।',
  'creditCards.emi.firstDueInvalid':
    'खरीद ({date}) के बाद की और उससे एक साल के अंदर की तारीख चुनें।',
  'creditCards.emi.rate': 'ब्याज दर (% सालाना)',
  'creditCards.emi.rateInvalid': 'दर संख्या में लिखें, ज़्यादा से ज़्यादा 4 दशमलव तक।',
  'creditCards.emi.processingFee': 'प्रोसेसिंग फ़ीस',
  'creditCards.emi.gst': 'ब्याज पर GST',
  'creditCards.emi.gstHelp': 'जैसा नो-कॉस्ट EMI के लिए आपके स्टेटमेंट पर दिखा है।',
  'creditCards.emi.noBalanceChange': 'कोई बैलेंस नहीं बदलता: यह सिर्फ़ लोन की योजना जोड़ता है।',
  'creditCards.emi.noPurchases':
    'मौजूदा या पिछले साइकिल में ऐसी कोई पोस्ट हुई खरीद नहीं जो पहले से EMI न हो।',
  'creditCards.emi.loading': 'खरीदें लोड हो रही हैं…',
  'creditCards.emi.submit': 'EMI बनाएँ',
  'creditCards.emi.done': 'लोन और EMI में EMI बन गई।',

  // Cycle comparison
  'creditCards.cycle.title': 'स्टेटमेंट बनाम Montra',
  'creditCards.cycle.heading': '{date} का स्टेटमेंट बनाम Montra',
  'creditCards.cycle.range': 'साइकिल {range}',
  'creditCards.cycle.back': 'कार्ड पर वापस',
  'creditCards.cycle.loading': 'साइकिल लोड हो रहा है…',
  'creditCards.cycle.error': 'हम यह साइकिल लोड नहीं कर सके',
  'creditCards.cycle.invalid': 'यह साइकिल नहीं दिखाया जा सकता',
  'creditCards.cycle.summary': 'दोनों कुल',
  'creditCards.cycle.statementAmount': 'स्टेटमेंट की रकम',
  'creditCards.cycle.notRecorded': 'दर्ज नहीं',
  'creditCards.cycle.montraTotal': 'Montra का साइकिल कुल',
  'creditCards.cycle.difference': 'स्टेटमेंट − Montra',
  'creditCards.cycle.carried': 'इस स्टेटमेंट की तारीख तक पिछले स्टेटमेंट से बाकी:',
  'creditCards.cycle.explainsDifference': 'अंतर समझाता है',
  'creditCards.cycle.explanation.matches': 'स्टेटमेंट Montra के साइकिल कुल से मेल खाता है।',
  'creditCards.cycle.explanation.difference_shown':
    'स्टेटमेंट Montra के कुल से अलग है। दोनों तरफ़ के लेन-देन नीचे दिए गए हैं।',
  'creditCards.cycle.explanation.carried_balance_possible':
    'पिछले स्टेटमेंट का कुछ हिस्सा बाकी था; बैंक इसे स्टेटमेंट की रकम में जोड़ते हैं।',
  'creditCards.cycle.explanation.boundary_transaction_matches':
    'साइकिल के ठीक बाहर का एक लेन-देन अंतर के बराबर है: हो सकता है बैंक ने इसे इसी स्टेटमेंट में जोड़ा हो।',
  'creditCards.cycle.explanation.not_recorded':
    'इस साइकिल का कोई स्टेटमेंट दर्ज नहीं है, इसलिए अभी तुलना के लिए कुछ नहीं है।',
  'creditCards.cycle.montraSide': 'Montra की तरफ़',
  'creditCards.cycle.montraSideHelp':
    'Montra के साइकिल कुल में गिना गया हर लेन-देन। इनका जोड़ ठीक उतना ही है।',
  'creditCards.cycle.montraCaption': 'Montra के साइकिल कुल में गिने गए लेन-देन',
  'creditCards.cycle.noneInCycle': 'इस साइकिल में कोई गिना गया लेन-देन नहीं।',
  'creditCards.cycle.payments': 'साइकिल में भुगतान',
  'creditCards.cycle.paymentsHelp':
    'भुगतान और सुधार दिखाए जाते हैं, पर खर्च में कभी नहीं गिने जाते।',
  'creditCards.cycle.paymentsCaption': 'साइकिल में भुगतान (गिने नहीं जाते)',
  'creditCards.cycle.nonePayments': 'इस साइकिल में कोई भुगतान नहीं।',
  'creditCards.cycle.beforeStart': 'साइकिल से ठीक पहले',
  'creditCards.cycle.beforeStartHelp':
    'साइकिल शुरू होने से पहले के 5 दिनों के गिने गए लेन-देन। हो सकता है बैंक ने इन्हें इसी स्टेटमेंट में जोड़ा हो।',
  'creditCards.cycle.beforeStartCaption': 'साइकिल से पहले के 5 दिनों के लेन-देन',
  'creditCards.cycle.afterEnd': 'स्टेटमेंट की तारीख के ठीक बाद',
  'creditCards.cycle.afterEndHelp':
    'स्टेटमेंट की तारीख के बाद के 5 दिनों के गिने गए लेन-देन। हो सकता है बैंक ने इन्हें इसी स्टेटमेंट में जोड़ा हो।',
  'creditCards.cycle.afterEndCaption': 'स्टेटमेंट की तारीख के बाद के 5 दिनों के लेन-देन',
  'creditCards.cycle.noneBoundary': 'कोई नहीं।',

  // Settings
  'creditCards.settings.title': 'कार्ड की सेटिंग',
  'creditCards.settings.description': '{name} की सेटिंग।',
  'creditCards.settings.back': 'कार्ड पर वापस',
  'creditCards.settings.cardTitle': 'कार्ड का ब्योरा',
  'creditCards.settings.limit': 'क्रेडिट लिमिट',
  'creditCards.settings.limitHelp': 'हटाने के लिए खाली छोड़ें। खाते पर सहेजी जाती है।',
  'creditCards.settings.statementDay': 'स्टेटमेंट का दिन',
  'creditCards.settings.statementDayHelp':
    'महीने का वह दिन जब स्टेटमेंट बनता है (1–31; छोटे महीने में आख़िरी दिन)।',
  'creditCards.settings.dueDay': 'भुगतान का देय दिन',
  'creditCards.settings.dueDayHelp': 'महीने का वह दिन जब भुगतान देय है (1–31)।',
  'creditCards.settings.dayInvalid': '1 से 31 तक का दिन लिखें।',
  'creditCards.settings.last4': 'आख़िरी 4 अंक',
  'creditCards.settings.last4Help':
    'ठीक 4 अंक, ताकि आप अपने कार्ड पहचान सकें। पूरा कार्ड नंबर कभी नहीं रखा जाता।',
  'creditCards.settings.last4Invalid': 'ठीक 4 अंक लिखें, कभी पूरा कार्ड नंबर नहीं।',
  'creditCards.settings.plannerTitle': 'कर्ज़-मुक्ति प्लानर के लिए',
  'creditCards.settings.plannerHelp':
    'सिर्फ़ लोन और EMI के कर्ज़-मुक्ति प्लानर में इस्तेमाल होते हैं। Montra इनसे कभी स्टेटमेंट का अनुमान नहीं लगाता।',
  'creditCards.settings.apr': 'सालाना प्रतिशत दर (APR, %)',
  'creditCards.settings.aprHelp':
    'जैसा आपके स्टेटमेंट पर है, ज़्यादा से ज़्यादा 4 दशमलव तक। हटाने के लिए खाली छोड़ें।',
  'creditCards.settings.percentInvalid': 'प्रतिशत संख्या में लिखें।',
  'creditCards.settings.minRule': 'न्यूनतम देय का नियम',
  'creditCards.settings.minRuleNow': 'अभी: बैलेंस का {percent} %, कम से कम {floor}।',
  'creditCards.settings.minRuleNone': 'कोई नियम नहीं।',
  'creditCards.settings.minPercent': 'बैलेंस का प्रतिशत',
  'creditCards.settings.minFloor': 'कम से कम',
  'creditCards.settings.minRuleHelp':
    'जैसे, बैलेंस का 5 %, कम से कम ₹200। दोनों भरें, या दोनों खाली करें।',
  'creditCards.settings.remindersTitle': 'रिमाइंडर',
  'creditCards.settings.remindDue': 'कार्ड भुगतान 3 दिन में देय है',
  'creditCards.settings.remindStatement': 'कार्ड का स्टेटमेंट दर्ज करने के लिए तैयार है',
  'creditCards.settings.remindOverdue': 'कार्ड भुगतान का समय निकल गया है',
  'creditCards.settings.remindersHelp':
    'रिमाइंडर में कभी रकम या दुकान का नाम नहीं होता। पूरी श्रेणी नोटिफ़िकेशन सेटिंग में बंद करें।',
  'creditCards.settings.save': 'सेटिंग सहेजें',
  'creditCards.settings.saved': 'कार्ड की सेटिंग सहेजी गई।',

  // Errors
  'creditCards.errors.card_account_not_credit_card':
    'सिर्फ़ क्रेडिट कार्ड खाते ही कार्ड के रूप में प्रबंधित हो सकते हैं।',
  'creditCards.errors.card_account_inactive':
    'यह खाता संग्रहित या बंद है। पहले इसे खातों में वापस लाएँ।',
  'creditCards.errors.card_cycle_days_missing': 'कार्ड का स्टेटमेंट का दिन और देय दिन भरें।',
  'creditCards.errors.card_archived':
    'यह कार्ड अब यहाँ प्रबंधित नहीं है। पहले इसे फिर से प्रबंधित करें।',
  'creditCards.errors.card_min_due_rule_incomplete':
    'न्यूनतम देय का प्रतिशत और कम से कम रकम, दोनों भरें, या दोनों खाली करें।',
  'creditCards.errors.card_not_statement_date':
    'यह इस कार्ड की स्टेटमेंट की तारीख नहीं है। कार्ड की सेटिंग में स्टेटमेंट का दिन जाँचें।',
  'creditCards.errors.card_not_statement_date_near':
    'यह इस कार्ड की स्टेटमेंट की तारीख नहीं है। सबसे पास की तारीखें {before} और {after} हैं।',
  'creditCards.errors.card_statement_in_future': 'यह स्टेटमेंट अभी बना नहीं है।',
  'creditCards.errors.card_minimum_above_amount':
    'न्यूनतम देय स्टेटमेंट की रकम से ज़्यादा नहीं हो सकता।',
  'creditCards.errors.card_due_date_invalid':
    'देय तारीख स्टेटमेंट की तारीख के बाद और उसके 90 दिन के अंदर होनी चाहिए।',
  'creditCards.errors.card_statement_exists':
    'इस तारीख का स्टेटमेंट पहले से दर्ज है। इसकी जगह स्टेटमेंट की सूची से उसे बदलें।',
  'creditCards.errors.card_statement_voided': 'यह स्टेटमेंट रद्द हो चुका है। नया दर्ज करें।',
  'creditCards.errors.card_fee_not_spend':
    'सिर्फ़ इस कार्ड का कोई खर्च ही फ़ीस के रूप में टैग हो सकता है।',
  'creditCards.errors.card_fee_exists': 'यह शुल्क पहले से फ़ीस के रूप में टैग है।',
  'creditCards.errors.card_emi_not_purchase':
    'सिर्फ़ इस कार्ड की पोस्ट हुई खरीद ही EMI में बदल सकती है।',
  'creditCards.errors.card_emi_exists': 'यह खरीद पहले से EMI है।',
  'creditCards.errors.card_emi_rate_not_allowed':
    'नो-कॉस्ट EMI में ब्याज दर नहीं होती। दर लिखने के लिए सामान्य EMI चुनें।',
  'creditCards.errors.card_emi_tenure_too_long':
    'इस तरह की EMI ज़्यादा से ज़्यादा {max} महीने चलती है।',
  'creditCards.errors.card_emi_tenure_too_long_generic':
    'नो-कॉस्ट EMI ज़्यादा से ज़्यादा 60 महीने और सामान्य EMI ज़्यादा से ज़्यादा 120 महीने चलती है।',
  'creditCards.errors.card_emi_first_due_invalid':
    'पहली EMI खरीद ({date}) के बाद और उससे एक साल के अंदर होनी चाहिए।',
  'creditCards.errors.card_emi_first_due_invalid_generic':
    'पहली EMI खरीद की तारीख के बाद और उससे एक साल के अंदर होनी चाहिए।',
  'creditCards.errors.card_emi_loan_limit': {
    one: 'आपका {count} लोन चालू है, जितने Montra रखता है। पहले लोन और EMI में कोई लोन बंद या संग्रहित करें।',
    other:
      'आपके {count} लोन चालू हैं, जितने Montra रखता है। पहले लोन और EMI में कोई लोन बंद या संग्रहित करें।',
  },
  'creditCards.errors.card_emi_loan_limit_generic':
    'आपके उतने लोन चालू हैं जितने Montra रखता है। पहले लोन और EMI में कोई लोन बंद या संग्रहित करें।',
  'creditCards.errors.card_emi_terms_invalid':
    'लोन और EMI इन EMI शर्तों को नहीं ले सकता। अवधि, दर और रकम जाँचें।',
  'creditCards.errors.card_emi_terms_invalid_field':
    'लोन और EMI इन EMI शर्तों को नहीं ले सकता। “{field}” जाँचें।',
  'creditCards.errors.masked_only': 'सिर्फ़ आख़िरी 4 अंक लिखें, कभी पूरा कार्ड नंबर नहीं।',
  'creditCards.errors.contains_secret': 'कार्ड या खाता नंबर हटाएँ। Montra कभी पूरे नंबर नहीं रखता।',
  'creditCards.errors.record_limit_reached': {
    one: 'आप ज़्यादा से ज़्यादा {count} कार्ड प्रबंधित कर सकते हैं। जिसकी ज़रूरत नहीं, उसका प्रबंधन बंद करें।',
    other:
      'आप ज़्यादा से ज़्यादा {count} कार्ड प्रबंधित कर सकते हैं। जिनकी ज़रूरत नहीं, उनका प्रबंधन बंद करें।',
  },
  'creditCards.errors.limitGeneric': 'आप प्रबंधित कार्डों की सीमा तक पहुँच गए हैं।',
  'creditCards.errors.changedElsewhere':
    'यह कार्ड कहीं और बदला गया। हमने इसे फिर से लोड किया: आँकड़े जाँचकर फिर कोशिश करें।',
  'creditCards.errors.emiUnavailable': 'कार्ड EMI अभी यहाँ उपलब्ध नहीं हैं।',
  'creditCards.errors.notFound': 'यह कार्ड या स्टेटमेंट नहीं मिला।',
} as const satisfies NamespaceTranslation<typeof en>;

export default messages;
