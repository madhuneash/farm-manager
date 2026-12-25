# Farm Manager: the original design

> Written before the first line of code and kept as a record. Most of it is built, and some of it was done differently.
> For what the app does today, see [FEATURES.md](FEATURES.md).

## 1. What it is

A free, open-source app for small and mid-sized mixed farms. It tracks animals, breeding, health, and every
cost and sale, so the farmer knows head counts, what is due today, and whether each species is making money.

- **Public app**, released from a public GitHub repo. Anyone can sign up, or self-host with Docker.
- **Phone and web** from one codebase. Works **offline** on the phone and syncs later.
- Species covered at launch: cow, buffalo, goat, pig, horse, rabbit, chicken, duck, quail, edible fish,
  ornamental fish. Users can add custom species.

## 2. Users and roles

| Role | Can do |
|---|---|
| **Owner** | Everything: farm settings, users, money reports, delete/void records |
| **Manager** | Everything except farm settings and user management |
| **Worker** | Add daily entries (births, deaths, eggs, milk, feed used, treatments, expenses with receipt photo). Cannot see profit reports or delete anything |

- One account can own or join several farms. Owners invite workers by phone number or email.
- Every change is kept in an **audit log** (who, what, when). Records are voided, never deleted.
- **[DECIDE]** Should worker expenses need owner approval before they count in reports?

## 3. Location, currency and units

- At farm setup the user picks a **country** (and region). The app then sets defaults the user can change:
  - **Currency** (ISO 4217 from the country, e.g. India → INR, UK → GBP, Kenya → KES).
  - **Units**: metric by default; imperial option (lb, °F, gallons).
  - **Language** of the interface.
  - **Preloaded catalog**: common breeds, fish species and vaccine schedules for that country.
- Money is stored as **integer minor units + currency code** (e.g. `125050 INR` = ₹1,250.50). No floats.
- **[DECIDE]** Launch languages. Proposal: English, Tamil, Hindi; others added by community translation files.

## 4. Two tracking modes

| Mode | Used for | ID on |
|---|---|---|
| **Individual** | Cow, buffalo, goat, pig, horse, breeding rabbits, fish broodstock, roosters/drakes kept for breeding | Each animal |
| **Batch** | Chicken, duck, quail flocks, rabbit kits until weaned/selected, edible and ornamental fish lots | The group |

- A batch has a **live count** changed by events: hatched/stocked, died, culled, sold, moved, split, merged.
- Rabbit kits are a batch; when a kit is kept as a breeder it is **promoted** to an individual with its own ID.
- The mode is a setting on the species, so a user can switch (e.g. track goats as a herd batch).

## 5. Numbering system

Format: `SPECIES-YY-NNNN` for individuals, `SPECIES-YY-BNNN` for batches.

| Code | Species | Code | Species |
|---|---|---|---|
| COW | Cow | CHK | Chicken |
| BUF | Buffalo | DCK | Duck |
| GOT | Goat | QUL | Quail |
| PIG | Pig | FSE | Edible fish |
| HRS | Horse | FSO | Ornamental fish |
| RBT | Rabbit | (custom) | 3 letters chosen by user |

Locations: `SHD-01` (shed), `PEN-03`, `PND-02` (pond), `TNK-07` (tank), `CAG-12` (cage/hutch), `INC-01` (incubator).

- YY = year registered. Sequence restarts each year per species per farm.
- Born on farm → record links **dam** (mother) and **sire** (father) if known.
- The user may keep their **own tag number** (e.g. a government ear-tag ID) and a **nickname**; both are searchable.
- **QR label** printable for every animal, batch and location; scanning opens its profile.
- **Offline numbering**: each device reserves a block of numbers from the server while online (e.g. the next 20
  per species), so two phones offline at the same time never create the same ID.

## 6. Modules

