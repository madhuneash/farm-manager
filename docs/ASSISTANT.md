# Ask your own AI assistant about the farm

Farm Manager can offer **tools** to a personal AI assistant that supports MCP (Model Context
Protocol). They read the farm's records, add reminders, and add or correct log entries once you
agree to what they show you. None can delete anything. You can then ask, for example:

- "How many goats do I have, and which are pregnant?"
- "Tell me about COW-26-0003."
- "What did I spend on feed last month, and is the poultry making a profit?"
- "When should I water plot P-02, and how many litres?"
- "Which house plants need watering today?"
- "Remind me to add fertilizer to the tomato plot tomorrow." (added to **Today's tasks** for that day, on the
  laptop at once and on the phone at its next sync)

The figures come from Farm Manager itself, so the assistant never has to estimate or add anything up.

This is separate from the **advice agent** in [AGENT.md](AGENT.md). That one is called *by* Farm Manager
to research crops and identify plants. This one is called *by your assistant* to read your records and keep your logs.

## Tools

| Tool | Answers |
|---|---|
| `farm_overview` | Farms, head counts per species, today's tasks, pregnancies, plots, house plants, money for the last 12 months |
| `find` | One animal, flock, fish batch, shed, pond, plot, house plant or propagation batch by tag, own tag, nickname or name, with its full record |
| `list_animals` | Animals by species, status or sex, plus flocks and batches |
| `breeding` | Served and pregnant females with due dates |
| `tasks` | Today's tasks: reminders the team wrote (due within 3 days or overdue), births, checks, vaccines, low feed, water problems, crop and plant care |
| `reminders` | Reminders the farmer or team wrote ("replace the queen" on a hive, "deworm" on a goat), with what each is on, when it is due, how it repeats and who it is for; filter by thing (`about`), by days ahead, or ask for the finished ones |
| `notes` | What the team wrote in the Notes of an animal, flock, hive, plot, house plant, compost bed, store or feed item, with the day and who wrote it; filter by thing (`about`) or by words (`search`) |
| `sheds` | Every shed, pen and pond: size, who lives there, how many it has room for, whether it is crowded, and (owners and managers) what was invested |
| `plan_farm` | Works out a new farm from the land (its sides and shape, or only its area) and the animals wanted: how many fit, sheds with size and direction, feed, water, workers and cost. Saves nothing |
| `plan_breeding` | Works out how many parents, eggs or matings, how much feed, room and water it takes to sell a number of animals every month, quarter, half-year or year. Saves nothing |
| `growth` | Each animal's, flock's and fish batch's age and stage, the feed for that stage and what comes next |
| `farm_insights` | What the records say about doing better: early warnings, the weekly report, deaths, weather, what earns most, best time to sell, what to plant next, selling prices, orders and workers |
| `apiary` | Beehives: each colony, its queen's age and when to replace her, inspections and honey |
| `compost_fodder` | Compost beds, silage, hay and straw: what is in each and when it is ready |
| `money` | Profit report per species, crop and house plants, by category and month, with payback |
| `money_entries` | Individual setup, running and income entries |
| `events` | Births, treatments, sales, milk, eggs, harvests and other records |
| `feed_stock` | Stock on hand, daily use and days left |
| `crops` | Plots with growth stage, harvest window, watering and fertilizer doses; the full plan for one plot |
| `house_plants` | Watering, feeding and repotting schedule, plus propagation batches |
| `vaccines` | Vaccines due or overdue for which animals and batches, with the disease each prevents; one animal's or batch's full plan |
| `farm_benefits` | Free vaccination and health camps and government schemes, subsidies, insurance, loans and training found for the farm by the nightly check, with dates, how to apply and sources |
| `buyers` | Everyone the farm sold to, from the sale entries: name, phone, email, what they bought, when and the total paid. Search by part of a name, phone or email. Owners and managers only |
| `feed_prices` | Feed suggestions from the weekly check: for each kind of animal, feeds that suit it with the price per pack and per kg, seller, place, rating and what buyers say, the agent's pick and the farmer's choice, plus each animal's daily feed, a monthly cost, and the feeds that run out within 3 days with what to buy and where. Optional `species` filter |
| `disease_alerts` | Outbreaks reported near the farm (with sources) and signs of spread on it, with advice and the animals not vaccinated; when the area was last checked |
| `add_reminder` | Adds one reminder |
| `logs` | Past entries of any kind, with the id that `edit_log` needs |
| `add_log` | Prepares one entry (feed, eggs, a harvest, a treatment, a sale…) and shows it. Saves nothing |
| `edit_log` | Prepares a correction to an entry or a reminder and shows it. Saves nothing |
| `save_log` | Saves what `add_log` or `edit_log` prepared, once, within 30 minutes, after your yes |
| `orders_to_send` | Website orders that still have to leave, by when, and how urgent. No customers' names or addresses |
| `print_labels` | Sends address labels to the printer connected to the laptop, or answers that no printer is connected |
| `species_info` | The catalog's gestation, incubation, heat cycle and water ranges for a species |

