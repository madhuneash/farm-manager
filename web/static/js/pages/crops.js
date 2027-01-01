// Crops & land: the farm's land split into plots, each with a care plan (stage, watering, fertilizer,
// farm-made inputs from the herd), work logs, and optional research from the local agent.

import { api, newId, postQueued } from "../api.js";
import { h, clear, modal, field, formData, busy, toast, today, fmtDate, relDays, empty, label, money, toMinor, sections, listTabs, filled, useful } from "../ui.js";
import { state, farmPath, isManager, conv, species } from "../state.js";
import { notesCard } from "./notes.js";
import { plotRotation } from "./improve.js";
import { writtenCard } from "./written.js";
import { helpCard, sellCard } from "./help.js";
import { correctable, holdHint, openable, moneyView } from "./correct.js";
import { cropsCard, cropPicker, cropNames, extraCrops } from "./plotcrops.js";
import { treesCard, treesField, treesIn, treeLine, treeSwap, cropLabel } from "./trees.js";
import { rerender, go } from "../app.js";

// A plot by the farmer's own name, then its crops and its number.
const ownName = (p) => p.name === p.code ? "" : p.name || "";
const plotName = (p) => [ownName(p), cropNames(p), p.code].filter(Boolean).join(" · ");
const plotLabel = (p) => [ownName(p) || p.crop_name, p.code].filter(Boolean).join(" · ");

const UNIT_LABEL = { m2: "m²", sqft: "sq ft", cent: "cents", guntha: "guntha", acre: "acres", hectare: "ha" };
const SOILS = [["", "Not sure"], ["sandy", "Sandy / light"], ["loam", "Loam / medium"], ["clay", "Clay / heavy"]];
const IRRIGATION = [["drip", "💧 Drip"], ["sprinkler", "🌦️ Sprinkler"], ["flood", "🌊 Flood / furrow"], ["manual", "🪣 Hose / can"], ["rainfed", "🌧️ Rain only"]];
const METHODS = [["organic", "🍃 Organic"], ["inorganic", "🧪 Inorganic (chemical)"], ["mixed", "⚖️ Mixed"]];
const LOG_ICON = { watering: "💧", fertilizer: "🧪", spray: "🫧", weeding: "🌿", pruning: "✂️", ploughing: "🚜", labour: "👷", sowing: "🌱", harvest: "🧺", observation: "👀", note: "📝", trees: "🌳" };

const unitM2 = (u) => state.meta.area_units[u] || 1;
function fmtArea(m2, unit) {
  const v = m2 / unitM2(unit);
  const d = v >= 100 ? 0 : v >= 10 ? 1 : 2;
  const n = Number(v.toFixed(d));
  const name = n === 1 && unit === "acre" ? "acre" : n === 1 && unit === "cent" ? "cent" : UNIT_LABEL[unit] || unit;
  return `${n.toLocaleString()} ${name}`;
}
const crops = () => state.meta.crops || [];
const cropById = (id) => crops().find((c) => c.id === id);

// ---------- List page ----------

export async function cropsPage(el) {
  const [land, plots] = await Promise.all([api.get(farmPath("/land")), api.get(farmPath("/plots"))]);
  const unit = land.area_unit;
  const free = Math.max(0, land.total_area_m2 - land.used_area_m2);
  const growing = plots.filter((p) => p.status === "growing");

  el.append(h("div", { class: "page-head" },
    h("div", null, h("h1", null, "🌱 Crops & land"), h("p", { class: "sub" }, "Your land in plots. Tap a plot for its watering, fertilizer and work log.")),
    isManager() ? h("div", { class: "row" },
      h("button", { class: "btn", onclick: () => landModal(land) }, "🗺️ Land settings"),
      h("button", { class: "btn primary", onclick: () => plotModal(null, land) }, "＋ Add plot")) : null));

  if (!land.total_area_m2 && !plots.length) {
    el.append(h("div", { class: "card" }, empty("🗺️", "Start by entering how much land you plan to farm and where it is, so advice can follow your local weather.",
      isManager() ? h("button", { class: "btn primary", onclick: () => landModal(land) }, "Set up my land") : null)));
    return;
  }

  const stats = h("div", { class: "stats stagger" },
    stat("🗺️", land.total_area_m2 ? fmtArea(land.total_area_m2, unit) : "Not set", "Total land", land.latitude != null ? "📍 Location set" : "📍 No location yet"),
    stat("🌾", fmtArea(land.used_area_m2, unit), "In plots", `${plots.length} plot${plots.length === 1 ? "" : "s"}`),
    stat("🟩", land.total_area_m2 ? fmtArea(free, unit) : "—", "Free land", land.total_area_m2 ? `${Math.round(free / land.total_area_m2 * 100)}% unused` : ""),
    stat("🌱", String(growing.length), "Growing now", [...new Set(growing.map(cropNames))].slice(0, 3).join(", ")));
  el.append(stats);
  if (land.full) el.append(h("div", { class: "card", style: { marginTop: "14px", padding: "12px 16px" } }, "✅ The total land area is exhausted: every part is in a plot."));

  if (land.latitude == null) {
    el.append(h("div", { class: "banner", style: { marginTop: "14px" } }, "📍 Add your land's location in Land settings to get watering advice from your local weather forecast.",
      isManager() ? h("button", { class: "btn small", style: { marginLeft: "8px" }, onclick: () => landModal(land) }, "Add location") : null));
  }

  el.append(h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, "📋 Plots"),
    plots.length ? plotTabs(plots, (list) => h("div", { class: "list" }, list.map((p) => plotItem(p, unit)))) : empty("🌱", "No plots yet.")));
  el.append(h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, "🗺️ Land map"),
    h("p", { class: "muted small" }, "Each block is sized by its area. Tap a plot to open its care plan."),
    landMap(plots, land)));
}

// plotTabs splits the plots by what grows there, and first shows which have work today.
function plotTabs(plots, draw) {
  const parts = filled([["all", "All", plots], ["care", "Work today", plots.filter((p) => p.water_status === "water_today" || p.due_doses > 0)],
    ...[["growing", "Growing"], ["planned", "Planned"], ["harvested", "Harvested"], ["fallow", "Empty"]].map(([s, n]) => [s, n, plots.filter((p) => p.status === s)])]);
  return useful(parts) ? listTabs("plots", parts, draw) : draw(plots);
}

function stat(ico, value, lbl, meta) {
  return h("div", { class: "stat" }, h("span", { class: "big-ico" }, ico), h("div", { class: "num", style: { fontSize: "1.35rem" } }, value), h("div", { class: "lbl" }, lbl), h("div", { class: "meta" }, meta || ""));
}

function landMap(plots, land) {
  const total = Math.max(land.total_area_m2, land.used_area_m2) || 1;
  const map = h("div", { class: "land-map" });
  plots.forEach((p, i) => {
    const pct = p.area_m2 / total * 100;
    map.append(h("a", { class: `plot-tile ${p.status} cat-${p.category}`, href: `#/plot/${p.id}`, style: { flexGrow: String(p.area_m2), flexBasis: `${Math.max(pct, 12)}%`, animationDelay: `${i * 70}ms` },
      title: `${plotName(p)} · ${fmtArea(p.area_m2, land.area_unit)}` },
      h("div", { class: "sprouts" }, Array.from({ length: Math.min(8, Math.max(2, Math.round(pct / 6))) }, (_, k) =>
        h("span", { class: "sprout", style: { animationDelay: `${(k * 0.37) % 2}s` } }, p.status === "growing" ? p.icon : p.status === "harvested" ? "🟫" : p.status === "planned" ? "·" : ""))),
      h("div", { class: "tile-label" }, h("b", null, p.code), " ", cropNames(p), h("div", { class: "faint" }, fmtArea(p.area_m2, land.area_unit)))));
  });
  const free = land.total_area_m2 - land.used_area_m2;
  if (free > land.total_area_m2 * 0.005) {
    map.append(h("div", { class: "plot-tile free", style: { flexGrow: String(free), flexBasis: `${Math.max(free / total * 100, 12)}%` } },
      h("div", { class: "tile-label" }, h("b", null, "Free"), h("div", { class: "faint" }, fmtArea(free, land.area_unit)))));
  }
  return map;
}

