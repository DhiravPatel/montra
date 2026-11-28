# `GoogleService-Info.plist` (iOS push, MOB-005)

iOS push goes through APNs, driven by Firebase Cloud Messaging. Firebase
reads `GoogleService-Info.plist` from the Runner bundle.

| File | Tracked | Purpose |
|---|---|---|
| `GoogleService-Info.placeholder.plist` | yes | Fake project `montra-placeholder`, fake keys. Copy it to `GoogleService-Info.plist` for a build without the owner's credentials; the app detects the placeholder project at runtime and does not initialise push. |
| `GoogleService-Info.plist` | **no** (`.gitignore`) | The owner's real file from the Firebase console (Project settings → Your apps → iOS app `app.montra.mobile` → Download). |

Xcode is not installed on the build machine, so the iOS project was **not**
changed here. Owner steps, in Xcode (docs/DEPLOYMENT.md §5.2):

1. Copy `GoogleService-Info.placeholder.plist` to `GoogleService-Info.plist`
   (or drop the real file) and add it to the Runner target
   (File → Add Files to "Runner", target membership Runner). Only the
   placeholder is tracked; the real file is ignored by git.
2. Runner target → Signing & Capabilities → **+ Push Notifications**, and
   **+ Background Modes → Remote notifications** (`Info.plist` already
   lists `remote-notification` under `UIBackgroundModes`;
   `Runner.entitlements` already carries `aps-environment`, next to the
   Associated Domains entry, which is unaffected).
3. Apple Developer → Keys → create an **APNs authentication key** (.p8),
   upload it with its Key ID and Team ID in the Firebase console
   (Project settings → Cloud Messaging → Apple app configuration).
4. Build with `--dart-define=PUSH_ENABLED=true`. `firebase_messaging`
   registers for remote notifications itself; `AppDelegate.swift` needs no
   change (method swizzling is on by default).
5. CocoaPods: `firebase_messaging 17` needs iOS 15 or later; set
   `platform :ios, '15.0'` in the generated `ios/Podfile`.
