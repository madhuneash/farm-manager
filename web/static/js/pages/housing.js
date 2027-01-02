// Sheds, pens and ponds: how big each is, how many full-grown animals it has room for, who lives there and what it
// cost. And the planner: land and animals in, a drawn farm with its feed, water and first steps out.

import { api } from "../api.js";
import { h, clear, modal, field, formData, busy, toast, empty, label, money, toMinor, fmtDate, today, confirmBox, nameAndCode, currencyDigits, listTabs, filled, useful, nDays } from "../ui.js";
import { state, farmPath, isManager, isFish, species, cur, refreshFarmData } from "../state.js";
import { go, rerender } from "../app.js";
import { openable, moneyView } from "./correct.js";
import { writtenCard } from "./written.js";
import { addMoneyModal } from "./money.js";
import { FT, blockName, blueprint, farm3d, farmPhoto, landEditor } from "./planland.js";

const UNITS = { cent: ["cents", 40.468564224], acre: ["acres", 4046.8564224], guntha: ["guntha", 101.17141056], hectare: ["hectares", 10000], sqft: ["sq ft", FT * FT], m2: ["m²", 1] };
const KIND_ICON = { shed: "🏚️", pen: "🚧", pond: "🌊", tank: "🫙", cage: "🐇", incubator: "🥚", field: "🌱", store: "📦" };
const NO_ANIMALS = ["store", "field", "incubator"];
let landUnit = "";
const feetIn = (u) => !u || ["cent", "acre", "guntha", "sqft"].includes(u);
const inFeet = () => feetIn(landUnit);
const num = (v) => Number(String(v ?? "").replace(",", ".")) || 0;
const round = (v, by = 10) => Math.round(v * by) / by;
const len = (m, feet) => round(feet ? m / FT : m);
const size = (l, w, feet) => `${len(l, feet)} × ${len(w, feet)} ${feet ? "ft" : "m"}`;
const surface = (m2, feet) => feet ? `${Math.round(m2 / FT / FT).toLocaleString()} sq ft` : `${round(m2).toLocaleString()} m²`;
const kg = (v) => `${round(v).toLocaleString()} kg`;
const waysFor = (guide, sp) => guide.ways.filter((w) => w.species === sp);
const fact = (k, v) => h("div", { class: "fact" }, h("div", { class: "faint small" }, k), h("b", null, v));
const placeIcon = (l) => l.species_id ? species(l.species_id).icon : KIND_ICON[l.kind] || "📍";

async function loadUnit() { landUnit = (await api.get(farmPath("/land")).catch(() => ({}))).area_unit || ""; }

function roomText(l) {
  const n = l.count.toLocaleString(), max = l.limit.toLocaleString();
  if (l.state === "over") return h("b", { class: "error-text" }, `⚠️ Crowded: ${n} animals, room for ${max}`);
  if (l.state === "full") return `Full: ${n} animals`;
  return l.limit ? `${n} living here, room for ${max}` : `${n} living here`;
}
const roomBar = (l) => l.limit ? h("div", { class: "progress", style: { marginTop: "6px" } }, h("span", { style: { width: `${Math.min(100, (l.count / l.limit) * 100)}%`, ...(l.state === "over" ? { background: "var(--bad, #e11d48)" } : {}) } })) : null;