### 6.1 Animal register
Add by purchase, birth, hatch or stocking. Fields: ID, species, breed, sex, date of birth or estimated age,
source, purchase price, location, status, photos (up to 6 per animal, batch or house plant, each at most 600 KB, stored in the database so they sync with the phone), notes.
Statuses: Active, Pregnant, Lactating, Dry, Sick, Quarantine, Sold, Died, Slaughtered, Given away.
**Head count** per species and per location is always derived from events, never typed in.

### 6.2 Breeding and birth cycle
Flow: heat seen → service (natural or AI, with sire or semen batch) → pregnancy check → due date → birth
(born alive, born dead, weights) → weaning.

Default cycle values (editable per farm):

| Species | Heat cycle | Gestation / incubation |
|---|---|---|
| Cow | ~21 d | ~283 d |
| Buffalo | ~21 d | ~310 d |
| Goat | ~21 d | ~150 d |
| Pig | ~21 d | ~114 d |
| Horse | ~21 d | ~340 d |
| Rabbit | induced ovulator | ~31 d |
| Chicken | n/a | 21 d incubation |
| Duck | n/a | 28 d (Muscovy ~35 d) |
| Quail | n/a | 17-18 d |
| Fish | season / induced | from species catalog (section 7) |

Features:
- Reminders: next heat, pregnancy check, due in 7 days, overdue, weaning, return to heat after birth.
- **Inbreeding warning** when the chosen sire is a parent, grandparent, sibling or half-sibling of the dam.
- Family tree view (3 generations).
- Breeding performance per female: birth interval, litter size, survival to weaning. Highlights poor breeders.

### 6.3 Poultry (chicken, duck, quail)
- Flock lifecycle: hatch/purchase → brooding → growing → laying or market → sold/culled.
- Purpose per flock: layer, broiler/meat, breeder, dual.
- Daily log: eggs collected (good/broken), deaths, feed used, water.
- Incubator batches: eggs set → candling (fertile %) → hatched (hatch %).
- Alert on a sudden drop in lay % or a spike in deaths (early sign of disease).

### 6.4 Fish: edible and ornamental kept separate
| | Edible | Ornamental |
|---|---|---|
| Goal | Weight and harvest | Variety, colour, size grade, live sale |
| Stages | Broodstock → spawn → fry → fingerling → grow-out → harvest | Broodstock pairs → spawn → fry → juvenile → graded → sold |
| Key data | Stocking density, sample weights, FCR, harvest kg, price per kg | Strain/variety, count per size grade, price per piece |
| Location | Ponds, cages | Tanks, aquariums, cement cisterns |

- The user **chooses species** from the catalog (section 7); stages, target values and alerts come from it.
- Polyculture: one pond can hold several species (e.g. catla:rohu:mrigal 4:3:3); each is its own batch.
- **Water quality log** per pond/tank: temperature, pH, dissolved oxygen, ammonia, nitrite. Alert when out of the
  species' range.
- Sampling: weigh a sample, app estimates total biomass, feed per day and FCR.
- Survival % between stages and at harvest.

### 6.5 Health and medicine
- Treatment, vaccination, deworming, vet visit: on one animal or a whole batch.
- **Vaccination plan** per species, country and state (`internal/catalog/vaccines.json`, every entry sourced): each animal's doses follow its date of birth,
  each batch's its hatch date (or start date). First dose, booster, repeat; seasonal campaigns fall in their months (state rules can move them).
  Reminders name the vaccine and the disease it prevents. Farms turn vaccines on or off and add their own.
- **Disease alerts**: outbreaks near the farm found by the local agent in official sources (every night at 02:00 by default, or on request),
  and signs of spread on the farm from a week's deaths and sick animals per species or batch. Each outbreak lists the animals not vaccinated against it.
- **Free camps and schemes**: the same nightly check finds free vaccination and health camps in the district and government schemes,
  subsidies, insurance, loans, training and free inputs that fit the farm's animals and crops. The phone shows the night's findings,
  with vaccines due, in one morning update from 6 am.