function plotItem(p, unit) {
  const bits = [fmtArea(p.area_m2, unit)], trees = treesIn(p);
  if (trees != null) bits.push(`🌳 ${trees.toLocaleString()} trees`);
  if (p.status === "growing") bits.push(`day ${p.day_of_crop}`, p.stage?.name);
  if (p.harvest && p.status === "growing") bits.push(`🧺 ${p.harvest.label.toLowerCase()} ${relDays(p.harvest.from)}`);
  if (p.water_status === "water_today") bits.push(`💧 water today${p.water_window ? ", " + p.water_window : ""}`);
  else if (p.water_status === "rain_skip") bits.push("🌧️ skip watering: rain expected");
  else if (p.water_status === "watered") bits.push("✅ watered today");
  else if (p.next_water) bits.push(`💧 water ${relDays(p.next_water)}`);
  return h("a", { class: "item", href: `#/plot/${p.id}` }, h("span", { class: "ico" }, p.icon),
    h("div", { class: "main-text" },
      h("div", { class: "title" }, `${plotName(p)}`, p.variety ? h("span", { class: "faint" }, ` (${p.variety})`) : null),
      h("div", { class: "meta" }, bits.filter(Boolean).join(" · ")),
      p.status === "growing" && p.stage?.index >= 0 ? h("div", { class: "progress", style: { marginTop: "6px", height: "6px" } }, h("span", { style: { width: `${Math.min(100, overallPct(p))}%` } })) : null),
    p.due_doses ? h("span", { class: "pill pregnant" }, `🧪 ${p.due_doses} due`) : null,
    h("span", { class: `pill ${p.status === "growing" ? "active" : p.status === "harvested" ? "closed" : ""}` }, label(p.status)));
}

function overallPct(p) {
  const c = cropById(p.crop_id);
  if (!c) return 0;
  const total = c.stage_days.reduce((a, b) => a + b, 0);
  return p.day_of_crop / total * 100;
}

// ---------- Land settings ----------

export function landModal(land) {
  const unit = land.area_unit || "acre";
  const err = h("p", { class: "error-text" });
  const status = h("div", { class: "hint" });
  const lat = h("input", { name: "latitude", type: "number", step: "0.0001", min: -90, max: 90, value: land.latitude ?? "", placeholder: "e.g. 11.0168" });
  const lon = h("input", { name: "longitude", type: "number", step: "0.0001", min: -180, max: 180, value: land.longitude ?? "", placeholder: "e.g. 76.9558" });
  const form = h("form", { class: "form" },
    h("div", { class: "two" },
      field("area", "Total land you plan to farm", { picks: "area", type: "number", step: "any", min: 0, value: land.total_area_m2 ? +(land.total_area_m2 / unitM2(unit)).toFixed(4) : "", required: true }),
      field("area_unit", "Unit", { options: Object.keys(UNIT_LABEL).map((u) => [u, UNIT_LABEL[u]]), value: unit, hint: "Areas are shown in this unit everywhere" })),
    h("div", { class: "two" }, h("label", null, "Latitude", lat), h("label", null, "Longitude", lon)),
    h("div", { class: "row" }, h("button", { type: "button", class: "btn small", onclick: () => {
      if (!navigator.geolocation) { status.textContent = "This browser can't share its location: type the numbers, or copy them from a map app."; return; }
      status.textContent = "Finding you…";
      navigator.geolocation.getCurrentPosition((pos) => {
        lat.value = pos.coords.latitude.toFixed(4); lon.value = pos.coords.longitude.toFixed(4);
        status.textContent = "✅ Location filled in. Stand on the land when you do this for the best result.";
      }, () => { status.textContent = "Couldn't get your location. Type the numbers, or copy them from a map app (long-press on the field)."; }, { timeout: 15000 });
    } }, "📍 Use my current location"), status),
    h("p", { class: "hint" }, "The location is used only to look up local weather (Open-Meteo). It is rounded to about 1 km before leaving the server."),
    h("div", { class: "two" }, field("soil", "Main soil type", { options: SOILS, value: land.soil }),
      field("water_source", "Water source", { picks: "water_source", value: land.water_source, placeholder: "Borewell, canal, pond, rain…" })),
    field("district", "District (or county)", { value: land.district || "", placeholder: "e.g. Coimbatore" }),
    h("p", { class: "hint" }, "Used to look for animal disease outbreaks near you. The state comes from the farm settings."),
    err,
    h("div", { class: "modal-foot" }, h("button", { class: "btn primary" }, "Save land")));
  const m = modal({ title: "Land settings", icon: "🗺️", body: form });
  form.onsubmit = (e) => {
    e.preventDefault();
    const d = formData(form);
    const btn = form.querySelector(".btn.primary");
    busy(btn, async () => {
      try {
        const body = { total_area_m2: Number(d.area) * unitM2(d.area_unit), area_unit: d.area_unit, soil: d.soil, water_source: d.water_source, district: d.district,
          latitude: d.latitude === "" ? null : Number(d.latitude), longitude: d.longitude === "" ? null : Number(d.longitude) };
        await api.put(farmPath("/land"), body);
        m.close(); toast("✅ Land saved"); rerender();
      } catch (ex) { err.textContent = ex.message; }
    });
  };
}

// ---------- Add / edit plot ----------

/** In place of the new-plot form once plots cover all the land. */
function landFullModal(land) {
  const m = modal({ title: "Total land area is exhausted", icon: "🗺️", body: h("div", null,
    h("p", null, `All ${fmtArea(land.total_area_m2, land.area_unit)} of your land are in plots, so there is no room for another one.`),
    h("p", { class: "muted" }, "If you have more land, change the total in Land settings. Or make one of the plots smaller. You can still add more crops inside a plot: open it and use Add another crop."),
    h("div", { class: "modal-foot" }, h("button", { class: "btn", onclick: () => m.close() }, "Close"),
      h("button", { class: "btn primary", onclick: () => { m.close(); landModal(land); } }, "Change my land"))) });
}

