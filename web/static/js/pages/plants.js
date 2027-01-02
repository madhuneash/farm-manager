// House plants: indoor and ornamental plants for homes and small nurseries.
// My plants (care schedule from season, light and pot size), propagation batches to multiply and sell,
// a searchable care guide anyone can read, and identification from a photo through the local agent.

import { stageName, stageOptions, ageText } from "./trees.js";
import { api, newId, postQueued } from "../api.js";
import { h, clear, modal, field, formData, busy, toast, today, fmtDate, relDays, empty, label, money, toMinor, nameAndCode, sections, listTabs, filled, useful, nDays } from "../ui.js";
import { state, farmPath, isManager, cur, enabledSpecies } from "../state.js";
import { notesCard } from "./notes.js";
import { writtenCard } from "./written.js";
import { helpCard, sellCard } from "./help.js";
import { soldWaiting } from "../waiting.js";
import { rerender, go, query } from "../app.js";
import { plantWork, PLANT_ICON, PLANT_NAME } from "./worklog.js";

const LIGHTS = [["low", "🌑 Low (far from a window)"], ["medium", "⛅ Medium (near a window, no sun)"], ["bright_indirect", "🌤️ Bright, indirect"], ["direct", "☀️ Direct sun"]];
const LIGHT_SHORT = { low: "Low light", medium: "Medium light", bright_indirect: "Bright indirect", direct: "Direct sun", any: "Any light" };
const PURPOSES = [["home", "🏡 For my home"], ["mother", "🌿 Mother plant (for cuttings)"], ["sale", "🏷️ For sale"]];
const STAGES = [["rooting", "🫙 Rooting"], ["growing", "🌱 Growing on"], ["ready", "🏷️ Ready to sell"], ["closed", "✅ Closed"]];
const SEASON = { growing: "🌞 Growing season", rest: "❄️ Rest season", tropical: "🌴 Warm all year" };
const DIFF = { easy: "🟢 Easy", medium: "🟡 Medium", hard: "🔴 Needs care" };

let bookCache = null;
export async function plantBook() {
  if (!bookCache) bookCache = await api.get("/api/houseplant-catalog");
  return bookCache;
}
const guideById = (book, id) => book.plants.find((p) => p.id === id);

// ---------- Main page with tabs ----------

export async function plantsPage(el) {
  const tab = query().get("tab") || "mine";
  const [book, data] = await Promise.all([plantBook(), api.get(farmPath("/houseplants"))]);
  const active = data.plants.filter((p) => p.status === "active");
  const thirsty = active.filter((p) => p.schedule && (p.schedule.water_status === "due" || p.schedule.water_status === "unknown"));

  el.append(h("div", { class: "page-head" },
    h("div", null, h("h1", null, "🪴 House plants"),
      h("p", { class: "sub" }, "Indoor and ornamental plants: when to water and feed each one, a care guide for 35+ popular plants, cuttings you grow to sell, and identifying a plant from a photo.")),
    h("div", { class: "row" },
      h("span", { class: "chip" }, SEASON[data.season] || ""),
      isManager() ? h("button", { class: "btn primary", onclick: () => plantModal(null, book) }, "＋ Add plant") : null)));

  const tabs = [["mine", `🪴 My plants (${active.length})`], ["props", "🌱 Propagation & sales"], ["guide", "📖 Plant guide"], ["identify", "📷 Identify"]];
  el.append(h("div", { class: "tabs list-tabs", role: "tablist" }, tabs.map(([k, l]) =>
    h("button", { class: k === tab ? "on" : "", role: "tab", "aria-selected": String(k === tab), onclick: () => go(`plants?tab=${k}`) }, l))));
  const body = h("div");
  el.append(body);
  if (tab === "guide") return guideTab(body, book);
  if (tab === "identify") return identifyTab(body, book, data.identify_enabled);
  if (tab === "props") return propsTab(body, book, data);
  return mineTab(body, book, data, active, thirsty);
}

function mineTab(el, book, data, active, thirsty) {
  if (!data.plants.length) {
    el.append(h("div", { class: "card" }, empty("🪴", "No plants yet. Add the plants you have, or browse the guide before you buy one.")));
    return;
  }
  const feedDue = active.filter((p) => p.schedule?.feed_status === "due").length;
  el.append(h("div", { class: "stats stagger" },
    stat("🪴", String(active.length), "Plants", [...new Set(active.map((p) => p.room).filter(Boolean))].slice(0, 3).join(", ") || "at home"),
    stat("💧", String(thirsty.length), "Check water today", thirsty.length ? "feel the soil first" : "all fine"),
    stat("🧪", String(feedDue), "Feeding due", data.season === "rest" ? "resting: no feeding" : ""),
    stat("🌱", String(data.propagations.filter((p) => p.stage !== "closed").reduce((a, p) => a + p.available, 0)), "Young plants", "in propagation")));

  const shelf = (list) => {
    const byRoom = {};
    for (const p of list) (byRoom[p.room || "Other"] ||= []).push(p);
    return Object.keys(byRoom).sort().map((room) => [h("h3", { class: "muted", style: { margin: "12px 0 6px" } }, room), h("div", { class: "pot-shelf" }, byRoom[room].map((p, i) => potCard(p, i)))]).flat();
  };
  const parts = filled([["all", "All", active], ["water", "Needs water", thirsty], ["feed", "Needs feed", active.filter((p) => p.schedule?.feed_status === "due")], ...["sapling", "growing", "yielding", "old"].map((k) => [k, stageName(k, false, true), active.filter((p) => p.age_stage === k)]), ["gone", "No longer kept", data.plants.filter((p) => p.status !== "active")]]);
  el.append(h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, "🪴 My plants"), useful(parts) ? listTabs("plants", parts, shelf) : shelf(data.plants)));
}

