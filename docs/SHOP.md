# The website shop

Farm Manager can run a website where customers buy what you grow and raise. Its stock comes from your farm records, and paid orders
fill in **Orders & dues**, **Buyers** and **Money** by themselves.

It runs inside Farm Manager on the laptop, at an address of its own (`http://localhost:8090`), so customers can never reach your farm
pages. Until you open it, visitors only see that the shop is closed.

## Start

1. Open **Website shop** and go to **Setup**. Fill in the shop's name, address and phone, tick **Open**, and save.
2. Add where you deliver and when. Anything you don't deliver can still be collected.
3. Tap **Sell something**, or **Publish to website** on an animal, flock, crop or plant.

## How stock is counted

| What | Follows |
|---|---|
| An animal | Its record. It leaves the website when it is sold, sick, in quarantine, dead or reserved |
| A flock or fish batch | The number alive. You can sell only some of them |
| Eggs, milk, honey, crops | What you have logged and is still fresh. Milk and eggs inside a medicine's withdrawal days never count |
| Young plants, compost | Their own records |
| Ghee, dressed birds and other things you make | A number you keep |
| A box | Whatever is in it. It sells out when any part does |

A paid order lowers the shop's stock at once. The farm's own count goes down when you mark the order handed over, since the animals or
plants are still with you until then. Meanwhile their pages say how many are sold and waiting for handover.

Choose how many to sell with **How many**. It can't be more than your records have: ask for more and a warning offers the most there is.
What the family eats, breaks or is sold elsewhere isn't logged, so take it out with **Used or broken**. Every change is in the farm's
activity log.

## How animals are sold

Say how grown they are first. The app starts from their age, and you can change it.

| Stage | Sold for | Usual ways |
|---|---|---|
| Chicks, kids, fry and other little ones | Growing out | Each, 10 to 100 chicks, 100 or 1,000 fry, or by live weight for kids and lambs |
| Young ones | Growing out | Each, or by live weight |
| Adults | Meat, breeding, or to keep | Meat by live weight. Breeding stock each, as a pair or as a set of one male and his females |

Dogs, horses, cattle and buffaloes are never offered for meat, and nor are ornamental fish. The same flock can be sold in more than
one way: the products share one stock.

**By live weight** you set a price for a kg and about how much one weighs. Customers pay for that weight. Before the order leaves you
tap **Weigh** and enter the real weight. If it's heavier, the order shows what is still to pay. If it's lighter, it shows what to
refund. An order can't leave until it's weighed, or be handed over until what was overpaid is refunded. The invoice shows the weight.

## How crops are sold

Choosing a crop first asks what you sell from it, because a plant is rarely sold as "the crop": a coconut palm gives tender nuts,
coconuts, copra and coir, an orchid gives flower stems or potted plants, and spinach is sold as the whole plant.

- **The list** starts with what is usually sold from about 30 common plants, or from that kind of plant. When the AI agent is set up,
  it also looks the plant up online, which can take several minutes. What it finds comes first, with its sources, and is kept, so
  each plant is looked up once. **Look again** repeats it.
- **Sold by** offers the units that product is usually sold in: each, a bunch, a kg, a tonne and so on.
- **Other** lets you type a product or a unit that isn't there.
- **Stock:** what you log as harvest is the stock of the main product. Anything made from it afterwards, such as oil or coir pith, is
  counted by you, and the form names the machine it takes.
- **The weight of one** comes from the built-in list, even when the agent says otherwise. A weight only the agent gives is a guess, so you
  enter what one of yours weighs before going on. The built-in weight is a usual figure too. Weigh a few of yours and correct it, because the stock is worked out from it.

## Delivering an order

At checkout the customer's address has two boxes, both ticked: **Deliver to this address** and **My billing address is the same**.
Unticking one opens boxes for the other address, with a name for it. Customers who collect give one address, for the invoice.

The farm sees where an order goes in **Website shop**, and also in **Orders and dues**. **Mark as delivered** works from both, on the
laptop and the phone, and from any step: it asks first, because the customer is told and the farm's stock goes down. Steps can be
skipped, but not the checks: weighing, the balance, the animals' health check, and 8 weeks for puppies.