// housingPage lists the places, all or one kind of animal's.
export async function housingPage(el, [sp = ""]) {
  const [d] = await Promise.all([api.get(farmPath("/housing")), loadUnit()]);
  const list = d.places.filter((l) => !sp || l.species_id === sp || l.living.some((r) => r.species_id === sp));
  const invested = list.reduce((n, l) => n + (l.invested_minor || 0), 0), feet = inFeet();
  el.append(h("div", { class: "page-head" },
    h("div", null, h("h1", null, sp ? `🏠 Housing · ${species(sp).name}` : "🏠 Sheds & ponds"), h("p", { class: "sub" }, "How many animals each has room for, who lives there and what it cost")),
    h("div", { class: "row" },
      isManager() ? h("button", { class: "btn primary", onclick: () => placeModal(null, sp) }, "＋ Add a shed, pen or pond") : null,
      sp ? h("a", { class: "btn", href: "#/housing" }, "All sheds and ponds") : h("a", { class: "btn", href: "#/planner" }, "📐 Plan a new farm"))));
  const parts = filled([["all", "All", list], ["over", "Crowded", list.filter((l) => l.state === "over")], ["full", "Full", list.filter((l) => l.state === "full")],
    ["room", "Has room", list.filter((l) => l.state === "room" && l.count)], ["empty", "Nobody in", list.filter((l) => !l.count)]]);
  const cards = (rows) => h("div", { class: "grid cols-3 stagger" }, rows.map((l) => h("a", { class: "fact", href: `#/place/${l.id}`, style: { color: "inherit", textDecoration: "none", display: "block" } },
      h("div", { class: "row" }, h("span", { style: { fontSize: "1.8rem" } }, placeIcon(l)),
        h("div", { style: { minWidth: 0, flex: 1 } }, h("b", null, nameAndCode(l)), h("div", { class: "faint" }, [label(l.kind), l.length_m && size(l.length_m, l.width_m, feet)].filter(Boolean).join(" · "))),
        h("img", { src: farmPath(`/qr?tag=${encodeURIComponent(l.code)}`), alt: "", style: { width: "48px", height: "48px", borderRadius: "6px", background: "#fff" } })),
      h("div", { style: { marginTop: "8px" } }, roomText(l)), roomBar(l),
      l.invested_minor ? h("div", { class: "faint small", style: { marginTop: "6px" } }, `Invested: ${money(l.invested_minor, d.currency)}`) : null)));
  el.append(h("div", { class: "card" },
    h("p", { class: "muted small" }, "Each place gets its own code (SHD-01, PND-02…). Print its QR label and stick it on the door or tank.", invested ? ` Invested in ${sp ? "these" : "all of them"}: ${money(invested, d.currency)}.` : ""),
    list.length ? useful(parts) ? listTabs("places", parts, cards) : cards(list)
      : empty("🏠", "No sheds, pens or ponds yet.")));
}

function wayGuide(w, feet) {
  const each = (v) => feet ? `${round(v / FT / FT)} sq ft` : `${round(v, 100)} m²`;
  return h("div", { class: "small", style: { marginTop: "8px" } }, h("b", null, "📏 " + w.name), " · ",
    w.water ? `${round(1 / w.covered_m2)} fish in a square metre` : `${each(w.covered_m2)} under the roof for each` + (w.open_m2 ? `, and ${each(w.open_m2)} of open yard` : ""),
    h("div", { class: "muted" }, w.note), w.verified ? null : h("div", { class: "faint" }, "Typical values, without a checked source. Ask your animal husbandry office."));
}

