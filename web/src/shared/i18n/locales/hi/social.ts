import type { NamespaceTranslation } from '../../types';
import type en from '../en/social';

/** Hindi `social` messages; missing keys fall back to English. */
const messages = {
  // Round 4: friends (social graph, privacy by default)
  'social.title': 'दोस्त',
  'social.description':
    'जिन लोगों पर आप भरोसा करते हैं, उनसे जुड़ें और बजट, लक्ष्य और समूह साझा करें। दोस्त कभी आपके लेन-देन या बैलेंस नहीं देखते।',
  'social.tabs.label': 'दोस्तों के हिस्से',
  'social.tabs.friends': 'दोस्त',
  'social.tabs.requests': 'अनुरोध',
  'social.tabs.waiting': { one: '{count} इंतज़ार में', other: '{count} इंतज़ार में' },
  'social.tabs.find': 'लोग खोजें',
  'social.tabs.blocked': 'ब्लॉक और म्यूट',
  'social.tabs.privacy': 'गोपनीयता',
  'social.actionsFor': '{name} के लिए और विकल्प',
  'social.username.calloutTitle': 'अभी आपका कोई यूज़रनेम नहीं है',
  'social.username.calloutBody':
    'Montra पर दोस्त एक-दूसरे को सही यूज़रनेम से ढूँढते हैं। एक यूज़रनेम चुनें, ताकि आपके जान-पहचान वाले आपको अनुरोध भेज सकें।',
  'social.username.calloutAction': 'यूज़रनेम चुनें',
  'social.username.profileLink': 'अपनी प्रोफ़ाइल देखें',
  'social.username.title': 'आपका यूज़रनेम',
  'social.username.description':
    'Montra पर दोस्त आपको आपके यूज़रनेम से ढूँढते हैं। जिनसे आप जुड़ते हैं, उन्हें यह आपके नाम के साथ दिखता है।',
  'social.username.current': 'आपका यूज़रनेम @{username} है।',
  'social.username.none': 'अभी आपका कोई यूज़रनेम नहीं है, इसलिए दोस्त आपको ढूँढ नहीं सकते।',
  'social.username.label': 'यूज़रनेम',
  'social.username.help': '3 से 30 अक्षर: छोटे अंग्रेज़ी अक्षर, अंक, बिंदु (.) और अंडरस्कोर (_)।',
  'social.username.required': 'यूज़रनेम दर्ज करें।',
  'social.username.invalid':
    '3 से 30 अक्षर इस्तेमाल करें: छोटे अंग्रेज़ी अक्षर, अंक, बिंदु (.) और अंडरस्कोर (_)।',
  'social.username.taken': 'यह यूज़रनेम पहले से लिया जा चुका है। कोई दूसरा आज़माएँ।',
  'social.username.reserved': 'यह यूज़रनेम Montra के लिए आरक्षित है। कोई दूसरा चुनें।',
  'social.username.unavailable': 'यह यूज़रनेम उपलब्ध नहीं है। कोई दूसरा आज़माएँ।',
  'social.username.unchanged': '@{username} पहले से आपका यूज़रनेम है',
  'social.username.saved': 'अब आपका यूज़रनेम @{username} है',
  'social.username.savedFindable': 'दोस्त आपको इससे ढूँढ सकते हैं।',
  'social.username.savedHidden':
    'अभी आप खोज में नहीं दिखते। आप इसे “आपको कौन ढूँढ सकता है” में बदल सकते हैं।',
  'social.username.change': 'यूज़रनेम बदलें',
  'social.username.save': 'यूज़रनेम सहेजें',
  'social.friends.title': 'आपके दोस्त',
  'social.friends.description':
    'आप दोस्तों को साझा बजट, लक्ष्य और समूहों में जोड़ सकते हैं। वे कभी आपके निजी लेन-देन या बैलेंस नहीं देखते।',
  'social.friends.loading': 'आपके दोस्त लोड हो रहे हैं…',
  'social.friends.error': 'हम आपके दोस्त लोड नहीं कर सके',
  'social.friends.empty.title': 'अभी कोई दोस्त नहीं',
  'social.friends.empty.body':
    'लोगों को उनके यूज़रनेम से ढूँढें और उन्हें अनुरोध भेजें। फिर आप उनके साथ बजट, लक्ष्य और समूह साझा कर सकते हैं।',
  'social.friends.empty.action': 'लोग खोजें',
  'social.friends.count': { one: '{count} दोस्त', other: '{count} दोस्त' },
  'social.remove.action': 'हटाएँ',
  'social.remove.actionFor': '{name} को दोस्तों से हटाएँ',
  'social.remove.title': '{name} को अपने दोस्तों से हटाएँ?',
  'social.remove.body':
    'आप दोस्त नहीं रहेंगे, इसलिए एक-दूसरे को नए साझा बजट या लक्ष्यों में नहीं जोड़ पाएँगे। जो आप पहले से साझा करते हैं और जिन समूहों में आप दोनों हैं, वे वैसे ही रहेंगे। Montra उन्हें नहीं बताता, और आप बाद में फिर से अनुरोध भेज सकते हैं।',
  'social.remove.confirm': 'दोस्त हटाएँ',
  'social.remove.done': '{name} को आपके दोस्तों से हटा दिया गया',
  'social.remove.alreadyDone': 'अब आप {name} के दोस्त नहीं हैं',
  'social.block.action': 'ब्लॉक करें',
  'social.block.title': '{name} को ब्लॉक करें?',
  'social.block.effectFriends':
    'आप दोस्त नहीं रहेंगे, और आपके बीच के सभी दोस्ती अनुरोध रद्द हो जाएँगे।',
  'social.block.effectHidden':
    'आप एक-दूसरे को दोस्तों, अनुरोधों या खोज में नहीं देखेंगे, और वे आपको न ढूँढ पाएँगे, न अनुरोध भेज पाएँगे।',
  'social.block.effectPrivate':
    'Montra उन्हें नहीं बताता। जिन समूहों में आप दोनों हैं, उनका साझा इतिहास बना रहता है।',
  'social.block.confirm': 'ब्लॉक करें',
  'social.block.done': '{name} ब्लॉक हो गए',
  'social.block.notFound': 'हम इस व्यक्ति को नहीं ढूँढ सके। हो सकता है उनका खाता बंद हो गया हो।',
  'social.unblock.action': 'अनब्लॉक करें',
  'social.unblock.actionFor': '{name} को अनब्लॉक करें',
  'social.unblock.title': '{name} को अनब्लॉक करें?',
  'social.unblock.body':
    'अगर आपकी गोपनीयता सेटिंग अनुमति देती है, तो वे आपको यूज़रनेम से फिर ढूँढ सकेंगे और दोस्ती का अनुरोध भेज सकेंगे। जब तक आप दोनों सहमत न हों, आप फिर से दोस्त नहीं बनेंगे।',
  'social.unblock.confirm': 'अनब्लॉक करें',
  'social.unblock.done': '{name} अनब्लॉक हो गए',
  'social.unblock.alreadyDone': '{name} ब्लॉक नहीं हैं',
  'social.mute.action': 'सूचनाएँ म्यूट करें',
  'social.unmute.action': 'सूचनाएँ फिर से चालू करें',
  'social.unmute.actionFor': '{name} की सूचनाएँ फिर से चालू करें',
  'social.mute.done': '{name} को म्यूट किया गया',
  'social.mute.doneBody': 'आपको उनकी सूचनाएँ नहीं मिलेंगी। उन्हें यह नहीं बताया जाता।',
  'social.unmute.done': '{name} की सूचनाएँ फिर से चालू हैं',
  'social.mute.failed': 'हम उन्हें म्यूट नहीं कर सके',
  'social.unmute.failed': 'हम उनकी सूचनाएँ फिर से चालू नहीं कर सके',
  'social.muted.badge': 'म्यूट',
  'social.requests.title': 'दोस्ती के अनुरोध',
  'social.requests.loading': 'दोस्ती के अनुरोध लोड हो रहे हैं…',
  'social.requests.error': 'हम आपके दोस्ती के अनुरोध लोड नहीं कर सके',
  'social.requests.incomingTitle': 'आपके लिए अनुरोध',
  'social.requests.incomingDescription':
    'दोस्त बनने के लिए स्वीकार करें। अगर आप मना करते हैं, तो Montra उन्हें सूचना नहीं भेजता।',
  'social.requests.incomingEmpty': 'कोई अनुरोध इंतज़ार में नहीं',
  'social.requests.incomingEmptyBody': 'जब कोई आपको दोस्ती का अनुरोध भेजेगा, तो वह यहाँ दिखेगा।',
  'social.requests.outgoingTitle': 'आपके भेजे अनुरोध',
  'social.requests.outgoingDescription':
    'जवाब का इंतज़ार है। आप किसी भी समय अनुरोध रद्द कर सकते हैं।',
  'social.requests.outgoingEmpty': 'आपने कोई अनुरोध नहीं भेजा है',
  'social.requests.sentOn': '{date} को भेजा गया',
  'social.requests.note': 'संदेश:',
  'social.requests.accept': 'स्वीकार करें',
  'social.requests.acceptFrom': '{name} का अनुरोध स्वीकार करें',
  'social.requests.decline': 'मना करें',
  'social.requests.declineFrom': '{name} के अनुरोध को मना करें',
  'social.requests.cancel': 'अनुरोध रद्द करें',
  'social.requests.cancelTo': '{name} को भेजा अनुरोध रद्द करें',
  'social.requests.accepted': 'अब आप {name} के दोस्त हैं',
  'social.requests.declined': '{name} के अनुरोध को मना किया गया',
  'social.requests.cancelled': '{name} को भेजा आपका अनुरोध रद्द किया गया',
  'social.requests.acceptFailed': 'हम अनुरोध स्वीकार नहीं कर सके',
  'social.requests.declineFailed': 'हम अनुरोध को मना नहीं कर सके',
  'social.requests.cancelFailed': 'हम अनुरोध रद्द नहीं कर सके',
  'social.requests.gone':
    'यह अनुरोध अब इंतज़ार में नहीं है। हो सकता है इसका जवाब दिया जा चुका हो या इसे रद्द कर दिया गया हो।',
  'social.find.title': 'यूज़रनेम से लोग खोजें',
  'social.find.description':
    'लोग सिर्फ़ उनके सही यूज़रनेम से मिलते हैं: अधूरा यूज़रनेम किसी को नहीं ढूँढता। Montra सिर्फ़ उन्हीं लोगों को दिखाता है जिन्होंने खोजे जाने की अनुमति दी है, और कभी किसी का पैसा नहीं दिखाता।',
  'social.find.label': 'यूज़रनेम',
  'social.find.help':
    'उनका सही यूज़रनेम दर्ज करें, जैसे @asha_rao। अधूरे यूज़रनेम से कोई नहीं मिलता।',
  'social.find.submit': 'खोजें',
  'social.find.required': 'यूज़रनेम दर्ज करें।',
  'social.find.tooShort': {
    one: 'पूरा यूज़रनेम दर्ज करें (कम से कम {count} अक्षर)।',
    other: 'पूरा यूज़रनेम दर्ज करें (कम से कम {count} अक्षर)।',
  },
  'social.find.invalid':
    'यूज़रनेम में 3 से 30 अक्षर होते हैं: छोटे अंग्रेज़ी अक्षर, अंक, बिंदु (.) और अंडरस्कोर (_)।',
  'social.find.searching': 'खोज रहे हैं…',
  'social.find.error': 'अभी हम खोज नहीं सके',
  'social.find.foundAnnouncement': '{name}, @{username} मिल गए।',
  'social.find.notFoundTitle': '@{username} यूज़रनेम वाला कोई नहीं मिला',
  'social.find.notFoundBody':
    'सिर्फ़ सही यूज़रनेम से ही कोई मिलता है, इसलिए वर्तनी जाँचें। कुछ लोग खोज में न दिखना चुनते हैं, और नए खाते तब तक छिपे रहते हैं जब तक वे इसे चालू न करें।',
  'social.find.shareYours':
    'आप अपना यूज़रनेम, @{username}, भी साझा कर सकते हैं, ताकि वे आपको ढूँढ सकें।',
  'social.find.self': 'यह आपका अपना यूज़रनेम है',
  'social.find.selfBody':
    'इसे अपने जान-पहचान वालों के साथ साझा करें, ताकि वे आपको ढूँढकर अनुरोध भेज सकें।',
  'social.find.resultLabel': 'खोज का नतीजा: {name}',
  'social.find.blockedNow': 'आपने @{username} को ब्लॉक किया है',
  'social.find.blockedNowBody':
    'वे अब आपकी खोज में नहीं दिखेंगे। आप उन्हें “ब्लॉक और म्यूट” में अनब्लॉक कर सकते हैं।',
  'social.find.status.friend': 'दोस्त',
  'social.find.status.sent': 'अनुरोध भेजा गया',
  'social.find.status.received': 'आपको अनुरोध भेजा है',
  'social.find.status.self': 'आप',
  'social.find.alreadyFriends': 'आप और {name} पहले से दोस्त हैं।',
  'social.find.viewRequests': 'अनुरोध देखें',
  'social.send.note': 'एक संदेश जोड़ें',
  'social.send.noteHelp': 'वे इसे आपके अनुरोध के साथ देखेंगे। ज़्यादा से ज़्यादा {max} अक्षर।',
  'social.send.action': 'दोस्ती का अनुरोध भेजें',
  'social.send.actionTo': '{name} को दोस्ती का अनुरोध भेजें',
  'social.send.done': '{name} को दोस्ती का अनुरोध भेजा गया',
  'social.send.doneBody': 'जब वे स्वीकार करेंगे, तब आप दोस्त बन जाएँगे।',
  'social.send.closed': '{name} अभी दोस्ती के अनुरोध नहीं ले रहे हैं।',
  'social.send.notFound':
    'हम {name} को अनुरोध नहीं भेज सके। हो सकता है उन्होंने अपना यूज़रनेम बदल दिया हो या खोजे जाने की अनुमति बंद कर दी हो।',
  'social.send.conflict':
    'आप पहले से {name} के दोस्त हैं, या आपके बीच एक अनुरोध पहले से इंतज़ार में है।',
  'social.send.alreadyFriends': 'आप और {name} पहले से दोस्त हैं।',
  'social.send.pending':
    'आपने {name} को पहले ही अनुरोध भेजा है। जब वे स्वीकार करेंगे, तब आप दोस्त बन जाएँगे।',
  'social.blocked.title': 'ब्लॉक किए गए लोग',
  'social.blocked.description':
    'जिन्हें आपने ब्लॉक किया है, वे आपके दोस्तों, अनुरोधों और खोज से गायब हो जाते हैं, और वे आपको न ढूँढ सकते हैं, न अनुरोध भेज सकते हैं। उन्हें यह नहीं बताया जाता।',
  'social.blocked.empty': 'आपने किसी को ब्लॉक नहीं किया है',
  'social.blocked.emptyBody':
    'किसी को ब्लॉक करने के लिए, उनके नाम के पास का मेन्यू खोलें और “ब्लॉक करें” चुनें।',
  'social.blocked.loading': 'ब्लॉक किए गए लोग लोड हो रहे हैं…',
  'social.blocked.error': 'हम ब्लॉक किए गए लोग लोड नहीं कर सके',
  'social.blocked.since': '{date} को ब्लॉक किया',
  'social.blocked.loadMore': 'और ब्लॉक किए गए लोग दिखाएँ',
  'social.loadMoreFailed': 'हम और लोड नहीं कर सके। फिर से कोशिश करें।',
  'social.muted.title': 'म्यूट किए गए लोग',
  'social.muted.description':
    'म्यूट करने से किसी की सूचनाएँ, जैसे दोस्ती के अनुरोध, आनी बंद हो जाती हैं। उन्हें यह नहीं बताया जाता, और बाकी कुछ नहीं बदलता।',
  'social.muted.empty': 'आपने किसी को म्यूट नहीं किया है',
  'social.muted.emptyBody':
    'किसी को म्यूट करने के लिए, उनके नाम के पास का मेन्यू खोलें और “सूचनाएँ म्यूट करें” चुनें।',
  'social.muted.loading': 'म्यूट किए गए लोग लोड हो रहे हैं…',
  'social.muted.error': 'हम म्यूट किए गए लोग लोड नहीं कर सके',
  'social.muted.since': '{date} को म्यूट किया',
  'social.muted.loadMore': 'और म्यूट किए गए लोग दिखाएँ',
  'social.privacy.title': 'आपको कौन ढूँढ सकता है',
  'social.privacy.description':
    'चुनें कि आपको कौन ढूँढ सकता है और कौन आपसे दोस्ती का अनुरोध कर सकता है। सहेजते ही बदलाव लागू हो जाते हैं।',
  'social.privacy.loading': 'आपकी गोपनीयता सेटिंग लोड हो रही है…',
  'social.privacy.error': 'हम आपकी गोपनीयता सेटिंग लोड नहीं कर सके',
  'social.privacy.discoverable': 'लोगों को मेरे यूज़रनेम से मुझे ढूँढने दें',
  'social.privacy.discoverableHelp':
    'चालू होने पर, लोग आपका यूज़रनेम, @{username}, खोजकर आपको ढूँढ सकते हैं। बंद होने पर, आप खोज में नहीं दिखते, लेकिन आपके दोस्त और आपके समूहों के लोग अब भी आपको जोड़ सकते हैं।',
  'social.privacy.discoverableNoUsername':
    'अभी आपका कोई यूज़रनेम नहीं है, इसलिए कोई आपको खोज से नहीं ढूँढ सकता।',
  'social.privacy.hiddenByDefault':
    'नए खाते छिपे हुए शुरू होते हैं: जब तक आप इसे चालू न करें, कोई आपको यूज़रनेम से नहीं ढूँढ सकता, भले ही वह उसे जानता हो।',
  'social.privacy.requests.legend': 'आपको दोस्ती का अनुरोध कौन भेज सकता है',
  'social.privacy.requests.help': 'जिन्हें आप ब्लॉक करते हैं, वे आपको कभी अनुरोध नहीं भेज सकते।',
  'social.privacy.requests.everyone': 'सभी',
  'social.privacy.requests.everyoneHelp': 'जो भी आपको ढूँढे, वह आपको अनुरोध भेज सकता है।',
  'social.privacy.requests.friendsOfFriends': 'दोस्तों के दोस्त',
  'social.privacy.requests.friendsOfFriendsHelp': 'सिर्फ़ वे लोग जिनका आपके साथ कोई साझा दोस्त है।',
  'social.privacy.requests.nobody': 'कोई नहीं',
  'social.privacy.requests.nobodyHelp':
    'कोई आपको अनुरोध नहीं भेज सकता। आप ख़ुद अब भी अनुरोध भेज सकते हैं।',
  'social.privacy.moneyNote':
    'आप जो भी चुनें, दोस्त कभी आपके लेन-देन या बैलेंस नहीं देखते। बजट और लक्ष्य तभी साझा होते हैं, जब आप उन्हें साझा करते हैं।',
  'social.privacy.save': 'गोपनीयता सेटिंग सहेजें',
  'social.privacy.saved': 'गोपनीयता सेटिंग सहेजी गई',
  // संपर्कों से खोज (FRND-003)
  'social.contacts.title': 'अपने संपर्कों से दोस्त ढूँढें',
  'social.contacts.description':
    'देखें कि आपकी पता-पुस्तिका के कौन लोग Montra पर हैं और ढूँढे जाने के लिए सहमत हैं। आपके संपर्क कभी इस डिवाइस से बाहर नहीं जाते।',
  'social.contacts.how': 'यह कैसे काम करता है',
  'social.contacts.howHashed':
    'हर ईमेल पता और फ़ोन नंबर यहाँ आपके ब्राउज़र में एक फ़िंगरप्रिंट (SHA-256 हैश) में बदला जाता है। केवल फ़िंगरप्रिंट भेजे जाते हैं, कभी नाम, पते या नंबर नहीं।',
  'social.contacts.howStored':
    'Montra केवल आपके सत्यापित ईमेल और आपके दर्ज किए फ़ोन नंबर का एक कुंजीबद्ध फ़िंगरप्रिंट रखता है, ताकि जिनके पास ये हों वे आपको ढूँढ सकें। आपके भेजे फ़िंगरप्रिंट मिलाकर मिटा दिए जाते हैं; संपर्क सूची अपलोड या सुरक्षित नहीं की जाती, और केवल यह दर्ज होता है कि आपने कितने भेजे और कितने मिले।',
  'social.contacts.howTwoSided':
    'मिलान दोनों तरफ़ से और केवल उन लोगों के बीच होता है जिन्होंने इसे चालू किया: आप केवल सहमत लोगों को ढूँढते हैं, और केवल वे आपको ढूँढ सकते हैं।',
  'social.contacts.howWithdraw':
    'इसे कभी भी यहाँ या गोपनीयता और डेटा में बंद करें। आपके फ़िंगरप्रिंट तुरंत हटा दिए जाते हैं और दोनों दिशाओं में मिलान रुक जाता है।',
  'social.contacts.consentLabel':
    'संपर्कों से खोज चालू करें: मेरे सत्यापित ईमेल और मेरे फ़ोन नंबर को हैश करें ताकि जिनके पास ये हों वे मुझे ढूँढ सकें, और मुझे भी इसी तरह अपने संपर्क खोजने दें। मेरी पता-पुस्तिका से कुछ भी अपलोड या सुरक्षित नहीं किया जाता।',
  'social.contacts.consentOn': '{date} से चालू (संस्करण {version})',
  'social.contacts.consentOff':
    'बंद। संपर्कों से आपको नहीं ढूँढा जा सकता, और आप अपने संपर्क नहीं खोज सकते।',
  'social.contacts.turnedOn': 'संपर्कों से खोज चालू है',
  'social.contacts.turnedOnBody':
    'जिनके पास आपका ईमेल या फ़ोन नंबर है और जिन्होंने इसे चालू किया है, वे अब आपको ढूँढ सकते हैं।',
  'social.contacts.turnedOff': 'संपर्कों से खोज बंद है',
  'social.contacts.turnedOffBody':
    'आपके फ़िंगरप्रिंट हटा दिए गए। अब कोई आपको संपर्क से नहीं ढूँढ सकता।',
  'social.contacts.changeFailed': 'संपर्कों से खोज बदली नहीं जा सकी',
  'social.contacts.unavailable':
    'इस Montra सर्वर पर संपर्कों से खोज उपलब्ध नहीं है। यूज़रनेम से ढूँढा जाना अभी भी काम करता है।',
  'social.contacts.phone.title': 'आपका फ़ोन नंबर',
  'social.contacts.phone.label': 'फ़ोन नंबर',
  'social.contacts.phone.optional':
    'वैकल्पिक। इसे जोड़ें ताकि जिनके पास आपका नंबर है वे आपको ढूँढ सकें। Montra इसे सत्यापित नहीं करता और किसी को नहीं दिखाता; केवल इसका फ़िंगरप्रिंट उपयोग होता है।',
  'social.contacts.phone.help':
    'देश कोड के साथ, जैसे +91 98765 43210। बिना कोड के, आपके खाते का देश माना जाता है।',
  'social.contacts.phone.current': 'आपका नंबर {number} है।',
  'social.contacts.phone.none': 'कोई फ़ोन नंबर नहीं: आपको केवल ईमेल से ढूँढा जा सकता है।',
  'social.contacts.phone.save': 'नंबर सहेजें',
  'social.contacts.phone.remove': 'नंबर हटाएँ',
  'social.contacts.phone.saved': 'फ़ोन नंबर सहेजा गया',
  'social.contacts.phone.removed': 'फ़ोन नंबर हटाया गया',
  'social.contacts.phone.invalid':
    'देश कोड के साथ फ़ोन नंबर लिखें (+91 98765 43210), या 10 अंकों का भारतीय मोबाइल नंबर।',
  'social.contacts.findableBy': 'लोग आपको इनसे ढूँढ सकते हैं: {kinds}।',
  'social.contacts.findableByNone': 'अभी कोई आपको संपर्क से नहीं ढूँढ सकता।',
  'social.contacts.kind.email': 'ईमेल',
  'social.contacts.kind.phone': 'फ़ोन नंबर',
  'social.contacts.source.title': 'आपके संपर्क',
  'social.contacts.source.picker': 'अपने संपर्कों से चुनें',
  'social.contacts.source.pickerHelp':
    'आपके डिवाइस का संपर्क चयनकर्ता खोलता है। केवल आपके चुने ईमेल और नंबर पढ़े जाते हैं, और कुछ भी भेजने से पहले उन्हें हैश किया जाता है।',
  'social.contacts.source.pickerUnavailable':
    'आपके ब्राउज़र में संपर्क चयनकर्ता नहीं है (Android पर Chrome में है)। इसके बजाय ईमेल या नंबर पेस्ट करें, या CSV आयात करें।',
  'social.contacts.source.pasteLabel': 'ईमेल या फ़ोन नंबर',
  'social.contacts.source.pasteHelp':
    'हर पंक्ति में एक, या अल्पविराम से अलग। बिना देश कोड के नंबर {region} के नंबर माने जाते हैं।',
  'social.contacts.source.csv': 'CSV फ़ाइल आयात करें',
  'social.contacts.source.csvHelp':
    'संपर्कों का निर्यात (CSV)। इसे यहाँ आपके ब्राउज़र में पढ़ा जाता है; केवल मिले ईमेल और नंबरों के हैश भेजे जाते हैं।',
  'social.contacts.source.csvNone': 'उस फ़ाइल में कोई ईमेल पता या फ़ोन नंबर नहीं मिला।',
  'social.contacts.find': 'दोस्त ढूँढें',
  'social.contacts.finding': 'फ़िंगरप्रिंट मिलाए जा रहे हैं…',
  'social.contacts.needConsent': 'अपने संपर्क खोजने के लिए ऊपर संपर्कों से खोज चालू करें।',
  'social.contacts.nothingToSend': 'पहले कम से कम एक ईमेल पता या फ़ोन नंबर जोड़ें।',
  'social.contacts.skipped': {
    one: '{count} प्रविष्टि ईमेल या फ़ोन नंबर के रूप में पढ़ी नहीं जा सकी और छोड़ दी गई।',
    other: '{count} प्रविष्टियाँ ईमेल या फ़ोन नंबर के रूप में पढ़ी नहीं जा सकीं और छोड़ दी गईं।',
  },
  'social.contacts.capped': 'केवल पहले {max} संपर्क मिलाए गए। बाक़ी के साथ फिर चलाएँ।',
  'social.contacts.remaining': {
    one: 'आज आप इसे {count} बार और चला सकते हैं।',
    other: 'आज आप इसे {count} बार और चला सकते हैं।',
  },
  'social.contacts.sent': {
    one: '{count} फ़िंगरप्रिंट मिलाया गया।',
    other: '{count} फ़िंगरप्रिंट मिलाए गए।',
  },
  'social.contacts.results': 'लोग जिन्हें आप जानते होंगे',
  'social.contacts.matchedBy.email': 'ईमेल से मिला',
  'social.contacts.matchedBy.phone': 'फ़ोन नंबर से मिला',
  'social.contacts.none': 'इनमें से कोई संपर्क संपर्कों से खोज चालू करके Montra पर नहीं है।',
  'social.contacts.noneBody':
    'लोग यहाँ तभी दिखते हैं जब उन्होंने भी संपर्कों से खोज चालू की हो। आप उन्हें यूज़रनेम से अभी भी ढूँढ सकते हैं, या अपना साझा कर सकते हैं।',
  'social.contacts.foundAnnouncement': {
    one: '{count} व्यक्ति मिला जिसे आप जानते होंगे।',
    other: '{count} लोग मिले जिन्हें आप जानते होंगे।',
  },
  'social.contacts.error': 'आपके संपर्क खोजे नहीं जा सके',
  'social.contacts.rateLimited': 'आपने आज की 5 खोजें इस्तेमाल कर ली हैं। कल फिर कोशिश करें।',
  'social.contacts.consentRequiredError':
    'आपके खाते के लिए संपर्कों से खोज बंद है। पहले इसे चालू करें।',
  'social.contacts.notTold': 'जब तक आप अनुरोध न भेजें, किसी को नहीं बताया जाता कि वह मिला।',
} as const satisfies NamespaceTranslation<typeof en>;

export default messages;
