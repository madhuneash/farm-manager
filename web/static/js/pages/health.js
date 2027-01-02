// Health and alerts, one kind at a time: disease news and signs of spread on the farm; vaccines due, charts and free
// camps; government subsidies and schemes; what the farm's own records say; medicines and treatments.

import { helpLink } from "./help.js";
import { api } from "../api.js";
import { h, modal, field, formData, busy, toast, fmtDate, empty, today, relDays, confirmBox, callName, nDays } from "../ui.js";
import { state, farmPath, isManager, refreshFarmData, species, enabledSpecies, fits } from "../state.js";
import { rerender, query, go } from "../app.js";
import { eventIcon, eventName, eventSummary } from "./events.js";
import { publishedLine, newestFirst, isCamp, careList } from "./alerts.js";

const TABS = [["disease", "🦠 Disease"], ["vaccination", "💉 Vaccination"], ["scheme", "🏛️ Subsidies"], ["care", "🚜 Farm care"], ["meds", "🧴 Medicines"]];
const OLD_TABS = { plan: "vaccination", alerts: "disease", help: "scheme" };

export async function healthPage(el) {
  const asked = query().get("tab") || "vaccination";
  const tab = OLD_TABS[asked] || asked;
  el.append(h("div", { class: "page-head" },
    h("div", null, h("h1", null, "💉 Health & alerts"),
      h("p", { class: "sub" }, "Each finding is kept once, under what it is about, with the day it was published.")),
    tab === "meds" && isManager() ? h("button", { class: "btn primary", onclick: addProductModal }, "＋ Add medicine / vaccine") : helpLink()));
  // Opened from the animals, the strip on top is theirs, so these tabs would only be a second row.
  if (query().get("in") !== "animals") el.append(h("div", { class: "tabs list-tabs", role: "tablist" }, TABS.map(([k, l]) =>
    h("button", { class: k === tab ? "on" : "", role: "tab", "aria-selected": String(k === tab), onclick: () => go("health?tab=" + k) }, l))));
  if (tab === "disease") return alertsTab(el);
  if (tab === "scheme") return helpTab(el);
  if (tab === "care") return careTab(el);
  if (tab === "meds") return medsTab(el);
  return planTab(el);
}

// ---------- Vaccination plan ----------

const STATUS = {
  overdue: ["Overdue", "alert"], due: ["Due this week", "warn"], soon: ["This month", "info"], upcoming: ["Later", ""],
  not_recorded: ["No record", ""], done: ["Done", "ok"], too_old: ["Past the age", ""],
};

async function careTab(el) {
  const d = await api.get(farmPath("/dashboard"));
  el.append(h("div", { class: "card" }, h("h2", null, "🚜 From your own records"),
    h("p", { class: "muted small" }, "Births, feed, watering and harvests that your records say are near."), careList(d.reminders)));
}