export async function placePage(el, id) {
  const [d] = await Promise.all([api.get(farmPath("/locations/" + id)), loadUnit()]);
  const l = d.place, feet = inFeet(), way = waysFor(d.guide, l.species_id).find((w) => w.id === l.system);
  const water = way?.water;
  el.append(h("div", { class: "page-head" },
    h("div", { class: "row" }, h("span", { style: { fontSize: "2.4rem" } }, placeIcon(l)), h("div", null, h("h1", null, l.name || l.code), h("p", { class: "sub" }, [l.name !== l.code && l.code, label(l.kind), l.species_id && `for ${species(l.species_id).name}`].filter(Boolean).join(" · ")))),
    h("div", { class: "row" }, h("a", { class: "btn", href: "#/housing" }, "All sheds and ponds"),
      isManager() ? h("button", { class: "btn primary", onclick: () => placeModal(l) }, "✏️ Edit") : null)));
  const close = async () => {
    if (l.count) { toast("Animals still live here. Move them to another place first.", "warn"); return; }
    if (!(await confirmBox(`Stop using ${l.name || l.code}?`, "It leaves your lists. Its costs and history stay in the farm's records.", "Yes, stop using it"))) return;
    try { await api.put(farmPath("/locations/" + id), { ...l, closed_on: today() }); await refreshFarmData(); toast("🏠 No longer in use"); go("housing"); } catch (ex) { toast(ex.message, "bad"); }
  };
  const entries = (d.money || []).filter((m) => !m.voided_at);
  el.append(h("div", { class: "grid cols-2" },
    h("div", { class: "card" }, h("h2", null, "🐾 Room"), h("div", null, roomText(l)), roomBar(l),
      h("div", { class: "grid cols-3", style: { marginTop: "12px" } },
        l.capacity ? fact("Your own limit", l.capacity.toLocaleString()) : null,
        l.fits ? fact("Its size has room for", l.fits.toLocaleString()) : null,
        l.openfits ? fact("The yard has room for", l.openfits.toLocaleString()) : null,
        l.length_m ? fact("Size", size(l.length_m, l.width_m, feet)) : null,
        l.length_m ? fact("Area", surface(l.length_m * l.width_m, feet)) : null,
        l.open_m2 ? fact("Open yard", surface(l.open_m2, feet)) : null,
        l.built_on ? fact("Built on", fmtDate(l.built_on)) : null),
      l.openfits && l.openfits < l.fits ? h("p", { class: "small" }, `⚠️ The yard is the smaller of the two. Make it bigger, or keep to ${l.openfits} animals.`) : null,
      !l.limit ? h("p", { class: "muted small" }, "Press Edit to add its size and which animal it is for, and the app works out how many fit.") : null,
      way ? wayGuide(way, feet) : null),
    h("div", { class: "card" }, h("h2", null, "Living here"),
      l.living.length ? h("div", { class: "list" }, l.living.map((r) => h("a", { class: "item", href: `#/${r.type}/${r.id}` }, h("span", { class: "ico" }, species(r.species_id).icon),
        h("div", { class: "main-text" }, h("div", { class: "title" }, [...new Set([r.name, r.tag])].filter(Boolean).join(" · ")), h("div", { class: "meta" }, `${r.count.toLocaleString()} ${water ? "fish" : r.count === 1 ? "animal" : "animals"}`)))))
        : empty("🏠", "Empty now.")),
    isManager() ? h("div", { class: "card" }, h("div", { class: "row between" }, h("h2", { style: { margin: 0 } }, "💰 Money"),
      h("button", { class: "btn small", onclick: () => addMoneyModal({ link_type: "location", link_id: l.id, name: nameAndCode(l), kind: "setup" }) }, "＋ Add a cost")),
      h("div", { class: "grid cols-3", style: { margin: "12px 0" } }, fact("Invested: building and fittings", money(l.invested_minor || 0, d.currency)), fact("Repairs and running costs", money(l.running_minor || 0, d.currency))),
      entries.length ? h("div", { class: "list" }, entries.map((e) => openable(h("div", { class: "item" }, h("div", { class: "main-text" }, h("div", { class: "title" }, `${fmtDate(e.date)} · ${label(e.category)}`), h("div", { class: "meta" }, e.description || "")),
        h("b", null, (e.kind === "income" ? "+" : "−") + money(e.amount_minor, d.currency))), () => moneyView(e)))) : h("p", { class: "faint" }, "Nothing recorded yet.")) : null,
    h("div", null, writtenCard({ type: "location", id: l.id, label: nameAndCode(l) }), l.notes ? h("p", { class: "muted small", style: { margin: "8px 4px" } }, "From its details: " + l.notes) : null)));
  if (isManager()) el.append(h("div", { style: { marginTop: "16px" } }, h("button", { class: "btn", onclick: close }, "🚪 No longer used")));
}

