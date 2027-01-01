// Home: the farm in a few numbers, today's tasks, the year's money and shortcuts. Everything else has its own page.

import { api } from "../api.js";
import { h, money, countUp, countMoney, relDays, empty, tools, farmHour, dayWords } from "../ui.js";
import { state, farmPath, enabledSpecies, isManager, cur } from "../state.js";
import { rerender } from "../app.js";
import { tasksCard } from "./alerts.js";
import { sayModal } from "./improve.js";

const REM_ICON = {
  birth_due: "🍼", overdue: "⏰", preg_check: "🩺", heat: "💗", hatch_due: "🐣", vaccine_due: "💉", low_stock: "🌾", feed_running_out: "🛒", feed_switch: "🔁", feed_excess: "⚖️",
  expiry: "📅", water: "💧", drop: "📉", deaths: "🕊️", weather: "🌦️", order_due: "📦", dues: "💵", weaning: "🍼", fertilizer_due: "🧪", water_due: "🚿", harvest_due: "🧺",
  plant_water: "💧", plant_feed: "🧪", plant_repot: "🪴", prop_ready: "🏷️", disease: "🚨", note: "🔔", sync: "🔀",
};

export function remindersList(rems, max = 99) {
  if (!rems.length) return empty("✅", "Nothing due. Enjoy the day!");
  return h("div", { class: "list" }, rems.slice(0, max).map((r) =>
    h("a", { class: "rem " + r.level, href: ["order_due", "dues"].includes(r.kind) ? "#/orders" : r.kind === "shop" ? "#/shop?tab=orders&order=" + (r.subject_id || "") : r.kind === "weather" ? "#/animal-weather" : r.kind === "note" && (!r.subject_type || r.subject_type === "farm") ? "#/reminders" : r.subject_type === "propagation" ? "#/plants?tab=props" : r.subject_type === "stock" ? "#/stock" : r.subject_type && r.subject_type !== "location" ? `#/${r.subject_type}/${r.subject_id}` : r.kind === "disease" ? "#/health?tab=disease" : r.kind === "benefit" ? "#/health?tab=scheme" : r.kind === "vaccine_due" ? "#/health?tab=vaccination" : r.kind === "low_stock" || r.kind === "expiry" || r.kind === "feed_running_out" ? "#/stock" : r.kind === "water" ? "#/fish" : "#/dashboard" },
      h("span", { class: "ico" }, REM_ICON[r.kind] || "🔔"),
      h("div", null, h("div", { style: { fontWeight: 700 } }, r.title), r.detail ? h("div", { class: "small muted" }, r.detail) : null),
      h("span", { class: "when" }, relDays(r.date)))));
}

function greeting() {
  const hr = farmHour();
  if (hr < 5) return "Working late";
  if (hr < 12) return "Good morning";
  if (hr < 17) return "Good afternoon";
  return "Good evening";
}

