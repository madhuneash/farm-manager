// Apiary: beehives, one colony in each box. Each hive keeps its colony and queen age, inspections,
// honey and wax harvests, feeding, treatments (which lock the honey for a while), new queens, splits,
// moves and losses. The apiary page adds up honey per box per year and the money.

import { api, newId, postQueued } from "../api.js";
import { h, modal, field, formData, busy, toast, today, fmtDate, relDays, empty, label, money, toMinor, age, callName, nameAndCode, sections, listTabs, filled, useful } from "../ui.js";
import { farmPath, isManager, cur } from "../state.js";
import { notesCard } from "./notes.js";
import { writtenCard } from "./written.js";
import { helpCard, helpLink } from "./help.js";
import { rerender, go } from "../app.js";
import { correctable, holdHint } from "./correct.js";

const LOG = {
  inspection: ["🔍", "Inspection"], harvest: ["🍯", "Harvest"], feed: ["🥣", "Feeding"], treatment: ["💊", "Treatment"],
  queen: ["👑", "New queen"], swarm: ["🌪️", "Swarm"], move: ["🚚", "Moved"], loss: ["⚰️", "Colony lost"], note: ["📝", "Note"], split: ["✂️", "Split"],
};
const STATUS = { active: "🟢 Active", queenless: "🔴 Queenless", weak: "🟠 Weak", dead: "⚫ Dead", absconded: "💨 Absconded", merged: "🔗 Merged", sold: "🏷️ Sold", gone: "— Gone" };
const STRENGTH = [["strong", "💪 Strong"], ["medium", "👍 Medium"], ["weak", "😟 Weak"]];
const TEMPER = [["calm", "😌 Calm"], ["nervous", "😬 Nervous"], ["aggressive", "😠 Aggressive"]];
const QUEEN_SOURCES = [["", "—"], ["reared", "Reared on the farm"], ["bought", "Bought"], ["natural", "The bees raised her"], ["swarm", "Came with a swarm"]];
const COLONY_SOURCES = [["", "—"], ["swarm", "Caught swarm"], ["split", "Split from a hive"], ["nucleus", "Nucleus colony (nuc)"], ["bought", "Bought colony"], ["wild", "From the wild (cut-out)"]];

const yes = (v) => v === "yes" ? true : v === "no" ? false : undefined;
const kg = (v) => `${Number(v || 0).toLocaleString(undefined, { maximumFractionDigits: 1 })} kg`;

export async function apiaryPage(el) {
  const data = await api.get(farmPath("/apiary"));
  const a = data.apiary;
  const year = String(new Date().getFullYear());
  a.years ||= [];
  const thisYear = a.years.find((y) => y.year === year);
  el.append(h("div", { class: "page-head" },
    h("div", null, h("h1", null, "🐝 Apiary"), h("p", { class: "sub" }, "Beehives, queens, inspections and honey")),
    h("div", { class: "row" }, helpLink("species", "bees", "Bees"), isManager() ? h("button", { class: "btn primary", onclick: () => hiveModal(null, a) }, "＋ Add a hive") : null)));

  if (!a.hives.length) {
    el.append(h("div", { class: "card" }, empty("🐝", "No hives yet. Add each box with its colony to track queens, inspections and honey.")));
    el.append(beeGuide(a));
    return;
  }
  el.append(h("div", { class: "stats stagger" },
    stat("🐝", String(a.kept), "Colonies", [a.queenless ? `${a.queenless} queenless` : null, a.weak ? `${a.weak} weak` : null].filter(Boolean).join(", ") || "all queenright"),
    stat("🍯", kg(thisYear?.honey_kg), `Honey in ${year}`, `${kg(a.honey_kg_total)} in all`),
    stat("📦", kg(thisYear?.kg_per_box), "Per box this year", thisYear ? `${thisYear.boxes} box${thisYear.boxes === 1 ? "" : "es"} harvested` : "no harvest yet"),
    data.can_see_money ? stat("💰", money(a.profit_minor, cur()), "Profit so far", `after ${money(a.setup_minor, cur())} invested`) : null));

  const kept = a.hives.filter((x) => x.kept), rows = (l) => h("div", { class: "list" }, l.map(hiveRow));
  const parts = filled([["kept", "All", kept], ["look", "Needs a look", kept.filter((x) => ["weak", "queenless"].includes(x.status) || x.swarm_risk || (x.next_inspection && x.next_inspection <= today()))], ["past", "Past hives", a.hives.filter((x) => !x.kept)]]);
  const list = useful(parts) ? listTabs("hives", parts, rows) : rows(a.hives);
  el.append(h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, "🏠 Hives"), list));

  const grid = h("div", { class: "grid cols-2", style: { marginTop: "16px" } });
  grid.append(h("div", { class: "card" }, h("h2", null, "📅 Honey by year"),
    a.years.length ? h("table", { class: "table" },
      h("thead", null, h("tr", null, h("th", null, "Year"), h("th", null, "Honey"), h("th", null, "Boxes"), h("th", null, "Per box"), data.can_see_money ? h("th", null, "Income") : null)),
      h("tbody", null, a.years.map((y) => h("tr", null, h("td", null, y.year), h("td", null, kg(y.honey_kg)), h("td", null, String(y.boxes)), h("td", null, kg(y.kg_per_box)),
        data.can_see_money ? h("td", null, money(y.income_minor, cur())) : null)))) : h("p", { class: "muted" }, "Log a harvest on a hive to see honey per box.")));
  if (data.can_see_money) {
    grid.append(h("div", { class: "card" }, h("h2", null, "💰 Money"),
      h("div", { class: "facts" },
        fact("Invested", money(a.setup_minor, cur())), fact("Running costs", money(a.running_minor, cur())),
        fact("Income", money(a.income_minor, cur())), fact("Profit", money(a.profit_minor, cur()))),
      h("p", { class: "faint small", style: { marginTop: "10px" } }, "Boxes, colonies and equipment count as the investment. Add them on the Money page, for one hive or for the whole apiary. Honey sold, feed and treatments logged on a hive are added for you."),
      h("a", { class: "btn small", href: "#/money" }, "💰 Open Money")));
  }
  el.append(grid, beeGuide(a));
}