// placeModal adds a place or changes one, and shows at once how many animals its size has room for.
export async function placeModal(place = null, sp = "") {
  const [{ guide }] = await Promise.all([api.get(farmPath("/housing")), loadUnit()]);
  const feet = inFeet(), u = feet ? "ft" : "m", su = feet ? "sq ft" : "m²", unit = feet ? FT : 1, c = cur();
  const shown = (v, by) => v ? String(round(v / by)) : "";
  const was = { length: shown(place?.length_m, unit), width: shown(place?.width_m, unit), yard: shown(place?.open_m2, unit * unit) };
  const kinds = [...new Set(guide.ways.map((w) => w.species))];
  const err = h("p", { class: "error-text" }), says = h("div", { class: "fact", hidden: true }), wayBox = h("div"), tierBox = h("div"), kindBox = h("div");
  const save = h("button", { class: "btn primary" }, place ? "Save" : "Add");
  const form = h("form", { class: "form" },
    h("div", { class: "two" }, place ? h("label", null, "Type", h("b", { style: { display: "block", padding: "9px 0" } }, label(place.kind)))
      : field("kind", "Type", { value: isFish(sp) ? "pond" : "shed", options: Object.keys(state.meta.location_kinds).map((k) => [k, `${KIND_ICON[k] || ""} ${label(k)}`]) }),
      field("name", "Name (optional)", { picks: "place_name", value: place && place.name !== place.code ? place.name : "", placeholder: "e.g. Cow shed, Nursery pond" })),
    h("div", { class: "two" }, kindBox, wayBox), tierBox,
    h("div", { class: "two" }, field("length", `Length (${u})`, { picks: "length", value: was.length, inputmode: "decimal" }), field("width", `Width (${u})`, { picks: "length", value: was.width, inputmode: "decimal" })),
    h("div", { class: "two" }, field("yard", `Open yard beside it (${su})`, { picks: "area", value: was.yard, inputmode: "decimal" }), field("capacity", "Your own limit (optional)", { picks: "count", type: "number", min: 1, value: place?.capacity ?? "", hint: "Leave empty to use what fits its size." })),
    says,
    h("div", { class: "two" }, place ? null : field("cost", `What it cost to build (${c}, optional)`, { picks: "money", inputmode: "decimal" }), field("built_on", "Built on (optional)", { type: "date", max: today(), value: place?.built_on || "" })),
    err, h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), save));
  kindBox.append(field("species_id", "Which animal is it for?", { value: place?.species_id ?? sp, options: [["", "Any animal"], ...kinds.map((k) => [k, `${species(k).icon} ${species(k).name}`])] }));
  const drawWays = () => {
    const ways = waysFor(guide, form.elements.species_id.value);
    clear(wayBox).append(ways.length > 1 ? field("system", "How are they kept?", { value: place?.system, options: ways.map((w) => [w.id, w.name]) }) : h("span"));
  };
  const drawTiers = () => { // only for animals kept in cages
    const x = read(), w = x.way?.cage_m2 ? x.way : null, key = w ? w.species + w.id : "";
    if (tierBox.dataset.way === key) return;
    tierBox.dataset.way = key;
    clear(tierBox).append(w ? field("tiers", "Cages one above another", { value: String(place?.tiers || w.tiers), options: Array.from({ length: Math.max(w.max_tiers, place?.tiers || 0) }, (_, i) => [String(i + 1), i ? `${i + 1} tiers` : "1 tier"]) }) : h("span"));
  };
  const read = () => {
    const d = formData(form), kind = place?.kind || d.kind, holds = !NO_ANIMALS.includes(kind);
    const metres = (k, key, by) => place && d[k] === was[k] ? place[key] : num(d[k]) * by; // an untouched size goes back as it came
    const ways = waysFor(guide, d.species_id), way = holds ? ways.find((w) => w.id === d.system) || ways[0] : null;
    return { d, kind, holds, way, length_m: metres("length", "length_m", unit), width_m: metres("width", "width_m", unit), open_m2: holds ? metres("yard", "open_m2", unit * unit) : 0 };
  };
  const tell = () => {
    drawTiers();
    const x = read(), area = x.length_m * x.width_m, tiers = Number(x.d.tiers) || 0;
    says.hidden = !x.way;
    if (!x.way) return;
    const fits = Math.floor(area / (x.way.covered_m2 * (tiers && x.way.tiers ? x.way.tiers / tiers : 1)) + 1e-6), yard = x.way.open_m2 && x.open_m2 ? Math.floor(x.open_m2 / x.way.open_m2 + 1e-6) : 0;
    clear(says).append(area ? h("b", null, `✅ Room for about ${fits.toLocaleString()} ${species(x.way.species).name}`) : h("span", { class: "muted" }, "Enter the length and width to see how many fit."),
      area && x.way.open_m2 ? h("div", { class: "small" }, !yard ? `They also need an open yard of about ${surface(fits * x.way.open_m2, feet)}.` : yard < fits ? `⚠️ The yard has room for only ${yard}.` : "The yard is big enough.") : h("span"), wayGuide(x.way, feet));
  };
  form.addEventListener("input", tell);
  form.addEventListener("change", (e) => { if (e.target.name === "species_id") drawWays(); tell(); });
  drawWays(); tell();
  const m = modal({ title: place ? nameAndCode(place) : "Add a shed, pen or pond", icon: place ? "✏️" : "🏠", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const x = read(), cost = x.d.cost ? toMinor(x.d.cost, c) : 0;
    if (!!x.length_m !== !!x.width_m) { err.textContent = "Give both the length and the width."; return; }
    if (cost === null || Number.isNaN(cost)) { err.textContent = "The cost must be a number."; return; }
    const body = { ...(place || { notes: "" }), kind: x.kind, name: x.d.name.trim(), capacity: x.d.capacity ? Number(x.d.capacity) : null, species_id: x.holds ? x.d.species_id : "", system: x.way?.id || "",
      length_m: x.length_m, width_m: x.width_m, open_m2: x.open_m2, tiers: x.way?.cage_m2 ? Number(x.d.tiers) || 0 : 0, built_on: x.d.built_on };
    try {
      const l = await busy(save, () => place ? api.put(farmPath("/locations/" + place.id), body) : api.post(farmPath("/locations"), { ...body, cost_minor: cost }));
      await refreshFarmData();
      m.close(); toast(place ? "🏠 Changes saved" : `🏠 ${l.code} added`); rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}

// ---------------------------------------------------------------- the planner

let draft = null, asked = null; // what was typed, and the land unit it was typed in: kept when the page is left

export async function plannerPage(el, [id = ""]) {
  const [{ guide }] = await Promise.all([api.get(farmPath("/housing")), loadUnit()]);
  el.append(h("div", { class: "page-head" }, h("div", null, h("h1", null, "📐 Plan a farm"), h("p", { class: "sub" }, "Your land and animals in, a drawn farm out")),
    h("a", { class: "btn", href: "#/planning" }, "All plans")));
  const body = h("div", { class: "stack" });
  el.append(body);
  if (id) { const p = await api.get(farmPath("/farm-plans/" + id)); draft = null; showPlan(body, p, guide, landUnit || "cent"); } else askPlan(body, guide, draft, "");
}

function askPlan(body, guide, from, id) {
  const c = cur(), digits = 10 ** currencyDigits(c), v = from || { animals: [] };
  let unit = asked || landUnit || "cent";
  const kinds = [...new Set(guide.ways.map((w) => w.species))];
  const picked = new Map(v.animals.map((a) => [a.species_id, { count: a.count || "", system: a.system, tiers: a.tiers }]));
  const err = h("p", { class: "error-text" }), rows = h("div", { class: "stack" }), chips = h("div", { class: "chips" });
  const by = () => feetIn(unit) ? FT : 1;
  const show = (x, d) => x ? String(round(x / d, 100)) : "";
  const save = h("button", { class: "btn primary" }, "📐 Show my farm plan");
  const land = landEditor(v.pieces, unit, UNITS, () => keep());
  let fishToo = false; // two dozen kinds of fish stay behind one chip
  const drawRows = () => {
    const fishShown = fishToo || [...picked.keys()].some(isFish);
    clear(chips).append(...kinds.filter((k) => fishShown || !isFish(k)).map((k) => h("button", { type: "button", class: "chip" + (picked.has(k) ? " on" : ""), "aria-pressed": String(picked.has(k)), onclick: () => { picked.has(k) ? picked.delete(k) : picked.set(k, { count: "", system: "" }); drawRows(); keep(); } }, `${species(k).icon} ${species(k).name}`)), fishShown ? "" : h("button", { type: "button", class: "chip", onclick: () => { fishToo = true; drawRows(); } }, "🐟 Fish …"));
    clear(rows).append(...[...picked].map(([k, a]) => {
      const ways = waysFor(guide, k);
      const n = field("n_" + k, `${species(k).icon} ${species(k).name}: how many`, { picks: "count", type: "number", min: 1, value: a.count, placeholder: "As many as fit" });
      n.querySelector("input").addEventListener("input", (e) => { a.count = e.target.value; });
      const w = ways.length > 1 ? field("w_" + k, "How are they kept?", { value: a.system, options: ways.map((x) => [x.id, x.name]) }) : h("span");
      w.querySelector?.("select")?.addEventListener("change", (e) => { a.system = e.target.value; a.tiers = 0; drawRows(); });
      const way = ways.find((x) => x.id === a.system) || ways[0], high = way.max_tiers || 0;
      const up = high ? field("t_" + k, "Cages one above another", { value: String(a.tiers || way.tiers), options: Array.from({ length: high }, (_, i) => [String(i + 1), i ? `${i + 1} high` : "One tier"]) }) : null;
      up?.querySelector("select").addEventListener("change", (e) => { a.tiers = Number(e.target.value); });
      return h("div", { class: "two" }, n, w, up);
    }));
  };
  const form = h("form", { class: "form" },
    h("div", { class: "card" }, h("h2", null, "1 · The land for your animals"),
      h("p", { class: "muted small" }, "Choose its shape and give the sides as you would measure them with a tape. Land in separate places goes in as separate pieces."),
      field("unit", "Measure in", { value: unit, options: Object.entries(UNITS).map(([k, x]) => [k, `${x[0]} and ${feetIn(k) ? "feet" : "metres"}`]) }), land.el, h("div", { style: { height: "14px" } }),
      h("div", { class: "two" }, field("road", "Which side is the road on?", { value: v.road || "south", options: ["north", "east", "south", "west"].map((x) => [x, label(x)]) }),
        h("div", null, h("label", null, h("input", { type: "checkbox", name: "coastal", checked: !!v.coastal }), "🌀 Near the sea"), h("label", null, h("input", { type: "checkbox", name: "wet", checked: !!v.wet }), "🌧️ Water stands in the rains")))),
    h("div", { class: "card" }, h("h2", null, "2 · Which animals do you want?"), h("p", { class: "muted small" }, "Leave a number empty for as many as fit."), chips, h("div", { style: { height: "12px" } }), rows),
    h("div", { class: "card" }, h("h2", null, "3 · Prices near you (optional)"),
      h("div", { class: "two" }, field("rate", `Building a square ${feetIn(unit) ? "foot" : "metre"} of shed (${c})`, { picks: "build_rate", inputmode: "decimal", value: v.build_rate ? show(v.build_rate * by() * by() / digits, 1) : "", hint: "Ask a local builder. Prices differ a lot from place to place." }),
        field("feed", `A kg of feed (${c})`, { picks: "feed_rate", inputmode: "decimal", value: v.feed_rate ? show(v.feed_rate / digits, 1) : "" })),
      field("name", "A name for this plan (optional)", { picks: "plan_name", value: v.name || "" }), err, h("div", { class: "modal-foot" }, save)));
  const read = () => {
    const d = formData(form);
    return { name: d.name, pieces: land.read(), road: d.road, coastal: d.coastal, wet: d.wet,
      build_rate: Math.round((d.rate ? toMinor(d.rate, c) || 0 : 0) / by() / by()), feed_rate: d.feed ? toMinor(d.feed, c) || 0 : 0,
      animals: [...picked].map(([k, a]) => ({ species_id: k, system: a.system, tiers: a.tiers || 0, count: Number(a.count) || 0 })) };
  };
  const keep = () => { if (!id) { draft = read(); asked = unit; } };
  form.addEventListener("input", keep);
  form.addEventListener("change", (e) => {
    if (e.target.name === "unit") { unit = e.target.value; land.setUnit(unit); }
    keep();
  });
  drawRows();
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const input = read();
    if (!input.animals.length || !land.ready()) { err.textContent = "Give the sides of the land and choose at least one animal."; return; }
    try {
      asked = unit;
      const p = await busy(save, () => id ? api.post(farmPath("/farm-plans"), { id, input }) : api.post(farmPath("/farm-plans/preview"), input));
      showPlan(body, p, guide, unit); window.scrollTo({ top: 0 });
    } catch (ex) { err.textContent = ex.message; }
  });
  clear(body).append(form);
}