- **Withdrawal lock**: when a medicine has a withdrawal period, the animal/batch shows "Do not sell milk / eggs /
  meat until <date>", and sales entries for it show a warning.
- Mortality record with cause, for loss reports.

### 6.6 Money: setup cost, running cost, income, profit
**Setup (capital) costs** are kept apart from running costs:

| Setup category | Examples |
|---|---|
| Land preparation | Levelling, fencing, borewell |
| Housing | Cow shed, goat pen, poultry house, rabbit hutches |
| Ponds and tanks | Pond digging, lining, cement tanks, aquariums |
| Equipment | Incubator, aerator, pumps, milking machine, chaff cutter |
| Utilities | Electricity connection, water lines, solar |
| Initial livestock | First animals / fingerlings bought |

**Running costs**: feed, medicine, vet, labour, electricity, water, transport, repairs, insurance, other.
**Income**: milk, eggs, sale of animals, fish harvest, ornamental fish sales, manure, breeding fees, other.

Every entry is linked to one of: an **animal**, a **batch**, a **location**, a **species**, or the **whole farm**.
Shared costs are **split** automatically: by head count (default), by weight, or by a fixed % the owner sets.

Reports:
- Profit per species, per batch, per animal, per month and per year.
- **Total investment so far** and **payback**: how many months until income covers setup cost.
- Optional **depreciation** of setup items (straight-line over N years) so yearly profit is fair.
- Cost of production: cost per litre of milk, per egg, per kg of fish or meat.
- Export to PDF and Excel (for bank loans, subsidies, accountants).

### 6.7 Feed and stock
- Feed items with stock in/out. Purchase adds stock and cost; daily use reduces stock and charges the species/batch.
- Low-stock alert based on average daily use ("Layer mash lasts 4 more days").
- Same for medicines (with expiry dates).

### 6.8 Animal / batch profile (the "select any animal" screen)
Open by search (ID, own tag, nickname), list filter, or QR scan. Shows:
photo, ID, breed, age, location, status · parents and offspring · breeding history and pregnancy countdown ·
health and vaccines due · withdrawal lock · production (milk, eggs, weight gain) ·
**total spent on it vs income from it** · full timeline of events.

### 6.9 Dashboard
Head count cards per species · today's tasks · alerts · this month's income vs spend by species ·
investment vs payback.

## 7. Species catalog (how the fish and breed data works)

Live web search inside the app is unreliable: our test searches found the data scattered, inconsistent and
missing for some species (e.g. koi hatch times). So instead:

1. The repo ships a **catalog** of species as YAML files (`catalog/fish/*.yaml`, `catalog/livestock/*.yaml`).
2. **Every value has a source link** (FAO, ICAR, university and vet references) and a min/max range.
3. The farmer can **override any value** for their farm.
4. Anyone can add a species or correct a value by **pull request** (good for a public project).
5. **[DECIDE]** Later option: an "Add species" assistant that searches the web and proposes values with sources,
   which a maintainer checks before they go into the catalog.

Catalog fields for a fish species:

```yaml
id: nile_tilapia
name: Nile tilapia
scientific_name: Oreochromis niloticus
use: edible            # edible | ornamental
reproduction: mouthbrooder   # egg_scatterer | adhesive_eggs | bubble_nest | mouthbrooder | livebearer | induced
hatch_days: {min: 3, max: 5}
gestation_days: null   # livebearers only
temperature_c: {lethal_min: 11, optimal_min: 27, optimal_max: 32, lethal_max: 42}
ph: {min: 6.5, max: 8.5}
dissolved_oxygen_mg_l: {min: 5}
stages:
  - {name: fry, days: 30}
  - {name: fingerling, days: 30}
  - {name: grow_out, days: 120}
target_harvest_g: {min: 300, max: 500}
fcr: {min: 1.4, max: 1.8}
stocking_per_m3: {min: 2, max: 5}
sources:
  - https://www.fao.org/fishery/docs/CDrom/aquaculture/I1129m/file/en/en_niletilapia.htm
```

