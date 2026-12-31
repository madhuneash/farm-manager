// Correcting history: hold (or right-click) a past entry to change its day, numbers and notes, or to delete it. The
// engine puts what followed from the entry right too: head counts, stock, money and due dates.

import { api } from "../api.js";
import { h, modal, field, formData, busy, toast, today, label, toMinor, currencyDigits, confirmBox } from "../ui.js";
import { farmPath, isManager, cur } from "../state.js";
import { rerender } from "../app.js";

const HOLD_MS = 500;

// holdable makes a row open something when it is held, right-clicked, or chosen with the keyboard (Enter).
export function holdable(row, open) {
  let timer, x = 0, y = 0;
  const stop = () => { clearTimeout(timer); row.classList.remove("holding"); };
  row.classList.add("holdable");
  row.tabIndex = 0;
  row.title = "Hold or right-click to change or delete";
  row.addEventListener("pointerdown", (e) => {
    if (e.button !== 0 || e.target.closest("a, button, input")) return;
    x = e.clientX; y = e.clientY;
    row.classList.add("holding");
    timer = setTimeout(() => { stop(); open(); }, HOLD_MS);
  });
  row.addEventListener("pointermove", (e) => { if (Math.hypot(e.clientX - x, e.clientY - y) > 8) stop(); });
  for (const ev of ["pointerup", "pointerleave", "pointercancel"]) row.addEventListener(ev, stop);
  row.addEventListener("contextmenu", (e) => { if (e.target.closest("a")) return; e.preventDefault(); stop(); open(); });
  row.addEventListener("keydown", (e) => { if (e.key === "Enter" && e.target === row) { e.preventDefault(); open(); } });
  return row;
}

export function holdHint(rows = 1) {
  return isManager() && rows ? h("p", { class: "hint" }, "Hold or right-click an entry to change or delete it.") : null;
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
  "plot harvest": ["qty_kg", "price_minor"], "plot fertilizer": ["cost_minor"], "plot spray": ["cost_minor"], "plot sowing": ["cost_minor"], "plot watering": ["litres"],
  "hive feed": ["cost_minor"], "hive treatment": ["cost_minor"], "hive queen": ["cost_minor"], "hive harvest": ["honey_kg", "wax_kg", "price_minor"],
  "store add": ["cost_minor"], "store sell": ["price_minor"],
};
const NAMES = { count: "How many", price_minor: "Price received", cost_minor: "Cost", buyer_phone: "Buyer phone", buyer_email: "Buyer email", qty: "Quantity", qty_kg: "How many kg",
  weight_kg: "Weight (kg)", avg_weight_g: "Average weight (g)", honey_kg: "Honey (kg)", wax_kg: "Wax (kg)", sire_note: "Father", for: "For",
  withdrawal_days: "Days to wait before using milk, meat, eggs or honey", dead: "Born dead", replanted: "How many were replaced", kg: "Amount (kg or L)" };

const WEIGHTS = ["kg", "quintals", "tonnes"];

export function entryFields(kind, type, data) {
  // A harvest in a unit of weight has one number to correct; what one weighs follows from the count and the weight.
  const counted = kind === "plot" && type === "harvest" && data.unit;
  const skip = counted ? ["unit", "unit_g", ...(WEIGHTS.includes(data.unit) ? ["qty_kg"] : [])] : [];
  const has = Object.keys(data).filter((k) => !FIXED.has(k) && !k.endsWith("_id") && !k.endsWith("_code") && ["number", "string", "boolean"].includes(typeof data[k]));
  return [...new Set([...(counted ? ["qty"] : []), ...has, ...(USUAL[`${kind} ${type}`] || []), ...(type === "trees" && (data.change === "died" || data.change === "removed") ? ["cause", "replanted"] : [])])].filter((k) => !skip.includes(k)).map((key) => ({ key, label: counted && key === "qty" ? `How many (${data.unit})` : counted && key === "qty_kg" ? "Weight of all of it (kg)" : NAMES[key] || label(key),
    sort: key.endsWith("_minor") ? "money" : typeof data[key] === "boolean" ? "yesno" : typeof data[key] === "number" || key.endsWith("_kg") || key === "litres" || key === "replanted" ? "number" : "text" }));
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

// correctable makes a history row open its entry, for owners and managers, unless it was deleted already.
export function correctable(row, kind, e, title) {
  return isManager() && !e.voided_at && !(kind === "hive" && e.type === "split") ? holdable(row, () => correctModal(kind, e, title)) : row;
}
