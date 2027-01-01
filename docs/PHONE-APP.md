# Phone app (Android)

The phone keeps its **own full copy** of your farms. Farm Manager runs on the phone itself (the same engine
as on the laptop, built for Android and packed inside the app), with its own database. It works with no
signal and no laptop. Pair it with Farm Manager on your laptop, and the two sync whenever they can reach
each other, so both always have everything. Nothing goes through the internet or any server of ours.

```
 Phone (own database)  ⇄  sync over your Wi-Fi or Tailscale, TLS  ⇄  Laptop (own database)
```

## What it does

At the top: the farm name (tap it to switch farm when you have several) and, on every page, three small things:

- **the sync pill**: LIVE, SYNCING, OFFLINE or ON PHONE (not paired). Tap it for the sync details;
- **the bell**: the alerts in four parts (disease, vaccination, schemes, farm care), urgent tasks, problems and what was just saved, with a count of the new ones. Swipe one left to dismiss
  it. Finished tasks leave by themselves. The list lives in memory only and starts afresh with the app;
- **the gear**: settings.

While the laptop can't be reached, a yellow
**📴 Laptop not reachable · entries are saved on this phone** line shows under the name; tap it for the sync details.
Everything still saves on the phone and goes to the laptop at the next sync.

Tap the bar at the bottom to change the main tab. Swiping sideways moves between the tabs inside it, and never to another main tab. With the phone on its side, the tabs move to the left edge.

**Forms keep what you typed.** Dragging a form does nothing. Going back or tapping outside a half-filled form asks
"Close without saving?" first; an empty form closes at once, and **Cancel** always closes. A question you started under
**Ask for help** or **Identify** is still there if you go to another page and come back.

**Your own names.** Give any animal, flock, plot, plant, hive or store a name with **Edit** (or **＋ Give it a name**) and it
is shown first everywhere. Its number, like `CHK-26-B001`, never changes: it stays underneath, on the QR label, and can
be searched.

**Swiping a row never changes anything by itself.** It slides aside to show a button (Watered, Done, Cancel, Remove);
tapping the button asks first, and most changes can be undone for a few seconds. **Hold a row** to pick it, tap others to
add them, and act on all of them from the bar at the top.