async function planTab(el) {
  const [res, found] = await Promise.all([api.get(farmPath("/health/plan")), api.get(farmPath("/health/benefits")).catch(() => ({ benefits: [] }))]);
  const camps = newestFirst(found.benefits.filter(isCamp));
  // Opened from one animal, flock or kind of animal, only its own vaccines; from the menu, every kind's, or one chosen here.
  const kind = query().get("species") || "", [type, id] = (query().get("of") || "").split("|");
  // An animal or batch follows its own schedule: the farm's vaccines for its kind and sex, with what was changed or added for it.
  const of = id ? `${type}|${id}` : "", own = (of && res.plan.own?.[of]) || [];
  const sex = res.plan.subjects.find((s) => `${s.subject_type}|${s.subject_id}` === of)?.sex;
  const farms = res.plan.vaccines.filter((v) => (!kind || v.species.includes(kind)) && (!sex || !v.sex || v.sex === sex));
  const plan = { ...res.plan, vaccines: [...farms.map((v) => own.find((o) => o.id === v.id) || v), ...own.filter((o) => !farms.some((v) => v.id === o.id))],
    subjects: res.plan.subjects.filter((s) => (!kind || s.species_id === kind) && (!id || (s.subject_type === type && s.subject_id === id))) };
  const due = res.due.filter((g) => !kind || g.species_id === kind).filter((g) => !id || g.subjects.includes(`${type}|${id}`))
    .map((g) => id ? { ...g, subjects: [`${type}|${id}`], tags: [g.tags[g.subjects.indexOf(`${type}|${id}`)]] } : g);
  const kinds = [...new Set(res.plan.subjects.map((s) => s.species_id))];
  const one = id ? plan.subjects[0] : null;
  if (id) {
    el.append(h("div", { class: "row", style: { marginBottom: "14px" } }, h("a", { href: `#/${type}/${id}`, class: "small" }, "← Back"),
      h("b", null, `${species(kind).icon} ${(one && callName(one)) || `This ${type}`}: its own vaccine schedule`)));
  } else if (kinds.length > 1 || kind) {
    el.append(h("div", { class: "tabs list-tabs", role: "tablist" }, [["", "All animals"], ...[...new Set([...kinds, ...(kind ? [kind] : [])])].map((k) => [k, `${species(k).icon} ${species(k).name}`])].map(([k, l]) =>
      h("button", { type: "button", role: "tab", class: k === kind ? "on" : "", "aria-selected": String(k === kind), onclick: () => go("health?tab=vaccination" + (query().get("in") ? "&in=animals" : "") + (k ? "&species=" + k : "")) }, l))));
  }
  const sched = plan.schedule;

  el.append(h("div", { class: "card", style: { marginBottom: "14px" } },
    sched.builtin
      ? h("div", null,
        h("h2", null, `📋 Schedule for ${sched.name}${sched.state ? " · " + sched.state : ""}`),
        kind ? null : h("p", { class: "muted" }, sched.note), // these two speak of every kind of animal
        sched.state_note && !kind ? h("p", { class: "muted" }, "📍 " + sched.state_note) : null,
        h("p", { class: "hint" }, `Source: ${sched.authority}. Doses follow each animal's date of birth (or a batch's hatch date). Ages and intervals differ between vaccine brands: your vet and the label decide.`))
      : h("div", null, h("h2", null, "📋 No built-in schedule for your country yet"),
        h("p", { class: "muted" }, `Built-in schedules: ${res.countries.join(", ")}. Add the vaccines your vet or animal husbandry department uses under "Vaccine list", and the plan will follow them.`)),
    isManager() ? h("button", { class: "btn small", onclick: () => scheduleModal(plan, kind, of, one && callName(one)) }, of ? `⚙️ This ${type}'s schedule: add, change or turn off` : kind ? `⚙️ ${species(kind).name} vaccines: add, change or turn off` : "⚙️ Vaccine list: add, change or turn off") : null));

  el.append(h("div", { class: "card", style: { marginBottom: "14px" } },
    h("h2", null, "⏰ Due in the next 30 days"),
    due.length ? h("div", { class: "list" }, due.map((g) => dueRow(g))) : empty("✅", "No vaccines due this month."),
    !kind && plan.no_birth_date.length ? h("p", { class: "hint" }, `⚠️ No date of birth for ${plan.no_birth_date.length} animal(s) (${plan.no_birth_date.slice(0, 5).join(", ")}${plan.no_birth_date.length > 5 ? "…" : ""}): add one, even estimated, to plan their vaccines.`) : null));

  if (camps.length && !id) el.append(h("h2", { class: "section-title" }, "🎪 Free vaccination and health camps"), h("div", { class: "stack", style: { marginBottom: "14px" } }, camps.map(benefitCard)));

  if (!plan.subjects.length) {
    el.append(h("div", { class: "card" }, empty("💉", "Add animals with their date of birth, or batches with their hatch date, to see their vaccines.")));
    return;
  }
  el.append(h("div", { class: "card" }, h("h2", null, "🐄 By animal and batch"),
    h("div", { class: "stack" }, plan.subjects.map((s) => subjectCard(s)))));
}

function dueRow(g) {
  const sp = species(g.species_id);
  const batch = g.subjects[0].startsWith("batch");
  return h("div", { class: "rem " + (g.overdue ? "warn" : "info") },
    h("span", { class: "ico" }, sp?.icon || "💉"),
    h("div", { class: "words" },
      h("div", { style: { fontWeight: 700 } }, `${g.name}: ${g.tags.length === 1 ? g.tags[0] : `${g.tags.length} ${batch ? "groups" : "animals"}`}`),
      h("div", { class: "small" }, "Protects against ", h("b", null, g.disease), ". ", g.controls),
      g.tags.length > 1 ? h("div", { class: "faint small" }, g.tags.join(", ")) : null),
    h("div", { style: { textAlign: "right" } },
      h("div", { class: "when" }, g.overdue ? "overdue" : relDays(g.due)),
      h("button", { class: "btn small primary", style: { marginTop: "6px" }, onclick: () => vaccinateModal(g) }, "✔ Given")));
}

