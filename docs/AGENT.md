# Local research agent

Farm Manager plans crops on its own: crop stages, watering from the local forecast, and organic or chemical fertilizer schedules, plus fertilizers you can make from your animals. Those built-in values are typical textbook figures.

For advice that fits **your area and this season**, the server can pass a plot to a *local agent*: a separate program that researches on the web and answers in a fixed JSON format. The app shows the answer, with its sources, on the plot's page.

The same agent can identify house plants from a photo, and watch for animal disease outbreaks near the farm (see the end of this page).

The agent is optional. Without one, the "Ask the agent" card and the Identify tab explain how to set it up, and everything else still works.

## What is sent

When a manager presses **Ask the agent**, the server sends:

- the farm's country, region, units and currency;
- the land's location **rounded to about 1 km**;
- the soil type and water source;
- the plot's crop, variety, area, sowing date, stage, irrigation and fertilizer approach;
- animal **head counts** per species (no tags or names);
- the 7-day weather summary;
- the app's built-in plan;
- the question typed in, if any.

No names, emails or farm names are sent for advice. ("Ask your farm" below is different: it sends the records it looks up.) Only whoever runs the server can choose which agent is used (`FARM_LOCAL_MODEL_URL` or `FARM_AGENT_URL`), so users can't make the server call other addresses.

## Option 1: your own model (free, nothing leaves your computer but the searches)

Point Farm Manager at any model you run yourself that serves an **OpenAI-compatible chat API** (`POST /v1/chat/completions`): llama.cpp's `llama-server`, Ollama, vLLM, LM Studio, or a personal assistant that serves that API. Nothing is billed per request.

```sh
FARM_LOCAL_MODEL_URL=http://127.0.0.1:8642/v1 \
FARM_LOCAL_MODEL_KEY_FILE=data/model-key.txt \
./farm-manager
```

| Setting | Meaning |
|---|---|
| `FARM_LOCAL_MODEL_URL` (or `-local-model`) | The API's base, ending in `/v1` |
| `FARM_LOCAL_MODEL_KEY` or `FARM_LOCAL_MODEL_KEY_FILE` | Its key, if it needs one (a file keeps the key out of the environment) |
| `FARM_LOCAL_MODEL` | Model name; empty uses the first one the server lists |
| `FARM_SEARCH_URL` | A private SearXNG with JSON answers turned on, e.g. `http://127.0.0.1:8888`. Farm Manager then does the searching and reading itself (recommended) |
| `FARM_LOCAL_MODEL_TIMEOUT` | How long one request may take (default `45m`) |

