// Fish & water: edible and ornamental lots kept apart, water tests with alerts, and the species guide.

import { soldWaiting } from "../waiting.js";
import { api } from "../api.js";
import { h, modal, field, formData, busy, toast, today, fmtDate, empty, label, nameAndCode } from "../ui.js";
import { state, farmPath, species, enabledSpecies, conv } from "../state.js";
import { rerender, go } from "../app.js";
import { addBatchModal } from "./animals.js";

export async function fishPage(el) {
  const [batches, logs] = await Promise.all([api.get(farmPath("/batches")), api.get(farmPath("/water"))]);
  const fishBatches = batches.filter((b) => (species(b.species_id).category || "").startsWith("fish"));
  const edible = fishBatches.filter((b) => species(b.species_id).category === "fish_edible");
  const orn = fishBatches.filter((b) => species(b.species_id).category === "fish_ornamental");

  el.append(h("div", { class: "page-head" },
    h("div", null, h("h1", null, "🐟 Fish & water"), h("p", { class: "sub" }, "Edible and ornamental fish are kept separate. Test water often: the app checks it against each species' needs.")),
    h("div", { class: "row" }, h("button", { class: "btn", onclick: () => waterModal() }, "💧 Water test"), h("button", { class: "btn primary", onclick: () => addBatchModal(fishDefault()) }, "＋ Stock fish"))));

  const lots = (list, title, ico) => h("div", { class: "card" }, h("h2", null, ico, " ", title, h("span", { class: "spacer" }), h("span", { class: "pill" }, list.reduce((s, b) => s + b.live_count, 0).toLocaleString() + " fish")),
    list.length ? h("div", { class: "list" }, list.map((b) => {
      const sp = species(b.species_id);
      return h("a", { class: "item", href: `#/batch/${b.id}` }, h("span", { class: "ico" }, sp.icon),
        h("div", { class: "main-text" }, h("div", { class: "title" }, `${b.tag} · ${sp.name}`), h("div", { class: "meta" }, [label(b.stage), b.location_code, `day ${Math.max(0, Math.round((Date.now() - new Date(b.start_date)) / 864e5))}`].filter(Boolean).join(" · ")), soldWaiting("batch", b.id, true)),
        h("b", null, b.live_count.toLocaleString()));
    })) : empty(ico, `No ${title.toLowerCase()} stocked.`));

  const latest = {};
  for (const l of logs) if (!latest[l.location_id]) latest[l.location_id] = l;
  const waters = state.locations.filter((l) => l.kind === "pond" || l.kind === "tank");

  el.append(h("div", { class: "grid cols-2" }, lots(edible, "Edible fish", "🐟"), lots(orn, "Ornamental fish", "🐠")));
  el.append(h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, "💧 Ponds & tanks: latest water test"),
    waters.length ? h("div", { class: "grid cols-3" }, waters.map((w) => {
      const l = latest[w.id];
      return h("div", { class: "fact" },
        h("div", { class: "row between" }, h("b", null, `${nameAndCode(w)}`), h("button", { class: "btn small", onclick: () => waterModal(w.id) }, "Test")),
        l ? h("div", { class: "small", style: { marginTop: "6px" } },
          h("div", null, [l.temp_c != null && `🌡️ ${conv.cOut(l.temp_c).toFixed(1)}${conv.cUnit()}`, l.ph != null && `pH ${l.ph}`, l.do_mg_l != null && `O₂ ${l.do_mg_l} mg/L`, l.ammonia != null && `NH₃ ${l.ammonia}`].filter(Boolean).join(" · ")),
          h("div", { class: "faint" }, fmtDate(l.date)),
          l.alerts.length ? h("div", { class: "error-text" }, l.alerts.map((a) => h("div", null, "⚠️ " + a))) : h("div", { class: "pos" }, "✅ All within range")) :
          h("div", { class: "faint" }, "No tests yet"));
    })) : empty("💧", "No ponds or tanks yet.", h("button", { class: "btn", onclick: () => go("housing") }, "Add a pond or tank"))));

  el.append(h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, "📚 Species guide"),
    h("p", { class: "muted small" }, "Default values from the open catalog. Values marked ⚠ are typical textbook figures still waiting for a source; you can override any of them for your farm."),
    h("div", { class: "grid cols-3" }, enabledSpecies().filter((s) => (s.category || "").startsWith("fish")).map(guideCard))));
}