function stat(ico, value, lbl, meta) {
  return h("div", { class: "stat" }, h("span", { class: "big-ico" }, ico), h("div", { class: "num", style: { fontSize: "1.35rem" } }, value), h("div", { class: "lbl" }, lbl), h("div", { class: "meta" }, meta || ""));
}

function fact(k, v) { return h("div", { class: "fact" }, h("div", { class: "k" }, k), h("div", { class: "v" }, v ?? "—")); }

function hiveRow(x) {
  const bits = [x.bee_name, x.site, x.queen_born_on ? `queen ${age(x.queen_born_on)}` : null].filter(Boolean).join(" · ");
  const next = x.kept && x.next_inspection ? `Inspect ${relDays(x.next_inspection)}` : null;
  const warn = [x.swarm_risk ? "⚠️ swarm risk" : null, x.harvest_lock_till ? `🔒 no honey until ${fmtDate(x.harvest_lock_till)}` : null].filter(Boolean).join(" · ");
  return h("a", { class: "item" + (x.kept ? "" : " faint"), href: `#/hive/${x.id}` },
    h("span", { class: "ico" }, x.bee_icon || "🐝"),
    h("div", { class: "main-text" },
      h("div", { class: "title" }, `${nameAndCode(x)}`),
      h("div", { class: "meta" }, bits),
      warn ? h("div", { class: "small warn-text" }, warn) : null),
    h("div", { class: "right small" }, STATUS[x.status] || x.status, next ? h("div", { class: "faint" }, next) : null));
}

function beeGuide(a) {
  return h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, "📖 Bee guide"),
    h("div", { class: "list" }, a.bees.filter((b) => b.id !== "other").map((b) => h("div", { class: "item" }, h("span", { class: "ico" }, b.icon),
      h("div", { class: "main-text" },
        h("div", { class: "title" }, b.name, " ", h("i", { class: "faint" }, b.scientific)),
        h("div", { class: "meta" }, [`${b.honey_kg_year[0]}–${b.honey_kg_year[1]} kg honey a year per colony`, `inspect every ${b.inspect_days[0]}–${b.inspect_days[1]} days in flowering season`,
          b.requeen_months ? `new queen every ${b.requeen_months} months` : null].filter(Boolean).join(" · ")),
        b.notes ? h("div", { class: "small" }, b.notes) : null,
        b.watch?.length ? h("div", { class: "faint small" }, "Watch for: ", b.watch.join(", ")) : null)))),
    h("p", { class: "faint small", style: { marginTop: "10px" } }, a.note, " Sources: ",
      a.sources.flatMap((s, i) => [i ? ", " : "", h("a", { href: s.url, target: "_blank", rel: "noopener" }, s.title)])));
}