function showPlan(body, p, guide, unit) {
  const feet = feetIn(unit), c = cur(), t = p.totals, land = (m2) => `${round(m2 / UNITS[unit][1], 100).toLocaleString()} ${UNITS[unit][0]}`;
  const places = p.blocks.filter((b) => b.kind === "shed" || b.kind === "pond").length;
  const keepPlan = async () => p.id ? p : api.post(farmPath("/farm-plans"), { input: p.input });
  const save = h("button", { class: "btn", onclick: async () => { try { const s = await busy(save, keepPlan); draft = null; toast("💾 Plan saved"); go("planner/" + s.id); } catch (ex) { toast(ex.message, "bad"); } } }, "💾 Save this plan");
  const build = async () => {
    if (!(await confirmBox("Add these sheds to your farm?", `${places} place${places === 1 ? " is" : "s are"} added with their sizes, so the app can count who lives there. Do this when you build them. You can change each one later.`, "Yes, add them"))) return;
    try { const s = await keepPlan(); await api.post(farmPath(`/farm-plans/${s.id}/build`), {}); draft = null; await refreshFarmData(); toast("🏠 Sheds added"); go("housing"); } catch (ex) { toast(ex.message, "bad"); }
  };
  const drop = async () => {
    if (!(await confirmBox("Remove this plan?", "Sheds already added from it stay on your farm.", "Yes, remove it"))) return;
    try { await api.del(farmPath("/farm-plans/" + p.id)); toast("Plan removed"); go("planning"); } catch (ex) { toast(ex.message, "bad"); }
  };
  const advice = (title, list, ordered) => list.length ? h("div", { class: "card" }, h("h2", null, title), h("div", { class: "list" }, list.map((x, i) => h("div", { class: "item" }, h("span", { class: "ico" }, ordered ? String(i + 1) : x.icon),
    h("div", { class: "main-text" }, h("div", { class: "title" }, x.title), h("div", { class: "small muted" }, x.detail || "")))))) : null;
  const day = (v) => `${v} a day`;
  const parts = [
    h("div", { class: "card" }, h("h2", null, p.input.name || "Your farm plan"),
      p.fits ? null : h("p", { class: "error-text" }, `⚠️ Not everything you asked for fits. ${cutWords(p)}`, p.needs_m2 ? ` For all of it you would need about ${p.needs_m2 / UNITS[unit][1] > 20 ? Math.ceil(p.needs_m2 / UNITS[unit][1]).toLocaleString() + " " + UNITS[unit][0] : land(p.needs_m2)}; you have ${land(t.site_m2)}.` : ""),
      p.instead?.length ? h("div", { class: "row", style: { flexWrap: "wrap", margin: "0 0 12px" } }, h("span", null, "💡 Everything fits if you keep them another way: ", h("b", null, p.instead.map((x) => `${x.name}: ${x.system_name}${x.tiers ? `, ${x.tiers} high` : ""}`).join("; "))),
        h("button", { class: "btn", onclick: async (e) => {
          const input = { ...p.input, animals: p.input.animals.map((a) => { const x = p.instead.find((y) => y.species_id === a.species_id); return x ? { ...a, purpose: "", system: x.system, tiers: x.tiers || 0 } : a; }) };
          try {
            const q = await busy(e.currentTarget, () => p.id ? api.post(farmPath("/farm-plans"), { id: p.id, input }) : api.post(farmPath("/farm-plans/preview"), input));
            if (!p.id) draft = input;
            showPlan(body, q, guide, unit); window.scrollTo({ top: 0 });
          } catch (ex) { toast(ex.message, "bad"); }
        } }, "Plan it that way")) : null,
      ...p.pieces.flatMap((x, i) => [p.pieces.length > 1 ? h("h3", null, `Piece ${i + 1} · ${land(x.area_m2)}`) : null, blueprint(p, i, feet)]),
      p.assumed ? h("p", { class: "faint small" }, "Some of the land's shape is a guess. Give all its sides for a better plan.") : null,
      h("div", { class: "row", style: { flexWrap: "wrap", marginTop: "12px" } },
        isManager() && !p.built_at && places ? h("button", { class: "btn primary", onclick: build }, "🏠 Add these sheds to my farm") : null,
        isManager() && !p.id ? save : null,
        p.built_at ? h("span", { class: "chip" }, "✅ The sheds of this plan are on your farm") : h("button", { class: "btn", onclick: () => askPlan(body, guide, p.input, p.id) }, "✏️ Change my answers"),
        isManager() && p.id ? h("button", { class: "btn danger", onclick: drop }, "🗑️ Remove this plan") : null)),
    looks(p, feet),
    h("div", { class: "grid cols-2" },
      h("div", { class: "card" }, h("h2", null, "What is where"), h("div", { class: "list" }, p.blocks.map((b) => h("div", { class: "item" }, h("b", { style: { minWidth: "1.6em" } }, String(b.number)), h("span", { class: "ico" }, b.icon),
        h("div", { class: "main-text" }, h("div", { class: "title" }, blockName(b) + (p.pieces.length > 1 ? ` · piece ${b.piece + 1}` : "") + (b.count ? ` · ${b.count.toLocaleString()}` : "")),
          h("div", { class: "meta" }, size(b.length_m, b.width_m, feet) + (b.yard_m ? ` + yard ${size(b.length_m, b.yard_m, feet)}` : "") + (b.kind === "shed" ? ` · ${len(b.height_m, feet)} ${feet ? "ft" : "m"} high` : "") + (b.tiers ? ` · ${b.rows} row${b.rows === 1 ? "" : "s"} of cages, ${b.tiers} high${b.width_m > 1.5 ? `, paths ${feet ? "3 ft" : "0.9 m"} wide` : ", reached from outside"}` : ""))))))),
      h("div", { class: "card" }, h("h2", null, "🧮 The whole farm"), h("div", { class: "grid cols-3" },
        fact("Land", land(t.site_m2)), t.roofed_m2 ? fact("Under a roof", surface(t.roofed_m2, feet)) : null, t.open_m2 ? fact("Open yards", surface(t.open_m2, feet)) : null, t.pond_m2 ? fact("Ponds", surface(t.pond_m2, feet)) : null,
        fact("Feed a month", kg(t.feed_kg_month)), t.feed_cost_month ? fact("Feed cost a month", "about " + money(t.feed_cost_month, c)) : null, t.fodder_land_m2 ? fact("Extra land to grow green fodder", land(t.fodder_land_m2)) : null,
        t.water_l_day ? fact("Water a day", `${t.water_l_day.toLocaleString()} L`) : null, t.water_l_day ? fact("Water tank for two days", `${t.tank_l.toLocaleString()} L`) : null, t.workers ? fact("People to look after them", String(t.workers)) : null, t.build_minor ? fact("Building the sheds", "about " + money(t.build_minor, c)) : null),
        h("p", { class: "faint small" }, t.build_minor ? "Only the roofed parts, at the price you gave. Fences, ponds, wells, power and the animals are extra." : "Give a local building price to see what the sheds would cost."))),
    h("div", { class: "grid cols-2" }, p.animals.map((a) => !a.count ? h("div", { class: "card" }, h("h2", null, `${a.icon} ${a.name}`), h("p", { class: "error-text" }, "No room left. The others use all the land: ask for fewer of them, or give more land.")) : h("div", { class: "card" }, h("h2", null, `${a.icon} ${a.name}`), h("p", null, h("b", { style: { fontSize: "1.3rem" } }, `${a.count.toLocaleString()} fit here`), a.asked > a.count ? h("span", { class: "error-text" }, ` · you asked for ${a.asked.toLocaleString()}`) : null),
      h("div", { class: "grid cols-3" }, fact("Kept in", a.system_name + (a.tiers ? `, ${a.tiers} high` : "")), fact(a.water ? "Ponds" : "Sheds", String(a.sheds)), a.roam_m2 ? fact("Open ground to run on", `${surface(a.roam_m2, feet)} each`) : null, a.pens > a.sheds ? fact("Groups to split them into", String(a.pens)) : null,
        a.feed_kg_day ? fact("Feed", day(kg(a.feed_kg_day))) : null, a.cycle_days ? fact(`Feed until they are sold (${nDays(a.cycle_days)})`, kg(a.cycle_feed_kg)) : null, a.green_kg_day ? fact("Green fodder", day(kg(a.green_kg_day))) : null, a.dry_kg_day ? fact("Dry fodder", day(kg(a.dry_kg_day))) : null,
        a.water_l_day ? fact("Drinking and washing water", day(`${a.water_l_day.toLocaleString()} L`)) : null, a.manure_kg_day ? fact("Manure", day(kg(a.manure_kg_day))) : null, a.first_income ? fact("First income", a.first_income) : null),
      h("p", { class: "muted small" }, a.note)))),
    h("div", { class: "grid cols-2" }, h("div", { class: "stack" }, advice("🧭 Direction and building", p.direction), advice("↔️ Distances to keep", p.keep)), advice("✅ What to do first", p.steps, true)),
    h("p", { class: "faint small" }, p.note, " ", p.sources.filter((x) => /^https:/.test(x)).flatMap((x, i) => [i ? ", " : "Sources: ", h("a", { href: x, target: "_blank", rel: "noopener" }, new URL(x).hostname)]))];
  clear(body).append(...parts);
}

// cutWords says which animals were cut and to how many.
const cutWords = (p) => p.animals.filter((a) => a.asked > a.count).map((a) => `${a.name}: room for ${a.count.toLocaleString()} of the ${a.asked.toLocaleString()} you asked for.`).join(" ");

// looks shows the farm in three dimensions and, when the farmer has a photo, on their own land.
function looks(p, feet) {
  let i = 0;
  const body = h("div", { class: "stack" }), chips = h("div", { class: "tabs list-tabs", role: "tablist", hidden: p.pieces.length < 2 });
  const draw = () => {
    clear(chips).append(...(p.pieces.length > 1 ? p.pieces.map((x, n) => h("button", { type: "button", role: "tab", class: n === i ? "on" : "", "aria-selected": String(n === i), onclick: () => { i = n; draw(); } }, `Piece ${n + 1}`)) : []));
    clear(body).append(h("div", { class: "card" }, h("h2", null, "🧊 How it will look"), farm3d(p, i)), h("div", { class: "card" }, h("h2", null, "📷 See it on your own land"), farmPhoto(p, i, feet)));
  };
  draw();
  return h("div", { class: "stack" }, chips, body);
}
