// Trees, counted one by one: how many stand in each plot, and which died or were replaced, when and why. The engine
// works the number out from the entries, so a lost tree stays on record like an animal that died.

import { api, newId, postQueued } from "../api.js";
import { h, clear, modal, field, formData, busy, toast, today, fmtDate, empty, listTabs, nDays } from "../ui.js";
import { state, farmPath, isManager } from "../state.js";
import { rerender, query } from "../app.js";
import { correctable, holdHint } from "./correct.js";

// treeCrops lists a plot's tree crops; the field's own crop has an empty id.
export function treeCrops(p) {
  const of = (c, id) => ({ id, name: c.crop_name, icon: c.icon || "🌳", have: c.trees, lost: c.trees_lost, replaced: c.trees_replaced, status: c.status,
    planted: c.planted_on || "", days: c.age_days, stage: c.age_stage || "", byAge: c.age_stage_auto || "", chosen: c.tree_stage || "", timber: !!c.timber, variety: c.variety });
  return [...(p.tree_crop && p.crop_id ? [of(p, "")] : []), ...(p.crops || []).filter((c) => c.tree_crop).map((c) => of(c, c.id))];
}

// Trees of one kind planted in different years are age groups, each with its own number and stage.
const STAGES = { sapling: ["🌱", "Sapling"], growing: ["🌿", "Growing"], yielding: ["🧺", "Yielding"], old: ["🍂", "Old"] };
export function stageName(stage, timber, plant = false) {
  const [ico, name] = STAGES[stage] || ["❔", "Stage not set"];
  return `${plant && stage === "yielding" ? "🪴" : timber && stage === "yielding" ? "🪓" : ico} ${stage === "yielding" && timber ? "Ready to cut" : plant && stage === "sapling" ? "Young plant" : plant && stage === "yielding" ? "Full grown" : name}`;
}
export const stageOptions = (timber, plant) => [["", "Go by the age"], ...Object.keys(STAGES).map((k) => [k, stageName(k, timber, plant)])];
export function ageText(days) {
  if (days == null) return "";
  const y = Math.floor(days / 365.25);
  return y >= 2 ? `${y} years` : y === 1 ? "1 year" : days >= 60 ? `${Math.floor(days / 30.44)} months` : `${nDays(days)}`;
}

// cropLabel tells apart two plantings of the same crop in one plot by the year.
export function cropLabel(p, c) {
  const all = [p, ...(p.crops || [])].filter((x) => x.crop_name === c.crop_name);
  return all.length > 1 && c.planted_on ? `${c.crop_name} (${c.planted_on.slice(0, 4)})` : c.crop_name;
}
const groupLabel = (all, c) => all.filter((x) => x.name === c.name).length > 1 ? `${c.name} · ${[c.planted && c.planted.slice(0, 4), stageName(c.stage, c.timber)].filter(Boolean).join(" · ")}` : c.name;

// treesIn gives all the trees counted in a plot, or null when none are.
export function treesIn(p) {
  const known = treeCrops(p).filter((c) => c.have != null);
  return known.length ? known.reduce((a, c) => a + c.have, 0) : null;
}

// isTree says whether a crop chosen in a form is counted tree by tree.
export function isTree(c) {
  if (!c) return false;
  if (c.crop_id !== "custom") return !!(state.meta.crops || []).find((g) => g.id === c.crop_id)?.tree;
  return !c.crop_info || !!c.crop_info.tree || !c.crop_info.kind;
}

// treesField asks for the number while a new tree crop is chosen: sync shows or hides it, value gives the number or null.
export function treesField(old = null) {
  const el = field("trees", "Number of trees (optional)", { picks: "count", type: "number", min: 0, step: 1 });
  let on = false;
  return {
    el,
    sync: (c) => { on = isTree(c) && (!old?.crop_id || old.crop_id !== c.crop_id || old.crop_name !== c.crop_name); el.style.display = on ? "" : "none"; },
    value: () => { const v = el.querySelector("input").value; return on && v !== "" ? Math.round(Number(v)) : null; },
  };
}

const WORDS = { count: ["🔢", "counted"], planted: ["🌱", "planted"], died: ["🥀", "died"], removed: ["🪓", "taken out"] };
const lost = (d) => d.change === "died" || d.change === "removed";

// treeLine and treeSwap put an entry about trees in words.
export function treeLine(l) { const d = l.data || {}, [ico, word] = WORDS[d.change] || ["🌳", ""]; return `${ico} ${d.crop_name}: ${d.count} ${word}`; }
export function treeSwap(l) { const d = l.data || {}; return !lost(d) ? "" : d.replanted > 0 ? `♻️ Replaced: ${d.replanted} · ${d.replanted_name}` : "Not replaced"; }

const row = (l, plot = "") => correctable(h("div", { class: "item" }, h("div", { class: "main-text" },
  h("div", { class: "title" }, treeLine(l)),
  h("div", { class: "meta" }, [fmtDate(l.date), plot, treeSwap(l), l.data?.cause && `Cause: ${l.data.cause}`].filter(Boolean).join(" · ")),
  l.notes ? h("div", { class: "small muted" }, l.notes) : null)), "plot", l, treeLine(l));

