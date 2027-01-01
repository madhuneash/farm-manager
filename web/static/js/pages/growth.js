// Growth stages: where each animal or flock is, the feed for now and next, feed totals, and feeds to grow at home.

import { api } from "../api.js";
import { h, fmtDate, label, nDays } from "../ui.js";
import { farmPath, species } from "../state.js";

let cache = null;
async function load() {
  if (!cache || Date.now() - cache.at > 30000) {
    cache = { at: Date.now(), data: await api.get(farmPath("/growth")).catch(() => ({ growth: [] })) };
  }
  return cache.data;
}

const kg = (v) => (v >= 10 ? Math.round(v) : +v.toFixed(1)) + " kg";
function ageText(g) {
  if (g.in_stage) return `${nDays(g.age_days)} in this stage`;
  const d = g.age_days;
  const t = d < 60 ? `${nDays(d)}` : d < 730 ? `${Math.floor(d / 7)} weeks` : `${(d / 365).toFixed(1)} years`;
  return t + (g.from_start ? " (counted from the start date: add the hatch date for exact advice)" : "");
}

// growthCard shows one animal's or batch's growth, or nothing when its age or plan isn't known.
export async function growthCard(id) {
  const d = await load();
  const g = (d.growth || []).find((x) => x.subject_id === id);
  if (!g) return null;
  const head = g.head > 1 ? g.head : 0;
  const total = (v) => (head ? `${kg(v)} each (${kg(v * head)} for all ${head})` : kg(v));
  const now = g.stages.findIndex((s) => s.id === g.stage.id);
  return h("div", { class: "card" },
    h("h2", null, "🌱 Growth and feed"),
    h("div", { class: "stages" }, g.stages.map((s, i) => h("span", { class: i < now ? "done" : i === now ? "now" : "" }, s.name))),
    h("p", null, h("b", null, g.stage.name), ` · ${ageText(g)}`),
    h("p", null, "🍽️ Feed now: ", g.stage.feed, g.stage.kg_per_day ? ` · about ${g.stage.kg_per_day < 1 ? Math.round(g.stage.kg_per_day * 1000) + " g" : g.stage.kg_per_day + " kg"} each a day` : ""),
    g.stage_kg ? h("p", { class: "small" }, `Feed for this stage: about ${total(g.stage_kg)}${g.stage_left_kg ? `, about ${kg(g.stage_left_kg * (head || 1))} of it still to come` : ""}.`) : null,
    g.cycle_kg ? h("p", { class: "small" }, `Feed from ${g.in_stage ? "the first stage" : "birth"} to the ${g.stages[g.stages.length - 1].name.toLowerCase()} stage: about ${total(g.cycle_kg)}.`) : null,
    g.next ? h("div", { class: "banner " + (g.days_to_next <= 7 ? "warn" : "info") }, "🔁",
      `${g.days_to_next <= 0 ? "Due now" : `In ${nDays(g.days_to_next)} (${fmtDate(g.next_on)})`}: ${g.next.name}. Switch to ${g.next.feed.charAt(0).toLowerCase() + g.next.feed.slice(1)}. Mix it in over 5–7 days.`) : null,
    g.stage.weight ? h("p", { class: "small" }, "⚖️ Typical weight: ", g.stage.weight) : null,
    (g.stage.care || []).length ? h("ul", { class: "small" }, g.stage.care.map((c) => h("li", null, c))) : null,
    h("p", { class: "faint small" }, d.note));
}

// upcomingSwitches lists feed changes due in the next two weeks across the farm.
export async function upcomingSwitches(el) {
  const d = await load();
  const soon = (d.growth || []).filter((g) => g.next && g.days_to_next <= 14 && g.next.feed !== g.stage.feed).sort((a, b) => a.days_to_next - b.days_to_next);
  if (!soon.length) return;
  el.append(h("h2", { class: "section-title" }, "🔁 Feed changes coming up"),
    h("div", { class: "card" }, soon.map((g) => {
      const sp = species(g.species_id);
      return h("div", { class: "row between", style: { padding: "6px 0", borderBottom: "1px solid var(--line)" } },
        h("div", null, h("a", { href: `#/${g.subject_type === "animal" ? "animal" : "batch"}/${g.subject_id}` }, `${sp?.icon || ""} ${g.label}`),
          h("div", { class: "small" }, `${g.stage.name} → ${g.next.name}: ${g.next.feed}`)),
        h("span", { class: "pill " + (g.days_to_next <= 7 ? "sick" : "") }, g.days_to_next <= 0 ? "now" : `in ${g.days_to_next} d`));
    })));
}

// diyFeeds suggests feeds the farm can grow itself: in a backyard, or on its land.
export async function diyFeeds(el) {
  const d = await api.get(farmPath("/feed/diy")).catch(() => null);
  if (!d || !(d.feeds || []).length) return;
  el.append(h("h2", { class: "section-title" }, "🌿 Grow your own feed"),
    h("p", { class: "muted small" }, d.all ? "Ideas for any animals you might keep. " : "For the animals on your farm. ", d.note),
    h("div", { class: "grid cols-2 stagger" }, d.feeds.map((f) => h("div", { class: "card" },
      h("div", { class: "row between" }, h("b", null, f.icon, " ", f.name),
        h("span", { class: "pill" }, f.space === "backyard" ? "Backyard" : d.has_land ? "Needs land" : "Needs land: set your land under Crops")),
      h("p", { class: "small" }, f.what),
      h("div", { class: "small" }, `First harvest in about ${nDays(f.start_days)} · ${f.yield}`),
      f.saves_kg_month ? h("div", { class: "small pos" }, `Could replace about ${kg(f.saves_kg_month)} of bought feed a month.`) : null,
      (f.for_farm || []).length ? h("ul", { class: "small" }, f.for_farm.map((u) => h("li", null, h("b", null, `${u.icon} ${u.name}: `), u.how))) : null,
      h("details", { class: "small" }, h("summary", null, "How to grow it"),
        h("ol", null, f.grow.map((s) => h("li", null, s))),
        (f.care || []).length ? h("p", null, "⚠️ ", f.care.join(" ")) : null,
        (f.sources || []).length ? h("p", { class: "faint" }, "Sources: ", ...f.sources.map((u, i) => [i ? ", " : "", h("a", { href: u, target: "_blank", rel: "noopener noreferrer" }, new URL(u).hostname)])) : null)))));
}
