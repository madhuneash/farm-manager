# Changes

## Not released yet

From a test as a British smallholder with sheep, goats, hens and house plants.

- **The farm assistant** finishes its answers, looks at the house plants, animals in young and early warnings with every question, and no
  longer gives way without checking the record. Asked about a poisonous plant near animals, the app adds the plant guide's own warning.
- **Pasture and hay** are grass, not a crop with a harvest date, and have their own advice.
- **A flock and single animals** of one kind can be kept side by side.
- **Weight loss** is an early warning, and an urgent one when the animal is in young.
- **Britain and other cool countries** get their own breeds, crops to plant next, and a goat vaccine for Britain.
- **House plants:** care guides for basil, mint and rosemary, and boxes for the potting mix, cold draughts and misting.
- **Asked first:** the same ear tag twice, care logged before the plant was yours, a medicine with no name, and a harvest from a plot that
  was never sown.
- **Forms fit the country:** couriers, feeds, illnesses, vaccines, usual prices, tax numbers and address boxes are the farm's own country's.
  British couriers have a tracking link.
- **The add-animal form** starts with no animal chosen when you keep more than one kind, and the phone's has a box for the ear tag.
- **Website orders** stay open after each step. The shop says how many are held back because they would be past their date by delivery day, and
  tells you at once when something you put on sale can't be bought yet.
- **For customers:** the date of a refund, and a checkout that no longer stumbles over an empty postcode.
- **Invoices** show pence on every line. Eggs keep 28 days in Britain and the EU.
- **On the phone, a form keeps what you typed** when you answer "No, don't save" or the entry is refused. Save works with one tap after typing a
  number, long animal lists fold away once you have chosen, and an individual animal can be given its own leg ring or ear tag.
- **Selling an animal still in its medicine's waiting time** asks first, and names the day its meat can be eaten.
- **A harvest bigger than the plot can give** is questioned with a limit for each kind of crop, counting the past year's harvests.
- **"Say what you did" reads prices** in pounds, dollars, euros and pence: "Sold 12 eggs for 3 pounds" is £3, not £12.
- **Clearer words:** Eggs and Milk instead of "production", dates written out, and years for a grown animal's age.
- **Web reading can't be steered by a hostile page:** with `FARM_SEARCH_URL`, a local model searches and reads through Farm Manager with two tools and
  no others, opens only public pages the search found, and never sees hidden text. Every AI prompt says that outside text is never an order.
- **Attack tests:** every address and form of the farm, the shop and the assistant's tools is now tried with SQL injection.
- **"Sell elsewhere" fits the country:** the country's own Amazon and no IndiaMART, GST or FSSAI outside India. In Britain it says that plants sold
  online need a plant passport and that food needs a registration with the council.
- **Starting a farm in Britain:** the plan names the holding number, the registration of every hen, and planning permission.
- **Bluetongue vaccines** for sheep and cattle in Britain, off until you turn them on.
- **An empty reply from the AI** is asked about again instead of being shown as "nothing found", and a camp or scheme named from the search results
  is checked by opening its page instead of being left out.
- **A disease that must be reported by law** puts the phone call first, with the number for the farm's part of the UK, and names no medicine or dose
  until the vet or the authorities have checked the animals.
- **An AI answer closed too early** is read to the end, and an urgent one without any steps is asked for again.
- **Market prices** given for a bushel, hundredweight, tonne or pound are turned into kilos; one for a box or bunch is left out.
- **Products to sell** never include alcoholic drinks, which need a licence.
- **"Identify a plant" on the phone** is fully in Tamil and Hindi.
- **Put right:** a due date a day early in summer time, weeks compared when one had few entries, and grown dogs shown as still growing.

## 1.3.0

Released on 2 January 2027.

- **Tamil and Hindi on the laptop and the shop's website,** not only on the phone. Long reference guides are still in English.
- **Sales take from your stock:** choose what was sold, and the count, the money and the customer's dues follow. Animals, young plants and sales to
  be paid later can be said in a sentence too.
- **Waiting times after medicine** are kept for milk, eggs and meat, and nothing from a waiting animal can be sold or packed. Without a known
  time, the legal minimum is used.
- **Refund some items or an amount,** put them back in stock, and give a credit note. Customers can cancel before you start to prepare.
- **Invoices** show HSN codes and GST, when you have added your GSTIN.
- **Costs are shared fairly:** by what each animal eats and by each crop's land.
- **Palms and trees** are fed and watered by their age, and a field gets one watering reminder whatever grows in it.
- **Sheds** count young ones as needing less room, and cages can stand one above another.
- **The customers' phone app** is a download: it asks for the shop's address.
- **The phone sends new entries** even when you close the app right away, and shows the weather the laptop fetched.
- **Safety touch-ups after a security review:** every column of the money export is protected from spreadsheet formulas, names and
  notes have sensible length limits, impossible dates (like the year 0) are refused, and a shop behind more than one proxy can be told
  how many to see the real visitor's address.

