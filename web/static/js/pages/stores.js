// Fodder and compost: vermicompost beds and compost heaps (watered, turned, harvested, used or sold),
// and fodder stores (silage, hay, straw, cut green fodder) with how long they last for the farm's animals.

import { api, newId, postQueued } from "../api.js";
import { h, modal, field, formData, busy, toast, today, fmtDate, relDays, empty, label, money, toMinor, callName, nameAndCode, sections, listTabs, nDays } from "../ui.js";
import { farmPath, isManager, cur } from "../state.js";
import { notesCard } from "./notes.js";
import { writtenCard } from "./written.js";
import { soldWaiting } from "../waiting.js";
import { rerender, go, markNav } from "../app.js";
import { correctable, holdHint } from "./correct.js";

const LOG = {
  water: ["💧", "Watered"], turn: ["🔄", "Turned"], add: ["➕", "Added"], harvest: ["🧺", "Harvested"], use: ["🥄", "Used"],
  sell: ["🏷️", "Sold"], spoil: ["🗑️", "Spoilt or lost"], note: ["📝", "Note"],
};
const STAGE = { making: "⏳ Making", ready: "✅ Ready", in_use: "🟢 In use", empty: "⚪ Empty", closed: "— Closed" };
const kg = (v) => `${Number(v || 0).toLocaleString(undefined, { maximumFractionDigits: 1 })} kg`;
const days = (d) => d == null ? "—" : `${d} day${d === 1 ? "" : "s"}`;

// storesPage shows the fodder (with the feed), the compost (with the crops), or both.
export async function storesPage(el, only = "") {
  const data = await api.get(farmPath("/stores"));
  const s = data.stores, b = s.fodder;
  el.append(h("div", { class: "page-head" },
    h("div", null, h("h1", null, only === "fodder" ? "🌾 Fodder" : only === "compost" ? "🪱 Compost" : "🪱 Fodder & compost"),
      h("p", { class: "sub" }, { fodder: "Silage, hay, straw and green fodder, and how long it lasts", compost: "Vermicompost and compost for your plots" }[only] || "Vermicompost, compost, silage, hay and green fodder")),
    isManager() ? h("div", { class: "row" },
      only === "fodder" ? null : h("button", { class: "btn primary", onclick: () => storeModal(null, s, "compost") }, "＋ Compost bed"),
      only === "compost" ? null : h("button", { class: "btn primary", onclick: () => storeModal(null, s, "fodder") }, "＋ Fodder store")) : null));

  el.append(h("div", { class: "stats stagger" },
    only === "compost" ? null : stat("🌿", b.green_left_kg ? days(b.green_days) : "None now", "Green fodder lasts", `${kg(b.green_left_kg)} for ${kg(b.green_need_kg)} a day${b.green_coming_kg ? ` · ${kg(b.green_coming_kg)} silage fermenting` : ""}`),
    only === "compost" ? null : stat("🌾", b.dry_left_kg ? days(b.dry_days) : "None now", "Dry fodder lasts", `${kg(b.dry_left_kg)} for ${kg(b.dry_need_kg)} a day`),
    only === "fodder" ? null : stat("🪱", kg(b.compost_left_kg), "Compost to use", [b.compost_ready ? `${b.compost_ready} ready to harvest` : null, b.compost_making ? `${b.compost_making} making` : null].filter(Boolean).join(" · ") || (s.stores.some((x) => x.group === "compost") ? "from your beds" : "no beds yet"))));

  for (const [group, title, ico] of [["compost", "Compost and vermicompost", "🪱"], ["fodder", "Fodder stores", "🌾"]]) {
    if (only && only !== group) continue;
    const items = s.stores.filter((x) => x.group === group);
    el.append(h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, `${ico} ${title}`),
      items.length ? storeTabs(group, items)
        : empty(ico, group === "compost" ? "No beds yet. Turn dung and crop waste into compost for your plots." : "No fodder recorded yet. Add silage pits, hay or green fodder to see how long it lasts.")));
  }

  if (only !== "compost") el.append(h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, "🐄 What the animals eat"),
    b.needs.length ? h("table", { class: "table" },
      h("thead", null, h("tr", null, h("th", null, "Animals"), h("th", null, "Head"), h("th", null, "Green a day"), h("th", null, "Dry a day"))),
      h("tbody", null, b.needs.map((n) => h("tr", null, h("td", null, label(n.species)), h("td", null, String(n.head)), h("td", null, kg(n.green_kg)), h("td", null, kg(n.dry_kg))))))
      : h("p", { class: "muted" }, "No cattle, buffaloes, goats, sheep, horses or rabbits on the farm."),
    h("p", { class: "faint small", style: { marginTop: "10px" } }, b.note, " ",
      b.sources.flatMap((u, i) => [i ? ", " : "Sources: ", h("a", { href: u, target: "_blank", rel: "noopener" }, new URL(u).hostname)]))));

  el.append(h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, "📖 Guide"),
    h("div", { class: "list" }, s.kinds.filter((k) => !only || k.group === only).map((k) => h("div", { class: "item" }, h("span", { class: "ico" }, k.icon),
      h("div", { class: "main-text" }, h("div", { class: "title" }, k.name),
        h("div", { class: "meta" }, [k.ready_days ? `ready in about ${nDays(k.ready_days)}` : "ready at once", k.water_every_days ? `check moisture every ${nDays(k.water_every_days)}` : null,
          k.turn_every_days ? `turn every ${nDays(k.turn_every_days)}` : null].filter(Boolean).join(" · ")),
        h("div", { class: "small" }, k.note), k.verified ? null : h("div", { class: "faint small" }, "Typical value: please verify")))))));
}