**Tap an entry in a history to read it in full.** **Hold it** (an animal's, flock's, hive's, plant's or store's, a plot's work log, or a feed's entries) to
change its day, numbers or notes, or to delete it. Head counts, stock and money follow. Owners and managers only.

**Every form has a day**: Today, Yesterday, or any earlier day from a calendar, so a week can be entered in one sitting.

The **+ Add** button offers what fits the page you are on:

**Each animal, flock, plot and hive shows only its own details.** Opened from a chicken flock, Vaccines lists only chicken vaccines and
what that flock is due; medicines, waiting days, feed, places and money categories are narrowed the same way, and a new medicine or
vaccine is saved for that kind of animal. **Past trees** opened from a plot lists only that plot's. **Each animal and each batch has its own
vaccine schedule**: it starts as the farm's list for its kind, and what you add, change or switch off there counts only for that animal
or batch. A batch split off another, or a bird kept from it as a breeder, starts with the same schedule.

- **Today** (or Animals with **All**): everything, under headings. *Every day*: eggs, milk, feed used, a water test. *Health*: medicine or
  deworming, vaccines, weight, sick or well. *Breeding*: heat, mating, pregnancy check, a birth, eggs hatched. *Money*: feed bought, an expense,
  money received. *Planning*: a reminder, a farm plan, a breeding plan. *Leaving the farm*: a sale, a death. *New on the farm*: an animal, flock, breeding bird, fish batch, bee box, crop plot, house
  plant, feed or other stock, shed, pen or pond, compost bed, fodder store.
- **Animals with one species chosen**: the ones that fit that species. **Fish** also get the water test, and are weighed by a sample.
- **An animal's or flock's page**: entries for that one, already chosen, also a move to another place, slaughtered or given away; for a
  flock more added, a new stage, splitting it, or keeping one as a breeder. The **Work log**, **Health** and **Money** tabs have their buttons on the page too.
- **Crops**: on **House plants**, identify a plant from a photo or add one by typing its name; on **Compost**, a new bed; on **Plots**, a new plot, an expense or money received; on a plot's page **log work**.
- **A hive's or a compost bed's page**: **Edit** changes its details, and **Split** makes a new hive from a strong one.
- What only owners and managers may add (new plots, places, hives, stock, income) is left out of a worker's menu.
- **On any animal, flock, hive, plot, house plant, compost bed or store**: **📝 a note**.
- **Everywhere**: **🔔 a reminder**, on the animal, flock, hive, plot or plant whose page you are on, or on the farm.

**Notes**: every animal, flock, shed, pond, hive, plot, house plant, compost bed, store and feed item has a **Notes** tab for anything worth
remembering, such as habits or what the vet said. Tap a note to change or remove it. The team shares them, they sync with the laptop,
and your assistant can look things up in them.

**Sheds and ponds** (Home, under Quick actions, or the button on Animals): give a shed, pen or pond its length, width and the animal it is
for, and the app says how many full-grown animals it has room for, under the roof and in the yard. Its page shows who lives there, what was
invested in it, repairs and running costs, and its own notes. A crowded shed is flagged on the page and among the reminders. You can set your own
limit instead. The space for each animal comes from `internal/catalog/housing.json`, which names its sources and says where a value is only a
typical one.

**Plan a farm** is for land with nothing on it yet. Choose the shape of the land and type its sides in feet or metres: a
rectangle, an L-shape, a triangle, four uneven sides (one measurement across fixes the shape), or **walk round it** for any other shape, giving
each side's direction and length. The land is drawn as you type. Add up to 8 separate pieces, and the house, well or trees already standing there,
which the sheds keep clear of. If you know only the area, that works too, as a guess. Then the side the road is on, and the animals you want, with
numbers or "as many as fit". The app draws the farm to scale with north at the top: each shed with its size, open yard and direction
(long sides facing north and south), ponds, the feed store, the sick pen and the dung heap. Below it are how many of each animal fit, feed, fodder and
water, the land needed to grow green fodder, workers, the building and feed cost at the prices you give, the distances to keep and what to do
first. When not everything fits, the numbers you typed come first and "as many as fit" shares what is left; the plan says which kind was cut, to how
many, and about how much land all of it would need. The same question always gets the same answer, in whatever order the animals are chosen.
**How it will look** shows the outlines in 3D, each marked with a picture of what it is for (the animal, feed, dung heap or sick pen), with a person 1.7 m tall for scale; drag it to look round. **See it on your own land** puts the same
outlines on your photo: drag the numbered marks onto at least four corners of the land, and the app works out where the photo was taken from. It is
right for flat ground and an uncropped photo; on a slope it is only a rough picture. The photo is never saved or sent anywhere. A home yard (under about 10 cents) is planned as one:
sheds stand against the fence with a path between them. If all the animals would fit when some are kept another way, the plan says so. Cages for rabbits, quail and
hens can stand one above another, with paths between the rows to work from, and the 3D view shows them. A plan can be saved, changed, and turned into sheds on the farm with one button. It is guidance, not a building permit or an engineer's
drawing.

**Plan breeding** works back from what you want to sell. Choose the animal from the list (35 kinds: poultry, livestock, bees, food fish and prawns, and aquarium fish),
how many to sell and how often (every month, 3 months, 6 months or year), the age you sell them at and how many females go with each male. The app answers with the parents needed (whole sets of one male and
his females for birds), the eggs to set each week or the matings each month, the size of the incubator and brooder, the room for each group, the
feed for each stage of life, vaccines and other needs, and a month-by-month chart up to the first month with everything to sell. Some of the young
are kept back to replace old parents, and that is counted. The usual figures come from `internal/catalog/breeding.json`; where a source was found it
is named, and the rest are typical values. Your own egg, hatching and loss counts, under **I know my own results**, make the plan far better. The
last answers stay on the phone; nothing is added to the farm. Your assistant can work out the same plan.

**Reminders** are notes with a day and an optional time, like "Replace the queen tomorrow at 7". Each animal,
flock, hive, plot, house plant and compost or fodder store has a **🔔 Reminders** box at the top of its page, with
ready-made titles for that kind of thing. They can repeat (every day, week, month, year or few days); marking a
repeating one done brings back the next. **Today's tasks** on the Today page
holds only these: what you or your assistant added ("remind me to add fertilizer to the tomato plot tomorrow"), with
**✔ Done** and **⏰ Tomorrow**, and what is coming up. It lists the first four; **All reminders** has the rest. At its time the phone shows
a notice with the same two buttons (Android may hold it back by a few minutes to save the battery; without a time it
comes at 8 am). Reminders added on the laptop reach the phone at the next sync and get their notice too.

**New animal** gives it the next ID for its kind (such as DOG-26-0002) and, from its date of birth, its vaccination
schedule; its page opens so you can add a photo. A birth gives each young one its own ID with its mother and father.

**Families.** The **Family** page of a flock or an animal shows its parents, the flocks bred from it and its possible mates.
Give a flock a rooster, its hens, or the whole flock it was bred from. **Pick a breeder** takes one bird out of the flock with
its own ID, and it keeps the flock's family. Mates are checked against the family tree: relatives (same flock, parents,
siblings, grandparents, aunts and uncles, cousins) are marked in red, and choosing related parents gives a warning.

