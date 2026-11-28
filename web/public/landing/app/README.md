# App screenshots for the landing page

Real captures of the Montra Android app (Flutter, debug build of commit
`3e796db`) running on a Pixel 10 Pro emulator (1280 × 2856, API 37) against
the local dev API, signed in as the seeded demo account
`demo.asha@example.com` (see `backend/internal/seed`). Every name and amount
on screen is demo data (`Asha (demo)`, `Ravi (demo)`, `Meera (demo)`,
`Demo Bank`, `FreshMart`, …); no real person or account appears.

Captured 2026-11-14. The status bar is in Android's SystemUI demo mode
(clock 9:41, full battery, Wi‑Fi). The app followed the system theme (its
own theme preference stayed `system`); the Hindi captures were taken with
the account's `locale` preference set to `hi-IN`, then set back to `en-IN`.

Files are 390 px wide (390 × 870), 8-bit palette PNGs (256 colours,
max per-channel error ≤ 12/255, so visually identical to the RGB originals),
with no EXIF or location metadata (`sips -g all` shows only the sRGB
profile). The full-resolution originals are not committed.

## Files

Each screen exists as `<screen>-light.png` and `<screen>-dark.png`;
Home also as `home-light-hi.png` / `home-dark-hi.png` (Hindi).

| File | What it shows | Route |
| --- | --- | --- |
| `home-*` | Home dashboard, top: period chip, budget-alert banner ("4 budget alerts"), Plan ahead / Review your money shortcuts, Balances card (net worth, assets, owed), start of Cash flow | `/home` |
| `home-*-hi` | The same Home screen in Hindi | `/home` (locale `hi-IN`) |
| `home-planning-*` | Home scrolled to the planning cards: Budgets (Groceries over the limit) and Coming up (Electricity, Home internet bills) | `/home` |
| `home-goals-*` | Home scrolled to the Goals (Emergency fund) and Group balances (Demo Flat, "You are owed ₹583.66") cards | `/home` |
| `transactions-*` | Transactions tab, grouped by day, with a pending item | `/transactions` |
| `budget-*` | Budget detail "Groceries this month": meter at 133.7 %, over-the-limit badge, its 4 alerts, pace (expected by now, estimate, may go over by) | `/budgets/<id>` |
| `calendar-*` | Planning calendar for November 2026: two bills and a subscription renewal | `/calendar` |
| `bills-*` | Bills list (Electricity, Home internet; upcoming) | `/bills` |
| `group-balances-*` | Group "Demo Flat" balances: your balance, suggested payments, who owes whom (a settlement from Ravi is already recorded) | `/groups/<id>/balances` |
| `goals-*` | Goals list: Emergency fund, 16.7 % saved | `/goals` |
| `insight-*` | Savings insight detail "2 Entertainment subscriptions may overlap" with the savings estimate and how it is calculated | `/insights/<id>` |
| `insights-list-*` | Insights tab list (anomaly + savings insight) | `/insights` |
| `add-expense-*` | New expense form filled in (₹1250, Demo Bank, Food & dining, Spice Route, Demo UPI, "Dinner with friends") before saving; nothing was saved | `/transactions/new?type=expense` |
| `montra-flow.mp4` | 12 s screen recording (544 × 1216, ~1 MB): Home → Budgets → the Groceries budget detail, light theme | — |

The landing page maps its screen IDs to these names in
`web/src/features/marketing/landing/screens.ts`.

## How to regenerate

Prerequisites: the dev API on `:8080` with the demo seed loaded, an Android
emulator running (`adb devices` lists it), Flutter on the PATH.

1. Build and install the app pointing at the host API (the emulator reaches
   the host at `10.0.2.2`):

   ```sh
   cd mobile
   flutter build apk --debug --dart-define=API_BASE_URL=http://10.0.2.2:8080
   adb install -r -t build/app/outputs/flutter-apk/app-debug.apk
   adb shell pm clear app.montra.mobile    # start signed out (local data only)
   ```

2. Clean status bar:

   ```sh
   adb shell settings put global sysui_demo_allowed 1
   adb shell am broadcast -a com.android.systemui.demo -e command enter
   adb shell am broadcast -a com.android.systemui.demo -e command clock -e hhmm 0941
   adb shell am broadcast -a com.android.systemui.demo -e command battery -e level 100 -e plugged false
   adb shell am broadcast -a com.android.systemui.demo -e command network -e wifi show -e level 4
   adb shell am broadcast -a com.android.systemui.demo -e command network -e mobile hide
   adb shell am broadcast -a com.android.systemui.demo -e command notifications -e visible false
   ```

3. Launch the app and sign in as `demo.asha@example.com` with the seed
   password from `backend/internal/seed/seed.go` (tap "I already have an
   account", fill the form with `adb shell input text`, decline the Google
   Password Manager prompt with "Not now", then "Skip setup" if onboarding
   appears). `adb exec-out uiautomator dump /dev/tty` prints the Flutter
   semantics tree with bounds, which gives tap coordinates.

4. Open each screen by deep link (the activity is `singleTop`, so the
   running app just navigates; the explicit component bypasses the
   App Links path filter):

   ```sh
   adb shell am start -n app.montra.mobile/.MainActivity \
     -a android.intent.action.VIEW -d "https://montra.example/budgets/<id>"
   ```

   IDs come from the API (`GET /api/v1/budgets`, `/groups`, `/insights` with
   the demo bearer token). For `home-planning-*` / `home-goals-*` scroll
   with slow `adb shell input swipe` (≈600 ms so there is no fling) until
   the card is just under the sticky header. For `add-expense-*` open
   `/transactions/new?type=expense`, fill the fields through the pickers
   and do not tap Save.

5. Capture: `adb exec-out screencap -p > <screen>-light.png`. Switch theme
   with `adb shell cmd uimode night yes|no` (the app follows the system
   theme while its preference is `system`; the open form keeps its state,
   but the Home scroll position may reset). For Hindi,
   `PATCH /api/v1/me/preferences {"locale":"hi-IN"}` and restart the app
   (`am force-stop` + launch); set it back to `en-IN` afterwards.

6. Recording: `adb shell screenrecord --time-limit 14 --bit-rate 1000000
   --size 544x1216 /sdcard/montra-flow.mp4` while tapping through
   Home → Budgets → the budget, then `adb pull`.

7. Downscale and compress (no pngquant/oxipng needed):
   `sips --resampleWidth 390 -s format png in.png --out out.png`, then
   quantize to an 8-bit palette (any tool; the originals were quantized with
   a small pure-Python median-cut script, max error ≤ 12/255). Check
   `sips -g all` shows no EXIF/GPS fields.

8. Restore: `adb shell am broadcast -a com.android.systemui.demo -e command exit`,
   `adb shell settings put global sysui_demo_allowed 0`,
   `adb shell cmd uimode night no`, and the account's `locale` back to
   `en-IN`.
