// Event forms: everything that can happen to an animal or batch, with the right fields per species.

import { api, postQueued } from "../api.js";
import { h, clear, modal, field, formData, busy, toast, today, label, money, toMinor, fmtDate, callName, nameAndCode } from "../ui.js";
import { state, farmPath, species, isManager, locationOptions, fits, conv, cur } from "../state.js";
import { rerender } from "../app.js";

const ICONS = {
  heat: "💗", service: "💞", preg_check: "🩺", birth: "🍼", abortion: "💔", dry_off: "🥛", move: "🚚", treatment: "💊",
  vaccination: "💉", deworming: "🪱", weigh: "⚖️", production: "🥛", status: "🏷️", death: "🕊️", sale: "💰", slaughter: "🔪",
  given_away: "🎁", note: "📝", stock: "➕", hatch: "🐣", candling: "🔦", cull: "✂️", harvest: "🎣", stage: "📈",
  sample: "🧪", split: "➗", promote: "⭐", close: "📦", removed: "🗂️", labour: "👷", illness: "🤒", vet_visit: "🩺", cleaning: "🧹", repair: "🔧",
};
// What an animal or a flock gives is named by what it is: milk from an animal, eggs from a flock.
const gives = (t, of) => t === "production" && ({ animal: "milk", batch: "eggs" }[of] || of);
export const eventIcon = (t, of) => gives(t, of) === "eggs" ? "🥚" : ICONS[t] || "•";

const NAMES = {
  heat: "Heat seen", service: "Mating / AI", preg_check: "Pregnancy check", birth: "Birth", abortion: "Lost pregnancy",
  dry_off: "Dry off", move: "Move", treatment: "Treatment", vaccination: "Vaccination", deworming: "Deworming",
  weigh: "Weigh", production: "Production", status: "Health status", death: "Death", sale: "Sale", slaughter: "Slaughter",
  given_away: "Given away", note: "Note", stock: "Add stock", hatch: "Hatch", candling: "Egg candling", cull: "Cull",
  harvest: "Harvest", stage: "Change stage", sample: "Weight sample", split: "Split batch", promote: "Keep one as breeder",
  close: "Close batch", removed: "Remove from list", labour: "Labour", illness: "Disease seen", vet_visit: "Vet visit", cleaning: "Cleaning",
};
export const eventName = (t, of) => ({ milk: "Milk", eggs: "Eggs" })[gives(t, of)] || NAMES[t] || label(t);

// Which events to offer for an animal, given its sex, status and species.
export function animalEvents(a, sp) {
  const list = [];
  const female = a.sex === "female";
  const mammal = sp.category === "livestock";
  if (female && mammal) {
    const expecting = a.status === "served" || a.status === "pregnant";
    if (a.status !== "pregnant") {
      if (!sp.induced_ovulator) list.push("heat");
      list.push("service");
    }
    if (expecting) list.push("preg_check", "birth", "abortion");
    else list.push("birth");
    if (a.status === "lactating") list.push("dry_off");
  }
  list.push("illness", "vet_visit", "treatment", "vaccination", "deworming", "weigh", "labour", "cleaning");
  if (female && (sp.products || []).includes("milk")) list.push("production");
  list.push("move", "status", "sale", "slaughter", "death", "given_away");
  if (isManager()) list.push("removed");
  return list;
}

export function batchEvents(b, sp) {
  const list = [];
  const fish = (sp.category || "").startsWith("fish");
  const poultry = sp.category === "poultry";
  if (b.stage === "incubating") list.push("candling", "hatch");
  if (poultry && b.stage !== "incubating") list.push("production");
  if (fish) list.push("sample");
  else list.push("weigh");
  list.push("stage", "stock", "death", "cull", fish ? "harvest" : "sale", "illness", "vet_visit", "treatment", "vaccination", "labour", "cleaning", "move", "split");
  if (!fish) list.push("promote");
  list.push("close");
  if (isManager()) list.push("removed");
  return list;
}

