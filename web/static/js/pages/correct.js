// History: tap a past entry to see all of it; hold (or right-click) it to change its day, numbers and notes, or to delete it. The
// engine puts what followed from the entry right too: head counts, stock, money and due dates.

import { api } from "../api.js";
import { h, modal, field, formData, busy, toast, today, label, money, fmtDate, toMinor, currencyDigits, confirmBox } from "../ui.js";
import { farmPath, isManager, cur } from "../state.js";
import { rerender } from "../app.js";

const HOLD_MS = 500;

// holdable makes a row open something when it is held or right-clicked, and view when it is tapped or chosen with the
// keyboard (Enter). Without a view, Enter opens it too.
export function holdable(row, open, view = null) {
  let timer, x = 0, y = 0, held = false;
  const stop = () => { clearTimeout(timer); row.classList.remove("holding"); };
  row.classList.add("holdable");
  row.tabIndex = 0;
  row.title = view ? "Click to open. Hold or right-click to change or delete" : "Hold or right-click to change or delete";
  row.addEventListener("pointerdown", (e) => {
    if (e.button !== 0 || e.target.closest("a, button, input")) return;
    x = e.clientX; y = e.clientY; held = false;
    row.classList.add("holding");
    timer = setTimeout(() => { stop(); held = true; open(); }, HOLD_MS);
  });
  row.addEventListener("pointermove", (e) => { if (Math.hypot(e.clientX - x, e.clientY - y) > 8) stop(); });
  for (const ev of ["pointerup", "pointerleave", "pointercancel"]) row.addEventListener(ev, stop);
  row.addEventListener("contextmenu", (e) => { if (e.target.closest("a")) return; e.preventDefault(); stop(); open(); });
  row.addEventListener("keydown", (e) => { if (e.key === "Enter" && e.target === row) { e.preventDefault(); (view || open)(); } });
  if (view) row.addEventListener("click", (e) => { if (!held && !e.target.closest("a, button, input")) view(); });
  return row;
}

// openable is a row that can only be read.
export function openable(row, view) {
  row.classList.add("holdable");
  row.tabIndex = 0;
  row.title = "Click to open";
  row.addEventListener("click", (e) => { if (!e.target.closest("a, button, input")) view(); });
  row.addEventListener("keydown", (e) => { if (e.key === "Enter" && e.target === row) { e.preventDefault(); view(); } });
  return row;
}

export function holdHint(rows = 1) {
  return rows ? h("p", { class: "hint" }, isManager() ? "Tap an entry to open it. Hold or right-click it to change or delete it." : "Tap an entry to open it.") : null;
}

// What the engine works out by itself or can't change afterwards.
const FIXED = new Set(["_undo", "undo", "created", "opening", "count_after", "product_id", "product_name", "withdrawal_until", "hatch_pct", "fertile_pct",
  "est_biomass_kg", "stage", "location_id", "status", "result", "inbreeding", "expected_due", "vaccine_id", "vaccine_name", "disease", "offspring",
  "sire_id", "sire_tag", "alive", "sex", "product", "site", "queen_seen", "eggs_seen", "strength", "end_season", "plot_crop_id", "child_id", "dose", "notes",
  "change", "crop_name", "tree_key", "replanted_with", "replanted_name", "replanted_key"]);

// Values an entry may not have yet but which are often forgotten.
const USUAL = {
  "event death": ["cause"], "event cull": ["cause"],
  "event sale": ["price_minor", "buyer", "buyer_phone"], "event harvest": ["price_minor", "buyer", "buyer_phone"], "event slaughter": ["price_minor", "buyer", "buyer_phone"],
  "plot harvest": ["qty_kg", "price_minor"], "plot fertilizer": ["cost_minor"], "plot spray": ["cost_minor"], "plot sowing": ["cost_minor"], "plot labour": ["people", "cost_minor"], "plot ploughing": ["cost_minor"], "plot watering": ["litres"],
  "hive feed": ["cost_minor"], "hive treatment": ["cost_minor"], "hive queen": ["cost_minor"], "hive harvest": ["honey_kg", "wax_kg", "price_minor"],
  "store add": ["cost_minor"], "store sell": ["price_minor"], "event labour": ["people", "cost_minor"], "event vet_visit": ["cost_minor"], "event treatment": ["cost_minor"], "event vaccination": ["cost_minor"], "event deworming": ["cost_minor"], "event illness": ["illness"],
  "houseplant labour": ["people", "cost_minor"], "houseplant feed": ["cost_minor"], "houseplant repot": ["cost_minor"], "houseplant pest": ["cost_minor"], "houseplant harvest": ["qty", "price_minor"],
};
const NAMES = { illness: "Disease, or what you see", sick: "How many are sick", people: "How many people", work: "Which work", count: "How many", price_minor: "Price received", cost_minor: "Cost", buyer_phone: "Buyer phone", buyer_email: "Buyer email", qty: "Quantity", qty_kg: "How many kg",
  weight_kg: "Weight (kg)", avg_weight_g: "Average weight (g)", honey_kg: "Honey (kg)", wax_kg: "Wax (kg)", sire_note: "Father", for: "For",
  withdrawal_days: "Days to wait before using milk, meat, eggs or honey", dead: "Born dead", replanted: "How many were replaced", kg: "Amount (kg or L)" };