// ---------- One hive ----------

export async function hiveProfile(el, id) {
  const [data, ap] = await Promise.all([api.get(farmPath(`/hives/${id}`)), api.get(farmPath("/apiary"))]);
  const x = data.hive, a = ap.apiary;
  el.append(h("div", { class: "page-head" },
    h("div", null, h("a", { href: "#/apiary", class: "small" }, "← Apiary"),
      h("h1", null, `${x.bee_icon || "🐝"} ${nameAndCode(x)}`),
      h("p", { class: "sub" }, [x.bee_name, a.boxes[x.box_type], x.site, STATUS[x.status]].filter(Boolean).join(" · "))),
    x.kept ? h("div", { class: "row" },
      h("button", { class: "btn primary", onclick: () => logModal(x, "inspection") }, "🔍 Inspect"),
      h("button", { class: "btn", onclick: () => logModal(x, "harvest") }, "🍯 Harvest"),
      h("button", { class: "btn", onclick: () => logModal(x, "feed") }, "📝 Log"),
      isManager() ? h("button", { class: "btn", onclick: () => splitModal(x) }, "✂️ Split") : null,
      isManager() ? h("button", { class: "btn", onclick: () => hiveModal(x, a) }, "✏️ Edit") : null)
      : isManager() ? h("div", { class: "row" }, h("button", { class: "btn", onclick: () => hiveModal(x, a) }, "✏️ Edit")) : null));

  const warn = [];
  if (x.status === "queenless") warn.push("🔴 No queen: give a queen or a frame with eggs, or join this colony to another hive.");
  if (x.swarm_risk) warn.push("⚠️ Queen cells at the last inspection: the colony may swarm. Give it more room, or split it.");
  if (x.harvest_lock_till) warn.push(`🔒 Treated: don't take honey until after ${fmtDate(x.harvest_lock_till)}.`);
  if (warn.length) el.append(h("div", { class: "card warn-card" }, warn.map((w) => h("p", null, w))));
  const subject = { type: "hive", id: x.id, label: nameAndCode(x) };
  const years = Object.keys(x.honey_kg_by_year || {}).sort().reverse();
  el.append(sections([["colony", "Colony",
    h("div", { class: "card" }, h("h2", null, "📋 Colony"),
      h("div", { class: "facts" },
        fact("Colony age", x.colony_started_on ? age(x.colony_started_on) : "—"),
        fact("Started from", label(x.colony_source) || "—"),
        fact("Queen age", x.queen_born_on ? age(x.queen_born_on) : "not known"),
        fact("Queen", [label(x.queen_source), x.queen_mark ? `marked ${x.queen_mark}` : null].filter(Boolean).join(", ") || "—"),
        fact("New queen due", x.requeen_due ? fmtDate(x.requeen_due) : "—"),
        fact("Strength", x.strength ? label(x.strength) : "not inspected"),
        fact("Last inspection", x.last_inspection ? fmtDate(x.last_inspection) : "—"),
        fact("Next inspection", x.next_inspection ? relDays(x.next_inspection) : "—"),
        fact("Boxes", `${x.frames || 0} frames · ${x.supers || 0} super${x.supers === 1 ? "" : "s"}`),
        x.parent_code ? fact("Split from", x.parent_code) : null),
      x.notes ? h("p", { class: "small", style: { marginTop: "10px" } }, x.notes) : null), x.kept ? helpCard("hive", x.id, nameAndCode(x)) : null],
    ["harvests", "Harvests", h("div", { class: "card" }, h("h2", null, "🍯 Harvests"),
      years.length ? h("div", { class: "facts" }, years.map((y) => fact(y, kg(x.honey_kg_by_year[y])))) : h("p", { class: "muted" }, "No honey taken yet."),
      h("p", { class: "faint small", style: { marginTop: "10px" } }, `${kg(x.honey_kg_total)} honey and ${kg(x.wax_kg_total)} wax in all.`))],
    ["record", "Record", historyCard(data.logs)], ["notes", "Notes", x.kept ? notesCard(subject) : null, writtenCard(subject)]]));
}

