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
| Eggs, milk, honey, crops | What you log from the day you publish. Old stock drops out: milk after 2 days, crops after 5, eggs after 21. Milk and eggs inside a medicine's withdrawal days never count |
| Young plants, compost | Their own records |
| Ghee, dressed birds and other things you make | A number you keep |
| A box | Whatever is in it. It sells out when any part does |

What the family eats isn't logged anywhere, so correct the number with **Stock**. Every change is in the farm's activity log.

## The 20-minute hold

Adding to the cart takes the units off sale at once and starts a 20-minute clock kept by the server. When it ends the units go back on
sale, and the item stays in the cart, greyed out, with **Re-add to cart**. Checkout stops until each expired item is re-added or removed.
Changing a quantity keeps the first clock. Others see "awaiting payment" only when nothing is left to buy, and can leave an email address.

A payment that arrives after the hold ended is kept if the stock is still there. If not, the order is cancelled and refunded.

## The order agent

Every 15 seconds it releases holds, checks payments, applies finished sales to your records, sends emails, and warns you in **Reminders**
about late orders and stock that doesn't agree. It follows fixed rules and uses no AI. **Order agent** shows each step and email.

## Who can do what

Owners and managers change products, stock, settings and refunds. Workers see orders and move them along. Animals can't be packed until
someone confirms their health check, and puppies can't leave before 8 weeks.

## Going live

The shop works on your laptop with a test payment page. To sell to the public you need:

1. **A computer that is always on**, and a web address with HTTPS that reaches port 8090 and nothing else. Never publish port 8080.
   Set `FARM_SHOP_URL` to that address. Behind a proxy of your own, also set `FARM_SHOP_TRUST_PROXY=1`.
2. **Payments:** a Razorpay account in `FARM_RAZORPAY_KEY_ID`, `FARM_RAZORPAY_KEY_SECRET` and `FARM_RAZORPAY_WEBHOOK_SECRET`. Point its
   webhook at `/hooks/razorpay`. Without keys, a shop on a public address stays off.
3. **Email:** the `FARM_SMTP_` settings. Without them, invoices and order news wait unsent.
4. **Sign-in with Google or Instagram** (optional): the `FARM_GOOGLE_` and `FARM_INSTAGRAM_` settings. Instagram only lets business and
   creator accounts sign in this way. Email and password always work.

[.env.example](../.env.example) lists every setting. Check the rules where you live before selling food or animals online: in India that
means FSSAI for food and your State Animal Welfare Board for puppies.

## Not built yet

- **Subscriptions** for milk or vegetables: the tables are there, but nothing uses them.
- **Managing the shop from the phone app.** Website orders and their due dates reach the phone, but
  you change them, the listings and the order agent's warnings on the laptop.
- **Stripe.** Payments go through one small interface, so another service can be added.