// waterNow logs a watering today in one tap (queued if offline).
async function waterNow(p) {
  const r = await postQueued(farmPath(`/houseplants/${p.id}/logs`), { id: newId(), type: "water", date: today() });
  toast(r.queued ? "💧 Saved offline: will sync" : `💧 ${p.nickname || p.name} watered`);
  if (!r.queued) rerender();
}

function potCard(p, i) {
  const s = p.schedule;
  const thirsty = s?.water_status === "due" || s?.water_status === "unknown";
  const waterBtn = p.status === "active" ? h("button", { class: "btn small" + (thirsty ? " primary" : ""), title: "Log watering today", onclick: (e) => { e.preventDefault(); e.stopPropagation(); waterNow(p); } }, "💧 Watered") : null;
  const next = !s ? (p.status === "gone" ? "No longer kept" : "No care guide") :
    s.water_status === "unknown" ? "Log a watering to start the schedule" :
    s.water_status === "due" ? "Check water today" : `Water ${relDays(s.next_water)}`;
  const age = p.age_stage ? h("div", { class: "faint small" }, stageName(p.age_stage, false, true)) : null;
  return h("a", { class: `pot-card ${thirsty ? "thirsty" : ""} ${p.status}`, href: `#/houseplant/${p.id}`, style: { animationDelay: `${i * 60}ms` } },
    h("div", { class: "pot-plant", "aria-hidden": "true" }, h("span", { class: "leafy" }, p.icon), h("span", { class: "pot" })),
    h("div", { class: "pot-name" }, p.nickname || p.name),
    h("div", { class: "faint small" }, `${nameAndCode(p)}`),
    age, h("div", { class: "small", style: { marginTop: "4px" } }, s?.water_status === "due" ? "💧 " : "", next),
    s?.feed_status === "due" ? h("div", { class: "small" }, "🧪 Feed due") : null,
    s?.light_match && s.light_match !== "good" ? h("div", { class: "small warn-text" }, s.light_match === "too_dark" ? "🌑 Too dark here" : "☀️ Too sunny here") : null,
    h("div", { style: { marginTop: "8px" } }, waterBtn));
}

function stat(ico, value, lbl, meta) {
  return h("div", { class: "stat" }, h("span", { class: "big-ico" }, ico), h("div", { class: "num", style: { fontSize: "1.35rem" } }, value), h("div", { class: "lbl" }, lbl), h("div", { class: "meta" }, meta || ""));
}

// ---------- Add / edit a plant ----------