// treesCard shows a plot's trees, what can be recorded, and what happened to them. Null when it has none.
export function treesCard(p, logs = []) {
  const crops = treeCrops(p);
  if (!crops.length && !logs.length) return null;
  const btn = (text, change, c, main) => h("button", { class: `btn small${main ? " primary" : ""}`, onclick: () => treeModal(p, change, c.id) }, text);
  const group = (c) => h("div", { class: "item" }, h("span", { class: "ico" }, c.icon), h("div", { class: "main-text" },
      h("div", { class: "title" }, c.name, c.have == null ? "" : `: ${c.have.toLocaleString()} trees now`),
      h("div", { class: "row", style: { gap: "8px", flexWrap: "wrap" } }, h("span", { class: "pill" }, stageName(c.stage, c.timber)),
        h("span", { class: "small" }, c.planted ? `Planted ${fmtDate(c.planted)}${c.days >= 0 ? ` · ${ageText(c.days)} old` : ""}` : "Planting day not known")),
      h("div", { class: "meta" }, c.have == null ? "Enter how many trees stand here. Then record any that die or are replaced." : c.lost ? `Lost so far: ${c.lost} · Replaced: ${c.replaced}` : "None lost"),
      h("div", { class: "actions", style: { display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(128px, 1fr))", gap: "8px", marginTop: "8px" } }, c.have == null ? btn("🔢 Enter the number of trees", "count", c, true) :
        [c.have > 0 ? btn("🥀 Died or replaced", "died", c, true) : null, btn("🌱 More planted", "planted", c), btn("🔢 Count again", "count", c)],
        isManager() ? h("button", { class: "btn small", onclick: () => ageModal(p, c) }, "📅 Age and stage") : null)));
  const sum = (list) => list.reduce((a, c) => a + (c.have || 0), 0);
  const parts = [["all", "All", crops, sum(crops)], ...[...Object.keys(STAGES), ""].map((k) => [k || "none", stageName(k, crops.length && crops.every((c) => c.timber)), crops.filter((c) => c.stage === k)]).filter((x) => x[2].length).map((x) => [...x, sum(x[2])])];
  const draw = (list) => h("div", { class: "list" }, list.map(group));
  return h("div", { class: "card", id: "trees", style: { marginTop: "16px" } },
    h("div", { class: "row between" }, h("h2", null, "🌳 Trees"), h("a", { class: "btn small", href: `#/past-trees?plot=${p.id}` }, "🗂️ Past trees")),
    parts.length > 2 ? listTabs("tree ages", parts, draw) : draw(crops),
    crops.length ? h("p", { class: "hint" }, "Planted some in another year? Tap “More planted” and keep them as a new age group, so each age has its own number and stage.") : null,
    logs.length ? h("div", { style: { marginTop: "12px" } }, h("h3", null, "What happened to the trees"), holdHint(), h("div", { class: "list" }, logs.map((l) => row(l)))) : null);
}

// ageModal says when a group was planted, and its stage when the farmer knows better than the age.
function ageModal(p, c) {
  const err = h("p", { class: "error-text" });
  const form = h("form", { class: "form" },
    field("planted_on", "Planted on", { type: "date", value: c.planted, max: today(), required: true, hint: "Only know the year? Choose any day in it." }),
    field("tree_stage", "Stage", { options: stageOptions(c.timber), value: c.chosen, hint: "The age and this kind's first harvest decide it, unless you choose one." }), err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const m = modal({ title: `${c.name}: age and stage`, icon: "📅", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      await busy(form.querySelector("button.primary"), () => api.put(farmPath(`/plots/${p.id}/tree-age`), { ...formData(form), plot_crop_id: c.id }));
      m.close(); toast("✅ Saved"); rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}

// treeModal records a count, more trees planted, or trees that died or were taken out and what replaced them.
function treeModal(p, start, first) {
  const losing = start === "died";
  const crops = treeCrops(p).filter((c) => !losing || c.have > 0);
  const err = h("p", { class: "error-text" }), now = h("p", { class: "hint" }), swap = h("div"), kept = h("div");
  const cropSel = crops.length > 1 ? field("crop", "Which crop", { options: crops.map((c) => [c.id, `${c.icon} ${groupLabel(crops, c)}`]), value: first }) : null;
  const chosen = () => crops.find((c) => c.id === (cropSel ? cropSel.querySelector("select").value : first)) || crops[0];
  const detail = () => {
    const w = swap.querySelector("select")?.value;
    clear(kept);
    if (!w) return;
    kept.append(...[w === "other" ? field("other", "Name of the new plant", { picks: "plant", first: (state.meta?.crops || []).map((c) => c.name).sort(), required: true, hint: "To count the new trees too, add them as another crop of this plot." }) : null,
      field("replanted", "How many were replaced", { picks: "count", type: "number", min: 1, step: 1, hint: "Empty: all of them." })].filter(Boolean));
  };
  const sync = () => {
    const c = chosen();
    now.textContent = c.have == null ? "" : `There now: ${c.have}`;
    if (!losing) return;
    clear(swap).append(field("with", "Replaced with", { options: [["", "Not replaced"], ["new", `🌱 ${c.name}: new saplings, as an age group`], ["same", `${c.icon} ${c.name}: same age group`],
      ...treeCrops(p).filter((x) => x.id !== c.id && x.status !== "harvested").map((x) => [x.id || "main", `${x.icon} ${groupLabel(treeCrops(p), x)}`]), ["other", "Another plant"]] }));
    swap.querySelector("select").onchange = detail;
    detail();
  };
  if (cropSel) cropSel.querySelector("select").onchange = sync;
  sync();
  const form = h("form", { class: "form" }, cropSel, now,
    start === "planted" ? field("fresh", "Keep them as", { options: [["1", "🌱 A new age group, planted that day"], ["", "Part of this group (about the same age)"]], value: "1" }) : null,
    losing ? field("change", "What happened", { options: [["died", "🥀 Died"], ["removed", "🪓 Cut or taken out"]], value: "died" }) : null,
    h("div", { class: "two" }, field("count", start === "count" ? "Trees standing now" : "How many trees", { picks: "count0", type: "number", min: start === "count" ? 0 : 1, step: 1, required: true }),
      field("date", start === "planted" ? "Planted on" : "Day", { type: "date", value: today(), max: today(), required: true })),
    losing ? field("cause", "Cause (optional)", { picks: "tree_cause", placeholder: "e.g. Pest, storm, old age" }) : null, swap, kept,
    field("notes", "Notes", { type: "textarea" }),
    losing ? h("p", { class: "hint" }, "Nothing is deleted: they are kept under Past trees, with the day and the cause.") : null, err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const m = modal({ title: start === "count" ? "Number of trees" : losing ? "Trees died or replaced" : "More trees planted", icon: start === "count" ? "🔢" : losing ? "🥀" : "🌱", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form), c = chosen(), n = Number(d.count), again = d.with ? Number(d.replanted || n) : 0;
    if (losing && n > c.have) { err.textContent = `Only ${c.have} are there.`; return; }
    if (again > n) { err.textContent = "No more can be replaced than were lost."; return; }
    const data = { change: losing ? d.change : start, count: n };
    if (c.id) data.plot_crop_id = c.id;
    if (d.fresh) data.new_group = true;
    if (losing && d.cause.trim()) data.cause = d.cause.trim();
    if (again) { data.replanted = again; data.replanted_with = d.with; if (d.with === "other") data.replanted_name = d.other.trim(); }
    try {
      const res = await busy(form.querySelector("button.primary"), () => postQueued(farmPath(`/plots/${p.id}/logs`), { id: newId(), type: "trees", date: d.date, data, notes: d.notes }));
      m.close(); toast(res?.queued ? "📴 Saved on this device; it will be sent when you're online" : "✅ Trees saved"); rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}

// pastTreesPage lists every tree of the farm that died or was taken out, latest first.
export async function pastTreesPage(el) {
  const plot = query().get("plot") || ""; // opened from a plot, only that plot's
  const all = (await api.get(farmPath("/lost-trees"))).lost.filter((l) => !plot || l.plot_id === plot);
  const of = plot && all.length ? all[0].plot_code : "";
  el.append(h("div", { class: "page-head" }, h("div", null, plot ? h("a", { href: `#/plot/${plot}`, class: "small" }, "← Back to the plot") : h("a", { href: "#/crops", class: "small" }, "← Crops & land"), h("h1", null, "🗂️ Past trees" + (of ? ": " + of : "")),
    h("p", { class: "sub" }, "Trees that died or were taken out: which kind, when, where, and what replaced them."))));
  if (!all.length) { el.append(h("div", { class: "card" }, empty("🌳", "No trees lost so far. When one dies or is replaced, record it on its plot's page and it is kept here."))); return; }
  const kinds = [...new Set(all.map((l) => l.data.crop_name))], box = h("div");
  const draw = (kind) => {
    const shown = kind ? all.filter((l) => l.data.crop_name === kind) : all;
    const sum = (f) => shown.reduce((a, l) => a + (f(l.data) || 0), 0).toLocaleString();
    const fact = (k, v) => h("div", { class: "fact" }, h("div", { class: "faint small" }, k), h("b", null, v));
    clear(box).append(kinds.length > 1 ? h("div", { class: "tabs list-tabs", role: "tablist" }, ["", ...kinds].map((k) => h("button", { role: "tab", class: k === kind ? "on" : "", "aria-selected": String(k === kind), onclick: () => draw(k) }, k || "All"))) : "",
      h("div", { class: "card" }, h("div", { class: "facts" }, fact("Died", sum((d) => d.change === "died" && d.count)), fact("Cut or taken out", sum((d) => d.change === "removed" && d.count)), fact("Replaced", sum((d) => d.replanted))),
        holdHint(), h("div", { class: "list", style: { marginTop: "10px" } }, shown.map((l) => row(l, plot ? "" : [...new Set([l.plot_code, l.plot_name])].filter(Boolean).join(" "))))));
  };
  el.append(box);
  draw("");
}
