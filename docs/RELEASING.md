# Making a release

You need Windows, Go, [uv](https://docs.astral.sh/uv/), WiX Toolset 3.14 for the installer, and Android Studio with the SDK for the
phone app.

1. Raise `versionName` and `versionCode` in `android/app/build.gradle.kts`. Both apps use this version.
2. Add the changes to `CHANGELOG.md`, and commit.
3. Build the files:

   ```powershell
   .\scripts\release.ps1
   ```

   It runs the tests first and puts the setup, the zip, the APK and `SHA256SUMS.txt` in `dist\`. `-NoPhone` leaves the APK out.
4. Try them: install the setup over the last version, open it, and check the data is still there. Install the APK over the last one.
5. Tag the commit `v` plus the version, push the tag, and attach everything in `dist\` to a GitHub release.

## The Android signing key

Android accepts an update only when it is signed with the same key as the installed app. The key is read from
`%USERPROFILE%\.farm-manager-signing\` (`release.p12`, alias `farmmanager`, and `password.txt`). It is never in this repository. **Keep a
copy somewhere safe:** without it, nobody can update an installed app, only remove it and install a new one.

If you change the Go modules, run `uv run packaging/notices.py` to refresh `packaging/licences/THIRD-PARTY-NOTICES.txt`.