export function plotModal(plot, land, opts = {}) {
  const editing = !!plot;
  if (!editing && land.full) return landFullModal(land);
  const unit = land.area_unit || "acre";
  const p = plot || { crop_id: "", status: "planned", method: "organic", irrigation: "manual", soil: "" };
  const err = h("p", { class: "error-text" });
  const freeM2 = land.total_area_m2 ? land.total_area_m2 - land.used_area_m2 + (editing ? p.area_m2 : 0) : 0;
  let crop = p.crop_id && !opts.newSeason ? { crop_id: p.crop_id, crop_name: p.crop_name, icon: p.icon, crop_info: p.crop_info || null } : null;
  const cropInfo = h("div", { class: "hint" }), trees = treesField(plot);
  const syncCrop = () => {
    trees.sync(crop);
    const c = cropById(crop?.crop_id);
    cropInfo.textContent = c ? `${c.icon} About ${c.stage_days.reduce((a, b) => a + b, 0)} days to harvest${c.perennial ? " (keeps producing)" : ""}. Grows best at ${c.temp_c[0]}–${c.temp_c[1]} °C.${c.legume ? " A legume: it feeds its own nitrogen." : ""}` : crop ? "" : "Leave it empty if nothing grows here yet.";
  };
  const dripKit = h("div", { class: "two" },
    field("emitters", "Drippers on this plot", { picks: "drippers", type: "number", min: 0, step: 1, value: p.emitters || "", hint: "Count or estimate: rows × drippers per row. Gives the run time." }),
    field("emitter_lph", "Flow of one dripper (L/h)", { picks: "dripper_lph", type: "number", min: 0, step: "any", value: p.emitter_lph || "", hint: "Printed on the dripper or the pipe; 2, 4 or 8 are common. Empty: 4." }));
  const sprKit = field("sprinkler_mmh", "Sprinkler rate (mm per hour)", { picks: "sprinkler", type: "number", min: 0, step: "any", value: p.sprinkler_mmh || "",
    hint: "Put a few straight-sided cups out, run for 30 minutes and double the depth in mm. Empty: 10 mm/h." });
  const kit = h("div", null, dripKit, sprKit);
  const status = field("status", "Status", { options: [["planned", "📝 Planned"], ["growing", "🌱 Growing"], ["harvested", "🧺 Harvested"], ["fallow", "🟫 Resting / fallow"]], value: opts.newSeason ? "growing" : p.status });
  const form = h("form", { class: "form" },
    h("div", { class: "two" }, field("name", "Plot name", { picks: "plot_name", value: p.name && p.name !== p.code ? p.name : "", placeholder: editing ? p.code : "e.g. North field, Kitchen garden" }),
      field("variety", "Variety (optional)", { picks: "variety", value: opts.newSeason ? "" : p.variety, placeholder: "e.g. PKM-1, Arka Rakshak" })),
    h("div", { class: "two" },
      field("area", `Area (${UNIT_LABEL[unit]})`, { picks: "area", type: "number", step: "any", min: 0, required: true, value: editing ? +(p.area_m2 / unitM2(unit)).toFixed(4) : "",
        hint: land.total_area_m2 ? (editing ? `This plot can be up to ${fmtArea(Math.max(0, freeM2), unit)}` : `${fmtArea(Math.max(0, freeM2), unit)} of your land is free`) : "Set your total land in Land settings to keep plots within it" }),
      h("div", null, h("div", { class: "label" }, "Crop"), cropPicker(crop, (c) => { crop = c; syncCrop(); }), cropInfo)),
    trees.el,
    h("div", { class: "two" }, status, field("planted_on", "Sown / planted on", { type: "date", value: opts.newSeason ? today() : p.planted_on || "", hint: "Leave empty if not sown yet" })),
    h("div", { class: "three" }, field("method", "Fertilizer approach", { options: METHODS, value: p.method }),
      field("irrigation", "Watering", { options: IRRIGATION, value: p.irrigation }),
      field("soil", "Soil (if different)", { options: [["", `Same as farm${land.soil ? " (" + land.soil + ")" : ""}`], ...SOILS.slice(1)], value: p.soil })),
    kit,
    !editing && freeM2 > 0 ? h("button", { type: "button", class: "btn small", onclick: () => { form.querySelector("[name=area]").value = Math.floor(freeM2 / unitM2(unit) * 1e4) / 1e4; } }, `Use all ${fmtArea(freeM2, unit)} left`) : null,
    field("notes", "Notes", { type: "textarea", value: opts.newSeason ? "" : p.notes }),
    err,
    h("div", { class: "modal-foot" }, h("button", { class: "btn primary" }, opts.newSeason ? "Start new season" : editing ? "Save plot" : "Add plot")));
  syncCrop();
  const irrSel = form.querySelector("[name=irrigation]");
  const syncKit = () => { dripKit.style.display = irrSel.value === "drip" ? "" : "none"; sprKit.style.display = irrSel.value === "sprinkler" ? "" : "none"; };
  irrSel.addEventListener("change", syncKit); syncKit();
  const m = modal({ title: opts.newSeason ? `New season on ${p.name || p.code}` : editing ? `Edit ${p.name || p.code}` : "Add a plot", icon: "🌱", body: form, wide: true });
  form.onsubmit = (e) => {
    e.preventDefault();
    const d = formData(form);
    busy(form.querySelector(".btn.primary"), async () => {
      try {
        const body = { name: d.name, variety: d.variety, area_m2: Number(d.area) * unitM2(unit), crop_id: crop?.crop_id || "", crop_name: crop?.crop_id === "custom" ? crop.crop_name : "", crop_info: crop?.crop_id === "custom" ? crop.crop_info : null,
          status: d.status, planted_on: d.planted_on || null, method: d.method, irrigation: d.irrigation, soil: d.soil, notes: d.notes,
          emitters: Math.round(Number(d.emitters) || 0), emitter_lph: Number(d.emitter_lph) || 0, sprinkler_mmh: Number(d.sprinkler_mmh) || 0, trees: trees.value() };
        const saved = editing ? await api.put(farmPath(`/plots/${p.id}`), body) : await api.post(farmPath("/plots"), body);
        m.close();
        toast(editing ? "✅ Plot saved" : `✅ ${saved.code} added`);
        if (editing) rerender(); else go(`plot/${saved.id}`);
      } catch (ex) { err.textContent = ex.message; }
    });
  };
}

// ---------- Plot profile ----------

export async function plotProfile(el, id, method = "") {
  const [data, land] = await Promise.all([api.get(farmPath(`/plots/${id}${method ? "?method=" + method : ""}`)), api.get(farmPath("/land"))]);
  const { plot: p, plan, logs, advice } = data;
  unitsOf = { plot: p.id, by: data.harvest_units || {} };
  const unit = land.area_unit;

  el.append(h("div", { class: "page-head" },
    h("div", null,
      h("a", { href: "#/crops", class: "small" }, "← Crops & land"),
      h("h1", null, h("span", { class: "bob", style: { display: "inline-block" } }, p.icon), ` ${plotName(p)}`),
      h("p", { class: "sub" }, [p.variety, fmtArea(p.area_m2, unit), label(p.method), IRRIGATION.find((x) => x[0] === p.irrigation)?.[1]].filter(Boolean).join(" · "),
        " ", h("span", { class: `pill ${p.status === "growing" ? "active" : ""}` }, label(p.status)))),
    h("div", { class: "row" },
      h("button", { class: "btn", onclick: () => logModal(p, "watering") }, "💧 Watered"),
      h("button", { class: "btn", onclick: () => logModal(p, "harvest") }, "🧺 Harvest"),
      isManager() ? h("button", { class: "btn", onclick: () => plotModal(p, land) }, "✏️ Edit") : null,
      isManager() && (p.status === "harvested" || p.status === "fallow" || p.status === "planned" || plan.stage.index === 4) ?
        h("button", { class: "btn primary", onclick: () => plotModal(p, land, { newSeason: true }) }, "🌱 New season") : null)));

  const subject = { type: "plot", id: p.id, label: plotLabel(p) };
  const next = await plotRotation(p.id).catch(() => null);
  el.append(sections([
    ["overview", "Overview", plan.planted ? stageCard(plan) : p.crop_id ? h("div", { class: "banner" }, `📝 Not sown yet. Set the sowing date (Edit) when you plant ${p.crop_name.toLowerCase()} and the plan will start counting days.`) : null,
      h("div", { class: "grid cols-2" }, weatherCard(plan, land), plan.planted ? null : waterCard(plan, p), plan.care?.length ? careCard(plan) : null), isManager() ? sellCard("plot", p.id) : null],
    ["care", "Care", plan.planted ? irrigationCard(plan, p, land) : null, fertilizerCard(plan, p, el, method || p.method), farmMadeCard(plan), agentCard(p, advice, data.agent_enabled), helpCard("plot", p.id, plotLabel(p))],
    ["crops", "Crops", cropsCard(p, data, () => plotModal(p, land)), treesCard(p, data.trees), next],
    ["work", "Work log", historyCard(p, logs, data.money_entries || [])],
    ["money", "Money", data.money ? moneyCard(data.money, data.money_entries || []) : null],
    ["notes", "Notes", notesCard(subject), writtenCard(subject)],
  ]));
}

function stageCard(plan) {
  const total = plan.stages.reduce((a, s) => a + s.days, 0) || 1;
  const day = Math.min(plan.day_of_crop, total);
  const cycleDay = plan.cycle > 0 ? null : day;
  return h("div", { class: "card" },
    h("div", { class: "row between" },
      h("h2", null, "🌿 ", plan.stage.name, plan.stage.index < 4 && plan.stage.days_left > 0 ? h("span", { class: "faint small" }, ` · next stage in ${plan.stage.days_left} days`) : null),
      h("div", { class: "row" }, h("span", { class: "pill" }, `day ${plan.day_of_crop}`),
        plan.harvest ? h("span", { class: "pill active" }, `🧺 ${plan.harvest.label} ${plan.harvest.days_left > 0 ? "in " + plan.harvest.days_left + " days" : "now"}`) : null)),
    h("div", { class: "stage-track" },
      plan.stages.map((s, i) => h("div", { class: `seg${i === plan.stage.index ? " on" : ""}${i < plan.stage.index ? " done" : ""}`, style: { flexGrow: String(s.days) } },
        h("span", null, s.name), h("small", null, `${s.days} d`))),
      cycleDay != null ? h("div", { class: "marker", style: { left: `${day / total * 100}%` } }, plan.icon) : null),
    plan.stage.tip ? h("p", { style: { marginTop: "10px" } }, "💡 ", plan.stage.tip) : null,
    plan.harvest ? h("p", { class: "muted small" }, `${plan.harvest.label}: ${fmtDate(plan.harvest.from)} – ${fmtDate(plan.harvest.to)}`) : null);
}

