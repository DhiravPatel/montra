# `google-services.json` (Android push, MOB-005)

Mobile push uses Firebase Cloud Messaging. The Google services Gradle
plugin needs a `google-services.json` in this folder for every build, so
the repository ships a **placeholder**:

| File | Tracked | Purpose |
|---|---|---|
| `google-services.placeholder.json` | yes | Fake project `montra-placeholder`, fake keys. `build.gradle.kts` copies it to `google-services.json` when no real file is present, so debug builds, CI and the emulator journey build without the owner's credentials. |
| `google-services.json` | **no** (`.gitignore`) | The owner's real file from the Firebase console (Project settings → Your apps → Android app `app.montra.mobile` → Download). Drop it here; Gradle then leaves it alone. |

At runtime the app compares the configured Firebase project id with
`montra-placeholder` (`lib/core/push/push_messaging.dart`) and, with the
placeholder, never initialises messaging: Settings → Notifications says
"Phone notifications are not set up". The app also only initialises push
when built with `--dart-define=PUSH_ENABLED=true`, so a forgotten define
is just as honest.

Owner steps (docs/DEPLOYMENT.md §5.2):

1. Create the Firebase project, add the Android app `app.montra.mobile`
   (add the SHA-256 of the Play app-signing key and of the upload key).
2. Download `google-services.json` into this folder (never commit it; run
   `git check-ignore -v android/app/google-services.json` to confirm).
3. Build with `--dart-define=PUSH_ENABLED=true`.
4. Give the backend a service-account key for the same project
   (`FCM_PROJECT_ID`, `FCM_CREDENTIALS_FILE`).