**Vaccines.** Each animal and flock has a **Vaccines** page: what was given and when, and what is due. **Given** records a dose
on the day it was given. **Vaccine list** (also under **+ Add**) holds the farm's vaccines by kind of animal: add your own, hold
one to change its ages and repeats, or switch it off. Check dates with your vet.

**Your land and its plots.** The **Crops** tab starts with your land: the total, how much is in plots and what is left. **＋ Add a plot** takes
some of what is left (or **Use all of it**) until every part is in a plot. After that the app says **Total land area is exhausted** and offers to
change the total. A plot's **Edit** changes its area, within the same limit. More crops inside a plot share its ground, so they need no free land.

**Several crops in one field.** A plot's **Crops** page adds more crops, each with its own planting day, stage and harvest, and
says whether each pair suits the other and why: shade, water, plant family, nitrogen, harvest times, and the intercrops that Tamil Nadu
Agricultural University advises. It is a general guide, not a promise.

**Trees are counted.** For mango, coconut, teak, banana and other tree crops, give the **number of trees** when you plant, or later on the
plot's **Trees** page. When some die or are replaced, tap **Died or replaced**: how many, the day, the cause, and what took their place (the same
kind, another crop of the plot, or a new plant). The number goes down by itself and nothing is deleted: **🗂️ Past trees** on the Crops tab
lists every lost tree of the farm by kind, day, plot and cause. Hold an entry to correct or delete it, and the number follows.

**Trees by age.** Trees of one kind planted in different years are kept apart. Each planting is an age group with its own number, planting day and
stage: **sapling**, **still growing**, **yielding** (timber: **ready to cut**) or **old**. The stage follows the age and that kind's first harvest;
**Age and stage** changes the day or sets the stage by hand. **More planted** starts a new group, or adds to one of the same age, and saplings that
replace dead trees can be a new group too. With several stages, tabs show each one and how many trees it has. A coconut counts as old from 60
years; for other kinds only you can say so. House plants have a planting day and a stage as well, changed under **Edit**.