Money amounts are in the farm's own currency, as normal amounts (₹1,250.50, not 125050 paise).

## Security

- **Off by default.** The tools run only while `assistant-token.txt` sits next to the database (or
  `FARM_ASSISTANT_TOKEN_FILE` names a file), holding a random token of at least 32 characters. Delete the
  file and restart to switch them off.
- **Only this computer can reach them.** They listen on the private network between Windows and WSL
  (`FARM_ASSISTANT_LISTEN=wsl`, the default on Windows), or on 127.0.0.1 only (`local`, the default elsewhere). Never on Wi-Fi or the internet.
  Port 8432, or `FARM_ASSISTANT_PORT`. `off` switches them off even with a token.
- **Can add and correct, never delete.** `add_reminder` adds a task. `add_log` and `edit_log` only prepare; `save_log` saves what was prepared, once. No tool
  deletes, cancels or voids anything, and a correction keeps the old values in the history. The name of a medicine and the number born can only be
  corrected in the app.
- **Labels stay on the laptop.** `print_labels` prints an address without showing it to the assistant, and prints none twice within two minutes.
- **One account's view.** The tools act for one account (`FARM_ASSISTANT_USER`, its email; not needed when
  there is only one account) and see only that account's farms. A worker's view has no money, as in the app.
- **Checked and limited.** Unknown arguments, wrong types and bad dates are refused. At most 120 requests a
  minute, and 64 KB a request.
- **Audited.** Each request adds a line to `audit/assistant-audit.jsonl` next to the database: time,
  session id, tool and decision. Never the words or amounts asked about.
- **Local model only, by default.** The bridge offers no tools while the assistant's config names a cloud
  model service. To allow one on purpose, set `FARM_MANAGER_ALLOW_CLOUD=1` in the bridge's `env`.

## Setting it up

1. Make a token next to the database (here `data\farm.db`):

```powershell
$t = -join ((1..48) | ForEach-Object { '{0:x}' -f (Get-Random -Maximum 16) })
Set-Content data\assistant-token.txt $t -Encoding ascii -NoNewline
```

2. Start Farm Manager as usual. The log says `assistant tools listening addr=...:8432`. If there are
   several accounts, set `FARM_ASSISTANT_USER` to your email first.
3. On Windows with the assistant in WSL, allow the port from WSL only (PowerShell as administrator). If
   Windows already made **block** rules for `farm-manager.exe`, remove them first, as block rules win:

```powershell
Get-NetFirewallRule -DisplayName farm-manager.exe -ErrorAction SilentlyContinue | Remove-NetFirewallRule
```
```powershell
New-NetFirewallRule -DisplayName "Farm Manager assistant tools (WSL only)" -Direction Inbound -Program "$PWD\farm-manager.exe" -Protocol TCP -LocalPort 8432 -RemoteAddress 172.16.0.0/12 -Action Allow
```

4. Copy `personal-agent/farm_manager_bridge.py` to the assistant's machine (in WSL, or this computer).
   Put the same token in `~/.personal-agent/farm-manager/token` (`chmod 600`), or name the file with
   `FARM_MANAGER_TOKEN_FILE`. Set `AGENT_CONFIG` to the file that picks the assistant's model.
5. Add the bridge as a **stdio** MCP server, for example:

```yaml
mcp_servers:
  farm_manager:
    command: python3
    args: ["/home/you/.personal-agent/farm-manager/bridge.py"]
    env:
      FARM_MANAGER_TOKEN_FILE: /home/you/.personal-agent/farm-manager/token
      AGENT_CONFIG: /home/you/.personal-agent/config.yaml
```

The bridge needs only Python's standard library. Test it with `python3 personal-agent/test_bridge.py`.

| Assistant runs | Farm Manager setting | Bridge finds it at |
|---|---|---|
| In WSL on the same PC | `FARM_ASSISTANT_LISTEN=wsl` (default) | WSL's default gateway, looked up each time |
| On the same computer | `FARM_ASSISTANT_LISTEN=local` | 127.0.0.1 |
| On another computer | Not supported | — |

`FARM_MANAGER_URL` overrides where the bridge connects, e.g. `http://127.0.0.1:8432/mcp`. It must be plain
`http://` to this computer or a private address.

## Changing the tools

The tools are in `internal/assistant/tools.go`: the `tools` table (descriptions and allowed arguments) and
`answer()`. Keep them read-only, except `add_reminder` (`remind.go`), the log tools (`logs.go`) and `print_labels`. `internal/assistant/assistant_test.go` checks the token, the argument
checks, the worker view and the audit log.
