// Feed and stock: what's in store, how fast it's used and how many days are left.

import { api } from "../api.js";
import { h, modal, field, formData, busy, toast, today, toMinor, empty, label, money, fmtDate, confirmBox, sections, listTabs, filled, useful, nDays, promptBox } from "../ui.js";
import { farmPath, species, enabledSpecies, isManager, cur } from "../state.js";
import { rerender } from "../app.js";
import { feedSuggestions } from "./feed.js";
import { writtenCard } from "./written.js";
import { holdable, openable, entryView, holdHint, minorText } from "./correct.js";
import { upcomingSwitches, diyFeeds } from "./growth.js";

export async function stockPage(el) {
  const [items, track] = await Promise.all([api.get(farmPath("/stock")), api.get(farmPath("/feed/track")).catch(() => ({ feeds: [] }))]);
  const byId = Object.fromEntries((track.feeds || []).map((t) => [t.id, t]));
  el.append(h("div", { class: "page-head" },
    h("div", null, h("h1", null, "🌾 Feed & stock"), h("p", { class: "sub" }, "Buying adds stock (and the cost); daily use takes it away. The app warns before you run out.")),
    isManager() ? h("button", { class: "btn primary", onclick: () => itemModal() }, "＋ Add item") : null));

  const feeds = items.filter((it) => byId[it.id]), rest = items.filter((it) => !byId[it.id]);
  const low = filled([["all", "All", feeds], ["low", "Running low", feeds.filter((it) => byId[it.id].low || it.on_hand <= 0)]]), cards = (list) => h("div", { class: "grid cols-2 stagger" }, list.map((it) => feedCard(byId[it.id])));
  const plans = h("div"), grow = h("div");
  await Promise.all([upcomingSwitches(plans).then(() => feedSuggestions(plans)), diyFeeds(grow)]);
  el.append(sections([
    ["feed", "Feed", feeds.length ? useful(low) ? listTabs("feeds", low, cards) : cards(feeds) : items.length ? null : h("div", { class: "card" }, empty("🌾", "Add your feeds and medicines to track stock."))],
    ["other", "Other stock", rest.length ? h("div", { class: "grid cols-3 stagger" }, rest.map((it) => {
    const days = it.days_left;
    const pct = days == null ? (it.on_hand > 0 ? 100 : 0) : Math.min(100, (days / Math.max(30, it.low_days_threshold * 3)) * 100);
    const sp = it.species_id ? species(it.species_id) : null;
    return h("div", { class: "card" },
      h("div", { class: "row between" }, h("h2", { style: { margin: 0 } }, { feed: "🌾", medicine: "💊", bedding: "🛏️" }[it.kind] || "📦", " ", it.name),
        it.low ? h("span", { class: "pill sick" }, "Low") : h("span", { class: "pill active" }, "OK")),
      h("div", { class: "faint" }, [label(it.kind), sp ? `${sp.icon} ${sp.name}` : "all animals", it.expiry_date ? `expires ${it.expiry_date}` : null].filter(Boolean).join(" · ")),
      h("div", { style: { fontSize: "1.8rem", fontWeight: 800, margin: "10px 0 4px" } }, `${+it.on_hand.toFixed(2)} ${it.unit}`),
      h("div", { class: "progress" }, h("span", { style: { width: pct + "%", background: it.low ? "var(--alert)" : undefined } })),
      h("p", { class: "muted small" }, it.avg_daily_use ? `Using about ${it.avg_daily_use} ${it.unit}/day · ${days != null ? `${nDays(Math.floor(days))} left` : ""}` : "No use recorded in the last 30 days"),
      h("div", { class: "actions" },
        h("button", { class: "btn small", onclick: () => moveModal(it, "out") }, "➖ Use"),
        h("button", { class: "btn small primary", onclick: () => moveModal(it, "in") }, "➕ Bought / received"), notesButton(it), editButton(it)));
  })) : null],
    ["advice", "What to feed", plans.childElementCount ? plans : null],
    ["grow", "Grow your own", grow.childElementCount ? grow : null],
  ]));
}

