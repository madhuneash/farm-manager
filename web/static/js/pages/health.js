// Health: medicines and vaccines (with withdrawal periods), what is due, and recent treatments.

import { api } from "../api.js";
import { h, modal, field, formData, busy, toast, fmtDate, empty } from "../ui.js";
import { state, farmPath, isManager, refreshFarmData } from "../state.js";
import { rerender } from "../app.js";
import { remindersList } from "./dashboard.js";
import { eventIcon, eventName, eventSummary } from "./events.js";

export async function healthPage(el) {
  const [rem, events] = await Promise.all([
    api.get(farmPath("/reminders")),
    api.get(farmPath("/events?types=treatment,vaccination,deworming,death&limit=60")),
  ]);
  const due = rem.filter((r) => ["vaccine_due", "expiry"].includes(r.kind));
  el.append(h("div", { class: "page-head" },
    h("div", null, h("h1", null, "💉 Health"), h("p", { class: "sub" }, "Medicines, vaccines, doses due and withdrawal periods.")),
    isManager() ? h("button", { class: "btn primary", onclick: addProductModal }, "＋ Add medicine / vaccine") : null));

  const products = state.healthProducts;
  el.append(h("div", { class: "grid cols-2" },
    h("div", { class: "stack" },
      h("div", { class: "card" }, h("h2", null, "⏰ Due soon"), remindersList(due)),
      h("div", { class: "card" }, h("h2", null, "🧴 Medicines & vaccines"),
        products.length ? h("div", { class: "table-wrap" }, h("table", null,
          h("thead", null, h("tr", null, h("th", null, "Name"), h("th", null, "Type"), h("th", { class: "num" }, "Milk"), h("th", { class: "num" }, "Meat"), h("th", { class: "num" }, "Eggs"))),
          h("tbody", null, products.map((p) => h("tr", null, h("td", null, h("b", null, p.name), p.notes ? h("div", { class: "faint" }, p.notes) : null), h("td", null, p.kind),
            h("td", { class: "num" }, p.withdrawal_milk_days ? `${p.withdrawal_milk_days} d` : "—"),
            h("td", { class: "num" }, p.withdrawal_meat_days ? `${p.withdrawal_meat_days} d` : "—"),
            h("td", { class: "num" }, p.withdrawal_eggs_days ? `${p.withdrawal_eggs_days} d` : "—")))))) :
          empty("🧴", "Add the medicines and vaccines you use, with their withdrawal days from the label."),
        h("p", { class: "hint" }, "Withdrawal = days after a dose when milk, meat or eggs must not be sold. Check the product label or your vet."))),
    h("div", { class: "card" }, h("h2", null, "🩺 Recent treatments"),
      events.length ? h("div", { class: "timeline" }, events.map((e) =>
        h("div", { class: "tl" + (e.voided_at ? " voided" : ""), "data-ico": eventIcon(e.type) },
          h("div", { class: "what" }, h("a", { href: `#/${e.subject_type}/${e.subject_id}` }, e.subject_tag), " · ", eventName(e.type)),
          h("div", { class: "detail" }, eventSummary(e)), h("div", { class: "by" }, `${fmtDate(e.date)} · ${e.created_by_name}`)))) :
        empty("🩺", "No treatments recorded yet."))));
}

function addProductModal() {
  const err = h("p", { class: "error-text" });
  const form = h("form", { class: "form" },
    h("div", { class: "two" }, field("name", "Name", { required: true, placeholder: "e.g. FMD vaccine, Ivermectin" }),
      field("kind", "Type", { options: [["vaccine", "Vaccine"], ["medicine", "Medicine"], ["dewormer", "Dewormer"], ["supplement", "Supplement"]] })),
    h("p", { class: "muted small" }, "Withdrawal period in days (0 if none):"),
    h("div", { class: "three" }, field("withdrawal_milk_days", "Milk", { type: "number", min: 0, value: 0 }),
      field("withdrawal_meat_days", "Meat", { type: "number", min: 0, value: 0 }), field("withdrawal_eggs_days", "Eggs", { type: "number", min: 0, value: 0 })),
    field("notes", "Notes", { placeholder: "e.g. dose 1 ml per 50 kg, repeat every 6 months" }),
    err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const m = modal({ title: "Add medicine / vaccine", icon: "🧴", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    try {
      await busy(form.querySelector("button.primary"), () => api.post(farmPath("/health-products"), {
        name: d.name, kind: d.kind, notes: d.notes,
        withdrawal_milk_days: Number(d.withdrawal_milk_days || 0), withdrawal_meat_days: Number(d.withdrawal_meat_days || 0), withdrawal_eggs_days: Number(d.withdrawal_eggs_days || 0),
      }));
      await refreshFarmData();
      m.close(); toast("🧴 Saved"); rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}