## 1.2.0

Released on 1 January 2027.

- **Set up in a minute:** language, farm name and animals are asked in the app itself, with no account needed on the phone. Home then shows
  first steps.
- **No edit is lost in a sync:** each box of a record is merged by itself. When both sides changed the same box, the newer stays and a notice says so.
  Update the laptop and the phone together: until both have this version, they wait to sync.
- **Each farm has its own time zone,** used for "today" everywhere, by the assistant too.
- **Mistakes are caught:** impossible entries are refused with the reason, and unlikely ones ask "Is that right?". On the phone, a refused
  entry keeps its form open.
- **Say several things in one sentence,** and ask the farm to note something: it opens the filled-in entry for you to save.
- **More to sell** also lists what animals, bees and house plants give.
- **Faster with years of records:** Home, Money and long lists, and pages are sent compressed. Shop and order pages are never kept in the browser.
- **Product photos are checked in under a minute** with a local AI model, which now sees the picture directly. How others show the product is added later.
- **The shop's assistant** says when it has no figures for a food, and knows common products by their Tamil and Hindi names without an AI model.
- **Post to Amazon and Instagram with one press,** from the web or the phone, once you connect your own account. Instagram shows the photo and
  words at once. Amazon first checks the product and asks for what it still needs. Nothing is posted until you press Post, and nothing is posted
  twice. When your shop has fewer than Amazon offers, Amazon's number is lowered by itself. Orders made on Amazon don't come in yet.
- **One box to pick from or type into:** most drop-downs no longer have "Other" and a second box. Choose from the list or type your own.
- **Settings on the phone has tabs:** Farm, Assistant, Look, Sync, Notifications and About.
- **Everything lines up:** tick boxes with the first line of their words, and buttons and boxes that stand side by side, at every text size.
- **Sell elsewhere:** a new tab under Website shop, on the web and the phone, for Amazon, IndiaMART, Facebook Marketplace and Instagram. Every
  product and everything a crop can give shows which of them takes it, why, and the rule. Each market has numbered steps for opening an account.
  The title, description and details are prepared, by the agent if you like, then copied with one press and the market opened. On the phone,
  Instagram opens with the photo ready. You always press Post yourself.
- **Product photos are checked:** the agent says what a photo shows and whether it is the product. A wrong one can't be used. A photo can be made
  square, brightened and given a plain white background, always shown before and after. Common products can use an openly licensed picture,
  with its maker's name.
- **A key for cutting out photos** can be added on the phone, under Settings, or on the laptop: your own Gemini or OpenAI key, used only when you press
  the paid button, with a monthly limit. Your local AI keeps doing everything else.
- **Oil, copra, jaggery, flour and other dry goods** have their own keeping times. Coconut oil was treated as a fresh vegetable.
- **Shop customers' details are encrypted:** names, emails, phone numbers and addresses, also in orders and emails, each customer with a key of
  their own. Existing records are converted at the first start. Write down the **recovery key** under Website shop, Setup: it is needed on a new computer.
- **Passwords use Argon2id,** for the farm and the shop. Older ones move over at the next sign-in.
- **Your account in the shop and its app (1.1.0):** saved delivery and billing addresses can be seen, changed and removed, and customers can
  delete their account.
- **After 3 years** finished orders and their emails move to an encrypted archive file and leave the database.
- **Orders and dues, Buyers and Money** show the website order number instead of the customer's name and address.
- **A work log for every animal, flock and house plant:** it takes the place of History and is split like a plot's. Animals and flocks have
  Feed, Vaccination, Disease and Labour, then Milk, Eggs, Medicine, Weight, Vet visits, Cleaning, Breeding and Changes as they are used.
  House plants have Watering, Fertilizer, Labour and Harvest, then Repotting, Pruning and Pest spraying. Each tab has its own button to
  add an entry, and most show the last six months. What labour, a vet or a medicine cost is saved in Money for that animal, flock or plant.
- **Slim tabs inside a page too:** what splits a list, such as All, Income, Running costs and One-time costs in Money, is one slim row of
  tabs with how many are in each, not separate buttons. The same for alerts, vaccines, past trees, time spans and farm setup.
- **Swipe between tabs:** swipe left or right to go to the next or the previous tab, first inside the page and then along its section, but
  never to another main tab. A short swipe on a row still shows its own button. Pages where you have typed something don't move. On the phone, and on the web pages
  with a touch screen. The page follows the finger with the next one beside it, glides on when let go, and goes back after a short drag.
