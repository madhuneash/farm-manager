// Several crops in one plot, whether they suit each other, and any plant found by its name.

import { api } from "../api.js";
import { h, clear, modal, field, formData, busy, toast, today, fmtDate, label, confirmBox, nDays } from "../ui.js";
import { state, farmPath, isManager } from "../state.js";
import { rerender } from "../app.js";
import { holdable } from "./correct.js";
import { treesField, isTree, stageName, stageOptions, ageText } from "./trees.js";

const guide = () => state.meta.crops || [];
// usual leaves out of the quick buttons what won't grow outdoors in a cool country. Typing still finds every crop.
const usual = () => { const c = state.meta.cool; return c?.countries.includes(state.farm.country) ? guide().filter((g) => c.crops.includes(g.id)) : guide(); };
const inUse = (c) => c.status === "growing" || c.status === "planned";
export const extraCrops = (p) => (p.crops || []).filter(inUse);
export const cropNames = (p) => [...new Set([p.crop_name, ...extraCrops(p).map((c) => c.crop_name)])].filter(Boolean).join(" + ");

// harvestWait says how long the first harvest takes, in words.
export function harvestWait(i) {
  if (i.rotation_years?.length === 2) return `ready to cut in ${i.rotation_years[0]}–${i.rotation_years[1]} years`;
  if (i.first_harvest_days >= 730) return `first harvest in about ${Math.round(i.first_harvest_days / 365)} years`;
  return i.first_harvest_days > 0 ? `first harvest in ${nDays(i.first_harvest_days)}` : "growth period not known yet";
}

// cropPicker finds a crop by any name: the app's own list as one types, the web when asked, and the AI helper for how it
// is grown. chosen is {crop_id, crop_name, icon, crop_info} or null; change is called with each new choice.
export function cropPicker(chosen, change) {
  const box = h("div", { class: "crop-picker" });
  let round = 0;
  const set = (c) => { chosen = c; change(c); draw(); };
  const pick = (i) => {
    const own = guide().find((g) => g.id === i.id);
    set(own ? { crop_id: own.id, crop_name: own.name, icon: own.icon, crop_info: null } : { crop_id: "custom", crop_name: i.name, icon: i.icon || "🌱", crop_info: i });
  };
  async function details(name, scientific, say) {
    say("⏳ Looking up how it grows. This can take a minute or two…");
    try { const r = await api.post(farmPath("/crops/details"), { name, scientific }); if (box.isConnected) pick(r.crop); } catch (ex) { say("⚠️ " + ex.message); }
  }
  function draw() {
    clear(box);
    const status = h("p", { class: "small", role: "status" });
    const say = (s) => { status.textContent = s; };
    if (chosen) {
      box.append(h("div", { class: "row" }, h("b", null, `${chosen.icon || "🌱"} ${chosen.crop_name}`), h("button", { type: "button", class: "btn small", onclick: () => set(null) }, "✕ Another crop")));
      const i = chosen.crop_info;
      if (i) box.append(facts(i, (more) => { chosen = { ...chosen, crop_info: { ...chosen.crop_info, ...more } }; change(chosen); }));
      if (i && i.origin !== "guide" && i.origin !== "ai") box.append(h("button", { type: "button", class: "btn small", onclick: () => details(chosen.crop_name, i.scientific || "", say) }, "✨ Look up how it grows"));
      box.append(status);
      return;
    }
    const list = h("div", { class: "list" }), more = h("div", { class: "actions" });
    const input = h("input", { type: "search", placeholder: "Type any crop, tree or plant", "aria-label": "Crop name", maxlength: 60 });
    let timer;
    const search = async (web) => {
      const mine = ++round, q = input.value.trim();
      clear(more);
      if (q.length < 2) { common(); return; }
      if (web) say("⏳ Searching the web…");
      let r;
      try { r = await api.get(farmPath(`/crops/find?${web ? "web=1&" : ""}q=${encodeURIComponent(q)}`)); } catch (ex) { if (mine === round) say("⚠️ " + ex.message); r = { crops: [] }; }
      if (mine !== round) return;
      clear(list).append(...r.crops.map((i) => h("button", { type: "button", class: "item", onclick: () => pick(i) }, h("span", { class: "ico" }, i.icon || "🌱"),
        h("div", { class: "main-text" }, h("div", { class: "title" }, i.name), h("div", { class: "meta" }, [i.scientific, i.family].filter(Boolean).join(" · ")), h("div", { class: "small" }, harvestWait(i))))));
      if (web || status.textContent.startsWith("⏳")) say(r.problem ? "⚠️ " + r.problem : "");
      if (!r.crops.length && !status.textContent) say(web ? "No plant found under that name. Try another spelling, or use the name and fill in the days yourself." : "Not in the app's own list. Search the web for it.");
      if (!web) more.append(h("button", { type: "button", class: "btn small", onclick: () => search(true) }, "🌐 Search the web"));
      if (r.can_ask) more.append(h("button", { type: "button", class: "btn small", onclick: () => details(q, "", say) }, "✨ Ask the AI helper"));
      more.append(h("button", { type: "button", class: "btn small", onclick: () => set({ crop_id: "custom", crop_name: q, icon: "🌱", crop_info: { name: q, origin: "farmer" } }) }, "✍️ Use this name"));
    };
    const common = () => { say(""); clear(list).append(h("div", { class: "chips" }, usual().slice(0, 18).map((g) => h("button", { type: "button", class: "chip", onclick: () => pick(g) }, `${g.icon} ${g.name}`)))); };
    input.addEventListener("input", () => { clearTimeout(timer); say(""); timer = setTimeout(search, 300); });
    input.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); clearTimeout(timer); search(); } });
    common();
    box.append(input, list, more, status);
  }
  draw();
  return box;
}

