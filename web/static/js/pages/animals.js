// Animals: list by species, add animal / batch, and the profile page for one animal or batch.

import { api } from "../api.js";
import { h, clear, modal, field, formData, busy, toast, today, label, money, toMinor, fmtDate, age, relDays, daysFromToday, empty, confirmBox, callName, nameAndCode, sections, listTabs, filled, pickTab, keepInView, nDays } from "../ui.js";
import { state, farmPath, species, enabledSpecies, isManager, locationOptions, locationLabel, conv, cur } from "../state.js";
import { go, query, rerender, showKind } from "../app.js";
import { notesCard } from "./notes.js";
import { writtenCard } from "./written.js";
import { helpCard, sellCard } from "./help.js";
import { soldWaiting } from "../waiting.js";
import { eventModal, animalEvents, batchEvents, eventIcon, eventName } from "./events.js";
import { growthCard } from "./growth.js";
import { animalWork } from "./worklog.js";
import { familyCard, parentsFields } from "./family.js";
import { vaccineChart } from "./health.js";
import { addMoneyModal } from "./money.js";

// The growth card goes right under the profile's first card.
async function withGrowth(el, id, body) {
  await body(el, id);
  const g = await growthCard(id).catch(() => null);
  if (g) (el.querySelector("[data-growth]") || el).append(g);
}

// ---------- List ----------

export async function animalsPage(el) {
  const q = query();
  let sp = q.get("species") || "";
  const status = q.get("status") || "";
  const enabled = enabledSpecies();
  const counts = (await api.get(farmPath("/dashboard"))).counts;

  const head = h("div", { class: "page-head" },
    h("div", null, h("h1", null, "🐾 Animals"), h("p", { class: "sub" }, "Every animal, flock and fish lot on the farm. Tap one to see its full record.")),
    h("div", { class: "row" },
      h("button", { class: "btn", onclick: () => addBatchModal(sp) }, "👥 Add batch"),
      h("button", { class: "btn primary", onclick: () => addAnimalModal(sp) }, "＋ Add animal")));

  const chips = h("div", { class: "tabs list-tabs", role: "tablist" });
  const body = h("div", { class: "stack" });
  const search = h("input", { type: "search", placeholder: "Filter by ID, name or breed…", style: { maxWidth: "320px" } });
  const left = status === "past", FIRST = { quarantine: "sick", lactating: "milk", died: "dead", slaughtered: "dead", given_away: "gone", removed: "gone" }[status] || status;
  let first = FIRST && !left; // a link to one status opens its tab once
  // Of those on the farm: by age, in the animal's own words when one kind is picked, then who is in milk, pregnant or sick. Of those
  // that left: how. A flock counts as its birds. Tabs with nobody in them are left out.
  const partsOf = (animals, batches) => {
    const all = [...batches, ...animals], of = (...st) => all.filter((x) => st.includes(x.status)), heads = (l) => l.reduce((n, x) => n + (x.stage === "incubating" ? 0 : x.live_count ?? 1), 0);
    if (left) return filled([["all", "All", all], ["sold", "Sold", of("sold")], ["dead", "Dead", of("died", "slaughtered")], ["gone", "Given or removed", of("given_away", "removed")]]);
    const ages = [["baby", "Little ones"], ["young", "Young ones"], ["adult", "Adults"], ["", "Age not known"]].map(([id, name]) => { const l = all.filter((x) => (x.age_group || "") === id); return ["age-" + id, (sp && id && l[0]?.age_name) || name, l]; }).filter((p) => p[2].length);
    return filled([["all", "All", all], ...(ages.length > 1 ? ages : []), ["milk", "In milk", of("lactating")], ["pregnant", "Pregnant", of("pregnant")], ["sick", "Sick or apart", of("sick", "quarantine")]]).map((p) => [...p, heads(p[2])]);
  };

  const drawChips = () => {
    showKind(sp);
    clear(chips).append(h("button", { role: "tab", class: !sp ? "on" : "", "aria-selected": String(!sp), onclick: () => { sp = ""; drawChips(); load(); } }, "All"),
      ...enabled.map((s) => h("button", { role: "tab", class: sp === s.id ? "on" : "", "aria-selected": String(sp === s.id), onclick: () => { sp = s.id; drawChips(); load(); } },
        s.icon, " ", s.name, h("span", { class: "n" }, String(counts[s.id]?.total || 0)))));
    keepInView(chips);
  };

  let timer;
  search.addEventListener("input", () => { clearTimeout(timer); timer = setTimeout(load, 200); });

  async function load() {
    const qs = new URLSearchParams();
    if (sp) qs.set("species", sp);
    if (search.value.trim()) qs.set("q", search.value.trim());
    const aqs = new URLSearchParams(qs);
    const bqs = new URLSearchParams(qs);
    if (left) { aqs.set("status", "past"); bqs.set("status", "past"); }
    const [allAnimals, allBatches, pics] = await Promise.all([api.get(farmPath("/animals?" + aqs)), api.get(farmPath("/batches?" + bqs)),
      api.get(farmPath("/photos/latest")).catch(() => ({}))]);
    // The profile picture (newest photo) beside each row, or the species icon.
    const pic = (key, icon) => pics[key] ? h("img", { class: "list-pic", src: farmPath(`/photos/${pics[key]}`), alt: "", loading: "lazy" }) : icon;
    clear(body);
    if (!allAnimals.length && !allBatches.length) {
      body.append(h("div", { class: "card" }, empty(sp ? species(sp).icon : "🐾", left ? "No animals have left the farm yet." : "No animals here yet.")));
      return;
    }
    const parts = partsOf(allAnimals, allBatches), key = left ? "animals-past" : "animals";
    if (first) { pickTab(key, FIRST); first = false; }
    const show = (rows) => {
      const body = h("div", { class: "stack" }), animals = rows.filter((x) => allAnimals.includes(x)), batches = rows.filter((x) => allBatches.includes(x));
    if (batches.length) {
      body.append(h("div", { class: "card" }, h("h2", null, "👥 Batches, flocks and fish lots"),
        h("div", { class: "list stagger" }, batches.map((b) => {
          const s = species(b.species_id);
          return h("a", { class: "item", href: `#/batch/${b.id}` }, h("span", { class: "ico" }, pic(`batch|${b.id}`, s.icon)),
            h("div", { class: "main-text" }, h("div", { class: "title" }, nameAndCode(b)),
              h("div", { class: "meta" }, [s.name, b.stage && label(b.stage), b.location_code, `since ${fmtDate(b.start_date)}`].filter(Boolean).join(" · ")), b.status === "active" ? soldWaiting("batch", b.id, true) : null),
            h("div", { class: "center" }, h("div", { style: { fontWeight: 800, fontSize: "1.3rem" } }, b.live_count.toLocaleString()), h("div", { class: "faint" }, b.stage === "incubating" ? "eggs" : "head")),
            b.status !== "active" ? h("span", { class: "pill closed" }, b.status) : null);
        }))));
    }
    if (animals.length) {
      body.append(h("div", { class: "card" }, h("h2", null, `🏷️ Individual animals (${animals.length})`),
        h("div", { class: "table-wrap" }, h("table", null,
          h("thead", null, h("tr", null, ["", "Name", "ID / tag", "Breed", "Sex", "Age", "Location", "Status"].map((t) => h("th", null, t)))),
          h("tbody", null, animals.map((a) => {
            const s = species(a.species_id);
            return h("tr", { style: { cursor: "pointer" }, onclick: () => go(`animal/${a.id}`) },
              h("td", { style: { fontSize: "1.4rem" } }, pic(`animal|${a.id}`, s.icon)),
              h("td", null, h("a", { href: `#/animal/${a.id}`, style: { fontWeight: 700, whiteSpace: "nowrap" } }, callName(a))),
              h("td", null, [a.nickname && a.tag, a.own_tag].filter(Boolean).join(" · ") || "—"),
              h("td", null, a.breed || "—"),
              h("td", null, a.sex === "female" ? "♀" : a.sex === "male" ? "♂" : "?"),
              h("td", null, age(a.dob)),
              h("td", null, a.location_code || "—"),
              h("td", null, h("span", { class: "pill " + a.status }, label(a.status)), soldWaiting("animal", a.id, true)));
          }))))));
    }
      return body;
    };
    body.append(parts.length > 1 ? listTabs(key, parts, show) : show(parts[0][2]));
  }

  el.append(head, h("div", { class: "row", style: { marginBottom: "12px" } }, search), chips, body);
  drawChips();
  await load();
}

