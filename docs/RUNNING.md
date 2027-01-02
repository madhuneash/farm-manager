# Running it from source, and its settings

You need [Go 1.26+](https://go.dev/dl/). Nothing else: SQLite and the web app are built in.

```sh
go run ./cmd/farm-manager              # http://127.0.0.1:8080, data in farm.db here
go run ./cmd/farm-manager -desktop     # what the installer's shortcut does: opens the browser, data in your user folder
```

Keys (Google Maps, Pl@ntNet, your local model, Claude) go in a `.env` file: copy [`.env.example`](../.env.example) to `.env`
and fill in what you use. It is in `.gitignore`, so keys are never committed. With the installed Windows app, put the
`.env` file in `%LOCALAPPDATA%\Farm Manager` and start the app again.

| Flag | Env var | Default | |
|---|---|---|---|
| `-addr` | `FARM_ADDR` | `127.0.0.1:8080` | Listen address. Use `:8080` to let other devices on your network open the web app |
| `-db` | `FARM_DB` | `farm.db` | SQLite file |
| `-secure-cookies` | `FARM_SECURE_COOKIES=1` | off | Turn on when behind HTTPS |
| `-dev-web` | | | Serve `web/static` from disk while editing the front end |
| `-agent-url` | `FARM_AGENT_URL` | | Local research agent, e.g. `http://127.0.0.1:8090` ([docs/AGENT.md](AGENT.md)) |
| `-assistant-listen` | `FARM_ASSISTANT_LISTEN` | `wsl` on Windows, else `local` | Where the assistant tools listen when `assistant-token.txt` exists: `wsl`, `local` or `off` ([docs/ASSISTANT.md](ASSISTANT.md)) |
| | `FARM_AGENT_TOKEN` | | Shared secret sent to the agent |
| `-nightly-check` | `FARM_NIGHTLY_CHECK` | `02:00` | When the agent checks each night for outbreaks, free camps and schemes, and each week for feed prices (this computer's time); `off` = only on request |
| `-local-model` | `FARM_LOCAL_MODEL_URL` | | Your own model's OpenAI-compatible API instead of an agent, e.g. `http://127.0.0.1:8642/v1` |
| | `FARM_LOCAL_MODEL_KEY` / `_FILE` | | Its key, or a file holding it |
| | `FARM_LOCAL_MODEL` | first listed | Model name |
| | `FARM_SEARCH_URL` | | A private SearXNG: a plain local model then searches and reads the web through Farm Manager, with no other tools |
| `-no-weather` | `FARM_WEATHER=off` | on | Turn off weather lookups ([Open-Meteo](https://open-meteo.com), no key needed) |

Back up the farm by copying the `.db` file.

`-desktop` also takes `FARM_HOME` (another folder for the data) and `FARM_NO_BROWSER=1`. `-stop` stops that copy, and
`-version` prints the version.

## Backing up

Stop Farm Manager and copy the `.db` file. With the installed app that is `%LOCALAPPDATA%\Farm Manager\farm.db`.

## The built-in farm knowledge

[`internal/catalog/crops.json`](../internal/catalog/crops.json) holds crop stages, crop water factors (FAO-56) and fertilizer needs, and [`internal/catalog/manure.json`](../internal/catalog/manure.json) holds manure output per animal and the farm-made fertilizer recipes. Crop values are typical figures marked "please verify" until a source is added.

[`internal/catalog/houseplants.json`](../internal/catalog/houseplants.json) holds the indoor plant guide, with typical values from common care guides (not yet sourced).

[`internal/catalog/vaccines.json`](../internal/catalog/vaccines.json) holds the vaccination schedules by country, with state rules, and a source link on every vaccine. Entries where sources disagree on the exact age or interval are marked unverified. The farm's vet and the vaccine label decide; schedules for more countries are welcome as pull requests with official sources.

[`internal/catalog/species.json`](../internal/catalog/species.json) holds default values for each species: gestation, heat cycle, incubation, water ranges and growth stages. Values with a source are marked verified. Farms can override any value. Corrections with a source link are welcome as pull requests.
