# Contributing

Bug reports, corrections to farming figures, translations and code are all welcome.

- **A wrong figure** (a vaccine age, a feed amount, a crop's growth): open an issue with a link to an official or university source.
- **A translation:** the phone's words are in `android/app/src/main/java/app/farmmanager/Words.kt`. Tamil and Hindi were not
  checked by a professional translator, so corrections from native speakers help.
- **Code:** open an issue first for anything large. Keep a pull request to one thing.

Never put a real farm's data, a person's name or a key in an issue, test, picture or commit. Use made-up ones.

## Checks

```sh
gofmt -l .                     # should print nothing
go vet ./... && go test ./...
cd agent && go vet ./... && go test ./...
```

For the Android app, see [the build steps](docs/PHONE-APP.md#build). Its screen tests walk every page at small, large, sideways and
tablet sizes, with huge text, and in Tamil and Hindi, and fail when a word on a button or tab is cut off.

## Where things are

| Folder | What |
|---|---|
| `cmd/farm-manager` | The program: settings, start-up, the Windows desktop mode |
| `internal/farm` | The farm's rules: records, breeding, feed, money, planners, warnings |
| `internal/api` | The web server |
| `internal/agent` | Talking to AI models: prompts, answer format, source checks |
| `internal/recognise`, `recogniser` | The photo models |
| `internal/assistant` | MCP tools for a personal assistant |
| `internal/farmsync` | Syncing the phone and the laptop |
| `internal/catalog` | Built-in facts on animals, crops, plants and vaccines |
| `web/static` | The web app |
| `android` | The phone app |
| `agent` | A reference agent using Claude, as a separate program |
| `packaging`, `scripts` | The installer and release files |
