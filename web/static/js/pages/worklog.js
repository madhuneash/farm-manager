// The work log of an animal, a flock or a house plant: everything done or seen, each kind in its own tab.

import { h, empty, fmtDate, label, listTabs, money } from "../ui.js";
import { cur, species } from "../state.js";
import { workChart } from "./crops.js";
import { correctable, entryView, holdHint, moneyView, openable } from "./correct.js";
import { eventIcon, eventModal, eventName, eventSummary } from "./events.js";
import { feedUsedModal, qtyText } from "./stock.js";

const ANIMAL = [["feed", "Feed"], ["vaccination", "Vaccination"], ["illness", "Disease"], ["labour", "Labour"], ["milk", "Milk"], ["eggs", "Eggs"], ["medicine", "Medicine"], ["weight", "Weight"],
  ["vet_visit", "Vet visits"], ["cleaning", "Cleaning"], ["breeding", "Breeding"], ["changes", "Changes"], ["note", "Notes"]];
const PLANT = [["water", "Watering"], ["feed", "Fertilizer"], ["labour", "Labour"], ["harvest", "Harvest"], ["mist", "Misting"], ["repot", "Repotting"], ["prune", "Pruning"], ["pest", "Pest spraying"], ["note", "Notes"]];
const BREEDING = ["heat", "service", "preg_check", "birth", "abortion", "dry_off", "candling", "hatch", "promote"];
const PLAIN = ["all", "note", "changes", "breeding", "weight"]; // nothing to add up

// animalKind is the tab an entry belongs in.
export function animalKind(e) {
  if (e.amount_minor) return "labour";
  if (e.type === "production") return ["milk", "eggs"].includes(e.data?.product) ? e.data.product : "changes";
  if (e.type === "treatment" || e.type === "deworming") return "medicine";
  if (e.type === "weigh" || e.type === "sample") return "weight";
  if (e.type === "status") return ["sick", "quarantine"].includes(e.data?.status) ? "illness" : "changes";
  if (BREEDING.includes(e.type)) return "breeding";
  return ["feed", "vaccination", "illness", "labour", "vet_visit", "cleaning", "note"].includes(e.type) ? e.type : "changes";
}

// The first four tabs always show, so it is clear they can be logged.
function split(kinds, rows, kind) {
  const all = [...rows].sort((a, b) => b.date.localeCompare(a.date));
  return [...kinds.map(([id, name]) => [id, name, all.filter((e) => kind(e) === id)]).filter((x, i) => i < 4 || x[2].length), ["all", "All", all]];
}
export const animalParts = (events, fed, paid, fish = false) => split(ANIMAL, [...events, ...fed, ...paid], animalKind).filter((x) => !fish || x[0] !== "vaccination" || x[2].length);
export const plantParts = (logs, paid) => split(PLANT, [...logs, ...paid], (l) => (l.amount_minor ? "labour" : l.type));

const row = (icon, what, date, detail, by, voided = false) => h("div", { class: "tl" + (voided ? " voided" : ""), "data-ico": icon },
  h("div", { class: "row" }, h("span", { class: "what" }, what), h("span", { class: "faint" }, fmtDate(date))),
  detail ? h("div", { class: "detail" }, detail) : null, by ? h("div", { class: "by" }, `by ${by}`) : null);
const paidRow = (m) => openable(row("👷", "Labour", m.date, [money(m.amount_minor, m.currency), m.description].filter(Boolean).join(" · "), m.created_by_name), () => moneyView(m));
const list = (rows, draw, hold = true) => rows.length ? h("div", { class: "timeline" }, hold ? holdHint() : null, rows.slice(0, 200).map(draw)) : empty("📝", "Nothing logged yet.");

// What each tab's button records; the rest is under Record on the Overview.
const ADD = { vaccination: "vaccination", illness: "illness", labour: "labour", milk: "production", eggs: "production", medicine: "treatment", vet_visit: "vet_visit", cleaning: "cleaning" };