**Any crop by name.** Type a name to search the app's list of 88 crops, fruit, spices, flowers and timber trees. For
others, **Search the web** finds the plant's name and family (Wikipedia, Wikidata, GBIF and, with a key, Pl@ntNet), and **Look up how
it grows** asks your AI helper for its growing time and needs. Without one, type the days to harvest yourself. (Pl@ntNet
names plants; it has no growing times or companion-planting data.)

**Feed.** The **Feed** tab shows what is left and for how many days. Use is taken from what you log; on days without a log it
is worked out from the number of animals and what they usually eat. Choose which animals eat a feed, and the kg in a bag, with **✏️ Edit**.
Tap **➖ Used** on a feed to log the day's use there and then, in **kg or bags**: one tap fills in the usual amount or last time's, **Who ate it**
can be all of them or one flock or animal, and **Same for all … days** fills in the days that were missed. Feed kept in bags is shown in kg too, and
the form says how much it leaves in store. The **＋** button's *Feed used* opens the same form, with the flock or animal you came from chosen.

**Sales** take the buyer's name, phone and email (all optional; a phone or email needs a name). A sold animal's
page shows them with **📞 Call** and **✉️ Email** buttons, which open the phone's dialler or mail app. Everyone you sold
to is listed on the web app's Money page, and the assistant's  tool finds them by name, phone or email.

**Settings, under Look**, offers three looks: **Navy & silver** (deep navy, brushed silver and a still background: what
the app starts with), **Farm scene** (leaf green over a moving farm) and **My photos** (your phone's wallpaper colours over a
slideshow of your own animals). Each can follow the phone, or stay **Dark** or **Daylight**. The choice is kept on the phone.

**Removing an animal** (managers and owners, at the bottom of its page) never deletes it: it moves to
**🗂️ Past animals** (on the Animals tab, and in Settings, under Farm) with everything kept: breeding, vaccinations,
treatments, money and photos, for a buyer or your own records. Animals that were sold, died or were given away are
there too. A removed animal can be put back with **↩️ Put back on the farm**. Every animal, flock, plant, plot and task in the lists opens its
own page; the arrow at the top or the phone's back button returns.