const notesButton = (it) => h("button", { class: "btn small", onclick: () => modal({ title: it.name, icon: "📝", body: writtenCard({ type: "stock", id: it.id, label: it.name }) }) }, "📝 Notes");

// itemModal adds something to the stock, or changes it.
export function itemModal(it = null) {
  const err = h("p", { class: "error-text" });
  const kg = field("kg_per_unit", "Kg in one bag, bale or other unit", { picks: "bag_kg", type: "number", min: 0, step: "any", value: it?.kg_per_unit || "", hint: "Needed to work out how long it lasts." });
  const had = (it?.also_for || "").split(",");
  const also = h("fieldset", { class: "field" }, h("legend", null, "Also eaten by"), h("div", { class: "row" }, enabledSpecies().map((s) =>
    h("label", { class: "check" }, h("input", { type: "checkbox", "data-also": s.id, checked: had.includes(s.id) || null }), ` ${s.icon} ${s.name}`))));
  const form = h("form", { class: "form" },
    h("div", { class: "two" }, field("name", "Name", { picks: "feed_name", required: true, value: it?.name, placeholder: "e.g. Layer mash, Cattle feed, Fish pellets 2mm" }),
      field("kind", "Type", { options: [["feed", "Feed"], ["medicine", "Medicine"], ["bedding", "Bedding"], ["other", "Other"]], value: it?.kind })),
    h("div", { class: "two" }, field("unit", "Unit", { picks: "unit", required: true, value: it?.unit, placeholder: "kg, bag, litre, dose" }),
      field("species_id", "Which animals eat or use it", { value: it?.species_id, hint: "For feed, the app counts these animals and takes their usual daily amount off the stock, even on days you log nothing.", options: [["", "All animals"], ...enabledSpecies().map((s) => [s.id, `${s.icon} ${s.name}`])] })),
    also,
    kg,
    it ? null : field("on_hand", "How much you have now (optional)", { picks: "stock", type: "number", min: 0, step: "any" }),
    h("div", { class: "two" }, field("low_days_threshold", "Warn when fewer than (days) left", { picks: "warn_days", type: "number", min: 1, value: it?.low_days_threshold || 7 }), field("expiry_date", "Expiry date (optional)", { type: "date", value: it?.expiry_date || "" })),
    err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const spIn = form.querySelector("[name=species_id]");
  const unitIn = form.querySelector("[name=unit]"), kindIn = form.querySelector("[name=kind]");
  const syncKg = () => { kg.style.display = kindIn.value === "feed" && unitIn.value.trim() && unitIn.value.trim().toLowerCase() !== "kg" ? "" : "none";
    also.style.display = kindIn.value === "feed" && spIn.value ? "" : "none";
    also.querySelectorAll("[data-also]").forEach((c) => { c.parentElement.style.display = c.dataset.also === spIn.value ? "none" : ""; });
  };
  spIn.addEventListener("change", syncKg);
  unitIn.addEventListener("input", syncKg); kindIn.addEventListener("change", syncKg); syncKg();
  const m = modal({ title: it ? "Change this item" : "Add stock item", icon: "🌾", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    const body = { name: d.name, kind: d.kind, unit: d.unit.trim(), species_id: d.species_id, also_for: d.species_id && d.kind === "feed" ? [...also.querySelectorAll("[data-also]:checked")].map((c) => c.dataset.also).filter((x) => x !== d.species_id).join(",") : "", kg_per_unit: d.unit.trim().toLowerCase() === "kg" ? 0 : Number(d.kg_per_unit) || 0,
      low_days_threshold: Number(d.low_days_threshold), expiry_date: d.expiry_date || null };
    try {
      await busy(form.querySelector("button.primary"), async () => {
        if (it) return api.put(farmPath(`/stock/${it.id}`), body);
        const made = await api.post(farmPath("/stock"), body);
        if (Number(d.on_hand) > 0) await api.post(farmPath(`/stock/${made.id}/moves`), { direction: "in", qty: Number(d.on_hand), date: today() });
      });
      m.close(); toast(it ? "✅ Saved" : "🌾 Added"); rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}

const isKg = (unit) => ["kg", "kgs"].includes(unit.trim().toLowerCase());
const sacks = ["bag", "bags", "sack", "sacks", "bale", "bales", "packet", "packets", "quintal", "ton", "tonne"];
// kgPer is what one bag weighs: 1 for something kept in kg, 0 when it isn't known.
const kgPer = (it) => (isKg(it.unit) ? 1 : it.kg_per_unit || 0);
const r2 = (v) => Math.round(v * 100) / 100;
// qtyText keeps two decimals for small amounts: 0.25 kg is a day's feed for a few quails.
export const qtyText = (v) => (Math.abs(v) < 10 ? String(r2(v)) : n1(v));
// amount is a quantity of an item, in kg whenever its weight is known.
export const amount = (it, qty) => (kgPer(it) ? `${qtyText(qty * kgPer(it))} kg` : `${qtyText(qty)} ${it.unit}`);
const dayAfter = (iso, n) => { const d = new Date(iso + "T12:00:00Z"); d.setUTCDate(d.getUTCDate() + n); return d.toISOString().slice(0, 10); };
const daysFrom = (a, b) => Math.round((Date.parse(b) - Date.parse(a)) / 864e5);

const eats = (it, sp) => !it.species_id || it.species_id === sp || (it.also_for || "").split(",").includes(sp);

// eaters lists who a feed can be logged for: everything it is for, one kind, or one group or animal.
async function eaters(it) {
  const [animals, batches] = await Promise.all([api.get(farmPath("/animals")).catch(() => []), api.get(farmPath("/batches")).catch(() => [])]);
  const mine = (x) => eats(it, x.species_id);
  const gone = ["sold", "died", "dead", "slaughtered", "given_away", "culled", "removed"];
  const a = animals.filter((x) => mine(x) && !gone.includes(x.status));
  const b = batches.filter((x) => mine(x) && x.status !== "closed" && x.status !== "incubating");
  const kinds = it.species_id && !it.also_for ? [] : [...new Set([...b, ...a].map((x) => x.species_id))];
  const name = (own, tag) => [own, tag].filter(Boolean).join(" · ");
  return [
    ...kinds.map((k) => ({ id: `species|${k}`, text: `All: ${species(k)?.name || k}`, head: 0 })),
    ...b.map((x) => ({ id: `batch|${x.id}`, text: name(x.name, x.tag), group: "Groups", head: x.live_count })),
    ...a.map((x) => ({ id: `animal|${x.id}`, text: name(x.nickname, x.tag), group: "Animals", head: 1 })),
  ];
}

// feedUsedModal logs feed given to one animal or flock: which feed, then how much.
export async function feedUsedModal(type, r) {
  const all = (await api.get(farmPath("/feed/track"))).feeds || [];
  const feeds = all.filter((f) => eats(f, r.species_id)), open = (f) => moveModal(f, "out", null, `${type}|${r.id}`);
  if (feeds.length === 1) return open(feeds[0]);
  const m = modal({ title: "Feed used", icon: "🌾", body: feeds.length
    ? h("div", { class: "list" }, feeds.map((f) => h("button", { type: "button", class: "item", onclick: () => { m.close(); open(f); } }, h("span", { class: "ico" }, "🌾"), h("div", { class: "main-text" }, h("div", { class: "title" }, f.name), h("div", { class: "meta" }, `${amount(f, f.on_hand)} left`)))))
    : h("p", { class: "muted" }, "No feed for this animal in stock yet. Add it under Feed first.") });
}

// moveModal logs a delivery or use, or changes one (mv). Something kept in bags is entered in kg or bags; use can
// be for one group or animal, and for the days that were missed.
export function moveModal(it, dir, mv = null, whoId = "") {
  const out = dir === "out", bags = !isKg(it.unit), known = kgPer(it);
  let inKg = bags && out && (mv ? mv.kg > 0 : it.kind === "feed" && (known > 0 || sacks.includes(it.unit.trim().toLowerCase())));
  let who = [];
  const err = h("p", { class: "error-text" });
  const first = out && !mv && it.not_logged_since ? dayAfter(it.not_logged_since, 1) : null;
  const was = mv ? (inKg ? mv.kg : +mv.qty.toFixed(4)) : "";
  const qtyField = field("qty", "How much", { picks: "kg_day", type: "number", min: 0, step: "any", required: true, inputmode: "decimal", value: was });
  const unitBox = h("div", { class: "row", style: { gap: "8px" }, role: "group", "aria-label": "Enter in" });
  const weight = field("bag_kg", `Kg in one ${it.unit}`, { picks: "bag_kg", type: "number", min: 0, step: "any", inputmode: "decimal", hint: "Asked only once." });
  const chips = h("div", { class: "row", style: { gap: "8px", flexWrap: "wrap" } });
  const note = h("p", { class: "hint", "aria-live": "polite" });
  const whoSel = h("select", { name: "who" }, h("option", { value: "" }, it.species_id ? `All: ${species(it.species_id)?.name || ""}` : "All the animals"));
  const whoField = h("label", { style: { display: "none" } }, "Who ate it", whoSel);
  const missedBox = h("input", { type: "checkbox", name: "missed" });
  const missedText = h("span");
  const missed = h("label", { style: { display: "none" } }, missedBox, missedText);
  const form = h("form", { class: "form" },
    bags && !mv && it.kind === "feed" ? unitBox : null,
    h("div", { class: "two" }, qtyField, field("date", "Date", { type: "date", value: mv?.date || today(), max: today() })),
    chips, weight, note, whoField, missed,
    dir === "in" && isManager() ? field("cost", `Price paid (${cur()}, optional)`, { picks: "money", inputmode: "decimal", value: minorText(mv?.cost_minor), hint: "Saved as a running cost automatically." }) : null,
    field("note", "Note (optional)", { value: mv?.note }), err,
    h("div", { class: "modal-foot" }, mv ? h("button", { type: "button", class: "btn danger", onclick: async () => {
      if (!(await confirmBox("Delete this entry?", "The stock, and any cost saved with it, is put back.", "Yes, delete"))) return;
      try { await api.del(farmPath(`/stock-moves/${mv.id}`)); m.close(); toast("🗑️ Entry deleted"); rerender(); } catch (ex) { err.textContent = ex.message; }
    } }, "🗑️ Delete") : null, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const qtyIn = form.querySelector("[name=qty]"), dateIn = form.querySelector("[name=date]"), weightIn = weight.querySelector("input");
  const save = form.querySelector("button.primary");
  const typed = () => (inKg ? "kg" : it.unit);
  const per = () => known || Number(weightIn.value) || 0;
  const gap = () => (first && dateIn.value ? daysFrom(first, dateIn.value) + 1 : 0);
  const days = () => (missedBox.checked && gap() >= 2 && gap() <= 31 ? gap() : 1);
  const sync = () => {
    unitBox.replaceChildren(...["kg", it.unit].map((u, i) => h("button", { type: "button", class: `btn small${inKg === (i === 0) ? " primary" : ""}`, "aria-pressed": String(inKg === (i === 0)),
      onclick: () => { if (inKg !== (i === 0)) { inKg = i === 0; qtyIn.value = ""; sync(); } } }, u)));
    qtyField.firstChild.textContent = `${days() > 1 ? "How much each day" : "How much"} (${typed()})`;
    weight.style.display = inKg && !known ? "" : "none";
    missed.style.display = gap() >= 2 && gap() <= 31 ? "" : "none";
    if (first) missedText.textContent = `Same for all ${nDays(gap())} since ${fmtDate(first)}`;
    // The usual amount for whoever is eating, and what was logged last time, to fill in with one click.
    const w = who.find((x) => x.id === whoSel.value);
    const usual = !whoSel.value ? (it.typical_daily_use || 0) * known : (it.typical_per_head_per_day || 0) * (w?.head || 0);
    const last = (it.recent_moves || []).find((x) => x.direction === "out" && (whoSel.value ? `${x.link_type}|${x.link_id}` === whoSel.value : !["batch", "animal"].includes(x.link_type)));
    const tap = out && !mv && known ? [["Usual", usual], ["Last time", last ? last.qty * known : 0]].map(([l, kg]) => [l, r2(inKg || !bags ? kg : kg / known)]).filter(([, v]) => v > 0) : [];
    chips.replaceChildren(...tap.filter(([, v], i) => tap.findIndex((x) => x[1] === v) === i).map(([l, v]) => h("button", { type: "button", class: "btn small", onclick: () => { qtyIn.value = v; sync(); } }, `${l}: ${qtyText(v)} ${typed()}`)));
    const f = inKg ? per() : 1, have = it.on_hand * f, left = have - Number(qtyIn.value) * days();
    const short = out && !mv && f > 0 && left < -0.01;
    note.textContent = !out || mv || !Number(qtyIn.value) || !f ? "" : short ? `⚠️ Only ${qtyText(have)} ${typed()} in store. Log what you bought first.` : `Leaves ${qtyText(Math.max(0, left))} ${typed()} in store.`;
    save.disabled = short;
  };
  form.addEventListener("input", sync); form.addEventListener("change", sync); sync();
  if (out && !mv && it.kind === "feed") eaters(it).then((list) => {
    who = list;
    if (!list.length) return;
    whoSel.append(...list.filter((x) => !x.group).map((x) => h("option", { value: x.id }, x.text)));
    for (const g of ["Groups", "Animals"]) {
      const of = list.filter((x) => x.group === g);
      if (of.length) whoSel.append(h("optgroup", { label: g }, of.map((x) => h("option", { value: x.id }, x.text))));
    }
    whoField.style.display = "";
    if (whoId && list.some((x) => x.id === whoId)) { whoSel.value = whoId; sync(); }
  });
  const m = modal({ title: `${dir === "in" ? "Bought / received" : "Used"}: ${it.name}`, icon: dir === "in" ? "➕" : "➖", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    try {
      const cost = d.cost ? toMinor(d.cost, cur()) : 0;
      if (cost === null) throw new Error("Price must be a number");
      if (inKg && !per()) throw new Error(`Enter how many kg are in one ${it.unit}`);
      const qty = Number(d.qty), how = inKg ? { kg: qty } : { qty };
      if (mv) await busy(save, () => api.put(farmPath(`/stock-moves/${mv.id}`), { ...(qty !== was ? how : {}), date: d.date, note: d.note, ...(dir === "in" && cost !== (mv.cost_minor || 0) ? { cost_minor: cost } : {}) }));
      else await busy(save, () => api.post(farmPath(`/stock/${it.id}/moves`), { direction: dir, ...how, ...(inKg && !known ? { bag_kg: per() } : {}), ...(days() > 1 ? { from: first } : {}),
        ...(whoSel.value ? { link_type: whoSel.value.split("|")[0], link_id: whoSel.value.split("|")[1] } : {}), date: d.date, cost_minor: cost, note: d.note }));
      m.close(); toast("Saved"); rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}

const n1 = (v) => (+(+v).toFixed(1)).toLocaleString("en-IN");

// feedCard: what's left (logged, or estimated when use wasn't logged), how fast it goes and from what,
// when it runs out, per-animal use against the usual amount, the monthly cost, and a 30-day chart.
function feedCard(t) {
  const sp = t.species_id ? species(t.species_id) : null;
  const est = t.estimated_on_hand != null;
  const left = est ? t.estimated_on_hand : t.on_hand;
  const lines = [];
  if (t.use_basis === "logs") lines.push(`Using about ${amount(t, t.avg_daily_use)} a day, from what was logged as used.`);
  else if (t.use_basis === "estimate") lines.push(`No use logged: about ${amount(t, t.avg_daily_use)} a day is the usual amount for ${t.head} ${sp ? sp.name.toLowerCase() : "animals"}.`);
  else if (t.unit !== "kg" && !t.kg_per_unit) lines.push(`Set how many kg are in one ${t.unit} (Edit), and the app can work out how long it lasts.`);
  else lines.push("No use logged yet. Log what you use each day to see how long it lasts.");
  if (est) lines.push(`Use not logged since ${fmtDate(t.not_logged_since)}: about ${amount(t, t.on_hand - t.estimated_on_hand)} taken off as probably used.`);
  if (t.per_head_per_day && t.typical_per_head_per_day && t.use_basis === "logs") {
    const r = t.per_head_per_day / t.typical_per_head_per_day;
    const note = r > 1.25 ? " More than usual: check for waste, spills or rats." : r < 0.75 ? " Less than usual: check the animals are eating well." : "";
    lines.push(`Each animal eats about ${t.per_head_per_day} kg a day (usual about ${t.typical_per_head_per_day} kg).${note}`);
  }
  const days = t.days_left;
  const usedToday = (t.recent_moves || []).filter((x) => x.direction === "out" && x.date === today()).reduce((n, x) => n + x.qty, 0);
  return h("div", { class: "card" },
    h("div", { class: "row between" }, h("h2", { style: { margin: 0 } }, "🌾 ", t.name),
      left <= 0 ? h("span", { class: "pill sick" }, "Run out") : t.low ? h("span", { class: "pill sick" }, "Low") : h("span", { class: "pill active" }, "OK")),
    h("div", { class: "faint" }, [sp ? `${sp.icon} ${sp.name}${t.head ? ` · ${t.head} animals` : ""}` : "all animals", t.expiry_date ? `expires ${t.expiry_date}` : null].filter(Boolean).join(" · ")),
    h("div", { class: "row", style: { gap: "18px", alignItems: "baseline", margin: "10px 0 2px", flexWrap: "wrap" } },
      h("div", null, h("div", { style: { fontSize: "1.8rem", fontWeight: 800 } }, `${est ? "about " : ""}${amount(t, left)}`), h("div", { class: "faint small" }, t.kg_per_unit && !isKg(t.unit) ? `${qtyText(left)} ${t.unit} · ` : "", est ? "probably left today" : "in store")),
      days != null ? h("div", null, h("div", { style: { fontSize: "1.3rem", fontWeight: 700, color: t.low ? "var(--alert)" : undefined } }, `${nDays(Math.floor(days))}`),
        h("div", { class: "faint small" }, t.runs_out_on ? `runs out about ${fmtDate(t.runs_out_on)}` : "left")) : null,
      t.monthly_cost_minor ? h("div", null, h("div", { style: { fontSize: "1.3rem", fontWeight: 700 } }, money(t.monthly_cost_minor, t.currency)),
        h("div", { class: "faint small" }, `a month (${money(t.price_per_unit_minor, t.currency)}/${t.unit})`)) : null),
    feedChart(t),
    lines.map((l) => h("p", { class: "muted small", style: { margin: "4px 0" } }, l)),
    h("p", { class: "faint small", style: { margin: "4px 0" } }, `Last 30 days: bought ${amount(t, t.bought_last_30_days)}, used ${amount(t, t.used_last_30_days)} (logged).`),
    h("p", { class: "small", style: { margin: "4px 0" } }, usedToday ? `✅ Logged today: ${amount(t, usedToday)}` : "📝 Nothing logged today yet."),
    t.on_hand < 0 ? h("p", { class: "warn-text" }, "More was used than was bought. ", h("button", { class: "btn small", onclick: async () => {
      const v = await promptBox(`Count ${t.name} again`, `How many ${t.unit} you have now`), n = Number(String(v || "").replace(",", "."));
      if (!v) return;
      if (!(n >= 0)) return toast("Type a number", "bad");
      try { await api.post(farmPath(`/stock/${t.id}/moves`), { direction: "in", qty: Math.round((n - t.on_hand) * 1000) / 1000, date: today(), note: "Counted again" }); toast("✅ Saved"); rerender(); } catch (ex) { toast(ex.message, "bad"); }
    } }, "⚖️ Count it again")) : null,
    h("div", { class: "actions" },
      h("button", { class: "btn small primary", onclick: () => moveModal(t, "out") }, "➖ Used"),
      h("button", { class: "btn small", onclick: () => moveModal(t, "in") }, "➕ Bought / received"), notesButton(t), editButton(t)),
    recentMoves(t));
}

const editButton = (it) => isManager() ? h("button", { class: "btn small", onclick: () => itemModal(it) }, "✏️ Edit") : null;

// recentMoves lists what was bought and used; hold one to change or delete it.
function recentMoves(t) {
  const moves = t.recent_moves || [];
  if (!moves.length) return null;
  return h("details", { class: "more" }, h("summary", null, "🕘 Bought and used"),
    holdHint(),
    h("div", { class: "list" }, moves.map((mv) => {
      const row = h("div", { class: "item" }, h("span", { class: "ico" }, mv.direction === "in" ? "➕" : "➖"), h("div", { class: "main-text" },
        h("div", { class: "title" }, mv.direction === "in" ? `Bought ${qtyText(mv.qty)} ${t.unit}${mv.kg ? ` (${qtyText(mv.kg)} kg)` : ""}` : `Used ${amount(t, mv.qty)}`),
        h("div", { class: "meta" }, [fmtDate(mv.date), mv.who, mv.cost_minor ? money(mv.cost_minor, cur()) : "", mv.note].filter(Boolean).join(" · "))));
      const change = isManager() ? () => moveModal(t, mv.direction, mv) : null;
      const view = () => entryView({ title: row.querySelector(".title").textContent, notes: mv.note, change, lines: [["Day", fmtDate(mv.date)], ["Feed", t.name], ["For", mv.who], ["Cost", mv.cost_minor ? money(mv.cost_minor, cur()) : ""]] });
      return change ? holdable(row, change, view) : openable(row, view);
    })));
}

// feedChart draws the stock level: logged days solid, days with use not logged dashed, the forecast dotted,
// with a dot and value on hover. One series and one axis (the feed's unit).
function feedChart(t) {
  const NS = "http://www.w3.org/2000/svg";
  const days = t.days || [];
  if (days.length < 2) return null;
  const W = 520, H = 150, L = 40, R = 8, T = 10, B = 22;
  const max = Math.max(0.05, ...days.map((d) => d.level)) * 1.1;
  const x = (i) => L + (i * (W - L - R)) / (days.length - 1);
  const y = (v) => T + (1 - v / max) * (H - T - B);
  const svg = document.createElementNS(NS, "svg");
  svg.setAttribute("viewBox", `0 0 ${W} ${H}`);
  svg.setAttribute("role", "img");
  svg.setAttribute("aria-label", `Stock of ${t.name} over the last 30 days and the forecast`);
  svg.style.width = "100%"; svg.style.height = "auto"; svg.style.margin = "8px 0 2px";
  const el = (tag, attrs, text) => { const e = document.createElementNS(NS, tag); for (const k in attrs) e.setAttribute(k, attrs[k]); if (text != null) e.textContent = text; svg.append(e); return e; };
  for (const f of [0, 0.5, 1]) {
    const v = (max / 1.1) * f;
    el("line", { x1: L, x2: W - R, y1: y(v), y2: y(v), stroke: "currentColor", "stroke-opacity": 0.12 });
    el("text", { x: L - 6, y: y(v) + 4, "text-anchor": "end", "font-size": 10, fill: "currentColor", "fill-opacity": 0.6 }, n1(v * (kgPer(t) || 1)));
  }
  const ti = days.findIndex((d) => d.kind === "forecast");
  const todayIdx = ti === -1 ? days.length - 1 : ti - 1;
  el("line", { x1: x(todayIdx), x2: x(todayIdx), y1: T, y2: H - B, stroke: "currentColor", "stroke-opacity": 0.35, "stroke-dasharray": "2 3" });
  el("text", { x: x(todayIdx), y: H - 6, "text-anchor": "middle", "font-size": 10, fill: "currentColor", "fill-opacity": 0.7 }, "today");
  el("text", { x: L, y: H - 6, "font-size": 10, fill: "currentColor", "fill-opacity": 0.6 }, fmtDate(days[0].date));
  if (ti !== -1 && x(todayIdx) < W - R - 80) el("text", { x: W - R, y: H - 6, "text-anchor": "end", "font-size": 10, fill: "currentColor", "fill-opacity": 0.6 }, fmtDate(days[days.length - 1].date));
  // Each run of the same kind is one path, joined to the previous point so the line is continuous.
  const style = { logged: {}, estimated: { "stroke-dasharray": "6 4" }, forecast: { "stroke-dasharray": "2 4", "stroke-opacity": 0.75 } };
  let start = 0;
  for (let i = 1; i <= days.length; i++) {
    if (i === days.length || days[i].kind !== days[start].kind) {
      const from = Math.max(0, start - 1);
      const d = days.slice(from, i).map((p, k) => `${k ? "L" : "M"}${x(from + k).toFixed(1)},${y(p.level).toFixed(1)}`).join("");
      el("path", { d, fill: "none", stroke: t.low ? "var(--alert)" : "var(--primary)", "stroke-width": 2, "stroke-linecap": "round", "stroke-linejoin": "round", ...style[days[start].kind] });
      start = i;
    }
  }
  days.forEach((p, i) => { if (p.in) el("circle", { cx: x(i), cy: y(p.level), r: 4, fill: "var(--primary)", stroke: "var(--bg-card-solid)", "stroke-width": 2 }); });
  // Hover: a dot and the day's numbers.
  const dot = el("circle", { r: 4.5, fill: "var(--primary)", stroke: "var(--bg-card-solid)", "stroke-width": 2, visibility: "hidden" });
  const tip = h("div", { class: "small", style: { minHeight: "1.3em", color: "var(--text-soft)" } }, "\u00a0");
  const kindText = { logged: "", estimated: " (estimated: use not logged)", forecast: " (forecast)" };
  const hit = el("rect", { x: L, y: T, width: W - L - R, height: H - T - B, fill: "transparent" });
  const show = (ev) => {
    const r = svg.getBoundingClientRect();
    const px = ((ev.clientX - r.left) / r.width) * W;
    const i = Math.max(0, Math.min(days.length - 1, Math.round(((px - L) / (W - L - R)) * (days.length - 1))));
    const p = days[i];
    dot.setAttribute("cx", x(i)); dot.setAttribute("cy", y(p.level)); dot.setAttribute("visibility", "visible");
    tip.textContent = `${fmtDate(p.date)}: ${amount(t, p.level)}${kindText[p.kind]}${p.in ? ` · bought ${amount(t, p.in)}` : ""}${p.out ? ` · used ${amount(t, p.out)}` : ""}`;
  };
  hit.addEventListener("pointermove", show);
  hit.addEventListener("pointerdown", show);
  hit.addEventListener("pointerleave", () => { dot.setAttribute("visibility", "hidden"); tip.textContent = "\u00a0"; });
  const key = h("div", { class: "faint small" }, "── logged   ╌╌ use not logged (estimated)   ┈┈ forecast   ● bought");
  // A table of the same numbers for screen readers.
  const table = h("table", { class: "sr-only" }, h("tr", null, h("th", null, "Date"), h("th", null, "Level"), h("th", null, "Kind")),
    days.map((p) => h("tr", null, h("td", null, p.date), h("td", null, amount(t, p.level)), h("td", null, p.kind))));
  return h("div", null, svg, tip, key, table);
}
