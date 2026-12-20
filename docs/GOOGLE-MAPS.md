# Feed shops from Google Maps (optional)

With a Google Maps key, Farm Manager lists feed and farm shops near your farm with their phone numbers,
star ratings, number of reviews and a few customer reviews:

- **Feed & stock › 📍 Feed shops near you** on the web, and **🏷️ Feed prices** on the phone (the phone
  asks the laptop, which holds the key).
- The weekly feed price check gives the list to your agent, which looks up what each shop stocks and its prices.

Without a key everything else works; the shop list just says it needs one.

## What it costs

The key uses Google's **Places API (New)**. Google needs a billing account (a card) on the project, and gives a
free monthly allowance; check the current figures on Google's pricing page. The app uses about one search
per kind of animal you keep (at most 4) each time the list is shown or the weekly check runs, and reuses the
result for an hour, so normal use is a few dozen searches a month. Set the limits below so it can never cost
more than you expect.

Google's terms don't allow apps to store this data, so the app keeps it only in memory for an hour and never
syncs it to the phone's database.

## Get a key

1. Go to <https://console.cloud.google.com> and sign in with your Google account.
2. **Create a project**: project picker at the top › **New project** › name it "Farm Manager" › **Create**,
   and select it.
3. **Billing**: ☰ › **Billing** › link a billing account to the project (create one with your card if asked).
4. **Turn on the API**: ☰ › **APIs & Services › Library** › search **Places API (New)** › open it › **Enable**.
   (Not the plain "Places API": that is the older one.)
5. **Create the key**: **APIs & Services › Credentials** › **+ Create credentials › API key**. Copy it.
6. **Restrict the key** (so a leaked key can do nothing else): on the key's page, under **API restrictions**
   choose **Restrict key** and tick only **Places API (New)** › **Save**.
7. **Cap the use**: **APIs & Services › Places API (New) › Quotas & system limits**, find the per-day request
   limit for Text Search and lower it to about **100 a day**.
8. **Budget alert**: ☰ › **Billing › Budgets & alerts** › **Create budget** for a small amount (e.g. ₹500 a
   month) with email alerts at 50% and 90%.

## Add it to Farm Manager

1. Open the file `.env` in the farm-manager folder (copy `.env.example` to `.env` if it isn't there) and put the
   key after the equals sign:

   ```
   FARM_GOOGLE_MAPS_KEY=your-key-here
   ```

   `.env` is in `.gitignore`, so it is never committed or pushed. Keep your other keys there too.
2. Restart Farm Manager (or the "Farm Manager - server and phone link" task). The log (`data\server.log`)
   says `Google Maps feed shops enabled`.

If the page says Google refused the key: check the API in step 4 is **Places API (New)**, billing is linked,
and the key's restriction includes it. Changes can take a few minutes to apply.
