// Breeding: who is expecting and when, a pairing checker, and the cycle table for each species.

import { api } from "../api.js";
import { h, clear, fmtDate, relDays, empty, label, nameAndCode } from "../ui.js";
import { farmPath, species, enabledSpecies } from "../state.js";
import { breedingPlanner } from "./breedplan.js";
import { go } from "../app.js";

export async function breedingPage(el, [tab = ""] = []) {
  const preg = tab === "plan" ? [] : await api.get(farmPath("/breeding"));
  el.append(h("div", { class: "page-head" }, h("div", null, h("h1", null, "💞 Breeding"),
    h("p", { class: "sub" }, "Expected births, a check before mating, each species' cycle, and a plan for what you want to sell."))),
    h("div", { class: "tabs", role: "tablist" }, [["", "💞 Mating and births"], ["plan", "🐣 Plan breeding"]].map(([k, name]) => h("button", { type: "button", role: "tab", "aria-selected": String(k === tab), class: k === tab ? "on" : "", onclick: () => go(k ? "breeding/" + k : "breeding") }, name))));
  if (tab === "plan") return breedingPlanner(el);

  const list = preg.length ? h("div", { class: "list stagger" }, preg.map((p) => {
    const sp = species(p.species_id);
    const g = sp.gestation_days || 0;
    const pct = g && p.expected_due ? Math.max(0, Math.min(100, ((g - p.days_left) / g) * 100)) : 0;
    return h("a", { class: "item", href: `#/animal/${p.animal_id}` },
      h("span", { class: "ico" }, sp.icon),
      h("div", { class: "main-text" },
        h("div", { class: "title" }, nameAndCode(p), " ", h("span", { class: "pill " + p.status }, label(p.status))),
        h("div", { class: "meta" }, `Served ${fmtDate(p.service_date)}${p.sire_tag ? " by " + p.sire_tag : ""}${p.inbreeding ? " · ⚠️ " + p.inbreeding : ""}`),
        p.expected_due ? h("div", { class: "progress", style: { marginTop: "6px" } }, h("span", { style: { width: pct + "%" } })) : null),
      h("div", { class: "center", style: { minWidth: "90px" } },
        p.expected_due ? [h("div", { style: { fontWeight: 800, color: p.days_left < 0 ? "var(--alert)" : p.days_left <= 14 ? "var(--warn)" : "inherit" } }, relDays(p.expected_due)),
          h("div", { class: "faint" }, fmtDate(p.expected_due))] : h("span", { class: "faint" }, "no date")));
  })) : empty("🤰", "No animals are served or pregnant right now. Record a mating from an animal's page.");

  el.append(h("div", { class: "grid cols-2" },
    h("div", { class: "card" }, h("h2", null, "🍼 Expecting"), list),
    h("div", { class: "stack" }, await pairingChecker(), cycleTable())));
}

async function pairingChecker() {
  const [animals, batches] = await Promise.all([api.get(farmPath("/animals")), api.get(farmPath("/batches"))]);
  // A flock can be checked against a rooster as well as a single female.
  const females = [...animals.filter((a) => a.sex === "female"), ...batches.filter((b) => !(species(b.species_id).category || "").startsWith("fish")).map((b) => ({ ...b, nickname: b.name }))];
  const result = h("div", { style: { marginTop: "10px" } });
  const dam = h("select", null, h("option", { value: "" }, "Choose female or flock…"), females.map((a) => h("option", { value: a.id }, `${species(a.species_id).icon} ${nameAndCode(a)}`)));
  const sire = h("select", null, h("option", { value: "" }, "Choose male…"));
  dam.addEventListener("change", () => {
    const d = females.find((a) => a.id === dam.value);
    clear(sire).append(h("option", { value: "" }, "Choose male…"),
      ...animals.filter((a) => d && a.sex === "male" && a.species_id === d.species_id).map((a) => h("option", { value: a.id }, `${nameAndCode(a)}`)));
    clear(result);
  });
  sire.addEventListener("change", async () => {
    clear(result);
    if (!dam.value || !sire.value) return;
    const r = await api.get(farmPath(`/breeding/check?dam=${dam.value}&sire=${sire.value}`));
    result.append(h("div", { class: "banner " + (r.related ? "alert" : "info") }, r.related ? "⚠️" : "✅",
      r.related ? `Not recommended: they are ${r.relation}. Inbreeding raises the risk of weak or sick young.` : "No close relation found in your records."));
  });
  return h("div", { class: "card" }, h("h2", null, "🧬 Check a pairing"),
    h("p", { class: "muted small" }, "Before mating, check that the two aren't closely related. Works for hens and flocks too."),
    h("div", { class: "form" }, h("label", null, "Female or flock", dam), h("label", null, "Male", sire)), result);
}

function cycleTable() {
  const rows = enabledSpecies().filter((s) => s.gestation_days || s.incubation_days || s.gestation_range);
  return h("div", { class: "card" }, h("h2", null, "📅 Cycles"),
    rows.length ? h("div", { class: "table-wrap" }, h("table", null,
      h("thead", null, h("tr", null, h("th", null, "Species"), h("th", { class: "num" }, "Heat cycle"), h("th", { class: "num" }, "Pregnancy / incubation"), h("th", { class: "num" }, "Weaning"))),
      h("tbody", null, rows.map((s) => h("tr", null,
        h("td", null, `${s.icon} ${s.name}`),
        h("td", { class: "num" }, s.heat_cycle_days ? `${s.heat_cycle_days} days` : s.induced_ovulator ? "on mating" : "—"),
        h("td", { class: "num" }, s.gestation_days ? `${s.gestation_days} days` : s.incubation_days ? `${s.incubation_days} days` : s.gestation_range ? `${s.gestation_range.min}–${s.gestation_range.max} days` : "—"),
        h("td", { class: "num" }, s.weaning_days ? `${s.weaning_days} days` : "—")))))) : empty("📅", "Turn on species to see their cycles."),
    h("p", { class: "hint" }, "Typical values. Change them for your breeds under ", h("a", { href: "#/farm/species" }, "Farm setup › Species"), "."));
}
