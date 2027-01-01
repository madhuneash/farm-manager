# The public demo

It is online at [farm-manager-demo.onrender.com](https://farm-manager-demo.onrender.com).

Farm Manager can run as a showcase that anyone can try from a link, without an account:

```
farm-manager -demo
```

Open http://127.0.0.1:8080 and choose the farm side or the shop side. Both are at one address: the farm at `/` and its shop at `/shop/`.

## How it works

- **Everyone gets their own farm.** Choosing a side copies a made-up farm into a new database. Nobody sees what another visitor typed. The copy is deleted after 45 minutes without use, and when the program restarts.
- **The records are always fresh.** The farm is built again each day through the app's own API, so its last entry is always from today (`internal/demo/seed.go`).
- **Shop and farm work together.** An order placed in the shop appears under Website shop, Orders on the farm side.
- **It can't be worn out easily.** At most 30 farms are open at once and 20 can start in a minute. Each may use up to 12 MB.

It never opens your own farm's database, and it doesn't use any keys from `.env`.

## What is switched off

| Switched off | Instead |
|---|---|
| Real payments | The test payment page |
| Connecting Amazon or Instagram | The steps are shown, but no account can be connected |
| Emails | They stay in the farm's outbox and are never sent |
| Photos | The app's own pictures |
| AI answers, plant names from photos, web price checks | One example answer, marked as an example (Chinna the goat, Ask for help) |
| Weather and place search | A made-up forecast for three made-up places |
| Maps | Left out |
| New accounts, sign-in with Google or Instagram, more people on the farm | One ready-made farmer |

The demo also refuses every connection to another service, so nothing can slip through.

## Put it online with Render

The repository has what Render needs: `Dockerfile` and `render.yaml`. The free plan gives 512 MB of memory and a tenth of a processor.

1. Make an account at https://dashboard.render.com/register. Signing up with GitHub is easiest.
2. Choose **New**, then **Blueprint**.
3. Connect GitHub, give Render access to this repository only, and click **Connect** beside it.
4. Give it a name, choose the branch that has `render.yaml`, and check that the plan says Free.
5. Click **Deploy Blueprint**. The first build takes some minutes. Your address is at the top of the service's page.

Render's free plan sleeps after 15 minutes without visitors, and the next visit takes about a minute to wake it. To put a newer version online, open the service and choose **Manual Deploy**.

Without adding a payment card, going over the free limits pauses the demo until the next month instead of costing money.

On any other host, run the Docker image and set `FARM_DEMO_URL` to its public `https://` address. The demo listens on `PORT` (10000 if it isn't set).