// animalWork is the Work log of an animal or a flock. d is its details as the engine sends them.
export function animalWork(type, r, d, here, done) {
  const sp = species(r.species_id), fish = (sp.category || "").startsWith("fish");
  const add = (kind) => {
    if (!here) return null;
    const of = kind === "weight" ? (fish ? "sample" : "weigh") : ADD[kind];
    if (kind === "feed") return h("button", { class: "btn", onclick: () => feedUsedModal(type, r) }, "＋ Feed used");
    return of ? h("button", { class: "btn", onclick: () => eventModal(type, r, of, done) }, `＋ ${eventName(of, type)}`) : null;
  };
  const fed = (e) => {
    const said = e.data.kg ? `${qtyText(e.data.kg)} kg` : `${qtyText(e.data.qty)} ${e.data.unit}`, whose = e.shared ? `For all: ${sp.name}` : "";
    return openable(row("🌾", `Feed · ${said}`, e.date, [e.data.product, whose, e.notes].filter(Boolean).join(" · "), e.created_by_name),
      () => entryView({ title: "Feed used", notes: e.notes, by: e.created_by_name, lines: [["Day", fmtDate(e.date)], ["Feed", e.data.product], ["How much", said], ["For", whose]] }));
  };
  const entry = (e) => e.amount_minor ? paidRow(e) : e.type === "feed" ? fed(e)
    : correctable(row(eventIcon(e.type, e.data?.product), eventName(e.type, e.data?.product), e.date, eventSummary(e), e.created_by_name, e.voided_at), "event", e, `${eventName(e.type, e.data?.product)} · ${fmtDate(e.date)}`);
  return h("div", { class: "card" }, h("h2", null, "📝 Work log"),
    listTabs("animal work", animalParts(d.events, d.feed_given || [], d.paid_labour || [], fish), (rows, kind) => [
      h("div", { class: "row", style: { margin: "10px 0" } }, add(kind)),
      PLAIN.includes(kind) ? null : workChart(kind, rows.filter((e) => !e.shared)),
      kind === "feed" && rows.some((e) => e.shared) ? h("p", { class: "hint" }, "Feed marked For all was shared with the others, so it isn't added up here.") : null,
      list(rows, entry, kind !== "feed")]));
}

export const PLANT_ICON = { water: "💧", mist: "💦", feed: "🧪", labour: "👷", harvest: "🧺", repot: "🪴", prune: "✂️", pest: "🐛", note: "📝" };
export const PLANT_NAME = { water: "Watering", mist: "Misting", feed: "Fertilizer", labour: "Labour", harvest: "Harvest", repot: "Repotting", prune: "Pruning", pest: "Pest spraying", note: "Note" };

// plantWork is the Work log of a house plant; log opens its form.
export function plantWork(logs, paid, log) {
  const entry = (l) => {
    if (l.amount_minor) return paidRow(l);
    const x = l.data || {}, minor = x.cost_minor || x.price_minor, name = PLANT_NAME[l.type] || label(l.type);
    const said = [x.qty && `${qtyText(x.qty)} ${x.unit || ""}`, x.work, x.people && `${x.people} ${x.people === 1 ? "person" : "people"}`, minor && money(minor, cur()), l.notes, l.voided_at && `void: ${l.void_reason}`];
    return correctable(row(PLANT_ICON[l.type] || "📝", name, l.date, said.filter(Boolean).join(" · "), l.created_by_name, l.voided_at), "houseplant", l, `${name} · ${fmtDate(l.date)}`);
  };
  return h("div", { class: "card" }, h("h2", null, "📝 Work log"),
    listTabs("plant work", plantParts(logs, paid), (rows, kind) => [
      log ? h("div", { class: "row", style: { margin: "10px 0" } }, h("button", { class: "btn", onclick: () => log(kind === "all" ? "water" : kind) }, "＋ Log work")) : null,
      PLAIN.includes(kind) ? null : workChart(kind, rows), list(rows, entry)]));
}