// eventSummary turns an event into one readable line.
export function eventSummary(e) {
  const d = e.data || {};
  const c = cur();
  const parts = [];
  switch (e.type) {
    case "service":
      parts.push(d.method === "ai" ? "AI" : "Natural");
      if (d.sire_tag || d.sire_note) parts.push(`sire ${d.sire_tag || d.sire_note}`);
      if (d.expected_due) parts.push(`due ${fmtDate(d.expected_due)}`);
      if (d.inbreeding) parts.push(`⚠️ ${d.inbreeding}`);
      break;
    case "preg_check": parts.push(d.result === "positive" ? "✅ Pregnant" : "❌ Not pregnant"); if (d.expected_due) parts.push(`due ${fmtDate(d.expected_due)}`); break;
    case "birth": parts.push(`${d.alive || 0} alive`); if (d.dead) parts.push(`${d.dead} dead`); if (d.created?.length) parts.push(`new: ${d.created.join(", ")}`); break;
    case "move": break;
    case "treatment": case "vaccination": case "deworming":
      parts.push(d.product_name || ""); if (d.dose) parts.push(d.dose); if (d.next_due) parts.push(`next ${fmtDate(d.next_due)}`);
      if (d.cost_minor) parts.push(money(d.cost_minor, c));
      if (d.withdrawal_until) parts.push("withdrawal: " + Object.entries(d.withdrawal_until).map(([k, v]) => `${k} until ${fmtDate(v)}`).join(", "));
      break;
    case "weigh": if (d.weight_kg) parts.push(`${conv.kgOut(d.weight_kg).toFixed(1)} ${conv.kgUnit()}`); if (d.avg_weight_g) parts.push(`avg ${d.avg_weight_g} g`); if (d.est_biomass_kg) parts.push(`≈${d.est_biomass_kg} kg total`); break;
    case "production": parts.push(`${d.qty} ${d.unit && d.unit !== d.product ? d.unit + " " : ""}${d.product}`); if (d.broken) parts.push(`${d.broken} broken`); break;
    case "status": parts.push(label(d.status)); break;
    case "labour": case "cleaning": case "vet_visit": parts.push(d.work || d.reason); if (d.people) parts.push(`${d.people} ${d.people === 1 ? "person" : "people"}`); if (d.cost_minor) parts.push(money(d.cost_minor, c)); break;
    case "illness": parts.push(d.illness); if (d.sick) parts.push(`${d.sick} sick`); break;
    case "death": case "cull": if (d.count) parts.push(`${d.count}`); if (d.cause) parts.push(d.cause); break;
    case "removed": if (d.reason) parts.push(d.reason); break;
    case "sale": case "harvest": case "slaughter":
      if (d.count) parts.push(`${d.count}`); if (d.weight_kg) parts.push(`${d.weight_kg} kg`);
      if (d.price_minor) parts.push(money(d.price_minor, c)); if (d.buyer) parts.push(`to ${d.buyer}${d.buyer_phone ? " · " + d.buyer_phone : ""}${d.buyer_email ? " · " + d.buyer_email : ""}`); break;
    case "stock": case "hatch": if (d.count != null) parts.push(`${d.opening ? "opening count " : "+"}${d.count}`); if (d.hatch_pct != null) parts.push(`${d.hatch_pct}% hatched`); break;
    case "candling": parts.push(`${d.fertile}/${d.eggs_set} fertile`); if (d.fertile_pct != null) parts.push(`${d.fertile_pct}%`); break;
    case "stage": parts.push(`→ ${label(d.stage)}`); break;
    case "sample": parts.push(`${d.sample_count} fish, avg ${d.avg_weight_g} g`); if (d.est_biomass_kg) parts.push(`≈${d.est_biomass_kg} kg in pond`); break;
    case "split": case "promote": if (d.created?.length) parts.push(`new: ${d.created.join(", ")}`); break;
  }
  if (d.count_after != null && !["stock"].includes(e.type)) parts.push(`(${d.count_after} left)`);
  if (d.notes) parts.push(d.notes);
  if (d.text) parts.push(d.text);
  if (e.voided_at) parts.push(`VOIDED${e.void_reason ? ": " + e.void_reason : ""}`);
  return parts.filter(Boolean).join(" · ");
}