| Tab | |
|---|---|
| 🏡 Today | **Today's tasks** (only the ones you or your assistant added; tap one to open what it is about), **Say what you did**, **Your farm** in numbers (tap one to open it), **money** for the last 12 months for owners and managers (tap a line to see the entries behind it), and **shortcuts**, with **🧭 All pages**: every page, group by group |
| 🌽 Feed | **Feed stock**: how long each feed lasts, what it costs, buying and using, feed prices. **Fodder**: silage, hay, straw and green fodder, and how long they last. **Grow feed**: what you can grow for your own animals |
| 🐄 Animals | Species down the left; tap one to list its animals, flocks and batches, or search by tag or name, or tap 📷 to scan a QR label. Tabs split the list by age (calves, heifers, adults), and into **In milk**, **Pregnant** and **Sick or apart**. The strip at the top opens **Past animals**, **Sheds and ponds**, **Vaccines**, **Early warnings**, **Deaths** and more. An animal's or a flock's page has **Overview**, **Work log** (feed, vaccination, disease, labour and the rest, each in its own tab), **Health**, **Family**, **Money** and **Notes**. **✏️ Edit** changes name, ear tag, breed, sex, birth date and notes |
| 🌾 Crops, **House plants** | **📷 Identify a plant from a photo**: take a photo or pick one; the laptop's local agent names it and gives care for your climate, then **Add to my plants** puts it on your list. Each plant's page has one-tap **Watered** and **Fed**, **Care**, **Work log**, **Details** and **Notes**, and **✏️ Edit**. Propagation batches |
| 🌾 Crops, **Plots** | Plots with day of crop, stage, harvest window and today's irrigation with one-tap **Watered**. A plot's page has **Overview**, **Care** (watering for 7 days and fertilizer), **Crops**, **Trees** (for tree crops), **Work log**, **Money** and **Notes**, and **✏️ Edit** for managers |
| 🌾 Crops, **Compost** | Vermicompost beds and compost heaps: what is making, ready to harvest and left to use |
| 🗓️ Planning | Everything about the future. **Plan a farm** and **Plan breeding**, your **reminders**, the farm plans you kept, and **Coming up**: births, eggs hatching, vaccines, harvests and your own reminders for the next 90 days, soonest first, with a tab for each kind |
| ▭ The strip at the top | Every section's pages side by side: slide it sideways and tap one. **Money** has **Orders and dues**, **Workers and wages**, **Selling prices** and **What earns most**, for owners and managers. **Planning** has **Best time to sell** and the **Weekly report**. **Crops** has **What to plant next**. Orders, workers, reminders, plots and products have tabs under it by where each one stands, with how many. Hold a payment or a past crop to remove it |
| 🎤 Say what you did | On **Today** and the + button: speak or type "Hill flock ate 5 kg today" in English, Tamil or Hindi, check what the app understood, then save. The speaking part uses the phone's own speech service, which may send the sound to its maker (Google on most phones); typing doesn't. The words show as you say them, and pauses are fine: press **I have finished** when you are done, or it goes on by itself after 10 seconds without a word. The app asks for the microphone the first time you tap **Speak**, and listens only then. |
| ⚙️ Settings | One page of cards: **Sync** (when it last synced, **Sync now**, pair or unpair), **Look**, **Language** (English, தமிழ் or हिन्दी), **Farm** (switch farm, **All features**: the full Farm Manager running on the phone), **Assistant**, **Notifications** and **About** |
| 🔔 | **Tapping a pop-up opens what it is about:** the disease report, camp or scheme, the feed that runs out, the vaccine, the plot, the reminder or the website order. Several at once come as a bundle; open it to tap one |
| 🔔 | Each morning from 5 am, a notice with the plots to water today, when and how much, and the ones to skip because rain is coming. The phone checks the forecast itself, so it works without the laptop (Android asks once for permission to show notifications) |
| 🚨 Alerts | **Disease** (outbreaks from government and official reports), **Vaccines** (doses due for your animals, and free vaccination camps), **Schemes** (subsidies, loans, insurance, training) and **Care** (what the app works out from your records). Each finding shows the day it was published, or the day it was found when the page gives none, newest first |
| 🌅 | One farm update each morning from 6 am, only when there is something new: disease alerts and free camps or schemes found by the laptop's nightly check, and vaccines due this week or overdue, with the disease each one prevents. **Each is told once**; after that it stays under the bell. New alerts or schemes found during the day (for example after **Check now**) are shown as soon as the phone sees them, but never between 10 pm and 6 am. The phone gets the night's findings at its first sync with the laptop |

**QR labels:** a label made on the phone holds just the tag (`farm-manager:COW-26-0002`), so it works
wherever it is scanned. The scanner is Google's, in Play services: the app needs no camera permission and
sees only the code. Labels printed from the laptop's web app hold a link and scan the same way.

**Photos** are shrunk to 800 px and re-saved before they're stored, which drops their location data. They
sync between the phone and the laptop like everything else.

**Languages:** buttons, headings and labels are translated; names, notes, care advice and alerts stay as they
were written. The Tamil and Hindi are a first version: corrections from native speakers are welcome
(`Words.kt` and `WordsMore.kt` in `android/app/src/main/java/app/farmmanager/`).

**Animal and crop stickers** are the app's own, in colour, drawn in `android/stickers/colour.py` (the large animals in `large.py`) and packed as a small font by `build.py`
in the same folder. `draw.py` has the one-colour shapes a very old device falls back to. `logo.py` there draws the logo for the phone and the web app.

Plant identification needs the laptop: the phone sends the photo (shrunk, with its location data removed)
over the paired link, the laptop hands it to its local agent, and the answer comes back at the next sync.
On a phone that isn't paired, the Identify screen says so.