(Values above other than the FAO temperature limits are placeholders to be checked when the catalog is built.)

Starter fish list:
- **Edible**: rohu, catla, mrigal, common carp, grass carp, silver carp, Nile tilapia (GIFT), pangasius,
  murrel, magur/clarias catfish, rainbow trout, freshwater prawn.
- **Ornamental**: guppy, molly, platy, swordtail, goldfish, koi, betta, angelfish, gourami, oscar, discus.

## 7a. Crops and land

- **Land:** total area (shown in m², sq ft, cents, guntha, acres or hectares), location, main soil type and water source. Plots can't add up to more than the land.
- **Plots** (`PLT-01`…): area, crop (33 built in, or any named crop), variety, sowing date, status, fertilizer approach (organic / inorganic / mixed), watering method and soil, and the irrigation equipment (drippers and their flow, sprinkler rate) for run times.
- **Plan per plot** (`internal/advisor`, pure and tested):
  - Stage and harvest window from the crop's four FAO-56 stage lengths; fodder crops count regrowth cuts.
  - Irrigation schedule (`internal/advisor/irrigation.go`): a daily soil-water balance of the root zone (FAO-56, simplified) over the last 14 days and the 7-day forecast from [Open-Meteo](https://open-meteo.com).
    - The crop uses crop factor (Kc, by stage) × reference evaporation (ET0) a day. Rain of 2 mm or more refills the soil (80% counted); logged waterings refill it fully, or by the litres logged.
    - The root zone holds soil water capacity (sandy 80, loam 150, clay 190 mm per metre) × root depth (growing to the crop type's depth by the end of the development stage). Watering is due once the crop has used its safe share (FAO p, 0.35 for vegetables up to 0.55 for cereals, adjusted for the day's water use): every day or so for drip, at 70% of it for hand watering, at all of it for sprinklers and flooding. Each watering refills the root zone.
    - Rain: rain that fell since the last watering moves the next one back, and the plan says from when to when. A watering due on a day when at least 60% of it should come from likely rain (50% chance or more, today or tomorrow) is held back, unless the soil is nearly dry.
    - Time of day from the day's sunrise and sunset: early morning by default, finishing earlier on hot days (32 °C or more). Drip is split between dawn and late afternoon on very hot days (37 °C or more). Sprinklers run in the morning, or the late afternoon as a fallback, never at night, with a warning on windy days. Flooding moves to the evening on hot days.
    - Amount: litres = mm needed ÷ efficiency (drip 90%, sprinkler 75%, hand 70%, flood 60%) × area. Drip gets a run time from the plot's drippers and their flow, sprinklers from their rate (mm/h, typical 10), flooding a depth, hand watering 10-litre cans.
    - Flooded rice keeps 2–5 cm of standing water: daily top-ups of crop use plus what soaks away for the soil, skipped on days rain covers it. Rain-fed plots get no schedule, only a warning before the soil runs nearly dry.
    - Nothing logged: the plan starts from the last soaking rain if there was one, otherwise it assumes watering has gone as usual, and says it is estimated. Without a location, a typical ET0 of 5 mm/day is used and the plan says so.
    - The server refreshes every farm's forecast each hour, so reminders and the phone follow the weather without anyone opening a page. The phone app sends a notice each morning: which plots to water, when, and how much, and which to skip for rain.
  - Fertilizer: the crop's N-P₂O₅-K₂O need for the plot, split into a basal dose and top dressings. Inorganic uses DAP, urea and MOP. Organic uses compost, neem cake, rock phosphate, poultry litter and wood ash, preferring what the farm's own animals make. Mixed gives half the nitrogen from each. Doses logged as applied are marked done; past doses not logged show as missed.
  - Farm-made fertilizers: manure per animal per day (catalog) → monthly manure and N-P-K, how much of the crop's nitrogen it can cover, and which recipes this farm can make (compost, vermicompost, jeevamrutha, panchagavya, manure tea, poultry compost, fish amino acid, pond water, biogas slurry), with safety rules.
  - Care tips for the stage, heat, cold, frost, heavy rain and dry spells.
- **Work log:** watering, fertilizer, spray, weeding, sowing, harvest, observation, note. Costs and sales entered there become money entries linked to the plot; voiding the entry voids the money. Profit shows a row per crop with cost per kg.
- **Reminders:** fertilizer due, water today (with the time and litres), skip watering for rain, dry spell on rain-fed plots, harvest coming.
- **Local research agent (optional):** a manager can send a plot to an agent the server operator configures (`FARM_AGENT_URL`). It researches local advice on the web and answers in a fixed JSON format with sources. Only the country, region, location rounded to ~1 km, plot details, head counts, weather and the built-in plan are sent. A reference agent using Claude with web search is in `agent/`. See [AGENT.md](AGENT.md).

## 7b. House plants

For homes and small plant nurseries as well as farms. Choosing "House plants" at sign-up creates a place with no animals. The app then shows a plant-first menu (Dashboard, Plants, Money, Setup) and hides the animal pages.

- **Plant guide** (`internal/catalog/houseplants.json`, public at `GET /api/houseplant-catalog`): 35 indoor plants. Each has light, watering days for the growing and rest seasons, how to water, humidity, temperature, feed type and interval, soil, repotting, pet safety, propagation methods with weeks to root and to sale, common problems with causes and fixes, and tips. Searchable by common name, Latin name or other names, with filters (easy, pet-safe, low light, flowering, good to sell). Values are typical care-guide figures, not yet sourced.
- **My plants** (`HP-01`…): a guide plant or any named plant, with nickname, room, light where it stands, pot width, purpose (home, mother plant, for sale), and organic or shop-bought feed.
- **Care schedule** (`internal/plantcare`, pure and tested):
  - Season from the home's latitude: growing March–September in the north, the opposite in the south, "warm all year" within 23.5° of the equator. Without a location, from the country.
  - Watering interval = the guide's days for the season, about 12% shorter per step brighter than the plant wants, shorter in pots under 12 cm, longer in pots over 25 cm. Next watering = last logged watering + interval, always with "check the soil first".
  - Feeding only while growing, none in the rest season, and new plants wait a month. Organic and shop-bought options, with farm-made vermicompost when the farm has animals.
  - Repotting due date, warnings when the spot is too dark or too sunny, and humidity and pet-safety tips.
- **Care log:** watered (one tap, works offline), fed, repotted, pruned, pest treatment, note. A cost becomes a running cost for the plant; voiding the entry voids the money.
- **Propagation batches** (`PRP-01`…): from a mother plant or any plant, with method, started, rooted, lost, kept, stage (rooting, growing, ready, closed) and an estimated sale date from the guide. Only rooted plants can be sold. A sale records income (`plant_sale`) linked to the batch. Profit shows one "House plants & nursery" row.
- **Reminders:** check water, feed, repot, and batches that may be ready to sell.
- **Identify from a photo** (needs the local agent): the phone shrinks the photo to a 1280 px JPEG, which also removes EXIF and GPS data. The server checks it is a JPEG, PNG or WebP of at most 5 MB and passes it to the agent in memory without storing it. The agent answers with up to 3 likely species with confidence, visible health problems, and a care guide. The best match is linked to the built-in guide when it is there; otherwise the agent's care guide (cleaned and bounded) can be saved with the plant. Look-up by name works the same way without a photo.

## 8. Hardware (later phase, designed for now)
The data model includes **devices** and **sensor readings** from day one, so these can plug in later:
- Water sensors (temperature, pH, DO) on ESP32 boards sending readings over MQTT/HTTP.
- RFID ear-tag readers (scan to open profile or log an event).
- Bluetooth weighing scales (animal and fish sample weights).
- Incubator temperature/humidity monitors.
- Automatic feeders and aerators (on/off, schedules, low-DO trigger).

## 9. Technology

| Part | Choice | Reason |
|---|---|---|
| Backend API | **Go** (net/http router), REST + OpenAPI spec | Fast, simple to deploy, matches CV |
| Database | **PostgreSQL**; migrations with goose; queries with sqlc | Reliable, typed queries |
| App | **Flutter** (Android, iOS, web from one codebase) | Phone + web in one |
| Offline | SQLite on device (drift); outbox of changes synced to server | Poor signal on farms |
| Auth | Email or phone OTP + JWT; roles per farm | No passwords to forget |
| Files | Photos and receipts in S3-compatible storage | Cheap, swappable |
| Reports | Server-side PDF and XLSX | For banks and accountants |
| Delivery | Docker Compose for self-hosting; GitHub Actions CI | Easy for others to run |

**Sync rules**: every record gets a UUID made on the device. Records are mostly **events** (birth, death,
treatment, expense), which are append-only, so two devices rarely conflict. For editable fields (e.g. location,
nickname) the latest change wins and the older one is kept in the audit log.

## 10. Core data model (first cut)

```
account ─< farm_member >─ farm (country, currency, units, language)
farm ─< location (shed/pen/pond/tank/cage/incubator)
farm ─< species_config (catalog species + overrides, tracking mode, code)
farm ─< animal (individual: tag_id, species, breed, sex, dob, dam_id, sire_id, status, location)
farm ─< batch  (tag_id, species, purpose, stage, location, live_count)
event (append-only): id, farm, subject (animal|batch|location), type, date, data(json), created_by, device
   types: purchase, birth, hatch, stock, heat, service, preg_check, weaning, move, split, merge,
          treatment, vaccination, weigh, sample, production (milk/eggs), death, cull, sale, note
health_product (medicine/vaccine, withdrawal_days_milk/meat/eggs)
money_entry: id, farm, kind (setup|running|income), category, amount_minor, currency, date,
             link (animal|batch|location|species|farm), split_rule, receipt_photo, created_by
asset (setup item): money_entry_id, useful_life_years, depreciation
stock_item / stock_move (feed, medicine)
reminder (derived from events + catalog rules)
device / sensor_reading (later)
audit_log
```

## 11. Phases

| Phase | Scope | Done when |
|---|---|---|
| 0. Foundation | Repo, CI, Go API skeleton, Postgres, auth, farm setup with country → currency | A user can sign up and create a farm |
| 1. MVP | Register, numbering + QR, batches, head counts, setup/running costs, income, profile, dashboard | A farm can track all animals and see profit per species |
| 2. Breeding | Cycles, due dates, reminders, family tree, inbreeding check | Births are predicted and logged |
| 3. Health + stock | Treatments, vaccine calendar, withdrawal lock, feed/medicine stock | Alerts work for vaccines and low feed |
| 4. Fish | Catalog, stages, polyculture, water quality, sampling, grading | A pond/tank can be run from stocking to harvest |
| 5. Workers + offline | Roles, invites, offline sync, number blocks | Two phones offline merge correctly |
| 6. Reports | PDF/Excel, depreciation, payback, cost of production | Exportable reports |
| 7. Hardware | Sensor ingestion, RFID, scales | A sensor reading triggers an alert |

## 12. Open decisions
1. **[DECIDE]** Repo / app name (working name: `farm-manager`).
2. **[DECIDE]** Hosting for the public version (free tier such as Fly.io/Render, or a small paid VPS).
3. **[DECIDE]** Worker expenses need approval or not.
4. **[DECIDE]** Launch languages.
5. Licence: decided, MIT.
6. **[DECIDE]** AI "add species" assistant: yes later, or never.