How it was sent is optional: the company, the tracking number and a bill number. They can be added or changed later too. Customers see
them in **My orders** and by email. For the companies in the list there is a button to their own tracking page. Only Delhivery and Ekart
take the number in the link, so on the others the customer types it in.

**Print address label** on an order makes the sheet for the parcel: the customer's name, address, PIN code and phone, the farm's address
for returns, the order and tracking numbers, and marks such as FRAGILE or LIVE PLANTS. It prints on half a sheet of A4, or on a
4 × 6 inch label printer. It doesn't say what is inside beyond those marks, and it doesn't replace the courier's own barcode sticker.

## The assistant

**Ask us** on every page of the shop opens a chat. It finds products that are in stock, tells what a food contains, lists food with a
nutrient such as iron, says whether you deliver to a postcode, and shows signed-in customers their own orders.

- **Nutrients** are typical figures for 100 g from the US Department of Agriculture's FoodData Central (public domain). Common farm
  foods come with the app; others are looked up online once, by name only. **Setup** lists what each product was matched to: hide a wrong one.
  Figures aren't tests of your food, and the assistant is told never to say that a food cures anything.
- **It can only look things up.** It can't order, cancel or change anything, and has no way to reach the farm's money, notes or other
  customers. Names, addresses, phone numbers and emails are never given to the model. Conversations aren't stored.
- **Numbers are checked:** an answer with a figure that no look-up gave is replaced by a plain one.
- **A cloud model:** with your own Claude, OpenAI or Gemini key set up, `FARM_SHOP_CHAT_CLOUD=1` lets the shop use it. Every customer's
  question then costs you money, so it stops at `FARM_SHOP_CHAT_MONTHLY_LIMIT` requests a month (500 unless you change it).
- **The model:** set `FARM_SHOP_CHAT_URL` to a bare model. Never use the address of your own assistant: strangers would be writing to it.
  With no model, or when it is busy, fixed rules answer the usual questions.
- **Turn it off** in **Setup**, on the laptop or the phone.

## Selling in other markets

**Sell elsewhere** is for Amazon, IndiaMART, Facebook Marketplace and Instagram. Outside India it leaves out IndiaMART and uses the country's own Amazon, where there is one. Only the owner and managers see it. It has three tabs:

- **In your shop:** each product with an answer for every market: can sell, check first or not allowed, with the reason and a link to the rule.
- **More to sell:** what else your farm gives, under Animals, Crops and House plants: ghee, curd and manure from a cow, hatching eggs from hens, beeswax from hives, rooted cuttings from a house plant, or copra, oil and coir from a coconut palm. What the farm counts opens the usual form; for the rest the form is filled in and you say how many you have.
- **Your accounts:** what each market asks for and the steps to open an account, to tick off. You open the accounts yourself.

**Prepare** makes a listing in three parts. Photos are checked and can be improved. The title, description and the market's own questions are
filled in for you to change. Then **Copy and open** copies it all and opens the market, where you paste and press Post. Tick **I posted it**,
and the page reminds you to take it down when the product sells out, expires or is paused.

**What stops a listing:** a market that doesn't allow the product, no photo, or a photo that shows something else. If the agent isn't sure, or
there is no agent, you confirm that you looked yourself.

### Posting with one press

Amazon and Instagram let a seller's own software post. Connect each account once under **Your accounts**, which lists the steps and the codes to
copy. IndiaMART and Facebook Marketplace have no such way for ordinary sellers, so there you copy and paste.

| | Instagram | Amazon (India) |
|---|---|---|
| Account | Professional (free) | Professional selling plan, and Amazon's approval as a private developer |
| Codes | An access token; renewed by itself before its 60 days end | Merchant token, client identifier, client secret, refresh token |
| Posting | Press **Post to Instagram**: one photo with your words | **Check with Amazon**, answer what it still asks, then **Post to Amazon** |
| A barcode that is there already | | You are asked whether it is the same product; then only your price and number are added |
| Later | Only you can delete a post, in Instagram | The number on sale is lowered when your shop has fewer, never raised. **I took it down** sets it to 0 |

- **Nothing is posted by itself.** If an answer from Instagram gets lost, the next press looks first whether the post is there.
- **Orders made on Amazon don't come in yet.** Enter them as sales yourself, or your shop may sell the same item again.
- **The codes** are encrypted like customers' details, and are never shown again.