function historyCard(logs) {
  const detail = (l) => {
    const d = l.data || {};
    const bits = [];
    if (l.type === "inspection") {
      if (d.queen_seen !== undefined) bits.push(d.queen_seen ? "queen seen" : "queen not seen");
      if (d.eggs_seen !== undefined) bits.push(d.eggs_seen ? "eggs seen" : "no eggs");
      if (d.brood_frames) bits.push(`${d.brood_frames} brood frames`);
      if (d.honey_frames) bits.push(`${d.honey_frames} honey frames`);
      if (d.strength) bits.push(label(d.strength));
      if (d.temper) bits.push(label(d.temper));
      if (d.queen_cells) bits.push(`${d.queen_cells} queen cells`);
      if (d.pests) bits.push(`pests: ${d.pests}`);
      if (d.disease) bits.push(`disease: ${d.disease}`);
    }
    if (l.type === "harvest") for (const [k, u] of [["honey_kg", "kg honey"], ["wax_kg", "kg wax"], ["pollen_kg", "kg pollen"], ["propolis_g", "g propolis"]]) if (d[k]) bits.push(`${d[k]} ${u}`);
    if (l.type === "feed") bits.push([d.feed_type, d.qty_kg ? `${d.qty_kg} kg` : null].filter(Boolean).join(", "));
    if (l.type === "treatment") bits.push([d.product, d.withdrawal_days ? `no honey for ${d.withdrawal_days} days` : null].filter(Boolean).join(", "));
    if (l.type === "queen") bits.push([label(d.source), d.mark ? `marked ${d.mark}` : null].filter(Boolean).join(", "));
    if (l.type === "move") bits.push(`to ${d.site}`);
    if (l.type === "loss") bits.push(label(d.status || "dead"));
    if (l.type === "split") bits.push(`with ${d.other_hive_code}`);
    if (d.price_minor) bits.push(`sold for ${money(d.price_minor, cur())}`);
    if (d.cost_minor) bits.push(`cost ${money(d.cost_minor, cur())}`);
    return bits.filter(Boolean).join(" · ");
  };
  return h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, "🕘 Hive record"),
    logs.length ? h("div", { class: "timeline" }, holdHint(), logs.slice(0, 60).map((l) =>
      correctable(h("div", { class: "tl" + (l.voided_at ? " voided" : ""), "data-ico": (LOG[l.type] || LOG.note)[0] },
        h("div", { class: "what" }, (LOG[l.type] || LOG.note)[1]),
        detail(l) ? h("div", { class: "detail" }, detail(l)) : null,
        l.notes ? h("div", { class: "detail" }, l.notes) : null,
        h("div", { class: "by" }, `${fmtDate(l.date)} · ${l.created_by_name}`, l.voided_at ? ` · void: ${l.void_reason}` : "")), "hive", l, `${(LOG[l.type] || LOG.note)[1]} · ${fmtDate(l.date)}`))) : empty("🔍", "Nothing logged yet. Tap 🔍 Inspect after each look inside."));
}

// ---------- Forms ----------

