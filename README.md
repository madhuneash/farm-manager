# 🚜 Farm Manager

An open-source app for small and mid-size farms. It tracks **livestock, poultry and fish** in one place: every animal's ID and history, births and the breeding cycle, health and medicine, feed stock, water quality, and **money**, from setup costs through daily running costs to profit for each species.

It runs as a single Go binary with the web app built in. It works on a phone (you can install it to the home screen, and it keeps working without signal) and on a laptop.

## What it does

| | |
|---|---|
| 🐄 **Animals** | Cow, buffalo, goat, pig, horse, dog and rabbit are tracked one by one. Chicken, duck, quail and fish are tracked in batches. Rabbit litters start as a batch, and breeders can be promoted to their own ID. |
| 🔢 **IDs and QR labels** | Every animal gets an ID like `COW-26-0012`, every batch one like `CHK-26-B004`, and every place one like `PND-02`. Print a QR label and scan it to open the record. Add up to 6 photos to each animal, flock or plant to tell them apart. |
| 💞 **Breeding** | Records heat, mating/AI, pregnancy checks and births, with due dates and countdowns. Calves are created automatically with their mother and father. The family tree warns about inbreeding before you pair two animals. |
| 🥚 **Hatching** | Incubation batches, candling, hatch rate. Chicks move to brooding automatically. |
| 💉 **Vaccination plan** | Built-in schedules from official and university sources for India (with state timing, e.g. Tamil Nadu vaccinates against HS and BQ before the northeast monsoon), the UK and the US. Every animal and batch gets its doses from its date of birth or hatch: first dose, booster, then the repeat, each with the vaccine's name and the disease it prevents. Reminders group a herd ("FMD vaccine overdue for 3 cattle"), and one tap records a dose for all of them. Farms can turn vaccines on or off and add their vet's. A **withdrawal lock** warns when milk, eggs or meat can't be sold yet. |
| 🏠 **Sheds, ponds and planning a farm** | Give a shed its size and see how many animals it has room for, who lives there and what it cost. Starting out? Give the land in any shape by its sides (L-shaped, uneven, several pieces) and the animals you want, and get a drawn farm to scale with shed sizes and direction, feed, water and first steps, in 3D and on a photo of your own land |
| 🎁 **Free camps and schemes** | The same nightly check looks for free vaccination and animal health camps in the farm's district, and government schemes, subsidies, insurance, loans, training and free inputs that fit its animals and crops, with dates, deadlines, how to apply and sources. Each is stored once, marked with the day it was published, and told once in the morning update. |
| 🏷️ **Feed prices near you** | Once a week the local agent looks up feeds that suit each kind of animal on the farm: price per pack and per kg from sellers near the farm, buyers' ratings and what they say, and a monthly cost for your herd. Links are checked, unconfirmed prices are marked, and price changes show the old price. Choose one, or add it to your stock list with one tap. |
| 🛒 **Feed running out** | From your stock and the feed use you log (or the animals' usual amounts when nothing is logged), the app works out when each feed runs out. Three days before, it raises a red alert on the dashboard, in Today and as a phone notification, starts a price check at once, and adds the feed to buy and where: the one you chose, else the agent's pick, else the cheapest per kg. |
| 🚨 **Disease alerts** | The local agent checks government animal husbandry departments, WOAH reports, disease forecasts (such as ICAR-NIVEDI's NADRES in India) and reliable news for outbreaks in the farm's district and state, every night (or on request), so the alerts are waiting in the morning. Each alert has the day it was published, its sources, advice, and the animals not yet vaccinated against it, and is told only once. The app also watches your own records: a cluster of deaths or sick animals in a species or flock in a week raises a "possible spread" alert with what to do. |
| 🐟 **Fish** | Edible and ornamental fish are kept separate. Covers stages, sampling (average weight and biomass), and harvest. Water tests are checked against each species' range. |
| 📝 **Notes** | Write anything worth remembering on any animal, flock, hive, plot, house plant, compost bed, store or stock item. Shared with the team, on the phone and the laptop, and your assistant can look things up in them. |
| 🔔 **Reminders** | Write your own reminders on any animal, flock, hive, plot, house plant, compost bed or fodder store, or on the farm: "Replace the queen tomorrow at 7". Pick a day and an optional time, and repeat daily, weekly, monthly, yearly or every few days. They show on that page, on the dashboard when they are near, on a Reminders page with the history, and as a phone notice at their time with **Done** and **Tomorrow** buttons. Done, moved and cancelled ones stay in the history. Today's tasks shows only these, never alerts. Your assistant can read them and add new ones, and the team sees the same list. |
| 🌾 **Feed and stock** | A Feed tab on the phone and a Feed & stock page on the web: each feed's stock, days left and run-out date, a 30-day chart with the forecast, monthly cost from the last price paid, and how much each animal eats against the usual amount. Log what was used in kg or bags, for all the animals or one flock, and fill in missed days in one go. Use comes from what you log; with nothing logged it is worked out from the number of animals and their typical daily feed, and days with no log are taken off as probably used, marked "about". Also warns when stock is low or near expiry. |
| 📈 **Do better** | **Early warnings** when a flock's eggs, an animal's milk or a feed's use drops below its own usual, with what to check. **What earns most**: profit and the cost of an egg, litre or kg for each flock and animal, and which to breed from, watch or sell. **Best time to sell**: when a day's feed costs more than the weight, eggs or milk it adds. **Deaths** by age, shed, month and cause, with what they have in common. **Weather for your animals**: what to get ready before heat, heavy rain, cold or wind |
| 📊 **Weekly report** | Eggs, milk, feed, money and deaths against the week before: what went well, what cost more, and three things to do next |
| 🏷️ **Selling prices** | What you get for eggs, milk, animals and crops beside prices the local agent finds near the farm, each with its market, date and page |
| 📦 **Orders and dues** | Who ordered what and for when, part payments, and who still owes you. A delivered order's payments count as income |
| 👷 **Workers and wages** | Full, half and absent days, daily or monthly pay, advances, and what you owe each worker. Wages paid count as a running cost |
| 🎤 **Say what you did** | "Hill flock ate 5 kg today", in English, Tamil or Hindi, spoken or typed. The app shows what it understood, and nothing is saved until you agree |
| 💰 **Money** | Setup, running costs and income, with depreciation, payback and profit for each species. Shared costs are split by head count. Exports to CSV. The currency follows your country. |
| 🔄 **What to plant next** | For each plot, the crops that follow well what grew there, the ones to leave out, and why |
| 🌱 **Crops and land** | Enter your total land and split it into plots, shown on an animated land map. Each plot gets a plan for its crop: growth stage and harvest window, an automatic irrigation schedule from your local weather (rain since the last watering pushes the next one back, likely rain in the forecast holds it, hot days bring it forward; each watering gets a time of day from sunrise and sunset and an amount for drip, sprinkler, flood or hand watering, with run times), and a fertilizer schedule you can switch between organic, inorganic and mixed. Covers 33 crops, plus any crop you name. |
| ♻️ **Fertilizer from your animals** | Works out how much manure your herd makes and how much nitrogen it could supply, then lists what you can make from it: compost, vermicompost, jeevamrutha, panchagavya, fish amino acid, pond water and more, with steps and safety notes. |
| 🪴 **House plants** | For homes and small nurseries as well as farms. A care guide for 35 popular indoor plants (light, watering, humidity, feeding, soil, repotting, pet safety, propagation, common problems), searchable by any common name. Your own plants get a schedule that follows the season, the light where they stand and the pot size, with one-tap "Watered" and reminders. Propagation batches track cuttings from mother plants through rooting to sale, and sales go to the money report. Choose "House plants" at sign-up to get a plant-first app with no animals. |
| 🩺 **Ask for help** | On an animal, a flock, every animal of a kind, a plot, all crops, a hive or a house plant: describe a disease or pest or add up to 3 photos, and the AI helper finds the likely causes and the organic and inorganic remedies, with amounts, waiting times and the web pages they come from. Pl@ntNet looks at crop photos first. [Small disease models](recogniser/README.md) can also look at the photos, on your own computer. Answers stay on the record. |
| 📷 **Identify a plant from a photo** | Take or pick a photo and get the likely species with confidence, any visible health problems, and the full care guide. Plants not in the guide get a care guide from the agent that can be saved with the plant. The photo is shrunk and its location data removed on the phone, and it isn't stored. Needs the local agent. |
| 🤖 **Local research agent (optional)** | Send a plot to an agent that searches the web for advice that fits your area and season, with sources. Plants can also be identified from a photo or looked up by name, and the farm's area is checked for disease outbreaks. It can be your own model on your own computer (any OpenAI-compatible API, e.g. llama.cpp, Ollama or a personal assistant with web search: free), or the included reference agent using Claude (paid per request). Sources are opened and checked before an alert is shown. See [docs/AGENT.md](docs/AGENT.md). |
| 🌱 **Idea: free AI on the phone (not built)** | A possible future option: a small Ternary Bonsai model running on the phone, with no internet bill, for disease and vaccination details only. The app would fetch a fixed list of official pages when you press Check now, and the model would organise them. It couldn't identify photos or search the web. See [docs/BONSAI.md](docs/BONSAI.md). |
| 💬 **Ask your own assistant (optional)** | Tools for a personal AI assistant (MCP), so you can ask "which goats are due this month?" or "what did feed cost last month?" and get answers from your records, or say "remind me to add fertilizer to the tomato plot tomorrow". It can add reminders and change nothing else. Token-protected, this computer only, audited. See [docs/ASSISTANT.md](docs/ASSISTANT.md). |
| 📱 **Android app** | Keeps its own full copy of your farms on the phone and works with no signal. Pair it with the laptop and both sync over your Wi-Fi or Tailscale (TLS, pinned certificate), so each has everything; no cloud server. Today, animals, milk and eggs, house plants and crops in a native app, plus every feature through the engine on the phone. A + button on every tab for eggs, milk, a death, feed used or an expense; milk and egg charts with a warning when production drops; photos on each animal, flock and plant; QR labels to print and scan; an offline badge when the laptop is out of reach; English, Tamil and Hindi. See [docs/PHONE-APP.md](docs/PHONE-APP.md). |
| 🤝 **Buyers** | Record each buyer's name, phone and email with a sale. The Money page lists every buyer with what they bought; on the phone, a sold animal's page has Call and Email buttons; your assistant can look buyers up. |
| 🎨 **Looks to choose from** | On the web: the animated farm scene, or a plain Professional look with no animation (the toggle at the top). On the phone: navy and silver, the farm scene, or a slideshow of your own animals, each in dark or daylight (Settings, under Look). |
| 👥 **Team** | Owner, manager and worker roles. Workers can log daily entries but can't see profit. Every change is in an activity log. Animals that leave the farm (sold, died, given away or removed from the list) keep their full history under Past animals; nothing is deleted. |
| 🌅 **Animated farm scene** | The background follows your local time: day, dusk or night. You can also pick a time yourself. If the device asks for less motion, the animation stops. |

## Run it

You need [Go 1.26+](https://go.dev/dl/).

```sh
go run ./cmd/farm-manager            # http://localhost:8080
```

Keys (Google Maps, Pl@ntNet, your local model, Claude) go in a `.env` file in this folder: copy `.env.example` to
`.env` and fill in what you use. `.env` is in `.gitignore`, so keys are never committed.

| Flag | Env var | Default | |
|---|---|---|---|
| `-addr` | `FARM_ADDR` | `:8080` | Listen address |
| `-db` | `FARM_DB` | `farm.db` | SQLite file |
| `-secure-cookies` | `FARM_SECURE_COOKIES=1` | off | Turn on when behind HTTPS |
| `-dev-web` | | | Serve `web/static` from disk while editing the front end |
| `-agent-url` | `FARM_AGENT_URL` | | Local research agent, e.g. `http://127.0.0.1:8090` ([docs/AGENT.md](docs/AGENT.md)) |
| `-assistant-listen` | `FARM_ASSISTANT_LISTEN` | `wsl` on Windows, else `local` | Where the assistant tools listen when `assistant-token.txt` exists: `wsl`, `local` or `off` ([docs/ASSISTANT.md](docs/ASSISTANT.md)) |
| | `FARM_AGENT_TOKEN` | | Shared secret sent to the agent |
| `-nightly-check` | `FARM_NIGHTLY_CHECK` | `02:00` | When the agent checks each night for outbreaks, free camps and schemes, and each week for feed prices (this computer's time); `off` = only on request |
| `-local-model` | `FARM_LOCAL_MODEL_URL` | | Your own model's OpenAI-compatible API instead of an agent, e.g. `http://127.0.0.1:8642/v1` |
| | `FARM_LOCAL_MODEL_KEY` / `_FILE` | | Its key, or a file holding it |
| | `FARM_LOCAL_MODEL` | first listed | Model name |
| `-no-weather` | `FARM_WEATHER=off` | on | Turn off weather lookups ([Open-Meteo](https://open-meteo.com), no key needed) |

Back up the farm by copying the `.db` file.

## Tests

```sh
go vet ./... && go test ./...
```

## How it is built

- **Go** standard library HTTP server, **SQLite** (pure Go, no C compiler needed), with migrations embedded.
- **Money** is stored as whole minor units (paise, pence, cents) together with its currency code. It never uses floating point.
- **Events** are append-only. A wrong entry is voided with a reason, and voiding undoes what the entry changed.
- **Front end:** plain JavaScript modules with no build step. Text is never inserted as HTML. There's a strict Content Security Policy, and a CSRF header is required on every change.
- **Offline:** a service worker caches the app. Entries made without signal wait in an outbox and are sent later. Each entry has an ID the app makes itself, so sending twice never saves twice.

See [docs/SPEC.md](docs/SPEC.md) for the full design.

## Species catalog

[`internal/catalog/crops.json`](internal/catalog/crops.json) holds crop stages, crop water factors (FAO-56) and fertilizer needs, and [`internal/catalog/manure.json`](internal/catalog/manure.json) holds manure output per animal and the farm-made fertilizer recipes. Crop values are typical figures marked "please verify" until a source is added.

[`internal/catalog/houseplants.json`](internal/catalog/houseplants.json) holds the indoor plant guide, with typical values from common care guides (not yet sourced).

[`internal/catalog/vaccines.json`](internal/catalog/vaccines.json) holds the vaccination schedules by country, with state rules, and a source link on every vaccine. Entries where sources disagree on the exact age or interval are marked unverified. The farm's vet and the vaccine label decide; schedules for more countries are welcome as pull requests with official sources.

[`internal/catalog/species.json`](internal/catalog/species.json) holds default values for each species: gestation, heat cycle, incubation, water ranges and growth stages. Values with a source are marked verified. Farms can override any value. Corrections with a source link are welcome as pull requests.

## Licence

The code is under the MIT licence. The species catalog is under CC BY 4.0.