const ORIGIN = { ai: "From the AI helper. Check it with your agriculture office before you plant.", web: "The name and family come from Wikipedia and GBIF. Growing details still need looking up.",
  guide: "From the app's own list. Dates differ by variety and place." };

function facts(i, change) {
  const days = field("i_days", "Days from planting to first harvest", { picks: "harvest_days", type: "number", min: 0, max: 20000, value: i.first_harvest_days || "", hint: "Sets the growth plan and the harvest date." });
  days.addEventListener("input", () => change({ first_harvest_days: Math.max(0, Math.round(Number(days.querySelector("input").value) || 0)) }));
  const choice = (key, name, opts) => { const f = field("i_" + key, name, { options: [["", "Not known"], ...opts], value: i[key] || "" }); f.addEventListener("change", () => change({ [key]: f.querySelector("select").value })); return f; };
  return h("div", { class: "form", style: { marginTop: "8px" } },
    i.scientific ? h("p", { class: "muted small" }, [i.scientific, i.family].filter(Boolean).join(" · ")) : null,
    i.about ? h("p", { class: "small" }, i.about.length > 400 ? i.about.slice(0, 400) + "…" : i.about) : null,
    h("p", { class: "small" }, [`🧺 ${harvestWait(i)}`, i.harvest_every_days ? `then every ${nDays(i.harvest_every_days)}` : "", i.spacing ? `spacing ${i.spacing}` : "", i.temp_c?.length === 2 ? `${i.temp_c[0]}–${i.temp_c[1]} °C` : "", i.soil].filter(Boolean).join(" · ")),
    days, h("div", { class: "two" }, choice("kind", "Kind of crop", [["annual", "One season"], ["perennial", "Bears for years"], ["timber", "Timber"]]),
      choice("water", "Water it needs", [["low", "Little"], ["medium", "Medium"], ["high", "Much"], ["flooded", "Standing water"]])),
    (i.tips || []).slice(0, 3).map((t) => h("p", { class: "small" }, "💡 ", t)),
    h("p", { class: "hint" }, ORIGIN[i.origin] || "Fill in what you know. The more it knows, the better it can compare crops."));
}

const LEVEL = { good: ["✅ Grow well together", "pos"], ok: ["👍 Fine together", "pos"], caution: ["⚠️ Take care together", "warn-text"], avoid: ["⛔ Better kept apart", "neg"] };

export function mixView(x) {
  const [word, tone] = LEVEL[x.level] || ["❔ Not enough known", "faint"];
  return h("div", { style: { padding: "8px 0" } }, h("b", null, `${x.a} + ${x.b}`), h("div", { class: tone, style: { fontWeight: 700 } }, word),
    (x.reasons || []).map((r) => h("div", { class: "small" }, `${r.kind === "good" ? "＋" : r.kind === "avoid" || r.kind === "caution" ? "−" : "•"} ${r.text}`)),
    x.sources?.length ? h("div", { class: "faint small" }, "Source: ", x.sources.map((u, i) => [i ? ", " : "", h("a", { href: u, target: "_blank", rel: "noopener noreferrer" }, "Tamil Nadu Agricultural University")])) : null);
}

