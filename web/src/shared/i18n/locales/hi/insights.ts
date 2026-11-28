import type { NamespaceTranslation } from '../../types';
import type en from '../en/insights';

/** Hindi `insights` messages; missing keys fall back to English. */
const messages = {
  // Rule-based insights (round 5)
  'insights.description':
    'असामान्य गतिविधि और बचत के सुझाव, जो तय नियमों से आपके अपने इतिहास की तुलना करके मिलते हैं। जब तक आप ख़ुद न बदलें, आपके रिकॉर्ड में कुछ नहीं बदलता।',
  'insights.howItWorks.title': 'सुझाव कैसे काम करते हैं',
  'insights.howItWorks.body':
    'Montra दिन में एक बार तय नियमों से आपके अपने इतिहास की जाँच करता है, जैसे “किसी श्रेणी में आपकी सामान्य राशि से कम से कम 3 गुना खर्च”। हर सुझाव में वे आँकड़े और नियम दिखते हैं जिनका इस्तेमाल हुआ। नियम तब तक इंतज़ार करते हैं जब तक तुलना के लिए काफ़ी इतिहास न हो, इसलिए सुझाव आने में समय लग सकता है। आपके लिए कुछ भी अपने आप नहीं किया जाता, और “असामान्य” का मतलब गलत नहीं है।',
  'insights.filter.show': 'दिखाएँ',
  'insights.filter.active': 'सक्रिय',
  'insights.filter.all': 'सभी, हटाए और म्यूट किए गए भी',
  'insights.filter.kind': 'प्रकार',
  'insights.filter.allKinds': 'सभी प्रकार',
  'insights.list.active': 'सक्रिय सुझाव',
  'insights.list.all': 'सभी सुझाव',
  'insights.count': { one: '{count} सुझाव', other: '{count} सुझाव' },
  'insights.countMore': { one: 'अब तक {count} सुझाव', other: 'अब तक {count} सुझाव' },
  'insights.moreFailed': 'हम और सुझाव लोड नहीं कर सके। फिर कोशिश करें।',
  'insights.loading': 'सुझाव लोड हो रहे हैं…',
  'insights.error': 'हम आपके सुझाव लोड नहीं कर सके',
  'insights.empty.title': 'अभी कोई सुझाव नहीं',
  'insights.empty.filtered': 'इस प्रकार का कोई सुझाव नहीं',
  'insights.empty.body':
    'Montra दिन में एक बार आपका इतिहास जाँचता है। सुझाव तब दिखता है जब कुछ अलग नज़र आए या बचत का कोई तरीका हो, और सिर्फ़ तब जब तुलना के लिए काफ़ी इतिहास हो।',
  'insights.linked.title': 'आपने जो सुझाव खोला',
  'insights.linked.loading': 'आपका खोला गया सुझाव लोड हो रहा है…',
  'insights.linked.missing':
    'यह सुझाव अब उपलब्ध नहीं है। आपके रिकॉर्ड बदलने के बाद Montra ने शायद इसे हटा दिया है।',
  'insights.linked.error': 'आपका खोला गया सुझाव लोड नहीं हो सका',
  'insights.noticed': '{date} को देखा गया',
  'insights.kind.anomaly': 'असामान्य गतिविधि',
  'insights.kind.savings': 'बचत का सुझाव',
  'insights.kind.summary': 'सारांश',
  'insights.kind.forecast': 'अनुमान',
  'insights.kind.budget': 'बजट',
  'insights.kind.subscription': 'सब्सक्रिप्शन',
  'insights.kind.recurring': 'आवर्ती भुगतान',
  'insights.severity.info': 'आपकी जानकारी के लिए',
  'insights.severity.notice': 'एक नज़र डालें',
  'insights.severity.warning': 'ध्यान देने लायक',
  'insights.status.active': 'सक्रिय',
  'insights.status.dismissed': 'हटाया गया',
  'insights.status.snoozed': 'टाला गया',
  'insights.status.snoozedUntil': '{date} तक टाला गया',
  'insights.status.expected': 'अपेक्षित माना गया',
  'insights.status.resolved': 'सुलझ गया',
  'insights.status.muted': 'म्यूट किया गया',
  'insights.subtype.unusual_amount': 'असामान्य रूप से बड़े खर्च',
  'insights.subtype.category_spike': 'किसी श्रेणी में सामान्य महीने से ज़्यादा खर्च',
  'insights.subtype.new_merchant_large': 'किसी नए व्यापारी पर बड़ी पहली ख़रीद',
  'insights.subtype.possible_duplicate': 'संभावित दोहरे लेन-देन',
  'insights.subtype.subscription_price_increase': 'सब्सक्रिप्शन की कीमत में बढ़ोतरी',
  'insights.subtype.missing_recurring_payment': 'दर्ज न हुए आवर्ती भुगतान',
  'insights.subtype.cash_flow_change': 'मासिक नकदी प्रवाह में बदलाव',
  'insights.subtype.subscription_costs': 'सब्सक्रिप्शन की लागत का सारांश',
  'insights.subtype.unusual_frequency': 'किसी व्यापारी पर सामान्य से ज़्यादा ख़रीद',
  'insights.subtype.recurring_amount_change': 'आवर्ती भुगतान की राशि में बदलाव',
  'insights.subtype.repeated_budget_overspend': 'बार-बार पार हुए बजट',
  'insights.message.unusual_amount.title': '{category_name} में असामान्य रूप से बड़ा खर्च',
  'insights.message.unusual_amount.body':
    '{local_date} को {label} के लिए {amount}, {category_name} में आपके सामान्य लेन-देन का लगभग {ratio} गुना है (पिछले {window_months} महीनों के {history_count} लेन-देन की माध्यिका {baseline_median})। अगर यह अपेक्षित है, तो इसे वैसा चिह्नित करें।',
  'insights.message.category_spike.title':
    '{category_name} में खर्च आपके सामान्य महीने से ज़्यादा है',
  'insights.message.category_spike.body':
    'इस महीने अब तक आपने {category_name} पर {so_far} खर्च किए हैं, जो आपके सामान्य {monthly_average} प्रति माह से ज़्यादा है (पिछले {months_compared} महीनों का औसत)।',
  'insights.message.new_merchant_large.title': '{merchant_name} पर पहली ख़रीद',
  'insights.message.new_merchant_large.body':
    '{local_date} को {merchant_name} पर {amount} वहाँ आपका पहला लेन-देन है और आपके आम खर्च (माध्यिका {typical_expense}) से बड़ा है। अगर आप इसे पहचानते हैं, तो इसे अपेक्षित चिह्नित करें।',
  'insights.message.possible_duplicate.title': 'संभावित दोहराव: {label}',
  'insights.message.possible_duplicate.body':
    'एक ही खाते में {first_date} और {second_date} को {label} के लिए {amount} के दो लेन-देन एक जैसे लगते हैं। अगर एक दो बार दर्ज हो गया है, तो उसे रद्द करें; Montra इसे आपके लिए कभी नहीं हटाता।',
  'insights.message.subscription_price_increase.title': '{name} अब महँगा है',
  'insights.message.subscription_price_increase.body':
    '{local_date} को {name} हर बिलिंग चक्र ({billing_frequency}) में {old} से बढ़कर {new} हो गया, यानी {percent}% ज़्यादा।',
  'insights.message.missing_recurring_payment.title': '{name} दर्ज नहीं हुआ',
  'insights.message.missing_recurring_payment.body':
    '{name} ({amount}) {due} को देय था, लेकिन अभी तक कोई भुगतान जुड़ा नहीं है। इसे दर्ज करें या जोड़ें, या इस बार को छोड़ दें।',
  'insights.message.missing_recurring_payment.bodyNoAmount':
    '{name} {due} को देय था, लेकिन अभी तक कोई भुगतान जुड़ा नहीं है। इसे दर्ज करें या जोड़ें, या इस बार को छोड़ दें।',
  'insights.message.cash_flow_change.title': 'पिछले महीने का नकदी प्रवाह बदला',
  'insights.message.cash_flow_change_spending.body':
    '{month} में खर्च {spending} रहा, जबकि आपका सामान्य खर्च {usual_spending} है (उससे पहले के {months_compared} महीनों का औसत)।',
  'insights.message.cash_flow_change_income.body':
    '{month} में आय {income} रही, जबकि आपकी सामान्य आय {usual_income} है (उससे पहले के {months_compared} महीनों का औसत)।',
  'insights.message.cash_flow_change_both.body':
    '{month} में खर्च {spending} रहा जबकि सामान्य खर्च {usual_spending} है, और आय {income} रही जबकि सामान्य आय {usual_income} है (उससे पहले के {months_compared} महीनों का औसत)।',
  'insights.message.subscription_costs.title': {
    one: '{count} सब्सक्रिप्शन पर हर महीने लगभग {monthly} खर्च होते हैं',
    other: '{count} सब्सक्रिप्शन पर हर महीने लगभग {monthly} खर्च होते हैं',
  },
  'insights.message.subscription_costs.body':
    'यानी साल में लगभग {yearly}। जो सब्सक्रिप्शन आप अब इस्तेमाल नहीं करते, उसे रद्द करने से सिर्फ़ उसके आगे के नवीनीकरण रुकते हैं; Montra आपके लिए कुछ भी रद्द नहीं करता।',
  'insights.message.unusual_frequency.title': '{merchant_name} पर सामान्य से ज़्यादा ख़रीद',
  'insights.message.unusual_frequency.body':
    'पिछले {window_days} दिनों में आपने {merchant_name} पर {recent_count} ख़रीद कीं, जबकि उससे पहले के {baseline_weeks} हफ़्तों में हर हफ़्ते लगभग {baseline_weekly_average}। यह आपके लिए असामान्य है, ज़रूरी नहीं कि गलत हो; अगर यह अपेक्षित है, तो इसे वैसा चिह्नित करें।',
  'insights.message.recurring_amount_change_higher.title': '{name} सामान्य से ज़्यादा था',
  'insights.message.recurring_amount_change_lower.title': '{name} सामान्य से कम था',
  'insights.message.recurring_amount_change.body':
    '{name} का ताज़ा भुगतान ({local_date} को {amount}) सामान्य {usual_amount} (पिछले {history_count} भुगतानों की माध्यिका) से अलग है, यानी {change_percent}% का बदलाव। अगर राशि हमेशा के लिए बदल गई है, तो आवर्ती नियम अपडेट करें ताकि आपकी योजनाएँ सही रहें।',
  'insights.message.repeated_budget_overspend.title':
    '{budget_name} बजट पिछली {periods} अवधियों में से {over_count} में पार हुआ',
  'insights.message.repeated_budget_overspend.body':
    'पिछली {periods} अवधियों में आपने {limit} की सीमा के मुकाबले औसतन {average_spent} खर्च किए, और जब सीमा पार हुई तो औसतन {average_overspend} ज़्यादा। दो विकल्प: सीमा को लगभग {average_spent} कर दें ताकि बजट आपके असली खर्च से मेल खाए (कम चेतावनियाँ, पर कटौती का कोई दबाव नहीं), या सीमा वही रखें और देखें कि खर्च किस वजह से बढ़ता है (बदलाव करने होंगे, और नतीजों की गारंटी नहीं)। सिर्फ़ पिछली अवधियों के आधार पर।',
  'insights.rule.amount_3x_median_above_p95':
    'राशि सामान्य (माध्यिका) से कम से कम 3 गुना और 95वें पर्सेंटाइल से ऊपर',
  'insights.rule.month_to_date_above_3_month_average':
    'इस महीने अब तक का खर्च पिछले 3 महीनों के औसत से ज़्यादा',
  'insights.rule.first_at_merchant_2x_median_expense':
    'व्यापारी पर पहला लेन-देन और आपके माध्यिका खर्च का कम से कम 2 गुना',
  'insights.rule.same_account_amount_within_2_days':
    'एक ही खाते में 2 दिनों के भीतर वही राशि, वही व्यापारी या विवरण',
  'insights.rule.recorded_price_change': 'दर्ज की गई कीमत में बदलाव',
  'insights.rule.overdue_recurring_occurrence': 'देय तारीख बीत चुका आवर्ती भुगतान',
  'insights.rule.spending_up_25_or_income_down_20_vs_3_months':
    'पिछले 3 महीनों के औसत के मुकाबले खर्च 25% ज़्यादा या आय 20% कम',
  'insights.rule.active_subscriptions_normalized_monthly':
    'सक्रिय सब्सक्रिप्शन, हर कीमत महीने के हिसाब से',
  'insights.rule.4_in_7_days_and_3x_weekly_average':
    '7 दिनों में कम से कम 4 ख़रीद और पिछले 12 हफ़्तों के साप्ताहिक औसत का कम से कम 3 गुना',
  'insights.rule.latest_differs_10_from_median_of_6':
    'ताज़ा भुगतान पिछले 6 तक भुगतानों की माध्यिका से कम से कम 10% अलग',
  'insights.rule.over_limit_2_of_last_3_periods':
    'पिछली 3 पूरी हुई अवधियों में से कम से कम 2 में सीमा से ज़्यादा खर्च',
  'insights.facts.toggle': 'इसके पीछे के आँकड़े',
  'insights.facts.confidence': 'नियम कितना निश्चित है',
  'insights.facts.source': 'किसने पाया',
  'insights.facts.source.rules': 'Montra के तय नियम, सिर्फ़ आपके अपने इतिहास से',
  'insights.facts.source.other': 'एक AI मॉडल, Montra के तय नियमों में से नहीं',
  'insights.fact.usualAmount': 'सामान्य राशि',
  'insights.fact.baselineMedian': 'सामान्य राशि (माध्यिका)',
  'insights.fact.baselineP95': 'सामान्य दायरे की ऊपरी सीमा (95वाँ पर्सेंटाइल)',
  'insights.fact.typicalExpense': 'आपका आम खर्च (माध्यिका)',
  'insights.fact.soFar': 'इस महीने अब तक खर्च',
  'insights.fact.monthlyAverage': 'सामान्य महीना (औसत)',
  'insights.fact.oldPrice': 'पिछली कीमत',
  'insights.fact.newPrice': 'नई कीमत',
  'insights.fact.spending': 'खर्च',
  'insights.fact.usualSpending': 'सामान्य खर्च',
  'insights.fact.income': 'आय',
  'insights.fact.usualIncome': 'सामान्य आय',
  'insights.fact.monthly': 'हर महीने',
  'insights.fact.yearly': 'हर साल',
  'insights.fact.averageSpent': 'औसत खर्च',
  'insights.fact.averageOverspend': 'सीमा से औसतन ज़्यादा राशि',
  'insights.fact.changePercent': 'बदलाव',
  'insights.fact.recentCount': 'हाल की ख़रीद',
  'insights.fact.baselineCount': 'पिछली अवधि में ख़रीद',
  'insights.fact.weeklyAverage': 'हर हफ़्ते सामान्य ख़रीद',
  'insights.fact.historyCount': 'तुलना किए गए लेन-देन',
  'insights.fact.overCount': 'सीमा से ऊपर गई अवधियाँ',
  'insights.fact.count': 'गिनती',
  'insights.fact.subscriptionCount': 'गिने गए सब्सक्रिप्शन',
  'insights.fact.windowDays': 'जाँची गई अवधि',
  'insights.fact.baselineDays': 'तुलना की गई पिछली अवधि',
  'insights.fact.monthsCompared': 'तुलना किए गए महीने',
  'insights.fact.due': 'देय तारीख',
  'insights.fact.assumptions': 'मान्यताएँ',
  'insights.fact.rule': 'इस्तेमाल हुआ नियम',
  'insights.fact.daysValue': { one: '{count} दिन', other: '{count} दिन' },
  'insights.fact.monthsValue': { one: '{count} महीना', other: '{count} महीने' },
  'insights.fact.percentValue': '{value}%',
  'insights.fact.perWeekValue': 'हर हफ़्ते लगभग {value}',
  'insights.periods.caption': 'हाल की बजट अवधियाँ',
  'insights.related.transaction': 'लेन-देन खोलें',
  'insights.related.firstTransaction': 'पहला लेन-देन खोलें',
  'insights.related.secondTransaction': 'दूसरा लेन-देन खोलें',
  'insights.related.merchant': 'व्यापारी खोलें',
  'insights.related.merchantTransactions': 'ये ख़रीद देखें',
  'insights.related.categoryTransactions': 'इस श्रेणी के लेन-देन देखें',
  'insights.related.recurring': 'आवर्ती भुगतान खोलें',
  'insights.related.budget': 'बजट खोलें',
  'insights.related.subscription': 'सब्सक्रिप्शन खोलें',
  'insights.related.subscriptions': 'अपने सब्सक्रिप्शन देखें',
  'insights.related.analytics': 'विश्लेषण खोलें',
  'insights.action.dismiss': 'हटाएँ',
  'insights.action.snooze': 'बाद में दिखाएँ',
  'insights.action.snoozeMenu': 'कितने समय के लिए टालें',
  'insights.action.snoozeDays': { one: '{count} दिन', other: '{count} दिन' },
  'insights.action.more': 'और कार्रवाइयाँ',
  'insights.action.expected': 'अपेक्षित के रूप में चिह्नित करें',
  'insights.action.resolved': 'सुलझा हुआ चिह्नित करें',
  'insights.action.mute': 'ऐसे सुझाव दिखाना बंद करें…',
  'insights.action.reopen': 'फिर से दिखाएँ',
  'insights.action.unmute': 'म्यूट हटाएँ',
  'insights.action.working': 'अपडेट हो रहा है…',
  'insights.action.done.dismiss': 'सुझाव हटा दिया गया',
  'insights.action.done.snooze': '{date} तक टाल दिया गया',
  'insights.action.done.snoozeNoDate': 'सुझाव टाल दिया गया',
  'insights.action.done.expected': 'अपेक्षित के रूप में चिह्नित किया गया',
  'insights.action.done.resolved': 'सुलझा हुआ चिह्नित किया गया',
  'insights.action.done.mute': 'म्यूट किया गया। आपको ऐसे सुझाव नहीं दिखेंगे।',
  'insights.action.done.reopen': 'सुझाव फिर से आपकी सूची में है',
  'insights.action.done.unmute': {
    one: 'म्यूट हटा दिया गया। {count} सुझाव फिर से आपकी सूची में है।',
    other: 'म्यूट हटा दिया गया। {count} सुझाव फिर से आपकी सूची में हैं।',
  },
  'insights.action.done.unmuteNone': 'म्यूट हटा दिया गया। ऐसे सुझाव फिर से दिखेंगे।',
  'insights.action.failed': 'सुझाव अपडेट नहीं हो सका',
  'insights.action.gone': 'यह सुझाव अब उपलब्ध नहीं है',
  'insights.unmute.failed': 'म्यूट नहीं हटाया जा सका',
  'insights.mute.title': 'ऐसे सुझाव दिखाना बंद करें?',
  'insights.mute.body.category': 'Montra इस श्रेणी के लिए “{type}” वाले सुझाव फिर नहीं दिखाएगा।',
  'insights.mute.body.account': 'Montra इस खाते के लिए “{type}” वाले सुझाव फिर नहीं दिखाएगा।',
  'insights.mute.body.subscription':
    'Montra इस सब्सक्रिप्शन के लिए “{type}” वाले सुझाव फिर नहीं दिखाएगा।',
  'insights.mute.body.recurring':
    'Montra इस आवर्ती भुगतान के लिए “{type}” वाले सुझाव फिर नहीं दिखाएगा।',
  'insights.mute.body.merchant': 'Montra इस व्यापारी के लिए “{type}” वाले सुझाव फिर नहीं दिखाएगा।',
  'insights.mute.body.budget': 'Montra इस बजट के लिए “{type}” वाले सुझाव फिर नहीं दिखाएगा।',
  'insights.mute.body.item': 'Montra इस चीज़ के लिए “{type}” वाले सुझाव फिर नहीं दिखाएगा।',
  'insights.mute.body.everywhere': 'Montra “{type}” वाले सुझाव फिर नहीं दिखाएगा।',
  'insights.mute.note':
    'आपके रिकॉर्ड नहीं बदलेंगे। आप कभी भी “म्यूट किए गए सुझावों के प्रकार” में जाकर म्यूट हटा सकते हैं।',
  'insights.mute.confirm': 'दिखाना बंद करें',
  'insights.muted.title': 'म्यूट किए गए सुझावों के प्रकार',
  'insights.muted.description':
    'आपने इन्हें न देखने का चुनाव किया है। ऐसे सुझाव फिर देखने के लिए म्यूट हटाएँ।',
  'insights.muted.empty': 'आपने किसी प्रकार के सुझाव म्यूट नहीं किए हैं।',
  'insights.muted.loading': 'म्यूट किए गए प्रकार लोड हो रहे हैं…',
  'insights.muted.error': 'हम म्यूट किए गए प्रकार लोड नहीं कर सके',
  'insights.muted.since': '{date} को म्यूट किया गया',
  'insights.muted.scope.everywhere': 'हर जगह',
  'insights.muted.scope.category': 'एक श्रेणी के लिए',
  'insights.muted.scope.account': 'एक खाते के लिए',
  'insights.muted.scope.subscription': 'एक सब्सक्रिप्शन के लिए',
  'insights.muted.scope.recurring': 'एक आवर्ती भुगतान के लिए',
  'insights.muted.scope.merchant': 'एक व्यापारी के लिए',
  'insights.muted.scope.budget': 'एक बजट के लिए',
  'insights.muted.scope.item': 'एक चीज़ के लिए',
  'insights.feedback.question': 'क्या यह उपयोगी था?',
  'insights.feedback.helpful': 'हाँ',
  'insights.feedback.notHelpful': 'नहीं',
  'insights.feedback.report': 'कुछ गलत है',
  'insights.feedback.thanks':
    'बताने के लिए धन्यवाद। फ़ीडबैक सिर्फ़ इन नियमों को बेहतर बनाने में मदद करता है और कभी साझा नहीं होता।',
  'insights.feedback.given.helpful': 'आपने कहा कि यह उपयोगी था।',
  'insights.feedback.given.not_helpful': 'आपने कहा कि यह उपयोगी नहीं था।',
  'insights.feedback.given.incorrect': 'आपने बताया कि इसमें कुछ गलत था।',
  'insights.feedback.given.expected': 'आपने इसे अपेक्षित चिह्नित किया।',
  'insights.feedback.change': 'अपना जवाब बदलें',
  'insights.feedback.failed': 'आपका फ़ीडबैक नहीं भेजा जा सका',
  'insights.feedback.dialog.title': 'इस सुझाव में क्या गलत है?',
  'insights.feedback.dialog.description':
    'आपका नोट सिर्फ़ इन नियमों को बेहतर बनाने में मदद करता है और कभी साझा नहीं होता। कृपया कार्ड नंबर, PIN या पासवर्ड न लिखें।',
  'insights.feedback.dialog.note': 'हमें क्या पता होना चाहिए?',
  'insights.feedback.dialog.noteHelp': 'ज़्यादा से ज़्यादा {count} अक्षर।',
  'insights.feedback.dialog.submit': 'फ़ीडबैक भेजें',
  // Savings calculations and seasonality (round 9)
  'insights.subtype.overlapping_subscriptions': 'एक जैसे काम वाले सब्सक्रिप्शन',
  'insights.subtype.category_above_median':
    'किसी श्रेणी में सामान्य महीने से ज़्यादा खर्च (माध्यिका)',
  'insights.subtype.recurring_bill_increase': 'बढ़े हुए आवर्ती बिल',
  'insights.subtype.fees_paid': 'चुकाए गए शुल्क',
  'insights.subtype.price_above_usual': 'सामान्य से ज़्यादा दिया (प्राइस बुक)',
  'insights.message.overlapping_subscriptions.title':
    '{category_name} के {count} सब्सक्रिप्शन शायद एक ही काम करते हैं',
  'insights.message.overlapping_subscriptions.body':
    '{category_name} में आपके {count} सब्सक्रिप्शन हर बार नवीनीकृत होते हैं, जिन पर मिलाकर हर महीने {monthly_total} खर्च होते हैं। अगर वे एक ही काम करते हैं, तो सबसे सस्ते ({cheapest_name}) को रद्द करने से भी हर महीने लगभग {monthly} बचेंगे, यानी 12 महीनों में {twelve_months}। वे सच में एक जैसे हैं या नहीं, यह सिर्फ़ आप जानते हैं; Montra आपके लिए कुछ भी रद्द नहीं करता।',
  'insights.message.category_above_median.title':
    '{category_name} में खर्च आपके सामान्य महीने से ज़्यादा हुआ',
  'insights.message.category_above_median.body':
    '{month} में आपने {category_name} पर {month_total} खर्च किए, जो आपके सामान्य {usual_month} (उससे पहले के {months_compared} महीनों की माध्यिका) से {percent}% ज़्यादा है। सामान्य राशि खर्च करने पर हर महीने लगभग {monthly} कम लगेंगे, यानी 12 महीनों में {twelve_months}। सिर्फ़ पिछले महीनों के आधार पर; एक बार के खर्च इसकी वजह हो सकते हैं।',
  'insights.message.recurring_bill_increase.title': '{name} बढ़ गया',
  'insights.message.recurring_bill_increase.body':
    '{local_date} को {name} {amount} था, जो {previous_date} के {previous_amount} से ज़्यादा है ({percent}% ज़्यादा)। अगर आपको फिर से पहले वाली राशि मिल सके, जैसे प्लान या कंपनी बदलकर, तो यह हर महीने लगभग {monthly} है, यानी 12 महीनों में {twelve_months}।',
  'insights.message.fees_paid.title':
    'आपने {months_compared} महीनों में {category_name} में {total} चुकाए',
  'insights.message.fees_paid.body': {
    one: 'पिछले {months_compared} पूरे महीनों में {category_name} में {count} भुगतान मिलाकर {total} हुआ, यानी हर महीने लगभग {monthly}। अगर इनमें से कुछ टाले जा सकें (जैसे देर से भुगतान या ATM शुल्क), तो आप 12 महीनों में {twelve_months} तक बचा सकते हैं; कुछ शुल्क टाले नहीं जा सकते।',
    other:
      'पिछले {months_compared} पूरे महीनों में {category_name} में {count} भुगतान मिलाकर {total} हुए, यानी हर महीने लगभग {monthly}। अगर इनमें से कुछ टाले जा सकें (जैसे देर से भुगतान या ATM शुल्क), तो आप 12 महीनों में {twelve_months} तक बचा सकते हैं; कुछ शुल्क टाले नहीं जा सकते।',
  },
  'insights.message.price_above_usual.title': 'आपने {product_name} के लिए सामान्य से ज़्यादा दिया',
  'insights.message.price_above_usual.body':
    'आप {product_name} के लिए आम तौर पर {usual}/{unit} देते हैं। {local_date} को {store} पर आपने {per_unit}/{unit} दिए ({percent}% ज़्यादा)। सामान्य क़ीमत = इससे पहले की आपकी आख़िरी {basis_count} ख़रीदी क़ीमतों की मध्यिका प्रति-इकाई क़ीमत, किसी भी दुकान पर; इससे {threshold_pct}% या ज़्यादा ऊपर होने पर संकेत दिखता है।',
  'insights.message.price_above_usual.bodyNoStore':
    'आप {product_name} के लिए आम तौर पर {usual}/{unit} देते हैं। {local_date} को आपने {per_unit}/{unit} दिए ({percent}% ज़्यादा)। सामान्य क़ीमत = इससे पहले की आपकी आख़िरी {basis_count} ख़रीदी क़ीमतों की मध्यिका प्रति-इकाई क़ीमत, किसी भी दुकान पर; इससे {threshold_pct}% या ज़्यादा ऊपर होने पर संकेत दिखता है।',
  'insights.priceUnit.kg': 'kg',
  'insights.priceUnit.g': 'g',
  'insights.priceUnit.L': 'L',
  'insights.priceUnit.ml': 'ml',
  'insights.priceUnit.piece': 'नग',
  'insights.priceUnit.pack': 'पैक',
  'insights.priceUnit.km': 'km',
  'insights.priceUnit.hour': 'घंटा',
  'insights.priceUnit.visit': 'विज़िट',
  'insights.priceUnit.month': 'महीना',
  'insights.rule.2_renewing_subscriptions_same_category':
    'एक ही श्रेणी और मुद्रा में कम से कम 2 नवीनीकृत होने वाले सब्सक्रिप्शन',
  'insights.rule.last_month_30_above_3_month_median':
    'पिछला महीना उससे पहले के 3 महीनों की माध्यिका से कम से कम 30% ज़्यादा',
  'insights.rule.latest_payment_5_above_previous':
    'ताज़ा भुगतान पिछले भुगतान से कम से कम 5% ज़्यादा',
  'insights.rule.fees_category_last_3_months':
    'पिछले 3 पूरे महीनों में शुल्क वाली श्रेणी में दर्ज शुल्क',
  'insights.rule.per_unit_above_median_of_last_5_by_threshold':
    'प्रति-इकाई क़ीमत आपकी आख़िरी 5 ख़रीदी क़ीमतों की मध्यिका से आपकी तय सीमा जितनी या ज़्यादा ऊपर (3 चाहिए)',
  'insights.fact.transactionCount': 'गिने गए लेन-देन',
  'insights.fact.monthTotal': 'महीने में खर्च',
  'insights.fact.usualMonth': 'सामान्य महीना (माध्यिका)',
  'insights.fact.monthlyTotal': 'मिलाकर हर महीने',
  'insights.fact.total': 'कुल',
  'insights.fact.previousAmount': 'पिछली राशि',
  'insights.fact.perUnit': 'दी गई प्रति-इकाई क़ीमत',
  'insights.fact.usualPerUnit': 'सामान्य प्रति-इकाई क़ीमत (मध्यिका)',
  'insights.fact.priceUnit': 'प्रति',
  'insights.fact.basisCount': 'मिलाई गई पहले की क़ीमतें',
  'insights.fact.thresholdPct': 'संकेत की सीमा (%)',
  'insights.fact.increase': 'बढ़ोतरी',
  'insights.savings.projection.saving': 'अनुमानित बचत',
  'insights.savings.projection.saving_up_to': 'ज़्यादा से ज़्यादा इतनी बचत',
  'insights.savings.projection.cost': 'इसकी लागत (बचत का कोई दावा नहीं)',
  'insights.savings.projectionNote.saving':
    'अगर नीचे दी गई मान्यताएँ सही रहें, तो यह सुझाव मानने से इतनी बचत हो सकती है।',
  'insights.savings.projectionNote.saving_up_to':
    'यह ऊपरी सीमा है: इसका सिर्फ़ कुछ हिस्सा ही टाला जा सकता है।',
  'insights.savings.projectionNote.cost':
    'दर्ज रिकॉर्ड के अनुसार इनकी लागत। Montra यह दावा नहीं करता कि आप इतना बचा सकते हैं।',
  'insights.savings.horizon.caption': '1, 6 और 12 महीनों में',
  'insights.savings.horizon.period': 'अवधि',
  'insights.savings.horizon.amount': 'राशि',
  'insights.savings.calculation': 'हिसाब कैसे लगाया गया',
  'insights.savings.inputs': 'इस्तेमाल किए गए आँकड़े',
  'insights.savings.steps': 'चरण',
  'insights.savings.result': 'हर महीने का नतीजा',
  'insights.savings.rounding.half_away_from_zero':
    'हर चरण को मुद्रा की सबसे छोटी इकाई तक पूर्णांकित किया जाता है, आधे को शून्य से दूर की ओर।',
  'insights.savings.rates': '6 और 12 महीनों की राशि कैसे निकाली गई',
  'insights.savings.rate': '{base} × महीनों की संख्या × {numerator} ÷ {denominator}',
  'insights.savings.assumptions': 'मान्यताएँ',
  'insights.savings.tradeOffs': 'क्या छोड़ना पड़ सकता है',
  'insights.savings.op.sum': 'जोड़ें',
  'insights.savings.op.subtract': 'घटाएँ',
  'insights.savings.op.multiply_ratio': 'अनुपात से गुणा करें',
  'insights.savings.op.median': 'माध्यिका',
  'insights.savings.op.minimum': 'सबसे छोटा',
  'insights.savings.input.subscription_price': 'सब्सक्रिप्शन की कीमत',
  'insights.savings.input.subscription_price.named': '{name} की कीमत ({billing_frequency})',
  'insights.savings.input.subscription_price.nameOnly': '{name} की कीमत',
  'insights.savings.input.period_overspend': 'किसी अवधि में सीमा से ज़्यादा राशि',
  'insights.savings.input.period_overspend.named':
    '{period_start} से {period_end} तक सीमा से ज़्यादा ({limit} में से {spent} खर्च)',
  'insights.savings.input.month_total': 'महीने का कुल',
  'insights.savings.input.month_total.named': '{month} में {category_name}',
  'insights.savings.input.usual_month_total': 'पिछले महीने का कुल',
  'insights.savings.input.usual_month_total.named': '{month} (पिछला महीना)',
  'insights.savings.input.payment': 'ताज़ा भुगतान',
  'insights.savings.input.payment.named': '{local_date} को {name} का भुगतान',
  'insights.savings.input.previous_payment': 'पिछला भुगतान',
  'insights.savings.input.previous_payment.named': '{local_date} को {name} का पिछला भुगतान',
  'insights.savings.step.monthly_equivalent': 'महीने के हिसाब से राशि',
  'insights.savings.step.monthly_equivalent.named': '{name} की महीने के हिसाब से राशि',
  'insights.savings.step.total': 'कुल',
  'insights.savings.step.monthly_total': 'हर महीने का कुल',
  'insights.savings.step.saving': 'बचत',
  'insights.savings.step.total_overspend': 'सीमा से कुल ज़्यादा राशि',
  'insights.savings.step.per_period_average': 'हर अवधि का औसत',
  'insights.savings.step.usual_month': 'सामान्य महीना (माध्यिका)',
  'insights.savings.step.increase': 'बढ़ोतरी',
  'insights.savings.step.monthly_average': 'हर महीने का औसत',
  'insights.assumption.past_records_only': 'सिर्फ़ आपके पिछले रिकॉर्ड के आधार पर',
  'insights.assumption.not_guaranteed': 'यह अनुमान है, गारंटी नहीं',
  'insights.assumption.same_currency_only':
    'सिर्फ़ {currency} की राशियाँ गिनी गई हैं; दूसरी मुद्राएँ बदली नहीं गईं',
  'insights.assumption.same_currency_only.plain':
    'सिर्फ़ एक मुद्रा की राशियाँ गिनी गई हैं; दूसरी मुद्राएँ बदली नहीं गईं',
  'insights.assumption.monthly_equivalent_from_billing_frequency':
    'हर कीमत को बिलिंग की आवृत्ति के हिसाब से महीने की राशि में बदला गया है',
  'insights.assumption.prices_as_recorded': 'कीमतें वैसी ही हैं जैसी आपने दर्ज कीं',
  'insights.assumption.no_price_changes': 'कीमतें नहीं बदलतीं',
  'insights.assumption.trial_counted_at_post_trial_price':
    'ट्रायल को ट्रायल के बाद की कीमत पर गिना गया है',
  'insights.assumption.future_periods_like_average': {
    one: 'आगे की अवधियाँ पिछली {count} अवधि के औसत जैसी रहेंगी',
    other: 'आगे की अवधियाँ पिछली {count} अवधियों के औसत जैसी रहेंगी',
  },
  'insights.assumption.future_periods_like_average.plain':
    'आगे की अवधियाँ हाल की अवधियों के औसत जैसी रहेंगी',
  'insights.assumption.monthly_equivalent_from_budget_period':
    'बजट की अवधि ({budget_period}) के हिसाब से महीने की राशि में बदला गया',
  'insights.assumption.monthly_equivalent_from_budget_period.plain':
    'बजट की अवधि के हिसाब से महीने की राशि में बदला गया',
  'insights.assumption.spending_kept_within_limit': 'आप खर्च को सीमा के भीतर रखते हैं',
  'insights.assumption.overlap_by_category_only':
    'सब्सक्रिप्शन को एक जैसा सिर्फ़ इसलिए माना गया है क्योंकि उनकी श्रेणी {category_name} एक ही है',
  'insights.assumption.overlap_by_category_only.plain':
    'सब्सक्रिप्शन को एक जैसा सिर्फ़ इसलिए माना गया है क्योंकि उनकी श्रेणी एक ही है',
  'insights.assumption.cancel_cheapest_only': 'सिर्फ़ सबसे सस्ता, {name}, रद्द किया जाता है',
  'insights.assumption.cancel_cheapest_only.plain': 'सिर्फ़ सबसे सस्ता रद्द किया जाता है',
  'insights.assumption.usual_is_median_of_months': {
    one: 'आपका सामान्य महीना उससे पहले के {count} महीने की माध्यिका है',
    other: 'आपका सामान्य महीना उससे पहले के {count} महीनों की माध्यिका है',
  },
  'insights.assumption.usual_is_median_of_months.plain':
    'आपका सामान्य महीना उससे पहले के महीनों की माध्यिका है',
  'insights.assumption.spending_returns_to_usual': 'खर्च आपके सामान्य महीने जितना हो जाता है',
  'insights.assumption.earlier_amount_obtainable': 'पहले वाली राशि फिर से मिल सकती है',
  'insights.assumption.increase_continues': 'बढ़ी हुई राशि आगे भी रहती है',
  'insights.assumption.monthly_equivalent_from_frequency':
    'भुगतान कितनी बार होता है ({frequency}), उसके हिसाब से महीने की राशि में बदला गया',
  'insights.assumption.monthly_equivalent_from_frequency.plain':
    'भुगतान कितनी बार होता है, उसके हिसाब से महीने की राशि में बदला गया',
  'insights.assumption.fees_continue_at_average': {
    one: 'शुल्क पिछले {count} महीने के औसत पर जारी रहते हैं',
    other: 'शुल्क पिछले {count} महीनों के औसत पर जारी रहते हैं',
  },
  'insights.assumption.fees_continue_at_average.plain': 'शुल्क अपने हाल के औसत पर जारी रहते हैं',
  'insights.assumption.fees_avoidable_unknown':
    'Montra नहीं बता सकता कि कौन से शुल्क टाले जा सकते हैं',
  'insights.tradeOff.stops_future_renewals_only':
    'रद्द करने से सिर्फ़ आगे के नवीनीकरण रुकते हैं; पिछले भुगतान वापस नहीं मिलते',
  'insights.tradeOff.lose_access_to_service': '{name} का इस्तेमाल नहीं कर पाएँगे',
  'insights.tradeOff.lose_access_to_service.plain': 'आप उस सेवा का इस्तेमाल नहीं कर पाएँगे',
  'insights.tradeOff.cancellation_fees_unknown':
    'रद्द करने या बदलने का कोई शुल्क हो सकता है जिसके बारे में Montra नहीं जानता',
  'insights.tradeOff.spending_less_means_doing_without':
    'कम खर्च करने का मतलब है कुछ चीज़ों के बिना काम चलाना',
  'insights.tradeOff.raising_limit_instead_removes_prompt':
    'इसके बजाय सीमा बढ़ाने से कटौती की याद दिलाना बंद हो जाता है',
  'insights.tradeOff.services_may_differ': 'हो सकता है ये सेवाएँ एक जैसा काम न करें',
  'insights.tradeOff.shared_plan_unknown':
    'Montra नहीं बता सकता कि कोई प्लान दूसरे लोगों के साथ साझा है या नहीं',
  'insights.tradeOff.one_off_costs_may_explain':
    '{month} के एक बार के खर्च इस बढ़ोतरी की वजह हो सकते हैं',
  'insights.tradeOff.one_off_costs_may_explain.plain':
    'एक बार के खर्च इस बढ़ोतरी की वजह हो सकते हैं',
  'insights.tradeOff.switching_provider_effort': 'प्लान या कंपनी बदलने में समय और मेहनत लगती है',
  'insights.tradeOff.lower_plan_fewer_features': 'सस्ते प्लान में कम सुविधाएँ हो सकती हैं',
  'insights.tradeOff.some_fees_unavoidable': 'कुछ शुल्क टाले नहीं जा सकते',
  'insights.tradeOff.may_need_balance_or_plan_change':
    'शुल्क से बचने के लिए ज़्यादा बैलेंस या दूसरा खाता प्लान लग सकता है',
  'insights.frequency.daily': 'रोज़',
  'insights.frequency.weekly': 'हर हफ़्ते',
  'insights.frequency.biweekly': 'हर 2 हफ़्ते',
  'insights.frequency.monthly': 'हर महीने',
  'insights.frequency.bimonthly': 'हर 2 महीने',
  'insights.frequency.quarterly': 'हर तिमाही',
  'insights.frequency.semiannual': 'हर 6 महीने',
  'insights.frequency.yearly': 'हर साल',
  'insights.frequency.custom': 'अपनी तय अवधि पर',
  'insights.frequency.every.day': { one: 'हर {count} दिन', other: 'हर {count} दिन' },
  'insights.frequency.every.week': { one: 'हर {count} हफ़्ते', other: 'हर {count} हफ़्ते' },
  'insights.frequency.every.month': { one: 'हर {count} महीने', other: 'हर {count} महीने' },
  'insights.frequency.every.year': { one: 'हर {count} साल', other: 'हर {count} साल' },
  'insights.budgetPeriod.weekly': 'साप्ताहिक',
  'insights.budgetPeriod.monthly': 'मासिक',
  'insights.budgetPeriod.annual': 'सालाना',
  'insights.seasonality.seasonal_pattern':
    'साल के इस समय के लिए सामान्य: पिछले किसी साल में लगभग इसी समय आपने {reference} खर्च किए थे',
  'insights.seasonality.seasonal_pattern.plain':
    'पिछले सालों से तुलना में, साल के इस समय के लिए सामान्य',
  'insights.seasonality.above_seasonal_pattern':
    'पिछले सालों में भी इस समय खर्च ज़्यादा था ({reference}), लेकिन यह उससे {tolerance_percent}% से भी ज़्यादा है',
  'insights.seasonality.above_seasonal_pattern.plain':
    'पिछले सालों में भी इस समय खर्च ज़्यादा था, लेकिन यह उससे काफ़ी ज़्यादा है',
  'insights.seasonality.no_seasonal_pattern': {
    one: 'पिछले {count} साल में इसी समय से तुलना: ऐसा कुछ नहीं मिला',
    other: 'पिछले {count} सालों में इसी समय से तुलना: ऐसा कुछ नहीं मिला',
  },
  'insights.seasonality.no_seasonal_pattern.plain': 'पिछले सालों में इसी समय ऐसा कुछ नहीं मिला',
  'insights.seasonality.seasonal_history_insufficient':
    'मौसमी पैटर्न तब जाँचे जाते हैं जब आपके पास {required_months} महीनों का इतिहास हो (अभी {history_months} महीने हैं)',
  'insights.seasonality.seasonal_history_insufficient.plain':
    'मौसमी पैटर्न तब जाँचे जाते हैं जब आपके पास काफ़ी इतिहास हो',
  'insights.seasonality.months': 'इनसे तुलना की गई: {months}',
  'insights.why.toggle': 'मुझे यह क्यों दिख रहा है?',
  'insights.why.type': 'Montra ने क्या खोजा',
  'insights.why.rule': 'जाँचा गया नियम',
  'insights.why.seasonality': 'साल का समय',
  'insights.why.records': 'ये किन रिकॉर्ड पर आधारित है',
  'insights.why.recordsNote': 'ये सभी आपके अपने रिकॉर्ड हैं।',
  'insights.why.showMore': {
    one: '{count} और रिकॉर्ड दिखाएँ',
    other: '{count} और रिकॉर्ड दिखाएँ',
  },
  'insights.ref.type.transaction': 'लेन-देन',
  'insights.ref.type.subscription': 'सब्सक्रिप्शन',
  'insights.ref.type.subscription_event': 'सब्सक्रिप्शन में बदलाव',
  'insights.ref.type.recurring_rule': 'आवर्ती भुगतान',
  'insights.ref.type.recurring_occurrence': 'आवर्ती भुगतान की देय तारीख',
  'insights.ref.type.budget': 'बजट',
  'insights.ref.type.category': 'श्रेणी',
  'insights.ref.type.merchant': 'व्यापारी',
  'insights.ref.type.account': 'खाता',
  'insights.ref.type.tracked_product': 'प्राइस बुक प्रोडक्ट',
  'insights.ref.type.price_point': 'प्राइस बुक क़ीमत',
  'insights.ref.named': '{type}: {name}',
  'insights.ref.namedDated': '{type}: {name}, {date}',
  'insights.ref.unnamed': '{type} {id}',
  'insights.ref.record': '{type}: रिकॉर्ड {id}',
} as const satisfies NamespaceTranslation<typeof en>;

export default messages;
