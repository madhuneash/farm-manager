# Phone app (Android, early version)

The web app already installs to a phone's home screen and works offline. The Android app in `android/` is
a native app for the jobs done most often in the field. It talks to your Farm Manager server through the
same API the web app uses, so everything stays on your server.

## What it does (version 0.1)

| Tab | |
|---|---|
| 🏡 Today | Head counts per species, today's tasks and reminders, and (for owners and managers) money for the last 12 months |
| 🐄 Animals | Find an animal by ID tag, ear tag or name; its full record: parents, status, withdrawal periods, what it cost and earned, offspring and history. Record milk for a cow, buffalo or goat in one step. Flocks and fish batches, with eggs collected for poultry |
| 🪴 Plants | House plants with when to water and feed, one-tap **Watered**, and propagation batches |
| 🌾 Crops | Plots with day of crop, stage, harvest window, next watering with litres, and fertilizer doses due |

Adding animals, money, plots and everything else is still done in the web app. A farm with several
members works as in the web app: a worker sees no money.

## Privacy and security

- Your password goes only to your server and is never saved. The app keeps the session the server gives it
  (30 days), encrypted with a key in the phone's hardware keystore.
- Plain `http://` is accepted only for addresses on your own network (192.168.x.x, 10.x.x.x, 172.16-31.x.x,
  `*.local`, Tailscale's 100.64-127.x.x). Anything on the internet must be `https://`.
- No analytics, no ads, no other permissions than internet. Nothing is in phone backups.

## Build

You need Android Studio (it brings the SDK and Java). Open the `android` folder once so it writes
`android\local.properties`, then:

```powershell
$env:JAVA_HOME = "$env:ProgramFiles\Android\Android Studio\jbr"
cd android
.\gradlew.bat testDebugUnitTest assembleRelease
```

The app is `android\app\build\outputs\apk\release\app-release.apk`. Without your own key it is signed
with Android Studio's debug key, which is fine for your own phone. To keep updating it from another
computer, make a key in `%USERPROFILE%\.farm-manager-signing\release.p12` (alias `farmmanager`) with its
password in `password.txt` next to it; the build finds it.

## Install and connect

```powershell
& "$env:LOCALAPPDATA\Android\Sdk\platform-tools\adb.exe" install -r android\app\build\outputs\apk\release\app-release.apk
```

The phone must reach the server:

- **At home:** start Farm Manager listening on the network, e.g. `farm-manager -addr 0.0.0.0:8080`, allow it
  through the computer's firewall for **private** networks only, and sign in with
  `http://<computer's address>:8080`.
- **Anywhere:** put both on Tailscale and use the computer's Tailscale address, or host Farm Manager
  behind HTTPS.
- **Emulator:** `http://10.0.2.2:8080` reaches the computer it runs on.
- **Phone on a USB cable (testing):** with USB debugging on, run
  `adb reverse tcp:8080 tcp:8080` and sign in with `http://localhost:8080`. Nothing is opened on the
  network or the firewall; the tunnel ends when the cable is unplugged.

Back on the phone closes an open animal, then returns to Today, and only then leaves the app.