// Builds the form fields for one event type.
async function fieldsFor(type, subjectType, subject, sp) {
  const f = [];
  const notes = () => field("notes", "Notes (optional)", { type: "textarea" });
  const count = (lbl = "How many", req = true) => field("count", lbl, { picks: "count", type: "number", min: 0, step: 1, required: req, inputmode: "numeric" });
  const price = (lbl = "Price received (optional)") => isManager() ? field("price", `${lbl} (${cur()})`, { picks: "price", inputmode: "decimal", placeholder: "0" }) : null;
  const cost = (lbl = "Cost (optional)") => isManager() ? field("cost", `${lbl} (${cur()})`, { picks: "price", inputmode: "decimal", placeholder: "0" }) : null;
  const batch = subjectType === "batch";
  switch (type) {
    case "labour": f.push(field("work", "Which work", { list: ["Feeding", "Cleaning", ...(batch ? ["Collecting eggs"] : ["Milking", "Grazing"]), "Carrying"], value: "Feeding", required: true }),
      field("people", "How many people", { picks: "count", type: "number", min: 1, max: 1000, step: 1, value: 1, inputmode: "numeric" }), cost("Paid (optional)"), notes()); break;
    case "cleaning": f.push(field("work", "What was cleaned", { list: ["Shed or pen", "Bedding changed", "Feed and water pots", "Disinfected"], value: "Shed or pen", required: true }), notes()); break;
    case "vet_visit": f.push(field("reason", "Reason"), cost("Paid (optional)"), notes()); break;
    case "illness": f.push(field("illness", "Disease, or what you see", { picks: `illness:${(sp.category || "").startsWith("fish") ? "fish" : subject.species_id}`, required: true }),
      batch ? field("sick", "How many are sick", { picks: "count", type: "number", min: 1, step: 1, inputmode: "numeric" }) : null, notes()); break;
    case "heat": case "abortion": case "dry_off": case "given_away": case "close": f.push(notes()); break;
    case "service": {
      const males = await api.get(farmPath(`/animals?species=${subject.species_id}&sex=male`));
      const result = h("div", { class: "hint" });
      const sire = h("select", { name: "sire_id", onchange: async () => {
        result.textContent = "";
        if (!sire.value) return;
        const r = await api.get(farmPath(`/breeding/check?dam=${subject.id}&sire=${sire.value}`));
        result.textContent = r.related ? `⚠️ Inbreeding risk: they are ${r.relation}.` : "✅ No close relation found.";
        result.className = r.related ? "error-text" : "hint";
      } }, h("option", { value: "" }, "— outside sire / AI straw —"), males.map((m) => h("option", { value: m.id }, `${nameAndCode(m)}`)));
      f.push(field("method", "Method", { options: [["natural", "Natural mating"], ["ai", "Artificial insemination (AI)"]] }),
        h("label", null, "Sire on this farm", sire, result),
        field("sire_note", "Or outside sire / semen straw", { picks: "sire_note", placeholder: "e.g. HF bull #2231, straw batch 44" }), notes());
      break;
    }
    case "preg_check": f.push(field("result", "Result", { options: [["positive", "✅ Pregnant"], ["negative", "❌ Not pregnant"]] }), notes()); break;
    case "birth": {
      f.push(h("div", { class: "two" }, field("alive", "Born alive", { picks: "young", type: "number", min: 0, step: 1, value: 1, required: true }),
        field("dead", "Born dead", { picks: "young", type: "number", min: 0, step: 1, value: 0 })));
      if (!sp.young_as_batch) {
        const rows = h("div", { class: "stack" });
        const alive = () => Number(document.querySelector('.modal [name="alive"]')?.value || 0);
        const draw = () => {
          clear(rows);
          for (let i = 0; i < Math.min(alive(), 12); i++) {
            rows.append(h("div", { class: "two" },
              field(`kid_sex_${i}`, `${label(sp.young_name || "young")} ${i + 1}: sex`, { options: [["unknown", "Not checked"], ["female", "Female"], ["male", "Male"]] }),
              field(`kid_name_${i}`, "Name (optional)")));
          }
        };
        setTimeout(() => { document.querySelector('.modal [name="alive"]')?.addEventListener("input", draw); draw(); }, 0);
        f.push(rows);
      } else {
        f.push(h("p", { class: "hint" }, `The ${sp.young_name || "young"}s become one litter batch. Keep a breeder later with "Keep one as breeder".`));
      }
      f.push(notes());
      break;
    }
    case "move": f.push(field("location_id", "New location", { options: locationOptions(subject.species_id), required: true })); break;
    case "treatment": case "vaccination": case "deworming": {
      const kinds = { treatment: ["medicine", "supplement"], vaccination: ["vaccine"], deworming: ["dewormer"] }[type];
      const products = state.healthProducts.filter((p) => kinds.includes(p.kind) && fits(p, subject.species_id));
      f.push(field("product_id", "Medicine / vaccine", {
        options: [["", "— type a name below —"], ...products.map((p) => [p.id, `${p.name}${p.withdrawal_milk_days || p.withdrawal_meat_days || p.withdrawal_eggs_days ? " ⏳" : ""}`])],
        hint: "Products with ⏳ have a withdrawal period: the app will warn you not to sell milk, eggs or meat until it ends. Add products under Health › 🧴 Medicines." }),
        field("product_name", "Or name (if not in the list)", { picks: "medicine" }),
        h("div", { class: "two" }, ["meat", ...["milk", "eggs"].filter((k) => (sp.products || []).includes(k))].map((k) => field("wait_" + k, `Days to wait for ${k}, from the label`, { picks: "days0", type: "number", min: 0, max: 365, step: 1 }))),
        h("p", { class: "hint" }, "For a medicine you type in. Left empty, the legal minimum is used: 7 days for milk and eggs, 28 for meat."),
        h("div", { class: "two" }, field("dose", "Dose", { picks: "dose", placeholder: "e.g. 10 ml" }), field("next_due", "Next dose due (optional)", { type: "date" })),
        cost(), notes());
      break;
    }
    case "weigh":
      if (subjectType === "animal") f.push(field("weight", `Weight (${conv.kgUnit()})`, { picks: "kg_one", type: "number", step: "0.1", min: 0, required: true }));
      else f.push(field("avg_weight_g", "Average weight per head (g)", { picks: "weight_g", type: "number", step: "1", min: 0, required: true }));
      f.push(notes());
      break;
    case "production": {
      const products = subjectType === "batch" ? ["eggs"] : (sp.products || []).filter((p) => ["milk", "wool", "eggs"].includes(p));
      const product = products[0] || "milk";
      f.push(field("product", "Product", { options: products.length ? products : ["milk"] }),
        h("div", { class: "two" }, field("qty", product === "eggs" ? "Eggs collected" : "Quantity", { picks: product === "eggs" ? "eggs" : "litres", type: "number", min: 0, step: "0.1", required: true }),
          product === "eggs" ? field("broken", "Broken / cracked", { picks: "count0", type: "number", min: 0, step: 1 }) : field("unit", "Unit", { options: units(["litre", "kg"]) })));
      break;
    }
    case "status": f.push(field("status", "Status", { options: [["active", "Healthy / active"], ["sick", "Sick"], ["quarantine", "Quarantine"],
      ...(subject.sex !== "male" && sp.category === "livestock" ? [["pregnant", "Pregnant"], ...((sp.products || []).includes("milk") ? [["lactating", "Lactating"], ["dry", "Dry"]] : [])] : [])] }), notes()); break;
    case "death": f.push(subjectType === "batch" ? count("How many died") : null, field("cause", "Cause (if known)", { picks: "death_cause", placeholder: "e.g. disease, predator, heat" }), notes()); break;
    case "cull": f.push(count("How many culled"), field("cause", "Reason", { picks: "cull_reason" })); break;
    case "sale": f.push(subjectType === "batch" ? count("How many sold") : null, subjectType === "batch" ? field("weight_kg", "Total weight (kg, optional)", { picks: "kg_one", type: "number", step: "0.1" }) : null,
      price(), field("buyer", "Buyer (optional)", { picks: "buyer" }), h("div", { class: "two" }, field("buyer_phone", "Buyer phone (optional)", { type: "tel", placeholder: "+91 98765 43210" }), field("buyer_email", "Buyer email (optional)", { type: "email" })), notes()); break;
    case "harvest": f.push(count("How many harvested", false), field("weight_kg", "Total weight (kg)", { picks: "kg_one", type: "number", step: "0.1" }), price("Sale price"), field("buyer", "Buyer (optional)", { picks: "buyer" }), h("div", { class: "two" }, field("buyer_phone", "Buyer phone (optional)", { type: "tel", placeholder: "+91 98765 43210" }), field("buyer_email", "Buyer email (optional)", { type: "email" }))); break;
    case "slaughter": f.push(field("weight_kg", "Carcass weight (kg, optional)", { picks: "kg_one", type: "number", step: "0.1" }), price("Meat sale price (optional)"), notes()); break;
    case "stock": f.push(count("How many added"), notes()); break;
    case "hatch": f.push(count("How many hatched"), notes()); break;
    case "candling": f.push(h("div", { class: "two" }, field("eggs_set", "Eggs checked", { picks: "eggs", type: "number", min: 0, value: subject.live_count, required: true }),
      field("fertile", "Fertile eggs", { picks: "eggs", type: "number", min: 0, required: true }))); break;
    case "stage": f.push(field("stage", "New stage", { options: (sp.stages && sp.stages.length ? sp.stages : ["growing", "laying", "market"]), value: subject.stage })); break;
    case "sample": f.push(h("div", { class: "two" }, field("sample_count", "Fish weighed", { picks: "count", type: "number", min: 1, step: 1, required: true }),
      field("sample_weight_g", "Their total weight (g)", { picks: "weight_g", type: "number", min: 1, step: "1", required: true })),
      h("p", { class: "hint" }, "The app works out the average weight and the total weight in the pond.")); break;
    case "split": f.push(count("How many move to the new batch"), field("location_id", "Where to", { options: locationOptions(subject.species_id) })); break;
    case "promote": f.push(field("sex", "Sex", { options: [["female", "Female"], ["male", "Male"], ["unknown", "Not sure"]] }), field("nickname", "Name (optional)"),
      h("p", { class: "hint" }, "Takes one out of this batch and gives it its own ID, so you can track its breeding.")); break;
    case "note": f.push(field("text", "Note", { type: "textarea", required: true })); break;
    case "removed": f.push(h("p", { class: "muted" }, "It moves to past animals (Animals → No longer on the farm). Nothing is deleted: its history stays, and voiding this entry puts it back. If it was sold or died, record a sale or death instead."),
      field("reason", "Why", { picks: "void_reason", placeholder: "e.g. entered by mistake, lost, moved to another farm" })); break;
  }
  return f.filter(Boolean);
}

