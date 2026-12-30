// Planning: everything about the future in one place. The planners, the farm plans kept, and what the next
// three months hold: births, eggs hatching, vaccines, harvests and the farmer's own reminders.

import { api } from "../api.js";
import { h, clear, empty, fmtDate, relDays } from "../ui.js";
import { farmPath, isManager } from "../state.js";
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

  const body = h("div", { class: "stack" }), chips = h("div", { class: "chips", style: { marginBottom: "14px" } });
  let kind = "";
  const kinds = Object.keys(KINDS).filter((k) => d.coming_up.some((r) => r.kind === k));
  const draw = () => {
    clear(chips).append(...(kinds.length > 1 ? ["", ...kinds] : []).map((k) => h("button", { class: "chip" + (k === kind ? " on" : ""), "aria-pressed": String(k === kind), onclick: () => { kind = k; draw(); } }, k ? KINDS[k].join(" ") : "All")));
    clear(body);
    let after = 0;
    for (const [head, upto] of HEADS) {
      const list = d.coming_up.filter((r) => (!kind || r.kind === kind) && r.days_left > after && r.days_left <= upto);
      after = upto;
      if (list.length) body.append(h("div", null, h("h3", null, head), h("div", { class: "list" }, list.map((r) =>
        row(link(r), KINDS[r.kind]?.[0] || "🗓️", r.title, [relDays(r.date), fmtDate(r.date), r.time, r.detail].filter(Boolean).join(" · "))))));
    }
    if (!d.coming_up.length) body.append(empty("🗓️", "Nothing coming up yet. Births, vaccines, harvests and your reminders show here."));
  };
  draw();

  el.append(h("div", { class: "grid cols-2" },
    h("div", { class: "card" }, h("h2", null, `🗓️ Coming up in ${d.days} days`), chips, body),
    h("div", { class: "stack" },
      h("div", { class: "card" }, h("h2", null, "✏️ Make a plan"), h("div", { class: "list" },
        row("#/planner", "📐", "Plan a farm", "Your land and animals in. Sheds, room, feed and first steps out."),
        row("#/breeding/plan", "🐣", "Plan breeding", "Say what you want to sell each month. See the parents, eggs, room and feed you need."),
        row("#/rotations", "🔄", "What to plant next", "Crops that follow well on each plot."),
        isManager() ? row("#/sell-time", "⚖️", "Best time to sell", "When more feed costs more than it adds.") : null,
        row("#/reminders", "🔔", "Reminders", "Your own jobs for any day ahead."))),
      d.plans.length ? h("div", { class: "card" }, h("h2", null, "🗺️ Your farm plans"), h("div", { class: "list" }, d.plans.map((p) =>
        row(`#/planner/${p.id}`, "🗺️", p.name, fmtDate(p.created_at.slice(0, 10)) + (p.built_at ? " · sheds added" : ""))))) : null)));
}
