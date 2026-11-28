import type { NamespaceTranslation } from '../../types';
import type en from '../en/landing';

/** Hindi `landing` messages; missing keys fall back to English. */
const messages = {
  'landing.documentTitle': 'मुफ़्त, निजी पैसे का हिसाब',
  'landing.exampleLabel': 'उदाहरण के आँकड़े हैं, असली डेटा नहीं।',
  'landing.screens.caption': 'Android ऐप की स्क्रीनें, उदाहरण डेटा के साथ।',
  'landing.screens.heroCaption':
    'Android ऐप की स्क्रीनें, उदाहरण के आँकड़ों के साथ, असली डेटा नहीं।',
  'landing.hero.cycle.summary':
    'एक फ़ोन में ऐप की होम, बजट, बैलेंस और इनसाइट स्क्रीनें बारी-बारी से दिखती हैं।',
  'landing.hero.cycle.pause': 'ऐप स्क्रीनें रोकें',
  'landing.hero.cycle.play': 'ऐप स्क्रीनें चलाएँ',
  'landing.screens.home':
    'Montra Android ऐप की होम स्क्रीन: बैलेंस, इस महीने का खर्च, बजट और आने वाले भुगतान (उदाहरण डेटा)।',
  'landing.screens.transactions':
    'लेन-देन स्क्रीन: दर्ज खर्च, आमदनी और ट्रांसफ़र की सूची (उदाहरण डेटा)।',
  'landing.screens.budget': 'बजट स्क्रीन: महीने की सीमा, खर्च, बाकी और रफ़्तार (उदाहरण डेटा)।',
  'landing.screens.planning':
    'प्लानिंग स्क्रीन: कैलेंडर पर बिल, दोहराए जाने वाले भुगतान और सब्सक्रिप्शन (उदाहरण डेटा)।',
  'landing.screens.group':
    'ग्रुप स्क्रीन: साझा खर्च, किसे किसको देना है और सेटलमेंट (उदाहरण डेटा)।',
  'landing.screens.goals': 'लक्ष्य स्क्रीन: बचत के लक्ष्य, प्रगति और मुकाम (उदाहरण डेटा)।',
  'landing.screens.insights': 'इनसाइट स्क्रीन: नियमों से मिली बातें, गणना के साथ (उदाहरण डेटा)।',
  'landing.screens.insightDetail':
    'इनसाइट विवरण स्क्रीन: बचत का सुझाव, 1, 6 और 12 महीनों की गणना और मान्यताओं के साथ (उदाहरण डेटा)।',
  'landing.screens.addExpense': 'खर्च जोड़ें स्क्रीन: रकम, दुकान, श्रेणी और खाता (उदाहरण डेटा)।',

  // Sticky chapter navigation and the language toggle
  'landing.chapters.label': 'पेज के हिस्से',
  'landing.chapters.track': 'हिसाब',
  'landing.chapters.budgets': 'बजट',
  'landing.chapters.plan': 'बिल',
  'landing.chapters.goals': 'लक्ष्य',
  'landing.chapters.groups': 'ग्रुप',
  'landing.chapters.insights': 'इनसाइट',
  'landing.chapters.privacy': 'निजता',
  'landing.chapters.faq': 'सवाल-जवाब',
  'landing.language.label': 'भाषा',
  'landing.theme.toDark': 'डार्क थीम पर जाएँ',
  'landing.theme.toLight': 'लाइट थीम पर जाएँ',

  // Hero
  'landing.hero.eyebrow': 'मुफ़्त · निजी · पाई-पाई सही',
  'landing.hero.line1': 'पैसा समझो।',
  'landing.hero.line2': 'बराबर बाँटो।',
  'landing.hero.line3': 'निजी रखो।',
  'landing.hero.lede':
    'Montra एक मुफ़्त ऐप है, आपके खातों, बजट, बिलों, लक्ष्यों और उन दोस्तों के लिए जिनके साथ आप खर्च बाँटते हैं। आप बस बताइए क्या हुआ; Montra हिसाब पाई-पाई सही रखता है और बैंक का पासवर्ड कभी नहीं माँगता।',
  'landing.hero.cta.primary': 'मुफ़्त खाता बनाएँ',
  'landing.hero.cta.secondary': 'साइन इन करें',
  'landing.hero.note': 'सबके लिए मुफ़्त। कोई प्लान नहीं, कोई पेवॉल नहीं, कोई विज्ञापन नहीं।',
  'landing.hero.summary':
    'इस महीने के पाँच खर्च मिलकर ₹5,874.84 बनते हैं; खाने-पीने का बजट ₹10,000.00 में से ₹4,320.00 पर है और सही रफ़्तार पर है; और तीन लोगों का ₹2,347.00 का डिनर ठीक-ठीक ₹782.33, ₹782.33 और ₹782.34 में बँटता है, फिर एक-एक हिस्सा चुकता होता है।',
  'landing.hero.month.title': 'नवंबर, अब तक',
  'landing.hero.month.total': 'इस महीने का खर्च',
  'landing.hero.budget.title': 'खाना-पीना',
  'landing.hero.budget.pace': 'सही रफ़्तार',
  'landing.hero.budget.of': '{limit} में से {spent}',
  'landing.hero.budget.today': 'आज',
  'landing.hero.split.title': 'तीन लोगों का डिनर',
  'landing.hero.split.paid': 'ने दिया',
  'landing.hero.split.settled': 'चुकता',

  // Example row labels and people (shared by the vignettes)
  'landing.fig.groceries': 'किराना',
  'landing.fig.metro': 'मेट्रो कार्ड',
  'landing.fig.dinnerShare': 'डिनर, आपका हिस्सा',
  'landing.fig.electricity': 'बिजली',
  'landing.fig.pharmacy': 'दवाइयाँ',
  'landing.fig.streaming': 'स्ट्रीमिंग सेवा',
  'landing.fig.petrol': 'पेट्रोल',
  'landing.fig.tea': 'चाय की दुकान',
  'landing.fig.person.riya': 'रिया',
  'landing.fig.person.arjun': 'अर्जुन',
  'landing.fig.person.meera': 'मीरा',
  'landing.fig.person.you': 'आप',

  // Ticker
  'landing.ticker.label': 'Montra, कुछ शब्दों में',
  'landing.ticker.pause': 'पट्टी रोकें',
  'landing.ticker.play': 'पट्टी चलाएँ',
  'landing.ticker.1': 'बैंक लॉगइन नहीं',
  'landing.ticker.2': 'पाई-पाई सही',
  'landing.ticker.3': 'मुफ़्त। सच में मुफ़्त।',
  'landing.ticker.4': 'शुरू से निजी',
  'landing.ticker.5': 'कभी भी एक्सपोर्ट करें',
  'landing.ticker.6': 'अंग्रेज़ी और हिन्दी',
  'landing.ticker.7': 'बाँटो और चुकता करो',
  'landing.ticker.8': 'रफ़्तार बताने वाला बजट',
  'landing.ticker.9': 'कई मुद्राएँ, कोई चुपचाप जोड़ नहीं',
  'landing.ticker.10': 'न विज्ञापन, न डेटा की बिक्री।',

  // The receipt-split sequence (one bill → four shares → all settled)
  'landing.split.title': 'एक बिल, चार हिस्से, सब चुकता',
  'landing.split.one': 'एक बिल।',
  'landing.split.oneSub': 'चार लोगों का डिनर। एक देता है; रसीद Montra में जाती है।',
  'landing.split.four': 'चार हिस्से।',
  'landing.split.fourSub':
    '₹4,801.02 चार लोगों में बँटे। बचा हुआ पैसा जान-बूझकर किसी एक के हिस्से जाता है, गोल करके गायब नहीं होता।',
  'landing.split.settled': 'सब चुकता।',
  'landing.split.settledSub':
    'सेटलमेंट दर्ज करें, दूसरा व्यक्ति पुष्टि करे। Montra खुद कभी पैसा नहीं भेजता।',
  'landing.split.note': 'चार दोस्त, एक बिल',
  'landing.split.stamp': 'चुकता',
  'landing.split.place': 'स्पाइस रूट',
  'landing.split.table': 'उदाहरण रसीद',
  'landing.split.line.grill': 'तंदूरी ग्रिल',
  'landing.split.line.biryani': 'हैद. बिरयानी',
  'landing.split.line.paneer': 'पनीर टिक्का',
  'landing.split.line.dal': 'दाल मखनी',
  'landing.split.line.naan': 'बटर नान',
  'landing.split.line.lassi': 'मीठी लस्सी',
  'landing.split.subtotal': 'उप-योग',
  'landing.split.gst': 'GST 5 %',
  'landing.split.service': 'सर्विस चार्ज 10 %',
  'landing.split.total': 'कुल योग',
  'landing.split.address': '12 एमजी रोड, पुणे 411001 · +91 20 0000 0000',
  'landing.split.gstin': 'GSTIN: 27AAAAA0000A1Z5 · FSSAI: 10000000000000',
  'landing.split.billNo': 'बिल नं: 2413',
  'landing.split.date': 'तारीख़: 14-11-2026 21:42',
  'landing.split.covers': 'टेबल: 7 · मेहमान: 4 · स्टीवर्ड: 12',
  'landing.split.col.item': 'आइटम',
  'landing.split.col.qty': 'मात्रा',
  'landing.split.col.rate': 'दर',
  'landing.split.col.amount': 'रकम',
  'landing.split.cgst': 'CGST 2.5 %',
  'landing.split.sgst': 'SGST 2.5 %',
  'landing.split.thanks': 'धन्यवाद · फिर आइए',
  'landing.split.step1':
    'एक बिल: चार लोगों के लिए ₹4,801.02, एक उदाहरण रेस्तराँ में (₹4,174.80 खाना, ₹104.37 CGST, ₹104.37 SGST, ₹417.48 सर्विस चार्ज)।',
  'landing.split.step2':
    'चार हिस्से: रिया ₹1,200.26, अर्जुन ₹1,200.26, मीरा ₹1,200.25 और कबीर ₹1,200.25, जो ठीक-ठीक ₹4,801.02 बनते हैं।',
  'landing.split.step3':
    'सब चुकता: हर हिस्सा Montra में सेटलमेंट के रूप में दर्ज होता है और दूसरा व्यक्ति उसकी पुष्टि करता है। Montra कभी पैसा नहीं भेजता।',
  'landing.fig.person.kabir': 'कबीर',

  // Chapters
  'landing.track.eyebrow': 'हिसाब',
  'landing.track.title': 'सेकंडों में दर्ज करें। बैंक लॉगइन कभी नहीं।',
  'landing.track.body':
    'अपने खाते, नकद, कार्ड और वॉलेट जोड़ें। खर्च, आमदनी, रिफ़ंड और ट्रांसफ़र हाथ से लिखें, या स्टेटमेंट इम्पोर्ट करें। Montra कभी बैंक पासवर्ड, UPI PIN या OTP नहीं माँगता, और आपके मैसेज कभी नहीं पढ़ता।',
  'landing.track.summary':
    'दवाई की दुकान पर ₹412.50 का नया खर्च, बचत खाते से दिया गया, बैलेंस ₹24,612.50 से ₹24,200.00 कर देता है।',
  'landing.track.form.title': 'नया खर्च',
  'landing.track.form.merchant': 'दुकान',
  'landing.track.form.merchantValue': 'नुक्कड़ की दवाई दुकान',
  'landing.track.form.amount': 'रकम',
  'landing.track.form.category': 'श्रेणी',
  'landing.track.form.categoryValue': 'स्वास्थ्य',
  'landing.track.form.account': 'खाता',
  'landing.track.form.accountValue': 'बचत खाता',
  'landing.track.saved': 'सेव हो गया',
  'landing.track.balance': 'बचत खाते का बैलेंस',

  'landing.budgets.eyebrow': 'बजट',
  'landing.budgets.title': 'ऐसा बजट जो सिर्फ़ कुल नहीं, रफ़्तार भी बताए।',
  'landing.budgets.body':
    'श्रेणी, दुकान, खाते या लिफ़ाफ़े के हिसाब से सीमा तय करें, हफ़्ते, महीने या साल की। Montra बताता है कितना खर्च हुआ, कितना बचा है, और आप धीमे हैं, सही रफ़्तार पर हैं या आगे निकल गए हैं। अलर्ट आपकी चुनी सीमा पर आते हैं, और आप उन्हें टाल भी सकते हैं।',
  'landing.budgets.summary':
    '30 में से 14वें दिन खाना-पीना बजट ₹10,000.00 में से ₹4,320.00 खर्च दिखाता है और "सही रफ़्तार" का लेबल; बाद में एक अलर्ट बताता है कि बजट ₹8,000.00 पर 80 % तक पहुँच गया, टालने और हटाने के विकल्पों के साथ।',
  'landing.budgets.meterTitle': 'खाना-पीना · नवंबर',
  'landing.budgets.remaining': 'बाकी',
  'landing.budgets.alert.title': 'खाना-पीना बजट {threshold} % पर पहुँचा',
  'landing.budgets.alert.body': '{limit} में से {spent} खर्च, 9 दिन बाकी।',
  'landing.budgets.alert.snooze': 'टालें',
  'landing.budgets.alert.dismiss': 'हटाएँ',

  'landing.plan.eyebrow': 'बिल, सब्सक्रिप्शन और कैलेंडर',
  'landing.plan.title': 'जो देना है, वह देने से पहले दिखे।',
  'landing.plan.body':
    'रिमाइंडर और ओवरड्यू स्थिति वाले बिल, अपने-आप दर्ज होने वाले दोहराए जाने वाले भुगतान, रिन्यूअल तारीख़ और ट्रायल ख़त्म होने की तारीख़ वाले सब्सक्रिप्शन, सब एक ही प्लानिंग कैलेंडर पर। जो ख़र्च सब्सक्रिप्शन जैसे लगते हैं, Montra उन्हें पकड़कर आपसे पुष्टि या इनकार करने को कहता है।',
  'landing.plan.summary':
    'नवंबर के दूसरे पखवाड़े का कैलेंडर, जिसमें 3 दिन में देय ₹799.00 का इंटरनेट बिल, 22 नवंबर को रिन्यू होने वाला ₹119.00 का म्यूज़िक सब्सक्रिप्शन, 28 नवंबर को ख़त्म होता जिम ट्रायल, और 1 दिसंबर को देय ₹11,500.00 का किराया है।',
  'landing.plan.calendar.month': 'नवंबर',
  'landing.plan.item.internet': 'इंटरनेट',
  'landing.plan.item.internetMeta': '3 दिन में देय',
  'landing.plan.item.music': 'म्यूज़िक सब्सक्रिप्शन',
  'landing.plan.item.musicMeta': '22 नवंबर को रिन्यू',
  'landing.plan.item.gym': 'जिम ट्रायल',
  'landing.plan.item.gymMeta': 'ट्रायल 28 नवंबर को ख़त्म',
  'landing.plan.item.rent': 'किराया',
  'landing.plan.item.rentMeta': '1 दिसंबर को देय · अपने-आप दर्ज',
  'landing.plan.detected': 'सब्सक्रिप्शन जैसा लगता है। पुष्टि करें?',

  'landing.goals.eyebrow': 'लक्ष्य',
  'landing.goals.title': 'किसी चीज़ के लिए बचाइए, और हर मुकाम पर रोशनी जलते देखिए।',
  'landing.goals.body':
    'लक्ष्य और तारीख़ तय करें, जमा की योजना बनाएँ और जब जमा करें तब दर्ज करें, चाहें तो असली लेन-देन से जोड़कर। Montra बताता है आप कब तक पहुँचेंगे, और साफ़-साफ़ कहता है कि उसने क्या मान लिया है।',
  'landing.goals.summary':
    'यात्रा फ़ंड ₹40,000.00 में से ₹18,000.00 पर, यानी 45 %; 25 % का मुकाम पार हो गया है और 50 %, 75 % और 100 % आगे हैं।',
  'landing.goals.name': 'यात्रा फ़ंड',
  'landing.goals.of': '{target} में से {saved}',
  'landing.goals.milestone': '{percent} %',
  'landing.goals.forecast': 'आपकी तय रफ़्तार पर, मार्च तक पूरा',
  'landing.goals.assumption': 'मान्यता: रकमें सटीक, कोई ब्याज या बढ़त नहीं।',

  'landing.groups.eyebrow': 'ग्रुप और बँटवारा',
  'landing.groups.title': 'पाई-पाई तक बाँटो। चुकता करो, आगे बढ़ो।',
  'landing.groups.body':
    'बराबर, तय रकम से, प्रतिशत से, हिस्सों से या चीज़-दर-चीज़, एक या कई देने वालों के साथ, चाहे दूसरी मुद्रा में ही हो। हिस्से हमेशा बिल जितने ही बनते हैं: बचा हुआ एक पैसा जान-बूझकर किसी के हिस्से जाता है, गोल करके गायब नहीं होता। सेटलमेंट दर्ज करें और दूसरा व्यक्ति पुष्टि करे। Montra खुद कभी पैसा नहीं भेजता।',
  'landing.groups.summary':
    'तीन लोगों की ₹1,000.00 की कैब ₹333.33, ₹333.33 और ₹333.34 में बँटती है, जो ठीक-ठीक जुड़ते हैं। अर्जुन रिया को ₹333.33 देता है और मीरा रिया को ₹333.34; हर सेटलमेंट की पुष्टि होती है और ग्रुप चुकता हो जाता है।',
  'landing.groups.bill': 'एयरपोर्ट की कैब',
  'landing.groups.paidBy': '{name} ने दिया',
  'landing.groups.splitWays': '3 लोगों में बँटा',
  'landing.groups.owes': 'को देना है: {name}',
  'landing.groups.confirmed': 'पुष्टि हुई',
  'landing.groups.allSettled': 'सब चुकता',
  'landing.groups.paisa': 'आख़िरी पैसा जान-बूझकर किसी एक के हिस्से जाता है।',

  'landing.receipts.eyebrow': 'रसीदें और इम्पोर्ट',
  'landing.receipts.title': 'काग़ज़ और स्टेटमेंट, बिना टाइपिंग की मैराथन के।',
  'landing.receipts.body':
    'रसीद फ़ोटो या फ़ाइल से जोड़ें, ज़रूरत हो तो कई पन्ने, कुल और हर चीज़ की रकम लिखें या सुधारें, फिर उसे नई ख़रीद के रूप में दर्ज करें या किसी पुरानी से जोड़ दें। CSV, XLSX, OFX या QFX स्टेटमेंट इम्पोर्ट करें, कॉलम की मैपिंग जाँचें, और कुछ भी दर्ज होने से पहले Montra डुप्लीकेट पकड़ ले। अपने-आप पढ़ना सिर्फ़ वहीं चलता है जहाँ रीडर सेट हो, और न हो तो Montra साफ़ बता देता है।',
  'landing.receipts.summary':
    'किराने की रसीद में आटा ₹285.00, दूध ₹64.00 और अंडे ₹90.00, कुल ₹439.00, जाँचकर एक ख़रीद से जोड़ी गई; स्टेटमेंट इम्पोर्ट में चार पंक्तियाँ हैं, एक पहले से इम्पोर्ट की हुई और तीन नई, जो फिर इम्पोर्ट हो जाती हैं।',
  'landing.receipts.receipt.title': 'रसीद',
  'landing.receipts.receipt.store': 'मोहल्ले की दुकान',
  'landing.receipts.line.atta': 'आटा 5 किलो',
  'landing.receipts.line.milk': 'दूध',
  'landing.receipts.line.eggs': 'अंडे',
  'landing.receipts.total': 'कुल',
  'landing.receipts.status.review': 'जाँच बाकी',
  'landing.receipts.status.linked': 'ख़रीद से जुड़ी',
  'landing.receipts.import.title': 'स्टेटमेंट इम्पोर्ट',
  'landing.receipts.import.file': 'november.csv · 4 पंक्तियाँ',
  'landing.receipts.import.duplicate': 'पहले से इम्पोर्ट',
  'landing.receipts.import.new': 'नई',
  'landing.receipts.import.done': 'इम्पोर्ट हो गई',

  'landing.insights.eyebrow': 'इनसाइट',
  'landing.insights.title': 'सच्चा हिसाब, पूरी गणना के साथ।',
  'landing.insights.body':
    'तय नियम, अंदाज़े नहीं: किसी श्रेणी में उछाल, दाम बढ़ना, संभावित डुप्लीकेट, दो सब्सक्रिप्शन जो एक ही काम करते हैं। बचत का हर सुझाव 1, 6 और 12 महीनों की गणना, अपनी मान्यताएँ और नफ़ा-नुक़सान दिखाता है। मौसम के हिसाब से सामान्य खर्च को असामान्य नहीं कहा जाता।',
  'landing.insights.summary':
    'दो म्यूज़िक सब्सक्रिप्शन एक-दूसरे पर चढ़े हैं, ₹119.00 और ₹149.00 महीने के। सिर्फ़ ₹119.00 वाला रखने से 1 महीने में ₹149.00, 6 महीनों में ₹894.00 और 12 महीनों में ₹1,788.00 बचते हैं, बशर्ते दाम वही रहे।',
  'landing.insights.card.title': 'दो म्यूज़िक सब्सक्रिप्शन एक-दूसरे पर चढ़े हैं',
  'landing.insights.card.body':
    'आप दो म्यूज़िक सेवाओं के लिए महीने के {keep} और {cancel} देते हैं। एक ही रखने से बचत:',
  'landing.insights.horizon': '{count} महीने',
  'landing.insights.horizonOne': '1 महीना',
  'landing.insights.assumption': 'मान्यता: दाम वही रहता है।',
  'landing.insights.why': 'यह क्यों दिख रहा है? नियम: एक जैसे सब्सक्रिप्शन · मौसम की जाँच हो चुकी',

  'landing.together.eyebrow': 'कम्युनिटी और चैलेंज',
  'landing.together.title': 'साथ मिलकर बचाइए, आँकड़े बताए बिना।',
  'landing.together.body':
    'कम्युनिटी में पूछिए, बताइए, सीखिए। नो-स्पेंड दिनों या बचत की लकीर जैसे चैलेंज शुरू करें, अकेले, ग्रुप के साथ या कम्युनिटी में, और हर दिन चेक-इन करें। लीडरबोर्ड सिर्फ़ प्रतिशत दिखाता है, पैसा कभी नहीं।',
  'landing.together.summary':
    'नवंबर में 20 नो-स्पेंड दिन, अब तक 12 पूरे। लीडरबोर्ड पर आप 60 %, मीरा 55 % और अर्जुन 45 % पर, सिर्फ़ प्रतिशत में।',
  'landing.together.challenge': '20 नो-स्पेंड दिन',
  'landing.together.progress': '{total} में से {done} दिन',
  'landing.together.checkIn': 'आज का चेक-इन हो गया',
  'landing.together.board': 'लीडरबोर्ड',
  'landing.together.percentOnly': 'सिर्फ़ प्रतिशत, रकम कभी नहीं',

  // Privacy and trust
  'landing.trust.eyebrow': 'निजता और भरोसा',
  'landing.trust.title': 'शुरू से निजी। जब चाहें एक्सपोर्ट करें या मिटा दें।',
  'landing.trust.body':
    'Montra ऐसा बना है कि कम-से-कम जानकारी ली जाए और कुछ भी आपके नियंत्रण से बाहर न जाए।',
  'landing.trust.noPasswords.title': 'बैंक पासवर्ड कभी नहीं',
  'landing.trust.noPasswords.body':
    'Montra कभी बैंक पासवर्ड, UPI PIN, OTP या CVV नहीं माँगता, और कभी कोई भुगतान शुरू नहीं करता।',
  'landing.trust.ownerOnly.title': 'आपके रिकॉर्ड सिर्फ़ आप देखते हैं',
  'landing.trust.ownerOnly.body':
    'पैसे के रिकॉर्ड सिर्फ़ उनके मालिक को दिखते हैं, और डेटाबेस में रो-लेवल सिक्योरिटी इसे पक्का करती है। साझा करना हमेशा आपका फ़ैसला है, हर खाते, बजट, लक्ष्य या ग्रुप के लिए अलग से।',
  'landing.trust.export.title': 'कभी भी एक्सपोर्ट करें या मिटा दें',
  'landing.trust.export.body':
    'अपना सारा दर्ज किया हुआ डेटा डाउनलोड करें, या निजता सेटिंग से अपना खाता और उसका डेटा मिटा दें।',
  'landing.trust.noAds.title': 'न विज्ञापन, न डेटा की बिक्री।',
  'landing.trust.noAds.body':
    'कोई विज्ञापन नहीं, डेटा की कोई बिक्री नहीं, किसी तीसरे पक्ष की ट्रैकिंग नहीं।',
  'landing.trust.twoStep.title': 'दो-चरण सत्यापन',
  'landing.trust.twoStep.body':
    'ऑथेंटिकेटर ऐप और रिकवरी कोड से अपना साइन-इन सुरक्षित रखें, और अपने खाते से किसी भी डिवाइस को साइन आउट करें।',
  'landing.trust.honest.title': 'जो जुड़ा नहीं है, उसके बारे में साफ़ बात',
  'landing.trust.honest.body':
    'बैंक लिंकिंग अभी उपलब्ध नहीं है, और Montra दिखावा करने के बजाय यही कहता है।',
  'landing.trust.flow.title': 'आपका डेटा आपका ही रहता है',
  'landing.trust.flow.summary':
    'आप फ़ोन पर जो दर्ज करते हैं वह एन्क्रिप्ट होकर Montra तक जाता है और सिर्फ़ आपके पास लौटता है, एक्सपोर्ट या मिटाने के लिए। बैंकों, विज्ञापनदाताओं या डेटा ब्रोकरों तक कुछ नहीं जाता।',
  'landing.trust.flow.phone': 'आपका फ़ोन',
  'landing.trust.flow.montra': 'Montra',
  'landing.trust.flow.encrypted': 'रास्ते में और स्टोरेज में एन्क्रिप्टेड',
  'landing.trust.flow.you': 'आप',
  'landing.trust.flow.export': 'एक्सपोर्ट · मिटाएँ',
  'landing.trust.flow.banks': 'बैंक',
  'landing.trust.flow.ads': 'विज्ञापनदाता',
  'landing.trust.flow.brokers': 'डेटा ब्रोकर',
  'landing.trust.privacyLink': 'निजता सूचना पढ़ें',
  'landing.trust.securityLink': 'Montra आपका खाता कैसे सुरक्षित रखता है',

  // Free
  'landing.free.eyebrow': 'मुफ़्त। सच में मुफ़्त।',
  'landing.free.title': 'हर सुविधा, हर किसी के लिए।',
  'landing.free.body':
    'कोई प्लान नहीं, कोई प्रीमियम टियर नहीं, कोई बंद सुविधा नहीं। बस उचित इस्तेमाल की सीमाएँ हैं, और वे सबके लिए एक जैसी हैं।',
  'landing.free.summary':
    'Montra में ये कुछ भी नहीं है: प्लान, प्रो टियर, पेवॉल, अपग्रेड के संकेत, विज्ञापन।',
  'landing.free.none.plans': 'प्लान',
  'landing.free.none.pro': 'प्रो टियर',
  'landing.free.none.paywall': 'पेवॉल',
  'landing.free.none.upgrade': 'अपग्रेड के संकेत',
  'landing.free.none.ads': 'विज्ञापन',

  // FAQ
  'landing.faq.eyebrow': 'सवाल',
  'landing.faq.title': 'सीधे जवाब।',
  'landing.faq.hint': 'जवाब देखने के लिए सवाल पर टैप करें।',
  'landing.faq.you': 'आप',
  'landing.faq.typing': 'Montra लिख रहा है…',
  'landing.faq.montra': 'Montra',
  'landing.faq.bank.q': 'क्या Montra मेरे बैंक से जुड़ता है?',
  'landing.faq.bank.a':
    'अभी नहीं। आप लेन-देन हाथ से जोड़ते हैं, स्टेटमेंट फ़ाइल (CSV, XLSX, OFX या QFX) इम्पोर्ट करते हैं या रसीद जोड़ते हैं। Montra आपका बैंक पासवर्ड कभी नहीं माँगता।',
  'landing.faq.ai.q': 'क्या इसमें AI असिस्टेंट है?',
  'landing.faq.ai.a':
    'इस संस्करण में नहीं। इनसाइट तय, समझाए जा सकने वाले नियमों से आते हैं, और हर सुझाव अपनी गणना दिखाता है।',
  'landing.faq.free.q': 'क्या यह सच में मुफ़्त है?',
  'landing.faq.free.a':
    'हाँ। हर सुविधा हर किसी के लिए उपलब्ध है। कोई प्लान नहीं, कोई प्रीमियम टियर नहीं, कोई विज्ञापन नहीं।',
  'landing.faq.settle.q': 'ग्रुप में हिसाब चुकता कैसे होता है?',
  'landing.faq.settle.a':
    'Montra बताता है किसे किसको कितना देना है। आप अपनी मर्ज़ी से भुगतान करें, सेटलमेंट दर्ज करें, और दूसरा व्यक्ति पुष्टि कर दे। Montra कभी पैसा नहीं भेजता।',
  'landing.faq.hindi.q': 'क्या मैं इसे हिन्दी में इस्तेमाल कर सकता हूँ?',
  'landing.faq.hindi.a':
    'हाँ। अंग्रेज़ी और हिन्दी के बीच कभी भी बदलिए। रकमें और तारीख़ें आपकी अपनी लोकेल सेटिंग के हिसाब से दिखती हैं।',
  'landing.faq.data.q': 'क्या मैं अपना डेटा साथ ले जा सकता हूँ, या मिटा सकता हूँ?',
  'landing.faq.data.a':
    'हाँ। अपना सारा दर्ज किया हुआ डेटा एक्सपोर्ट करें, या निजता सेटिंग से अपना खाता और उसका डेटा मिटा दें।',
  'landing.faq.ads.q': 'क्या आप मेरा डेटा बेचते हैं या विज्ञापन दिखाते हैं?',
  'landing.faq.ads.a':
    'नहीं। कोई विज्ञापन नहीं, डेटा की कोई बिक्री नहीं, किसी तीसरे पक्ष की ट्रैकिंग नहीं।',
  'landing.faq.currency.q': 'क्या यह एक से ज़्यादा मुद्राएँ संभालता है?',
  'landing.faq.currency.a':
    'हाँ। हर खाता अपनी मुद्रा में रहता है। बदलने की दर आपको दिखाई जाती है, और अलग-अलग मुद्राएँ कभी चुपचाप आपस में नहीं जोड़ी जातीं।',

  // Closing
  'landing.closing.title': 'एक खाते और एक खर्च से शुरू करें।',
  'landing.closing.body': 'एक मिनट लगता है, और यह मुफ़्त ही रहता है।',
  'landing.closing.links': 'और जानें',
  'landing.closing.contact': 'संपर्क',
} as const satisfies NamespaceTranslation<typeof en>;

export default messages;