function storeTabs(group, items) {
  const parts = [["use", "Ready to use", ["ready", "in_use"]], ["making", "Making", ["making"]], ["done", "Finished", ["empty", "closed"]]].map(([k, n, st]) => [k, n, items.filter((x) => st.includes(x.stage))]).filter((p) => p[2].length);
  const draw = (list) => h("div", { class: "list" }, list.map(storeRow));
  return parts.length > 1 ? listTabs("stores-" + group, parts, draw) : draw(items);
}

function stat(ico, value, lbl, meta) {
  return h("div", { class: "stat" }, h("span", { class: "big-ico" }, ico), h("div", { class: "num", style: { fontSize: "1.35rem" } }, value), h("div", { class: "lbl" }, lbl), h("div", { class: "meta" }, meta || ""));
}

function fact(k, v) { return h("div", { class: "fact" }, h("div", { class: "k" }, k), h("div", { class: "v" }, v ?? "—")); }

function storeRow(x) {
  const bits = [x.kind_name, x.crop, x.site].filter(Boolean).join(" · ");
  const next = x.stage === "making" && x.ready_on ? `ready ${relDays(x.ready_on)}` : x.left_kg ? `${kg(x.left_kg)} left` : null;
  const todo = [x.next_water && x.next_water <= today() ? "💧 check moisture" : null, x.next_turn && x.next_turn <= today() ? "🔄 turn it" : null].filter(Boolean).join(" · ");
  return h("a", { class: "item" + (x.stage === "closed" || x.stage === "empty" ? " faint" : ""), href: `#/store/${x.id}` },
    h("span", { class: "ico" }, x.icon),
    h("div", { class: "main-text" }, h("div", { class: "title" }, `${nameAndCode(x)}`), h("div", { class: "meta" }, bits), soldWaiting("store", x.id, true),
      todo ? h("div", { class: "small warn-text" }, todo) : null),
    h("div", { class: "right small" }, STAGE[x.stage] || x.stage, next ? h("div", { class: "faint" }, next) : null));
}

// ---------- One heap or store ----------

