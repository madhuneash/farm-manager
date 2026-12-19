# Local research agent

Farm Manager plans crops on its own: crop stages, watering from the local forecast, and organic or chemical fertilizer schedules, plus fertilizers you can make from your animals. Those built-in values are typical textbook figures.

For advice that fits **your area and this season**, the server can pass a plot to a *local agent*: a separate program that researches on the web and answers in a fixed JSON format. The app shows the answer, with its sources, on the plot's page.

The same agent can identify house plants from a photo (see the end of this page).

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

No names, emails or farm names are sent. Only whoever runs the server can choose which agent is used (`FARM_AGENT_URL`), so users can't make the server call other addresses.

## Running the reference agent

The `agent/` folder holds a small Go program that uses Claude (`claude-opus-5-5`) with web search.

```sh
cd agent
ant auth login            # or set ANTHROPIC_API_KEY
go run .                  # listens on 127.0.0.1:8090
```

Then start Farm Manager pointing at it:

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

## Plant identification: `POST /v1/plant`

The house plants page uses the same agent to identify a plant from a photo, or to look one up by name.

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