const WEIGHTS = ["kg", "quintals", "tonnes"];

export function entryFields(kind, type, data) {
  // A harvest in a unit of weight has one number to correct; what one weighs follows from the count and the weight.
  const counted = (kind === "plot" || kind === "houseplant") && type === "harvest" && data.unit;
  const skip = counted ? ["unit", "unit_g", ...(WEIGHTS.includes(data.unit) ? ["qty_kg"] : [])] : [];
  const has = Object.keys(data).filter((k) => !FIXED.has(k) && !k.endsWith("_id") && !k.endsWith("_code") && ["number", "string", "boolean"].includes(typeof data[k]));
  return [...new Set([...(counted ? ["qty"] : []), ...has, ...(USUAL[`${kind} ${type}`] || []), ...(type === "trees" && (data.change === "died" || data.change === "removed") ? ["cause", "replanted"] : [])])].filter((k) => !skip.includes(k)).map((key) => ({ key, label: counted && key === "qty" ? `How many (${data.unit})` : counted && key === "qty_kg" ? "Weight of all of it (kg)" : NAMES[key] || label(key),
    sort: key.endsWith("_minor") ? "money" : typeof data[key] === "boolean" ? "yesno" : typeof data[key] === "number" || key.endsWith("_kg") || key === "litres" || key === "people" || key === "sick" || key === "replanted" ? "number" : "text" }));
}

export function minorText(minor) { return minor ? String(+(minor / 10 ** currencyDigits(cur())).toFixed(currencyDigits(cur()))) : ""; }

// entryChanges gives only the values that were changed, or throws with what is wrong.
export function entryChanges(fields, data, typed) {
  const out = {};
  for (const f of fields) {
    const v = typed["d_" + f.key], now = typeof v === "string" ? v.trim() : v, old = data[f.key];
    if (f.sort === "yesno") { if (now !== !!old) out[f.key] = now; continue; }
    if (f.sort === "text") { if (now !== (old ?? "")) out[f.key] = now; continue; }
    if (f.sort === "money") {
      const m = toMinor(now, cur());
      if (m === null) throw new Error(`${f.label} must be a number`);
      if (m !== (old || 0)) out[f.key] = m;
      continue;
    }
    if (now === "" && old === undefined) continue;
    const n = now === "" ? NaN : Number(now);
    if (!(n >= 0)) throw new Error(`${f.label} must be a number`);
    if (n !== old) out[f.key] = n;
  }
  return out;
}

// entryLines is everything a saved entry holds, as a name and a value each, without the engine's own bookkeeping.
const INNER = new Set(["undo", "created", "unit", "unit_g", "tree_key", "replanted_key", "notes", "note"]);
export function entryLines(kind, e) {
  const d = e.data || {}, out = [["Day", fmtDate(e.date)]];
  if (kind === "store" && e.qty_kg > 0) out.push(["How many kg", String(e.qty_kg)]);
  for (const k of Object.keys(d).filter((k) => !INNER.has(k) && !k.startsWith("_") && !k.endsWith("_id")).sort((a, b) => (b === "qty") - (a === "qty"))) {
    const v = d[k];
    const said = typeof v === "boolean" ? (v ? "Yes" : "No") : typeof v === "number" ? (k.endsWith("_minor") ? (v ? money(v, cur()) : "") : k === "qty" && d.unit ? `${v.toLocaleString()} ${d.unit}` : v.toLocaleString())
      : typeof v !== "string" ? "" : /^\d{4}-\d{2}-\d{2}$/.test(v) ? fmtDate(v) : v.replace(/_/g, " ");
    if (said) out.push([k === "qty_kg" && d.unit ? "Weight of all of it (kg)" : NAMES[k] || label(k), said]);
  }
  if (d.unit && d.unit_g > 0 && !WEIGHTS.includes(d.unit)) out.push(["One weighs about", `${d.unit_g / 1000} kg`]);
  return out;
}