export async function storeProfile(el, id) {
  const [data, all] = await Promise.all([api.get(farmPath(`/stores/${id}`)), api.get(farmPath("/stores"))]);
  const x = data.store, compost = x.group === "compost";
  const open = x.stage !== "closed";
  markNav(x.group === "fodder" ? "stock" : "crops");
  el.append(h("div", { class: "page-head" },
    h("div", null, h("a", { href: compost ? "#/compost" : "#/fodder", class: "small" }, compost ? "← Compost" : "← Fodder"),
      h("h1", null, `${x.icon} ${nameAndCode(x)}`),
      h("p", { class: "sub" }, [x.kind_name, x.crop, x.site, STAGE[x.stage]].filter(Boolean).join(" · "))),
    h("div", { class: "row" },
      open && compost ? (() => { const [t, l] = { ready: ["harvest", "🧺 Harvest"], making: ["water", "💧 Watered"] }[x.stage] || ["use", "🥄 Used"]; return h("button", { class: "btn primary", onclick: () => logModal(x, t) }, l); })() : null,
      open && compost && x.stage === "making" ? h("button", { class: "btn", onclick: () => logModal(x, "turn") }, "🔄 Turned") : null,
      open && !compost ? h("button", { class: "btn primary", onclick: () => logModal(x, "use") }, "🥄 Fed") : null,
      open ? h("button", { class: "btn", onclick: () => logModal(x, compost ? "use" : "add") }, "📝 Log") : null,
      isManager() ? h("button", { class: "btn", onclick: () => storeModal(x, all.stores, x.group) }, "✏️ Edit") : null)));

  const todo = [];
  if (x.next_water && x.next_water <= today()) todo.push("💧 Check that the bed is damp, like a squeezed sponge, and water it if it is dry.");
  if (x.next_turn && x.next_turn <= today()) todo.push("🔄 Time to turn the heap so air gets in.");
  if (compost && x.stage === "ready") todo.push("🧺 It should be ready: dark, crumbly and smelling of earth. Stop watering a few days before, then harvest.");
  if (todo.length) el.append(h("div", { class: "card warn-card" }, todo.map((t) => h("p", null, t))));
  const subject = { type: "store", id: x.id, label: nameAndCode(x) };
  el.append(sections([["overview", "Overview", h("div", { class: "grid cols-2" },
    h("div", { class: "card" }, h("h2", null, "📋 Details"),
      h("div", { class: "facts" },
        fact(compost ? "Started" : "Made or brought in", `${fmtDate(x.started_on)} (${nDays(x.age_days)} ago)`),
        fact("Ready", x.ready_on ? (x.ready_on > today() ? relDays(x.ready_on) : fmtDate(x.ready_on)) : "at once"),
        fact(compost ? "Material in" : "Amount at start", kg(x.input_kg)),
        compost ? fact("Worms", x.worms_kg ? kg(x.worms_kg) : "—") : null,
        compost ? fact("Last watered", x.last_water ? fmtDate(x.last_water) : "—") : null,
        compost && x.next_turn ? fact("Turn next", relDays(x.next_turn)) : null),
      x.notes ? h("p", { class: "small", style: { marginTop: "10px" } }, x.notes) : null),
    h("div", { class: "card" }, h("h2", null, compost ? "🧺 Compost" : "⚖️ Stock"),
      h("div", { class: "facts" },
        fact(compost ? "Harvested" : "Made, bought or added", kg(x.made_kg)), fact("Used", kg(x.used_kg)), fact("Sold", kg(x.sold_kg)),
        fact("Spoilt", kg(x.spoilt_kg)), fact("Left", kg(x.left_kg)), !compost ? fact("Used a day (last 2 weeks)", kg(x.use_per_day_kg)) : null), soldWaiting("store", x.id)))], ["history", "History", historyCard(data.logs)], ["notes", "Notes", open ? notesCard(subject) : null, writtenCard(subject)]]));
}

function historyCard(logs) {
  const detail = (l) => {
    const d = l.data || {};
    return [l.qty_kg ? kg(l.qty_kg) : null, d.for ? `for ${d.for}` : null, d.price_minor ? `sold for ${money(d.price_minor, cur())}` : null,
      d.cost_minor ? `cost ${money(d.cost_minor, cur())}` : null].filter(Boolean).join(" · ");
  };
  return h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, "🕘 Record"),
    logs.length ? h("div", { class: "timeline" }, holdHint(), logs.slice(0, 80).map((l) =>
      correctable(h("div", { class: "tl" + (l.voided_at ? " voided" : ""), "data-ico": (LOG[l.type] || LOG.note)[0] },
        h("div", { class: "what" }, (LOG[l.type] || LOG.note)[1]),
        detail(l) ? h("div", { class: "detail" }, detail(l)) : null,
        l.notes ? h("div", { class: "detail" }, l.notes) : null,
        h("div", { class: "by" }, `${fmtDate(l.date)} · ${l.created_by_name}`, l.voided_at ? ` · void: ${l.void_reason}` : "")), "store", l, `${(LOG[l.type] || LOG.note)[1]} · ${fmtDate(l.date)}`))) : empty("📝", "Nothing logged yet."));
}

// ---------- Forms ----------