export async function dashboardPage(el) {
  const d = await api.get(farmPath("/dashboard"));
  const c = cur();
  const home = !enabledSpecies().length && !Object.keys(d.counts).length; // house plants only

  el.append(h("div", { class: "page-head" },
    h("div", null, h("h1", null, `${greeting()}, ${state.user.name.split(" ")[0]} 👋`),
      h("p", { class: "sub" }, `${state.farm.name} · ${dayWords({ weekday: "long", day: "numeric", month: "long" })}`))));

  const [ap, plots, plants, feed, land] = await Promise.all([
    api.get(farmPath("/apiary")).then((r) => r.apiary).catch(() => null), api.get(farmPath("/plots")).catch(() => []),
    api.get(farmPath("/houseplants")).then((r) => r.plants || r).catch(() => []), home ? null : api.get(farmPath("/feed/track")).catch(() => null),
    isManager() ? api.get(farmPath("/land")).catch(() => null) : null]);
  const animals = Object.values(d.counts).reduce((n, x) => n + x.total, 0), hives = ap?.kept || 0;
  const growing = plots.filter((p) => p.status === "growing").length, alive = plants.filter((p) => p.status === "active").length;
  const low = (feed?.feeds || []).filter((f) => f.low).length;

  // The farm in a few numbers, each leading to its own page.
  const tile = (ico, n, name, meta, href) => {
    const num = h("div", { class: "num" }, typeof n === "number" ? "0" : n);
    if (typeof n === "number") countUp(num, n);
    return h("a", { class: "stat", href }, h("span", { class: "big-ico" }, ico), num, h("div", { class: "lbl" }, name), h("div", { class: "meta" }, meta || "\u00a0"));
  };
  const farm = h("div", { class: "stats stagger" },
    animals ? tile("🐾", animals, "Animals", d.pregnancies ? `${d.pregnancies} expecting` : "", "#/animals") : null,
    hives ? tile("🐝", hives, "Hives", "", "#/apiary") : null,
    !home || plots.length ? tile("🌱", plots.length, "Crop plots", growing ? `${growing} growing` : "", "#/crops") : null,
    alive || home ? tile("🪴", alive, "House plants", "", "#/plants") : null,
    feed?.feeds?.length ? tile("🌽", low ? `⚠️ ${low}` : "✅", low ? "Feeds low" : "Feed", low ? "" : "enough in store", "#/stock") : null);
  // A farm with nothing in it yet: the first things to do, ticked off as they are done.
  const placed = !land || (land.land || land).latitude != null, begun = animals + hives + plots.length + alive > 0;
  const step = (done, text, href) => done ? h("p", { class: "muted" }, "✅ " + text) : h("a", { class: "btn", href }, text);
  const first = !isManager() || (begun && placed) ? null : h("div", { class: "card" }, h("h2", null, "🌱 First steps"), h("div", { class: "row" },
    step(animals + hives > 0, "🐾 Add your animals", "#/animals"), step(plots.length + alive > 0, "🌱 Add a field or plot", "#/crops"), step(placed, "📍 Say where your farm is", "#/farm")),
    h("p", { class: "muted small" }, "The place gives you the weather, watering advice and disease alerts near you."));
  const start = !home || alive ? null : h("div", { class: "card" }, empty("🌱", "No animals yet. Starting a new farm? Say how much land you have, and the app plans the sheds, the animals and their feed.",
    h("div", { class: "row" }, h("a", { class: "btn primary", href: "#/planner" }, "📐 Plan a new farm"), h("a", { class: "btn", href: "#/farm/species" }, "Choose species"))));

  const boss = isManager();
  const ways = h("div", { class: "card" }, h("h2", null, "🧭 Shortcuts"), tools([
    ["✍️", "Say what you did", () => sayModal(rerender)], ["💬", "Ask your farm", "#/ask"], ["🩺", "Ask for help", "#/help"], ["📷", "Identify a plant", "#/plants?tab=identify"],
    home ? null : ["📊", "Weekly report", "#/weekly"], home ? null : ["🌦️", "Weather and animals", "#/animal-weather"],
    boss && !home ? ["📦", "Orders & dues", "#/orders"] : null, boss && !home ? ["👷", "Workers", "#/workers"] : null,
    state.farm.role === "owner" ? ["🕘", "Recent activity", "#/farm/activity"] : null]));
  el.append(h("div", { class: "stack" }, first, start, farm, h("div", { class: "grid cols-2" }, h("div", { class: "stack" }, tasksCard(d.reminders), d.money ? ways : null), d.money ? moneyCard(d.money, c) : ways)));
}

function moneyCard(m, c) {
  const inc = h("div", { class: "num" }), cost = h("div", { class: "num" }), prof = h("div", { class: "num" });
  const fmt = (v) => money(v, c);
  const to = "#/money?part=entries&period=12m"; // one page, with money in and money out together
  countMoney(inc, m.totals.income, c);
  countMoney(cost, m.totals.running, c);
  countMoney(prof, m.totals.profit, c);
  const max = Math.max(1, ...m.monthly.map((x) => Math.max(x.income, x.running)));
  const payback = m.recovered ? "✅ Investment recovered" :
    m.payback_months != null ? `⏳ About ${m.payback_months} months to recover your investment` :
    m.investment ? "Income doesn't cover running costs yet" : "";
  return h("div", { class: "card" },
    h("h2", null, "💰 Last 12 months", h("span", { class: "spacer" }), h("a", { class: "btn small", href: "#/money" }, "Details")),
    h("div", { class: "stats" },
      h("a", { class: "stat money income", href: to }, h("div", { class: "lbl" }, "Income"), inc),
      h("a", { class: "stat money cost", href: to }, h("div", { class: "lbl" }, "Running costs"), cost),
      h("a", { class: "stat money " + (m.totals.profit >= 0 ? "income" : "cost"), href: to }, h("div", { class: "lbl" }, "Profit"), prof)),
    m.monthly.length ? h("div", null,
      h("div", { class: "bars" }, m.monthly.map((x) => h("div", { class: "col", title: `${x.month}: income ${fmt(x.income)}, costs ${fmt(x.running)}` },
        h("div", { class: "pair" },
          h("div", { class: "bar inc", style: { height: `${(x.income / max) * 100}%` } }),
          h("div", { class: "bar cos", style: { height: `${(x.running / max) * 100}%` } })),
        h("div", { class: "m" }, new Date(x.month + "-01T00:00:00").toLocaleDateString(undefined, { month: "short" }))))),
      h("div", { class: "legend" }, h("span", null, h("i", { style: { background: "var(--income)" } }), "Income"), h("span", null, h("i", { style: { background: "var(--cost)" } }), "Running costs"))) : null,
    h("p", { class: "muted small", style: { marginTop: "10px" } }, `Total invested in setup: ${fmt(m.investment)}. ${payback}`));
}