function ageText(days) {
  if (days < 60) return days === 1 ? "1 day old" : `${nDays(days)} old`;
  if (days < 730) return `${Math.round(days / 30.4)} months old`;
  return `${(days / 365).toFixed(1)} years old`;
}

function subjectCard(s) {
  const sp = species(s.species_id);
  const next = s.doses.filter((d) => !["done", "too_old"].includes(d.status));
  return h("details", { class: "vax-subject" },
    h("summary", null,
      h("span", null, sp?.icon || "🐾", " ", h("b", null, callName(s)), s.name ? ` · ${s.tag}` : "", s.count > 1 ? ` · ${s.count} head` : ""),
      h("span", { class: "faint small" }, ` · ${ageText(s.age_days)}${s.born_assumed ? " (counted from the start date)" : ""}`),
      h("span", { class: "vax-pills" }, next.filter((d) => ["overdue", "due", "soon"].includes(d.status)).slice(0, 3).map((d) =>
        h("span", { class: "pill plain " + STATUS[d.status][1] }, d.name.replace(/ vaccine.*$/i, ""))))),
    s.doses.length ? doseTable(s) : h("p", { class: "muted" }, "No vaccines are set for this kind of animal. Ask your vet which ones it needs, and add them to the farm's list."));
}

// vaccineChart is the chart on one animal's or flock's own page.
export function vaccineChart(plan, type, id) {
  const s = plan?.subjects.find((x) => x.subject_type === type && x.subject_id === id);
  if (!s) return null;
  return h("div", { class: "card" }, h("h2", null, "💉 Vaccine chart", h("span", { class: "spacer" }), h("a", { class: "small", href: `#/health?tab=vaccination&species=${s.species_id}&of=${type}|${id}` }, `This ${type}'s schedule →`)),
    s.doses.length ? doseTable(s) : h("p", { class: "muted" }, "No vaccines are set for this kind of animal. Ask your vet which ones it needs, and add them to the farm's list."),
    h("p", { class: "hint" }, "Dates are a guide: your vet and the label decide."));
}

function doseTable(s) {
  const next = s.doses.filter((d) => !["done", "too_old"].includes(d.status));
  const rest = s.doses.filter((d) => ["done", "too_old"].includes(d.status));
  return h("div", null, h("div", { class: "table-wrap" }, h("table", null,
      h("thead", null, h("tr", null, h("th", null, "Vaccine"), h("th", null, "Disease"), h("th", null, "Next"), h("th", null, "Status"), h("th", null, ""))),
      h("tbody", null, [...next, ...rest].map((d) => h("tr", null,
        h("td", null, h("b", null, d.name), d.verified ? null : h("span", { class: "faint small", title: "Sources differ on the exact age or interval: check with your vet" }, " ⓘ"),
          d.note ? h("div", { class: "faint small" }, d.note) : null),
        h("td", null, d.disease),
        h("td", null, d.due ? `${d.dose} · ${fmtDate(d.due)}` : d.dose || "—", d.given?.length ? h("div", { class: "faint small" }, `Given ${d.given.map(fmtDate).join(", ")}`) : null),
        h("td", null, h("span", { class: "pill plain " + STATUS[d.status][1] }, STATUS[d.status][0])),
        h("td", null, !["done", "too_old"].includes(d.status) ? h("button", { class: "btn small", onclick: () =>
          vaccinateModal({ species_id: s.species_id, vaccine_id: d.vaccine_id, name: d.name, disease: d.disease, tags: [s.tag], subjects: [`${s.subject_type}|${s.subject_id}`] }) }, "✔ Given") : null))))),
      s.born_assumed ? h("p", { class: "hint" }, "This batch has no hatch date, so its start date is used. ",
        h("a", { href: `#/batch/${s.subject_id}` }, "Add the hatch date"), " if the birds or animals were older when they arrived.") : null));
}