- **Trees by age:** trees of one kind planted in different years are separate age groups under a plot's Trees, each with its own planting
  day, number and stage: sapling, growing, yielding (for timber, ready to cut) or old. The stage comes from the age and that kind's first
  harvest, or the farmer chooses it. More planted trees, and saplings in place of dead ones, can start a new group.
- **The weather says where it is for,** and **Change place** shows the forecast of any other town, village or PIN code. That only looks: the
  farm's own place, its warnings and its watering stay the same until it is changed with its own button.
- **The public demo** shows the newest parts: trees of two ages, work logs for animals and house plants, and a made-up forecast with places to look up.
- **Names in the sideways menu** are no longer cut off on phones with Android's three buttons. One press of Back closes the
  notifications.
- **Farm Shop app 1.0.1:** every item's box is the same size, with its picture, name, price, stock and button in the same place. Labels such as
  "Adults · For meat" sit on the picture.
- **House plants by age:** each can have the day it was planted or rooted and a stage: young, growing, full grown or old.

## 1.1.0

Released on 31 December 2026.

- **Tabs in place of long lists and rows of buttons, on the phone and the laptop:** every section has its pages in one strip at the top. Website
  orders are split into To pack, Packed, On the way, Delivered and Cancelled; the farm's orders into To deliver, To be paid, Finished and
  Cancelled; workers into Days worked, Wages, Payments and Left work; reminders into Late, Today, Coming up and Done. Plots, products, sheds,
  hives and compost have tabs too, each with how many are in it.
- **Animals by age:** calves, heifers and adults, or chicks, growers and adults, each in the animal's own words, with tabs for those in milk,
  pregnant or sick. Animals move on by themselves as they grow. Past animals are split into sold, dead, and given or removed.
- **A paw print for all animals** on Home, and a **grey microphone** for "Say what you did".
- **A shorter Home and grouped pages, on the phone and the laptop:** Home keeps today's tasks, your farm in numbers, money and shortcuts.
  Alerts moved to the bell at the top. Records are split into parts (Overview, Health, Money, History, Notes and so on), related pages
  open from icons, and nothing is listed twice on a page.
- **Money in one place:** tap the money on Home to see income and costs together on one page, by month, with what is left. Tap an entry to
  read it in full, or a button to see only one kind.
- **Tabs in place of buttons:** the parts of an animal, flock, plot, plant, hive, shed, feed or store are one slim row of tabs that slides
  sideways, instead of rows of buttons.
- **The work log is split by kind of work:** harvest, labour, fertilizer and irrigation, then spraying, weeding, pruning, ploughing and sowing
  once used. Each shows its last six months. Labour keeps the work done, how many people and what was paid, which goes to Money.
- **Clearer wages in Tamil:** what you paid a worker was worded like money coming in. The phone now says "Paid this month".
- **Readable tabs in the evening:** on the laptop, the names in the row of pages at the top were white on white at dusk and at night.
- **Speaking waits for you:** pauses no longer end an entry. Press **I have finished** when you are done; after 10 seconds without a word it
  goes on by itself with what you said. On the phone and the laptop.
- **Speaking an entry shows the words as you say them.** The phone app listens itself, and says what went wrong if it can't: the internet, the
  microphone or the language. The phone's own speech window is still there as a second way.
- **Ask for help about any animal:** a drop-down lists every kind the app knows, not only those on your farm, so you can ask for a friend.
- **Arrows, ticks and other signs are drawn by the app,** because some phones showed odd letters in their place.
- **Logs and costs open in full**, and a cost logged for a plot shows on that plot's own page.
- **"Say what you did" knows 29 kinds of entry:** harvests in the crop's own unit, medicines, vaccines, sickness, matings, births, sales, watering,
  fertilizer, spraying, honey, compost, feed bought, notes and more, besides feed, eggs, milk, weights, deaths, money and reminders.
- **Your own assistant can keep the logs:** over MCP it can add entries and correct them, after showing you what it would save. It can't delete.
- **Send orders within 5 days:** two days after a delivery order is placed the order agent sends a high-priority alert, again on the last day, and
  once more if it is late.
- **Ask for address labels:** your assistant and Ask your farm can send them to the printer connected to the laptop, or tell you none is connected.
- **Tap an alert, see that alert:** each pop-up on the phone is its own, and opens the disease report, feed, vaccine, plot, reminder or order it is about.
- **Harvests in the crop's own unit:** coconuts are logged in nuts, bananas in bunches, timber in tonnes or cubic feet, paddy in bags. The app works
  out the kg from about what one weighs, which you can correct. See [docs/HARVEST-UNITS.md](docs/HARVEST-UNITS.md).
- **New crops look after themselves:** when you add a crop, the AI agent finds how its harvest is counted and what it is sold as, and the forms
  follow. The laptop does this in the background and the phone gets it at the next sync.
