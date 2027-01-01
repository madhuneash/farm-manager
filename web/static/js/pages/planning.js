// Planning: everything about the future in one place. The planners, the farm plans kept, and what the next
// three months hold: births, eggs hatching, vaccines, harvests and the farmer's own reminders.

import { api } from "../api.js";
import { h, empty, fmtDate, relDays, listTabs, filled, nDays } from "../ui.js";
import { farmPath } from "../state.js";
import { rerender } from "../app.js";
import { noteModal } from "./notes.js";

const KINDS = { note: ["🔔", "Reminders"], birth_due: ["🍼", "Births"], hatch_due: ["🐣", "Eggs hatching"], vaccine_due: ["💉", "Vaccines"], harvest_due: ["🧺", "Harvests"] };
const HEADS = [["In the next 7 days", 7], ["In the next 30 days", 30], ["Later", Infinity]];

const link = (r) => r.kind === "shop" ? "#/shop?tab=orders&order=" + (r.subject_id || "") : r.subject_id ? `#/${r.subject_type === "location" ? "place" : r.subject_type}/${r.subject_id}` : r.kind === "vaccine_due" ? "#/health?tab=vaccination" : "#/reminders";
const row = (href, ico, title, meta) => h("a", { class: "item", href }, h("span", { class: "ico" }, ico),
  h("div", { class: "main-text" }, h("div", { class: "title" }, title), h("div", { class: "meta" }, meta)));

export async function planningPage(el) {
  const d = await api.get(farmPath("/planning"));
  el.append(h("div", { class: "page-head" }, h("div", null, h("h1", null, "🗓️ Planning"), h("p", { class: "sub" }, "Plan a farm or your breeding, and see what is coming")),
    h("button", { class: "btn primary", onclick: () => noteModal({ type: "farm", id: "", label: "" }, null, rerender) }, "＋ Add a reminder")));

  const soon = (rows) => {
    let after = 0;
    return HEADS.map(([head, upto]) => {
      const list = rows.filter((r) => r.days_left > after && r.days_left <= upto || !after && r.days_left <= 0);
      after = upto;
      return list.length ? h("div", null, h("h3", null, head), h("div", { class: "list" }, list.map((r) =>
        row(link(r), KINDS[r.kind]?.[0] || "🗓️", r.title, [relDays(r.date), fmtDate(r.date), r.time, r.detail].filter(Boolean).join(" · "))))) : null;
    });
  };
  const all = d.coming_up, parts = filled([["all", "All", all], ...Object.keys(KINDS).map((k) => [k, KINDS[k][1], all.filter((r) => r.kind === k)])]);
  el.append(h("div", { class: "stack" },
    h("div", { class: "card" }, h("h2", null, `🗓️ Coming up in ${nDays(d.days)}`), !all.length ? empty("🗓️", "Nothing coming up yet. Births, vaccines, harvests and your reminders show here.") : parts.length > 2 ? listTabs("coming", parts, soon) : h("div", null, soon(all))),
    d.plans.length ? h("div", { class: "card" }, h("h2", null, "🗺️ Your farm plans"), h("div", { class: "list" }, d.plans.map((p) =>
        row(`#/planner/${p.id}`, "🗺️", p.name, fmtDate(p.created_at.slice(0, 10)) + (p.built_at ? " · sheds added" : ""))))) : null));
}