function units(list) { return list; }

// Converts form values into event data (numbers, money in minor units, metric).
function toData(type, raw, subjectType) {
  const d = {};
  const num = (k) => (raw[k] === "" || raw[k] == null ? undefined : Number(raw[k]));
  for (const [k, v] of Object.entries(raw)) {
    if (v === "" || k === "date" || k.startsWith("kid_") || k === "price" || k === "cost" || k === "weight") continue;
    d[k] = v;
  }
  for (const k of ["alive", "dead", "count", "qty", "broken", "eggs_set", "fertile", "sample_count", "sample_weight_g", "avg_weight_g", "weight_kg", "people", "sick", "wait_meat", "wait_milk", "wait_eggs"]) {
    if (num(k) !== undefined) d[k] = num(k);
  }
  if (raw.weight) d.weight_kg = Math.round(conv.kgIn(Number(raw.weight)) * 100) / 100;
  if (raw.price) {
    const m = toMinor(raw.price, cur());
    if (m === null) throw new Error("Price must be a number");
    if (m > 0) d.price_minor = m;
  }
  if (raw.cost) {
    const m = toMinor(raw.cost, cur());
    if (m === null) throw new Error("Cost must be a number");
    if (m > 0) d.cost_minor = m;
  }
  if (type === "birth") {
    const kids = [];
    for (let i = 0; i < (d.alive || 0); i++) {
      if (raw[`kid_sex_${i}`] === undefined) break;
      kids.push({ sex: raw[`kid_sex_${i}`] || "unknown", nickname: raw[`kid_name_${i}`] || "" });
    }
    if (kids.length) d.offspring = kids;
  }
  if (type === "production" && subjectType === "batch") d.unit = "eggs";
  return d;
}

