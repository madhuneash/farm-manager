# Installing

All files are on the [releases page](https://github.com/madhuneash/farm-manager/releases/latest).

## Windows

1. Download `FarmManager-…-setup.exe` and open it. It installs for your Windows user only, so no administrator is needed.
2. If Windows shows **"Windows protected your PC"**, that is because the file isn't signed with a paid certificate, not because
   something was found in it. Check the download as shown below, then choose **More info → Run anyway**.
3. Open **Farm Manager** from the Start menu. It opens in your browser.
4. Make an account. It exists only on this computer.

Farm Manager keeps running in the background after you close the browser. **Stop Farm Manager** in the Start menu stops it.

**Without installing:** unzip `FarmManager-…-windows.zip` anywhere and open **Start Farm Manager**.

| | |
|---|---|
| Your data | `%LOCALAPPDATA%\Farm Manager\farm.db` |
| Back up | Choose **Stop Farm Manager**, then copy that folder somewhere safe |
| Update | Open the newer setup file. Your data stays. Update the phone too, so both keep syncing |
| Remove | Windows Settings, under Apps. Your data stays in the folder above until you delete it |

## Android

1. Download `FarmManager-….apk` on the phone and open it. Android asks once whether your browser may install apps: allow it.
   Play Protect may also say it doesn't know the app.
2. Open Farm Manager and start a farm, or pair it with your laptop.

It needs Android 9 or later on a 64-bit phone, which is nearly every phone from the last several years. It works on its own; the
laptop is optional.

A copy you built yourself is signed with a different key, so Android won't update it with this one. Pair it and let it sync first,
then remove it and install this one.

## Pairing the phone and the laptop

Pairing keeps both on the same records over your own Wi-Fi or [Tailscale](https://tailscale.com). Nothing passes through a server
of ours. The steps are in [PHONE-APP.md](PHONE-APP.md#first-start).

## Checking a download

`SHA256SUMS.txt` on the release page lists the fingerprint of each file. In PowerShell:

```powershell
Get-FileHash .\FarmManager-1.1.0-setup.exe
```

The result should match the line for that file. Letter case doesn't matter.

## Mac and Linux

There are no ready-made files yet. [Run it from source](RUNNING.md): it is one command once Go is installed.

## Turning on the AI

Everything except the AI pages works without it. See [AGENT.md](AGENT.md) for the three ways to connect a model, and
[RUNNING.md](RUNNING.md) for where the settings go.