function weatherCard(plan, land) {
  const w = plan.weather;
  if (!w) {
    return h("div", { class: "card" }, h("h2", null, "🌦️ Local weather"),
      h("p", { class: "muted" }, land.latitude == null ? "Add your land's location in Land settings to see the forecast and get watering that follows the rain." :
        state.meta.weather_enabled ? "The forecast couldn't be loaded right now. The plan uses typical values until it can." : "Weather lookups are turned off on this server."),
      land.latitude == null && isManager() ? h("button", { class: "btn small", onclick: () => landModal(land) }, "📍 Add location") : null);
  }
  const ico = (d) => d.rain_mm >= 10 ? "🌧️" : d.rain_mm >= 2 ? "🌦️" : d.tmax_c >= 35 ? "🔥" : d.rain_pct >= 50 ? "⛅" : "☀️";
  const deg = (c) => `${Math.round(conv.cOut(c))}°`;
  const where = land.district || state.farm.region || (land.latitude == null ? "" : `${land.latitude.toFixed(2)}, ${land.longitude.toFixed(2)}`);
  return h("div", { class: "card" }, h("h2", null, "🌦️ Next 7 days"),
    where ? h("p", { class: "small muted", style: { marginTop: 0 } }, `📍 ${where} · `, h("a", { href: "#/animal-weather" }, "Other places"), isManager() ? [" · ", h("a", { href: "#/farm/settings" }, "Change my farm's place")] : null) : null,
    h("div", { class: "wx-strip" }, w.forecast.map((d, i) => h("div", { class: "wx-day", style: { animationDelay: `${i * 60}ms` } },
      h("div", { class: "faint small" }, i === 0 ? "Today" : new Date(d.date + "T00:00").toLocaleDateString(undefined, { weekday: "short" })),
      h("div", { class: "wx-ico" }, ico(d)),
      h("div", null, h("b", null, deg(d.tmax_c)), " ", h("span", { class: "faint" }, deg(d.tmin_c))),
      h("div", { class: "small", style: { color: "var(--info)" } }, d.rain_mm >= 0.5 ? `${d.rain_mm.toFixed(0)} mm` : "—")))),
    h("p", { class: "faint small", style: { marginTop: "8px" } }, `Rain in the last 7 days: ${w.past.slice(-7).reduce((a, d) => a + d.rain_mm, 0).toFixed(0)} mm · Source: ${w.source}`));
}

function waterCard(plan, p) {
  const w = plan.water;
  const done = w.next_date && w.next_date > today();
  return h("div", { class: "card" }, h("h2", null, "💧 Watering"),
    h("div", { class: `rem ${w.skip ? "" : !done && plan.planted && !w.rainfed && !w.flooded ? "warn" : ""}` }, h("span", { class: "ico" }, w.skip ? "🌧️" : "💧"), h("div", null, w.advice)),
    plan.planted && !w.rainfed && !w.flooded ? h("div", { class: "facts", style: { marginTop: "10px" } },
      fact("Every", `${w.interval_days} day${w.interval_days === 1 ? "" : "s"}`),
      fact("Each time", `${Math.round(w.per_watering_l).toLocaleString()} L`),
      fact("Per week", `${Math.round(w.per_week_l).toLocaleString()} L`),
      fact("Next", w.next_date ? (w.next_date <= today() ? "Today" : relDays(w.next_date)) : "—")) : null,
    h("p", { class: "faint small", style: { marginTop: "8px" } },
      `Crop uses about ${w.crop_mm_day} mm a day (crop factor ${w.kc} × evaporation ${w.et0_mm} mm)${w.estimated ? ", estimated without local weather" : ""}. Water reaching the roots: ${Math.round(w.efficiency * 100)}%.`),
    plan.planted ? h("button", { class: "btn small", onclick: () => logModal(p, "watering") }, "💧 I watered today") : null);
}

// ---------- Irrigation schedule ----------

const IRR_STATUS = { water_today: ["💧", "Water today", "warn"], watered: ["✅", "Watered today", ""], rain_skip: ["🌧️", "Skip: rain expected", ""],
  ok: ["🌱", "No watering today", ""], rainfed: ["🌧️", "Rain-fed", ""], flooded: ["🌊", "Flooded field", ""] };

function irrigationCard(plan, p, land) {
  const w = plan.water;
  const [ico, tag, level] = IRR_STATUS[w.status] || ["💧", "Watering", ""];
  let advice = w.advice.startsWith(w.headline) ? w.advice.slice(w.headline.length).replace(/^[:.]\s*/, "") : w.advice;
  advice = advice.charAt(0).toUpperCase() + advice.slice(1);
  const wx = {};
  for (const d of plan.weather?.forecast || []) wx[d.date] = d;
  const byDate = {};
  for (const e of w.schedule || []) byDate[e.date] = e;
  const held = new Set();
  for (const pp of w.postponed || []) if (!pp.past) held.add(pp.from);
  const days = (w.balance || []).filter((b) => b.forecast).map((b) => b.date);
  if (!days.length) for (const d of plan.weather?.forecast || []) days.push(d.date);
  if (!days.length) for (const e of w.schedule || []) days.push(e.date);
  const wkday = (d) => d === today() ? "Today" : new Date(d + "T00:00").toLocaleDateString(undefined, { weekday: "short", day: "numeric" });
  const runText = (e) => e.minutes ? (e.minutes >= 60 ? `${Math.floor(e.minutes / 60)} h ${e.minutes % 60 ? (e.minutes % 60) + " min" : ""}` : `${e.minutes} min`) :
    e.depth_cm ? `${e.depth_cm} cm deep` : e.cans ? `${e.cans} cans` : "";

  return h("div", { class: "card", style: { marginTop: "16px" } },
    h("div", { class: "row between" }, h("h2", null, "💧 Irrigation plan"),
      h("span", { class: `pill ${w.status === "water_today" ? "pregnant" : w.status === "watered" ? "active" : ""}` }, ico, " ", tag)),
    h("div", { class: `rem ${level}` }, h("span", { class: "ico" }, ico), h("div", null, h("b", null, w.headline), h("div", null, advice))),
    (w.postponed || []).length ? h("div", { class: "list", style: { marginTop: "8px" } }, w.postponed.map((pp) =>
      h("div", { class: "rem" }, h("span", { class: "ico" }, "🌧️"), h("div", null, h("b", null, pp.past ? "Moved back by rain that fell" : "Held back for rain in the forecast"), h("div", { class: "small" }, pp.text))))) : null,
    days.length ? h("div", { class: "irr-strip", style: { marginTop: "12px" } }, days.map((d, i) => {
      const e = byDate[d], x = wx[d] || {};
      return h("div", { class: `irr-day${e ? " on" : held.has(d) ? " held" : ""}`, style: { animationDelay: `${i * 50}ms` } },
        h("div", { class: "faint small" }, wkday(d)),
        h("div", { class: "small", style: { color: "var(--text-soft)" } }, x.rain_mm >= 0.5 ? `🌧️ ${x.rain_mm.toFixed(0)} mm${x.rain_pct ? " · " + Math.round(x.rain_pct) + "%" : ""}` : x.tmax_c >= 32 ? `🔥 ${Math.round(conv.cOut(x.tmax_c))}°` : "☀️"),
        e ? [h("div", { class: "irr-drop" }, "💧"), h("b", null, `${Math.round(e.litres).toLocaleString()} L`),
          h("div", { class: "small" }, e.window), runText(e) ? h("div", { class: "faint small" }, runText(e)) : null,
          e.pulses === 2 ? h("div", { class: "faint small" }, "split in 2") : null] :
          h("div", { class: "faint small", style: { marginTop: "14px" } }, held.has(d) ? "held for rain" : "no water"));
    })) : null,
    w.balance?.length ? soilChart(w) : null,
    w.status !== "flooded" && w.taw_mm ? h("div", { class: "facts", style: { marginTop: "10px" } },
      fact("Soil water now", `${Math.round(w.soil_pct)}%`),
      fact("Roots reach", `${Math.round(w.root_depth_m * 100)} cm`),
      fact("Typical cycle", w.interval_days === 1 ? "every day" : `every ${w.interval_days} days`),
      fact("This week", `${Math.round(w.per_week_l).toLocaleString()} L`)) : null,
    (w.timing || []).length ? h("ul", { class: "small", style: { margin: "10px 0 0", paddingLeft: "20px" } }, w.timing.map((t) => h("li", null, t))) : null,
    p.irrigation === "drip" && !w.kit?.emitters && isManager() ? h("p", { class: "hint" }, "Add how many drippers this plot has to get the drip run time. ",
      h("button", { class: "btn small", onclick: () => plotModal(p, land) }, "Add drippers")) : null,
    p.irrigation === "sprinkler" && !w.kit?.sprinkler_mmh ? h("p", { class: "hint" }, "Run times use a typical sprinkler rate of 10 mm an hour. Measure yours (Edit plot) for exact times.") : null,
    h("p", { class: "faint small", style: { marginTop: "8px" } },
      `The crop uses about ${w.crop_mm_day} mm a day now (crop factor ${w.kc} × evaporation ${w.et0_mm} mm)${w.estimated ? ", estimated without local weather" : ""}. Rain refills the soil and pushes watering back; amounts allow for ${Math.round(w.efficiency * 100)}% of the water reaching the roots.${w.assumed ? " Nothing was logged in the last two weeks, so the start was estimated: tap Watered each time you water." : ""}`),
    h("button", { class: "btn small", onclick: () => logModal(p, "watering") }, "💧 I watered today"));
}

