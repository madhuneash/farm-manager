// Dashboard: head counts, today's tasks, money summary and recent activity.

import { api } from "../api.js";
import { h, money, countUp, countMoney, fmtDate, relDays, empty, label } from "../ui.js";
import { state, farmPath, species, enabledSpecies, cur } from "../state.js";
import { eventIcon, eventSummary } from "./events.js";
import { cropsSummary } from "./crops.js";
import { plantsSummary } from "./plants.js";
import { tasksCard, alertsCard } from "./alerts.js";
import { doingCard } from "./improve.js";

const REM_ICON = {
  birth_due: "🍼", overdue: "⏰", preg_check: "🩺", heat: "💗", hatch_due: "🐣", vaccine_due: "💉", low_stock: "🌾", feed_running_out: "🛒", feed_switch: "🔁", feed_excess: "⚖️",
  expiry: "📅", water: "💧", drop: "📉", deaths: "🕊️", weather: "🌦️", order_due: "📦", dues: "💵", weaning: "🍼", fertilizer_due: "🧪", water_due: "🚿", harvest_due: "🧺",
  plant_water: "💧", plant_feed: "🧪", plant_repot: "🪴", prop_ready: "🏷️", disease: "🚨", note: "🔔",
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
  const hr = new Date().getHours();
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
      h("p", { class: "sub" }, `${state.farm.name} · ${new Date().toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "long" })}`))));

  // Head counts per enabled species (plus any species with animals even if disabled later).
  // Species with animals first, biggest herds first.
  const ids = [...new Set([...enabledSpecies().map((s) => s.id), ...Object.keys(d.counts)])]
    .sort((a, b) => (d.counts[b]?.total || 0) - (d.counts[a]?.total || 0));
  const tiles = h("div", { class: "stats stagger" });
  let total = 0;
  for (const id of ids) {
    const sp = species(id);
    const n = d.counts[id] || { total: 0, females: 0, males: 0, batches: 0 };
    total += n.total;
    const num = h("div", { class: "num" }, "0");
    const meta = [];
    if (n.females || n.males) meta.push(`♀ ${n.females} · ♂ ${n.males}`);
    if (n.batches) meta.push(`${n.batches} batch${n.batches > 1 ? "es" : ""}`);
    tiles.append(h("a", { class: "stat", href: `#/animals?species=${id}` },
      h("span", { class: "big-ico" }, sp.icon), num, h("div", { class: "lbl" }, sp.name), h("div", { class: "meta" }, meta.join(" · ") || "none yet")));
    countUp(num, n.total);
  }
  // Bees are counted in hives, not heads: one tile for the apiary.
  const ap = await api.get(farmPath("/apiary")).then((r) => r.apiary).catch(() => null);
  if (ap && ap.kept > 0) {
    const num = h("div", { class: "num" }, "0");
    tiles.append(h("a", { class: "stat", href: "#/apiary" },
      h("span", { class: "big-ico" }, "🐝"), num, h("div", { class: "lbl" }, "Hives"), h("div", { class: "meta" }, "apiary")));
    countUp(num, ap.kept);
  }
  if (!ids.length && !(ap && ap.kept > 0)) tiles.append(h("div", { class: "card" }, empty("🌱", "No animals yet. Starting a new farm? Say how much land you have, and the app plans the sheds, the animals and their feed.", h("div", { class: "row" }, h("a", { class: "btn primary", href: "#/planner" }, "📐 Plan a new farm"), h("a", { class: "btn", href: "#/farm/species" }, "Choose species")))));

  // The farmer's own tasks, and apart from them the way into the alerts.
  const remCard = h("div", { class: "stack" }, tasksCard(d.reminders), home ? null : alertsCard(d.reminders), home ? null : doingCard());

  const recent = h("div", { class: "card" }, h("h2", null, "🕘 Recent activity"),
    d.recent.length ? h("div", { class: "timeline" }, d.recent.map((e) =>
      h("div", { class: "tl" + (e.voided_at ? " voided" : ""), "data-ico": eventIcon(e.type) },
        h("div", { class: "what" }, h("a", { href: `#/${e.subject_type === "location" ? "place" : e.subject_type}/${e.subject_id}` }, e.subject_tag), " · ", label(e.type)),
        h("div", { class: "detail" }, eventSummary(e)),
        h("div", { class: "by" }, `${fmtDate(e.date)} · ${e.created_by_name}`)))) : empty("📝", "Nothing recorded yet."));

  if (home) {
    const plants = await plantsSummary().catch(() => null);
    el.append(h("div", { class: "stack" },
      plants || h("div", { class: "card" }, empty("🪴", "Add the plants you keep at home to get watering and feeding reminders.", h("a", { class: "btn primary", href: "#/plants" }, "Go to house plants"))),
      h("div", { class: "grid cols-2" }, remCard, d.money ? moneyCard(d.money, c) : h("div", { class: "card" }, h("h2", null, "📷 Identify a plant"), h("p", { class: "muted" }, "Not sure what a plant is? Take a photo to get its name and full care guide."), h("a", { class: "btn", href: "#/plants?tab=identify" }, "📷 Identify")))));
    return;
  }
  el.append(h("div", { class: "stack" },
    h("div", { class: "row between" }, h("h2", { style: { margin: 0 } }, `🐾 ${total.toLocaleString()} animals on the farm`),
      d.pregnancies ? h("a", { class: "chip", href: "#/breeding" }, `🤰 ${d.pregnancies} expecting`) : null),
    tiles,
    h("div", { class: "grid cols-2" }, remCard, d.money ? moneyCard(d.money, c) : recent),
    d.money ? recent : null));
  const crops = await cropsSummary().catch(() => null);
  if (crops) el.lastElementChild?.append(crops);
  const plants = await plantsSummary().catch(() => null);
  if (plants) el.lastElementChild?.append(plants);
}

function moneyCard(m, c) {
  const inc = h("div", { class: "num" }), cost = h("div", { class: "num" }), prof = h("div", { class: "num" });
  const fmt = (v) => money(v, c);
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
      h("div", { class: "stat money income" }, h("div", { class: "lbl" }, "Income"), inc),
      h("div", { class: "stat money cost" }, h("div", { class: "lbl" }, "Running costs"), cost),
      h("div", { class: "stat money " + (m.totals.profit >= 0 ? "income" : "cost") }, h("div", { class: "lbl" }, "Profit"), prof)),
    m.monthly.length ? h("div", null,
      h("div", { class: "bars" }, m.monthly.map((x) => h("div", { class: "col", title: `${x.month}: income ${fmt(x.income)}, costs ${fmt(x.running)}` },
        h("div", { class: "pair" },
          h("div", { class: "bar inc", style: { height: `${(x.income / max) * 100}%` } }),
          h("div", { class: "bar cos", style: { height: `${(x.running / max) * 100}%` } })),
        h("div", { class: "m" }, new Date(x.month + "-01T00:00:00").toLocaleDateString(undefined, { month: "short" }))))),
      h("div", { class: "legend" }, h("span", null, h("i", { style: { background: "var(--income)" } }), "Income"), h("span", null, h("i", { style: { background: "var(--cost)" } }), "Running costs"))) : null,
    h("p", { class: "muted small", style: { marginTop: "10px" } }, `Total invested in setup: ${fmt(m.investment)}. ${payback}`));
}