// eventModal opens the form for one event and records it. onSaved(result) is called after saving.
export async function eventModal(subjectType, subject, type, onSaved) {
  const sp = species(subject.species_id);
  const err = h("p", { class: "error-text" });
  const fields = await fieldsFor(type, subjectType, subject, sp);
  const form = h("form", { class: "form" },
    field("date", "Date", { type: "date", value: today(), required: true, max: today() }),
    ...fields, err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"),
      h("button", { class: "btn primary", type: "submit" }, "Save")));
  const m = modal({ title: `${eventName(type, subjectType)} · ${callName(subject)}`, icon: eventIcon(type, subjectType), body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      const raw = formData(form);
      const body = { subject_type: subjectType, subject_id: subject.id, type, date: raw.date, data: toData(type, raw, subjectType) };
      const res = await busy(form.querySelector("button[type=submit]"), () => postQueued(farmPath("/events"), body));
      m.close();
      if (res.queued) { toast("📴 Saved on this device. It will be sent when you're online."); return; }
      toast(`${eventIcon(type, subjectType)} ${eventName(type, subjectType)} saved`);
      for (const w of res.warnings || []) toast("⚠️ " + w, "warn");
      if (res.created?.length) toast(`🎉 New: ${res.created.join(", ")}`);
      onSaved && onSaved(res);
    } catch (ex) {
      err.textContent = ex.message;
    }
  });
}