// soilChart shows how full the root zone is each day (one series), with the level where watering is due.
function soilChart(w) {
  const data = w.balance.map((b) => ({ ...b, pct: b.taw_mm ? Math.max(0, 100 - b.deficit_mm / b.taw_mm * 100) : 100, due: b.taw_mm ? 100 - b.trigger_mm / b.taw_mm * 100 : 0 }));
  const W = 640, H = 150, top = 14, bottom = 22, left = 30, n = data.length;
  const bw = (W - left) / n;
  const y = (v) => top + (1 - v / 100) * (H - top - bottom);
  const tip = h("div", { class: "chart-tip", style: { display: "none" } });
  const svg = `<svg viewBox="0 0 ${W} ${H}" class="soil-chart" role="img" aria-label="Soil water in the root zone by day">
    ${[0, 50, 100].map((v) => `<line x1="${left}" x2="${W}" y1="${y(v)}" y2="${y(v)}" class="grid"/><text x="${left - 4}" y="${y(v) + 4}" class="axis" text-anchor="end">${v}%</text>`).join("")}
    ${data.map((d, i) => {
      const x = left + i * bw + 1, bh = Math.max(2, y(0) - y(d.pct));
      return `<path d="M${x},${y(0)} v${-bh + 4} q0,-4 4,-4 h${bw - 10} q4,0 4,4 v${bh - 4} z" class="bar${d.forecast ? " fc" : ""}" data-i="${i}"/>` +
        (d.irrig_mm > 0 ? `<text x="${x + (bw - 2) / 2}" y="${y(d.pct) - 3}" text-anchor="middle" class="drop">💧</text>` : "") +
        (d.date === today() ? `<text x="${x + (bw - 2) / 2}" y="${H - 6}" text-anchor="middle" class="axis today">today</text>` : "");
    }).join("")}
    <polyline points="${data.map((d, i) => `${left + i * bw},${y(d.due)} ${left + (i + 1) * bw},${y(d.due)}`).join(" ")}" class="due"/>
    ${data.map((d, i) => `<rect x="${left + i * bw}" y="0" width="${bw}" height="${H}" fill="transparent" data-i="${i}"/>`).join("")}
  </svg>`;
  const box = h("div", { class: "soil-wrap" });
  box.innerHTML = svg;
  box.append(tip);
  box.addEventListener("mousemove", (ev) => {
    const i = ev.target.dataset?.i;
    if (i == null) { tip.style.display = "none"; return; }
    const d = data[+i];
    tip.textContent = `${fmtDate(d.date)}${d.forecast ? " (forecast)" : ""}: soil ${Math.round(d.pct)}% full · crop used ${d.etc_mm} mm · rain ${d.rain_mm} mm${d.irrig_mm ? " · watered " + d.irrig_mm + " mm" : ""}`;
    tip.style.display = "";
    const r = box.getBoundingClientRect();
    tip.style.left = `${Math.min(r.width - 230, Math.max(0, ev.clientX - r.left - 110))}px`;
  });
  box.addEventListener("mouseleave", () => { tip.style.display = "none"; });
  return h("div", { style: { marginTop: "12px" } },
    h("div", { class: "small muted" }, "Water left in the root zone. Bars: how full the soil is each day (paler = forecast). Dashed line: watering is due below it."),
    box);
}

function fact(k, v) { return h("div", { class: "fact" }, h("div", { class: "faint small" }, k), h("b", null, v)); }

function careCard(plan) {
  return h("div", { class: "card" }, h("h2", null, "🩺 Care right now"),
    h("div", { class: "list" }, plan.care.map((t) => h("div", { class: `rem ${t.level === "alert" ? "alert" : t.level === "warn" ? "warn" : ""}` },
      h("span", { class: "ico" }, t.level === "alert" ? "⚠️" : t.level === "warn" ? "👉" : "💡"), h("div", null, t.text)))));
}

function moneyCard(m, entries) {
  const cur = state.farm.currency;
  return h("div", { class: "card" }, h("h2", null, "💰 This plot's money"),
    h("div", { class: "facts" }, fact("Spent", money(m.cost, cur)), fact("Earned", money(m.income, cur)),
      h("div", { class: "fact" }, h("div", { class: "faint small" }, "Net"), h("b", { class: m.net >= 0 ? "pos" : "neg" }, money(m.net, cur)))),
    h("p", { class: "faint small" }, "Costs from fertilizer, spray and seed entries, and harvest sales, are added here automatically. Add other costs on the Money page and link them to this plot."),
    entries.length ? h("div", { class: "list" }, entries.slice(0, 50).map((e) => openable(h("div", { class: "item" }, h("div", { class: "main-text" },
      h("div", { class: "title" }, e.description || label(e.category)), h("div", { class: "meta" }, `${fmtDate(e.date)} · ${label(e.category)}`)),
      h("b", { class: e.kind === "income" ? "pos" : "neg" }, (e.kind === "income" ? "+" : "−") + money(e.amount_minor, e.currency))), () => moneyView(e)))) : null);
}

function fertilizerCard(plan, p, el, method) {
  const f = plan.fertilizer;
  const tabs = h("div", { class: "tabs" }, METHODS.map(([m, l]) => h("button", { class: m === method ? "on" : "", onclick: async () => {
    if (m === method) return;
    clear(el); await plotProfile(el, p.id, m);
  } }, l)));
  const status = { done: ["✅", "Done"], due: ["👉", "Due now"], missed: ["⏰", "Missed: apply soon"], upcoming: ["🗓️", "Coming up"], planned: ["📅", "Planned"] };
  return h("div", { class: "card", style: { marginTop: "16px" } },
    h("h2", null, "🧪 Fertilizer plan"),
    tabs,
    method !== p.method ? h("p", { class: "hint" }, `Showing a ${label(method)} plan to compare. This plot is set to ${label(p.method)}; change it with Edit.`) : null,
    f.need_kg && (f.need_kg[0] || f.need_kg[1] || f.need_kg[2]) ? h("p", { class: "muted small" },
      `This plot needs about ${f.need_kg[0].toFixed(1)} kg nitrogen (N), ${f.need_kg[1].toFixed(1)} kg phosphate (P₂O₅) and ${f.need_kg[2].toFixed(1)} kg potash (K₂O)${plan.cycle > 0 ? " for this cut" : " for the season"}.`) : null,
    f.doses?.length ? h("div", { class: "doses" }, f.doses.map((d) => h("div", { class: `dose ${d.status}` },
      h("div", { class: "dose-head" }, h("span", null, status[d.status]?.[0] || "📅"), h("b", null, d.label), h("span", { class: "faint" }, ` · ${fmtDate(d.date)}`),
        h("span", { class: "spacer" }), h("span", { class: "small" }, status[d.status]?.[1] || d.status),
        d.status !== "done" && plan.planted && method === p.method ? h("button", { class: "btn small", onclick: () => logModal(p, "fertilizer", d) }, "Mark applied") : null),
      h("ul", { class: "dose-items" }, d.items.map((it) => h("li", null,
        h("b", null, it.kg ? `${fmtQty(it.kg)} ${it.name}` : it.litres ? `${fmtQty(it.litres, "L")} ${it.name}` : it.name),
        it.from_farm ? h("span", { class: "pill active", style: { marginLeft: "6px" } }, "from your farm") : null,
        it.organic ? null : h("span", { class: "pill", style: { marginLeft: "6px" } }, "chemical"),
        it.how ? h("div", { class: "faint small" }, it.how) : null)))))) :
      h("p", { class: "muted" }, plan.custom ? "No built-in fertilizer schedule for this crop yet. Ask the local agent below for one." : "Nothing to apply."),
    f.notes?.length ? h("div", { class: "list", style: { marginTop: "10px" } }, f.notes.map((n) => h("div", { class: "rem" }, h("span", { class: "ico" }, "💡"), h("div", { class: "small" }, n)))) : null,
    sourcesLine(plan));
}

