<p align="center"><img src="web/static/icon-192.png" width="96" alt=""></p>
<h1 align="center">Farm Manager</h1>
<p align="center">Run a small farm from a laptop and a phone: animals, crops, feed, money, a website shop, and an AI helper that has to show its sources.</p>
<p align="center">
  <a href="https://github.com/madhuneash/farm-manager/actions/workflows/ci.yml"><img src="https://github.com/madhuneash/farm-manager/actions/workflows/ci.yml/badge.svg" alt="Tests"></a>
  <a href="https://github.com/madhuneash/farm-manager/releases/latest"><img src="https://img.shields.io/github/v/release/madhuneash/farm-manager" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/licence-MIT-green" alt="MIT licence"></a>
</p>
<p align="center"><b><a href="https://farm-manager-demo.onrender.com">Try the live demo</a></b><br>A made-up farm and its shop. No account needed. If nobody has used it for a while, it takes about a minute to start.</p>

![The Home page on a laptop](docs/images/laptop-today.png)

Farm Manager is free and open source. It works with no internet, no account with anyone and no cloud server: your records stay
in one file on your own computer, and a full copy on your phone. The two sync directly with each other. It speaks English,
Tamil and Hindi.

*All pictures show made-up farms and prices.*

| | |
|---|---|
| **Records** | Cattle, goats, poultry, rabbits, fish, bees and more, one by one or as flocks, with family trees, vaccines, QR labels and photos |
| **Crops** | Plots, trees, watering from the local forecast, fertilizer plans, and what to plant next. A work log split into harvest, labour, fertilizer, irrigation and more, each with its last six months |
| **Quick entries** | Say or type "Picked 120 coconuts today", in English, Tamil or Hindi, and check it before it saves. 29 kinds of entry |
| **Decisions** | Early warnings, what earns most, best time to sell, feed that is about to run out, a weekly report |
| **Planning** | Draw your land in any shape and get sheds to scale, in 3D. Say how many animals you want to sell and get the parents, eggs, feed and room you need |
| **Website shop** | Sell what the farm has logged, with carts held for 20 minutes, delivery, courier tracking and address labels. Customers use the website or their own Android app. Listings for Amazon, IndiaMART, Facebook Marketplace and Instagram are prepared for you to post |
| **AI, optional** | Photo questions about sick animals and crops, outbreak and scheme watch, prices near you, and tools for your own assistant |

## Download

