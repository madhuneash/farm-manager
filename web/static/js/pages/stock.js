// Feed and stock: what's in store, how fast it's used and how many days are left.

import { api } from "../api.js";
import { h, modal, field, formData, busy, toast, today, toMinor, empty, label } from "../ui.js";
import { farmPath, species, enabledSpecies, isManager, cur } from "../state.js";
import { rerender } from "../app.js";
import { feedSuggestions } from "./feed.js";

export async function stockPage(el) {
  const items = await api.get(farmPath("/stock"));
  el.append(h("div", { class: "page-head" },
    h("div", null, h("h1", null, "🌾 Feed & stock"), h("p", { class: "sub" }, "Buying adds stock (and the cost); daily use takes it away. The app warns before you run out.")),
    isManager() ? h("button", { class: "btn primary", onclick: addItemModal }, "＋ Add item") : null));

  if (!items.length) {
    el.append(h("div", { class: "card" }, empty("🌾", "Add your feeds and medicines to track stock.", isManager() ? h("button", { class: "btn primary", onclick: addItemModal }, "＋ Add item") : null)));
    await feedSuggestions(el);
    return;
  }
  el.append(h("div", { class: "grid cols-3 stagger" }, items.map((it) => {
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
        h("button", { class: "btn small primary", onclick: () => moveModal(it, "in") }, "➕ Bought / received")));
  })));
  await feedSuggestions(el);
}

function addItemModal() {
  const err = h("p", { class: "error-text" });
  const form = h("form", { class: "form" },
    h("div", { class: "two" }, field("name", "Name", { required: true, placeholder: "e.g. Layer mash, Cattle feed, Fish pellets 2mm" }),
      field("kind", "Type", { options: [["feed", "Feed"], ["medicine", "Medicine"], ["bedding", "Bedding"], ["other", "Other"]] })),
    h("div", { class: "two" }, field("unit", "Unit", { required: true, placeholder: "kg, bag, litre, dose" }),
      field("species_id", "Mainly for", { options: [["", "All / several"], ...enabledSpecies().map((s) => [s.id, `${s.icon} ${s.name}`])] })),
    h("div", { class: "two" }, field("low_days_threshold", "Warn when fewer than (days) left", { type: "number", min: 1, value: 7 }), field("expiry_date", "Expiry date (optional)", { type: "date" })),
    err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const m = modal({ title: "Add stock item", icon: "🌾", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    try {
      await busy(form.querySelector("button.primary"), () => api.post(farmPath("/stock"), { ...d, low_days_threshold: Number(d.low_days_threshold), expiry_date: d.expiry_date || null }));
      m.close(); toast("🌾 Added"); rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}

function moveModal(it, dir) {
  const err = h("p", { class: "error-text" });
  const form = h("form", { class: "form" },
    h("div", { class: "two" }, field("qty", `Quantity (${it.unit})`, { type: "number", min: 0, step: "0.01", required: true, inputmode: "decimal" }),
      field("date", "Date", { type: "date", value: today(), max: today() })),
    dir === "in" && isManager() ? field("cost", `Price paid (${cur()}, optional)`, { inputmode: "decimal", hint: "Saved as a running cost automatically." }) : null,
    field("note", "Note (optional)"), err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const m = modal({ title: `${dir === "in" ? "Received" : "Used"}: ${it.name}`, icon: dir === "in" ? "➕" : "➖", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    try {
      const cost = d.cost ? toMinor(d.cost, cur()) : 0;
      if (cost === null) throw new Error("Price must be a number");
      await busy(form.querySelector("button.primary"), () => api.post(farmPath(`/stock/${it.id}/moves`), { direction: dir, qty: Number(d.qty), date: d.date, cost_minor: cost, note: d.note }));
      m.close(); toast("Saved"); rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}