function fmtQty(v, unit = "kg") {
  if (unit === "kg") {
    const out = conv.kgOut(v);
    return `${out >= 10 ? Math.round(out).toLocaleString() : out.toFixed(1)} ${conv.kgUnit()}`;
  }
  return `${v >= 10 ? Math.round(v).toLocaleString() : v.toFixed(1)} ${unit}`;
}

function sourcesLine(plan) {
  return h("p", { class: "faint small", style: { marginTop: "10px" } },
    h("span", { class: plan.verified ? "badge-verified" : "badge-unverified" }, plan.verified ? "✔ Sourced values" : "⚠ Typical textbook values: check with your local agriculture office or a soil test"),
    " ", (plan.sources || []).map((u, i) => h("a", { href: u, target: "_blank", rel: "noopener noreferrer", style: { marginRight: "8px" } }, `Source ${i + 1}`)));
}

function farmMadeCard(plan) {
  const fm = plan.farm_made;
  const card = h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, "♻️ Fertilizer from your own animals"));
  if (!fm.supply?.length) {
    card.append(h("p", { class: "muted" }, "Add your animals and the app will work out how much manure they make, and which fertilizers you can make from it (compost, vermicompost, jeevamrutha, fish amino and more)."));
  } else {
    card.append(h("div", { class: "table-wrap" }, h("table", null,
      h("thead", null, h("tr", null, h("th", null, "Animals"), h("th", null, "Manure / month"), h("th", null, "N-P-K / month"), h("th", null, "Note"))),
      h("tbody", null, fm.supply.map((s) => h("tr", null, h("td", null, `${species(s.species).icon} ${species(s.species).name} × ${s.heads.toLocaleString()}`), h("td", null, fmtQty(s.month_kg)),
        h("td", null, s.npk_kg.map((x) => x.toFixed(1)).join(" - ") + " kg"), h("td", { class: "faint small" }, s.note)))))));
    if (fm.need_n_kg > 0) {
      card.append(h("div", { style: { marginTop: "10px" } },
        h("div", { class: "row between small" }, h("span", null, `Your manure, composted, could give about ${fm.season_n_kg.toFixed(1)} kg nitrogen this season. This plot needs ${fm.need_n_kg.toFixed(1)} kg.`), h("b", null, `${Math.round(Math.min(fm.covers_pct, 999))}%`)),
        h("div", { class: "progress", style: { marginTop: "6px" } }, h("span", { style: { width: `${Math.min(100, fm.covers_pct)}%` } }))));
    }
  }
  const recipes = [...(fm.recipes || [])].sort((a, b) => (b.have - a.have));
  card.append(h("h3", { style: { marginTop: "14px" } }, "Recipes"), h("div", { class: "grid cols-3" }, recipes.map((r) => {
    const steps = h("ol", { class: "small hidden", style: { paddingLeft: "18px" } }, r.steps.map((s) => h("li", null, s)));
    return h("div", { class: `fact recipe${r.have ? "" : " dim"}` },
      h("div", { class: "row" }, h("span", { style: { fontSize: "1.5rem" } }, r.icon), h("div", null, h("b", null, r.name),
        h("div", { class: r.have ? "pos small" : "faint small" }, r.have ? `✅ You can make this${r.using?.length ? " (" + r.using.map(herdName).join(", ") + ")" : ""}` : `Needs: ${r.needs_any.map(herdName).join(" or ")}`))),
      h("div", { class: "small", style: { marginTop: "6px" } }, h("b", null, "You need: "), r.ingredients),
      h("div", { class: "small" }, h("b", null, "Use: "), r.use, r.ready_days ? ` · ready in about ${r.ready_days} days` : ""),
      h("button", { class: "btn small ghost", style: { marginTop: "6px" }, onclick: (e) => { steps.classList.toggle("hidden"); e.target.textContent = steps.classList.contains("hidden") ? "How to make it ▾" : "Hide steps ▴"; } }, "How to make it ▾"),
      steps);
  })));
  if (fm.safety?.length) card.append(h("div", { class: "list", style: { marginTop: "12px" } }, fm.safety.map((s) => h("div", { class: "rem warn" }, h("span", { class: "ico" }, "🧤"), h("div", { class: "small" }, s)))));
  return card;
}

// ---------- Local agent ----------

function agentCard(p, advice, enabled) {
  const card = h("div", { class: "card agent-card", style: { marginTop: "16px" } }, h("h2", null, "🤖 Local research agent"));
  const latest = advice?.[0];
  if (!enabled) {
    card.append(h("p", { class: "muted" }, "This server has no local agent set up. With one, you can send this plot's details (crop, stage, rounded location, weather and your animals: no names or emails) to an agent that searches the web for advice that fits your area, with sources."),
      h("p", { class: "faint small" }, "Whoever runs the server can connect their own model (FARM_LOCAL_MODEL_URL, free) or the reference agent (FARM_AGENT_URL). See docs/AGENT.md."));
    if (latest?.status === "done") card.append(adviceView(latest));
    return card;
  }
  const out = h("div");
  const q = h("textarea", { placeholder: "Optional: ask something specific, e.g. \"Leaves are curling, what could it be?\" or \"Cheapest organic plan for this season\"", maxlength: 1000, rows: 2 });
  const btn = h("button", { class: "btn primary" }, "🔎 Ask the agent");
  const poll = (id) => {
    clear(out).append(h("div", { class: "rem" }, h("span", { class: "ico spin" }, "⏳"), h("div", null, "The agent is researching local advice. This can take a minute or two; you can leave this page and come back.")));
    const tick = async () => {
      if (!document.body.contains(out)) return;
      try {
        const a = await api.get(farmPath(`/advice/${id}`));
        if (a.status === "pending") { setTimeout(tick, 4000); return; }
        clear(out).append(a.status === "done" ? adviceView(a) : h("p", { class: "error-text" }, "⚠️ " + a.error));
        btn.disabled = false;
      } catch { setTimeout(tick, 8000); }
    };
    setTimeout(tick, 3000);
  };
  btn.onclick = async () => {
    btn.disabled = true;
    try {
      const a = await api.post(farmPath(`/plots/${p.id}/advice`), { question: q.value.trim() });
      poll(a.id);
    } catch (ex) { toast("⚠️ " + ex.message, "err"); btn.disabled = false; }
  };
  card.append(h("p", { class: "muted small" }, "Sends this plot's crop, stage, rounded location, local weather, your animal counts and the built-in plan (no names or emails) to the agent your server runs. It searches the web and answers with sources."),
    isManager() ? h("div", { class: "form" }, q, h("div", { class: "row" }, btn)) : h("p", { class: "faint small" }, "Managers and owners can ask the agent."), out);
  if (latest?.status === "pending") { btn.disabled = true; poll(latest.id); }
  else if (latest?.status === "done") out.append(adviceView(latest));
  else if (latest?.status === "failed") out.append(h("p", { class: "error-text" }, "⚠️ Last request failed: " + latest.error));
  return card;
}

