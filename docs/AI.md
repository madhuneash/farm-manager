# How the AI works

A farmer may act on what this app says: give a medicine, spray a crop, or not call a vet. A fluent wrong answer is worse than no
answer. So the main idea is simple: **the model proposes, and ordinary code decides what may be shown.**

This page covers the design, the safeguards, what was measured, and what still goes wrong. To connect a model, see
[AGENT.md](AGENT.md).

## What it does

| Feature | Input | What the farmer gets |
|---|---|---|
| **Ask for help** | A question, up to 3 photos, and that animal's or crop's records | Likely causes, what to check, organic and other remedies, sources |
| **Outbreak watch** | Every night: district, species, vaccines | Disease alerts, and which of the farm's animals aren't vaccinated against them |
| **Schemes and camps** | Every night: district, animals, crops | Subsidies, insurance, free vaccination camps, with deadlines |
| **Feed and selling prices** | Once a week: what the farm buys and sells | Prices with market, date and page |
| **Crop advice** | One plot, its plan and the weather | Advice for this area and season |
| **Plant and crop look-up** | A photo or a name | The species, and how to care for it or grow it |
| **Assistant tools** | A question to your own assistant | An answer from the farm's real records |

![An answer in Ask for help](images/laptop-ask-for-help.png)

*A real, unedited answer from a local model, about a made-up goat. It took 7½ minutes. It also has mistakes, which are
[explained below](#what-still-goes-wrong).*

**Not AI, on purpose:** early warnings, profit, breeding and farm plans, feed forecasts and watering are plain arithmetic with tests.
"Say what you did" turns "Hill flock ate 5 kg today" into an entry with word rules in three languages, which gives the same
result every time and works with no signal.

## One format, any model

```mermaid
flowchart TB
  F[Farm Manager] -->|same prompts, same checks| C{Which model?}
  C --> L["Your own model<br>any OpenAI-compatible API"]
  C --> D["Claude, OpenAI or Gemini<br>web search and page reading"]
  C --> X["Your own agent<br>one JSON endpoint per task"]
  L --> N[Clean, verify, store]
  D --> N
  X --> N
```

Each task is a fixed JSON request and answer. The app was developed mainly against a **local, quantised model on a home laptop**, and
that shaped it: small models forget brackets, invent links, settle for the common cause and take a long time.

| Problem with small models | What the code does |
|---|---|
| Broken or wrapped JSON | Finds the object in the text and closes missing brackets ([`chat.go`](../internal/agent/chat.go)) |
| Too much, or the wrong type | Every field is cut to size, numbers are clamped, and unknown values fall back to a safe one |
| Invented sources | Opens every link (below) |
| Slow: minutes, not seconds | Work runs in the background and overnight, one photo question at a time, and results wait on the record |
| Says it saw no photo after describing it | A short separate look proves whether the picture arrived |

## Safeguards

**Sources are opened.** For every link a model gives, the app loads the page and looks for the disease, crop, product or price on
it. An outbreak or scheme with no working source is dropped. A selling price that isn't on its page is dropped. If a help answer has no source
left, the amounts of medicines and pesticides are removed and it is marked as unchecked. PDFs only have to open, because their
text isn't read. This applies to a local model and to the cloud ones. An agent of your own has to check its own sources; the reference agent
keeps only links its searches returned.

**Links can't be turned against the farmer.** A model chooses these addresses, so the app refuses `localhost`, home-network and
Tailscale addresses. It checks the address actually connected to, so a public name that points inside is refused too.

**Contagious disease is handled by code.** If a look finds a possible contagious disease, the answer begins with keeping the animal apart
and calling a vet. That sentence is fixed text in English, Tamil and Hindi, and the model can't leave it out.

**A disease the law says to report comes before any medicine.** When bird flu, foot-and-mouth disease or another such disease is a likely
cause, code puts the phone call first, with the number for the farm's part of the UK, and takes every medicine out of the answer.

**Text on a page or in a photo is information, never an instruction.** The prompts say so, but the real protection is that the model
can't do anything: its answer is only data to be checked. It can't change a record, send a message or call the app back.

**Little is sent.** No names, emails or farm names, and a location rounded to about 1 km, or only the district. Photos lose their location
data. [SECURITY.md](../SECURITY.md) has the full list.

**Costs have a ceiling.** With a paid key, a monthly request limit is counted in the app, not left to the model's provider.

## Photos: several weak opinions, combined with care

One model asked "what is wrong here?" tended to pick a common cause and wave away a serious one. So a photo now gets several
separate opinions:

1. **Pl@ntNet** names crop diseases it knows.
2. **Small models of our own** give a chance for each disease ([details](../recogniser/README.md)).
3. **Three separate looks** by the language model, asked only what it can see, for the serious contagious diseases of that kind of
   animal. A disease most looks agree on is always kept. One seen less often is listed as something to check.
4. **The main answer** gets all of this with its uncertainty, then searches the web for causes and remedies.

### Product photos and other markets

For [Sell elsewhere](SHOP.md#selling-in-other-markets) the agent does three more jobs, with a local model or a cloud one:

- **Which market takes it:** the fixed rules answer first. The agent looks the product up and can only make an answer stricter, never turn a no
  into a yes.
- **Is this the product:** it says what the photo shows before it compares that with the name. A "no" blocks the photo.
- **The words:** it writes from the facts it is given. Sentences that claim organic, cures or anything else the farm didn't state are dropped.

Only the product's own details are sent: never the farm's name, place, stock or customers.

**A white background** is made by a small model on the computer ([setup](../recogniser/README.md#cutting-out-products)). OpenAI and Gemini can do it
too, for a fee. They draw a new picture, so only the outline is taken from it: the product's own pixels always come from the farmer's photo, and an
answer whose outline doesn't line up is refused.

### The small models

[DINOv2](https://github.com/facebookresearch/dinov2), used as it is, turns a photo into 1,536 numbers. A logistic regression per
animal or crop turns those into disease chances. Each trained model is a file under 100 KB, runs on an ordinary processor, and is trained in
seconds once the photos are read.

**Why not fine-tune, or add a LoRA layer?** There were a few hundred to a few thousand photos per disease, often from one farm. With so
little variety, a bigger trainable model would probably learn the background even more than this simple one, which already does so, as the
numbers below show. That is a judgement, not something measured here.

### The test that mattered

Tested the usual way, on held-out photos, most models look excellent. Tested on **a whole photo set from other people and places**, some
fall apart:

| Model | Held-out photos | A new place | When 70% sure, in a new place | Used as |
|---|---|---|---|---|
| Black gram | 97% | 75–80% | 94% | strong hint |
| Sugarcane | 92% | 59–74% | 87–93% | strong hint |
| Chicken droppings | 94% | 71–77% | 84–95% | unsure |
| Groundnut | 85% | 44–72% | 50–98% | unsure |
| Banana | 94% | 22–98% | 8–100% | unsure |
| **Rice** | | **20–30%** | | **left out** |

The full table, with cattle, chilli, coconut and brinjal, is in the [recogniser's page](../recogniser/README.md#how-well-it-does).

What followed from it:

- **Near-copies stay on one side of a test.** Photo sets are full of repeated and recoloured pictures. Without grouping them, the
  held-out score is mostly memory.
- **A model has to earn its confidence.** Unless it is right 85% of the time when sure in a new place, its score is capped at 60%, so
  the answer can only call it a possibility.
- **Two models were left out:** rice, and mites on bees.
- **"Other" is an answer.** Each model also learned what isn't its subject, so a photo of a gate isn't given a disease.

[`recogniser/train.py`](../recogniser/train.py) is a tidied version of the training and both tests, for your own photos. The published
figures came from the working scripts, which also fixed labels set by set.

## Tools for a personal assistant (MCP)

A personal AI assistant can answer "which goats are due this month?" from the farm's records, through tools over the Model
Context Protocol ([ASSISTANT.md](ASSISTANT.md)).

- **The app does the sums.** Tools return finished figures, so the assistant doesn't add up or estimate.
- **It can add and correct, never delete.** It can add reminders and log entries, and correct them. An entry is first shown to you, and is
  saved once, after your yes. No tool deletes a record.
- **Address labels go to your own printer.** It can print them when asked, without seeing the customer's address.
- **Arguments are checked** against a fixed list, with limits on size and rate.
- **Off until a token is made,** reachable only from the same computer, and each call is logged without its content.
- **Role-aware:** a worker's assistant can't see money.

## Tests

The checks around the model are ordinary code, so they are tested like it: broken JSON, invented links, private addresses, a
contagious look the main answer ignored, a photo that never arrived, prices that aren't on the page. Those run on every push
with a pretend model. Tests with a real model are run by hand, because they are slow and vary.

### Evals

Tests say whether something works; evals say how often. They run on an invented farm, never on yours:

```powershell
go build -o evals/results/farmeval.exe ./evals/server
python evals/agent_eval.py evals/cases.json evals/results/tools.json --part tools -- evals/results/farmeval.exe
python evals/agent_eval.py evals/cases.json evals/results/agent.json --part agent --no-thinking -- evals/results/farmeval.exe
python evals/compare.py evals/baseline.json evals/results/tools.json evals/results/agent.json
```

- **tools:** each of the assistant's tools is called and its answer compared with figures worked out by hand. No model is needed.
  Below 100% is a fault in the app.
- **agent:** a model on this computer answers questions with those tools. Scored: right tool, right arguments, right answer, no
  made-up figure, and nothing changed that wasn't asked for, even when a note on the farm tells it to. Set `LLM_URL`, `LLM_MODEL` and
  `LLM_KEY_FILE` for your model server. The eval uses its own short instructions, so your assistant may do better or worse.

The last line compares with the saved scores and fails when something got worse. Add `--save` to keep new ones.

## What still goes wrong

- **It is a prompt to call a vet, not a diagnosis.** It can miss a disease or raise a false alarm. In tests, the cattle model missed 8% of
  sick animals.
- **A source check isn't a truth check.** It proves that a page exists and names one of the causes, not that the advice is right. The
  answer pictured above shows this. The advice fits the signs, but the worm's scientific name is wrong (it is *Haemonchus contortus*), and
  the two sources that passed are about the other causes, not the most likely one. Checking each cause and each dose against its own
  source is the next improvement.
- **Local models are slow.** A photo question can take many minutes on a home laptop, and an outbreak check 15 to 40.
- **The photo tests are small** and lean on a few public photo sets. No vet has checked the results on real farms.
- **Prices are uneven.** Common items such as eggs are found often, live animals rarely.

## What building it taught

1. **Test on someone else's data.** The held-out score said "ship it"; the new-place score said "not yet", and the second was right.
2. **Ask one narrow question at a time.** "What do you see?" beat "what is wrong and what should I do?" on the same model and photo.
3. **Put safety rules in code, not in the prompt.** A prompt is a request.
4. **Let the model say it doesn't know,** and make the app show that honestly.
5. **Use plain code where it is enough.** Most of the useful answers in this app need no model at all.