function vaccinateModal(g) {
  const err = h("p", { class: "error-text" });
  const checks = g.subjects.map((sub, i) => h("label", { class: "check" }, h("input", { type: "checkbox", value: sub, checked: true }), " ", g.tags[i]));
  const vaccines = state.healthProducts.filter((p) => p.kind === "vaccine" && fits(p, g.species_id));
  const form = h("form", { class: "form" },
    h("p", null, h("b", null, g.name), " against ", g.disease),
    field("date", "Date given", { type: "date", value: today(), required: true, max: today() }),
    vaccines.length ? field("product_id", "Product used (for withdrawal days)", { options: [["", "—"], ...vaccines.map((p) => [p.id, p.name])] }) : null,
    g.subjects.length > 1 ? h("div", null, h("p", { class: "muted small" }, "Vaccinated:"), h("div", { class: "check-list" }, checks)) : null,
    field("notes", "Notes", { picks: "vaccine_note", placeholder: "e.g. batch number, given by the government vet" }),
    err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const m = modal({ title: "Record vaccination", icon: "💉", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    const subjects = g.subjects.length > 1 ? checks.map((c) => c.querySelector("input")).filter((i) => i.checked).map((i) => i.value) : g.subjects;
    if (!subjects.length) { err.textContent = "Tick at least one."; return; }
    try {
      const r = await busy(form.querySelector("button.primary"), () => api.post(farmPath("/health/vaccinate"),
        { vaccine_id: g.vaccine_id, date: d.date, product_id: d.product_id || "", notes: d.notes, subjects }));
      m.close(); toast(`💉 Recorded for ${r.recorded}`); rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}

// Where vaccines are changed: the farm's list, or the own schedule of one animal or batch ("animal|id", "batch|id").
const vaccinesAt = (of) => { const [type, id] = of.split("|"); return farmPath(of ? `/${type === "batch" ? "batches" : "animals"}/${id}/vaccines` : "/health/vaccines"); };
const thisOne = (of) => "this " + of.split("|")[0];
const onlyHere = (of) => `What you change here counts only for ${thisOne(of)}. The others keep their own.`;

function scheduleModal(plan, kind = "", of = "", tag = "") {
  let changed = false;
  const body = h("div", { class: "stack" },
    of ? h("p", null, h("b", null, onlyHere(of))) : null,
    h("p", { class: "muted" }, "Turn off vaccines your area doesn't use, turn on the ones given only where there's a risk (like anthrax), or add your vet's."),
    h("div", { class: "table-wrap" }, h("table", null,
      h("thead", null, h("tr", null, h("th", null, "On"), h("th", null, "Vaccine"), h("th", null, "For"), h("th", null, "When"), h("th", null, ""))),
      h("tbody", null, plan.vaccines.map((v) => h("tr", null,
        h("td", null, h("input", { type: "checkbox", checked: v.enabled, "aria-label": v.name, onchange: async (e) => {
          try { await api.put(`${vaccinesAt(of)}/${encodeURIComponent(v.id)}`, { enabled: e.target.checked }); changed = true; toast(e.target.checked ? "Turned on" : "Turned off"); }
          catch (ex) { toast(ex.message, "error"); e.target.checked = !e.target.checked; }
        } })),
        h("td", null, h("b", null, v.name), v.status === "suggested" ? h("span", { class: "pill plain warn" }, " suggested") : null,
          v.risk_based ? h("div", { class: "faint small" }, "Only where there's a risk") : null,
          h("div", { class: "faint small" }, v.disease),
          v.sources?.length ? h("div", { class: "small" }, v.sources.slice(0, 2).map((u, i) => h("a", { href: u, target: "_blank", rel: "noopener noreferrer", style: { marginRight: "8px" } }, `source ${i + 1}`))) : null),
        h("td", null, v.species.map((s) => species(s)?.icon || s).join(" "), v.sex ? ` (${v.sex}s)` : ""),
        h("td", { class: "small" }, whenText(v)),
        h("td", null, h("button", { class: "btn small", "aria-label": "Change " + v.name, onclick: () => { m.close(); vaccineModal(v, kind, of); } }, "✏️ Change"),
          v.own ? h("div", { class: "faint small" }, `${v.own === "only" ? "only" : "changed"} for ${thisOne(of)}`) : v.edited ? h("div", { class: "faint small" }, "changed by you") : null)))))),
    h("button", { class: "btn", onclick: () => { m.close(); vaccineModal(null, kind, of); } }, "＋ Add a vaccine"));
  const m = modal({ title: of ? `Schedule of ${tag || thisOne(of)}` : kind ? `${species(kind).name} vaccines` : "Vaccine list", icon: "💉", body, wide: true, onClose: () => { if (changed) rerender(); } });
}

function whenText(v) {
  const age = (d) => d < 14 ? `day ${d}` : d < 90 ? `${Math.round(d / 7)} weeks` : `${Math.round(d / 30.4)} months`;
  const every = (d) => d % 365 === 0 ? (d === 365 ? "yearly" : `every ${d / 365} years`) : d >= 170 && d <= 190 ? "every 6 months" : `every ${nDays(d)}`;
  const parts = [`from ${age(v.first_age_days)}`];
  if (v.until_age_days) parts.push(`until ${age(v.until_age_days)}`);
  if (v.booster_after_days) parts.push(`booster ${nDays(v.booster_after_days)} later`);
  if (v.repeat_days) parts.push(every(v.repeat_days));
  if (!v.repeat_days && !v.booster_after_days) parts.push("once");
  if (v.months?.length) parts.push("in " + v.months.map((m) => new Date(2000, m - 1, 1).toLocaleString(undefined, { month: "short" })).join("/"));
  return parts.join(", ");
}

// vaccineModal adds a vaccine, or changes, removes or resets one.
// Opened from one kind of animal, a new one is for that kind; from an animal or batch, it all counts for that one only.
export function vaccineModal(v = null, kind = "", of = "") {
  const err = h("p", { class: "error-text" }), has = v?.species || (kind ? [kind] : []);
  const animals = state.species.filter((s) => ((s.enabled && (v || !kind)) || has.includes(s.id)) && !String(s.category || "").startsWith("fish"));
  const boxes = animals.map((s) => h("label", { class: "check" }, h("input", { type: "checkbox", value: s.id, checked: has.includes(s.id) }), ` ${s.icon} ${s.name}`));
  const own = v && (of ? v.own === "only" : v.origin !== "builtin"), changed = of ? v?.own === "changed" : v?.edited;
  const official = of ? "the farm's schedule" : "the official schedule";
  const url = vaccinesAt(of) + (v ? "/" + encodeURIComponent(v.id) : "");
  const drop = async () => {
    if (own && !(await confirmBox("Remove vaccine", `Remove ${v.name} from ${of ? thisOne(of) : "your list"}?`, "Remove"))) return;
    try { await api.del(url); m.close(); toast(own ? "Removed" : "Back to " + official); rerender(); } catch (ex) { err.textContent = ex.message; }
  };
  const form = h("form", { class: "form" },
    h("div", { class: "two" }, field("name", "Vaccine", { picks: "vaccine", required: true, value: v?.name, placeholder: "e.g. Theileria vaccine" }), field("disease", "Disease it prevents", { picks: "vaccine_disease", required: true, value: v?.disease })),
    field("controls", "What the disease does", { value: v?.controls, placeholder: "e.g. high fever, anaemia, death in crossbred calves" }),
    of ? h("p", { class: "muted small" }, onlyHere(of)) : [h("p", { class: "muted small" }, "Given to:"), h("div", { class: "check-list" }, boxes)],
    v && !of ? h("p", { class: "hint" }, "The change counts for every animal chosen here. Animals and batches where you changed it keep their own.") : null,
    of.startsWith("animal") ? null : field("sex", "Only for", { options: [["", "Both sexes"], ["female", "Females"], ["male", "Males"]], value: v?.sex }),
    h("div", { class: "three" }, field("first_age_days", "First dose at age (days)", { picks: "days", type: "number", min: 1, required: true, value: v?.first_age_days }),
      field("booster_after_days", "Booster after (days, 0 = none)", { picks: "days0", type: "number", min: 0, value: v?.booster_after_days ?? 0 }),
      field("repeat_days", "Then every (days, 0 = never)", { picks: "days0", type: "number", min: 0, value: v ? v.repeat_days : 365 })),
    field("note", "Notes", { value: v?.note, placeholder: "e.g. from the district veterinary hospital" }),
    v ? null : field("source", "Source link (optional)", { type: "url", placeholder: "https://" }),
    h("p", { class: "hint" }, "Ask your vet for the right ages where you live."),
    err,
    h("div", { class: "modal-foot" }, own ? h("button", { type: "button", class: "btn danger", onclick: drop }, "🗑️ Remove") : changed ? h("button", { type: "button", class: "btn", onclick: drop }, of ? "↩️ Farm's schedule" : "↩️ Official schedule") : null,
      h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, v ? "Save" : "Add")));
  const m = modal({ title: v ? "Change this vaccine" : "Add a vaccine", icon: "💉", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    const sp = boxes.map((b) => b.querySelector("input")).filter((i) => i.checked).map((i) => i.value);
    if (!sp.length) { err.textContent = "Choose at least one kind of animal."; return; }
    const first = Number(d.first_age_days), until = v?.until_age_days || 0;
    const body = { name: d.name, disease: d.disease, controls: d.controls, species: sp, sex: d.sex || "", note: d.note, sources: v ? v.sources || [] : d.source ? [d.source] : [],
      first_age_days: first, booster_after_days: Number(d.booster_after_days || 0), repeat_days: Number(d.repeat_days || 0), until_age_days: until && until < first ? 0 : until, months: v?.months || [] };
    try {
      await busy(form.querySelector("button.primary"), () => v ? api.put(url + "/details", body) : api.post(url, body));
      m.close(); toast(v ? "💉 Saved" : of ? `💉 Added for ${thisOne(of)}` : "💉 Added to your list"); rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}

// ---------- Disease alerts ----------

function everyText(at) {
  return at ? `, every night at ${at}. What it finds is waiting in the morning.` : " when you ask.";
}

async function alertsTab(el) {
  const res = await api.get(farmPath("/health/alerts"));
  const { alerts, last_check: last, place } = res;
  const where = [place.district, place.state, place.country].filter(Boolean).join(", ");
  const pending = last && last.status === "pending";

  el.append(h("div", { class: "card", style: { marginBottom: "14px" } },
    h("h2", null, "🔎 Outbreak watch"),
    res.agent_enabled
      ? h("p", { class: "muted" }, `The local agent checks government animal husbandry departments, WOAH reports, disease forecasts and reliable news for outbreaks near ${where || "your farm"}${everyText(res.watch_at)}`)
      : h("p", { class: "muted" }, "Outbreak checks need the local agent (see docs/AGENT.md). Signs of spread on your own farm are worked out without it."),
    !place.district ? h("p", { class: "hint" }, "📍 Add your district under ", h("a", { href: "#/farm/settings" }, "Farm setup › ⚙️ Settings › Location"), " for local alerts.") : null,
    last ? h("p", { class: "small" }, pending ? "⏳ Checking now… this can take 15–40 minutes on a local model. You can leave this page." :
      last.status === "failed" ? `⚠️ The last check failed (${fmtDate(last.started_at.slice(0, 10))}): ${last.error}` :
        `Last checked ${fmtDate(last.started_at.slice(0, 10))}. ${last.summary}`) : h("p", { class: "small faint" }, "Not checked yet."),
    last?.checked?.length ? h("details", { class: "small" }, h("summary", null, `Pages checked (${last.checked.length})`),
      h("ul", null, last.checked.map((s) => h("li", null, h("a", { href: s.url, target: "_blank", rel: "noopener noreferrer" }, s.title || s.url))))) : null,
    res.agent_enabled && isManager() ? h("button", { class: "btn small primary", disabled: pending, onclick: async (e) => {
      try { await busy(e.target, () => api.post(farmPath("/health/watch"), {})); toast("🔎 Checking official sources…"); setTimeout(rerender, 400); }
      catch (ex) { toast(ex.message, "error"); }
    } }, "Check now") : null));
  if (pending) setTimeout(() => { if (location.hash.includes("tab=disease")) rerender(); }, 15000);

  if (!alerts.length) {
    el.append(h("div", { class: "card" }, empty("✅", "No disease alerts. Deaths and treatments you record are watched for signs of spread.")));
    return;
  }
  el.append(h("div", { class: "stack" }, newestFirst(alerts).map((a) => alertCard(a))));
}

function alertCard(a) {
  const icons = (a.species || []).map((s) => species(s)?.icon || "").join(" ");
  const tone = a.level === "alert" ? "alert" : a.level === "warn" ? "warn" : "info";
  return h("div", { class: "card alert-card " + tone },
    h("div", { class: "alert-head" },
      h("span", { class: "pill plain " + tone }, a.level === "alert" ? "Act now" : a.level === "warn" ? "Be ready" : "For information"),
      h("h3", null, `${icons} ${a.origin === "farm" ? a.summary : `${a.disease} · ${a.place || "your area"}`}`),
      a.origin !== "farm" ? h("span", { class: "pill plain published" }, publishedLine(a)) : null),
    a.origin !== "farm" && a.summary ? h("p", null, a.summary) : null,
    a.unprotected?.length ? h("p", { class: "warn-text" }, `💉 Not vaccinated against it: ${a.unprotected.join(", ")}. `, h("a", { href: "#/health?tab=vaccination" }, "See the vaccination plan")) : null,
    a.advice ? h("p", null, h("b", null, "What to do: "), a.advice) : null,
    a.sources?.length ? h("p", { class: "small" }, "Sources: ", a.sources.map((s, i) => [i ? " · " : "", h("a", { href: s.url, target: "_blank", rel: "noopener noreferrer" }, s.title || "link")])) : null,
    a.origin === "watch" ? h("p", { class: "hint" }, "Found by the local agent in public reports. Confirm with your veterinary dispensary before acting on it.") : null,
    isManager() ? h("button", { class: "btn small", onclick: async () => {
      await api.post(farmPath("/health/alerts/dismiss"), { key: a.key }); toast("Hidden. It won't be shown again."); rerender();
    } }, "Hide this") : null);
}

// ---------- Free camps and government schemes ----------

const KIND_NAMES = { vaccination_camp: "Vaccination camp", health_camp: "Health camp", scheme: "Scheme", subsidy: "Subsidy",
  insurance: "Insurance", loan: "Loan", training: "Training", input_supply: "Free inputs", other: "Help on offer" };
const KIND_ICONS = { vaccination_camp: "💉", health_camp: "🩺", insurance: "🛡️", loan: "🏦", training: "🎓", input_supply: "🌾", subsidy: "💰" };

async function helpTab(el) {
  const res = await api.get(farmPath("/health/benefits"));
  const last = res.last_check;
  const pending = last && last.status === "pending";
  const list = newestFirst(res.benefits.filter((b) => !isCamp(b)));
  el.append(h("div", { class: "card", style: { marginBottom: "14px" } },
    h("h2", null, "🏛️ Subsidies and government schemes"),
    res.agent_enabled
      ? h("p", { class: "muted" }, "The local agent looks for government schemes, subsidies, insurance, loans and training that fit your animals and crops" + everyText(res.watch_at))
      : h("p", { class: "muted" }, "This needs the local agent (see docs/AGENT.md)."),
    last ? h("p", { class: "small" }, pending ? "⏳ Checking now… this can take 15–40 minutes on a local model." :
      last.benefits_error ? `⚠️ The last look failed (${fmtDate(last.started_at.slice(0, 10))}): ${last.benefits_error}` :
        last.benefits_summary ? `Last checked ${fmtDate(last.started_at.slice(0, 10))}. ${last.benefits_summary}` : "Not checked yet.") : h("p", { class: "small faint" }, "Not checked yet."),
    res.agent_enabled && isManager() ? h("button", { class: "btn small primary", disabled: pending, onclick: async (e) => {
      try { await busy(e.target, () => api.post(farmPath("/health/watch"), {})); toast("🔎 Checking…"); setTimeout(rerender, 400); }
      catch (ex) { toast(ex.message, "error"); }
    } }, "Check now") : null));
  if (pending) setTimeout(() => { if (location.hash.includes("tab=scheme")) rerender(); }, 15000);
  if (!list.length) {
    el.append(h("div", { class: "card" }, empty("🏛️", "No subsidies or schemes found yet. The nightly check adds them here when it finds them.")));
    return;
  }
  el.append(h("div", { class: "stack" }, list.map(benefitCard)));
}

function benefitCard(b) {
  const icons = (b.species || []).map((s) => species(s)?.icon || "").join(" ");
  const when = [
    b.starts_on && b.ends_on ? `${fmtDate(b.starts_on)} to ${fmtDate(b.ends_on)}` : b.starts_on ? `from ${fmtDate(b.starts_on)}` : b.ends_on ? `until ${fmtDate(b.ends_on)}` : "",
    b.deadline ? `apply by ${fmtDate(b.deadline)}` : "",
  ].filter(Boolean).join(" · ");
  return h("div", { class: "card alert-card info" },
    h("div", { class: "alert-head" },
      h("span", { class: "pill plain info" }, KIND_NAMES[b.kind] || "Help on offer"), h("span", { class: "pill plain published" }, publishedLine(b)),
      h("h3", null, `${KIND_ICONS[b.kind] || "🎁"} ${b.title} ${icons}`),
      b.place && !b.title.toLowerCase().includes(b.place.split(/[,(]/)[0].trim().toLowerCase()) ? h("span", { class: "small" }, "📍 " + b.place) : null,
      when ? h("span", { class: "small" }, "📅 " + when) : null),
    b.summary ? h("p", null, b.summary) : null,
    b.crops?.length ? h("p", { class: "small" }, "For: " + b.crops.join(", ")) : null,
    b.how_to ? h("p", null, h("b", null, "How to get it: "), b.how_to) : null,
    b.sources?.length ? h("p", { class: "small" }, "Sources: ", b.sources.map((s, i) => [i ? " · " : "", h("a", { href: s.url, target: "_blank", rel: "noopener noreferrer" }, s.title || "link")])) : null,
    h("p", { class: "hint" }, "Found by the local agent in public pages. Check the dates and rules with the office named before you go or pay anything."),
    isManager() ? h("button", { class: "btn small", onclick: async () => {
      await api.post(farmPath("/health/benefits/dismiss"), { key: b.key }); toast("Hidden. It won't be shown again."); rerender();
    } }, "Hide this") : null);
}

// ---------- Medicines and treatments ----------

async function medsTab(el) {
  const events = await api.get(farmPath("/events?types=treatment,vaccination,deworming,death&limit=60"));
  const products = state.healthProducts;
  el.append(h("div", { class: "grid cols-2" },
    h("div", { class: "card" }, h("h2", null, "🧴 Medicines & vaccines"),
      products.length ? h("div", { class: "table-wrap" }, h("table", null,
        h("thead", null, h("tr", null, h("th", null, "Name"), h("th", null, "Type"), h("th", { class: "num" }, "Milk"), h("th", { class: "num" }, "Meat"), h("th", { class: "num" }, "Eggs"))),
        h("tbody", null, products.map((p) => h("tr", null, h("td", null, h("b", null, p.name), p.species_id ? ` ${species(p.species_id).icon}` : null, p.notes ? h("div", { class: "faint" }, p.notes) : null), h("td", null, p.kind),
          h("td", { class: "num" }, p.withdrawal_milk_days ? `${p.withdrawal_milk_days} d` : "—"),
          h("td", { class: "num" }, p.withdrawal_meat_days ? `${p.withdrawal_meat_days} d` : "—"),
          h("td", { class: "num" }, p.withdrawal_eggs_days ? `${p.withdrawal_eggs_days} d` : "—")))))) :
        empty("🧴", "Add the medicines and vaccines you use, with their withdrawal days from the label."),
      h("p", { class: "hint" }, "Withdrawal = days after a dose when milk, meat or eggs must not be sold. Check the product label or your vet.")),
    h("div", { class: "card" }, h("h2", null, "🩺 Recent treatments"),
      events.length ? h("div", { class: "timeline" }, events.map((e) =>
        h("div", { class: "tl" + (e.voided_at ? " voided" : ""), "data-ico": eventIcon(e.type, e.data?.product) },
          h("div", { class: "what" }, h("a", { href: `#/${e.subject_type}/${e.subject_id}` }, e.subject_tag), " · ", eventName(e.type, e.data?.product)),
          h("div", { class: "detail" }, eventSummary(e)), h("div", { class: "by" }, `${fmtDate(e.date)} · ${e.created_by_name}`)))) :
        empty("🩺", "No treatments recorded yet."))));
}

export function addProductModal() {
  const err = h("p", { class: "error-text" });
  const form = h("form", { class: "form" },
    h("div", { class: "two" }, field("name", "Name", { picks: "medicine", required: true, placeholder: "e.g. FMD vaccine, Ivermectin" }),
      field("kind", "Type", { options: [["vaccine", "Vaccine"], ["medicine", "Medicine"], ["dewormer", "Dewormer"], ["supplement", "Supplement"]] })),
    field("species_id", "For which animal", { options: [["", "Any animal"], ...enabledSpecies().map((s) => [s.id, `${s.icon} ${s.name}`])] }),
    h("p", { class: "muted small" }, "Withdrawal period in days (0 if none):"),
    h("div", { class: "three" }, field("withdrawal_milk_days", "Milk", { picks: "days0", type: "number", min: 0, value: 0 }),
      field("withdrawal_meat_days", "Meat", { picks: "days0", type: "number", min: 0, value: 0 }), field("withdrawal_eggs_days", "Eggs", { picks: "days0", type: "number", min: 0, value: 0 })),
    field("notes", "Notes", { placeholder: "e.g. dose 1 ml per 50 kg, repeat every 6 months" }),
    err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const m = modal({ title: "Add medicine / vaccine", icon: "🧴", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    try {
      await busy(form.querySelector("button.primary"), () => api.post(farmPath("/health-products"), {
        name: d.name, kind: d.kind, notes: d.notes, species_id: d.species_id,
        withdrawal_milk_days: Number(d.withdrawal_milk_days || 0), withdrawal_meat_days: Number(d.withdrawal_meat_days || 0), withdrawal_eggs_days: Number(d.withdrawal_eggs_days || 0),
      }));
      await refreshFarmData();
      m.close(); toast("🧴 Saved"); rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}
