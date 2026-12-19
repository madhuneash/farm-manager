# Phone app (Android)

The phone keeps its **own full copy** of your farms. Farm Manager runs on the phone itself (the same engine
as on the laptop, built for Android and packed inside the app), with its own database. It works with no
signal and no laptop. Pair it with Farm Manager on your laptop, and the two sync whenever they can reach
each other, so both always have everything. Nothing goes through the internet or any server of ours.

```
 Phone (own database)  ⇄  sync over your Wi-Fi or Tailscale, TLS  ⇄  Laptop (own database)
```

## What it does

| Tab | |
|---|---|
| 🏡 Today | Head counts per species, today's tasks and reminders, and (for owners and managers) money for the last 12 months |
| 🐄 Animals | Find an animal by ID tag, ear tag or name; its full record: parents, status, withdrawal periods, what it cost and earned, offspring and history. Record milk for a cow, buffalo or goat in one step. Flocks and fish batches, with eggs collected for poultry |
| 🪴 Plants | House plants with when to water and feed, one-tap **Watered**, and propagation batches |
| 🌾 Crops | Plots with day of crop, stage, harvest window, today's irrigation (water now with the time and litres, skip for rain, or the next date) with one-tap **Watered**, and fertilizer doses due |
| 🔔 | Each morning from 5 am, a notice with the plots to water today, when and how much, and the ones to skip because rain is coming. The phone checks the forecast itself, so it works without the laptop (Android asks once for permission to show notifications) |
| 💉 | Vaccines due this week or overdue, each morning from 6 am, with the disease each one prevents. A new disease alert (an outbreak near the farm, synced from the laptop's daily check, or signs of spread in your own records) is shown as soon as the phone sees it |
| 💻 | Laptop sync: when it last synced, **Sync now**, pair or unpair; and **All features**, the full Farm Manager (breeding, health, money, stock, fish, team) running on the phone |

## First start

- **Pair with my laptop:** brings your farms from the laptop. On the laptop open **Farm setup → 📱 Phones →
  Pair a phone**. Type one of the addresses it shows into the phone, check the long fingerprint on the
  phone matches the laptop's screen, then type the 8-digit code. The phone signs in as your laptop account.
- **Start on this phone only:** make your account and farm on the phone. Pair later if you like; the
  farms then merge.

## How syncing works

- The phone syncs when the app opens or comes back to the screen, when you tap ↻ or **Sync now**, and in the
  background about every 15 minutes (Android's shortest interval) while it has a network. If the laptop is
  off or away, it simply tries again later.
- Every change is recorded with when and where it was made. Both sides send what the other hasn't seen.
- **Same record changed on both:** the later change wins.
- **New animals on both with the same number** (both made GOT-26-0002 while apart): the laptop keeps its
  own, and the phone's is renumbered to the next free number (GOT-26-0003). The phone shows which.
- **Flock and fish-batch counts** are worked out from the events, so losses logged on the phone and on the
  laptop both count.
- **Removals** travel too.
- The phone gets the farms where your account is **owner or manager**. Farms where you are only a worker
  stay on the laptop.

## Security

- The phone and laptop talk over TLS 1.3. The laptop makes its own certificate; the phone pins it by the
  fingerprint you checked while pairing, so nothing else can pretend to be your laptop.
- The pairing code works once, for 10 minutes, with 5 tries. The phone then holds a token that the laptop
  stores only as a hash. Forget a phone on the laptop and its token stops working at once.
- The laptop's phone link answers only home-network, loopback and Tailscale addresses.
- On the phone, the engine listens only on 127.0.0.1, and its own routes need a token kept in the app's
  private files. The database and token are left out of phone backups.
- No analytics, no ads. Permissions: internet and network state, to reach the engine and your laptop.

## Laptop setup

The phone link is on by default at port **8445** (`-link :8445`, or `FARM_LINK`; `-link off` turns it off).
The certificate is in `link-cert.pem` and `link-key.pem` next to the database: keep them with the database
if you move it, or phones will have to pair again.

Windows asks for, or blocks, incoming connections. Allow Farm Manager for **private** networks only. In an
administrator PowerShell:

```powershell
New-NetFirewallRule -DisplayName "Farm Manager phone link" -Direction Inbound -Protocol TCP -LocalPort 8445 -Profile Private -Action Allow
```

Make sure your home Wi-Fi is set as a **private** network in Windows settings. Away from home, put the
laptop and phone on Tailscale and pair with the laptop's Tailscale address.

**Phone on a USB cable (testing):** with USB debugging on, run `adb reverse tcp:8445 tcp:8445` and pair with
the address `127.0.0.1`. Nothing is opened on the network; the tunnel ends when the cable is unplugged.

## Build

You need Android Studio (it brings the SDK and Java) and Go. Open the `android` folder once so it writes
`android\local.properties`, then:

```powershell
$env:JAVA_HOME = "$env:ProgramFiles\Android\Android Studio\jbr"
cd android
.\gradlew.bat testDebugUnitTest assembleRelease
```

The build first compiles the engine for Android (`GOOS=android GOARCH=arm64`) into
`app\src\main\jniLibs\arm64-v8a\libfarmengine.so`. Set `GO` if Go isn't in its usual place. The app runs on
arm64 phones (nearly all phones from the last several years). It doesn't run on the x86_64 emulator.

The app is `android\app\build\outputs\apk\release\app-release.apk`. Without your own key it is signed
with Android Studio's debug key, which is fine for your own phone. To keep updating it from another
computer, make a key in `%USERPROFILE%\.farm-manager-signing\release.p12` (alias `farmmanager`) with its
password in `password.txt` next to it; the build finds it.

```powershell
& "$env:LOCALAPPDATA\Android\Sdk\platform-tools\adb.exe" install -r android\app\build\outputs\apk\release\app-release.apk
```

Back on the phone closes the laptop page or an open animal, then returns to Today, and only then leaves the app.
