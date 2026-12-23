// Feed and stock: what's in store, how fast it's used and how many days are left.

import { api } from "../api.js";
import { h, modal, field, formData, busy, toast, today, toMinor, empty, label, money, fmtDate, confirmBox } from "../ui.js";
import { farmPath, species, enabledSpecies, isManager, cur } from "../state.js";
import { rerender } from "../app.js";
import { feedSuggestions } from "./feed.js";
import { writtenCard } from "./written.js";
import { holdable, minorText } from "./correct.js";
import { upcomingSwitches, diyFeeds } from "./growth.js";

export async function stockPage(el) {
  const [items, track] = await Promise.all([api.get(farmPath("/stock")), api.get(farmPath("/feed/track")).catch(() => ({ feeds: [] }))]);
  const byId = Object.fromEntries((track.feeds || []).map((t) => [t.id, t]));
  el.append(h("div", { class: "page-head" },
    h("div", null, h("h1", null, "🌾 Feed & stock"), h("p", { class: "sub" }, "Buying adds stock (and the cost); daily use takes it away. The app warns before you run out.")),
    isManager() ? h("button", { class: "btn primary", onclick: () => itemModal() }, "＋ Add item") : null));

  if (!items.length) {
    el.append(h("div", { class: "card" }, empty("🌾", "Add your feeds and medicines to track stock.", isManager() ? h("button", { class: "btn primary", onclick: () => itemModal() }, "＋ Add item") : null)));
    await upcomingSwitches(el);
    await feedSuggestions(el);
    await diyFeeds(el);
    return;
  }
  const feeds = items.filter((it) => byId[it.id]);
  if (feeds.length) {
    el.append(h("h2", { class: "section-title" }, "🌾 Feed"));
    el.append(h("div", { class: "grid cols-2 stagger" }, feeds.map((it) => feedCard(byId[it.id]))));
  }
  await upcomingSwitches(el);
  const rest = items.filter((it) => !byId[it.id]);
  if (rest.length) el.append(h("h2", { class: "section-title" }, "📦 Other stock"));
  el.append(h("div", { class: "grid cols-3 stagger" }, rest.map((it) => {
    const days = it.days_left;
    const pct = days == null ? (it.on_hand > 0 ? 100 : 0) : Math.min(100, (days / Math.max(30, it.low_days_threshold * 3)) * 100);
    const sp = it.species_id ? species(it.species_id) : null;
    return h("div", { class: "card" },
      h("div", { class: "row between" }, h("h2", { style: { margin: 0 } }, { feed: "🌾", medicine: "💊", bedding: "🛏️" }[it.kind] || "📦", " ", it.name),
        it.low ? h("span", { class: "pill sick" }, "Low") : h("span", { class: "pill active" }, "OK")),
      h("div", { class: "faint" }, [label(it.kind), sp ? `${sp.icon} ${sp.name}` : "all animals", it.expiry_date ? `expires ${it.expiry_date}` : null].filter(Boolean).join(" · ")),
      h("div", { style: { fontSize: "1.8rem", fontWeight: 800, margin: "10px 0 4px" } }, `${+it.on_hand.toFixed(2)} ${it.unit}`),
      h("div", { class: "progress" }, h("span", { style: { width: pct + "%", background: it.low ? "var(--alert)" : undefined } })),
      h("p", { class: "muted small" }, it.avg_daily_use ? `Using about ${it.avg_daily_use} ${it.unit}/day · ${days != null ? `${Math.floor(days)} days left` : ""}` : "No use recorded in the last 30 days"),
      h("div", { class: "actions" },
        h("button", { class: "btn small", onclick: () => moveModal(it, "out") }, "➖ Use"),
        h("button", { class: "btn small primary", onclick: () => moveModal(it, "in") }, "➕ Bought / received"), notesButton(it), editButton(it)));
  })));
  await feedSuggestions(el);
  await diyFeeds(el);
}

