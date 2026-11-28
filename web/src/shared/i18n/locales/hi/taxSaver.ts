import type { NamespaceTranslation } from '../../types';
import type en from '../en/taxSaver';

/** Hindi `taxSaver` messages; missing keys fall back to English. */
const messages = {
  // Shared
  'taxSaver.title': 'टैक्स सेवर',
  'taxSaver.description':
    'हर वित्त वर्ष की कटौतियों को सीमाओं के मुकाबले दर्ज करें, प्रमाण रखें और किराए की रसीदें बनाएँ। यह ट्रैकर है, कर सलाह नहीं: Montra कभी आपका टैक्स नहीं निकालता और न कोई व्यवस्था चुनता है।',
  'taxSaver.fy': 'वित्त वर्ष {fy}',
  'taxSaver.formerly': 'पहले {section}',
  'taxSaver.backToOverview': 'टैक्स सेवर पर वापस',
  'taxSaver.backToYear': 'वित्त वर्ष {fy} पर वापस',
  'taxSaver.backToCategory': '{category} पर वापस',
  'taxSaver.notFound': 'नहीं मिला',
  'taxSaver.notFoundBody': 'हो सकता है इसे हटा दिया गया हो, या लिंक गलत हो।',
  'taxSaver.unsupported.title': 'इस साल के लिए कोई सीमा तालिका नहीं',
  'taxSaver.unsupported.body':
    'Montra के पास इस वित्त वर्ष के लिए अभी कोई सीमा तालिका नहीं है, इसलिए इसे दर्ज नहीं किया जा सकता।',

  // Limits table
  'taxSaver.limits.region': 'वित्त वर्ष {fy} की सीमाएँ',
  'taxSaver.limits.pendingReview': 'समीक्षा बाकी',
  'taxSaver.limits.about': 'इन सीमाओं के बारे में',
  'taxSaver.limits.source': 'ये कहाँ से हैं',
  'taxSaver.limits.reviewNote': 'अभी समीक्षा बाकी',
  'taxSaver.limits.notAdvice': 'कर सलाह नहीं',
  'taxSaver.limits.notAdviceBody':
    'Montra राशियों को सीमाओं के मुकाबले दर्ज करता है। यह टैक्स नहीं निकालता, कोई व्यवस्था नहीं चुनता और HRA छूट नहीं निकालता।',
  'taxSaver.disclaimer.limits_as_recorded_old_regime_check_professional':
    'वित्त वर्ष {year} की सीमाएँ, जैसी Montra ने दर्ज की हैं। ये कटौतियाँ केवल पुरानी कर व्यवस्था में लागू होती हैं। किसी कर विशेषज्ञ से जाँच लें।',
  'taxSaver.act.income_tax_act_1961': 'आयकर अधिनियम, 1961',
  'taxSaver.act.income_tax_act_2025': 'आयकर अधिनियम, 2025',

  // Categories
  'taxSaver.category.investments_and_insurance': 'निवेश और बीमा',
  'taxSaver.category.home_loan_principal': 'होम-लोन मूलधन',
  'taxSaver.category.nps_additional': 'NPS (अतिरिक्त)',
  'taxSaver.category.health_insurance_self_family': 'स्वास्थ्य बीमा: आप और परिवार',
  'taxSaver.category.health_insurance_parents': 'स्वास्थ्य बीमा: माता-पिता',
  'taxSaver.category.preventive_health_checkup': 'निवारक स्वास्थ्य जाँच',
  'taxSaver.category.education_loan_interest': 'एजुकेशन-लोन ब्याज',
  'taxSaver.category.home_loan_interest_self_occupied': 'होम-लोन ब्याज (अपने रहने का घर)',
  'taxSaver.category.savings_interest': 'बचत ब्याज',
  'taxSaver.category.donations': 'दान',
  'taxSaver.category.rent_paid': 'चुकाया गया किराया',
  'taxSaver.within.investments_and_insurance': 'निवेश और बीमा की सीमा',
  'taxSaver.within.health_insurance': 'स्वास्थ्य बीमा की सीमाओं',

  // Year overview
  'taxSaver.year.picker': 'वित्त वर्ष',
  'taxSaver.year.current': 'यह साल',
  'taxSaver.year.locked': 'लॉक',
  'taxSaver.year.lockedBadge': 'लॉक है',
  'taxSaver.year.loading': 'वित्त वर्ष लोड हो रहा है…',
  'taxSaver.year.error': 'हम यह वित्त वर्ष लोड नहीं कर सके',
  'taxSaver.year.entryCount': {
    one: 'इस साल {max} में से {count} एंट्री',
    other: 'इस साल {max} में से {count} एंट्री',
  },
  'taxSaver.year.choicesTitle': 'इस साल के विकल्प',
  'taxSaver.categories.title': 'सेक्शन के अनुसार कटौतियाँ',
  'taxSaver.categories.description':
    'हर कुल आपकी एंट्री और लोन व निवेश से खींची गई पुष्टि की हुई राशियों का जोड़ है। बार सीमा पर रुक जाता है; उससे ज़्यादा राशि अलग दिखाई जाती है।',
  'taxSaver.categories.empty': 'अभी कुछ दर्ज नहीं',
  'taxSaver.categories.emptyBody':
    'हाथ से या किसी लेन-देन से एंट्री जोड़ें, या होम या एजुकेशन लोन जोड़ें ताकि उसकी राशियाँ खींची जा सकें।',
  'taxSaver.warning.table_pending_review': 'इन सीमाओं की समीक्षा बाकी है',
  'taxSaver.warning.table_pending_reviewBody':
    'Montra ने इस साल की सीमा तालिका अभी जाँची नहीं है। सीमाओं को अस्थायी मानें।',
  'taxSaver.warning.pending_sources': 'राशियाँ आपका इंतज़ार कर रही हैं',
  'taxSaver.warning.pending_sourcesBody':
    'लोन और निवेश से खींची गई हर राशि गिने जाने से पहले उसकी पुष्टि करें।',
  'taxSaver.warning.investments_not_connected': 'निवेश अभी खींचे नहीं जाते',
  'taxSaver.warning.investments_not_connectedBody':
    'PPF, ELSS और NPS योगदान अभी निवेश से नहीं खींचे जाते। उन्हें हाथ से दर्ज करें।',
  'taxSaver.warning.non_inr_sources_skipped': 'कुछ राशियाँ नहीं गिनी गईं',
  'taxSaver.warning.non_inr_sources_skippedBody':
    'दूसरी मुद्रा के लोन या निवेश नहीं गिने जाते: टैक्स सेवर केवल भारतीय रुपये दर्ज करता है।',

  // Category bars
  'taxSaver.bar.label': '{category} उसकी सीमा के मुकाबले',
  'taxSaver.bar.countedOf': '{limit} में से {counted} गिना गया',
  'taxSaver.bar.remaining': '{amount} की जगह बाकी',
  'taxSaver.bar.full': 'सीमा पूरी',
  'taxSaver.bar.excess': '{amount} सीमा से ज़्यादा, नहीं गिना गया',
  'taxSaver.bar.tracked': '{amount} दर्ज (कोई सीमा नहीं)',
  'taxSaver.bar.total': 'कुल {amount}',
  'taxSaver.bar.within': '{other} के अंदर गिना गया।',
  'taxSaver.bar.senior': 'वरिष्ठ नागरिक सीमा',
  'taxSaver.breakdown.entered': 'दर्ज',
  'taxSaver.breakdown.pulled': 'खींचा गया',
  'taxSaver.breakdown.included': 'अंदर गिना गया',
  'taxSaver.breakdown.donation50': '50 % पात्र',
  'taxSaver.breakdown.donation100': '100 % पात्र',
  'taxSaver.breakdown.checkupSelf': 'जाँच: आप और परिवार',
  'taxSaver.breakdown.checkupParents': 'जाँच: माता-पिता',
  'taxSaver.breakdown.entries': 'एंट्री',
  'taxSaver.explain.how': '{figure} कैसे निकाला गया?',
  'taxSaver.explain.formula': 'सूत्र',
  'taxSaver.explain.inputs': 'इनपुट',
  'taxSaver.explain.equals': 'बराबर',
  'taxSaver.explain.result': 'गिना गया',
  'taxSaver.explain.rounding': 'राउंडिंग',
  'taxSaver.explain.roundingNone': 'कोई नहीं (सटीक पैसे)',
  'taxSaver.explain.yes': 'हाँ',
  'taxSaver.explain.input.entered': 'आपकी एंट्री',
  'taxSaver.explain.input.pulled': 'पुष्टि की हुई खींची गई राशियाँ',
  'taxSaver.explain.input.included': 'अंदर गिनी गई राशियाँ',
  'taxSaver.explain.input.limit': 'सीमा',
  'taxSaver.explain.input.senior_variant': 'वरिष्ठ नागरिक सीमा',

  // Pulled sources
  'taxSaver.sources.title': 'लोन और निवेश से खींचा गया',
  'taxSaver.sources.description':
    'इस वित्त वर्ष में चुकाई गई राशियाँ। हर राशि आपकी पुष्टि के बाद ही गिनी जाती है, और साल लॉक करने तक लाइव रहती है।',
  'taxSaver.sources.snapshot':
    'यह साल लॉक करते समय लिया गया स्नैपशॉट। लाइव राशियाँ फिर से इस्तेमाल करने के लिए साल अनलॉक करें।',
  'taxSaver.sources.pendingTitle': 'गिने जाने से पहले पुष्टि करें',
  'taxSaver.sources.pending': {
    one: '{count} खींची गई राशि आपकी पुष्टि या अनदेखी का इंतज़ार कर रही है।',
    other: '{count} खींची गई राशियाँ आपकी पुष्टि या अनदेखी का इंतज़ार कर रही हैं।',
  },
  'taxSaver.sources.empty': 'इस साल के लिए अभी खींचने को कुछ नहीं।',
  'taxSaver.sources.emptyNoLoans':
    'खींचने को कुछ नहीं। होम और एजुकेशन लोन, और PPF, ELSS और NPS निवेश यहाँ दिखते हैं।',
  'taxSaver.sources.linesFor': '{name} से राशियाँ',
  'taxSaver.sources.line': '{part} → {category}',
  'taxSaver.sources.noLines': 'इस वित्त वर्ष में कुछ नहीं चुकाया गया।',
  'taxSaver.sources.notInr':
    'नहीं गिना गया: यह {currency} में है, और टैक्स सेवर केवल रुपये दर्ज करता है।',
  'taxSaver.sources.countIn': '{name} कहाँ गिना जाए',
  'taxSaver.sources.confirm': 'पुष्टि करें',
  'taxSaver.sources.confirmNamed': 'पुष्टि करें: {name}',
  'taxSaver.sources.ignore': 'अनदेखा करें',
  'taxSaver.sources.ignoreNamed': 'अनदेखा करें: {name}',
  'taxSaver.source.kind.loan': 'लोन',
  'taxSaver.source.kind.investment': 'निवेश',
  'taxSaver.source.detail.home': 'होम लोन',
  'taxSaver.source.detail.education': 'एजुकेशन लोन',
  'taxSaver.source.detail.ppf': 'PPF',
  'taxSaver.source.detail.elss': 'ELSS',
  'taxSaver.source.detail.nps': 'NPS',
  'taxSaver.source.hint.confirm_only_if_elssDetail': 'म्यूचुअल फ़ंड',
  'taxSaver.source.hint.confirm_only_if_elss':
    'म्यूचुअल फ़ंड: पुष्टि तभी करें जब यह ELSS (टैक्स बचाने वाला) फ़ंड हो; नहीं तो इसे अनदेखा करें।',
  'taxSaver.source.status.pending': 'आपका इंतज़ार',
  'taxSaver.source.status.confirmed': 'गिना गया',
  'taxSaver.source.status.ignored': 'अनदेखा',
  'taxSaver.source.status.notCounted': 'नहीं गिना गया',
  'taxSaver.source.part.interest_paid': 'चुकाया गया ब्याज',
  'taxSaver.source.part.principal_paid': 'चुकाया गया मूलधन',
  'taxSaver.source.part.contribution': 'योगदान',

  // Senior choices and lock
  'taxSaver.senior.legend': 'इस साल वरिष्ठ नागरिक',
  'taxSaver.senior.self': 'मैं वरिष्ठ नागरिक हूँ',
  'taxSaver.senior.selfHelp':
    'आपके और आपके परिवार के स्वास्थ्य बीमा और बचत ब्याज के लिए वरिष्ठ नागरिक सीमाएँ लागू करता है।',
  'taxSaver.senior.parents': 'माता-पिता में से कोई वरिष्ठ नागरिक है',
  'taxSaver.senior.parentsHelp':
    'माता-पिता के स्वास्थ्य बीमा के लिए वरिष्ठ नागरिक सीमा लागू करता है।',
  'taxSaver.senior.save': 'विकल्प सहेजें',
  'taxSaver.senior.saved': 'विकल्प सहेजे गए',
  'taxSaver.lock.heading': 'साल लॉक करें',
  'taxSaver.lock.help':
    'लॉक करने से खींची गई राशियों का स्नैपशॉट लिया जाता है और एंट्री में बदलाव रुक जाते हैं। आप फिर भी प्रमाण जोड़ सकते हैं।',
  'taxSaver.lock.lock': 'यह साल लॉक करें',
  'taxSaver.lock.locked': 'साल लॉक हुआ',
  'taxSaver.lock.lockedOn': 'स्नैपशॉट {date} को लिया गया',
  'taxSaver.lock.lockedHelp':
    'एंट्री जोड़ी, बदली या हटाई नहीं जा सकतीं। आप फिर भी प्रमाण जोड़ सकते हैं।',
  'taxSaver.lock.unlock': 'अनलॉक करें',
  'taxSaver.lock.unlocked': 'साल अनलॉक हुआ',
  'taxSaver.lock.confirmTitle': 'वित्त वर्ष {fy} अनलॉक करें?',
  'taxSaver.lock.confirmBody':
    'स्नैपशॉट हटा दिया जाएगा और खींची गई राशियाँ फिर से लोन और निवेश के साथ चलेंगी। एंट्री फिर से बदली जा सकेंगी।',
  'taxSaver.lock.confirm': 'अनलॉक करें और स्नैपशॉट हटाएँ',

  // Settings
  'taxSaver.settings.title': 'टैक्स सेवर सेटिंग',
  'taxSaver.settings.loading': 'आपकी सेटिंग लोड हो रही है…',
  'taxSaver.settings.error': 'हम आपकी सेटिंग लोड नहीं कर सके',
  'taxSaver.settings.reminders': 'प्रमाण जुटाने की याद दिलाएँ',
  'taxSaver.settings.remindersHelp':
    'दिसंबर में एक और जनवरी में एक सूचना। इसमें कभी राशियाँ नहीं होतीं।',
  'taxSaver.settings.pinned': 'पूरे साल डैशबोर्ड पर रखें',
  'taxSaver.settings.pinnedHelp': 'नहीं तो डैशबोर्ड इसे केवल जनवरी से मार्च तक दिखाता है।',
  'taxSaver.settings.save': 'सेटिंग सहेजें',
  'taxSaver.settings.saved': 'सेटिंग सहेजी गई',

  // Entries
  'taxSaver.entries.title': 'एंट्री',
  'taxSaver.entries.loading': 'एंट्री लोड हो रही हैं…',
  'taxSaver.entries.error': 'हम एंट्री लोड नहीं कर सके',
  'taxSaver.entries.empty': 'यहाँ कोई एंट्री नहीं',
  'taxSaver.entries.emptyBody': 'हाथ से या किसी लेन-देन से, उसके प्रमाण के साथ एक जोड़ें।',
  'taxSaver.entries.emptyLocked': 'यह साल लॉक है, इसलिए कोई एंट्री नहीं जोड़ी जा सकती।',
  'taxSaver.entries.showRemoved': 'हटाई गई एंट्री दिखाएँ',
  'taxSaver.entries.lockedTitle': 'यह साल लॉक है',
  'taxSaver.entries.lockedNote':
    'साल अनलॉक करने तक एंट्री जोड़ी, बदली या हटाई नहीं जा सकतीं। आप फिर भी प्रमाण जोड़ सकते हैं।',
  'taxSaver.entry.title': 'एंट्री',
  'taxSaver.entry.add': 'एंट्री जोड़ें',
  'taxSaver.entry.addSubmit': 'एंट्री जोड़ें',
  'taxSaver.entry.added': 'एंट्री जोड़ी गई',
  'taxSaver.entry.newTitle': 'टैक्स सेवर एंट्री जोड़ें',
  'taxSaver.entry.newDescription':
    'हाथ से, या अपने किसी लेन-देन से। कभी PAN, आधार या पूरा पॉलिसी या खाता नंबर न लिखें।',
  'taxSaver.entry.editTitle': 'एंट्री बदलें',
  'taxSaver.entry.edit': 'बदलें',
  'taxSaver.entry.editNamed': 'बदलें: {name}',
  'taxSaver.entry.save': 'बदलाव सहेजें',
  'taxSaver.entry.saved': 'एंट्री सहेजी गई',
  'taxSaver.entry.cannotEdit': 'यह एंट्री बदली नहीं जा सकती',
  'taxSaver.entry.remove': 'हटाएँ',
  'taxSaver.entry.removeNamed': 'हटाएँ: {name}',
  'taxSaver.entry.removeTitle': 'यह एंट्री हटाएँ?',
  'taxSaver.entry.removeBody':
    '“{name}” गिनी जानी बंद हो जाएगी। यह अपने प्रमाणों के साथ इतिहास में रहेगी, और फिर बदली नहीं जा सकेगी।',
  'taxSaver.entry.removed': 'एंट्री हटाई गई',
  'taxSaver.entry.removedBadge': 'हटाई गई',
  'taxSaver.entry.removedOn': '{date} को हटाई गई',
  'taxSaver.entry.fromTransaction': 'लेन-देन से',
  'taxSaver.entry.openTransaction': 'लेन-देन खोलें',
  'taxSaver.entry.refShort': 'रेफ़. के आख़िरी अक्षर {last4}',
  'taxSaver.entry.loading': 'एंट्री लोड हो रही है…',
  'taxSaver.entry.error': 'हम यह एंट्री लोड नहीं कर सके',
  'taxSaver.entry.detailsTitle': 'विवरण',
  'taxSaver.entry.amount': 'राशि',
  'taxSaver.entry.category': 'श्रेणी',
  'taxSaver.entry.date': 'तारीख',
  'taxSaver.entry.year': 'वित्त वर्ष',

  // Entry form
  'taxSaver.form.mode': 'कैसे जोड़ें',
  'taxSaver.form.manual': 'हाथ से',
  'taxSaver.form.fromTransaction': 'लेन-देन से',
  'taxSaver.form.category': 'श्रेणी',
  'taxSaver.form.categoryChoose': 'श्रेणी चुनें',
  'taxSaver.form.categoryRequired': 'श्रेणी चुनें।',
  'taxSaver.form.transaction': 'लेन-देन',
  'taxSaver.form.transactionNone': 'अभी कोई लेन-देन नहीं चुना।',
  'taxSaver.form.transactionRequired': 'लेन-देन चुनें।',
  'taxSaver.form.transactionLoading': 'लेन-देन लोड हो रहा है…',
  'taxSaver.form.transactionUnavailable': 'यह लेन-देन दिखाया नहीं जा सकता।',
  'taxSaver.form.chooseTransaction': 'लेन-देन चुनें',
  'taxSaver.form.changeTransaction': 'दूसरा लेन-देन चुनें',
  'taxSaver.form.transactionHelp':
    'इस वित्त वर्ष की तारीख वाला दर्ज रुपये का लेन-देन: बाहर गया पैसा (बचत ब्याज के लिए आया पैसा)। एक लेन-देन एक ही एंट्री का आधार बनता है।',
  'taxSaver.form.pickTitle': 'लेन-देन चुनें',
  'taxSaver.form.pickBody': 'वित्त वर्ष {fy} में आपके रुपये के लेन-देन।',
  'taxSaver.form.pickConfirm': 'यह लेन-देन इस्तेमाल करें',
  'taxSaver.form.description': 'विवरण',
  'taxSaver.form.descriptionHelp': 'यह क्या है, जैसे “स्वास्थ्य बीमा प्रीमियम”।',
  'taxSaver.form.descriptionFromTx': 'खाली छोड़ें तो लेन-देन का विवरण इस्तेमाल होगा।',
  'taxSaver.form.descriptionRequired': 'बताएँ कि यह क्या है।',
  'taxSaver.form.amount': 'राशि',
  'taxSaver.form.amountFromTx': 'लेन-देन की राशि अपने आप आती है; इससे ज़्यादा नहीं हो सकती।',
  'taxSaver.form.date': 'तारीख',
  'taxSaver.form.dateHelp': '{from} और {to} के बीच।',
  'taxSaver.form.dateInYear': 'इस वित्त वर्ष की कोई तारीख चुनें।',
  'taxSaver.form.dateFromTx': 'तारीख: लेन-देन की तारीख।',
  'taxSaver.form.checkupFor': 'किसके लिए था',
  'taxSaver.form.checkupRequired': 'बताएँ कि जाँच किसके लिए थी।',
  'taxSaver.form.eligibility': 'आपकी चुनी पात्रता',
  'taxSaver.form.eligibilityHelp': 'Montra आपका चुनाव दर्ज करता है; यह योग्य राशि नहीं निकालता।',
  'taxSaver.form.eligibilityRequired': '50 % या 100 % चुनें।',
  'taxSaver.form.reference': 'रेफ़रेंस (आख़िरी 4 अक्षर)',
  'taxSaver.form.referenceHelp':
    'पॉलिसी या रसीद नंबर के केवल आख़िरी 4 अक्षर या अंक। पूरा नंबर कभी नहीं।',
  'taxSaver.form.notes': 'नोट',
  'taxSaver.form.notesHelp': 'कभी PAN, आधार, कार्ड, खाता या पॉलिसी नंबर नहीं।',
  'taxSaver.form.proofs': 'प्रमाण',
  'taxSaver.form.proofAdd': 'प्रमाण जोड़ें',
  'taxSaver.form.proofRemove': '{name} न जोड़ें',
  'taxSaver.form.fixErrors': 'चिह्नित फ़ील्ड जाँचें।',
  'taxSaver.checkupFor.self_family': 'आप और परिवार',
  'taxSaver.checkupFor.parents': 'माता-पिता',
  'taxSaver.eligibility.50': '50 % पात्र',
  'taxSaver.eligibility.100': '100 % पात्र',

  // Proofs
  'taxSaver.proof.title': 'प्रमाण',
  'taxSaver.proof.description':
    'रसीदें, प्रमाणपत्र और अनुबंध, निजी रूप से रखे जाते हैं। ये आपकी स्टोरेज में गिने जाते हैं।',
  'taxSaver.proof.heading': { one: '{count} प्रमाण', other: '{count} प्रमाण' },
  'taxSaver.proof.none': 'अभी कोई प्रमाण नहीं जोड़ा गया।',
  'taxSaver.proof.attach': 'प्रमाण जोड़ें',
  'taxSaver.proof.attached': 'प्रमाण जोड़ा गया',
  'taxSaver.proof.detached': 'प्रमाण एंट्री से हटाया गया',
  'taxSaver.proof.detachNamed': '{name} को इस एंट्री से हटाएँ',
  'taxSaver.proof.openNamed': '{name} खोलें',
  'taxSaver.proof.unnamed': 'प्रमाण {number}',
  'taxSaver.proof.openFailed': 'हम यह प्रमाण नहीं खोल सके',
  'taxSaver.proof.uploading': 'अपलोड हो रहा है…',
  'taxSaver.proof.help':
    'एक फ़ोटो (JPEG, PNG, WebP या HEIC) या PDF, 15 MB तक। अपलोड से पहले फ़ोटो से जगह और दूसरी जानकारी हटा दी जाती है।',
  'taxSaver.proof.type': 'एक फ़ोटो (JPEG, PNG, WebP या HEIC) या PDF चुनें।',

  // Documents
  'taxSaver.documents.title': 'दस्तावेज़',
  'taxSaver.documents.description':
    'निजी PDF जो समय के साथ खत्म होते हैं। रहते-रहते डाउनलोड कर लें।',
  'taxSaver.documents.listTitle': 'आपके दस्तावेज़',
  'taxSaver.documents.loading': 'आपके दस्तावेज़ लोड हो रहे हैं…',
  'taxSaver.documents.error': 'हम आपके दस्तावेज़ लोड नहीं कर सके',
  'taxSaver.documents.none': 'इस साल के लिए अभी कोई दस्तावेज़ नहीं।',
  'taxSaver.documents.kind.rent_receipts': 'किराए की रसीदें',
  'taxSaver.documents.kind.proof_pack': 'प्रमाण पैक',
  'taxSaver.documents.item': '{kind}, {date} को बनाया गया',
  'taxSaver.documents.receipts': { one: '{count} रसीद', other: '{count} रसीदें' },
  'taxSaver.documents.expires': '{date} तक उपलब्ध',
  'taxSaver.documents.expired': 'समय खत्म। नया बनाएँ।',
  'taxSaver.documents.downloadPdf': 'PDF डाउनलोड करें',
  'taxSaver.documents.downloadPdfNamed': 'PDF डाउनलोड करें: {name}',
  'taxSaver.documents.downloadCsv': 'CSV डाउनलोड करें',
  'taxSaver.documents.downloadCsvNamed': 'CSV डाउनलोड करें: {name}',
  'taxSaver.documents.downloadFailed': 'हम यह फ़ाइल डाउनलोड नहीं कर सके',

  // Rent receipts
  'taxSaver.rent.title': 'किराए की रसीदें',
  'taxSaver.rent.link': 'किराए की रसीदें बनाएँ',
  'taxSaver.rent.linkHelp': 'हर महीने या तिमाही की एक रसीद वाला PDF।',
  'taxSaver.rent.formTitle': 'किराए की रसीदें बनाएँ',
  'taxSaver.rent.description':
    'किराया केवल दर्ज होता है: Montra रसीदें छापता है और कभी HRA छूट नहीं निकालता।',
  'taxSaver.rent.tenant': 'किरायेदार का नाम',
  'taxSaver.rent.tenantRequired': 'किरायेदार का नाम लिखें।',
  'taxSaver.rent.landlord': 'मकान-मालिक का नाम',
  'taxSaver.rent.landlordRequired': 'मकान-मालिक का नाम लिखें।',
  'taxSaver.rent.property': 'संपत्ति का पता',
  'taxSaver.rent.propertyHelp': 'जैसा आप रसीदों पर छपवाना चाहें।',
  'taxSaver.rent.propertyRequired': 'संपत्ति का पता लिखें।',
  'taxSaver.rent.monthlyRent': 'मासिक किराया',
  'taxSaver.rent.from': 'शुरुआती महीना',
  'taxSaver.rent.to': 'आख़िरी महीना',
  'taxSaver.rent.toAfterFrom': 'पहले महीने के बराबर या बाद का महीना चुनें।',
  'taxSaver.rent.frequency': 'हर एक के लिए एक रसीद',
  'taxSaver.rent.frequency.monthly': 'महीना',
  'taxSaver.rent.frequency.quarterly': 'तिमाही',
  'taxSaver.rent.panTitle': 'मकान-मालिक के PAN की लाइन खाली छोड़ी जाती है',
  'taxSaver.rent.panBody':
    'हर रसीद पर “मकान-मालिक PAN” की एक खाली लाइन छपती है, जिसे आप हाथ से भरें। Montra कभी PAN नहीं माँगता और न रखता है।',
  'taxSaver.rent.submit': 'रसीदें बनाएँ',
  'taxSaver.rent.made': {
    one: '{count} किराए की रसीद तैयार है',
    other: '{count} किराए की रसीदें तैयार हैं',
  },
  'taxSaver.rent.download': 'रसीदें डाउनलोड करें (PDF)',
  'taxSaver.rent.madeTitle': 'आपकी बनाई किराए की रसीदें',
  'taxSaver.rent.none': 'इस साल के लिए अभी कोई किराए की रसीद नहीं।',

  // Proof pack
  'taxSaver.pack.title': 'प्रमाण पैक',
  'taxSaver.pack.link': 'प्रमाण पैक एक्सपोर्ट करें',
  'taxSaver.pack.linkHelp': 'आपके नियोक्ता की निवेश घोषणा के लिए एक PDF और एक CSV।',
  'taxSaver.pack.formTitle': 'प्रमाण पैक एक्सपोर्ट करें',
  'taxSaver.pack.description':
    'साल की हर एंट्री और पुष्टि की हुई खींची गई राशि, सेक्शन के अनुसार, PDF और CSV में। कुल वही हैं जो आपने दर्ज किए, टैक्स की गणना नहीं।',
  'taxSaver.pack.includeProofs': 'प्रमाण फ़ाइलें शामिल करें',
  'taxSaver.pack.includeProofsHelp':
    'फ़ोटो पेज बन जाती हैं और PDF अंदर जुड़ जाते हैं। एक पैक में 40 MB तक के प्रमाण आ सकते हैं।',
  'taxSaver.pack.submit': 'प्रमाण पैक एक्सपोर्ट करें',
  'taxSaver.pack.made': 'आपका प्रमाण पैक तैयार है',

  // Errors
  'taxSaver.errors.notFound': 'यह नहीं मिला। हो सकता है इसे हटा दिया गया हो।',
  'taxSaver.errors.expired': 'इस दस्तावेज़ का समय खत्म हो गया है। इसे फिर से बनाएँ।',
  'taxSaver.errors.changedElsewhere':
    'यह कहीं और बदला गया, इसलिए हमने इसे फिर से लोड किया। जाँचें और फिर कोशिश करें।',
  'taxSaver.errors.tax_year_locked':
    'यह वित्त वर्ष लॉक है। इसकी एंट्री बदलने के लिए इसे अनलॉक करें।',
  'taxSaver.errors.tax_year_not_locked': 'यह वित्त वर्ष लॉक नहीं है।',
  'taxSaver.errors.unlock_not_confirmed':
    'साल अनलॉक करने से पहले पुष्टि करें कि स्नैपशॉट हट जाएगा।',
  'taxSaver.errors.tax_year_not_supported':
    'Montra के पास इस वित्त वर्ष के लिए अभी कोई सीमा तालिका नहीं है।',
  'taxSaver.errors.date_outside_year': 'इस वित्त वर्ष की कोई तारीख चुनें।',
  'taxSaver.errors.date_outside_yearRange': '{from} और {to} के बीच की तारीख चुनें।',
  'taxSaver.errors.entry_removed':
    'यह एंट्री हटा दी गई थी। यह इतिहास में रहती है और बदल नहीं सकती।',
  'taxSaver.errors.transaction_not_usable':
    'यह लेन-देन एंट्री का आधार नहीं बन सकता: इस वित्त वर्ष का दर्ज रुपये का लेन-देन चुनें।',
  'taxSaver.errors.transaction_already_used':
    'यह लेन-देन पहले से टैक्स सेवर की किसी और एंट्री का आधार है।',
  'taxSaver.errors.currency_not_inr': 'टैक्स सेवर केवल भारतीय रुपये दर्ज करता है।',
  'taxSaver.errors.amount_exceeds_transaction': 'राशि लेन-देन की राशि से ज़्यादा नहीं हो सकती।',
  'taxSaver.errors.proof_not_ready': 'यह फ़ाइल अभी तैयार नहीं है। अपलोड पूरा होने दें, फिर जोड़ें।',
  'taxSaver.errors.proof_already_attached': 'यह फ़ाइल पहले से इस एंट्री से जुड़ी है।',
  'taxSaver.errors.record_limit_reached': {
    one: 'आप हर वित्त वर्ष में {count} एंट्री तक रख सकते हैं। जिनकी ज़रूरत नहीं, उन्हें हटाएँ।',
    other: 'आप हर वित्त वर्ष में {count} एंट्री तक रख सकते हैं। जिनकी ज़रूरत नहीं, उन्हें हटाएँ।',
  },
  'taxSaver.errors.record_limit_reached_proofs': {
    one: 'एक एंट्री में {count} प्रमाण तक हो सकता है।',
    other: 'एक एंट्री में {count} प्रमाण तक हो सकते हैं।',
  },
  'taxSaver.errors.limitGeneric': 'आप उचित-उपयोग की सीमा तक पहुँच गए हैं।',
  'taxSaver.errors.tax_year_empty':
    'प्रमाण पैक एक्सपोर्ट करने से पहले कोई एंट्री जोड़ें या खींची गई राशि की पुष्टि करें।',
  'taxSaver.errors.tax_pack_no_proofs':
    'अभी किसी एंट्री में प्रमाण नहीं है। प्रमाण जोड़ें, या उनके बिना एक्सपोर्ट करें।',
  'taxSaver.errors.tax_pack_too_large':
    'प्रमाण एक पैक (40 MB) के लिए बहुत बड़े हैं। इसे प्रमाण के बिना एक्सपोर्ट करें।',
  'taxSaver.errors.tax_amount_too_large': 'ये राशियाँ जोड़ने के लिए बहुत बड़ी हैं।',
  'taxSaver.errors.masked_only': 'रेफ़रेंस के केवल आख़िरी 4 अक्षर या अंक रखें, पूरा नंबर कभी नहीं।',
  'taxSaver.errors.contains_secret':
    'PAN, आधार, कार्ड, खाता या पॉलिसी नंबर हटाएँ। Montra इन्हें कभी नहीं रखता।',
  'taxSaver.errors.location':
    'यह फ़ोटो दर्ज करती है कि इसे कहाँ लिया गया। इसका स्क्रीनशॉट लें या इसे PDF के रूप में सहेजें, फिर कोशिश करें।',
} as const satisfies NamespaceTranslation<typeof en>;

export default messages;
