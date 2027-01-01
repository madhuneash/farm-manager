// Families: who bred whom. A flock keeps its rooster and hens, or the flock it was bred from; birds picked out of a
// flock keep that flock's parents; and every possible mate is checked against the family tree.

import { api } from "../api.js";
import { h, clear, modal, field, formData, busy, toast, label, callName, nameAndCode } from "../ui.js";
import { farmPath, isManager, species, state } from "../state.js";
import { rerender } from "../app.js";
import { eventModal } from "./events.js";

const SEX = { "chicken female": "Hen", "chicken male": "Rooster", "duck female": "Duck (female)", "duck male": "Drake" };
export const sexWord = (sp, sex) => SEX[`${sp} ${sex}`] || label(sex);
const nameOf = nameAndCode;
const link = (type, id, text) => h("a", { href: `#/${type}/${id}` }, text);

// parentsFields asks for the father, the mothers and the flock it was bred from, and warns when they are related.
export async function parentsFields(sp, { sire = "", dams = [], flock = "", note = "", self = "", single = false } = {}) {
  const [animals, batches] = await Promise.all([api.get(farmPath(`/animals?species=${sp}&status=all`)), single ? [] : api.get(farmPath(`/batches?species=${sp}&status=all`))]);
  const here = animals.filter((a) => a.id !== self && (state.meta.active_statuses.includes(a.status) || a.id === sire || dams.includes(a.id)));
  const males = here.filter((a) => a.sex === "male"), females = here.filter((a) => a.sex === "female");
  const flocks = batches.filter((b) => b.id !== self);
  const warn = h("p", { class: "error-text", role: "status" });
  const father = field("sire_id", `Father · ${sexWord(sp, "male")}`, { options: [["", "Not known"], ...males.map((a) => [a.id, nameOf(a)])], value: sire });
  const mother = single ? field("dam_id", `Mother · ${sexWord(sp, "female")}`, { options: [["", "Not known"], ...females.map((a) => [a.id, nameOf(a)])], value: dams[0] || "" }) : null;
  const boxes = single ? [] : females.map((a) => h("label", { class: "check" }, h("input", { type: "checkbox", value: a.id, checked: dams.includes(a.id) }), h("span", null, nameOf(a))));
  const from = single || !flocks.length ? null : field("parent_batch_id", "Or bred from this whole flock", { options: [["", "No"], ...flocks.map((b) => [b.id, nameOf(b)])], value: flock });
  const el = h("div", { class: "form" },
    males.length || females.length ? null : h("p", { class: "hint" }, "No breeding birds or animals with their own ID yet. Add one, or pick one from a flock's Family card."),
    father, field("sire_note", "Or: a male from elsewhere (optional)", { picks: "sire_note", value: note }), mother,
    boxes.length ? h("div", null, h("p", { class: "muted small" }, "Mothers (choose all that laid or gave birth):"), h("div", { class: "check-list" }, boxes)) : null,
    from, warn);
  const read = () => {
    const v = (n) => el.querySelector(`[name=${n}]`)?.value || "";
    const out = { sire_id: v("sire_id"), sire_note: v("sire_note").trim() };
    if (single) out.dam_id = v("dam_id");
    else { out.dam_ids = boxes.map((b) => b.querySelector("input")).filter((i) => i.checked).map((i) => i.value); out.parent_batch_id = v("parent_batch_id"); }
    return out;
  };
  let round = 0;
  el.addEventListener("change", async () => {
    const mine = ++round, p = read();
    let found = "";
    if (p.sire_id) for (const dam of single ? [p.dam_id] : [...p.dam_ids, p.parent_batch_id]) {
      if (!dam || found) continue;
      found = (await api.get(farmPath(`/breeding/check?dam=${dam}&sire=${p.sire_id}`)).catch(() => ({}))).relation || "";
    }
    if (mine === round) warn.textContent = found ? `⚠️ These parents are related: ${found}. Their young may be weak; choose another male if you can.` : "";
  });
  return { el, read };
}