### Ask for help with a disease or pest

**🩺 Ask for help** is on the page of every animal, flock or batch, plot, hive and house plant, on the Animals and Crops tabs
(for every animal of a kind, or all crops), and under +. Describe what you see, add up to 3 photos, and tap **Find the cause
and remedy**. The answer lists how fast to act, the likely causes and how to tell them apart, organic and home remedies,
medicines and chemicals with amounts and waiting times, and the pages it comes from. It is in the app's language and stays on
that page; a manager can delete it. Medicines that need a vet are marked.

The phone's own AI key answers if there is one, and otherwise the paired laptop's AI helper, which can take a few minutes.
Pl@ntNet looks at crop photos first. A local model without picture support can't see photos: the answer says so. Laptop and phone need the same app version to sync.

### Photo slideshow and framing the head

In the **My photos** look, the background is a slow slideshow of the farm's own animal photos, each zooming in on the
animal's head and fading into the next (it stays still if the phone's animations are turned off). After adding a
photo, a **🎯 Frame the head** box opens: drag it over the head and pinch to resize. With a cloud or local model,
**✨ Find the head for me** places it. Photos without a frame show their middle. With no photos the page stays plain.

### Your own AI on the phone

Settings, under Assistant, takes your own key for Claude, OpenAI or Gemini, so the phone does every AI job without a laptop. See
[AGENT.md](AGENT.md#option-2-your-own-claude-openai-or-gemini-key-built-in-paid-per-request). **Ask your farm**, on Today and in All pages,
answers questions from your records with that key, or through the paired laptop.
The overnight check runs while the phone is online after 2 am; Android may delay it, and a check that runs longer
than about 9 minutes finishes on a later turn.

## First start

- **Pair with my laptop:** brings your farms from the laptop. On the laptop open **Farm setup → 📱 Phones →
  Pair a phone**. Type one of the addresses it shows into the phone, check the long fingerprint on the
  phone matches the laptop's screen, then type the 8-digit code. The phone signs in as your laptop account.
- **Start on this phone only:** make your account and farm on the phone. Pair later if you like; the
  farms then merge.

## How syncing works

- The phone syncs when the app opens or comes back to the screen, when you tap ↻ or **Sync now**, and in the
  background about every 15 minutes (Android's shortest interval) while it has a network. If the laptop is
  off or away, it simply tries again later.
- Every change is recorded with when and where it was made. Both sides send what the other hasn't seen.
- **Same record changed on both:** the later change wins.
- **New animals on both with the same number** (both made GOT-26-0002 while apart): the laptop keeps its
  own, and the phone's is renumbered to the next free number (GOT-26-0003). The phone shows which.
- **Flock and fish-batch counts** are worked out from the events, so losses logged on the phone and on the
  laptop both count.
- **Removals** travel too.
- The phone gets the farms where your account is **owner or manager**. Farms where you are only a worker
  stay on the laptop.

## Security

- The phone and laptop talk over TLS 1.3. The laptop makes its own certificate; the phone pins it by the
  fingerprint you checked while pairing, so nothing else can pretend to be your laptop.
- The pairing code works once, for 10 minutes, with 5 tries. The phone then holds a token that the laptop
  stores only as a hash. Forget a phone on the laptop and its token stops working at once.
- The laptop's phone link answers only home-network, loopback and Tailscale addresses.
- On the phone, the engine listens only on 127.0.0.1, and its own routes need a token kept in the app's
  private files. The database and token are left out of phone backups.
- No analytics, no ads. Permissions: internet and network state, to reach the engine and your laptop.

## Laptop setup

The phone link is on by default at port **8445** (`-link :8445`, or `FARM_LINK`; `-link off` turns it off).
The certificate is in `link-cert.pem` and `link-key.pem` next to the database: keep them with the database
if you move it, or phones will have to pair again.

Windows asks for, or blocks, incoming connections. Allow Farm Manager for **private** networks only. In an
administrator PowerShell:

```powershell
New-NetFirewallRule -DisplayName "Farm Manager phone link" -Direction Inbound -Protocol TCP -LocalPort 8445 -Profile Private -Action Allow
```

Make sure your home Wi-Fi is set as a **private** network in Windows settings.

### Sync anywhere with Tailscale (recommended)

[Tailscale](https://tailscale.com) gives each of your devices a fixed address (100.x.y.z) that reaches the
others wherever they are online, encrypted between your own devices. With it, the phone syncs at home and
away, with no change to your router and nothing opened to the internet.

1. Install Tailscale on the laptop and the phone, and sign in to the same account on both.
2. On the laptop, open **☰ More → 📱 Phones → Pair a phone**. The address marked **Tailscale** comes first.
3. In the phone app, pair with that address. Already paired over Wi-Fi? Use **Settings, under Sync:
   🔀 Change laptop address** and type the Tailscale one: no new code, and the laptop is checked by its
   certificate, so no other computer can take its place.

Windows puts the Tailscale network in the **private** profile, so the firewall rule above covers it.

### Start it at every login

To have Farm Manager running whenever you are logged in, like a service, run this once:

```powershell
.\scripts\autostart.ps1
```

It starts `scripts\run.ps1` with no window. Settings go in `data\settings.env`, one `NAME=value` per line, for example:

```
FARM_PLANTNET_KEY_FILE=data/plantnet-key.txt
FARM_LOCAL_MODEL_URL=http://127.0.0.1:8642/v1
FARM_LOCAL_MODEL_KEY_FILE=data/hermes-key.txt
```

The server's messages go to `data\server.log`. To take it off: `.\scripts\autostart.ps1 -Remove`.

**Phone on a USB cable (testing):** with USB debugging on, run `adb reverse tcp:8445 tcp:8445` and pair with
the address `127.0.0.1`. Nothing is opened on the network; the tunnel ends when the cable is unplugged.

## Build

The customers' app, Farm Shop, is built separately: see [Website shop](SHOP.md#the-customers-phone-app).

You need Android Studio (it brings the SDK and Java) and Go. Open the `android` folder once so it writes
`android\local.properties`, then:

```powershell
$env:JAVA_HOME = "$env:ProgramFiles\Android\Android Studio\jbr"
cd android
.\gradlew.bat :app:testDebugUnitTest :app:assembleRelease
```

The build first compiles the engine for Android (`GOOS=android GOARCH=arm64`) into
`app\src\main\jniLibs\arm64-v8a\libfarmengine.so`. Set `GO` if Go isn't in its usual place. The app runs on
arm64 phones (nearly all phones from the last several years). It doesn't run on the x86_64 emulator.

The on-screen tests do run on an emulator, because they use saved replies of a made-up farm instead of the engine:

```powershell
$env:ANDROID_SERIAL = "emulator-5554"
.\gradlew.bat :app:connectedDebugAndroidTest
```

They cover the gestures, and walk every page at small, narrow, large, sideways and tablet sizes, with large text, and in
Tamil and Hindi, failing if a button, tab, chip or amount is cut, wraps or runs off the side. They change the display's size, so
always name the emulator when a phone is plugged in too.

The app is `android\app\build\outputs\apk\release\app-release.apk`. Without your own key it is signed
with Android Studio's debug key, which is fine for your own phone, but Android won't update it with the released app, or
the other way round. To keep updating it from another
computer, make a key in `%USERPROFILE%\.farm-manager-signing\release.p12` (alias `farmmanager`) with its
password in `password.txt` next to it; the build finds it.

```powershell
& "$env:LOCALAPPDATA\Android\Sdk\platform-tools\adb.exe" install -r android\app\build\outputs\apk\release\app-release.apk
```

Back on the phone closes the laptop page or an open animal, then returns to Today, and only then leaves the app.