- **New microphone icon** for "Say what you did", drawn in the app's own style on the phone and the laptop.

- **Delivering website orders:** mark an order delivered in one step, from Website shop or Orders and dues, after a pop-up that shows the
  address. Add the courier, tracking number and bill number if you have them; customers see them in My orders, with a tracking link.
- **Farm Shop, an app for customers:** an Android app for your website shop. Customers can search, order, pay, follow orders and ask the
  assistant. See [docs/SHOP.md](docs/SHOP.md#the-customers-phone-app).
- **Choose your cloud AI:** use your own key for Claude, OpenAI or Gemini, and pick the model. Each does every AI job in the app.
- **Ask your farm:** ask about your own records, on the laptop or phone. It can also add reminders.
- **Shop assistant:** customers can ask about products, nutrients, delivery and their own orders. Product pages show typical nutrition.
- **Address label:** print a label for the parcel from any order that is delivered, on A4 or a 4 × 6 inch label printer.
- **Two addresses:** customers can have an order delivered to one address and billed to another. Both show on the order and invoice.
- **Sold, but still here:** animals, flocks, plants and compost sold on the website show "sold, waiting for handover" until you hand the
  order over, because the farm's own count goes down only then.
- **Public demo:** `farm-manager -demo` lets anyone try the farm and its shop from a link. Each visitor gets a made-up farm of their own,
  and nothing is sent to other services. See [docs/DEMO.md](docs/DEMO.md).
- **Website shop:** sell from the farm's own records on a website for customers. Stock follows what you log, each item in a cart is
  held for 20 minutes, and paid orders fill in Orders, Buyers and Money. See [docs/SHOP.md](docs/SHOP.md).
- **Shop on the phone:** a Shop tab with the products, orders, order agent and setup, working live through the laptop. It tells you
  about new orders, and about food that is close to expiring.
- **Shop stock:** choose how many to sell, never more than you have logged. Food comes off the website by itself when it expires.
- **Animals by live weight:** sell for a price per kg. Customers see about what it costs, you weigh before it leaves, and the rest is
  paid or refunded. Choose chicks, young ones or adults, and whether adults are for meat or breeding. An
  order for several says that the weight is for all of them together.
- **What a crop is sold as:** choose from what the plant really gives, such as coconuts, copra or coir pith, and the unit it is usually
  sold in. The AI agent looks each plant up once; without it there is a built-in list. See [docs/SHOP.md](docs/SHOP.md#how-crops-are-sold).
- **Crop weights you can trust:** the built-in weight of one coconut, bunch and so on wins over the agent's. A weight only the agent
  gives is marked as not checked, and you enter your own before going on. Only the main crop counts as the harvest, never its leaves.
- **New large animals:** the cow, buffalo, goat, sheep, pig, horse, rabbit and dog are drawn from the side, without cartoon faces.
- **One add button on each page:** repeated add buttons are gone from both apps, and links that Settings and Today repeated on the
  phone. On Planning and Reminders, the phone's + opens the reminder form at once.
- **Tomorrow is tomorrow:** on the laptop, a new reminder's Tomorrow could be set to today in time zones ahead of UTC, such as India's.
- **Drop-downs instead of typing:** forms offer the usual answers and your own earlier ones, with **Other** to type anything else.
- **Evals:** the assistant's tools, and how well a model uses them, are scored on an invented farm. See [docs/AI.md](docs/AI.md#evals).
- **Easier to read:** titles and labels have strong contrast in the day, dusk and night themes, and birds, clouds and the moon no longer hide them.
- **Quick add, search and dialogs** are solid, with the page dimmed behind them.
- **Phone and tablet:** the bottom bar no longer shows the page behind it, pages scroll clear of the + button, and reminders and tables fit.
- **Faster start:** each page's code loads when it's first opened, 7 files at sign-in instead of 36. It all still works offline.
- **Signing out** now removes the farm data the browser had saved for offline use. Before, it stayed there.

## 1.0.0

The first public release.

- **Records** for cattle, goats, sheep, pigs, poultry, rabbits, dogs, horses, fish, bees, crops, trees and house plants.
- **Decisions:** early warnings, what earns most, best time to sell, deaths, weather for animals, a weekly report, feed that runs out.
- **Planning:** a farm drawn to scale on land of any shape, in 3D, and breeding plans for 35 kinds of animal.
- **AI, optional:** photo questions with checked sources, nine disease photo models, outbreak and scheme watch, prices near the farm,
  and MCP tools for a personal assistant.
- **Two apps that sync directly:** a web app for the laptop and an Android app that works with no signal, in English, Tamil and Hindi.
- **Windows installer**, a zip that needs no installing, and an Android APK.