async function parentsModal(type, r) {
  const flock = type === "batch";
  const p = await parentsFields(r.species_id, { sire: r.sire_id || "", dams: flock ? r.dam_ids || [] : [r.dam_id].filter(Boolean), flock: r.parent_batch_id || "", note: r.sire_note || "", self: r.id, single: !flock });
  const err = h("p", { class: "error-text" });
  const save = h("button", { class: "btn primary", onclick: async () => {
    try { await busy(save, () => api.patch(farmPath(`/${flock ? "batches" : "animals"}/${r.id}`), p.read())); m.close(); toast("Saved"); rerender(); } catch (ex) { err.textContent = ex.message; }
  } }, "Save");
  const m = modal({ title: `Parents of ${callName(r)}`, icon: "👪", body: h("div", null, p.el, err, h("div", { class: "modal-foot" }, h("button", { class: "btn", onclick: () => m.close() }, "Cancel"), save)) });
}

function kinRow(k, sp, checked) {
  const flock = k.type === "batch";
  return h("a", { class: "item", href: `#/${k.type}/${k.id}` }, h("span", { class: "ico" }, flock ? "👥" : species(sp).icon),
    h("div", { class: "main-text" }, h("div", { class: "title" }, nameOf(k)),
      h("div", { class: "meta" }, [flock ? `${k.count || 0} alive` : sexWord(sp, k.sex), state.meta.active_statuses.includes(k.status) ? "" : label(k.status)].filter(Boolean).join(" · ")),
      checked ? h("div", { class: "small " + (k.relation ? "neg" : "pos") }, k.relation ? `⛔ ${k.relation}` : "✅ Not related") : null));
}

// familyCard shows the parents, what was bred from it, the breeders picked from it and its possible mates.
export function familyCard(type, r, family) {
  if (!family) return null;
  const flock = type === "batch", sp = r.species_id;
  const parents = [];
  if (r.sire_id) parents.push(["Father", link("animal", r.sire_id, r.sire_tag)]);
  else if (r.sire_note) parents.push(["Father", r.sire_note]);
  if (flock) {
    const tags = (r.dam_tags || "").split(", ");
    (r.dam_ids || []).forEach((id, i) => parents.push(["Mother", link("animal", id, tags[i] || "?")]));
    if (r.parent_batch_id) parents.push(["Bred from flock", link("batch", r.parent_batch_id, r.parent_batch_tag)]);
  } else if (r.dam_id) parents.push(["Mother", link("animal", r.dam_id, r.dam_tag)]);
  if (family.origin) parents.push(["Came out of flock", link(family.origin.type, family.origin.id, nameOf(family.origin))]);
  const part = (title, list, none, checked, extra) => h("div", null, h("h3", { style: { marginTop: "16px" } }, `${title} (${list.length})`), extra || null,
    list.length ? h("div", { class: "list" }, list.map((k) => kinRow(k, sp, checked))) : h("p", { class: "faint small" }, none));
  return h("div", { class: "card", id: "family" }, h("h2", null, "👪 Family"),
    family.warning ? h("div", { class: "banner alert" }, "⚠️", `Its parents are related: ${family.warning}.`) : null,
    parents.length ? h("div", { class: "facts" }, parents.map(([k, v]) => h("div", { class: "fact" }, h("div", { class: "k" }, k), h("div", { class: "v" }, v))))
      : h("p", { class: "muted" }, "Parents not recorded yet. With its parents known, the app can warn you about inbreeding."),
    isManager() ? h("div", { class: "actions" }, h("button", { class: "btn small", onclick: () => parentsModal(type, r) }, "👪 Set the parents")) : null,
    flock || family.flocks.length ? part("Bred from it", family.flocks, "No flocks bred from this one yet. Choose it as the parent when you add the next flock.") : null,
    flock ? part("Breeders picked from it", family.breeders, "None yet.", false, h("div", null,
      h("p", { class: "muted small" }, "A bird you keep for breeding gets its own ID and leaves the flock's count. Its family comes with it."),
      r.status === "active" && r.live_count > 0 ? h("button", { class: "btn small", onclick: () => eventModal("batch", r, "promote", rerender) }, "🏅 Pick a breeder") : null)) : null,
    part("Possible mates", family.mates, flock ? "No breeding males with their own ID here yet." : "No possible mates here yet.", true,
      family.mates.length ? h("p", { class: "muted small" }, "Unrelated ones first. Avoid the ones marked in red.") : null));
}