const notesButton = (it) => h("button", { class: "btn small", onclick: () => modal({ title: it.name, icon: "📝", body: writtenCard({ type: "stock", id: it.id, label: it.name }) }) }, "📝 Notes");

// itemModal adds something to the stock, or changes it.
export function itemModal(it = null) {
  const err = h("p", { class: "error-text" });
  const kg = field("kg_per_unit", "Kg in one bag, bale or other unit", { type: "number", min: 0, step: "any", value: it?.kg_per_unit || "", hint: "Needed to work out how long it lasts." });
  const form = h("form", { class: "form" },
    h("div", { class: "two" }, field("name", "Name", { required: true, value: it?.name, placeholder: "e.g. Layer mash, Cattle feed, Fish pellets 2mm" }),
      field("kind", "Type", { options: [["feed", "Feed"], ["medicine", "Medicine"], ["bedding", "Bedding"], ["other", "Other"]], value: it?.kind })),
    h("div", { class: "two" }, field("unit", "Unit", { required: true, value: it?.unit, placeholder: "kg, bag, litre, dose" }),
      field("species_id", "Which animals eat or use it", { value: it?.species_id, hint: "For feed, the app counts these animals and takes their usual daily amount off the stock, even on days you log nothing.", options: [["", "All / several"], ...enabledSpecies().map((s) => [s.id, `${s.icon} ${s.name}`])] })),
    kg,
    it ? null : field("on_hand", "How much you have now (optional)", { type: "number", min: 0, step: "any" }),
    h("div", { class: "two" }, field("low_days_threshold", "Warn when fewer than (days) left", { type: "number", min: 1, value: it?.low_days_threshold || 7 }), field("expiry_date", "Expiry date (optional)", { type: "date", value: it?.expiry_date || "" })),
    err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const unitIn = form.querySelector("[name=unit]"), kindIn = form.querySelector("[name=kind]");
  const syncKg = () => { kg.style.display = kindIn.value === "feed" && unitIn.value.trim() && unitIn.value.trim().toLowerCase() !== "kg" ? "" : "none"; };
  unitIn.addEventListener("input", syncKg); kindIn.addEventListener("change", syncKg); syncKg();
  const m = modal({ title: it ? "Change this item" : "Add stock item", icon: "🌾", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    const body = { name: d.name, kind: d.kind, unit: d.unit.trim(), species_id: d.species_id, kg_per_unit: d.unit.trim().toLowerCase() === "kg" ? 0 : Number(d.kg_per_unit) || 0,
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

// moveModal logs a delivery or use, or changes one (mv).
function moveModal(it, dir, mv = null) {
  const err = h("p", { class: "error-text" });
  const form = h("form", { class: "form" },
    h("div", { class: "two" }, field("qty", `Quantity (${it.unit})`, { type: "number", min: 0, step: "any", required: true, inputmode: "decimal", value: mv?.qty }),
      field("date", "Date", { type: "date", value: mv?.date || today(), max: today() })),
    dir === "in" && isManager() ? field("cost", `Price paid (${cur()}, optional)`, { inputmode: "decimal", value: minorText(mv?.cost_minor), hint: "Saved as a running cost automatically." }) : null,
    field("note", "Note (optional)", { value: mv?.note }), err,
    h("div", { class: "modal-foot" }, mv ? h("button", { type: "button", class: "btn danger", onclick: async () => {
      if (!(await confirmBox("Delete this entry?", "The stock, and any cost saved with it, is put back.", "Yes, delete"))) return;
      try { await api.del(farmPath(`/stock-moves/${mv.id}`)); m.close(); toast("🗑️ Entry deleted"); rerender(); } catch (ex) { err.textContent = ex.message; }
    } }, "🗑️ Delete") : null, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const m = modal({ title: `${dir === "in" ? "Received" : "Used"}: ${it.name}`, icon: dir === "in" ? "➕" : "➖", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    try {
      const cost = d.cost ? toMinor(d.cost, cur()) : 0;
      if (cost === null) throw new Error("Price must be a number");
      if (mv) await busy(form.querySelector("button.primary"), () => api.put(farmPath(`/stock-moves/${mv.id}`), { qty: Number(d.qty), date: d.date, note: d.note, ...(dir === "in" && cost !== (mv.cost_minor || 0) ? { cost_minor: cost } : {}) }));
      else await busy(form.querySelector("button.primary"), () => api.post(farmPath(`/stock/${it.id}/moves`), { direction: dir, qty: Number(d.qty), date: d.date, cost_minor: cost, note: d.note }));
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
  if (t.use_basis === "logs") lines.push(`Using about ${n1(t.avg_daily_use)} ${t.unit} a day, from what was logged as used.`);
  else if (t.use_basis === "estimate") lines.push(`No use logged: about ${n1(t.avg_daily_use)} ${t.unit} a day is the usual amount for ${t.head} ${sp ? sp.name.toLowerCase() : "animals"}.`);
  else if (t.unit !== "kg" && !t.kg_per_unit) lines.push(`Set how many kg are in one ${t.unit} (Edit), and the app can work out how long it lasts.`);
  else lines.push("No use logged yet. Log what you use each day to see how long it lasts.");
  if (est) lines.push(`Use not logged since ${fmtDate(t.not_logged_since)}: about ${n1(t.on_hand - t.estimated_on_hand)} ${t.unit} taken off as probably used.`);
  if (t.per_head_per_day && t.typical_per_head_per_day && t.use_basis === "logs") {
    const r = t.per_head_per_day / t.typical_per_head_per_day;
    const note = r > 1.25 ? " More than usual: check for waste, spills or rats." : r < 0.75 ? " Less than usual: check the animals are eating well." : "";
    lines.push(`Each animal eats about ${t.per_head_per_day} ${t.unit} a day (usual about ${t.typical_per_head_per_day}).${note}`);
  }
  const days = t.days_left;
  return h("div", { class: "card" },
    h("div", { class: "row between" }, h("h2", { style: { margin: 0 } }, "🌾 ", t.name),
      left <= 0 ? h("span", { class: "pill sick" }, "Run out") : t.low ? h("span", { class: "pill sick" }, "Low") : h("span", { class: "pill active" }, "OK")),
    h("div", { class: "faint" }, [sp ? `${sp.icon} ${sp.name}${t.head ? ` · ${t.head} animals` : ""}` : "all animals", t.expiry_date ? `expires ${t.expiry_date}` : null].filter(Boolean).join(" · ")),
    h("div", { class: "row", style: { gap: "18px", alignItems: "baseline", margin: "10px 0 2px", flexWrap: "wrap" } },
      h("div", null, h("div", { style: { fontSize: "1.8rem", fontWeight: 800 } }, `${est ? "about " : ""}${n1(left)} ${t.unit}`), h("div", { class: "faint small" }, est ? "probably left today" : "in store")),
      days != null ? h("div", null, h("div", { style: { fontSize: "1.3rem", fontWeight: 700, color: t.low ? "var(--alert)" : undefined } }, `${Math.floor(days)} days`),
        h("div", { class: "faint small" }, t.runs_out_on ? `runs out about ${fmtDate(t.runs_out_on)}` : "left")) : null,
      t.monthly_cost_minor ? h("div", null, h("div", { style: { fontSize: "1.3rem", fontWeight: 700 } }, money(t.monthly_cost_minor, t.currency)),
        h("div", { class: "faint small" }, `a month (${money(t.price_per_unit_minor, t.currency)}/${t.unit})`)) : null),
    feedChart(t),
    lines.map((l) => h("p", { class: "muted small", style: { margin: "4px 0" } }, l)),
    h("p", { class: "faint small", style: { margin: "4px 0" } }, `Last 30 days: bought ${n1(t.bought_last_30_days)} ${t.unit}, used ${n1(t.used_last_30_days)} ${t.unit} (logged).`),
    h("div", { class: "actions" },
      h("button", { class: "btn small", onclick: () => moveModal(t, "out") }, "➖ Used"),
      h("button", { class: "btn small primary", onclick: () => moveModal(t, "in") }, "➕ Bought / received"), notesButton(t), editButton(t)),
    recentMoves(t));
}

const editButton = (it) => isManager() ? h("button", { class: "btn small", onclick: () => itemModal(it) }, "✏️ Edit") : null;

// recentMoves lists what was bought and used; hold one to change or delete it.
function recentMoves(t) {
  const moves = t.recent_moves || [];
  if (!moves.length) return null;
  return h("details", { class: "more" }, h("summary", null, "🕘 Bought and used"),
    isManager() ? h("p", { class: "hint" }, "Hold or right-click an entry to change or delete it.") : null,
    h("div", { class: "list" }, moves.map((mv) => {
      const row = h("div", { class: "item" }, h("span", { class: "ico" }, mv.direction === "in" ? "➕" : "➖"), h("div", { class: "main-text" },
        h("div", { class: "title" }, `${mv.direction === "in" ? "Bought" : "Used"} ${n1(mv.qty)} ${t.unit}`),
        h("div", { class: "meta" }, [fmtDate(mv.date), mv.cost_minor ? money(mv.cost_minor, cur()) : "", mv.note].filter(Boolean).join(" · "))));
      return isManager() ? holdable(row, () => moveModal(t, mv.direction, mv)) : row;
    })));
}

// feedChart draws the stock level: logged days solid, days with use not logged dashed, the forecast dotted,
// with a dot and value on hover. One series and one axis (the feed's unit).
function feedChart(t) {
  const NS = "http://www.w3.org/2000/svg";
  const days = t.days || [];
  if (days.length < 2) return null;
  const W = 520, H = 150, L = 40, R = 8, T = 10, B = 22;
  const max = Math.max(1, ...days.map((d) => d.level)) * 1.1;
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
    el("text", { x: L - 6, y: y(v) + 4, "text-anchor": "end", "font-size": 10, fill: "currentColor", "fill-opacity": 0.6 }, n1(v));
  }
  const ti = days.findIndex((d) => d.kind === "forecast");
  const todayIdx = ti === -1 ? days.length - 1 : ti - 1;
  el("line", { x1: x(todayIdx), x2: x(todayIdx), y1: T, y2: H - B, stroke: "currentColor", "stroke-opacity": 0.35, "stroke-dasharray": "2 3" });
  el("text", { x: x(todayIdx), y: H - 6, "text-anchor": "middle", "font-size": 10, fill: "currentColor", "fill-opacity": 0.7 }, "today");
  el("text", { x: L, y: H - 6, "font-size": 10, fill: "currentColor", "fill-opacity": 0.6 }, fmtDate(days[0].date));
  if (ti !== -1) el("text", { x: W - R, y: H - 6, "text-anchor": "end", "font-size": 10, fill: "currentColor", "fill-opacity": 0.6 }, fmtDate(days[days.length - 1].date));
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
    tip.textContent = `${fmtDate(p.date)}: ${n1(p.level)} ${t.unit}${kindText[p.kind]}${p.in ? ` · bought ${n1(p.in)}` : ""}${p.out ? ` · used ${n1(p.out)}` : ""}`;
  };
  hit.addEventListener("pointermove", show);
  hit.addEventListener("pointerdown", show);
  hit.addEventListener("pointerleave", () => { dot.setAttribute("visibility", "hidden"); tip.textContent = "\u00a0"; });
  const key = h("div", { class: "faint small" }, "── logged   ╌╌ use not logged (estimated)   ┈┈ forecast   ● bought");
  // A table of the same numbers for screen readers.
  const table = h("table", { class: "sr-only" }, h("tr", null, h("th", null, "Date"), h("th", null, "Level"), h("th", null, "Kind")),
    days.map((p) => h("tr", null, h("td", null, p.date), h("td", null, String(p.level)), h("td", null, p.kind))));
  return h("div", null, svg, tip, key, table);
}