// entryView shows one saved entry in full. costs are money entries of the same day and place; change opens it for correction.
export function entryView({ title, lines, notes = "", by = "", costs = [], change = null }) {
  const row = (k, v) => h("div", { class: "row between entry-line" }, h("span", { class: "muted" }, k), h("b", null, v));
  const m = modal({ title, icon: "📋", body: h("div", null, lines.filter(([, v]) => v).map(([k, v]) => row(k, v)),
    notes ? h("p", null, notes) : null,
    costs.length ? h("div", null, h("h3", { style: { margin: "14px 0 4px" } }, "Costs on this day"), costs.map((c) => row(c.description || label(c.category), money(c.amount_minor, c.currency)))) : null,
    by ? h("p", { class: "faint small" }, `Recorded by ${by}`) : null,
    h("div", { class: "modal-foot" }, change ? h("button", { type: "button", class: "btn", onclick: () => { m.close(); change(); } }, "✏️ Change or delete") : null,
      h("button", { type: "button", class: "btn primary", onclick: () => m.close() }, "Close"))) });
}

export const moneyView = (m) => entryView({ title: { setup: "Setup cost", income: "Money received" }[m.kind] || "Running cost", notes: m.description, by: m.created_by_name,
  lines: [["Day", fmtDate(m.date)], ["Amount", money(m.amount_minor, m.currency)], ["Category", label(m.category)], ["For", m.link_label]] });

const PATHS = { event: "events", plot: "plot-logs", hive: "hive-logs", store: "store-logs", houseplant: "houseplant-logs" };

// correctModal changes or deletes one saved entry. kind is event, plot, hive, store or houseplant.
// What each written figure or word is, so its box can offer the usual answers.
const PICKS = { cause: "death_cause", buyer: "buyer", dose: "dose", sire_note: "sire_note", site: "site", mark: "queen_mark", pests: "bee_pests", disease: "bee_disease", for: "fed_to",
  kg: "kg_day", qty_kg: "kg_day", honey_kg: "kg_day", litres: "litres", weight_kg: "kg_one", avg_weight_g: "weight_g", withdrawal_days: "days0", qty: "kg_day" };

export function correctModal(kind, e, title, after = rerender) {
  const data = e.data || {};
  const fields = entryFields(kind, e.type, data);
  const oldNotes = (kind === "event" ? data.notes : e.notes) || "";
  const hasKg = kind === "store" && e.qty_kg > 0;
  const err = h("p", { class: "error-text" });
  const path = farmPath(`/${PATHS[kind]}/${e.id}`);
  const form = h("form", { class: "form" },
    field("date", "Day", { type: "date", value: e.date, max: today(), required: true }),
    hasKg ? field("qty_kg", "How many kg", { picks: "kg_day", type: "number", min: 0, step: "any", value: e.qty_kg, required: true }) : null,
    fields.map((f) => f.sort === "yesno" ? h("label", { class: "check" }, h("input", { type: "checkbox", name: "d_" + f.key, checked: data[f.key] }), " ", f.label)
      : field("d_" + f.key, f.label + (f.sort === "money" ? ` (${cur()})` : ""), f.sort === "money" ? { picks: "price", inputmode: "decimal", value: minorText(data[f.key]) }
        : f.sort === "number" ? { picks: PICKS[f.key] || "count0", type: "number", min: 0, step: "any", value: data[f.key] ?? "" } : { picks: PICKS[f.key], value: data[f.key] ?? "" })),
    field("notes", "Notes", { type: "textarea", value: oldNotes }),
    err,
    h("div", { class: "modal-foot" },
      h("button", { type: "button", class: "btn danger", onclick: async () => {
        if (!(await confirmBox("Delete this entry?", `${title}. What it changed is put back too: head counts, stock and money.`, "Yes, delete"))) return;
        try { await api.post(path + "/void", { reason: "deleted on the laptop" }); m.close(); toast("🗑️ Entry deleted"); after(); } catch (ex) { err.textContent = ex.message; }
      } }, "🗑️ Delete"),
      h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const m = modal({ title, icon: "✏️", body: form });
  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const d = formData(form);
    try {
      const body = {}, changes = entryChanges(fields, data, d);
      if (d.date !== e.date) body.date = d.date;
      if (d.notes.trim() !== oldNotes) body.notes = d.notes.trim();
      if (hasKg && Number(d.qty_kg) !== e.qty_kg) body.qty_kg = Number(d.qty_kg);
      if (Object.keys(changes).length) body.data = changes;
      if (Object.keys(body).length) {
        await busy(form.querySelector("button.primary"), () => api.put(path, body));
        toast("✅ Entry changed");
      }
      m.close(); after();
    } catch (ex) { err.textContent = ex.message; }
  });
}

// correctable makes a history row open its entry; owners and managers can also change it, unless it was deleted already.
export function correctable(row, kind, e, title, costs = []) {
  const change = isManager() && !e.voided_at && !(kind === "hive" && e.type === "split") ? () => correctModal(kind, e, title) : null;
  const view = () => entryView({ title, lines: entryLines(kind, e), notes: e.notes || e.data?.notes || e.data?.note, by: e.created_by_name, costs, change });
  return change ? holdable(row, change, view) : openable(row, view);
}