**The photo address.** Both markets fetch photos from a public https address. Farm Manager has a separate small page for this, on
`127.0.0.1:8092` (`FARM_PHOTO_ADDR`; `off` turns it off). It answers only for photos being posted, each under a random address that ends after 2 hours
(3 days for Amazon), and knows nothing else of the farm. Point a tunnel at that port only, for example `tailscale funnel 8092`, and save the
address under **Photo address**; it is tried before it is saved.

This was tested against stand-ins made from the markets' published interfaces, not with real accounts.

The rules are in `internal/markets/markets.go`, read from the markets' own pages in December 2026. Rules change, so check before the first sale.

## Expiry

Food comes off the website by itself when its days are over, and comes back when you log fresh. Customers see the best-before date of the
oldest in stock. Each product starts with a usual number of days, which you can change under **Expiry**:

| What | Days | From |
|---|---|---|
| Eggs | 12, at room temperature | [Vikaspedia](https://en.vikaspedia.in/viewcontent/health/health-campaigns/beware-of-adulteration/egg-quality-and-safety) |
| Dressed meat and fish | 2, in a fridge | [FoodSafety.gov](https://www.foodsafety.gov/food-safety-charts/cold-food-storage-charts) |
| Tomato 4; brinjal, okra, beans 7; cucumber 10; carrot, lettuce 14; cabbage, cauliflower 21; pumpkin 60 | kept cool or in a fridge | [Engineering ToolBox](https://www.engineeringtoolbox.com/fruits-vegetables-storage-conditions-d_710.html), at the short end |
| Milk 2, curd 5, paneer 7, honey 730, and other crops | | typical figures, with no published source found |

These are starting points, not a promise that food is safe. Heat shortens them.

## The 20-minute hold

Adding to the cart takes the units off sale at once and starts a 20-minute clock kept by the server. When it ends the units go back on
sale, and the item stays in the cart, greyed out, with **Re-add to cart**. Checkout stops until each expired item is re-added or removed.
Changing a quantity keeps the first clock. Others see "awaiting payment" only when nothing is left to buy, and can leave an email address.

A payment that arrives after the hold ended is kept if the stock is still there. If not, the order is cancelled and refunded.

## The order agent

Every 15 seconds it releases holds, checks payments, applies finished sales to your records, sends emails, and warns you in **Reminders**
about late orders, stock that doesn't agree, and food that expires soon. It follows fixed rules and uses no AI. **Order agent** shows each step and email.

**Orders must leave within 5 days.** Two days after a delivery order is placed the agent sends a high-priority alert to the phone and the dashboard,
again on the last day, and once more if it is late. When the customer chose a day, that day counts instead; pre-orders count from the day they are ready.

**Printing by asking.** Ask your farm, or your own assistant, to "print the label for W1001" or "print all labels". It goes to the label printer connected
to the Windows laptop, or else to the usual printer. With none connected it says so; "Print to PDF" and the like don't count as printers.

## Customers' details

**What is kept:** the name, email, phone number, delivery and billing address, and the orders and emails that carry them.

- **Encrypted.** Each customer's details are encrypted with a key of their own (AES-256-GCM). Those keys are locked by one master key, in
  `shop-key.json` beside the database, which only your Windows account on this computer can open. Farm Manager opens it by itself, so you and
  your staff see orders as before. A copy of the database alone shows nobody's details.
- **Write down the recovery key.** Open **Website shop**, then **Setup**, then **Show the recovery key**. On a new computer, or after Windows
  is installed again, it is the only way to read customers' details from a backup. Without it they are lost for good. The shop stays
  closed on a computer that doesn't have the key, and the owner can enter it there.
- **Passwords** are hashed with Argon2id and can't be read by anyone. Ones from before are moved over the next time each person signs in.
- **The farm's own records** show the website order number instead of the customer's name. Open the order to see who it is for.
- **Customers can change or remove** their saved addresses on **Your account**, in the shop and in its app, and delete their account there.
  Open orders have to finish first. Everything that identifies them goes, except in the orders, which stay encrypted as sales records.
- **After 3 years** without a change, finished orders and emails move to an encrypted file in `shop-archive`, beside the database, and are
  deleted from the database. For someone who deleted their account, only the items, dates and amounts go into it. To read a
  file: `farm-manager -read-shop-archive <file>`.
- **What this doesn't stop:** someone using your Windows account, or a program running in it, can open the details just as Farm Manager does.
  Photos and your farm's records aren't encrypted, so keep a screen lock and disk encryption on.

Back up `shop-archive` along with the database, and keep the recovery key somewhere else. Three years is the app's choice: ask whoever
does your taxes whether your records must be kept longer.

## Who can do what

**Refunds** are for some or all items, or for an amount. Each item can be put back in stock. A refund on an invoiced order makes a credit
note, which the customer can open from the order. **Customers can cancel** an order themselves until you start to prepare it.

Owners and managers change products, stock, settings and refunds. Workers see orders and move them along. Animals can't be packed until
someone confirms their health check, and puppies can't leave before 8 weeks.

## On the phone

The **Shop** tab does everything the laptop page does: choose what to sell and how many, photos from the camera, orders, refunds, the order
agent and setup. The shop stays on the laptop, so that two buyers can never get the last one: the phone must be paired and able to reach
the laptop. Customers' details are shown but not kept on the phone. It tells you about new orders and expiring food when it syncs in the
background, about every 15 minutes at best.

## The customers' phone app

**Farm Shop** is an Android app for your customers. It has everything the website has: search, product pages, the cart with its
20-minute countdown, checkout with two addresses, saved addresses, orders with tracking and invoices, the back-in-stock email and the assistant. It
talks to the same address as the website, so there is nothing extra to run. An account, its cart and its orders are the same in both.
It is separate from your own Farm Manager app, and can do nothing on your farm.

- **Ready to install:** each release has `FarmShop-….apk`. It asks once for the shop's address, so it works with any farm's shop.
- **Building your own,** which opens your shop straight away: in `android`, run `gradlew :shop:assembleRelease -PshopUrl=https://shop.example.com` with your shop's address. The app
  is `android/shop/build/outputs/apk/release/shop-release.apk`. Without `-PshopUrl`, it asks for the address the first time.
- **The address** must start with https. Plain http works only for a computer on your own network, for trying it out.
- **Trying it before you go live:** connect the phone by USB, run `adb reverse tcp:8090 tcp:8090`, and enter `localhost:8090` in the app.
- **Paying** opens Razorpay inside the app, and UPI opens the customer's own UPI app. This has not been tried with real Razorpay keys.
- **Google and Instagram sign-in** work only on the website. Those customers tap **Forgot password** to choose a password for the app.
- **English only.** The website has Tamil and Hindi too, chosen at the foot of the page. There are no notifications yet: customers get the same emails as from the website.

## Going live

The shop works on your laptop with a test payment page. To sell to the public you need:

1. **A computer that is always on**, and a web address with HTTPS that reaches port 8090 and nothing else. Never publish port 8080.
   Set `FARM_SHOP_URL` to that address. Behind a proxy of your own, also set `FARM_SHOP_TRUST_PROXY=1`; if more than one proxy sits in
   front (some hosts add two), set `FARM_SHOP_PROXY_HOPS` to how many, so per-visitor limits count the right address.
2. **Payments:** a Razorpay account in `FARM_RAZORPAY_KEY_ID`, `FARM_RAZORPAY_KEY_SECRET` and `FARM_RAZORPAY_WEBHOOK_SECRET`. Point its
   webhook at `/hooks/razorpay`. Without keys, a shop on a public address stays off.
3. **Email:** the `FARM_SMTP_` settings. Without them, invoices and order news wait unsent.
4. **Sign-in with Google or Instagram** (optional): the `FARM_GOOGLE_` and `FARM_INSTAGRAM_` settings. Instagram only lets business and
   creator accounts sign in this way. Email and password always work.

[.env.example](../.env.example) lists every setting. Check the rules where you live before selling food or animals online: in India that
means FSSAI for food and your State Animal Welfare Board for puppies.

## Not built yet

- **Subscriptions** for milk or vegetables: the tables are there, but nothing uses them.
- **Stripe.** Payments go through one small interface, so another service can be added.
