import type { NamespaceTranslation } from '../../types';
import type en from '../en/splitwise';

/** Hindi `splitwise` messages; missing keys fall back to English. */
const messages = {
  'splitwise.title': 'Splitwise से इम्पोर्ट',
  'splitwise.intro':
    'Splitwise ग्रुप का पुराना हिसाब इस ग्रुप में लाएँ। ग्रुप का एक्सपोर्ट अपलोड करें, हर Splitwise नाम को एक सदस्य से मिलाएँ, जाँचें कि हर बैलेंस फ़ाइल से बिल्कुल मेल खाता है, फिर इम्पोर्ट करें। जब तक कोई इसके किसी रिकॉर्ड को न बदले, आप इम्पोर्ट वापस ले सकते हैं।',
  'splitwise.introMember':
    'इस ग्रुप में Splitwise से हुए इम्पोर्ट। सिर्फ़ ग्रुप एडमिन इम्पोर्ट कर सकते हैं या उसे वापस ले सकते हैं।',
  'splitwise.new': 'नया इम्पोर्ट',
  'splitwise.backToGroup': 'ग्रुप पर वापस',
  'splitwise.backToHistory': 'इम्पोर्ट इतिहास पर वापस',
  'splitwise.adminsOnly': 'सिर्फ़ ग्रुप एडमिन Splitwise से इम्पोर्ट कर सकते हैं।',
  'splitwise.archivedTitle': 'यह ग्रुप आर्काइव है',
  'splitwise.archivedBody':
    'Splitwise से इम्पोर्ट करने के लिए ग्रुप को वापस चालू करें। इतिहास दिखता रहेगा।',
  'splitwise.backToGroups': 'सभी ग्रुप पर वापस',
  'splitwise.groupLoading': 'ग्रुप लोड हो रहा है…',
  'splitwise.groupError': 'हम ग्रुप लोड नहीं कर सके',
  'splitwise.groupNotFound': 'ग्रुप नहीं मिला',
  'splitwise.groupNotFoundBody': 'हो सकता है इसे हटा दिया गया हो, या अब आप इसके सदस्य न हों।',
  'splitwise.you': 'आप',
  'splitwise.someone': 'कोई',

  'splitwise.status.draft': 'ड्राफ़्ट',
  'splitwise.status.imported': 'इम्पोर्ट हुआ',
  'splitwise.status.undone': 'वापस लिया गया',
  'splitwise.status.discarded': 'छोड़ दिया गया',

  'splitwise.history.title': 'इम्पोर्ट इतिहास',
  'splitwise.history.description': 'इस ग्रुप में Splitwise से हुए सभी इम्पोर्ट, सबसे नए पहले।',
  'splitwise.history.loading': 'इम्पोर्ट लोड हो रहे हैं…',
  'splitwise.history.error': 'हम इम्पोर्ट लोड नहीं कर सके',
  'splitwise.history.empty': 'अभी कोई इम्पोर्ट नहीं',
  'splitwise.history.emptyBody':
    'Splitwise से ग्रुप को स्प्रेडशीट (CSV) के रूप में एक्सपोर्ट करें और यहाँ अपलोड करें।',
  'splitwise.history.emptyMemberBody':
    'जब कोई ग्रुप एडमिन Splitwise से इम्पोर्ट करेगा, वह यहाँ दिखेगा।',
  'splitwise.history.unnamed': 'Splitwise एक्सपोर्ट',
  'splitwise.history.counts':
    'खर्च: {expenses} · भुगतान: {payments} · छोड़ी गई पंक्तियाँ: {skipped}',
  'splitwise.history.importedCount': {
    one: '{count} रिकॉर्ड इम्पोर्ट हुआ',
    other: '{count} रिकॉर्ड इम्पोर्ट हुए',
  },
  'splitwise.history.started': '{date} को {name} ने शुरू किया',
  'splitwise.history.importedAt': '{date} को इम्पोर्ट हुआ',
  'splitwise.history.undoneAt': '{date} को वापस लिया गया',
  'splitwise.history.continue': 'जारी रखें',
  'splitwise.history.continueNamed': '{name} का इम्पोर्ट जारी रखें',
  'splitwise.history.view': 'देखें',
  'splitwise.history.viewNamed': '{name} का इम्पोर्ट देखें',

  'splitwise.steps.label': 'इम्पोर्ट के चरण',
  'splitwise.steps.position': '{total} में से चरण {number}:',
  'splitwise.steps.done': '(पूरा)',
  'splitwise.steps.upload': 'अपलोड',
  'splitwise.steps.members': 'सदस्य मिलाएँ',
  'splitwise.steps.rates': 'दरें',
  'splitwise.steps.preview': 'जाँचें और इम्पोर्ट करें',

  'splitwise.file.title': 'Splitwise एक्सपोर्ट अपलोड करें',
  'splitwise.file.description': 'CSV फ़ॉर्मेट में Splitwise ग्रुप एक्सपोर्ट।',
  'splitwise.file.how1': 'Splitwise में ग्रुप खोलें और “Export as spreadsheet” चुनें।',
  'splitwise.file.how2': 'CSV फ़ाइल को बिना बदले सेव करें।',
  'splitwise.file.how3': 'उसे यहाँ अपलोड करें। आपकी पुष्टि तक कुछ भी इम्पोर्ट नहीं होगा।',
  'splitwise.file.label': 'Splitwise एक्सपोर्ट (CSV)',
  'splitwise.file.help': 'सिर्फ़ CSV, अधिकतम {max} MB।',
  'splitwise.file.privacy':
    'अपलोड की गई फ़ाइल सिर्फ़ आप देख सकते हैं। पढ़ने से पहले उसकी मैलवेयर जाँच होती है।',
  'splitwise.file.required': 'अपलोड करने के लिए CSV फ़ाइल चुनें।',
  'splitwise.file.type': 'Splitwise से एक्सपोर्ट की गई .csv फ़ाइल चुनें।',
  'splitwise.file.empty': 'यह फ़ाइल खाली है।',
  'splitwise.file.tooLarge': 'फ़ाइल {max} MB से बड़ी है।',
  'splitwise.file.submit': 'अपलोड करें और पढ़ें',
  'splitwise.file.checkAgain': 'फिर से जाँचें',
  'splitwise.file.cancelUpload': 'अपलोड रद्द करें',
  'splitwise.file.cancelled': 'अपलोड रद्द किया गया।',
  'splitwise.file.failed': 'अपलोड पूरा नहीं हुआ। अपना कनेक्शन देखें और फिर कोशिश करें।',
  'splitwise.file.uploading': 'फ़ाइल अपलोड हो रही है…',
  'splitwise.file.reading': 'एक्सपोर्ट पढ़ा जा रहा है…',
  'splitwise.file.read': 'एक्सपोर्ट पढ़ लिया गया। अब सदस्य मिलाएँ।',
  'splitwise.file.scanPendingTitle': 'फ़ाइल की जाँच अभी चल रही है',
  'splitwise.file.scanPendingBody':
    'पढ़ने से पहले हम हर फ़ाइल की मैलवेयर जाँच करते हैं। हम थोड़ी देर में फिर कोशिश करेंगे, या आप खुद फिर से जाँच सकते हैं।',
  'splitwise.file.problem.generic':
    'यह फ़ाइल इम्पोर्ट नहीं हो सकती। Splitwise से ग्रुप फिर से एक्सपोर्ट करें।',
  'splitwise.file.problem.empty': 'फ़ाइल खाली है, या उसमें हेडर पंक्ति नहीं है।',
  'splitwise.file.problem.malformed':
    'फ़ाइल Splitwise एक्सपोर्ट की तरह पढ़ी नहीं जा सकी। ग्रुप को फिर से CSV में एक्सपोर्ट करें और बिना बदले अपलोड करें।',
  'splitwise.file.problem.not_splitwise':
    'यह Splitwise ग्रुप एक्सपोर्ट नहीं है। हेडर में Date, Description, Category, Cost, Currency और फिर हर सदस्य का एक कॉलम होना चाहिए।',
  'splitwise.file.problem.too_large':
    'फ़ाइल बहुत बड़ी है। Splitwise एक्सपोर्ट अधिकतम 10 MB का हो सकता है।',
  'splitwise.file.problem.too_many_rows':
    'फ़ाइल में बहुत ज़्यादा पंक्तियाँ हैं। कम समय का एक्सपोर्ट लें।',
  'splitwise.file.problem.too_many_rowsMax': {
    one: 'फ़ाइल में बहुत ज़्यादा पंक्तियाँ हैं (अधिकतम {count})। कम समय का एक्सपोर्ट लें।',
    other: 'फ़ाइल में बहुत ज़्यादा पंक्तियाँ हैं (अधिकतम {count})। कम समय का एक्सपोर्ट लें।',
  },
  'splitwise.file.problem.too_many_columns': 'फ़ाइल में सदस्यों के बहुत ज़्यादा कॉलम हैं।',
  'splitwise.file.problem.too_many_columnsMax': {
    one: 'फ़ाइल में सदस्यों के बहुत ज़्यादा कॉलम हैं (अधिकतम {count} सदस्य)।',
    other: 'फ़ाइल में सदस्यों के बहुत ज़्यादा कॉलम हैं (अधिकतम {count} सदस्य)।',
  },
  'splitwise.file.problem.cell_too_long': 'फ़ाइल का एक सेल पढ़ने के लिए बहुत लंबा है।',
  'splitwise.file.problem.duplicate_member': 'सदस्यों के दो कॉलम का नाम एक जैसा है।',
  'splitwise.file.problem.duplicate_memberNamed': 'सदस्यों के दो कॉलम का नाम “{name}” है।',
  'splitwise.file.problem.no_total_row':
    'फ़ाइल में “Total balance” पंक्ति नहीं है। Splitwise से पूरा ग्रुप एक्सपोर्ट करें (Export as spreadsheet)।',

  'splitwise.wizard.loading': 'इम्पोर्ट लोड हो रहा है…',
  'splitwise.wizard.error': 'हम यह इम्पोर्ट लोड नहीं कर सके',
  'splitwise.wizard.notFound': 'इम्पोर्ट नहीं मिला',
  'splitwise.wizard.notFoundBody': 'हो सकता है यह किसी दूसरे ग्रुप का हो, या लिंक गलत हो।',
  'splitwise.wizard.file': 'फ़ाइल: {name}',
  'splitwise.wizard.reloaded': 'हमने नया संस्करण लोड किया',

  'splitwise.members.title': 'हर Splitwise नाम को एक सदस्य से मिलाएँ',
  'splitwise.members.description':
    'फ़ाइल का हर नाम इस ग्रुप का एक मौजूदा सदस्य होना चाहिए। जिन सदस्यों का नाम बिल्कुल एक जैसा है, वे पहले से चुने हुए हैं।',
  'splitwise.members.selectLabel': '“{name}” के लिए ग्रुप सदस्य',
  'splitwise.members.placeholder': 'अभी मिलाया नहीं गया',
  'splitwise.members.suggested': 'सुझाया गया',
  'splitwise.members.suggestedHelp': 'सुझाया गया क्योंकि नाम बिल्कुल एक जैसे हैं।',
  'splitwise.members.duplicate': '{member} पहले से “{name}” के लिए चुने गए हैं। किसी और को चुनें।',
  'splitwise.members.fixDuplicates': 'एक सदस्य सिर्फ़ एक Splitwise नाम के लिए हो सकता है।',
  'splitwise.members.unmappedTitle': {
    one: '{count} नाम अभी मिलाया नहीं गया',
    other: '{count} नाम अभी मिलाए नहीं गए',
  },
  'splitwise.members.unmappedNames': 'मिलाए नहीं गए: {names}।',
  'splitwise.members.inviteFirst':
    'अगर कोई अभी इस ग्रुप में नहीं है, तो पहले उन्हें आमंत्रित करें। उनके जुड़ने के बाद यहाँ लौटकर उन्हें मिलाएँ।',
  'splitwise.members.inviteLink': 'लोगों को ग्रुप में आमंत्रित करें',
  'splitwise.members.mapAll': 'आगे बढ़ने के लिए हर नाम को एक सदस्य से मिलाएँ।',
  'splitwise.members.save': 'सेव करें और आगे बढ़ें',

  'splitwise.rates.title': 'विनिमय दरें',
  'splitwise.rates.description':
    'कुछ पंक्तियाँ ग्रुप की मुद्रा के अलावा किसी और मुद्रा में हैं। हर मुद्रा के लिए एक दर डालें।',
  'splitwise.rates.disclosureTitle': 'दर का इस्तेमाल कैसे होता है',
  'splitwise.rates.disclosure':
    'हर बदला गया रिकॉर्ड अपनी मूल रकम रखता है और यहाँ डाली गई दर दिखाता है। उसकी {currency} रकम उसी दर से निकाली जाती है।',
  'splitwise.rates.label': 'दर: 1 {from} = कितने {to}',
  'splitwise.rates.help': 'एक {from} कितने {to} के बराबर है, जैसे 83.25।',
  'splitwise.rates.issue.empty': 'दर डालें।',
  'splitwise.rates.issue.format': 'दर संख्या में डालें, जैसे 83.25।',
  'splitwise.rates.issue.precision': 'दशमलव के बाद ज़्यादा से ज़्यादा 12 अंक लिखें।',
  'splitwise.rates.issue.zero': 'दर शून्य से ज़्यादा होनी चाहिए।',
  'splitwise.rates.issue.ambiguous':
    'हम नहीं समझ पाए कि दशमलव बिंदु कौन सा है। हज़ार के विभाजक के बिना दर लिखें।',
  'splitwise.rates.save': 'सेव करें और आगे बढ़ें',

  'splitwise.preview.title': 'क्या इम्पोर्ट होगा',
  'splitwise.preview.description':
    'खर्च फ़ाइल की तारीखों पर ही रहेंगे। भुगतान पुष्ट सेटलमेंट बनेंगे, जिन पर इम्पोर्ट का निशान होगा।',
  'splitwise.preview.expenses': 'खर्च',
  'splitwise.preview.netExpenses': 'नेट एंट्री',
  'splitwise.preview.netHelp':
    'कई भुगतान करने वालों वाली पंक्तियाँ “इम्पोर्ट (नेट)” नाम की एक एंट्री बनती हैं जो हर बैलेंस बनाए रखती है। पूरी लागत उसके नोट्स में रहती है।',
  'splitwise.preview.payments': 'भुगतान',
  'splitwise.preview.alreadyImported': 'पहले से इम्पोर्ट हुई पंक्तियाँ',
  'splitwise.preview.skipped': 'छोड़ी गई पंक्तियाँ',
  'splitwise.preview.dates': 'तारीखें',
  'splitwise.preview.noDates': 'तारीख वाली कोई पंक्ति नहीं',
  'splitwise.preview.currencies': 'मुद्राएँ',
  'splitwise.preview.none': 'कोई नहीं',
  'splitwise.preview.groupCurrency': 'ग्रुप की मुद्रा',
  'splitwise.preview.duplicateTitle': 'यह फ़ाइल पहले ही इम्पोर्ट हो चुकी है',
  'splitwise.preview.duplicateBody':
    'यही फ़ाइल इस ग्रुप में पहले इम्पोर्ट हो चुकी है, इसलिए कुछ नया इम्पोर्ट नहीं होगा।',
  'splitwise.preview.duplicateLink': 'पिछला इम्पोर्ट खोलें',

  'splitwise.check.title': 'बैलेंस जाँच',
  'splitwise.check.description':
    'पंक्तियों से दोबारा बना हर सदस्य का बैलेंस, फ़ाइल की “Total balance” पंक्ति के सामने। इम्पोर्ट के लिए सब बराबर होने चाहिए।',
  'splitwise.check.balancedTitle': 'हर बैलेंस फ़ाइल से मेल खाता है',
  'splitwise.check.balancedBody':
    'इम्पोर्ट के बाद इन रिकॉर्ड से हर सदस्य का बैलेंस फ़ाइल की Total balance पंक्ति के बिल्कुल बराबर होगा।',
  'splitwise.check.unbalancedTitle': 'कुछ बैलेंस फ़ाइल से मेल नहीं खाते',
  'splitwise.check.unbalancedBody':
    'पंक्तियों का जोड़ फ़ाइल की Total balance पंक्ति से मेल नहीं खाता, इसलिए यह फ़ाइल इम्पोर्ट नहीं हो सकती। Splitwise से ग्रुप फिर से एक्सपोर्ट करें और नई फ़ाइल अपलोड करें।',
  'splitwise.check.empty': 'जाँचने के लिए कोई बैलेंस नहीं है।',
  'splitwise.check.caption': '{currency} में बैलेंस',
  'splitwise.check.allMatch': 'सब मेल खाते हैं',
  'splitwise.check.someDiffer': 'कुछ अलग हैं',
  'splitwise.check.missingTotal':
    'फ़ाइल में {currency} की पंक्तियाँ हैं, पर उसकी Total balance पंक्ति नहीं है।',
  'splitwise.check.name': 'Splitwise नाम',
  'splitwise.check.imported': 'पंक्तियों से बना',
  'splitwise.check.fileTotal': 'फ़ाइल का Total balance',
  'splitwise.check.difference': 'अंतर',
  'splitwise.check.result': 'नतीजा',
  'splitwise.check.match': 'मेल खाता है',
  'splitwise.check.mismatch': 'मेल नहीं खाता',

  'splitwise.change.title': 'ग्रुप बैलेंस में बदलाव',
  'splitwise.change.description':
    'इम्पोर्ट के बाद हर सदस्य का ग्रुप बैलेंस कैसे बदलेगा। धनात्मक: उन्हें और पैसे मिलने हैं।',
  'splitwise.change.caption': 'हर बैलेंस में बदलाव, {currency} में',
  'splitwise.change.member': 'सदस्य',
  'splitwise.change.change': 'बदलाव',
  'splitwise.change.asNamed': 'फ़ाइल में: {name}',
  'splitwise.change.empty': 'बैलेंस में कोई बदलाव नहीं।',

  'splitwise.skipped.title': {
    one: '{count} पंक्ति छोड़ी गई',
    other: '{count} पंक्तियाँ छोड़ी गईं',
  },
  'splitwise.skipped.description': 'ये पंक्तियाँ इम्पोर्ट नहीं होंगी।',
  'splitwise.skipped.caption': 'छोड़ी गई पंक्तियाँ',
  'splitwise.skipped.line': 'पंक्ति संख्या',
  'splitwise.skipped.row': 'पंक्ति',
  'splitwise.skipped.reason': 'कारण',
  'splitwise.skipped.noDescription': 'कोई विवरण नहीं',
  'splitwise.skipped.more': {
    one: '{count} में से {shown} छोड़ी गई पंक्ति दिखाई जा रही है।',
    other: '{count} में से {shown} छोड़ी गई पंक्तियाँ दिखाई जा रही हैं।',
  },
  'splitwise.skip.zero_row': 'हर रकम शून्य है',
  'splitwise.skip.unknown_currency': 'अनजान मुद्रा',
  'splitwise.skip.invalid_date': 'तारीख पढ़ी नहीं जा सकी',
  'splitwise.skip.invalid_amount': 'कोई रकम पढ़ी नहीं जा सकी',
  'splitwise.skip.unbalanced': 'सदस्यों की रकमों का जोड़ शून्य नहीं है',
  'splitwise.skip.payment_shape': 'भुगतान एक व्यक्ति से किसी एक दूसरे व्यक्ति को होना चाहिए',
  'splitwise.skip.malformed_row': 'पंक्ति पढ़ी नहीं जा सकी',
  'splitwise.skip.converted_too_small': 'दर से बदलने पर बहुत छोटी',
  'splitwise.skip.other': 'इम्पोर्ट नहीं हो सकती',

  'splitwise.blocker.title': 'आप अभी इम्पोर्ट नहीं कर सकते',
  'splitwise.blocker.not_admin': 'सिर्फ़ ग्रुप एडमिन इम्पोर्ट कर सकते हैं।',
  'splitwise.blocker.group_archived': 'ग्रुप आर्काइव है। पहले उसे वापस चालू करें।',
  'splitwise.blocker.already_imported': 'यह फ़ाइल पहले ही इस ग्रुप में इम्पोर्ट हो चुकी है।',
  'splitwise.blocker.members_unmapped': 'कुछ Splitwise नाम अभी किसी सदस्य से नहीं मिलाए गए।',
  'splitwise.blocker.members_unmappedNamed': 'पहले इन नामों को किसी सदस्य से मिलाएँ: {names}।',
  'splitwise.blocker.rate_required': 'ग्रुप की मुद्रा के अलावा हर मुद्रा के लिए दर डालें।',
  'splitwise.blocker.rate_requiredNamed': 'इनके लिए दर डालें: {currencies}।',
  'splitwise.blocker.totals_mismatch': 'बैलेंस फ़ाइल की Total balance पंक्ति से मेल नहीं खाते।',
  'splitwise.blocker.nothing_to_import': 'हर पंक्ति पहले ही इम्पोर्ट हो चुकी है या छोड़ी गई है।',
  'splitwise.blocker.other': 'पहले कुछ और बदलना होगा।',

  'splitwise.confirm.title': 'इम्पोर्ट',
  'splitwise.confirm.description':
    'सब कुछ एक साथ इम्पोर्ट होता है, या कुछ भी नहीं। सदस्यों को हर पंक्ति के लिए नहीं, सिर्फ़ एक गतिविधि एंट्री मिलती है।',
  'splitwise.confirm.button': {
    one: '{count} रिकॉर्ड इम्पोर्ट करें',
    other: '{count} रिकॉर्ड इम्पोर्ट करें',
  },
  'splitwise.confirm.progress': {
    one: '{count} रिकॉर्ड इम्पोर्ट हो रहा है…',
    other: '{count} रिकॉर्ड इम्पोर्ट हो रहे हैं…',
  },
  'splitwise.confirm.done': {
    one: 'Splitwise से {count} रिकॉर्ड इम्पोर्ट हुआ',
    other: 'Splitwise से {count} रिकॉर्ड इम्पोर्ट हुए',
  },

  'splitwise.discard.button': 'ड्राफ़्ट छोड़ें',
  'splitwise.discard.title': 'यह ड्राफ़्ट छोड़ें?',
  'splitwise.discard.body': 'कुछ भी इम्पोर्ट नहीं हुआ। आप बाद में फ़ाइल फिर से अपलोड कर सकते हैं।',
  'splitwise.discard.confirm': 'ड्राफ़्ट छोड़ें',
  'splitwise.discard.done': 'ड्राफ़्ट छोड़ दिया गया',

  'splitwise.result.importedTitle': {
    one: '{count} रिकॉर्ड इम्पोर्ट हुआ',
    other: '{count} रिकॉर्ड इम्पोर्ट हुए',
  },
  'splitwise.result.importedBody':
    'ग्रुप के बैलेंस में अब Splitwise का हिसाब शामिल है। इम्पोर्ट हुए रिकॉर्ड पर “Splitwise से इम्पोर्ट” लिखा है।',
  'splitwise.result.undoneTitle': 'यह इम्पोर्ट वापस लिया गया',
  'splitwise.result.undoneBody': 'इसके जोड़े हर रिकॉर्ड को हटा दिया गया। ग्रुप पहले जैसा है।',
  'splitwise.result.discardedTitle': 'यह ड्राफ़्ट छोड़ दिया गया',
  'splitwise.result.draftTitle': 'ड्राफ़्ट इम्पोर्ट',
  'splitwise.result.draftReadOnly': 'सिर्फ़ ग्रुप एडमिन यह इम्पोर्ट जारी रख सकते हैं।',
  'splitwise.result.otherTitle': 'Splitwise इम्पोर्ट',
  'splitwise.result.file': 'फ़ाइल',
  'splitwise.result.status': 'स्थिति',
  'splitwise.result.records': 'इम्पोर्ट हुए रिकॉर्ड',
  'splitwise.result.importedAt': 'इम्पोर्ट हुआ',
  'splitwise.result.undoneAt': 'वापस लिया गया',
  'splitwise.result.when': '{date}, {name} द्वारा',
  'splitwise.result.parser': 'रीडर संस्करण',
  'splitwise.result.balances': 'बैलेंस देखें',
  'splitwise.result.expenses': 'खर्च देखें',
  'splitwise.result.group': 'ग्रुप खोलें',
  'splitwise.result.details': 'फ़ाइल में क्या था',

  'splitwise.undo.button': 'इम्पोर्ट वापस लें',
  'splitwise.undo.buttonNamed': '{name} का इम्पोर्ट वापस लें',
  'splitwise.undo.title': 'यह इम्पोर्ट वापस लें?',
  'splitwise.undo.body': {
    one: 'इस इम्पोर्ट का जोड़ा {count} रिकॉर्ड हटा दिया जाएगा और बैलेंस पहले जैसे हो जाएँगे। इतिहास रखा जाता है।',
    other:
      'इस इम्पोर्ट के जोड़े {count} रिकॉर्ड हटा दिए जाएँगे और बैलेंस पहले जैसे हो जाएँगे। इतिहास रखा जाता है।',
  },
  'splitwise.undo.confirm': 'इम्पोर्ट वापस लें',
  'splitwise.undo.done': {
    one: 'इम्पोर्ट वापस लिया गया ({count} रिकॉर्ड)',
    other: 'इम्पोर्ट वापस लिया गया ({count} रिकॉर्ड)',
  },
  'splitwise.undo.unavailableTitle': 'वापस लेना उपलब्ध नहीं है',
  'splitwise.undo.blocked': 'वापस लेना उपलब्ध नहीं है: {reason}',
  'splitwise.undoBlocked.expense_changed': 'किसी सदस्य ने इम्पोर्ट हुआ खर्च बदला है।',
  'splitwise.undoBlocked.settlement_changed': 'किसी सदस्य ने इम्पोर्ट हुआ भुगतान बदला है।',
  'splitwise.undoBlocked.commented': 'किसी सदस्य ने इम्पोर्ट हुए रिकॉर्ड पर टिप्पणी की है।',
  'splitwise.undoBlocked.disputed': 'किसी सदस्य ने इम्पोर्ट हुए रिकॉर्ड पर आपत्ति की है।',
  'splitwise.undoBlocked.personal_record':
    'किसी सदस्य ने इम्पोर्ट हुए रिकॉर्ड को अपने खाते से जोड़ा है।',
  'splitwise.undoBlocked.other': 'किसी सदस्य ने इम्पोर्ट हुआ रिकॉर्ड बदला है।',

  'splitwise.errors.splitwise_members_unmapped': {
    one: 'पहले इस नाम को किसी सदस्य से मिलाएँ (ग्रुप में न हों तो आमंत्रित करें): {names}।',
    other:
      'पहले इन नामों को सदस्यों से मिलाएँ (जो ग्रुप में नहीं हैं उन्हें आमंत्रित करें): {names}।',
  },
  'splitwise.errors.splitwise_members_unmappedGeneric':
    'पहले हर Splitwise नाम को किसी सदस्य से मिलाएँ। जो ग्रुप में नहीं हैं उन्हें आमंत्रित करें।',
  'splitwise.errors.splitwise_rate_required': 'इनके लिए दर डालें: {currencies}।',
  'splitwise.errors.splitwise_rate_requiredGeneric':
    'ग्रुप की मुद्रा के अलावा हर मुद्रा के लिए दर डालें।',
  'splitwise.errors.splitwise_totals_mismatch':
    'दोबारा बने बैलेंस फ़ाइल की Total balance पंक्ति से मेल नहीं खाते, इसलिए कुछ भी इम्पोर्ट नहीं हुआ।',
  'splitwise.errors.splitwise_nothing_to_import':
    'इस फ़ाइल की हर पंक्ति पहले ही इम्पोर्ट हो चुकी है या छोड़ी गई है।',
  'splitwise.errors.splitwise_file_already_imported':
    'यह फ़ाइल पहले ही इस ग्रुप में इम्पोर्ट हो चुकी है। इम्पोर्ट करने को कुछ नया नहीं है।',
  'splitwise.errors.splitwise_rows_already_imported':
    'इनमें से कुछ पंक्तियाँ इस बीच इम्पोर्ट हो गईं। हमने इम्पोर्ट फिर से लोड किया।',
  'splitwise.errors.splitwise_import_not_draft':
    'यह इम्पोर्ट पहले ही पुष्ट हो चुका है या छोड़ दिया गया है।',
  'splitwise.errors.splitwise_import_not_imported':
    'सिर्फ़ इम्पोर्ट हुआ बैच ही वापस लिया जा सकता है।',
  'splitwise.errors.splitwise_import_changed':
    'यह इम्पोर्ट अब वापस नहीं लिया जा सकता: {reason} इसकी जगह उन रिकॉर्ड को एक-एक करके बदलें या हटाएँ।',
  'splitwise.errors.splitwise_import_changedGeneric':
    'किसी सदस्य ने इम्पोर्ट हुआ रिकॉर्ड बदला है, इसलिए यह इम्पोर्ट अब वापस नहीं लिया जा सकता।',
  'splitwise.errors.splitwise_name_unknown':
    '“{name}” इस फ़ाइल का सदस्य कॉलम नहीं है। फ़ाइल फिर से अपलोड करें।',
  'splitwise.errors.splitwise_member_not_active':
    '“{name}” को ग्रुप के किसी मौजूदा सदस्य से मिलाएँ। अगर वे ग्रुप में नहीं हैं, तो पहले उन्हें आमंत्रित करें।',
  'splitwise.errors.splitwise_member_twice':
    '“{name}” और “{other}” दोनों एक ही सदस्य नहीं हो सकते। इनमें से एक के लिए कोई दूसरा सदस्य चुनें।',
  'splitwise.errors.splitwise_rate_currency':
    '{currency} इस फ़ाइल की ग्रुप के अलावा कोई मुद्रा नहीं है।',
  'splitwise.errors.splitwise_rate_invalid': '{currency} के लिए शून्य से ज़्यादा सटीक दर डालें।',
  'splitwise.errors.group_archived': 'यह ग्रुप आर्काइव है। बदलाव के लिए इसे वापस चालू करें।',
  'splitwise.errors.file_scan_pending':
    'हम अभी यह फ़ाइल जाँच रहे हैं। थोड़ी देर में फिर कोशिश करें।',
  'splitwise.errors.file_infected':
    'इस फ़ाइल में मैलवेयर मिला, इसलिए इसे रोक दिया गया। साफ़ कॉपी अपलोड करें।',
  'splitwise.errors.file_scan_failed':
    'हम इस फ़ाइल की मैलवेयर जाँच नहीं कर सके। इसे फिर से अपलोड करें।',
  'splitwise.errors.fileNotReady': 'अपलोड अभी तैयार नहीं है। फ़ाइल फिर से अपलोड करें।',
  'splitwise.errors.members': 'मिलान जाँचें: हर Splitwise नाम के लिए अलग मौजूदा सदस्य चाहिए।',
  'splitwise.errors.rates': 'हर मुद्रा के लिए शून्य से ज़्यादा दर डालें।',
  'splitwise.errors.dailyCap':
    'आज के लिए Splitwise एक्सपोर्ट पढ़ने की सीमा पूरी हो गई। बाद में फिर कोशिश करें।',
  'splitwise.errors.dailyCapWait':
    'आज के लिए Splitwise एक्सपोर्ट पढ़ने की सीमा पूरी हो गई। {wait} बाद फिर कोशिश करें।',
  'splitwise.errors.changedElsewhere':
    'जब आप देख रहे थे, किसी ने यह इम्पोर्ट बदल दिया। हमने नया संस्करण लोड किया; उसे जाँचें और फिर कोशिश करें।',
  'splitwise.errors.maybeStarted': 'हो सकता है यह पहले ही शुरू हो चुका हो। इम्पोर्ट इतिहास देखें।',
  'splitwise.errors.notFound': 'यह इम्पोर्ट अब मौजूद नहीं है।',
  'splitwise.errors.forbidden': 'सिर्फ़ ग्रुप एडमिन यह कर सकते हैं।',
} as const satisfies NamespaceTranslation<typeof en>;

export default messages;