export function plantModal(existing, book, preset = {}) {
  const p = existing || {};
  const err = h("p", { class: "error-text" });
  const care = preset.care || p.care || null;
  const plantId = preset.plant_id ?? p.plant_id ?? "";
  const which = field("plant", "Which plant?", { list: book.plants.map((g) => g.name).sort((a, b) => a.localeCompare(b)), value: book.plants.find((g) => g.id === plantId)?.name || preset.custom_name || p.custom_name || "", placeholder: "e.g. Weeping fig", required: true });
  const form = h("form", { class: "form" },
    which,
    care && !plantId ? h("div", { class: "hint" }, `✅ Care guide from the identification will be saved with it (${care.scientific || care.name}).`) : null,
    h("div", { class: "two" },
      field("nickname", "Nickname (optional)", { value: p.nickname || "", placeholder: "e.g. Big Monty" }),
      field("room", "Room / place", { picks: "room", value: p.room || "", placeholder: "e.g. Living room, Balcony" })),
    h("div", { class: "two" },
      field("light", "Light where it stands", { options: [["", "Not sure"], ...LIGHTS], value: p.light || "" }),
      field("pot_cm", "Pot width (cm)", { picks: "pot_cm", type: "number", min: 0, max: 300, step: "1", value: p.pot_cm || "", hint: "Small pots dry out faster" })),
    h("div", { class: "two" },
      field("soil", "Potting mix (optional)", { value: p.soil || "", placeholder: "e.g. Peat-free compost with perlite" }),
      field("draughty", "Cold draughts", { options: [["", "No"], ["yes", "Yes, it stands in a draught"]], value: p.draughty ? "yes" : "" })),
    h("div", { class: "two" },
      field("purpose", "What is it for?", { options: PURPOSES, value: p.purpose || "home" }),
      field("feed", "Fertilizer you prefer", { options: [["inorganic", "🧪 Shop-bought (inorganic)"], ["organic", "🍃 Organic"]], value: p.feed || (enabledSpecies().length ? "organic" : "inorganic") })),
    h("div", { class: "two" },
      field("acquired_on", "Got it on", { type: "date", value: p.acquired_on || today(), max: today() }),
      field("planted_on", "Planted or rooted on (optional)", { type: "date", value: p.planted_on || "", max: today(), hint: "Any day in the right year will do." })),
    h("div", { class: "two" },
      field("growth", "Stage", { options: stageOptions(false, true), value: p.growth || "" }),
      existing ? field("status", "Status", { options: [["active", "Still have it"], ["gone", "Gone (sold, given away, died)"]], value: p.status }) : h("span")),
    field("notes", "Notes", { type: "textarea", value: p.notes || "" }),
    err,
    h("div", { class: "modal-foot" }, h("button", { class: "btn primary", type: "submit" }, existing ? "Save" : "Add plant")));
  const m = modal({ title: existing ? `Edit ${p.nickname || p.name}` : "Add a plant", icon: "🪴", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const { plant, ...d } = formData(form), known = book.plants.find((g) => g.name.toLowerCase() === plant.trim().toLowerCase());
    Object.assign(d, { plant_id: known?.id || "", custom_name: known ? "" : plant.trim() });
    const body = { ...d, pot_cm: Number(d.pot_cm) || 0, draughty: d.draughty === "yes", acquired_on: d.acquired_on || null, planted_on: d.planted_on || null, care: d.plant_id ? null : care };
    if (!existing) delete body.status;
    try {
      const saved = await busy(form.querySelector("button[type=submit]"), () =>
        existing ? api.put(farmPath(`/houseplants/${p.id}`), body) : api.post(farmPath("/houseplants"), body));
      m.close();
      toast(existing ? "✅ Saved" : `🪴 ${saved.code} added`);
      go(`houseplant/${saved.id}`);
      rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}

// ---------- One plant ----------

export async function houseplantProfile(el, id) {
  const [book, data] = await Promise.all([plantBook(), api.get(farmPath(`/houseplants/${id}`))]);
  const p = data.plant, g = data.guide, s = p.schedule;
  el.append(h("div", { class: "page-head" },
    h("div", null, h("a", { href: "#/plants", class: "small" }, "← House plants"),
      h("h1", null, `${p.icon} ${p.nickname || p.name}`),
      h("p", { class: "sub" }, [p.code, p.nickname ? p.name : null, p.scientific ? h("i", null, p.scientific) : null, p.room].filter(Boolean).flatMap((x, i) => i ? [" · ", x] : [x]))),
    h("div", { class: "row" },
      p.status === "active" ? h("button", { class: "btn primary", onclick: () => waterNow(p) }, "💧 Watered") : null,
      p.status === "active" ? h("button", { class: "btn", onclick: () => logModal(p) }, "📝 Log work") : null,
      isManager() && p.status === "active" ? h("button", { class: "btn", onclick: () => propModal(null, book, p) }, "🌱 Take cuttings") : null,
      isManager() ? h("button", { class: "btn", onclick: () => plantModal(p, book) }, "✏️ Edit") : null)));
  if (p.status === "active") el.append(soldWaiting("houseplant", p.id));
  const subject = { type: "houseplant", id: p.id, label: p.nickname || p.name }, alive = p.status === "active";

  if (s) {
    const tile = (ico, title, main, sub, cls = "") => h("div", { class: "care-tile " + cls }, h("div", { class: "care-ico" }, ico), h("div", null, h("div", { class: "lbl" }, title), h("div", { class: "care-main" }, main), h("div", { class: "faint small" }, sub)));
    el.append(h("div", { class: "care-grid stagger" },
      tile("💧", "Water", s.water_status === "unknown" ? "Feel the soil now" : s.water_status === "due" ? "Check today" : relDays(s.next_water),
        s.water_every_days === 1 ? "about every day" : `about every ${nDays(s.water_every_days)} now`, s.water_status === "due" ? "due" : ""),
      tile("🧪", "Feed", s.feed_status === "resting" ? "Resting" : s.feed_status === "due" ? "Due now" : relDays(s.next_feed),
        s.feed_every_days ? `every ${nDays(s.feed_every_days)} in growth` : "no feeding in the rest season", s.feed_status === "due" ? "due" : ""),
      tile("🪴", "Repot", s.repot_status === "due" ? "Due" : s.repot_due ? fmtDate(s.repot_due) : "—", g?.repot_years ? `every ${g.repot_years} year${g.repot_years > 1 ? "s" : ""}` : "", s.repot_status === "due" ? "due" : ""),
      tile(s.light_match === "good" ? "🌤️" : "⚠️", "Light", LIGHT_SHORT[p.light || g?.light] || "—", s.light_match === "good" ? "suits it" : s.light_match === "too_dark" ? "too dark" : "too bright", s.light_match !== "good" ? "due" : "")));

  } else {
    el.append(h("div", { class: "card" }, h("p", { class: "muted" }, p.status === "gone" ? "This plant is marked as gone." : "There's no care guide for this plant. Identify it from a photo to get one.")));
  }
  el.append(sections([
    ["care", "Care", s ? h("div", { class: "card" }, h("h2", null, "📅 Care now"), h("p", { class: "faint small" }, s.season_note),
      h("h3", null, "💧 Watering"), h("p", { class: "small" }, s.water_note),
      h("h3", null, "🧪 Feeding"), h("p", { class: "small" }, s.feed_note),
      h("h3", null, "🌤️ Light"), h("p", { class: "small" }, s.light_note),
      p.soil ? [h("h3", null, "🪴 Potting mix"), h("p", { class: "small" }, p.soil)] : null,
      p.draughty ? h("p", { class: "small warn-text" }, "❄️ It stands in a cold draught: move it, or keep it away from the door or window in winter.") : null,
      s.tips?.length ? [h("h3", null, "💡 Tips"), h("ul", { class: "small tips" }, s.tips.map((t) => h("li", null, t)))] : null) : null,
      alive ? helpCard("houseplant", p.id, subject.label) : null, alive && isManager() ? sellCard("houseplant", p.id) : null],
    ["work", "Work log", plantWork(data.logs, data.paid_labour || [], alive ? (k) => logModal(p, k) : null)],
    ["age", "Age", h("div", { class: "card" }, h("h2", null, "🌿 Age and stage"),
      h("div", { class: "facts" }, fact("Stage", stageName(p.age_stage, false, true)), fact("Age", ageText(p.age_days) || "—"), fact("Planted", p.planted_on ? fmtDate(p.planted_on) : "—"), fact("With you since", p.acquired_on ? fmtDate(p.acquired_on) : "—")),
      h("p", { class: "hint" }, "By age: a young plant for about half a year, growing until about two years, then full grown. Kinds differ, so choose the stage yourself if you know better."),
      isManager() ? h("button", { class: "btn small", onclick: () => plantModal(p, book) }, "✏️ Change") : null)],
    ["guide", "Plant guide", g ? [guideFacts(g, book), guideDetails(g, book)] : null],
    ["notes", "Notes", alive ? notesCard(subject) : null, writtenCard(subject)],
  ]));
}

function guideFacts(g, book) {
  const fert = book.fertilizers[g.fertilizer.kind];
  return h("div", { class: "card" }, h("h2", null, "📋 At a glance"),
    h("div", { class: "facts" },
      fact("Difficulty", DIFF[g.difficulty] || "—"),
      fact("Light", LIGHT_SHORT[g.light]),
      fact("Water", `${g.water_days[0]}–${nDays(g.water_days[1])}`),
      fact("Humidity", label(g.humidity)),
      fact("Temperature", g.temp_c ? `${g.temp_c[0]}–${g.temp_c[1]} °C` : "—"),
      fact("Pets", g.pet_safe ? "✅ Safe" : "⚠️ Toxic")),
    fert ? h("p", { class: "small", style: { marginTop: "10px" } }, h("b", null, "Feed: "), `${fert.name}, ${fert.dose}. `, h("b", null, "Organic: "), fert.organic) : null,
    g.soil ? h("p", { class: "small" }, h("b", null, "Soil: "), g.soil) : null);
}

function fact(k, v) { return h("div", { class: "fact" }, h("div", { class: "k" }, k), h("div", { class: "v" }, v)); }

function guideDetails(g, book) {
  return h("div", { class: "grid cols-2", style: { marginTop: "16px" } },
    h("div", { class: "card" }, h("h2", null, "🌱 Propagation"),
      g.propagation?.length ? h("div", { class: "list" }, g.propagation.map((m) => h("div", { class: "item" }, h("span", { class: "ico" }, "✂️"),
        h("div", { class: "main-text" }, h("div", { class: "title" }, m.method), h("div", { class: "meta" }, m.how),
          h("div", { class: "faint small" }, [m.weeks_to_root ? `roots in ~${m.weeks_to_root} weeks` : null, m.weeks_to_sale ? `saleable in ~${m.weeks_to_sale} weeks` : null].filter(Boolean).join(" · ")))))) : h("p", { class: "muted" }, "—"),
      g.sale_note ? h("p", { class: "small", style: { marginTop: "10px" } }, "🏷️ ", g.sale_note) : null),
    h("div", { class: "card" }, h("h2", null, "🩺 Problems & fixes"),
      g.problems?.length ? h("div", { class: "list" }, g.problems.map((pr) => h("div", { class: "item" }, h("span", { class: "ico" }, "🔍"),
        h("div", { class: "main-text" }, h("div", { class: "title" }, pr.sign), h("div", { class: "meta" }, `Cause: ${pr.cause}`), h("div", { class: "small" }, `Fix: ${pr.fix}`))))) : h("p", { class: "muted" }, "—"),
      !g.pet_safe && g.toxicity ? h("p", { class: "small warn-text", style: { marginTop: "10px" } }, "⚠️ ", g.toxicity) : null,
      g.verified === false ? h("p", { class: "faint small", style: { marginTop: "10px" } }, "Typical values from common care guides; plants vary, so watch yours and adjust.") : null));
}

function logModal(p, type = "water") {
  const err = h("p", { class: "error-text" }), more = h("div", { class: "stack" });
  const kind = field("type", "What did you do?", { options: Object.keys(PLANT_NAME).map((k) => [k, `${PLANT_ICON[k]} ${PLANT_NAME[k]}`]), value: type });
  const priced = { harvest: "Sold for", labour: "Paid", feed: "Cost", repot: "Cost", pest: "Cost" };
  const draw = () => {
    const k = kind.querySelector("select").value;
    clear(more).append(...[
      k === "harvest" ? h("div", { class: "two" }, field("qty", "How many", { picks: "kg_day", type: "number", min: 0, step: "any", required: true, inputmode: "decimal" }),
        field("unit", "Counted in", { first: ["flowers", "leaves", "cuttings", "bunches", "fruits", "g", "kg"], picks: "unit", value: "flowers", required: true })) : null,
      k === "labour" ? h("div", { class: "two" }, field("work", "Which work", { list: ["Watering", "Pruning", "Repotting", "Weeding", "Spraying", "Harvesting", "Carrying"], value: "Watering", required: true }),
        field("people", "How many people", { picks: "count", type: "number", min: 1, max: 1000, step: 1, value: 1 })) : null,
      isManager() && priced[k] ? field("money", `${priced[k]} (${cur()}, optional)`, { picks: "money", inputmode: "decimal" }) : null].filter(Boolean));
  };
  kind.addEventListener("change", draw); draw();
  const form = h("form", { class: "form" }, kind,
    field("date", "When", { type: "date", value: today(), max: today() }), more,
    field("notes", "Notes", { type: "textarea", placeholder: "e.g. new leaf unfurling, moved to bigger pot" }),
    err,
    h("div", { class: "modal-foot" }, h("button", { class: "btn primary", type: "submit" }, "Save")));
  const m = modal({ title: `${p.nickname || p.name}: log work`, icon: "📝", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form), data = {};
    if (d.money) {
      const c = toMinor(d.money, cur());
      if (c === null) { err.textContent = "The amount must be a number"; return; }
      if (c) data[d.type === "harvest" ? "price_minor" : "cost_minor"] = c;
    }
    if (d.type === "harvest") Object.assign(data, { qty: Number(d.qty), unit: d.unit });
    if (d.type === "labour") Object.assign(data, { work: d.work, people: Number(d.people) || 1 });
    try {
      const r = await busy(form.querySelector("button[type=submit]"), () => postQueued(farmPath(`/houseplants/${p.id}/logs`), { id: newId(), type: d.type, date: d.date, notes: d.notes, data }));
      m.close();
      toast(r.queued ? "📴 Saved offline: will sync" : "✅ Logged");
      if (!r.queued) rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}

// ---------- Plant guide ----------

function guideTab(el, book) {
  const q = h("input", { type: "search", placeholder: "Search plants: name, Latin name or another name (e.g. money plant)…", "aria-label": "Search plants" });
  const filters = { easy: false, pet: false, low: false, flower: false, sale: false };
  const chips = h("div", { class: "row wrap" }, [["easy", "🟢 Easy"], ["pet", "🐾 Pet-safe"], ["low", "🌑 Low light"], ["flower", "🌸 Flowering"], ["sale", "🏷️ Good to sell"]].map(([k, l]) => {
    const c = h("button", { class: "chip", onclick: () => { filters[k] = !filters[k]; c.classList.toggle("on", filters[k]); draw(); } }, l);
    return c;
  }));
  const grid = h("div", { class: "guide-grid" });
  const draw = () => {
    const t = q.value.trim().toLowerCase();
    const list = book.plants.filter((g) =>
      (!t || [g.name, g.scientific, ...(g.aliases || [])].some((n) => n.toLowerCase().includes(t))) &&
      (!filters.easy || g.difficulty === "easy") && (!filters.pet || g.pet_safe) &&
      (!filters.low || g.light === "low" || g.light === "any") && (!filters.flower || g.group === "flowering" || g.group === "orchid") &&
      (!filters.sale || (g.propagation || []).some((m) => m.weeks_to_sale && m.weeks_to_sale <= 12)));
    clear(grid).append(...(list.length ? list.map((g, i) => h("a", { class: "guide-card", href: `#/plant-guide/${g.id}`, style: { animationDelay: `${Math.min(i, 20) * 30}ms` } },
      h("div", { class: "guide-ico" }, g.icon),
      h("div", { class: "title" }, g.name), h("div", { class: "faint small" }, h("i", null, g.scientific)),
      h("div", { class: "guide-tags" },
        h("span", { class: "pill" }, DIFF[g.difficulty]), h("span", { class: "pill" }, `💧 ${g.water_days[0]}–${nDays(g.water_days[1])}`),
        h("span", { class: "pill" }, LIGHT_SHORT[g.light]), g.pet_safe ? h("span", { class: "pill active" }, "🐾 safe") : null))) :
      [empty("🔎", "No plant matches. Try another name, or identify it from a photo.", h("a", { class: "btn", href: "#/plants?tab=identify" }, "📷 Identify"))]));
  };
  q.addEventListener("input", draw);
  el.append(h("div", { class: "card" }, q, h("div", { style: { marginTop: "10px" } }, chips)), h("div", { style: { marginTop: "14px" } }, grid));
  draw();
}

export async function guidePage(el, id) {
  const book = await plantBook();
  const g = guideById(book, id);
  if (!g) { el.append(h("div", { class: "card" }, empty("🔎", "That plant isn't in the guide."))); return; }
  el.append(h("div", { class: "page-head" },
    h("div", null, h("a", { href: "#/plants?tab=guide", class: "small" }, "← Plant guide"),
      h("h1", null, `${g.icon} ${g.name}`),
      h("p", { class: "sub" }, h("i", null, g.scientific), g.aliases?.length ? ` · also called ${g.aliases.join(", ")}` : "")),
    isManager() ? h("button", { class: "btn primary", onclick: () => plantModal(null, book, { plant_id: g.id }) }, "＋ Add to my plants") : null));
  el.append(careSheet(g, book));
}

// careSheet is the full guide for a plant: used by the guide page and identification results.
function careSheet(g, book) {
  const wrap = h("div");
  wrap.append(h("div", { class: "grid cols-2" }, guideFacts(g, book),
    h("div", { class: "card" }, h("h2", null, "💧 Watering & light"),
      h("p", { class: "small" }, h("b", null, "How: "), g.water_how),
      h("p", { class: "small" }, h("b", null, "How often: "), `about every ${nDays(g.water_days[0])} while growing (spring–summer, or all year in warm climates) and every ${nDays(g.water_days[1])} in the rest season. Small pots, bright spots and hot weather mean more often.`),
      h("p", { class: "small" }, h("b", null, "Light: "), g.light_note || book.lights[g.light]),
      g.fertilizer ? h("p", { class: "small" }, h("b", null, "Feeding: "), `every ${nDays(g.fertilizer.every_days)} in the growing season, none in the rest season.`) : null,
      g.tips?.length ? h("ul", { class: "small tips" }, g.tips.map((t) => h("li", null, t))) : null)));
  wrap.append(guideDetails(g, book));
  return wrap;
}

// ---------- Propagation & sales ----------

function propsTab(el, book, data) {
  const open = data.propagations.filter((p) => p.stage !== "closed");
  const income = data.propagations.reduce((a, p) => a + (p.income_minor || 0), 0);
  el.append(h("div", { class: "stats stagger" },
    stat("🌱", String(open.length), "Open batches", ""),
    stat("🫙", String(open.reduce((a, p) => a + p.available, 0)), "Young plants", "not yet sold or kept"),
    stat("🏷️", String(data.propagations.reduce((a, p) => a + p.sold, 0)), "Sold", ""),
    isManager() ? stat("💰", money(income, cur()), "Sales income", "") : null));
  const mothers = data.plants.filter((p) => p.purpose === "mother" && p.status === "active");
  el.append(h("div", { class: "card", style: { marginTop: "16px" } },
    h("h2", null, "🌱 Propagation batches", h("span", { class: "spacer" }), isManager() ? h("button", { class: "btn primary small", onclick: () => propModal(null, book) }, "＋ New batch") : null),
    h("p", { class: "muted small" }, "Multiply plants from cuttings, divisions, pups or seed. Track how many root, then sell or keep them; sales go to your money report."),
    data.propagations.length ? h("div", { class: "list" }, data.propagations.map((p) => propItem(p, book))) :
      empty("✂️", mothers.length ? `Take cuttings from your mother plants (${mothers.map((m) => m.nickname || m.name).join(", ")}) to start a batch.` : "No batches yet. Mark a healthy plant as a mother plant and take cuttings from it.")));
}

function propItem(p, book) {
  const pct = p.started ? Math.round((p.rooted / p.started) * 100) : 0;
  const stage = STAGES.find(([k]) => k === p.stage)?.[1] || p.stage;
  return h("div", { class: "item" }, h("span", { class: "ico" }, p.icon),
    h("div", { class: "main-text" },
      h("div", { class: "title" }, `${p.code} · ${p.name}`, p.method ? h("span", { class: "faint" }, ` · ${p.method}`) : null),
      h("div", { class: "meta" }, [`started ${fmtDate(p.started_on)}`, `${p.started} started`, `${p.rooted} rooted (${pct}%)`, p.sold ? `${p.sold} sold` : null, p.lost ? `${p.lost} lost` : null, p.kept ? `${p.kept} kept` : null,
        p.parent_code ? `from ${p.parent_code}` : null].filter(Boolean).join(" · ")), soldWaiting("propagation", p.id, true),
      p.stage !== "closed" && p.ready_around ? h("div", { class: "faint small" }, `🏷️ usually saleable around ${fmtDate(p.ready_around)} (${relDays(p.ready_around)})`) : null,
      h("div", { class: "progress", style: { marginTop: "6px", height: "6px" } }, h("span", { style: { width: `${pct}%` } }))),
    h("span", { class: "pill plain" + (p.stage === "ready" ? " active" : p.stage === "closed" ? " closed" : "") }, stage),
    h("div", { class: "row" },
      p.stage !== "closed" ? h("button", { class: "btn small", onclick: () => propModal(p, book) }, "Update") : null,
      isManager() && p.sellable > 0 ? h("button", { class: "btn small primary", onclick: () => sellModal(p) }, "🏷️ Sell") : null));
}

function propModal(existing, book, parent = null) {
  const p = existing || {};
  const err = h("p", { class: "error-text" });
  const g = guideById(book, existing?.plant_id || parent?.plant_id || "");
  const methods = g?.propagation?.map((m) => m.method) || [];
  const form = h("form", { class: "form" },
    existing ? h("p", null, h("b", null, `${p.icon} ${p.name}`)) : parent ? h("p", null, `From ${parent.code} · ${parent.nickname || parent.name}`) :
      h("div", { class: "two" },
        field("plant_id", "Plant", { options: [["", "— Type a name instead —"], ...[...book.plants].sort((a, b) => a.name.localeCompare(b.name)).map((x) => [x.id, `${x.icon} ${x.name}`])] }),
        field("custom_name", "Name (if not in the list)")),
    h("div", { class: "two" },
      field("method", "Method", { picks: "plant_method", value: p.method || methods[0] || "", placeholder: "e.g. Stem cuttings in water", hint: methods.length ? "Usual: " + methods.join(", ") : "" }),
      field("started_on", "Started on", { type: "date", value: p.started_on || today(), max: today() })),
    h("div", { class: "two" },
      field("started", "How many started", { picks: "count", type: "number", min: 1, value: p.started || 10, required: true }),
      field("rooted", "How many rooted so far", { picks: "count0", type: "number", min: 0, value: p.rooted || 0 })),
    existing ? h("div", { class: "two" },
      field("lost", "Lost (died, rotted)", { picks: "count0", type: "number", min: 0, value: p.lost || 0 }),
      field("kept", "Kept for myself", { picks: "count0", type: "number", min: 0, value: p.kept || 0 })) : null,
    field("stage", "Stage", { options: STAGES, value: p.stage || "rooting" }),
    field("notes", "Notes", { type: "textarea", value: p.notes || "" }),
    err,
    h("div", { class: "modal-foot" }, h("button", { class: "btn primary", type: "submit" }, existing ? "Save" : "Start batch")));
  const m = modal({ title: existing ? `Update ${p.code}` : "New propagation batch", icon: "🌱", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    const body = { ...d, started: Number(d.started), rooted: Number(d.rooted) || 0, lost: Number(d.lost) || 0, kept: Number(d.kept) || 0 };
    if (parent) body.parent_id = parent.id;
    try {
      await busy(form.querySelector("button[type=submit]"), () => existing ? api.put(farmPath(`/propagations/${p.id}`), body) : api.post(farmPath("/propagations"), body));
      m.close();
      toast(existing ? "✅ Batch updated" : "🌱 Batch started");
      go("plants?tab=props");
      rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}

function sellModal(p) {
  const err = h("p", { class: "error-text" });
  const form = h("form", { class: "form" },
    h("p", null, `${p.icon} ${p.code} · ${p.name}: ${p.sellable} rooted plant${p.sellable === 1 ? "" : "s"} ready to sell`),
    h("div", { class: "two" },
      field("count", "How many sold", { picks: "count", type: "number", min: 1, max: p.sellable, value: 1, required: true }),
      field("price", `Total received (${cur()})`, { picks: "money", inputmode: "decimal", required: true })),
    h("div", { class: "two" },
      field("date", "Date", { type: "date", value: today(), max: today() }),
      field("buyer", "Buyer (optional)", { picks: "buyer", placeholder: "e.g. Saturday market, a neighbour" })),
    err,
    h("div", { class: "modal-foot" }, h("button", { class: "btn primary", type: "submit" }, "Record sale")));
  const m = modal({ title: "Sell plants", icon: "🏷️", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    const price = toMinor(d.price, cur());
    if (price === null) { err.textContent = "Amount must be a number"; return; }
    try {
      await busy(form.querySelector("button[type=submit]"), () => api.post(farmPath(`/propagations/${p.id}/sell`), { count: Number(d.count), price_minor: price, date: d.date, buyer: d.buyer }));
      m.close();
      toast(`🏷️ Sold ${d.count} for ${money(price, cur())}`);
      rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}

// ---------- Identify ----------

// shrink resizes a photo to at most 1280 px and re-encodes it as JPEG. Re-encoding drops EXIF data,
// including any GPS location the camera saved.
async function shrink(file) {
  const bmp = await createImageBitmap(file).catch(() => null);
  if (!bmp) throw new Error("That file isn't a photo the browser can read.");
  const scale = Math.min(1, 1280 / Math.max(bmp.width, bmp.height));
  const c = document.createElement("canvas");
  c.width = Math.round(bmp.width * scale);
  c.height = Math.round(bmp.height * scale);
  c.getContext("2d").drawImage(bmp, 0, 0, c.width, c.height);
  bmp.close?.();
  return c.toDataURL("image/jpeg", 0.85);
}

function identifyTab(el, book, enabled) {
  const out = h("div", { style: { marginTop: "16px" } });
  if (!enabled) {
    el.append(h("div", { class: "card" }, h("h2", null, "📷 Identify a plant"),
      h("p", { class: "muted" }, "Identifying plants needs a Pl@ntNet key (free, photos only) or an AI agent on this server. Whoever runs the server sets one up: see docs/AGENT.md."),
      h("p", { class: "muted" }, "Meanwhile, search the plant guide by name: many plants have several common names."),
      h("a", { class: "btn", href: "#/plants?tab=guide" }, "📖 Open the guide")));
    return;
  }
  const preview = h("img", { class: "id-preview", alt: "", hidden: true });
  let photo = null;
  const fileIn = h("input", { type: "file", accept: "image/*", capture: "environment", hidden: true, onchange: async () => {
    const f = fileIn.files[0];
    if (!f) return;
    try {
      photo = await shrink(f);
      preview.src = photo; preview.hidden = false;
      goBtn.disabled = false;
    } catch (ex) { toast("⚠️ " + ex.message, "err"); }
  } });
  const note = h("input", { placeholder: "Optional: what worries you? e.g. \"brown leaf tips\"", maxlength: 300 });
  const goBtn = h("button", { class: "btn primary", disabled: true }, "🔎 Identify");
  const nameIn = h("input", { placeholder: "Or type a plant name, e.g. \"bird of paradise\"", maxlength: 100 });
  const nameBtn = h("button", { class: "btn" }, "📖 Look up");

  const start = async (body, btn) => {
    btn.disabled = true;
    try {
      const r = await api.post(farmPath("/plant-id"), body);
      poll(r.id, out, book);
    } catch (ex) { toast("⚠️ " + ex.message, "err"); }
    finally { btn.disabled = false; }
  };
  goBtn.onclick = () => photo && start({ image_base64: photo, note: note.value.trim() }, goBtn);
  nameBtn.onclick = () => {
    const n = nameIn.value.trim();
    if (!n) return;
    const local = book.plants.find((g) => [g.name, g.scientific, ...(g.aliases || [])].some((x) => x.toLowerCase() === n.toLowerCase()));
    if (local) { go(`plant-guide/${local.id}`); return; }
    start({ name: n }, nameBtn);
  };

  el.append(h("div", { class: "card" }, h("h2", null, "📷 Identify a plant from a photo"),
    h("p", { class: "muted small" }, "Take a clear photo of the whole plant in good light, or a close-up of a leaf. It is made smaller and loses its location, then goes to Pl@ntNet or the AI you set up. It isn't stored here."),
    h("div", { class: "id-drop", onclick: () => fileIn.click() }, preview, h("div", { class: "id-hint" }, "📸 Tap to take or choose a photo"), fileIn),
    h("div", { class: "form", style: { marginTop: "10px" } }, note, h("div", { class: "row" }, goBtn)),
    h("hr"),
    h("div", { class: "row" }, nameIn, nameBtn)), out);

  api.get(farmPath("/plant-id")).then((list) => {
    const last = list[0];
    if (last?.status === "pending") poll(last.id, out, book);
    else if (last?.status === "done") {
      // The last answer is shown again on return; a button clears it (and older finished ones) for good.
      const wipe = h("button", { class: "btn ghost small", onclick: async () => {
        await api.del(farmPath("/plant-id")).catch(() => {});
        clear(out);
      } }, "🧹 Clear past identifications");
      out.append(h("div", { class: "row", style: "justify-content:flex-end" }, wipe), idResult(last, book));
    }
  }).catch(() => {});
}

function poll(id, out, book) {
  clear(out).append(h("div", { class: "card" }, h("div", { class: "rem" }, h("span", { class: "ico spin" }, "🌿"), h("div", null, "Looking closely at the leaves… this can take up to a minute."))));
  const tick = async () => {
    if (!document.body.contains(out)) return;
    try {
      const r = await api.get(farmPath(`/plant-id/${id}`));
      if (r.status === "pending") { setTimeout(tick, 3000); return; }
      clear(out).append(r.status === "done" ? idResult(r, book) : h("div", { class: "card" }, h("p", { class: "error-text" }, "⚠️ " + r.error)));
    } catch { setTimeout(tick, 6000); }
  };
  setTimeout(tick, 2500);
}

function idResult(r, book) {
  const res = r.result || {};
  const card = h("div", { class: "card" });
  if (!res.is_plant) {
    card.append(h("h2", null, "🤔 No plant found"), h("p", null, res.health || "The photo doesn't seem to show a plant. Try again with the plant filling the frame."));
    return card;
  }
  const g = res.catalog_id ? guideById(book, res.catalog_id) : null;
  const care = g || res.care;
  card.append(h("h2", null, r.kind === "photo" ? "🌿 This looks like…" : "📖 Plant look-up"),
    h("div", { class: "list" }, (res.matches || []).map((m, i) => h("div", { class: "item" },
      h("span", { class: "ico" }, i === 0 ? (care?.icon || "🪴") : "🌿"),
      h("div", { class: "main-text" }, h("div", { class: "title" }, m.common_name, h("span", { class: "faint" }, " · "), h("i", { class: "faint" }, m.scientific_name)),
        m.why ? h("div", { class: "meta" }, m.why) : null,
        r.kind === "photo" ? h("div", { class: "progress conf", style: { marginTop: "6px", height: "6px" } }, h("span", { style: { width: `${Math.round(m.confidence * 100)}%` } })) : null),
      r.kind === "photo" ? h("span", { class: "pill" + (m.confidence >= 0.7 ? " active" : "") }, `${Math.round(m.confidence * 100)}%`) : null))));
  if ((res.matches?.[0]?.confidence ?? 1) < 0.5 && r.kind === "photo") card.append(h("p", { class: "small warn-text" }, "Not sure about this one. A photo of the whole plant, or the underside of a leaf, may help."));
  if (res.health) card.append(h("div", { class: "banner", style: { marginTop: "12px" } }, "🩺 ", res.health));
  const actions = h("div", { class: "row", style: { marginTop: "12px" } });
  if (g) actions.append(h("a", { class: "btn", href: `#/plant-guide/${g.id}` }, "📖 Full guide"));
  if (isManager() && care) actions.append(h("button", { class: "btn primary", onclick: () => plantModal(null, book, g ? { plant_id: g.id } : { care: res.care, custom_name: res.care?.name || res.matches?.[0]?.common_name }) }, "＋ Add to my plants"));
  card.append(actions);
  const wrap = h("div", null, card);
  if (care?.water_days) wrap.append(h("div", { style: { marginTop: "16px" } }, careSheet(care, book)));
  if (res.sources?.length) wrap.append(h("div", { class: "card", style: { marginTop: "16px" } }, h("h3", null, "Sources"),
    h("ul", { class: "small" }, res.sources.map((s) => h("li", null, h("a", { href: s.url, target: "_blank", rel: "noopener noreferrer" }, s.title || s.url))))));
  wrap.append(h("p", { class: "faint small", style: { marginTop: "8px" } }, `${fmtDate(r.created_at.slice(0, 10))}${res.model ? " · " + res.model : ""} · AI identification can be wrong: check before you rely on it, especially for pet safety.`));
  return wrap;
}