export function hiveModal(existing, a) {
  const x = existing || {};
  const err = h("p", { class: "error-text" });
  const form = h("form", { class: "form" },
    h("div", { class: "two" },
      field("name", "Name (optional)", { picks: "hive_name", value: x.name, placeholder: "e.g. Mango tree hive" }),
      field("site", "Where it stands", { picks: "site", value: x.site, placeholder: "e.g. Orchard, north fence" })),
    h("div", { class: "two" },
      field("bee", "Kind of bee", { options: a.bees.map((b) => [b.id, `${b.icon} ${b.name}`]), value: x.bee || "apis_cerana" }),
      field("box_type", "Box", { options: [["", "—"], ...Object.entries(a.boxes)], value: x.box_type })),
    h("div", { class: "two" },
      field("colony_started_on", "Colony hived on", { type: "date", value: x.colony_started_on || "", max: today(), hint: "Gives the colony's age" }),
      field("colony_source", "Colony came from", { options: COLONY_SOURCES, value: x.colony_source })),
    h("div", { class: "two" },
      field("queen_born_on", "Queen born or introduced", { type: "date", value: x.queen_born_on || "", max: today(), hint: "Gives the queen's age" }),
      field("queen_source", "Queen", { options: QUEEN_SOURCES, value: x.queen_source })),
    h("div", { class: "two" },
      field("queen_mark", "Queen mark (paint colour)", { picks: "queen_mark", value: x.queen_mark, placeholder: "e.g. white" }),
      existing ? field("status", "Status", { options: Object.entries(STATUS), value: x.status }) : h("div")),
    h("div", { class: "two" },
      field("frames", "Frames", { picks: "frames", type: "number", min: 0, max: 40, value: x.frames ?? 8 }),
      field("supers", "Supers (honey boxes on top)", { picks: "supers", type: "number", min: 0, max: 10, value: x.supers ?? 0 })),
    field("notes", "Notes", { type: "textarea", value: x.notes }),
    err,
    h("div", { class: "modal-foot" }, h("button", { class: "btn primary", type: "submit" }, existing ? "Save" : "Add hive")));
  const m = modal({ title: existing ? `Edit ${callName(x)}` : "Add a hive", icon: "🐝", body: form, wide: true });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    const body = { ...d, frames: Number(d.frames || 0), supers: Number(d.supers || 0), colony_started_on: d.colony_started_on || null, queen_born_on: d.queen_born_on || null };
    if (!existing) delete body.status;
    try {
      const saved = await busy(form.querySelector("button[type=submit]"), () => existing ? api.put(farmPath(`/hives/${x.id}`), body) : api.post(farmPath("/hives"), body));
      m.close();
      toast(existing ? "✅ Saved" : `✅ ${saved.code} added`);
      if (existing) rerender(); else go(`hive/${saved.id}`);
    } catch (ex) { err.textContent = ex.message; }
  });
}

function splitModal(x) {
  const err = h("p", { class: "error-text" });
  const form = h("form", { class: "form" },
    h("p", { class: "small" }, `Frames of brood and bees from ${x.code} go into a new box. Without a queen the new colony is marked queenless until the bees raise one or you give it one.`),
    field("name", "Name of the new hive (optional)", { picks: "hive_name" }),
    field("site", "Where it stands", { picks: "site", value: x.site }),
    field("date", "When", { type: "date", value: today(), max: today() }),
    field("queen_born_on", "Queen given on (leave empty if none)", { type: "date", max: today() }),
    err,
    h("div", { class: "modal-foot" }, h("button", { class: "btn primary", type: "submit" }, "Make the split")));
  const m = modal({ title: `Split ${callName(x)}`, icon: "✂️", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    try {
      const child = await busy(form.querySelector("button[type=submit]"), () => api.post(farmPath(`/hives/${x.id}/split`),
        { name: d.name, site: d.site, date: d.date, queen_born_on: d.queen_born_on || null, queen_source: d.queen_born_on ? "bought" : "" }));
      m.close();
      toast(`✅ ${child.code} made from ${x.code}`);
      go(`hive/${child.id}`);
    } catch (ex) { err.textContent = ex.message; }
  });
}