**Web search.** The outbreak watch and crop advice need fresh facts, so the model must be able to search the web. The safest way is a **plain model and `FARM_SEARCH_URL`**: see [Hostile web pages](#hostile-web-pages). An *agent* that serves the chat API with its own search and page-reading tools also works (for example a Hermes agent using a private SearXNG), but give it no other tools. A plain model server without tools still answers, but only from what it already knows, and its sources will mostly fail the check below.

**Sources are checked.** A local model can't be trusted to quote its sources faithfully, so Farm Manager opens every link it gives. A page that doesn't load, or doesn't mention the disease or crop, is dropped; an outbreak alert left with no working source is dropped too. PDF circulars only need to open. Links to private or home-network addresses are never opened.

### Hostile web pages

Anyone can write a web page, and a page can hold text meant to steer the AI that reads it ("prompt injection"). With `FARM_SEARCH_URL`:

- the model gets two tools, a search and a page reader, and nothing else: no records beyond the question, no money, no memory;
- only pages the search found can be opened, and only public ones, so a page can't make it send anything anywhere;
- hidden text, scripts and lines that give an AI orders are taken out before it reads the page;
- a source counts only if it was really opened, so nothing is opened on the model's word.

An agent with tools of its own (mail, money, memory) has none of these limits. A model can still be misled by a page that is simply wrong,
so check a dose with a vet and the label.

**Photos.** Plant identification sends the photo as an image; the model must be able to read pictures. If it can't, the app says so and you can type the plant's name instead.

**Speed.** A local model is slower: an outbreak check can take 15–40 minutes on a home computer, longer when memory is short. The model is asked to keep to 5 searches and 4 pages. Requests may run for up to 45 minutes (`FARM_LOCAL_MODEL_TIMEOUT`). The nightly check runs at `FARM_NIGHTLY_CHECK` (default `02:00`, this computer's time; `off` for only when someone presses **Check now**), so a slow model has the whole night. A computer that slept through it runs the check when it wakes.

## Option 2: your own Claude, OpenAI or Gemini key, built in (paid per request)

Farm Manager can ask a cloud AI directly, with no separate agent program. It searches the web, reads pages and looks at
photos, so it does everything a local model does: disease and scheme checks, crop advice and details, what a crop is sold
as, feed and selling prices, "Ask for help" with photos, naming plants, finding an animal's head in a photo, and "Ask your
farm". The prompts and source checks are the same as for a local model. Each request is billed to your account at the service
you choose; a night's check is two or three requests.

| Service | `FARM_AI_PROVIDER` | Where to get a key |
|---|---|---|
| Claude | `claude` | console.anthropic.com |
| OpenAI | `openai` | platform.openai.com |
| Gemini | `gemini` | aistudio.google.com |

- **On the phone:** Settings, under Assistant: choose the service, paste the key and press **Check and save**. Then pick a
  model, or leave it on Recommended. Keys are encrypted with the phone's keystore, never synced or backed up, and each is
  only sent to its own service. The same page turns the overnight check on or off and sets a monthly limit on requests.
- **A key only for product photos:** the phone's **Key for cutting out photos** is separate. It is sent over the paired link to the laptop, which
  does the cutting, and is kept there encrypted ([details](../recogniser/README.md#cutting-out-products)).
- **On a laptop:** in `.env`, set `FARM_AI_PROVIDER` and `FARM_AI_KEY` (or `FARM_AI_KEY_FILE` with the path to a file holding
  it). Optional: `FARM_AI_MODEL`, and `FARM_AI_MONTHLY_LIMIT` (requests a month, counted in `ai-usage.json` next to the
  database). The older names `FARM_CLAUDE_KEY`, `FARM_CLAUDE_MODEL` and `FARM_CLAUDE_MONTHLY_LIMIT` still work.
- **Choosing a model:** it must be able to search the web and see photos. Small, cheap models may refuse one or the other.
- **Claude:** if Anthropic's safety checks decline a request, it is retried on a suitable fallback model.
- **Gemini:** on the free plan Google may use what you send to improve its products. Google's terms for answers based on its
  search also ask apps to show Google's search suggestions beside them, and limit storing those answers. Farm Manager doesn't
  show the suggestions and does keep answers, so read the terms before you choose Gemini.

Use one of a cloud key, a local model or an agent URL, not more than one.

## Ask your farm

**Ask your farm** answers questions from the farm's own records, such as "how much feed is left?", in the language you ask in.
It uses the same read-only tools as [the assistant connection](ASSISTANT.md), as the person who is signed in, so a worker's
questions never bring up money. The one thing it can change is to add reminders, up to three for one question, and the app shows each
from what was saved. Tell it something you did ("Lakshmi gave 8 litres this morning") and it fills in the entry; a button
opens it for you to check and save. It never saves an entry itself. The conversation isn't stored.

It is answered by your cloud key, or by the bare model in `FARM_SHOP_CHAT_URL`. An agent set as the local model isn't used,
because it has tools and memories of its own. A phone without a key asks the paired laptop. One question can take several
paid requests, one for each round of look-ups. What it looks up, including names and notes, is sent to the model you use.

For a free option on the phone that is only an idea so far, see [BONSAI.md](BONSAI.md).

## Option 3: the reference agent (Claude, paid per request)

The `agent/` folder holds a small Go program that uses Claude (`claude-opus-5-5`) with web search.

```sh
cd agent
ant auth login            # or set ANTHROPIC_API_KEY
go run .                  # listens on 127.0.0.1:8090
```

Each request is billed to the Claude account it signs in with (web search is charged per search on top of tokens). Then start Farm Manager pointing at it:

```sh
FARM_AGENT_URL=http://127.0.0.1:8090 ./farm-manager
```

If the agent runs on another machine, set the same secret on both sides: `FARM_AGENT_TOKEN=<long random string>`. The agent refuses to listen beyond this computer without a token.

Notes:

- Each request runs up to 8 web searches and usually takes one to three minutes. API usage is billed to the account the agent signs in with.
- **Refusal fallbacks are on.** If a safety classifier declines a request, the API serves it on another suitable model instead of failing (`fallbacks: "default"`).
- The agent keeps only sources that its web searches actually returned, so it can't make up links.
- At most two agent requests run at once, and one per plot.

## Writing your own agent

Any program can be the agent, in any language and with any model (a local LLM, a rules engine, a person answering by hand). It needs one endpoint:

`POST /v1/advice`, with `Authorization: Bearer <token>` when a token is set.

Request body (abridged):

```json
{
  "question": "Leaves are curling, what could it be?",
  "today": "2026-12-18",
  "farm": { "country": "IN", "region": "Tamil Nadu", "latitude": 11.02, "longitude": 76.96, "units": "metric", "currency": "INR", "soil": "loam" },
  "plot": { "crop": "Tomato", "crop_id": "tomato", "area_m2": 2000, "status": "growing", "planted_on": "2026-11-01",
            "day_of_crop": 47, "stage": "Flowering & fruit set", "method": "organic", "irrigation": "drip" },
  "herd": { "cow": 3, "chicken": 120 },
  "weather": { "past": [ ... ], "forecast": [ { "date": "2026-12-18", "tmax_c": 29, "tmin_c": 19, "rain_mm": 0, "rain_pct": 10, "et0_mm": 4.1 } ] },
  "builtin_plan": { ... the full plan the app shows ... }
}
```

Answer `200` with:

```json
{
  "summary": "Short answer first.",
  "local_conditions": "What matters in this area this season.",
  "watering": { "advice": "…", "interval_days": 3, "litres_per_m2": 6 },
  "fertilizer": [ { "when": "Day 45", "what": "Vermicompost", "amount": "200 kg", "type": "organic", "how": "Ring around plants, water in" } ],
  "farm_made": [ { "name": "Jeevamrutha", "from": "Cow dung and urine", "how": "…", "use": "…" } ],
  "care": [ "…" ],
  "warnings": [ "…" ],
  "sources": [ { "title": "TNAU Agritech portal", "url": "https://…" } ]
}
```

Any other status is shown to the user as a failure, with the `error` field of a JSON body if there is one. The server trims long fields, keeps at most 15 http(s) sources, and waits up to 5 minutes.

## Naming plants from photos with Pl@ntNet (free, recommended)

General chat models are poor at telling plants apart from a photo, and many local models can't look at
pictures at all. [Pl@ntNet](https://plantnet.org) is a plant-recognition service run by French research
institutes and trained on botanist-checked photos. Farm Manager can use it to name the plant, then take
the care details from the built-in guide, or ask your agent for them by name.

1. Make a free account at [my.plantnet.org](https://my.plantnet.org) and copy your API key from its
   settings page. The free plan allows 500 identifications a day and never charges.
2. Save the key in a file next to the database, for example `data/plantnet-key.txt`, and start the server with
   `FARM_PLANTNET_KEY_FILE=data/plantnet-key.txt` (or put the key itself in `FARM_PLANTNET_KEY`).

What happens to a photo:

- The photo goes to Pl@ntNet, with no names, emails or location. Pl@ntNet's terms say photos are kept
  only in memory while they are identified, not stored.
- If Pl@ntNet finds no plant, the app says so and asks for a closer photo of the leaves or a flower.
  It does not hand the photo to a chat model to guess.
- If the plant is in the built-in guide, its care comes from the guide and no AI request is made.
  Otherwise your agent is asked for care by the plant's name.
- If Pl@ntNet can't be reached or refuses the key, the photo goes to your agent as before.
- A paired phone sends its photos through the laptop, so the laptop's key covers both.

## Recognising diseases in photos on your own computer (optional)

Small models trained on photos of sick and healthy animals and crops can look at the photos in a question before the
AI does. They know cattle and buffalo, chicken droppings, coconut, banana, chilli, groundnut, sugarcane, black gram and
brinjal. How to set them up, how often they are right, and what they were trained on:
[recogniser/README.md](../recogniser/README.md).

## Plant identification: `POST /v1/plant`

The house plants page uses the same agent to identify a plant from a photo, or to look one up by name.

The Android app has no agent of its own: when it is paired, it sends the photo to the laptop over the paired link (`POST /link/v1/ask/plant-id`, the same certificate-pinned connection used for syncing). The laptop checks the phone's account belongs to the farm, runs the identification with its agent, and the answer reaches the phone at the next sync.

**What is sent:** the photo, or the name typed in; an optional note ("brown leaf tips"); the country, units, today's date and the season (`growing`, `rest` or `tropical`). No names, emails, farm names or location. The phone shrinks the photo to a 1280 px JPEG before upload, which also removes EXIF and GPS data. The server checks it is a JPEG, PNG or WebP of at most 5 MB, passes it on in memory and never stores it.

Request:

```json
{ "image_base64": "/9j/4AAQ…", "media_type": "image/jpeg", "name": "", "note": "brown tips",
  "country": "GB", "season": "rest", "units": "metric", "today": "2026-12-18" }
```

Answer `200` with:

```json
{
  "is_plant": true,
  "matches": [ { "common_name": "Swiss cheese plant", "scientific_name": "Monstera deliciosa", "confidence": 0.9, "why": "Split, holed leaves" } ],
  "health": "Problems visible in the photo, if any.",
  "care": { "name": "…", "scientific": "…", "light": "bright_indirect", "water_days": [7, 14], "fertilizer": { "kind": "balanced", "every_days": 30 }, "…": "same fields as internal/catalog/houseplants.json" },
  "sources": [ { "title": "…", "url": "https://…" } ]
}
```

If the best match is in the built-in guide, the app shows that guide. Otherwise it shows the agent's `care`, which the server cleans (unknown light or feed values replaced, numbers clamped, text trimmed) before it can be saved with a plant. Confidence is clamped to 0–1 and at most 5 matches are kept.

The reference agent sends the photo to Claude as an image, asks for up to 3 likely species, and runs up to 4 web searches to check the care facts. Refusal fallbacks are on here too. An older agent without this endpoint answers 404, and the app says the agent needs updating.

## How a crop is grown: `POST /v1/crop`

The app knows 88 crops and trees. For any other plant, typing its name searches Wikipedia, Wikidata and GBIF, which need no
key and give its scientific name and family but no growing details. **Look up how it grows** then asks the agent. A paired
phone without its own AI key asks the laptop (`crop-details` over the paired link).

**What is sent:** the plant's name, its scientific name when known, the country and today's date.

```json
{ "name": "Vetiver", "scientific": "Chrysopogon zizanioides", "country": "IN", "today": "2026-12-18" }
```

Answer `200` with:

```json
{ "found": true,
  "crop": { "name": "Vetiver", "scientific": "Chrysopogon zizanioides", "family": "Poaceae", "icon": "🌿", "category": "cash",
    "kind": "perennial", "first_harvest_days": 540, "harvest_every_days": 0, "rotation_years": [], "spacing": "45 × 30 cm",
    "temp_c": [20, 38], "water": "medium", "sun": "full", "height_m": 1.5, "legume": false, "holds_back_others": false,
    "soil": "…", "about": "…", "tips": ["…"], "sources": ["https://…"] } }
```

`kind` is `annual`, `perennial` or `timber` (`rotation_years` is the youngest and oldest age to fell it). Leave out what isn't
known: the server trims texts, clamps numbers and drops values it doesn't know, and marks the result as unchecked. The same
details feed the check of whether crops in one field suit each other. `{"found": false}` means it isn't a plant people grow.

## What a plant is sold as: `POST /v1/produce`

Asked once for each plant, by itself soon after the crop is added on the laptop or a phone. The answer is kept and builds two forms: what the
[website shop](SHOP.md#how-crops-are-sold) can sell from it, and [how its harvest is counted](HARVEST-UNITS.md). A look-up that fails is tried again a day later.

**What is sent:** the plant's name, its scientific name when known, the country and today's date.

```json
{ "name": "Coconut", "scientific": "Cocos nucifera", "country": "IN", "today": "2026-12-30" }
```

Answer `200` with:

```json
{ "found": true,
  "items": [
    { "name": "Coconut", "category": "produce", "main": true, "made": false, "needs": "",
      "units": [ { "label": "each", "grams": 600 }, { "label": "1 kg", "grams": 1000 } ] },
    { "name": "Coir pith", "category": "compost", "main": false, "made": true, "needs": "a coir fibre machine",
      "units": [ { "label": "5 kg block", "grams": 5000 } ] } ],
  "harvest": [ { "label": "nuts", "grams": 600 }, { "label": "tonnes", "grams": 1000000 } ],
  "sources": [ { "title": "…", "url": "https://…" } ] }
```

`harvest` is how farmers count what they pick or fell, the most usual unit first. `main` is what the harvest is weighed as, `made` is what is made from it afterwards, and `needs` is the machine it takes. `grams` is what
one unit weighs, or 0 when it isn't sold by weight; the farmer confirms it unless the built-in list knows it. Items that don't fit this shape are dropped.

## What is wrong with this animal or crop: `POST /v1/help`

**Ask for help** on an animal, a flock or fish batch, every animal of a kind, a plot, all crops, a hive or a house plant takes
a question and up to 3 photos. A crop or house plant photo goes to Pl@ntNet's disease service first when there is a key: it
knows a limited list of crop problems, gives no remedies and doesn't cover animals. The agent then looks at the photos,
searches the web, and answers with the likely causes and both organic and inorganic remedies. A paired phone without its own
AI key asks the laptop (`help` over the paired link).

**What is sent:** the question and photos, the language to answer in, the country and region, today's date, and about the
animal or crop: its kind, breed, sex, age, stage and number, the field's crops, soil and irrigation, and up to 15 recent
records (treatments, weights, sprays and the notes written with them). No names of people, tags, prices or places are added,
but whatever is typed in the question or in a note is sent as it is.

```json
{ "question": "Thin, with loose dung", "language": "Tamil", "today": "2026-12-23", "country": "IN", "region": "Tamil Nadu",
  "subject": { "kind": "one animal", "name": "Goat", "sex": "female", "age_days": 300, "recent_records": [] },
  "plantnet": [], "images": [{ "media_type": "image/jpeg", "base64": "…" }] }
```

The answer's shape is `HelpResult` in `internal/agent/help.go`. The app opens the sources of a local or cloud model and
drops those that don't load or don't mention the cause. When none is left, the amounts of medicines and pesticides are left
out and the answer is marked as unchecked. A model says with `photo_seen` whether it could look at the photos. Many local
models can't read pictures (llama.cpp needs the model's `mmproj` file): the answer is then marked `photo_unread` and the app
tells the farmer to describe what they see. For llama.cpp, start the
server with `--mmproj <file>` from the same model repository, and `--no-mmproj-offload` if the graphics card is full.
With a Pl@ntNet key but no agent, a crop photo still gets Pl@ntNet's names.

**A first look.** With a local model, photos of cattle, buffalo, goats, sheep, pigs and poultry are first looked at on their
own, with no searching, and compared with the serious contagious diseases of that animal. The model looks three times:
a disease most looks agree on is always kept in the answer, marked urgent, and one seen less often is
only something to check. Either way the first step is to keep the animal apart and have a vet check it. This is a prompt to call a vet, not a diagnosis, and it can raise a false alarm or miss a disease.
Questions are answered one at a time, so two asked together don't slow each other.

## Disease outbreak watch: `POST /v1/disease-watch`

Every night at `FARM_NIGHTLY_CHECK` (default `02:00`, the server computer's time; `off` for only when a manager presses **Check now**), the server checks each farm that has a country and some animals or crops. A computer that was asleep at that time runs the check when it wakes. Each farm's check is two agent requests, one after the other: free camps and schemes (`POST /v1/benefits`, below), then outbreaks (this one, skipped when the farm keeps no animals). With the reference agent each request is billed to the account it signs in with; with your own model it costs nothing. The findings are stored, reach the phone at its next sync and are told once, in a morning update from 6 am; the same finding is never told again.

**What is sent:** today's date, the farm's country, state (its region) and district; the species it keeps with head counts; the ids and diseases of its vaccines; and the outbreaks (`known`) and the camps and schemes (`known_help`) already stored for it, so the agent repeats those in the same words instead of finding them "new". No names, emails, farm names, tags or coordinates.

Request:

```json
{ "today": "2026-12-19", "country": "IN", "state": "Tamil Nadu", "district": "Coimbatore",
  "species": [ { "id": "cow", "name": "Cow", "head": 4 } ],
  "crops": [ "Tomato" ],
  "vaccines": [ { "id": "lsd", "disease": "Lumpy skin disease (LSD)" } ],
  "known": [ "Lumpy skin disease in Coimbatore district" ],
  "known_help": [ "Goat shed subsidy, all districts" ] }
```

Answer `200` with:

```json
{ "summary": "What was checked and found.",
  "alerts": [ { "disease": "Lumpy skin disease", "species": ["cow"], "level": "alert", "place": "Coimbatore district", "scope": "district",
    "reported_on": "2026-12-16", "summary": "…", "advice": "…", "vaccine_ids": ["lsd"], "sources": [ { "title": "…", "url": "https://…" } ] } ],
  "checked": [ { "title": "…", "url": "https://…" } ] }
```

`reported_on` is the day the report was published; leave it empty when the page gives none, and the app shows the day it was found instead. `level` is `alert` (in the district or next to it), `warn` (elsewhere in the state, or a high-risk forecast) or `info` (elsewhere in the country). The server keeps only known species and vaccine ids and http(s) links, and trims the text. The same disease in the same place updates its alert instead of adding another, also when it is worded a little differently. A hidden alert stays hidden, unless a new outbreak is reported at least 21 days after the last one. Alerts drop off 45 days after they were last reported.

The reference agent searches national and state animal husbandry departments, WOAH WAHIS reports, disease forecasts (in India, ICAR-NIVEDI's NADRES district bulletins) and news quoting officials, up to 8 searches. It keeps only sources the searches really returned, and drops any alert left without one, so an outbreak can't rest on a made-up link. The app tells farmers to confirm an alert with their veterinary dispensary before acting on it.

## Free camps and government schemes: `POST /v1/benefits`

Sent with the same request as the outbreak watch, in the same nightly check. The agent looks for free vaccination, health, deworming and fertility camps in the farm's district, running now or announced, and government schemes that fit the farm's animals and crops and are open now: subsidies, insurance, loans (for example Kisan Credit Card for animal husbandry and fisheries), training and free or subsidised inputs.

Answer `200` with:

```json
{ "summary": "What was checked and found.",
  "items": [ { "title": "Free FMD vaccination camp", "kind": "vaccination_camp", "species": ["cow"], "crops": [],
    "place": "Coimbatore", "scope": "district", "starts_on": "2026-12-22", "ends_on": "2027-01-10", "deadline": "",
    "reported_on": "2026-12-18", "summary": "…", "how_to": "Where to go or apply, what to bring.",
    "sources": [ { "title": "…", "url": "https://…" } ] } ] }
```

`kind` is one of `vaccination_camp`, `health_camp`, `scheme`, `subsidy`, `insurance`, `loan`, `training`, `input_supply` or `other`. Dates are `YYYY-MM-DD` or empty. Items without a working source are dropped, as for outbreaks. The same title in the same place updates the item; it drops off after its end date or deadline, or 60 days after it was last found if it has neither. They are listed on Health → Schemes & camps and on the dashboard while new or closing soon. The app tells farmers to check the dates and rules with the office named before going or paying anything.

## Feed prices: `POST /v1/feed-prices`

Once a week, at the nightly-check time, the server asks the agent about feed for each farm that keeps animals; a manager can also press **🔄 Check prices now** (on a phone, the laptop's agent runs it and the findings arrive by sync). The agent looks for 2 to 4 feeds per kind of animal that suit what the animals are doing (laying hens, broilers, cows in milk, fingerlings…), the price per pack from sellers near the farm (local dealers, cooperatives, government outlets, online shops), and the rating and what buyers say where a page shows them. It never makes up a seller, price or rating.

The request:

```json
{ "today": "2026-12-20", "country": "IN", "state": "Tamil Nadu", "district": "Thanjavur", "currency": "INR",
  "animals": [ { "id": "chicken", "name": "Chicken", "head": 120, "groups": ["120 layers, laying"], "kg_per_day": 13.2 } ],
  "current_feeds": [ { "name": "Layer mash", "unit": "kg", "species": "chicken" } ] }
```

`kg_per_day` is the farm's logged feed use where it has some, otherwise a typical amount per head. No names, emails or coordinates are sent.

When a feed will run out within 3 days at the logged rate, the request also has `"running_out": [ { "name": "Layer mash", "species": "chicken", "days_left": 1.5, "use_per_day": 13, "unit": "kg" } ]`, and the server starts a check at once (at most once every 3 days per farm). Look for those first: where to buy that same feed nearest and cheapest, and the best-reviewed alternative a local seller has.

Answer `200` with:

```json
{ "summary": "What was checked and found.",
  "items": [ { "species": ["chicken"], "brand": "…", "product": "Layer Mash", "kind": "complete", "pack": "50 kg bag", "pack_kg": 50,
    "price": 1750, "price_on": "2026-12-19", "seller": "…", "seller_type": "local_dealer", "place": "Thanjavur", "contact": "",
    "rating": 4.4, "reviews": 80, "review_summary": "…", "why": "Why it suits these animals.", "pick": true,
    "sources": [ { "title": "…", "url": "https://…" } ] } ] }
```

`price` is per pack, in whole currency units. `kind` is one of `complete`, `concentrate`, `mineral`, `supplement`, `fodder`, `fish` or `other`; `seller_type` one of `local_dealer`, `cooperative`, `government`, `online` or `brand`. Mark one `pick` per kind of animal.

With your own model, the server opens every source: an offer whose page doesn't name the brand or product is dropped, and a price that doesn't appear on the page is shown as "not confirmed". Answers from a remote agent are always shown as not confirmed. A price that changes from one week to the next shows the old one beside it, and a hidden offer comes back when its price changes.

## Selling prices: `POST /v1/market-prices`

Once a week, or when a manager presses **Look now**, the server asks the agent what the farm's eggs, milk, animals and crops sell for at markets near it. No names, emails or coordinates are sent. The request:

```json
{ "today": "2026-12-25", "country": "IN", "state": "Tamil Nadu", "district": "Thanjavur", "currency": "INR",
  "items": [ { "id": "crop:tomato", "name": "Tomato", "unit": "kg" }, { "id": "eggs:chicken", "name": "Chicken eggs", "unit": "egg" } ] }
```

Answer `200` with:

```json
{ "summary": "What was checked and found.",
  "prices": [ { "item": "crop:tomato", "price": 2400, "low": 2000, "high": 2800, "per": 100, "market": "Market and town",
    "price_on": "2026-12-24", "sources": [ { "title": "…", "url": "https://…" } ] } ] }
```

`price` is as the page shows it, in whole currency units, and `per` is how many of the item's unit it is for (100 for a quintal). A price needs a date and a source. With your own model, the server opens the source and drops a price that isn't on the page.