function adviceView(a) {
  const r = a.result || {};
  const sec = (title, body) => body ? h("div", { style: { marginTop: "12px" } }, h("h3", null, title), body) : null;
  return h("div", { class: "advice" },
    h("div", { class: "faint small" }, `Answered ${fmtDate(a.finished_at?.slice(0, 10) || a.created_at.slice(0, 10))}${a.question ? ` · You asked: "${a.question}"` : ""}${r.model ? " · " + r.model : ""}`),
    r.summary ? h("p", { style: { marginTop: "8px" } }, r.summary) : null,
    sec("📍 Local conditions", r.local_conditions ? h("p", { class: "small" }, r.local_conditions) : null),
    sec("💧 Watering", r.watering ? h("p", { class: "small" }, r.watering.advice,
      r.watering.interval_days ? h("b", null, r.watering.interval_days === 1 ? " Every day" : ` Every ${r.watering.interval_days} days`) : null, r.watering.litres_per_m2 ? h("b", null, `, ${r.watering.litres_per_m2} L/m²`) : null) : null),
    sec("🧪 Fertilizer", r.fertilizer?.length ? h("div", { class: "table-wrap" }, h("table", null,
      h("thead", null, h("tr", null, h("th", null, "When"), h("th", null, "What"), h("th", null, "Amount"), h("th", null, "How"))),
      h("tbody", null, r.fertilizer.map((f) => h("tr", null, h("td", null, f.when), h("td", null, f.what, f.type ? h("span", { class: "pill", style: { marginLeft: "4px" } }, f.type) : null), h("td", null, f.amount), h("td", { class: "small" }, f.how)))))) : null),
    sec("♻️ Make it on your farm", r.farm_made?.length ? h("div", { class: "grid cols-2" }, r.farm_made.map((f) => h("div", { class: "fact small" }, h("b", null, f.name), f.from ? h("div", null, "From: ", f.from) : null, f.how ? h("div", null, f.how) : null, f.use ? h("div", { class: "faint" }, f.use) : null))) : null),
    sec("🩺 Care", r.care?.length ? h("ul", { class: "small" }, r.care.map((c) => h("li", null, c))) : null),
    sec("⚠️ Watch out", r.warnings?.length ? h("div", { class: "list" }, r.warnings.map((w) => h("div", { class: "rem warn small" }, w))) : null),
    sec("🔗 Sources", r.sources?.length ? h("ul", { class: "small" }, r.sources.map((s) => h("li", null, h("a", { href: s.url, target: "_blank", rel: "noopener noreferrer" }, s.title)))) : null),
    h("p", { class: "faint small", style: { marginTop: "10px" } }, "AI research can be wrong. Check doses with your local agriculture office, and follow the label on any product."));
}

// ---------- Work logs ----------

// How each crop of the open plot is counted at harvest, the usual unit first.
let unitsOf = { plot: "", by: {} };
const KG = { label: "kg", grams: 1000, weight: true };

// harvestText says what was picked: "100 nuts (about 60 kg)".
export function harvestText(d) {
  if (!d.unit || !d.qty) return d.qty_kg ? fmtQty(d.qty_kg) : "";
  const one = { bunches: "bunch", leaves: "leaf", "cubic feet": "cubic foot", quintals: "quintal" }[d.unit] || d.unit.replace(/s$/, "");
  const said = `${(+d.qty).toLocaleString(undefined, { maximumFractionDigits: 2 })} ${d.qty === 1 && d.unit !== "kg" ? one : d.unit}`;
  return d.qty_kg && !["kg", "quintals", "tonnes"].includes(d.unit) ? `${said} (about ${fmtQty(d.qty_kg)})` : said;
}

// harvestFields asks how much was picked, in the crop's own unit, and about what one weighs when the unit isn't a weight.
function harvestFields(p, crop) {
  const list = (unitsOf.plot === p.id && unitsOf.by[crop || ""]) || [KG];
  const OTHER = "~other";
  const box = h("div", { class: "form" });
  const qty = field("qty", "How many", { picks: "kg_day", type: "number", step: "any", min: 0, required: true });
  const unit = field("unit", "Counted in", { options: [...list.map((u) => [u.label, u.label[0].toUpperCase() + u.label.slice(1)]), [OTHER, "✏️ Other…"]], value: list[0].label });
  const own = field("unit_name", "Name of the unit", { placeholder: "e.g. baskets" });
  const one = field("one_kg", "About what one weighs (kg)", { type: "number", step: "any", min: 0 });
  const note = h("div", { class: "hint" }), sum = h("p", { class: "small", role: "status" });
  const sel = unit.querySelector("select"), num = (x) => x.querySelector("[name]"), show = (x, on) => { x.style.display = on ? "" : "none"; };
  const total = () => {
    const n = Number(num(qty).value), u = list.find((x) => x.label === sel.value), g = u?.weight ? u.grams / 1000 : Number(num(one).value);
    sum.textContent = n > 0 && g > 0 && sel.value !== "kg" ? `That is ${u?.weight ? "" : "about "}${fmtQty(n * g)}.` : "";
    show(sum, sum.textContent);
  };
  const pick = () => {
    const u = list.find((x) => x.label === sel.value);
    show(own, !u); num(own).required = !u;
    show(one, !u?.weight);
    num(one).value = u?.grams ? u.grams / 1000 : "";
    note.textContent = u?.guess ? "The AI agent found this weight. Weigh a few of yours and correct it."
      : u?.own ? "From your last harvest." : u?.grams ? "A typical weight. Weigh a few of yours and correct it." : "Without it, this harvest isn't added to the shop's stock or to totals in kg.";
    total();
  };
  one.append(note);
  sel.addEventListener("change", pick);
  box.addEventListener("input", total);
  box.addEventListener("change", total);
  box.append(h("div", { class: "two" }, qty, unit), own, one, sum);
  pick();
  return box;
}

// bearing is the planting a harvest most likely came from: when the field's first trees are too young, the older ones of that kind.
const bearing = (p, more) => p.tree_crop && ["sapling", "growing"].includes(p.age_stage) ? more.find((c) => c.crop_name === p.crop_name && ["yielding", "old"].includes(c.age_stage))?.id || "" : "";

export function logModal(p, type, dose = null) {
  const cur = state.farm.currency;
  const err = h("p", { class: "error-text" });
  const typeSel = field("type", "What was done", { options: state.meta.plot_log_types.map((t) => [t, `${LOG_ICON[t] || ""} ${label(t)}`]), value: type });
  const more = extraCrops(p);
  const cropSel = more.length ? field("plot_crop_id", "Which crop", { options: [["", cropLabel(p, p)], ...more.map((c) => [c.id, cropLabel(p, c)])], value: type === "harvest" ? bearing(p, more) : "" }) : null;
  const extra = h("div");
  const build = () => {
    clear(extra);
    const t = typeSel.querySelector("select").value;
    if (cropSel) cropSel.style.display = t === "watering" ? "none" : "";
    if (t === "watering") extra.append(field("litres", "Litres (optional)", { picks: "litres", type: "number", step: "any", min: 0 }));
    if (t === "fertilizer" || t === "spray") extra.append(h("div", { class: "two" },
      field("product", "Product", { picks: t === "spray" ? "spray" : "fertilizer", first: dose ? [dose.items.map((i) => i.name).join(" + ")] : [], value: dose ? dose.items.map((i) => i.name).join(" + ") : "", placeholder: t === "spray" ? "e.g. Neem oil 3%" : "e.g. Compost, Urea" }),
      field("kg", "Amount (kg or L)", { picks: "kg_day", type: "number", step: "any", min: 0, value: dose ? +dose.items.reduce((a, i) => a + (i.kg || i.litres || 0), 0).toFixed(1) : "" })),
    isManager() ? field("cost", `Cost (${cur}, optional)`, { picks: "money", type: "number", step: "any", min: 0, hint: "Added to this plot's costs" }) : null);
    if (t === "labour") extra.append(h("div", { class: "two" }, field("work", "Which work", { options: ["Harvesting", "Weeding", "Pruning", "Planting", "Ploughing", "Spraying", "Watering", "Carrying", "Other"] }),
      field("people", "How many people", { type: "number", step: 1, min: 1, value: 1 })));
    if ((t === "labour" || t === "ploughing") && isManager()) extra.append(field("cost", `Paid (${cur}, optional)`, { picks: "money", type: "number", step: "any", min: 0, hint: "Added to this plot's costs" }));
    if (t === "sowing" && isManager()) extra.append(field("cost", `Seed / seedling cost (${cur}, optional)`, { picks: "money", type: "number", step: "any", min: 0 }));
    if (t === "harvest") extra.append(harvestFields(p, cropSel?.querySelector("select").value),
      isManager() ? field("price", `Sold for (${cur}, optional)`, { picks: "money", type: "number", step: "any", min: 0, hint: "Adds income for this crop" }) : "",
    h("label", { class: "check" }, h("input", { type: "checkbox", name: "end_season" }), " This was the last picking: the season is over"));
  };
  typeSel.querySelector("select").onchange = build;
  if (cropSel) cropSel.querySelector("select").addEventListener("change", () => { if (typeSel.querySelector("select").value === "harvest") build(); });
  build();
  const form = h("form", { class: "form" }, h("div", { class: "two" }, typeSel, field("date", "Date", { type: "date", value: today(), max: today() })),
    cropSel, extra, field("notes", "Notes", { type: "textarea", placeholder: dose ? dose.label : "" }), err,
    h("div", { class: "modal-foot" }, h("button", { class: "btn primary" }, "Save")));
  const m = modal({ title: plotLabel(p), icon: LOG_ICON[type] || "📝", body: form });
  form.onsubmit = (e) => {
    e.preventDefault();
    const d = formData(form);
    const data = {};
    if (d.litres) data.litres = Number(d.litres);
    if (d.product) data.product = d.product;
    if (d.kg) data.kg = Number(d.kg);
    if (d.type === "harvest") {
      data.qty = Number(d.qty);
      data.unit = d.unit === "~other" ? d.unit_name.trim() : d.unit;
      if (Number(d.one_kg) > 0) data.unit_g = Number(d.one_kg) * 1000;
    }
    if (d.people) data.people = Number(d.people);
    if (d.work) data.work = d.work;
    if (d.cost) data.cost_minor = toMinor(d.cost, cur);
    if (d.price) data.price_minor = toMinor(d.price, cur);
    if (d.end_season) data.end_season = true;
    if (dose && d.type === "fertilizer") data.dose = dose.key;
    if (d.plot_crop_id && d.type !== "watering") data.plot_crop_id = d.plot_crop_id;
    busy(form.querySelector(".btn.primary"), async () => {
      try {
        const res = await postQueued(farmPath(`/plots/${p.id}/logs`), { id: newId(), type: d.type, date: d.date, data, notes: d.notes });
        m.close();
        toast(res?.queued ? "📴 Saved on this device; it will be sent when you're online" : `✅ ${label(d.type)} saved`);
        rerender();
      } catch (ex) { err.textContent = ex.message; }
    });
  };
}

