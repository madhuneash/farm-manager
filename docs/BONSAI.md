# Idea: a free AI on the phone with Ternary Bonsai

> **Status: an idea, not built.** Nothing in this repository runs Bonsai today. This page describes how it
> could be added, for anyone who downloads Farm Manager and wants a free, offline option. Pull requests are welcome.

## What it would do, and what it wouldn't

[Ternary Bonsai](https://docs.prismml.com/) from PrismML is a family of very small language models (2B, 4B and
9B; Apache 2.0) that run on an ordinary phone's processor with no internet and no bill.

**It would only cover disease and vaccination details:**

- outbreak alerts near the farm (disease, place, date, advice), shown on the Health page;
- notes on vaccines from the same official pages (campaign dates, which vaccine, which animals).

**It would not:**

- **identify plants from photos, or find animals' heads in photos.** Bonsai reads text only.
- **search the web.** It can't find sources on its own; it only reads the pages the app fetches for it (see the end
  of this page for why a search tool isn't a good fit on a phone).
- give crop advice or look for government schemes. Those need wider searching than a fixed list of pages.

For those, use your laptop's local agent through sync, or your own Claude API key ([AGENT.md](AGENT.md)).

## How it would work: a button, not a schedule

1. **You press "Check now"** on the Health page. There is no overnight run.
2. **The app fetches the pages itself** from a fixed list of public sources for your country, state and district:
   government press-release feeds, the state animal husbandry department's news page, district notices
   (e.g. nic.in sites in India), disease forecasts (e.g. ICAR-NIVEDI's NADRES), and a news feed searched for
   "district + disease". The list would live in a file in the repo, one per country, that anyone can improve.
3. **The code does the judging.** It drops old items, keeps only text that names a disease from the farm's vaccine
   list, matches place names to decide "your district / your state / elsewhere", and removes duplicates. Each page
   shrinks to a short passage.
4. **Bonsai only organises.** Each passage goes to the model, which answers in a fixed JSON shape
   (llama.cpp can force valid JSON with a grammar).
5. **The app shows the result**, with the page it came from. The app fetched every page itself, so the model can't
   invent a source.
6. **It only reads what's new:** the app remembers what each source sent last time, so a second check is fast.

## What would need building

- **The model runner:** PrismML's version of llama.cpp built for Android, started by the app as a small local server
  (an OpenAI-compatible endpoint on `127.0.0.1`), the same way the farm engine runs inside the app today. The farm
  engine already talks to any OpenAI-compatible local model (`FARM_LOCAL_MODEL_URL`), so little of the farm code
  changes.
- **A "fetch first, then ask" check:** today's local-model prompts ask the model to search the web itself. A Bonsai
  mode would fetch and filter the pages in Go first, then send only the passages.
- **The source lists** for each country and state.
- **Model download:** not inside the APK. A "Download model" button fetches it once over Wi-Fi from Hugging Face and
  checks the file before use.
- **A progress bar** and a foreground service, so a check carries on with the screen off.

## Phone requirements and speed (estimates)

- Android 11 or later, 64-bit ARM.
- Ternary Bonsai 2 **4B** as the default (roughly 1 GB to download and 2.5–3 GB of free memory); **2B** for phones
  with less memory.
- PrismML's officially supported Android path is the processor (CPU). PrismML reports about 20 tokens a second for
  the larger 8B model on a Galaxy S25 Ultra; a mid-range phone with the 2B or 4B model might manage 5–15. Reading each
  passage takes longer than writing the answer, so a check of about 10 sources could take 2–5 minutes.
- These are estimates from published figures, not measurements on this app.

## Before choosing a model

Collect about 20 real pages with known answers (outbreaks and vaccination camps a stronger model has already found)
and compare Bonsai 2B, Bonsai 4B and a bigger local model on them. Also test pages in local languages (e.g. Tamil and
Hindi): the models are built on Qwen, which handles many languages, but quality on regional news is unproven.

## Could Bonsai search the web itself with a tool?

**Technically yes, but not well on a phone.**

- PrismML documents **tool calling** for its 27B model through llama.cpp's OpenAI-style `tools` field, and a community
  test shows it producing valid `web_search` calls. Tool calling on the 2B and 4B models isn't documented.
- The model only *asks* for a search. The app would still have to run it, through a search service such as a
  self-hosted SearXNG, a paid search API, or news feeds. Search engines block scripts, so there is no free, reliable
  way to search the web directly from a phone app.
- The 27B model needs about 6 GB of memory: too much for most phones. Small models are much less reliable at deciding
  what to search and when to stop, and every page of search results makes the check slower.
- **On a laptop it's a reasonable alternative to a personal assistant:** run Ternary Bonsai 2.5 27B with llama.cpp and
  a search tool, and point Farm Manager at it with `FARM_LOCAL_MODEL_URL`, like any other local model.

On a phone, the "fetch a fixed list, then let the model organise" design above is the more dependable choice.