export function logModal(x, type = "inspection") {
  const err = h("p", { class: "error-text" });
  const extra = h("div");
  const typeSel = field("type", "What", { options: Object.entries(LOG).filter(([k]) => k !== "split").map(([k, [i, l]]) => [k, `${i} ${l}`]), value: type });
  const HIVE_PICKS = { brood_frames: "frames0", honey_frames: "frames0", queen_cells: "count0", varroa: "count0", honey_kg: "kg_day", wax_kg: "kg_day", pollen_kg: "kg_day", propolis_g: "weight_g", price: "price", cost: "money", qty_kg: "kg_day", withdrawal_days: "days0" };
  const yn = (name, lbl) => field(name, lbl, { options: [["", "—"], ["yes", "Yes"], ["no", "No"]] });
  const num = (name, lbl, opts = {}) => field(name, lbl, { picks: HIVE_PICKS[name], inputmode: "decimal", ...opts });
  const draw = () => {
    extra.replaceChildren();
    const t = typeSel.querySelector("select").value;
    if (t === "inspection") extra.append(
      h("div", { class: "two" }, yn("queen_seen", "Queen seen?"), yn("eggs_seen", "Eggs seen?")),
      h("div", { class: "two" }, num("brood_frames", "Frames with brood"), num("honey_frames", "Frames with honey")),
      h("div", { class: "two" }, field("strength", "Strength", { options: [["", "—"], ...STRENGTH] }), field("temper", "Temper", { options: [["", "—"], ...TEMPER] })),
      h("div", { class: "two" }, num("queen_cells", "Queen cells seen", { hint: "Any means the colony may swarm" }), num("varroa", "Mites counted (if checked)")),
      h("div", { class: "two" }, field("pests", "Pests seen", { picks: "bee_pests", placeholder: "e.g. wax moth, ants, hornets" }), field("disease", "Signs of disease", { picks: "bee_disease", placeholder: "e.g. sacbrood" })));
    if (t === "harvest") extra.append(
      h("div", { class: "two" }, num("honey_kg", "Honey (kg)"), num("wax_kg", "Wax (kg)")),
      h("div", { class: "two" }, num("pollen_kg", "Pollen (kg)"), num("propolis_g", "Propolis (g)")),
      isManager() ? num("price", `Sold for (${cur()}, optional)`, { hint: "Adds the income for this hive" }) : null);
    if (t === "feed") extra.append(
      h("div", { class: "two" }, field("feed_type", "Feed", { options: [["sugar syrup", "Sugar syrup"], ["pollen patty", "Pollen patty"], ["candy", "Sugar candy"], ["other", "Other"]] }), num("qty_kg", "Amount (kg or litres)")),
      isManager() ? num("cost", `Cost (${cur()}, optional)`) : null);
    if (t === "treatment") extra.append(
      h("div", { class: "two" }, field("product", "Treatment", { picks: "bee_treatment", placeholder: "e.g. formic acid, oxalic acid", required: true }), num("withdrawal_days", "Days before honey can be taken", { hint: "From the label; locks harvests until then" })),
      isManager() ? num("cost", `Cost (${cur()}, optional)`) : null);
    if (t === "queen") extra.append(
      h("div", { class: "two" }, field("born_on", "Born or introduced on", { type: "date", value: today(), max: today() }), field("source", "Queen", { options: QUEEN_SOURCES.slice(1) })),
      h("div", { class: "two" }, field("mark", "Mark (paint colour)", { picks: "queen_mark" }), isManager() ? num("cost", `Cost (${cur()}, optional)`) : h("div")));
    if (t === "move") extra.append(field("site", "New site", { picks: "site", required: true, value: x.site }));
    if (t === "loss") extra.append(
      field("status", "What happened", { options: [["dead", "⚫ Died"], ["absconded", "💨 Absconded (flew away)"], ["merged", "🔗 Joined to another hive"], ["sold", "🏷️ Sold"], ["gone", "— Other"]] }),
      isManager() ? num("price", `Sold for (${cur()}, if sold)`) : null);
  };
  typeSel.querySelector("select").addEventListener("change", draw);
  draw();
  const form = h("form", { class: "form" }, typeSel, field("date", "When", { type: "date", value: today(), max: today() }), extra,
    field("notes", "Notes", { type: "textarea" }), err,
    h("div", { class: "modal-foot" }, h("button", { class: "btn primary", type: "submit" }, "Save")));
  const m = modal({ title: `${callName(x)}: log`, icon: "🐝", body: form, wide: true });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    const data = {};
    for (const k of ["brood_frames", "honey_frames", "queen_cells", "varroa", "honey_kg", "wax_kg", "pollen_kg", "propolis_g", "qty_kg", "withdrawal_days"]) {
      if (d[k] === undefined || d[k] === "") continue;
      const n = Number(d[k]);
      if (!Number.isFinite(n) || n < 0) { err.textContent = `${label(k)} must be a number`; return; }
      data[k] = n;
    }
    for (const k of ["queen_seen", "eggs_seen"]) if (yes(d[k]) !== undefined) data[k] = yes(d[k]);
    for (const k of ["strength", "temper", "pests", "disease", "feed_type", "product", "born_on", "source", "mark", "site", "status"]) if (d[k]) data[k] = d[k];
    for (const [k, out] of [["price", "price_minor"], ["cost", "cost_minor"]]) {
      if (!d[k]) continue;
      const v = toMinor(d[k], cur());
      if (v === null) { err.textContent = "Amounts must be numbers"; return; }
      if (v) data[out] = v;
    }
    try {
      const r = await busy(form.querySelector("button[type=submit]"), () => postQueued(farmPath(`/hives/${x.id}/logs`), { id: newId(), type: d.type, date: d.date, notes: d.notes, data }));
      m.close();
      toast(r.queued ? "📴 Saved offline: will sync" : "✅ Logged");
      if (!r.queued) rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}