export function storeModal(existing, s, group) {
  const x = existing || {};
  const kinds = s.kinds.filter((k) => k.group === group);
  const err = h("p", { class: "error-text" });
  const compost = group === "compost";
  const form = h("form", { class: "form" },
    existing ? null : field("kind", "Kind", { options: kinds.map((k) => [k.id, `${k.icon} ${k.name}`]), value: kinds[0]?.id }),
    h("div", { class: "two" },
      field("name", "Name (optional)", { picks: "bed_name", value: x.name, placeholder: compost ? "e.g. Bed 1" : "e.g. Pit near the shed" }),
      field("site", "Where", { picks: "site", value: x.site })),
    field("crop", compost ? "Made from" : "Fodder crop", { picks: compost ? "compost_from" : "fodder_crop", value: x.crop, placeholder: compost ? "e.g. cow dung and dry leaves" : "e.g. maize, CO-4 grass, paddy straw" }),
    h("div", { class: "two" },
      field("started_on", compost ? "Started on" : "Made or brought in on", { type: "date", value: x.started_on || today(), max: today() }),
      field("ready_on", "Ready on (leave empty for the usual)", { type: "date", value: x.ready_on || "" })),
    h("div", { class: "two" },
      field("input_kg", compost ? "Material put in (kg)" : "Amount (kg)", { picks: "kg_big", inputmode: "decimal", value: x.input_kg ?? "" }),
      compost ? field("worms_kg", "Worms added (kg, vermicompost)", { picks: "worms", inputmode: "decimal", value: x.worms_kg ?? "" }) : h("div")),
    existing ? field("status", "Status", { options: [["active", "In use"], ["closed", "Closed (finished or failed)"]], value: x.status }) : null,
    field("notes", "Notes", { type: "textarea", value: x.notes }),
    err,
    h("div", { class: "modal-foot" }, h("button", { class: "btn primary", type: "submit" }, existing ? "Save" : "Add")));
  const m = modal({ title: existing ? `Edit ${callName(x)}` : compost ? "Add a compost bed" : "Add a fodder store", icon: compost ? "🪱" : "🌾", body: form, wide: true });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    const n = (v) => v === "" || v === undefined ? 0 : Number(v);
    if (![d.input_kg, d.worms_kg].every((v) => v === undefined || v === "" || (Number.isFinite(Number(v)) && Number(v) >= 0))) { err.textContent = "Amounts must be numbers"; return; }
    const body = { ...d, input_kg: n(d.input_kg), worms_kg: n(d.worms_kg), ready_on: d.ready_on || null };
    try {
      const saved = await busy(form.querySelector("button[type=submit]"), () => existing ? api.put(farmPath(`/stores/${x.id}`), body) : api.post(farmPath("/stores"), body));
      m.close();
      toast(existing ? "✅ Saved" : `✅ ${saved.code} added`);
      if (existing) rerender(); else go(`store/${saved.id}`);
    } catch (ex) { err.textContent = ex.message; }
  });
}

export function logModal(x, type) {
  const compost = x.group === "compost";
  const types = Object.entries(LOG).filter(([k]) => compost || !["water", "turn", "harvest"].includes(k));
  const err = h("p", { class: "error-text" });
  const extra = h("div");
  const typeSel = field("type", "What", { options: types.map(([k, [i, l]]) => [k, `${i} ${l}`]), value: type });
  const draw = () => {
    extra.replaceChildren();
    const t = typeSel.querySelector("select").value;
    if (["add", "harvest", "use", "sell", "spoil"].includes(t)) extra.append(field("qty_kg", "How many kg", { picks: "kg_day", inputmode: "decimal", required: true }));
    if (t === "use") extra.append(field("for", compost ? "Used on (plot or crop)" : "Fed to", { picks: compost ? "used_on" : "fed_to", placeholder: compost ? "e.g. PLT-01 tomato" : "e.g. cows" }));
    if (t === "sell" && isManager()) extra.append(field("price", `Sold for (${cur()}, optional)`, { picks: "money", hint: "Adds the income" }));
    if (t === "add" && isManager()) extra.append(field("cost", `Cost (${cur()}, if bought)`, { picks: "money" }));
  };
  typeSel.querySelector("select").addEventListener("change", draw);
  draw();
  const form = h("form", { class: "form" }, typeSel, field("date", "When", { type: "date", value: today(), max: today() }), extra,
    field("notes", "Notes", { type: "textarea" }), err,
    h("div", { class: "modal-foot" }, h("button", { class: "btn primary", type: "submit" }, "Save")));
  const m = modal({ title: `${callName(x)}: log`, icon: x.icon, body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    const data = {};
    let qty = 0;
    if (d.qty_kg !== undefined) {
      qty = Number(d.qty_kg);
      if (!Number.isFinite(qty) || qty <= 0) { err.textContent = "Give how many kg"; return; }
    }
    if (d.for) data.for = d.for;
    for (const [k, out] of [["price", "price_minor"], ["cost", "cost_minor"]]) {
      if (!d[k]) continue;
      const v = toMinor(d[k], cur());
      if (v === null) { err.textContent = "Amounts must be numbers"; return; }
      if (v) data[out] = v;
    }
    try {
      const r = await busy(form.querySelector("button[type=submit]"), () => postQueued(farmPath(`/stores/${x.id}/logs`), { id: newId(), type: d.type, date: d.date, qty_kg: qty, notes: d.notes, data }));
      m.close();
      toast(r.queued ? "📴 Saved offline: will sync" : "✅ Logged");
      if (!r.queued) rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}