// ---------- Add forms ----------

// Every species, the farm's own first; adding the first animal or batch of a new one turns it on for the farm.
const KIND = { fish_edible: "edible fish", fish_ornamental: "ornamental fish" };
function speciesOptions(filter) {
  return [...state.species].filter(filter).sort((a, b) => (b.enabled ? 1 : 0) - (a.enabled ? 1 : 0))
    .map((s) => [s.id, `${s.icon} ${s.name}${KIND[s.category] ? " · " + KIND[s.category] : ""}`]);
}

// A flock of sheep and single named ones can be kept side by side. Dogs and horses are always kept one by one.
const inGroups = (s) => s.category === "livestock" && !["dog", "horse"].includes(s.id);

// birds asks for a breeding bird with its own ID: a rooster, hen, drake…
export function addAnimalModal(preset = "", birds = false) {
  // Opened from one kind's list, the new one is of that kind.
  const all = speciesOptions((s) => birds ? s.category === "poultry" : s.mode === "individual" || s.category === "livestock" || s.id === preset);
  const mine = all.filter((o) => o[0] === preset), opts = mine.length ? mine : all;
  const err = h("p", { class: "error-text" });
  const def = opts.find((o) => o[0] === preset) ? preset : (opts.find((o) => species(o[0]).mode === "individual") || opts[0])[0];
  // With more than one kind on the farm it starts empty, so that saving too soon can't add the wrong animal.
  const ask = !preset && opts.filter((o) => species(o[0]).enabled).length !== 1;
  const speciesSel = field("species_id", "Species", { options: ask ? [["", "Choose"], ...opts] : opts, value: ask ? "" : def, required: true }), placeWrap = h("div"), breedWrap = h("div");
  const drawPlace = () => { clear(breedWrap).append(field("breed", "Breed", { picks: "breed:" + speciesSel.querySelector("select").value, placeholder: "e.g. Gir, Murrah, Boer" })); clear(placeWrap).append(field("location_id", "Location", { options: locationOptions(speciesSel.querySelector("select").value) })); };
  speciesSel.querySelector("select").addEventListener("change", drawPlace);
  drawPlace();
  const form = h("form", { class: "form" },
    h("div", { class: "two" }, speciesSel,
      field("sex", "Sex", { options: [["female", "Female ♀"], ["male", "Male ♂"], ["unknown", "Not sure"]] })),
    h("div", { class: "two" }, field("nickname", "Name (optional)", { placeholder: "e.g. Lakshmi" }), field("own_tag", "Your ear tag / govt ID (optional)")),
    h("div", { class: "two" }, breedWrap, placeWrap),
    h("div", { class: "two" }, field("dob", "Date of birth", { type: "date", max: today() }), h("label", null, h("input", { type: "checkbox", name: "dob_estimated" }), " Date of birth is a guess")),
    h("div", { class: "two" },
      field("source", "How it came", { options: [["purchased", "Bought"], ["born", "Born here"], ["gift", "Gift"]] }),
      field("date", "Date added / bought", { type: "date", value: today(), max: today() })),
    isManager() ? h("div", { class: "two" },
      field("price", `Price paid (${cur()}, optional)`, { picks: "money", inputmode: "decimal", placeholder: "0" }),
      field("purchase_kind", "Count price as", { options: [["setup", "Setup cost (starting stock)"], ["running", "Running cost"]] })) : null,
    field("notes", "Notes", { type: "textarea" }),
    h("p", { class: "hint" }, "The app gives it the next ID automatically, e.g. COW-26-0004."),
    err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Add animal")));
  const m = modal({ title: birds ? "Add a breeding bird" : "Add an animal", icon: birds ? "🐓" : "🐄", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    try {
      const price = d.price ? toMinor(d.price, cur()) : 0;
      if (price === null) throw new Error("Price must be a number");
      const a = await busy(form.querySelector("button.primary"), () => api.post(farmPath("/animals"), {
        species_id: d.species_id, sex: d.sex, nickname: d.nickname, own_tag: d.own_tag, breed: d.breed,
        location_id: d.location_id || null, dob: d.dob || null, dob_estimated: d.dob_estimated, source: d.source, date: d.date,
        notes: d.notes, purchase_price_minor: price, purchase_kind: d.purchase_kind || "setup",
      }));
      m.close();
      toast(`${species(a.species_id).icon} ${a.tag} added`);
      go(`animal/${a.id}`);
    } catch (ex) { err.textContent = ex.message; }
  });
}

export function addBatchModal(preset = "") {
  const opts = speciesOptions((s) => s.mode === "batch" || inGroups(s));
  const err = h("p", { class: "error-text" });
  const def = opts.find((o) => o[0] === preset) ? preset : (opts.find((o) => species(o[0]).mode === "batch") || opts[0])[0];
  const stageWrap = h("div");
  const purposeWrap = h("div"), placeWrap = h("div");
  const parentsWrap = h("div");
  let parents = null;
  const info = h("div", { class: "hint" });
  const speciesSel = field("species_id", "Species", { options: opts, value: def, required: true });
  const drawSpecies = () => {
    const s = species(speciesSel.querySelector("select").value);
    clear(placeWrap).append(field("location_id", s.category.startsWith("fish") ? "Pond / tank" : "Shed / pen", { options: locationOptions(s.id) }));
    clear(stageWrap).append(field("stage", "Stage now", { required: true, value: "", options: [["", "Choose"], ...(s.stages?.length ? s.stages : ["growing"]).map((x) => [x, label(x)])] }));
    clear(purposeWrap).append(s.purposes ? field("purpose", "Purpose", { options: s.purposes }) : field("purpose", "Purpose (optional)", { picks: "purpose", placeholder: "e.g. grow-out, breeding, sale" }));
    const bits = [];
    if (s.incubation_days) bits.push(`Incubation ${nDays(s.incubation_days)}${s.incubation_note ? ` (${s.incubation_note})` : ""}. Choose "incubating" to track eggs until they hatch.`);
    if (s.temperature_c) bits.push(`Water ${s.temperature_c.optimal_min}–${s.temperature_c.optimal_max} °C`);
    if (s.ph) bits.push(`pH ${s.ph.min}–${s.ph.max}`);
    if (s.target_harvest_g) bits.push(`harvest ${s.target_harvest_g.min}–${s.target_harvest_g.max} g`);
    info.textContent = bits.join(" · ");
    parents = null;
    clear(parentsWrap);
    if (!s.category.startsWith("fish")) parentsWrap.append(h("details", { class: "more", ontoggle: async (e) => {
      if (!e.target.open || parents) return;
      const mine = await parentsFields(s.id);
      if (e.target.isConnected) { parents = mine; e.target.append(mine.el); }
    } }, h("summary", null, "👪 Parents (rooster, hens or the flock it was bred from)")));
  };
  speciesSel.querySelector("select").addEventListener("change", drawSpecies);
  const form = h("form", { class: "form" },
    h("div", { class: "two" }, speciesSel, field("live_count", "How many (or eggs set)", { picks: "count", type: "number", min: 0, step: 1, required: true, inputmode: "numeric" })),
    info,
    h("div", { class: "two" }, stageWrap, purposeWrap),
    h("div", { class: "two" }, field("name", "Name (optional)", { picks: "batch_name", placeholder: "e.g. March layers, Pond 2 tilapia" }), placeWrap),
    h("div", { class: "two" }, field("start_date", "Start date", { type: "date", value: today(), max: today() }),
      isManager() ? field("cost", `What they cost (${cur()})`, { picks: "money", inputmode: "decimal", placeholder: "0" }) : h("span")),
    isManager() ? field("cost_kind", "Count cost as", { options: [["running", "Running cost"], ["setup", "Setup cost (starting stock)"]] }) : null,
    field("born_on", "Hatched or born on (if older when they arrived)", { type: "date", max: today() }),
    h("p", { class: "hint" }, "Vaccines follow the age of the animals. Leave it empty if they were hatched or born on the start date."),
    parentsWrap,
    err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Start batch")));
  drawSpecies();
  const m = modal({ title: "Add a batch, flock or fish lot", icon: "👥", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    try {
      const cost = d.cost ? toMinor(d.cost, cur()) : 0;
      if (cost === null) throw new Error("Cost must be a number");
      const b = await busy(form.querySelector("button.primary"), () => api.post(farmPath("/batches"), {
        species_id: d.species_id, live_count: Number(d.live_count), stage: d.stage, purpose: d.purpose, name: d.name,
        location_id: d.location_id || null, start_date: d.start_date, cost_minor: cost, cost_kind: d.cost_kind || "running",
        born_on: d.born_on || null, ...(parents ? parents.read() : {}),
      }));
      m.close();
      toast(`${species(b.species_id).icon} ${b.tag} started`);
      go(`batch/${b.id}`);
    } catch (ex) { err.textContent = ex.message; }
  });
}

// ---------- Profile pieces ----------

// shrinkPhoto resizes a photo to at most 800 px and re-encodes it as JPEG, which also drops EXIF and GPS data.
async function shrinkPhoto(file) {
  const bmp = await createImageBitmap(file).catch(() => null);
  if (!bmp) throw new Error("That file isn't a photo the browser can read.");
  const scale = Math.min(1, 800 / Math.max(bmp.width, bmp.height));
  const c = document.createElement("canvas");
  c.width = Math.round(bmp.width * scale);
  c.height = Math.round(bmp.height * scale);
  c.getContext("2d").drawImage(bmp, 0, 0, c.width, c.height);
  bmp.close?.();
  return c.toDataURL("image/jpeg", 0.8);
}

// photosCard shows an animal's or batch's photos (newest first) with a button to add one.
function photosCard(type, id) {
  const box = h("div", { class: "photos" });
  const input = h("input", { type: "file", accept: "image/*", capture: "environment", hidden: true });
  const card = h("div", { class: "card" }, h("h2", null, "📸 Photos"), box,
    h("div", { class: "actions" }, h("button", { class: "btn small", onclick: () => input.click() }, "📷 Add a photo")), input);
  const load = async () => {
    const list = await api.get(farmPath(`/photos?subject_type=${type}&subject_id=${id}`)).catch(() => []);
    clear(box);
    if (!list.length) box.append(h("p", { class: "faint" }, "No photos yet. A clear side view helps tell similar animals apart."));
    for (const p of list) {
      box.append(h("figure", null,
        h("img", { src: farmPath(`/photos/${p.id}`), alt: `Photo from ${fmtDate(p.taken_on)}`, loading: "lazy", onclick: (e) => window.open(e.target.src, "_blank") }),
        h("figcaption", { class: "faint" }, fmtDate(p.taken_on),
          isManager() ? h("button", { class: "link", title: "Remove this photo", onclick: async () => {
            if (!(await confirmBox("Remove this photo?"))) return;
            await api.del(farmPath(`/photos/${p.id}`)); load();
          } }, " ✕") : null)));
    }
  };
  input.addEventListener("change", async () => {
    const f = input.files?.[0];
    input.value = "";
    if (!f) return;
    try {
      const image = await shrinkPhoto(f);
      await api.post(farmPath("/photos"), { subject_type: type, subject_id: id, image });
      toast("📸 Photo added");
      load();
    } catch (e) { toast(e.message, "warn"); }
  });
  load();
  return card;
}

function qrBlock(tag) {
  const src = farmPath(`/qr?tag=${encodeURIComponent(tag)}`);
  return h("div", { class: "qr" },
    h("img", { src, alt: `QR code for ${tag}`, title: "Print a QR label", onclick: () => printLabel(tag, src) }),
    h("div", { class: "faint" }, "Tap to print label"));
}

function printLabel(tag, src) {
  const w = window.open("", "_blank", "width=420,height=520");
  if (!w) return toast("Allow pop-ups to print labels", "warn");
  const doc = w.document;
  doc.title = `Label ${tag}`;
  const box = doc.createElement("div");
  box.style.cssText = "font-family:sans-serif;text-align:center;padding:20px";
  const img = doc.createElement("img");
  img.src = new URL(src, location.href).href;
  img.style.cssText = "width:260px;height:260px";
  const t = doc.createElement("div");
  t.textContent = tag;
  t.style.cssText = "font-size:28px;font-weight:800;margin-top:8px;letter-spacing:1px";
  const f = doc.createElement("div");
  f.textContent = state.farm.name;
  box.append(img, t, f);
  doc.body.append(box);
  img.onload = () => w.print();
}

function fact(k, v) { return h("div", { class: "fact" }, h("div", { class: "k" }, k), h("div", { class: "v" }, v ?? "—")); }

function withdrawalBanner(ws) {
  if (!ws.length) return null;
  return h("div", { class: "banner alert" }, "⛔",
    h("div", null, h("div", null, "Do not sell: ", ws.map((w) => `${w.product} until ${fmtDate(w.until)}`).join(", ")),
      h("div", { class: "small", style: { fontWeight: 400 } }, `Withdrawal period after ${[...new Set(ws.map((w) => w.reason))].join(", ")}`)));
}

// moneyBlock is one animal's or flock's money, with the form that adds to it.
function moneyBlock(m, type, r) {
  if (!m) return null;
  const c = cur();
  return h("div", { class: "card" }, h("h2", null, "💰 Money", h("span", { class: "spacer" }), h("button", { class: "btn small", onclick: () => addMoneyModal({ link_type: type, link_id: r.id, species: r.species_id, sex: r.sex, name: r.tag }) }, "＋ Add")),
    h("div", { class: "facts" },
      fact("Spent directly", money(m.direct_cost, c)),
      fact("Share of shared costs", money(m.shared_cost, c)),
      fact("Earned", money(m.direct_income, c)),
      h("div", { class: "fact" }, h("div", { class: "k" }, "Net"), h("div", { class: "v " + (m.net >= 0 ? "pos" : "neg") }, money(m.net, c)))),
    h("p", { class: "hint" }, "Shared costs (feed for the whole species, farm labour…) are split by how much each animal eats."));
}

function treeNode(n, self) {
  if (!n) return h("span", { class: "tree-node unknown" }, "unknown");
  return h("a", { class: "tree-node" + (self ? " self" : ""), href: `#/animal/${n.id}` }, `${n.sex === "male" ? "♂" : n.sex === "female" ? "♀" : ""} ${nameAndCode(n)}`);
}

function familyTree(tree, kids) {
  const p = [tree.dam, tree.sire];
  const gp = [tree.dam?.dam, tree.dam?.sire, tree.sire?.dam, tree.sire?.sire];
  return h("div", { class: "card" }, h("h2", null, "🌳 Family tree"),
    h("div", { class: "tree" },
      h("div", { class: "tree-col" }, treeNode(tree, true)),
      h("div", { class: "tree-col" }, p.map((x) => treeNode(x))),
      h("div", { class: "tree-col" }, gp.map((x) => treeNode(x)))),
    h("h3", { style: { marginTop: "14px" } }, `Offspring (${kids.length})`),
    kids.length ? h("div", { class: "chips" }, kids.map((k) => h("a", { class: "chip", href: `#/animal/${k.id}` }, nameAndCode(k), " ", h("span", { class: "pill " + k.status }, label(k.status))))) :
      h("p", { class: "faint" }, "None recorded."));
}

// withVaccines loads a profile together with the farm's vaccine plan, for its chart.
async function withVaccines(path) {
  const [d, health] = await Promise.all([api.get(farmPath(path)), api.get(farmPath("/health/plan")).catch(() => null)]);
  return { ...d, vaccines: health?.plan };
}

// ---------- Animal profile ----------

export async function animalProfile(el, id) { return withGrowth(el, id, animalProfileBody); }
async function animalProfileBody(el, id) {
  const d = await withVaccines(`/animals/${id}`);
  const a = d.animal, sp = d.species;
  const reload = () => rerender();
  const events = d.events;
  const lastWeigh = events.find((e) => e.type === "weigh" && !e.voided_at);
  const service = events.find((e) => e.type === "service" && !e.voided_at);
  const onFarm = state.meta.active_statuses.includes(a.status);

  // Pregnancy countdown
  let preg = null;
  if ((a.status === "served" || a.status === "pregnant") && service) {
    const g = sp.gestation_days || sp.incubation_days;
    if (g) {
      const due = new Date(service.date + "T00:00:00Z"); // in UTC, or summer time moves it a day back
      due.setUTCDate(due.getUTCDate() + g);
      const dueIso = due.toISOString().slice(0, 10);
      const left = daysFromToday(dueIso);
      const pct = Math.max(0, Math.min(100, ((g - left) / g) * 100));
      preg = h("div", { class: "card" }, h("h2", null, a.status === "pregnant" ? "🤰 Pregnant" : "💞 Served, not yet checked"),
        h("div", { class: "row" },
          h("div", { class: "ring", style: { "--p": pct.toFixed(0) } }, h("div", null, h("div", { class: "n" }, left >= 0 ? left : `+${-left}`), h("div", { class: "faint" }, left >= 0 ? "days left" : "days late"))),
          h("div", null,
            h("p", null, h("b", null, "Due: "), fmtDate(dueIso), ` (${relDays(dueIso)})`),
            h("p", null, h("b", null, "Served: "), fmtDate(service.date), service.data.sire_tag || service.data.sire_note ? ` by ${service.data.sire_tag || service.data.sire_note}` : ""),
            service.data.inbreeding ? h("p", { class: "error-text" }, `⚠️ Inbreeding: ${service.data.inbreeding}`) : null,
            h("div", { class: "actions" },
              a.status === "served" ? h("button", { class: "btn small", onclick: () => eventModal("animal", a, "preg_check", reload) }, "🩺 Pregnancy check") : null,
              h("button", { class: "btn small primary", onclick: () => eventModal("animal", a, "birth", reload) }, "🍼 Record birth")))));
    }
  }

  const types = onFarm ? animalEvents(a, sp) : [];
  const editBtn = h("button", { class: "btn small", onclick: () => editAnimal(a, reload) }, a.nickname ? "✏️ Edit" : "✏️ Name or edit");

  el.append(
    h("div", { class: "card" },
      h("div", { class: "hero" },
        h("div", { class: "avatar" }, sp.icon),
        h("div", null,
          h("div", { class: "tag" }, callName(a)),
          h("div", { class: "muted" }, [a.nickname && a.tag, a.own_tag && `tag ${a.own_tag}`, sp.name, a.breed].filter(Boolean).join(" · ")),
          h("div", { class: "row", style: { marginTop: "6px" } }, h("span", { class: "pill " + a.status }, label(a.status)), editBtn)),
        qrBlock(a.tag)),
      h("div", { class: "facts", style: { marginTop: "16px" } },
        fact("Sex", a.sex === "female" ? "♀ Female" : a.sex === "male" ? "♂ Male" : "Not known"),
        fact("Age", age(a.dob) + (a.dob_estimated ? " (est.)" : "")),
        fact("Born", fmtDate(a.dob)),
        fact("Location", a.location_id ? h("a", { href: `#/place/${a.location_id}` }, locationLabel(a.location_id)) : "—"),
        fact("Mother", a.dam_id ? h("a", { href: `#/animal/${a.dam_id}` }, a.dam_tag) : "—"),
        fact("Father", a.sire_id ? h("a", { href: `#/animal/${a.sire_id}` }, a.sire_tag) : a.sire_note || "—"),
        fact("How it came", { purchased: "Bought", born: "Born here", gift: "Gift" }[a.source] || label(a.source)),
        fact("Last weight", lastWeigh ? `${conv.kgOut(lastWeigh.data.weight_kg).toFixed(1)} ${conv.kgUnit()} (${fmtDate(lastWeigh.date)})` : "—")),
      onFarm ? soldWaiting("animal", a.id) : null),
    h("div", { class: "stack", style: { marginTop: "16px" } }, withdrawalBanner(d.withdrawals), preg),
    sections([
      ["overview", "Overview", h("div", { class: "stack", "data-growth": "" }),
        types.length ? h("div", { class: "card" }, h("h2", null, "⚡ Record"), h("div", { class: "actions" },
          types.map((t) => h("button", { class: "btn small" + (["birth", "service"].includes(t) ? " primary" : ""), onclick: () => eventModal("animal", a, t, reload) }, `${eventIcon(t, "animal")} ${eventName(t, "animal")}`)))) : null,
        productionCard(events), photosCard("animal", a.id), onFarm && isManager() ? sellCard("animal", a.id) : null],
      ["work", "Work log", animalWork("animal", a, d, onFarm, reload)],
      ["health", "Health", onFarm ? helpCard("animal", a.id, nameAndCode(a)) : null, vaccineChart(d.vaccines, "animal", a.id)],
      ["family", "Family", familyTree(d.tree, d.offspring), familyCard("animal", a, d.family),
        a.sex === "female" && d.performance.births ? h("div", { class: "card" }, h("h2", null, "📊 Breeding record"),
          h("div", { class: "facts" },
            fact("Births", d.performance.births),
            fact("Born alive", d.performance.born_alive),
            fact("Born dead", d.performance.born_dead),
            fact("Avg litter", d.performance.avg_litter),
            fact("Days between births", d.performance.avg_interval_days || "—"))) : null],
      ["money", "Money", moneyBlock(d.money, "animal", a)],
      ["notes", "Notes", onFarm ? notesCard({ type: "animal", id: a.id, label: nameAndCode(a) }) : null, writtenCard({ type: "animal", id: a.id, label: nameAndCode(a) }),
        a.notes ? h("div", { class: "card" }, h("p", { class: "muted", style: { margin: 0 } }, "📝 ", a.notes)) : null],
    ]));
}

function productionCard(events) {
  const prod = events.filter((e) => e.type === "production" && !e.voided_at).slice(0, 30);
  if (!prod.length) return null;
  const total = prod.reduce((s, e) => s + Number(e.data.qty || 0), 0);
  return h("div", { class: "card" }, h("h2", null, `${eventIcon("production", prod[0].data.product)} ${eventName("production", prod[0].data.product)} (last entries)`),
    h("p", null, `${total.toFixed(1)} ${[...new Set([prod[0].data.unit, prod[0].data.product])].filter(Boolean).join(" ")} over ${prod.length} entries · average ${(total / prod.length).toFixed(1)} per entry`));
}

function editAnimal(a, done) {
  const err = h("p", { class: "error-text" });
  const form = h("form", { class: "form" },
    h("div", { class: "two" }, field("nickname", "Your own name for it", { value: a.nickname, maxlength: 60, placeholder: a.tag }), field("own_tag", "Your tag / govt ID", { value: a.own_tag })),
    h("div", { class: "two" }, field("breed", "Breed", { picks: "breed:" + a.species_id, value: a.breed }), field("sex", "Sex", { options: [["female", "Female"], ["male", "Male"], ["unknown", "Not known"]], value: a.sex })),
    field("dob", "Date of birth", { type: "date", value: a.dob || "", max: today() }),
    field("notes", "Notes", { type: "textarea", value: a.notes }),
    h("p", { class: "hint" }, "To move, sell or record a death, use the Record buttons so the history is kept."),
    err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const m = modal({ title: `Edit ${callName(a)}`, icon: "✏️", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      await busy(form.querySelector("button.primary"), () => api.patch(farmPath(`/animals/${a.id}`), formData(form)));
      m.close(); toast("Saved"); done();
    } catch (ex) { err.textContent = ex.message; }
  });
}

// ---------- Batch profile ----------

export async function batchProfile(el, id) { return withGrowth(el, id, batchProfileBody); }
async function batchProfileBody(el, id) {
  const d = await withVaccines(`/batches/${id}`);
  const b = d.batch, sp = d.species;
  const reload = () => rerender();
  const fish = (sp.category || "").startsWith("fish");
  const types = b.status === "active" ? batchEvents(b, sp) : [];
  const lastSample = d.events.find((e) => (e.type === "sample" || e.type === "weigh") && !e.voided_at);
  const eggs = d.events.filter((e) => e.type === "production" && !e.voided_at && e.data.product === "eggs");
  const eggsWeek = eggs.filter((e) => daysFromToday(e.date) > -7).reduce((s, e) => s + Number(e.data.qty || 0), 0);
  const ageDays = -daysFromToday(b.start_date);

  // Stage progress from the catalog
  const stages = sp.stages || [];
  const idx = stages.indexOf(b.stage);
  const stageBar = stages.length ? h("div", { class: "stages" }, stages.map((s, i) => h("span", { class: i < idx ? "done" : i === idx ? "now" : "" }, label(s)))) : null;

  let incub = null;
  if (b.stage === "incubating" && sp.incubation_days) {
    const left = sp.incubation_days - ageDays;
    incub = h("div", { class: "banner info" }, "🐣", `Incubating: day ${ageDays} of ${sp.incubation_days}. ${left > 0 ? `Should hatch in ${nDays(left)}.` : "Hatching is due now: record the hatch."}`);
  }

  el.append(
    h("div", { class: "card" },
      h("div", { class: "hero" },
        h("div", { class: "avatar" }, sp.icon),
        h("div", null,
          h("div", { class: "tag" }, callName(b)),
          h("div", { class: "muted" }, [b.name && b.tag, sp.name, b.purpose && label(b.purpose)].filter(Boolean).join(" · ")),
          h("div", { class: "row", style: { marginTop: "6px" } }, h("span", { class: "pill " + (b.status === "active" ? "active" : "closed") }, b.status),
            h("button", { class: "btn small", onclick: () => editBatch(b, reload) }, b.name ? "✏️ Edit" : "✏️ Name or edit"))),
        qrBlock(b.tag)),
      h("div", { class: "facts", style: { marginTop: "16px" } },
        fact(b.stage === "incubating" ? "Eggs" : "Head count", b.live_count.toLocaleString()),
        fact("Stage", label(b.stage)),
        fact("Started", `${fmtDate(b.start_date)} (${nDays(ageDays)})`),
        b.born_on ? fact("Hatched / born", `${fmtDate(b.born_on)} (${nDays(-daysFromToday(b.born_on))} old)`) : null,
        fact("Location", b.location_id ? h("a", { href: `#/place/${b.location_id}` }, locationLabel(b.location_id)) : "—"),
        d.stats.survival_pct != null ? fact("Survival", `${d.stats.survival_pct}%`) : null,
        b.dam_id ? fact("Mother", h("a", { href: `#/animal/${b.dam_id}` }, b.dam_tag)) : null,
        lastSample ? fact(fish ? "Avg weight" : "Avg weight", `${lastSample.data.avg_weight_g} g`) : null,
        lastSample?.data.est_biomass_kg ? fact("Est. total weight", `${lastSample.data.est_biomass_kg} kg`) : null,
        eggs.length ? fact("Eggs this week", eggsWeek.toLocaleString()) : null),
      b.status === "active" ? soldWaiting("batch", b.id) : null,
      stageBar ? h("div", { style: { marginTop: "14px" } }, stageBar) : null),
    h("div", { class: "stack", style: { marginTop: "16px" } },
      incub,
      withdrawalBanner(d.withdrawals),
      fish ? fishTargets(sp, lastSample) : null),
    sections([
      ["overview", "Overview", h("div", { class: "stack", "data-growth": "" }),
        types.length ? h("div", { class: "card" }, h("h2", null, "⚡ Record"), h("div", { class: "actions" },
          types.map((t) => h("button", { class: "btn small", onclick: () => eventModal("batch", b, t, reload) }, `${eventIcon(t, "batch")} ${eventName(t, "batch")}`)))) : null,
        photosCard("batch", b.id), b.status === "active" && isManager() ? sellCard("batch", b.id) : null],
      ["work", "Work log", animalWork("batch", b, d, b.status === "active", reload)],
      ["health", "Health", b.status === "active" ? helpCard("batch", b.id, nameAndCode(b)) : null, fish ? null : vaccineChart(d.vaccines, "batch", b.id)],
      ["family", "Family", familyCard("batch", b, d.family)],
      ["money", "Money", moneyBlock(d.money, "batch", b)],
      ["notes", "Notes", b.status === "active" ? notesCard({ type: "batch", id: b.id, label: nameAndCode(b) }) : null, writtenCard({ type: "batch", id: b.id, label: nameAndCode(b) })],
    ]));
}

function fishTargets(sp, sample) {
  const bits = [];
  if (sp.target_harvest_g) {
    const avg = sample?.data.avg_weight_g;
    const pct = avg ? Math.min(100, (avg / sp.target_harvest_g.min) * 100) : 0;
    bits.push(h("div", null, h("div", { class: "row between" }, h("b", null, "Growth to harvest size"), h("span", { class: "faint" }, avg ? `${avg} g of ${sp.target_harvest_g.min}–${sp.target_harvest_g.max} g` : "Take a weight sample")),
      h("div", { class: "progress" }, h("span", { style: { width: pct + "%" } }))));
  }
  const ranges = [];
  if (sp.temperature_c) ranges.push(`🌡️ ${sp.temperature_c.optimal_min}–${sp.temperature_c.optimal_max} °C`);
  if (sp.ph) ranges.push(`⚗️ pH ${sp.ph.min}–${sp.ph.max}`);
  if (sp.dissolved_oxygen_mg_l) ranges.push(`🫧 O₂ ≥ ${sp.dissolved_oxygen_mg_l.min} mg/L`);
  if (sp.fcr) ranges.push(`🍽️ FCR ${sp.fcr.min}–${sp.fcr.max}`);
  return h("div", { class: "card" }, h("h2", null, "🎯 Targets for ", sp.name), ...bits,
    h("p", { class: "muted", style: { marginTop: "10px" } }, ranges.join("  ·  ")),
    h("p", { class: sp.verified ? "badge-verified" : "badge-unverified" }, sp.verified ? "✔ Values checked against sources" : "⚠ Typical values: please check locally"));
}

function editBatch(b, done) {
  const err = h("p", { class: "error-text" });
  const form = h("form", { class: "form" },
    field("name", "Your own name for it", { picks: "batch_name", value: b.name, maxlength: 60, placeholder: b.tag }), field("purpose", "Purpose", { picks: "purpose", value: b.purpose }),
    field("born_on", "Hatched or born on", { type: "date", value: b.born_on || "", max: b.start_date }),
    field("notes", "Notes", { type: "textarea", value: b.notes }),
    err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const m = modal({ title: `Edit ${callName(b)}`, icon: "✏️", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      await busy(form.querySelector("button.primary"), () => api.patch(farmPath(`/batches/${b.id}`), formData(form)));
      m.close(); toast("Saved"); done();
    } catch (ex) { err.textContent = ex.message; }
  });
}

export { confirmBox };