// quickEventModal lets the user find an animal or batch first, then pick what happened.
export function quickEventModal() {
  const results = h("div", { class: "list", style: { marginTop: "10px" } });
  let timer;
  const input = h("input", { type: "search", placeholder: "Type an ID, tag or name (e.g. COW-26-0001)…", oninput: () => {
    clearTimeout(timer);
    timer = setTimeout(async () => {
      clear(results);
      const q = input.value.trim();
      if (!q) return;
      const found = (await api.get(farmPath("/lookup?q=" + encodeURIComponent(q)))).filter((r) => r.type !== "location");
      if (!found.length) results.append(h("p", { class: "faint" }, "Nothing found."));
      for (const r of found) {
        results.append(h("button", { type: "button", class: "item", onclick: async () => {
          const data = await api.get(farmPath(`/${r.type === "animal" ? "animals" : "batches"}/${r.id}`));
          const subject = data.animal || data.batch;
          const types = r.type === "animal" ? animalEvents(subject, data.species) : batchEvents(subject, data.species);
          clear(m.box.querySelector(".pick"));
          m.box.querySelector(".pick").append(h("h3", null, `What happened to ${callName(subject)}?`), h("div", { class: "actions" },
            types.map((t) => h("button", { type: "button", class: "btn small", onclick: () => { m.close(); eventModal(r.type, subject, t, () => rerender()); } }, `${eventIcon(t, r.type)} ${eventName(t, r.type)}`))));
        } }, h("span", { class: "ico" }, r.type === "animal" ? "🐾" : "👥"), h("div", { class: "main-text" }, h("div", { class: "title" }, [r.label.replace(/^ · /, ""), r.tag].filter(Boolean).join(" · ")))));
      }
    }, 200);
  } });
  const m = modal({ title: "Record an event", icon: "📝", body: h("div", null, input, results, h("div", { class: "pick", style: { marginTop: "14px" } })) });
}