Get these from the [latest release](https://github.com/madhuneash/farm-manager/releases/latest):

| For | File | Then |
|---|---|---|
| **Windows 10 or 11** | `FarmManager-…-setup.exe` | Open it and follow the steps. No administrator rights needed |
| **Windows, without installing** | `FarmManager-…-windows.zip` | Unzip it and open **Start Farm Manager** |
| **Android 9 or later (64-bit)** | `FarmManager-….apk` | Open it on the phone and allow the install |
| **The shop, for your customers** | `FarmShop-….apk` | Open it on the phone; it asks for the shop's address the first time |

Version 1.3.0 adds Tamil and Hindi on the laptop and website, selling from your stock with refunds and GST invoices, per-age tree care, 3D shed planning and more: see [what changed](CHANGELOG.md#130). Update the laptop and
the phone together. The customers' Farm Shop app now comes in the download and asks for the shop's address when first opened; a farm can also
[build it with the address baked in](docs/SHOP.md#the-customers-phone-app).

The files aren't signed with a paid certificate, so Windows may say "Windows protected your PC". [Installing](docs/INSTALL.md)
explains that message, how to check a download, and how to pair the phone with the laptop. On Mac or Linux,
[run it from source](docs/RUNNING.md): it is one command.

## The AI part

The AI is optional, and the app doesn't trust it. Each answer passes through checks in ordinary code before a farmer sees it.

```mermaid
flowchart LR
  Q[Question<br>and photos] --> P[Pl@ntNet<br>crops only]
  Q --> R[Own photo models<br>DINOv2 + classifier]
  Q --> L[Three separate looks<br>by the language model]
  P --> A[Agent<br>searches the web]
  R --> A
  L --> A
  A --> V{Open every source.<br>Does it load and<br>name the disease?}
  V -- yes --> S[Answer with sources]
  V -- none left --> U[Doses removed,<br>marked unchecked]
  L -- contagious? --> K[Keep apart, call a vet:<br>added by code]
  R -- contagious? --> K
  K --> S
  K --> U
```

- **Any model, one format.** A local model through any OpenAI-compatible API, Claude, OpenAI or Gemini with web search, or your own agent.
- **Sources are opened, not believed.** An outbreak, a scheme or a price whose page doesn't back it up is dropped.
- **Photo models tested on other people's photos.** Nine small disease models, with the accuracy each one kept in a new place.
  Models that did badly there were left out or marked "unsure".
- **MCP tools for a personal assistant.** They read the farm's records, add reminders, and add or correct log entries after showing
  you what would be saved. None can delete anything.
- **Answers for customers too.** The shop's assistant finds products by what they contain and tells customers about their own orders.
- **Scored, not assumed.** [Evals](docs/AI.md#evals) ask the assistant real questions about an invented farm: does it use the
  right tool, give the right figure, make nothing up and ignore instructions hidden in a note? The tools themselves answer
  42 of 42 checks correctly, and the run fails if a score drops.
- **Private by design.** Names are left out and the location is rounded before anything is sent.

**[How the AI works, and what I learned building it →](docs/AI.md)**

![What earns most](docs/images/laptop-earners.png)

## On the phone

<p>
  <img src="docs/images/phone-today.png" width="24%" alt="Today">
  <img src="docs/images/phone-warnings.png" width="24%" alt="Early warnings">
  <img src="docs/images/phone-work-log.png" width="24%" alt="The work log of a plot, split into tabs">
  <img src="docs/images/phone-tamil.png" width="24%" alt="Early warnings in Tamil, in daylight colours">
</p>

The Android app carries the same engine as the laptop, so everything works in a field with no signal.

**[See the whole app, page by page →](docs/WALKTHROUGH.md)**

## The website shop

![The shop as a customer sees it](docs/images/shop-home.png)

The shop's stock is the farm's own records. A paid order fills in orders, buyers and money by itself, food comes off sale when it
expires, and the farmer packs, ships and tracks each order from the farm app. **[How the shop works →](docs/SHOP.md)**

## How it is built

| Part | Made with |
|---|---|
| Engine | Go's standard HTTP server and SQLite, one program with everything inside |
| Web app | Plain JavaScript, no framework or build step, works offline |
| Android apps | Kotlin and Jetpack Compose. The farm app runs the Go engine on the phone; Farm Shop is a separate app for customers |
| Sync | Direct, over TLS with a pinned certificate, through your Wi-Fi or Tailscale |
| Photo models | DINOv2 features and logistic regression, in Python, on your own computer |

Money is kept in whole paise or pence, never in decimals. Entries are cancelled, not erased, and every change is logged.

## Documentation

| | |
|---|---|
| [Installing](docs/INSTALL.md) | Windows, Android, pairing, updating, removing |
| [Walkthrough](docs/WALKTHROUGH.md) | Every part of the app, with pictures |
| [Everything it does](docs/FEATURES.md) | The full list |
| [How the AI works](docs/AI.md) | Design, safeguards, measured accuracy, evals, limits |
| [Website shop](docs/SHOP.md) | Selling online from the farm's records, the customers' phone app, and going live |
| [Public demo](docs/DEMO.md) | A showcase with a made-up farm, and hosting it for free |
| [Setting up the AI](docs/AGENT.md) | Your own model, a cloud key, or your own agent |
| [Your own assistant](docs/ASSISTANT.md) | The MCP tools |
| [The photo models](recogniser/README.md) | Accuracy, setup and photo credits |
| [Phone app](docs/PHONE-APP.md) · [Google Maps](docs/GOOGLE-MAPS.md) | Details |
| [Running from source](docs/RUNNING.md) · [Contributing](CONTRIBUTING.md) · [Releasing](docs/RELEASING.md) | For developers |
| [Security and privacy](SECURITY.md) | What leaves your computer, and how to report a problem |
| [The original design](docs/SPEC.md) · [Changes](CHANGELOG.md) | History |

## Please note

The app gives general farming information, not veterinary advice. Schedules, doses and typical figures can be wrong for your animals
or your area. Check with a vet before giving a medicine, and follow the label.

## Licence

[MIT](LICENSE). The photo models were trained on openly licensed photos, [credited here](recogniser/README.md#photo-credits); the
photos themselves aren't in this repository. Licences of the parts used are in
[THIRD-PARTY-NOTICES.txt](packaging/licences/THIRD-PARTY-NOTICES.txt).