function fishDefault() {
  return enabledSpecies().find((s) => (s.category || "").startsWith("fish"))?.id || "";
}

function guideCard(s) {
  const r = (x, unit = "") => x ? `${x.min ?? x.optimal_min}–${x.max ?? x.optimal_max}${unit}` : "—";
  return h("div", { class: "fact" },
    h("div", { class: "row" }, h("span", { style: { fontSize: "1.6rem" } }, s.icon), h("div", null, h("b", null, s.name), h("div", { class: "faint", style: { fontStyle: "italic" } }, s.scientific_name))),
    h("div", { class: "small", style: { marginTop: "8px" } },
      h("div", null, `Breeding: ${label(s.reproduction)}`),
      s.hatch_days ? h("div", null, `Hatch: ${r(s.hatch_days, " days")}`) : null,
      s.gestation_range ? h("div", null, `Gestation: ${r(s.gestation_range, " days")}`) : null,
      h("div", null, `Water: ${r(s.temperature_c, " °C")} · pH ${r(s.ph)}`),
      s.dissolved_oxygen_mg_l ? h("div", null, `Oxygen: ≥ ${s.dissolved_oxygen_mg_l.min} mg/L`) : null,
      s.target_harvest_g ? h("div", null, `Harvest: ${r(s.target_harvest_g, " g")} · FCR ${r(s.fcr)}`) : null,
      s.fish_stages?.length ? h("div", null, `Stages: ${s.fish_stages.map((x) => label(x.name)).join(" → ")}`) : null,
      s.notes ? h("div", { class: "faint", style: { marginTop: "4px" } }, s.notes) : null,
      h("div", { class: s.verified ? "badge-verified" : "badge-unverified", style: { marginTop: "6px" } }, s.verified ? "✔ Sourced" : "⚠ Please verify"),
      (s.sources || []).map((u, i) => h("a", { href: u, target: "_blank", rel: "noopener noreferrer", class: "small", style: { marginRight: "8px" } }, `Source ${i + 1}`))));
}

export function waterModal(locationId = "") {
  const waters = state.locations.filter((l) => l.kind === "pond" || l.kind === "tank");
  if (!waters.length) { toast("Add a pond or tank first (Sheds & ponds)", "warn"); go("housing"); return; }
  const err = h("p", { class: "error-text" });
  const result = h("div");
  const form = h("form", { class: "form" },
    h("div", { class: "two" }, field("location_id", "Pond / tank", { options: waters.map((w) => [w.id, `${nameAndCode(w)}`]), value: locationId }),
      field("date", "Date", { type: "date", value: today(), max: today() })),
    h("div", { class: "three" }, field("temp", `Temperature (${conv.cUnit()})`, { picks: "temp", type: "number", step: "0.1" }), field("ph", "pH", { picks: "ph", type: "number", step: "0.1", min: 0, max: 14 }),
      field("do_mg_l", "Dissolved oxygen (mg/L)", { picks: "oxygen", type: "number", step: "0.1", min: 0 })),
    h("div", { class: "two" }, field("ammonia", "Ammonia (mg/L)", { picks: "ammonia", type: "number", step: "0.01", min: 0 }), field("nitrite", "Nitrite (mg/L)", { picks: "nitrite", type: "number", step: "0.01", min: 0 })),
    field("notes", "Notes"), result, err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Close"), h("button", { class: "btn primary" }, "Save test")));
  const m = modal({ title: "Water test", icon: "💧", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    const n = (k) => (d[k] === "" ? null : Number(d[k]));
    try {
      const saved = await busy(form.querySelector("button.primary"), () => api.post(farmPath("/water"), {
        location_id: d.location_id, date: d.date, temp_c: d.temp === "" ? null : Math.round(conv.cIn(Number(d.temp)) * 10) / 10,
        ph: n("ph"), do_mg_l: n("do_mg_l"), ammonia: n("ammonia"), nitrite: n("nitrite"), notes: d.notes,
      }));
      if (saved.alerts.length) {
        result.replaceChildren(h("div", { class: "banner alert" }, "⚠️", h("div", null, saved.alerts.map((a) => h("div", null, a)))));
        toast("⚠️ Water needs attention", "warn");
      } else {
        m.close();
        toast("💧 Water is within range for the fish there");
        rerender();
      }
    } catch (ex) { err.textContent = ex.message; }
  });
}