// The work on a plot, split by kind. The first four always show, so it is clear they can be logged.
const WORK = [["harvest", "Harvest", ["harvest"]], ["labour", "Labour", ["labour"]], ["fertilizer", "Fertilizer", ["fertilizer"]], ["watering", "Irrigation", ["watering"]], ["spray", "Spraying", ["spray"]],
  ["weeding", "Weeding", ["weeding"]], ["pruning", "Pruning", ["pruning"]], ["ploughing", "Ploughing", ["ploughing"]], ["sowing", "Sowing", ["sowing"]], ["trees", "Trees", ["trees"]], ["note", "Notes", ["note", "observation"]]];

// workParts puts each entry in its tab. Labour paid for as a cost of the plot, without an entry of work, counts as labour too.
export function workParts(logs, spent) {
  const paid = spent.filter((m) => m.kind === "running" && m.category === "labour" && !m.source_event_id && !m.voided_at);
  const newest = (a, b) => b.date.localeCompare(a.date);
  const parts = WORK.map(([id, name, types]) => [id, name, [...logs.filter((l) => types.includes(l.type)), ...(id === "labour" ? paid : [])].sort(newest)]).filter((x, i) => i < 4 || x[2].length);
  return [...parts, ["all", "All", [...logs, ...paid].sort(newest)]];
}

// workMonths adds up one kind of work for each of the last six months, in what it is measured in: the crop's own unit, money, kg, litres, or times.
export function workMonths(kind, rows, now = new Date()) {
  const live = rows.filter((l) => !l.voided_at), d = (l) => l.data || {}, sum = (f) => live.reduce((a, l) => a + f(l), 0);
  const kg = (l) => d(l).qty_kg || d(l).kg || 0, cost = (l) => l.amount_minor || d(l).cost_minor || 0, units = new Set(live.map((l) => d(l).unit || "kg"));
  let of = () => 1, unit = "times";
  if (kind === "harvest" && units.size === 1 && !units.has("kg")) { of = (l) => d(l).qty || 0; unit = [...units][0]; }
  else if (kind === "harvest" || (["fertilizer", "feed"].includes(kind) && sum(kg))) { of = kg; unit = "kg"; }
  else if (kind === "milk" || kind === "eggs") { of = (l) => d(l).qty || 0; unit = kind === "milk" ? "litres" : "eggs"; }
  else if (["labour", "vet_visit", "medicine", "vaccination"].includes(kind) && sum(cost)) { of = cost; unit = "money"; }
  else if (kind === "watering" && sum((l) => d(l).litres || 0)) { of = (l) => d(l).litres || 0; unit = "litres"; }
  const months = [5, 4, 3, 2, 1, 0].map((n) => { const m = new Date(now.getFullYear(), now.getMonth() - n, 1); return { key: `${m.getFullYear()}-${String(m.getMonth() + 1).padStart(2, "0")}`, name: m.toLocaleDateString(undefined, { month: "short" }), value: 0 }; });
  for (const l of live) { const m = months.find((x) => l.date.startsWith(x.key)); if (m) m.value += of(l); }
  return { unit, months, total: months.reduce((a, m) => a + m.value, 0) };
}

export function workChart(kind, rows) {
  const { unit, months, total } = workMonths(kind, rows), max = Math.max(...months.map((m) => m.value));
  if (!total) return null;
  const say = (v) => unit === "money" ? money(v, state.farm.currency) : `${v.toLocaleString(undefined, { maximumFractionDigits: 1 })} ${unit === "times" && v === 1 ? "time" : unit}`;
  return h("div", { class: "work-chart" }, h("div", { class: "lbl" }, "Last 6 months"), h("div", { class: "big" }, say(total)),
    h("div", { class: "bars" }, months.map((m) => h("div", { class: "col", title: `${m.name}: ${say(m.value)}` }, h("div", { class: "pair" }, m.value ? h("div", { class: "bar one", style: { height: `${Math.max(3, m.value / max * 100)}%` } }) : null), h("div", { class: "m" }, m.name)))));
}

function historyCard(p, logs, spent) {
  const cur = state.farm.currency;
  const describe = (l) => {
    const d = l.data || {};
    if (l.type === "trees") return [treeLine(l), treeSwap(l), d.cause, l.notes].filter(Boolean).join(" · ");
    return [(p.crops || []).filter((c) => c.id === d.plot_crop_id).map((c) => cropLabel(p, c))[0], d.work, d.people && `${d.people} ${d.people === 1 ? "person" : "people"}`, d.product, (d.kg || (l.type === "fertilizer" && d.qty_kg)) && `${Math.round((d.kg || d.qty_kg) * 10) / 10} kg or L`, d.litres && `${d.litres} L`, l.type === "harvest" && harvestText(d), d.price_minor && `sold ${money(d.price_minor, cur)}`, d.cost_minor && `cost ${money(d.cost_minor, cur)}`, d.end_season && "season over", l.notes].filter(Boolean).join(" · ");
  };
  const entry = (l) => l.amount_minor ? openable(h("div", { class: "tl", "data-ico": LOG_ICON.labour }, h("div", { class: "what" }, "Labour", h("span", { class: "faint small" }, ` · ${fmtDate(l.date)} · ${l.created_by_name || ""}`)), h("div", { class: "small" }, [money(l.amount_minor, cur), l.description].filter(Boolean).join(" · "))), () => moneyView(l))
    : correctable(h("div", { class: "tl", "data-ico": LOG_ICON[l.type] || "📝", style: l.voided_at ? { opacity: ".5", textDecoration: "line-through" } : null },
      h("div", { class: "what" }, label(l.type), h("span", { class: "faint small" }, ` · ${fmtDate(l.date)} · ${l.created_by_name}`)),
      h("div", { class: "small" }, describe(l)),
      l.voided_at ? h("div", { class: "faint small" }, `Void: ${l.void_reason}`) : null), "plot", l, `${label(l.type)} · ${fmtDate(l.date)}`, spent.filter((m) => m.date === l.date && m.kind !== "income"));
  const first = { trees: "note", all: "harvest" };
  return h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, "📜 Work on this plot"),
    listTabs("work", workParts(logs, spent), (rows, kind) => [
      h("div", { class: "row", style: { margin: "10px 0" } }, h("button", { class: "btn", onclick: () => logModal(p, first[kind] || kind) }, "＋ Add to the log")),
      kind === "all" || kind === "note" || kind === "trees" ? null : workChart(kind, rows),
      rows.length ? h("div", { class: "timeline" }, holdHint(), rows.map(entry)) : empty(LOG_ICON[kind] || "📜", "Nothing logged yet.")]));
}

// herdName names a species id, or a fish category, for recipe lists.
function herdName(id) {
  if (id === "fish_edible") return "edible fish";
  if (id === "fish_ornamental") return "ornamental fish";
  const s = species(id);
  return s.name === id ? label(id) : s.name.toLowerCase();
}