// cropsCard lists the crops of a plot, with buttons to add one and the advice on how they get on.
export function cropsCard(p, data, editMain) {
  const row = (c, plan, open) => {
    const el = h("div", { class: "item" }, h("span", { class: "ico" }, c.icon || "🌱"), h("div", { class: "main-text" },
      h("div", { class: "title" }, [c.crop_name, c.variety].filter(Boolean).join(" · ")),
      h("div", { class: "meta" }, [c.tree_crop && c.status === "growing" && c.age_stage ? stageName(c.age_stage, c.timber) : label(c.status), c.planted_on ? `planted ${fmtDate(c.planted_on)}` : "", c.tree_crop ? ageText(c.age_days) : "", c.tree_crop && c.trees != null ? `${c.trees.toLocaleString()} trees` : "", c.status !== "harvested" && c.share_m2 > 0 ? `${Math.round(c.share_m2).toLocaleString()} m²` : ""].filter(Boolean).join(" · ")),
      c.status === "growing" && plan ? h("div", { class: "small" }, [plan.stage?.name, plan.harvest ? `🧺 ${plan.harvest.label} ${plan.harvest.days_left > 0 ? "from " + fmtDate(plan.harvest.from) : "now"}` : ""].filter(Boolean).join(" · ")) : null));
    return isManager() ? holdable(el, open) : el;
  };
  const more = data.crops || [];
  return h("div", { class: "card", id: "crops", style: { marginTop: "16px" } }, h("h2", null, "🌱 Crops in this field"),
    p.crop_id || more.length ? h("div", { class: "list" }, p.crop_id ? row(p, data.plan, editMain) : null, more.map((m) => row(m.crop, m.plan, () => plotCropModal(p, m.crop)))) : h("p", { class: "muted" }, "Nothing growing here now."),
    isManager() ? h("div", { class: "actions" }, h("button", { class: "btn primary small", onclick: () => p.crop_id ? plotCropModal(p) : editMain() }, p.crop_id ? "＋ Add another crop" : "🌱 Plant a crop"),
      p.crop_id || more.length ? h("span", { class: "hint" }, "Hold or right-click a crop to change or remove it.") : null) : null,
    data.mix?.length ? h("div", { style: { marginTop: "12px" } }, h("h3", null, "Do they suit each other?"), data.mix.map(mixView),
      h("p", { class: "hint" }, "A general guide. Ask your agriculture office about your own soil and varieties.")) : null);
}

// plotCropModal plants another crop in a plot (c empty) or changes one.
function plotCropModal(p, c = null) {
  let crop = c ? { crop_id: c.crop_id, crop_name: c.crop_name, icon: c.icon, crop_info: c.crop_info || null } : null;
  const err = h("p", { class: "error-text" }), advice = h("div"), trees = treesField(c);
  const stage = field("tree_stage", "Stage of the trees", { options: stageOptions(!!c?.timber), value: c?.tree_stage || "" });
  const sync = (k) => { trees.sync(k); stage.style.display = isTree(k) ? "" : "none"; };
  sync(crop);
  let round = 0;
  const compare = async (k) => {
    const mine = ++round;
    if (!k || c) { clear(advice); return; }
    const r = await api.post(farmPath(`/plots/${p.id}/crops/check`), { crop_id: k.crop_id, crop_name: k.crop_name, crop_info: k.crop_info }).catch(() => ({ mix: [] }));
    if (mine === round) clear(advice).append(...(r.mix || []).map(mixView));
  };
  const form = h("form", { class: "form" },
    cropPicker(crop, (k) => { crop = k; sync(k); compare(k); }), advice, trees.el,
    h("div", { class: "two" }, field("status", "Status", { options: [["growing", "🌱 Growing"], ["planned", "📝 Planned"], ...(c ? [["harvested", "🧺 Harvested"]] : [])], value: c?.status || "growing" }),
      field("planted_on", "Sown or planted on", { type: "date", value: c ? c.planted_on || "" : today() })), stage,
    h("div", { class: "two" }, field("variety", "Variety (optional)", { picks: "variety", value: c?.variety }),
      field("area_m2", "Ground it takes (m², optional)", { picks: "area", type: "number", min: 0, step: "any", value: c?.area_m2 || "", hint: "Empty: the field is shared evenly." })),
    err,
    h("div", { class: "modal-foot" }, c ? h("button", { type: "button", class: "btn danger", onclick: async () => {
      if (!(await confirmBox(`Remove ${c.crop_name} from this field?`, "For a crop added by mistake. If it was harvested, mark it as harvested instead, so its record stays.", "Yes, remove"))) return;
      try { await api.del(farmPath(`/plot-crops/${c.id}`)); m.close(); toast("Crop removed"); rerender(); } catch (ex) { err.textContent = ex.message; }
    } }, "🗑️ Remove") : null, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const m = modal({ title: c ? "Change this crop" : `Add another crop to ${p.code}`, icon: "🌱", body: form, wide: true });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    if (!crop) { err.textContent = "Choose a crop first."; return; }
    if (d.status !== "planned" && !d.planted_on) { err.textContent = "Add the day it was planted."; return; }
    const body = { crop_id: crop.crop_id, crop_name: crop.crop_name, crop_info: crop.crop_id === "custom" ? crop.crop_info : null, status: d.status, planted_on: d.planted_on || null,
      variety: d.variety.trim(), area_m2: Number(d.area_m2) || 0, notes: c?.notes || "", trees: trees.value(), tree_stage: isTree(crop) ? d.tree_stage : "" };
    try {
      await busy(form.querySelector("button.primary"), () => c ? api.put(farmPath(`/plot-crops/${c.id}`), body) : api.post(farmPath(`/plots/${p.id}/crops`), body));
      m.close(); toast(`🌱 ${crop.crop_name} saved`); rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}
