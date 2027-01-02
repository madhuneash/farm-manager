// The website shop, from the farm's side: what is for sale and how many, the orders, the order agent's log, and setup.

import { api } from "../api.js";
import { h, clear, modal, field, formData, busy, toast, empty, money, toMinor, fmtDate, confirmBox, currencyDigits, listTabs, strip, today, nDays } from "../ui.js";
import { farmPath, isManager, isOwner, cur, state } from "../state.js";
import { query, rerender } from "../app.js";
import { markets } from "./markets.js";

const at = (p = "") => farmPath("/shop" + p);
const plain = (minor) => minor ? String(minor / 10 ** currencyDigits(cur())) : "";
const line = (name, value, tone = "") => h("div", { class: "ledger-line" }, h("span", null, name), h("b", { class: tone }, value));
const when = (ms) => new Date(ms).toLocaleString(undefined, { day: "numeric", month: "short", hour: "numeric", minute: "2-digit" });
const amount = (text) => { const v = String(text || "").trim() ? toMinor(text, cur()) : 0; if (v == null || Number.isNaN(v) || v < 0) throw new Error("Enter an amount of money."); return v; };
const number = (text) => Number(String(text || "").replace(",", ".")) || 0;
const whole = (text, what) => { const n = Number(text); if (!Number.isInteger(n) || n < 0) throw new Error(`Enter ${what} as a whole number.`); return n; };
const tick = (name, text, on) => h("label", null, h("input", { type: "checkbox", name, checked: !!on }), h("span", null, text));
const DAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

function formModal(title, icon, fields, text, save, done, wide) {
  const err = h("p", { class: "error-text", role: "alert" }), btn = h("button", { class: "btn primary" }, text);
  const form = h("form", { class: "form", onsubmit: (e) => { e.preventDefault(); err.textContent = ""; busy(btn, async () => { try { const said = await save(formData(form), form); m.close(); if (said?.say || done) toast(said?.say || done); rerender(); } catch (ex) { if (ex.data?.code === "over_logged") overLogged(ex.data.most, form); else err.textContent = ex.message; } }); } }, fields, err, h("div", { class: "modal-foot" }, btn));
  const m = modal({ title, icon, body: form, wide });
  return m;
}
// overLogged warns when more is asked for than the farm has logged, and offers the most there is.
async function overLogged(most, form) {
  const box = form.elements.units, asked = box?.value;
  if (!most) return void await confirmBox("More than you have logged", "Your records have none to sell now. Log it on the farm first, then put it on sale.", "OK", "Close");
  if (await confirmBox("More than you have logged", `You asked to sell ${asked}, but your records have enough for only ${most}. Sell ${most}, or log more on the farm first.`, `Sell ${most}`, "Change the number")) { box.value = String(most); form.requestSubmit(); } else box?.focus();
}
const tooMany = (most) => Object.assign(new Error("More than you have logged."), { data: { code: "over_logged", most } });
const poolText = (n, unit) => unit === "g" ? (n >= 1000 ? `${+(n / 1000).toFixed(2)} kg` : `${n} g`) : unit === "ml" ? (n >= 1000 ? `${+(n / 1000).toFixed(2)} litres` : `${n} ml`) : String(n);
const unitOf = (kind) => kind === "milk" ? "ml" : ["crop", "honey", "store"].includes(kind) ? "g" : "piece";
const LOTS = ["eggs", "milk", "crop", "honey", "manual"]; // used up and going off; the rest is counted on the farm
const usual = (u) => u?.days ? h("p", { class: "muted small" }, `⏳ Usually keeps ${nDays(u.days)} ${u.where}. `, u.source ? h("a", { href: u.source, target: "_blank", rel: "noopener" }, "From a published guide") : "This is a typical figure.") : null;
// howMany: all of it, or a number chosen by the farmer, never more than is logged.
function howMany(most, all, value, lots, unit = "") {
  const box = field("units", `How many to sell${unit ? ` (${unit})` : ""}`, { picks: "count", type: "number", min: 0, step: 1, inputmode: "numeric", value: String(value), hint: most() == null ? "" : `At most ${most()}` });
  const show = () => { box.style.display = pick.querySelector("[name=sell]").value === "all" ? "none" : ""; };
  const pick = h("div", null, field("sell", "Sell", { value: all ? "all" : "some", options: [["all", lots ? "All I log" : "All of them"], ["some", "Only some"]] }));
  pick.querySelector("[name=sell]").onchange = show; show();
  return [h("div", { class: "two" }, pick, box), box];
}
function act(text, fn, done, cls = "") { const b = h("button", { class: "btn small " + cls }, text); b.onclick = () => busy(b, async () => { try { await fn(); toast(done); rerender(); } catch (ex) { toast(ex.message, "bad"); } }); return b; }

const TABS = [["", "🧺 Products"], ["orders", "📦 Orders"], ["elsewhere", "🌐 Sell elsewhere", true], ["log", "🤖 Order agent"], ["setup", "⚙️ Setup", true]];

export async function shopPage(el) {
  const q = query(), tab = q.get("tab") || "", d = await api.get(at());
  if (d.locked) return locked(el);
  el.append(h("div", { class: "page-head" }, h("div", null, h("h1", null, "🛒 Website shop"), h("p", { class: "sub" }, d.open ? "Open to customers" : "Closed: customers see nothing yet")),
    h("div", { class: "row" }, d.open && d.running ? h("a", { class: "btn", href: d.url, target: "_blank", rel: "noopener" }, "↗ See the shop") : null, isManager() ? h("button", { class: "btn primary", onclick: () => publish(d) }, "＋ Sell something") : null)));
  el.before(strip(TABS.filter((t) => !t[2] || isManager()).map(([k, name]) => [name.slice(0, name.indexOf(" ")), name.slice(name.indexOf(" ") + 1), "#/shop" + (k ? "?tab=" + k : ""), k === tab, k === "orders" ? d.open_orders : 0])));
  if (!d.running) el.append(note(d.url.startsWith("http://127.") ? "The website isn't running. Its address may be in use by another program." : "The website is off until a payment service is set up, because test payments would give everything away."));
  if (d.payments === "sandbox") el.append(note("Test payments are on, so no money is taken. A test order still takes from your stock: cancel it or refund it with “put back in stock” to undo that. It never counts as income."));
  if (!d.key_saved && d.open && isOwner() && tab !== "setup") el.append(h("div", { class: "card row between", style: { marginBottom: "14px" } }, h("p", null, "🔑 Write down the recovery key. Without it, a lost or broken computer means customers' details can't be read again."), h("a", { class: "btn small", href: "#/shop?tab=setup" }, "See the key")));
  if (d.alerts.length && tab !== "log") el.append(alerts(d.alerts, d));
  if (tab === "orders") await orders(el, d, q.get("order"));
  else if (tab === "elsewhere" && isManager()) await markets(el, { shrink, sell: (i) => i.offer ? editModal(d, null, i.offer) : i.stock_ids ? publish(d, "", i) : publish(d, "plot:" + i.plot_id) });
  else if (tab === "log") await log(el, d);
  else if (tab === "setup" && isManager()) setup(el, d);
  else { if (d.sales?.orders) el.append(sales(d.sales)); products(el, d); }
  if (isManager() && (q.get("add") || q.get("about"))) { history.replaceState(null, "", "#/shop"); publish(d, q.get("about") || ""); }
}
const note = (text) => h("div", { class: "card small", style: { marginBottom: "14px" } }, "ℹ️ " + text);
const sales = (s) => h("div", { class: "card", style: { marginBottom: "14px" } }, h("h2", null, `Sold in ${nDays(s.days)}`), line("Paid", money(s.paid_minor, cur())), line("Orders", String(s.orders)), s.top.map((x) => line(`${x.qty} × ${x.title}`, money(x.amount_minor, cur()))), s.tests ? h("p", { class: "muted small" }, `${s.tests} of these were test orders.`) : null);
const alerts = (list, d) => h("div", { class: "card", style: { marginBottom: "14px" } }, h("h2", null, "👀 Needs a look"), h("div", { class: "list" }, list.map((a) => h("a", { class: "item", href: a.order_id ? "#/shop?tab=orders&order=" + a.order_id : "#/shop" }, h("span", { class: "ico" }, a.level === "alert" ? "🚨" : "⚠️"), h("div", { class: "main-text" }, h("div", { class: "title" }, a.title), h("div", { class: "meta wrap" }, a.detail))))));

// ---------- Products and stock ----------

const thumb = (l, icon) => l.photos.length ? h("img", { class: "list-pic", src: at("/photos/" + l.photos[0]), alt: "" }) : h("span", { style: { fontSize: "2rem" } }, l.icon || icon);
const ICONS = { produce: "🥕", field: "🌾", dairy: "🥛", eggs: "🥚", poultry: "🐔", meat: "🍗", ornamental: "🐠", fish: "🐟", puppies: "🐕", livestock: "🐐", honey: "🍯", plants: "🪴", compost: "🪱", bundle: "🧺", other: "🛍️" };
const PURPOSE = { meat: "For meat", breeding: "For breeding" };
const forWhat = (l) => l.purpose ? (l.category === "eggs" ? "For hatching" : PURPOSE[l.purpose]) : ["baby", "young"].includes(l.stage) ? "To grow out" : "";
const kg = (g) => g < 1000 ? g + " g" : +(g / 1000).toFixed(2) + " kg";
const perUnit = (l) => !l.price ? "No price yet / " + (l.per_kg ? "kg" : l.unit_label) : l.per_kg ? `${money(l.rate, cur())} / kg` : `${money(l.price, cur())} / ${l.unit_label}`;
const weight = (i) => i.weighed_g ? kg(i.weighed_g) + " weighed" : "about " + kg(i.unit_g * i.qty);
// By weight, "each" is left out and several say "in total", so that nobody reads the weight of all as the weight of one.
const itemText = (i, c) => `${i.qty} × ${i.title} (${i.rate_minor ? `${i.unit_label === "each" ? "" : i.unit_label + ", "}${weight(i)}${i.qty > 1 ? " in total," : ""} at ${money(i.rate_minor, c)} a kg` : i.unit_label})`;
const inIndia = () => state.farm.country === "IN";
const body = (l, change) => { const o = {}; for (const k of ["title", "description", "care", "category", "unit_label", "price_minor", "deposit_minor", "tax_bp", "hsn", "max_per_cart", "status", "preorder_on", "subject_type", "subject_id", "reserved_note", "purpose", "stage", "per_kg", "unit_g"]) o[k] = l[k]; return { ...o, ...change }; };

function products(el, d) {
  if (!d.listings.length) return void el.append(h("div", { class: "card" }, empty("🛒", "Nothing is on the website yet. Choose an animal, a crop, eggs or anything else, and say how many to sell.")));
  const live = d.listings.filter((l) => l.status === "live"), sale = live.filter((l) => l.available && !l.expired && !l.reserved_note && l.price);
  const parts = [["sale", "For sale", sale], ["out", "Can't be bought", live.filter((l) => !sale.includes(l))], ["paused", "Paused", d.listings.filter((l) => l.status !== "live")]].filter((p) => p[2].length);
  const cards = (list) => h("div", { class: "grid cols-3" }, list.map((l) => {
    const on = l.status === "live", put = (change) => () => api.put(at("/listings/" + l.id), body(l, change));
    return h("div", { class: "card" }, h("div", { class: "row" }, thumb(l, ICONS[l.category]), h("div", { style: { flex: 1, minWidth: 0 } }, h("h3", { style: { margin: 0 } }, l.title), h("div", { class: "faint small" }, perUnit(l)), l.per_kg && l.price ? h("div", { class: "faint small" }, `${l.unit_label === "each" ? "Each" : l.unit_label} about ${kg(l.unit_g)}, ${money(l.price, cur())}`) : null, l.stage_name || forWhat(l) ? h("div", { class: "small" }, [l.stage_name, forWhat(l)].filter(Boolean).join(" · ")) : null),
      h("span", { class: "pill plain" + (!on ? " sold" : l.available ? " active" : " served") }, !on ? "Paused" : l.expired ? "Expired" : l.reserved_note ? "Reserved" : l.available ? "For sale" : "Sold out")),
      line("Free to buy", String(l.available), l.available ? "ok-text" : "warn-text"), l.held ? line("In carts now", String(l.held)) : null, l.waiting ? line("Waiting to be told", String(l.waiting)) : null, l.parts.length === 1 && l.parts[0].kind !== "manual" && l.on_farm > l.stock ? line("Your records have enough for", String(l.on_farm)) : null,
      l.preorder_on ? line("Pre-order, ready around", fmtDate(l.preorder_on)) : l.use_by ? line("Best before", fmtDate(l.use_by), l.soon ? "warn-text" : "") : null, l.soon ? h("p", { class: "small warn-text" }, `⏳ ${l.soon} expire soon`) : null,
      l.late ? h("p", { class: "small muted" }, `${l.late} more are left out: they would pass their best-before date by your next delivery or pickup day.`) : null,
      l.why ? h("p", { class: "small warn-text" }, l.why) : null, !l.price ? h("p", { class: "small warn-text" }, "Customers can't see it until it has a price.") : null,
      isManager() ? h("div", { class: "row", style: { marginTop: "10px", flexWrap: "wrap" } }, l.parts.length === 1 ? h("button", { class: "btn small primary", onclick: () => stockModal(l) }, "🔢 How many") : null, h("button", { class: "btn small", onclick: () => editModal(d, l) }, "✏️ Edit"),
        act(on ? "⏸ Pause" : "▶ Put on sale", put({ status: on ? "paused" : "live" }), on ? "Taken off the website" : "On the website"),
        l.reserved_note ? act("Free again", put({ reserved_note: "" }), "For sale again") : h("button", { class: "btn small", onclick: () => formModal("Reserve " + l.title, "🔖", [field("note", "Who is it kept for?", { picks: "reserved_for", required: true })], "Reserve", (f) => put({ reserved_note: f.note })(), "Reserved: nobody else can buy it") }, "🔖 Reserve")) : null);
  }));
  el.append(parts.length > 1 ? listTabs("products", parts, cards) : cards(d.listings));
}

function stockModal(l) {
  const p = l.parts[0], manual = p.kind === "manual", lots = LOTS.includes(p.kind);
  const [both] = howMany(() => manual ? null : l.on_farm, !manual && p.limit == null, l.stock, lots, l.unit_label);
  const next = (fn) => (e) => { m.close(); fn(l, p); };
  const m = formModal("How many of " + l.title, "🔢", [h("p", { class: "muted" }, manual ? "You keep this count yourself." : `Your records have enough for ${l.on_farm}.`), manual ? field("units", `For sale now (${l.unit_label})`, { picks: "count", type: "number", min: 0, step: 1, required: true, inputmode: "numeric", value: String(l.stock) }) : both,
    manual ? field("made_on", "New ones were made on", { type: "date", max: today(), value: today() }) : null,
    l.held ? h("p", { class: "muted small" }, `${l.held} of these are in customers' carts.`) : null,
    lots && p.shelf_days ? h("p", { class: "muted small" }, `⏳ Comes off the website after ${nDays(p.shelf_days)}.` + (l.use_by ? ` The oldest is best before ${fmtDate(l.use_by)}.` : "")) : null,
    lots ? h("div", { class: "row", style: { flexWrap: "wrap" } }, h("button", { class: "btn", type: "button", onclick: next(outModal) }, l.expired ? "🧹 Clear away what expired" : "➖ Used or broken"), h("button", { class: "btn", type: "button", onclick: next(shelfModal) }, "⏳ Expiry")) : null],
    "Save", (f) => {
      const all = !manual && f.sell === "all", n = all ? null : whole(f.units || "-", "how many are for sale");
      if (!all && !manual && n > l.on_farm) throw tooMany(l.on_farm);
      return api.put(at(`/listings/${l.id}/stock`), { units: n, note: "", made_on: manual && n > l.stock ? f.made_on : "" });
    }, "Stock updated on the website");
}

function outModal(l, p) {
  const base = p.unit === "piece" ? 1 : 1000, unit = { g: "Kg", ml: "Litres" }[p.unit] || "How many";
  formModal(l.expired ? "Clear away what expired" : "Used or broken", "➖", l.expired ? h("p", null, "Everything left is past its date. This takes it out of the count, so your stock is right again.") : [h("p", { class: "muted" }, "Take out what didn't go to a customer, so the website doesn't sell it. The oldest goes first."),
    h("div", { class: "two" }, field("qty", unit, { picks: base === 1 ? "count" : "kg_day", type: "number", min: 0, step: base === 1 ? 1 : "any", required: true, inputmode: "decimal" }), field("why", "Why", { options: ["Used at home", "Broken or spoiled", "Sold elsewhere", "Given away"].map((x) => [x, x]) }))],
    "Save", async (f) => {
      try { await api.post(at(`/listings/${l.id}/out`), { qty: l.expired ? 0 : Math.round(Number(f.qty) * base), why: f.why || "", expired: !!l.expired }); }
      catch (ex) { throw new Error(ex.message); } // the message itself says how much there is
    }, "Stock updated on the website");
}

function shelfModal(l, p) {
  formModal("Expiry", "⏳", [h("p", null, "How many days does it stay good, the way you keep it? When the time is over it comes off the website by itself, and it comes back when you log fresh."), usual(l.usual),
    field("days", "Days", { picks: "days0", type: "number", min: 0, max: 3650, step: 1, required: true, value: String(p.shelf_days), hint: p.kind === "manual" ? "0 = it doesn't expire" : "" })], "Save", (f) => api.put(at(`/listings/${l.id}/shelf`), { days: whole(f.days, "the days") }), "Saved");
}

// publish picks what to sell: something from the farm's records, something counted by hand, or a box of other products.
async function publish(d, about = "", idea = null) {
  let list;
  try { list = await api.get(at("/candidates")); } catch (ex) { return toast(ex.message, "bad"); }
  if (about) {
    const [type, id] = about.split(":"), old = d.listings.find((l) => (l.subject_type === type && l.subject_id === id) || l.parts.some((p) => p.source_id === id));
    if (old && type !== "plot") return editModal(d, old); // a crop can be sold as several things
    const own = list.filter((c) => c.subject_id === id || c.source.id === id);
    if (own.length === 1) return own[0].source.kind === "crop" ? produceModal(d, own[0]) : editModal(d, null, own[0]);
    if (own.length) list = own; else return toast("This can't be sold right now: it may be sick, sold or not old enough.", "bad");
  }
  if (idea) {
    const kinds = idea.from === "live" ? ["animal", "batch"] : [idea.from];
    list = list.filter((c) => kinds.includes(c.source.kind) && idea.stock_ids.includes(c.source.id) && !c.listing_id);
    if (!list.length) return toast("This can't be sold right now: it may be sick, sold or not old enough.", "bad");
    if (list.length === 1) return editModal(d, null, list[0]);
    about = idea.from; // only these, without the other ways to add a product
  }
  const rows = h("div", { class: "list" });
  const draw = (word) => {
    const out = []; let group = "";
    for (const c of list.filter((x) => (x.label + x.title).toLowerCase().includes(word.toLowerCase()))) {
      if (c.group !== group) out.push(h("h4", null, group = c.group));
      out.push(h("button", { class: "item", type: "button", onclick: () => { m.close(); if (c.source.kind === "crop") produceModal(d, c); else editModal(d, d.listings.find((x) => x.id === c.listing_id) || null, c); } }, h("span", { class: "ico" }, c.icon || ICONS[c.category]), h("div", { class: "main-text" }, h("div", { class: "title" }, c.label), h("div", { class: "meta wrap" }, c.listing_id ? "Already on the website" : c.source.kind === "manual" ? "" : c.on_farm ? "Logged: " + poolText(c.on_farm, unitOf(c.source.kind)) : c.why || "None logged yet"))));
    }
    clear(rows).append(...(out.length ? out : [h("p", { class: "muted" }, "Nothing matches.")]));
  };
  const m = modal({ title: "What do you want to sell?", icon: "🛒", body: h("div", { class: "form" },
    about ? null : h("div", { class: "row", style: { flexWrap: "wrap" } }, h("button", { class: "btn", type: "button", onclick: () => { m.close(); editModal(d, null, { title: "", category: "other", unit_label: "each", source: { kind: "manual", unit: "piece", qty: 1 } }); } }, "✍️ Something I count myself"),
      d.listings.filter((l) => l.category !== "bundle").length > 1 ? h("button", { class: "btn", type: "button", onclick: () => { m.close(); boxModal(d); } }, "🧺 A box of products") : null),
    list.length > 8 ? h("input", { type: "search", placeholder: "Search your farm", "aria-label": "Search your farm", oninput: (e) => { e.stopPropagation(); draw(e.target.value); } }) : null, rows) });
  draw("");
}

// produceModal asks what is sold from a crop: a coconut tree gives coconuts, but also coir. The usual things are there at
// once, and the agent looks each plant up once and adds what it finds.
function produceModal(d, c) {
  const path = at(`/plants/${c.source.id}?crop=${encodeURIComponent(c.source.product || "")}`);
  let v = null, touched = false;
  const names = [], what = field("what", "What do you sell?", { list: names, placeholder: "Loading…", required: true }), unit = field("unit", "Sold by", { options: [["", ""]] });
  const about = h("p", { class: "muted small", role: "status" }), state = h("div", { class: "small", role: "status" }), weight = h("div");
  const pick = (f) => f.querySelector("[name]"), chosen = () => v?.choices.find((x) => x.name.toLowerCase() === pick(what).value.trim().toLowerCase());
  const units = () => chosen()?.sold || v?.units || [];
  // A weight the agent guessed isn't used until the farmer has said what one weighs.
  const guessed = () => { const u = units().find((y) => y.label === pick(unit).value); return u?.guess ? u : null; };
  let asked = null;
  const weigh = () => {
    const u = guessed(), key = u ? pick(what).value + u.label : null;
    if (key === asked) return;
    asked = key; clear(weight);
    if (u) weight.append(field("one", "What does one weigh? (kg)", { picks: "kg_day", first: [String(u.qty / 1000)], inputmode: "decimal", required: true, hint: `The agent guessed ${u.qty / 1000} kg, which isn't checked. Weigh a few of yours.` }));
  };
  const show = () => {
    const x = chosen(), was = pick(unit).value;
    clear(pick(unit)).append(...units().map((u) => h("option", { value: u.label }, u.label))); if (units().some((u) => u.label === was)) pick(unit).value = was;
    weigh();
    about.textContent = !v ? "" : x && !x.by_hand ? "Its stock comes from the harvest you log." + (units()[0].unit === "g" && !/^\d/.test(units()[0].label) && !guessed() ? " The weight of one is a usual figure, which you can change next." : "") : `You count this one yourself${x?.needs ? `. It takes ${x.needs}` : x?.made ? ", because it is made after the harvest" : ""}.`;
  };
  const draw = () => {
    names.splice(0, names.length, ...v.choices.map((x) => x.name));
    pick(what).placeholder = "Choose or type";
    if (!touched) pick(what).value = names[0];
    const look = v.can_ask && v.status !== "looking" ? h("button", { class: "btn small", type: "button", onclick: () => ask(true) }, v.status ? "🔎 Look again" : "🔎 Ask the agent") : null;
    clear(state).append(...[h("p", { style: { margin: "0 0 6px" } }, v.status === "looking" ? `🔎 The agent is looking up what ${v.crop} is sold as. It can take several minutes. You can go on, and what it finds will be here next time.` : v.status === "done" ? "✓ Looked up by the agent. Check that it fits your farm." : v.status === "failed" ? "⚠️ The search didn't work: " + v.error : v.can_ask ? "" : "This is the usual list. Set up the AI agent to have each plant looked up."),
      v.sources.length ? h("p", { class: "muted", style: { margin: "0 0 6px" } }, "From: ", v.sources.slice(0, 4).map((s, i) => [i ? " · " : "", h("a", { href: s.url, target: "_blank", rel: "noopener" }, s.title || new URL(s.url).hostname)])) : null, look].filter(Boolean));
    show();
  };
  const take = (r) => { if (!what.isConnected) return; v = r; draw(); if (v.status === "looking") setTimeout(() => what.isConnected && api.get(path).then(take, () => {}), 6000); };
  const ask = async (again) => { try { take(await api.post(path, { again })); } catch (ex) { toast(ex.message, "bad"); } };
  const have = d.listings.filter((l) => l.parts.some((p) => p.source_id === c.source.id && (p.product || "") === (c.source.product || "")) || l.subject_type === "plot" && l.subject_id === c.source.id);
  const m = formModal("Sell from " + c.title, c.icon || "🌾", [
    have.length ? h("div", null, h("p", { class: "muted small" }, "Already on the website:"), have.map((l) => h("button", { class: "btn small", type: "button", onclick: () => { m.close(); editModal(d, l); } }, "✏️ " + l.title))) : null,
    what, unit, weight, about, state], "Next", (f) => {
    if (!v) throw new Error("Wait a moment for the list.");
    const x = chosen(), picked = units().find((y) => y.label === f.unit), u = picked.guess ? { ...picked, qty: Math.round(number(f.one) * 1000) } : picked, hand = !x || x.by_hand, title = x ? x.title : f.what.trim().slice(0, 50);
    if (!(u.qty > 0)) throw new Error("Enter what one weighs.");
    const next = { ...c, title, category: x?.category || "produce", unit_label: u.label, listing_id: "", ways: [] };
    if (hand) Object.assign(next, { source: { kind: "manual", unit: u.unit, qty: u.qty }, subject_type: "plot", subject_id: c.source.id, usual: x?.usual || null, market_minor: null, on_farm: 0, why: "" });
    else Object.assign(next, { usual: x.usual || null, source: { ...c.source, qty: u.qty }, ways: [u, ...units().filter((y) => y !== picked && !y.guess)].map((y, i) => ({ id: "u" + i, name: y.label, qty: y.qty, unit_label: y.label, purpose: "", per_kg: false })) });
    setTimeout(() => editModal(d, null, next)); // once this one has closed
  }, "");
  pick(unit).onchange = show;
  pick(what).addEventListener("input", () => { touched = true; show(); });
  show();
  api.get(path).then((r) => { take(r); if (r.can_ask && !r.status) ask(false); }, (ex) => { toast(ex.message, "bad"); m.close(); });
}

const BASE = { batch: ["How many animals in one unit", 1], eggs: ["Eggs in one pack", 1], milk: ["Litres in one unit", 1000], crop: ["Kg in one unit", 1000], honey: ["Kg in one unit", 1000], store: ["Kg in one unit", 1000] };

function editModal(d, l, c = null, also = null) {
  const v = l || { ...c, description: "", care: "", price_minor: null, deposit_minor: 0, tax_bp: 0, hsn: c.hsn || "", max_per_cart: c.most || (c.source.kind === "animal" ? 1 : 10), status: "live", preorder_on: c.preorder_on || "", subject_type: c.subject_type || "", subject_id: c.subject_id || "", reserved_note: "", photos: [], purpose: ((c.stage || "adult") === "adult" && c.purpose) || c.ways?.find((w) => !w.stage || w.stage === (c.stage || "adult"))?.purpose || "", stage: c.stage || "", per_kg: false, unit_g: 0 };
  const src = l ? null : c.source, base = src && BASE[src.kind], byHand = src?.kind === "manual";
  const photos = h("div", { class: "row", style: { flexWrap: "wrap" } });
  const drawPhotos = (ids) => clear(photos).append(...ids.map((id) => h("div", null, h("img", { src: at("/photos/" + id), alt: "", style: { width: "92px", height: "92px", objectFit: "cover", borderRadius: "10px", display: "block" } }), h("button", { class: "btn ghost small", type: "button", onclick: async () => { if (await confirmBox("Remove this photo from the website?", "", "Remove")) try { await api.del(at("/photos/" + id)); drawPhotos(ids = ids.filter((x) => x !== id)); } catch (ex) { toast(ex.message, "bad"); } } }, "Remove"))));
  drawPhotos(l?.photos || []);
  const only = ["animal", "houseplant"].includes(src?.kind), counted = src && !byHand && !only && !also;
  let sizeBox = null;
  const each = () => base ? Math.round(Number(sizeBox?.querySelector("input").value || 0) * base[1]) : 1, most = () => each() > 0 ? Math.floor(c.on_farm / each()) : 0;
  if (base) { sizeBox = field("size", base[0], { picks: "count", first: [...new Set((c.ways || []).map((w) => String(w.qty / base[1])))], type: "number", min: 0, step: "any", required: true, value: String(src.qty / base[1]) }); sizeBox.addEventListener("input", () => { const t = amounts?.[1].querySelector(".hint"); if (t) t.textContent = `At most ${most()}`; }); }
  const amounts = counted ? howMany(most, true, "", LOTS.includes(src.kind)) : null;
  // How live animals are sold: how grown, for meat, breeding or growing out, and by the animal, set or live weight.
  const names = v.stages?.length ? v.stages : d.stages, ways = src ? c.ways || [] : [], pieces = l ? l.parts.length === 1 && l.parts[0].unit === "piece" : !base || src.kind === "batch";
  const stage = field("stage", "How grown are they?", { options: names.map((x) => [x.id, x.name]).concat([["", "Not said"]]), value: v.stage || (src && !byHand && c.stages ? "adult" : "") });
  const purpose = field("purpose", "What are they sold for?", { options: [["", ""]] }), way = field("way", c?.stages ? "How do you sell them?" : "How do you sell it?", { options: [["", ""]] });
  const priced = field("per_kg", "The price is", { options: [["", "for " + (v.unit_label === "each" ? "each" : "one unit")], ["1", "for a kg, weighed before it leaves"]], value: v.per_kg ? "1" : "" });
  const animals = Math.max(1, l?.parts[0]?.qty || 1), known = l ? v.unit_g / animals : c.weight_g || 0;
  const weighs = field("weighs", "About how much one weighs (kg)", { picks: "kg_one", inputmode: "decimal", value: known ? String(+(known / 1000).toFixed(3)) : "", hint: c?.weighed_on ? "Your last weighing, " + fmtDate(c.weighed_on) : "Weigh a few and enter the average" });
  const about = h("p", { class: "small", role: "status" }), wean = c?.weaned_on ? h("p", { class: "small warn-text" }, `Still very young: most farms sell them after weaning, around ${fmtDate(c.weaned_on)}.`) : null;
  const pick = (f) => f.querySelector("[name]"), live = () => !!src && !byHand && !!c.stages || (d.categories.find((x) => x.id === pick(kind).value)?.live ?? false) || pick(kind).value === "fish";
  const fill = (f, options, want) => { const s = pick(f); clear(s).append(...options.map(([k, n]) => h("option", { value: k }, n))); s.value = options.some(([k]) => k === want) ? want : options[0]?.[0] ?? ""; };
  const kind = field("category", "Kind", { value: v.category, options: d.categories.map((x) => [x.id, x.name]) }), unit = field("unit_label", "Sold as", { picks: "shop_unit", first: [v.unit_label], required: true, value: v.unit_label, hint: base ? "For example 6 eggs, or 1 kg" : "For example each, 500 g jar, or 5 kg bag" });
  const price = field("price", `Price (${cur()})`, { picks: "price", first: c?.market_minor ? [plain(c.market_minor)] : [], inputmode: "decimal", value: plain(v.price_minor), hint: "" });
  const now = () => ways.find((w) => w.id === pick(way).value), byKg = () => pieces && (pick(priced).value === "1") && (live() || pick(kind).value === "meat");
  const show = () => {
    const on = live(), kgs = byKg(), grown = pick(stage).value;
    for (const [f, yes] of [[stage, on], [purpose, on], [way, ways.length], [priced, pieces && !ways.length && (on || pick(kind).value === "meat")], [weighs, on || kgs]]) f.style.display = yes ? "" : "none";
    if (wean) wean.style.display = grown === "baby" ? "" : "none";
    price.firstChild.textContent = kgs ? `Price for a kg (${cur()})` : `Price (${cur()})`;
    const mine = c?.market_minor && kgs && pick(purpose).value !== "breeding" ? c.market_minor : l && l.price_minor == null ? (kgs ? l.rate : l.price) : 0;
    const hint = price.querySelector(".hint"); if (hint) hint.textContent = mine ? `Empty = your selling price, now ${money(mine, cur())}` : on && !kgs || pick(purpose).value === "breeding" ? "Customers see it once it has a price" : "Empty = your price from Selling prices, if it has one";
    let each1 = 0; try { each1 = amount(pick(price).value) || mine; } catch { /* still typing */ }
    const g = Math.round(Number(pick(weighs).value.replace(",", ".")) * 1000) * (l ? animals : each());
    about.textContent = kgs ? (each1 && g > 0 ? `Customers see about ${money(Math.round(each1 * g / 1000), cur())} for about ${kg(g)}. ` : "") + "You weigh it before it leaves, and the price follows the scale." : "";
  };
  const reWay = () => { const w = now(); if (!w) return; if (sizeBox) { pick(sizeBox).value = String(w.qty / base[1]); sizeBox.dispatchEvent(new Event("input")); } pick(unit).value = w.unit_label; pick(priced).value = w.per_kg ? "1" : ""; show(); };
  const rePurpose = () => { if (ways.length) { const mine = ways.filter((w) => !c.stages || (w.stage === pick(stage).value && w.purpose === pick(purpose).value)); fill(way, mine.map((w) => [w.id, w.name]), pick(way).value); reWay(); } show(); };
  const reStage = (want) => {
    const grown = pick(stage).value, can = ways.length && c.stages ? ways.filter((w) => w.stage === grown).map((w) => w.purpose) : ["baby", "young"].includes(grown) ? [""] : ["meat", "breeding", ""];
    fill(purpose, [...new Set(can)].map((p) => [p, PURPOSE[p] || (["baby", "young"].includes(grown) ? "To grow out" : "To keep, or not said")]), typeof want === "string" ? want : pick(purpose).value || (can.includes(c?.purpose) ? c.purpose : can[0])); rePurpose();
  };
  if (c?.stages && !l) pick(stage).lastChild.remove(); // from the farm's records it is always one of the three
  pick(stage).onchange = () => reStage(); pick(purpose).onchange = rePurpose; pick(way).onchange = reWay; pick(priced).onchange = show; pick(kind).onchange = show;
  for (const f of [weighs, price]) f.addEventListener("input", show);
  if (sizeBox) sizeBox.addEventListener("input", () => src.kind === "batch" && show());
  const file = h("input", { type: "file", name: "", accept: "image/*", multiple: true });
  formModal(l ? "Edit " + l.title : "Sell on the website", "🛒", [
    tick("live", "Publish to website", v.status === "live"),
    h("div", { class: "two" }, field("title", "Name customers see", { required: true, value: v.title }), kind),
    also ? h("p", { class: "muted small" }, `Shares its stock with ${also.title}: when one sells, there are fewer of both.`) : null,
    h("div", { class: "two" }, stage, purpose), wean, way, priced,
    base ? h("div", { class: "two" }, sizeBox, unit) : unit, weighs,
    h("div", { class: "two" }, price, field("max", "Most in one cart", { picks: "cart", type: "number", min: 1, step: 1, value: String(v.max_per_cart) })), about,
    byHand ? h("div", { class: "two" }, field("first", v.preorder_on ? "How many can be ordered ahead" : "How many you have", { picks: "count0", type: "number", min: 0, step: 1, required: true, value: "" }), v.preorder_on ? null : field("made_on", "Made or packed on", { type: "date", max: today(), value: today() })) : null,
    counted ? amounts[0] : null, counted && c.why && !c.on_farm ? h("p", { class: "small warn-text" }, c.why) : null,
    src && c.usual ? h("div", null, usual(c.usual), field("shelf_days", "Yours keeps for how many days? (optional)", { picks: "days", type: "number", min: 0, max: 3650, step: 1, hint: "After that it comes off the website by itself." })) : null,
    field("description", "About it", { type: "textarea", value: v.description }), field("care", "Care or storage", { picks: "care:" + v.category, value: v.care, maxlength: 2000 }),
    h("div", null, h("b", null, "Photos"), photos, file, c?.farm_photo ? tick("farm_photo", "Use the farm's own photo", true) : null),
    h("details", null, h("summary", null, "Deposit, pre-order and tax"), h("div", { class: "form", style: { marginTop: "10px" } }, h("div", { class: "two" }, field("deposit", `Deposit to reserve (${cur()})`, { picks: "money", inputmode: "decimal", value: plain(v.deposit_minor), hint: "The rest is paid on collection" }), field("preorder_on", "Pre-order: ready around", { type: "date", value: v.preorder_on })),
      h("div", { class: "two" }, field("tax", "Tax included in the price, %", { picks: "tax", type: "number", min: 0, max: 50, step: "0.01", value: String(v.tax_bp / 100) }), inIndia() ? field("hsn", "HSN code", { value: v.hsn, hint: "The usual code is filled in. Ask your accountant if unsure." }) : h("input", { type: "hidden", name: "hsn", value: v.hsn })), d.settings?.tax_number || !inIndia() ? null : h("p", { class: "small muted" }, "GST is shown on invoices only after you add your GSTIN in Setup."))),
    l && c?.ways?.some((w) => w.stage) ? h("button", { class: "btn", type: "button", onclick: () => { document.querySelector(".modal .x")?.click(); editModal(d, null, c, l); } }, "＋ Sell these another way too") : null,
    l ? h("button", { class: "btn ghost", type: "button", onclick: async (e) => { if (await confirmBox(`Remove ${l.title} from the shop?`, "Past orders keep it. Your farm record isn't touched.", "Remove")) { try { await api.del(at("/listings/" + l.id)); document.querySelector(".modal .x")?.click(); toast("Removed from the shop"); rerender(); } catch (ex) { toast(ex.message, "bad"); } } } }, "🗑 Remove from the shop") : null,
  ], "Save", async (f) => {
    const on = live(), kgs = byKg(), one = Math.round(Number((f.weighs || "0").replace(",", ".")) * 1000);
    if ((on || kgs) && !(one >= 0)) throw new Error("Enter the weight in kg, for example 1.5.");
    if (kgs && !one) throw new Error("Enter about how much one weighs, so customers see about what it costs.");
    const how = { stage: on ? f.stage : "", purpose: on ? f.purpose : now()?.purpose || (src ? "" : v.purpose), per_kg: kgs, unit_g: on || kgs ? one * (l ? animals : each()) : 0 };
    const price = amount(f.price), next = body(v, { title: f.title, category: f.category, unit_label: f.unit_label, price_minor: price || null, deposit_minor: amount(f.deposit), max_per_cart: whole(f.max, "the most in one cart"), description: f.description, care: f.care, preorder_on: f.preorder_on, tax_bp: Math.round(Number(f.tax) * 100), hsn: f.hsn, status: f.live ? "live" : "paused", ...how });
    const sell = counted && f.sell === "some" ? whole(f.units || "-", "how many to sell") : null, older = byHand && !f.preorder_on && f.made_on && f.made_on !== today();
    if (sell != null && sell > most()) throw tooMany(most());
    const saved = l ? await api.put(at("/listings/" + l.id), next) : await api.post(at("/listings"), { listing: next, from: [{ ...src, ...(base && { qty: each() }), ...(sell != null && { sell }), ...(f.shelf_days && { shelf_days: whole(f.shelf_days, "the days") }) }], stock: byHand && !older ? whole(f.first, "how many") : 0, farm_photo: f.farm_photo ? c.farm_photo : "" });
    if (older && whole(f.first, "how many")) try { await api.put(at(`/listings/${saved.id}/stock`), { units: whole(f.first, "how many"), note: "", made_on: f.made_on }); } catch (ex) { toast("Saved, but the count wasn't: " + ex.message, "bad"); }
    for (const one of file.files) try { await api.post(at(`/listings/${saved.id}/photos`), { data: await shrink(one) }); } catch (ex) { toast(`Saved, but ${one.name} wasn't added: ${ex.message}`, "bad"); }
    // Say at once when nobody can buy it yet, and why.
    if (!f.live) return { say: l ? "Saved" : "Saved, not on sale yet" };
    if (saved.meat_wait) return { say: saved.why };
  }, l ? "Saved" : "On the website", true);
  reStage(v.purpose);
}

function boxModal(d) {
  const can = d.listings.filter((l) => l.parts.length === 1 && !l.preorder_on);
  formModal("A box of products", "🧺", [h("div", { class: "two" }, field("title", "Name of the box", { picks: "box_name", required: true }), field("price", `Price (${cur()})`, { picks: "price", required: true, inputmode: "decimal" })), field("description", "About it", { type: "textarea" }), h("p", { class: "muted small" }, "How many of each go in? The box sells out when any of them does."),
    can.map((l) => field("n_" + l.id, `${l.title} (${l.unit_label})`, { picks: "count0", type: "number", min: 0, step: 1, value: "0" }))], "Put the box on sale", (f) => {
    const from = can.filter((l) => whole(f["n_" + l.id], l.title)).map((l) => ({ kind: "", id: "", product: "", unit: "", shelf_days: null, pool_id: l.parts[0].pool_id, qty: l.parts[0].qty * Number(f["n_" + l.id]) }));
    if (!from.length) throw new Error("Put at least one product in the box.");
    return api.post(at("/listings"), { listing: { title: f.title, description: f.description, category: "bundle", unit_label: "box", price_minor: amount(f.price) || null, max_per_cart: 5, status: "live" }, from, stock: 0 });
  }, "The box is on the website");
}

async function shrink(file) {
  const bmp = await createImageBitmap(file).catch(() => null);
  if (!bmp) throw new Error("it isn't a photo the browser can read");
  const k = Math.min(1, 1280 / Math.max(bmp.width, bmp.height)), c = h("canvas");
  c.width = Math.round(bmp.width * k); c.height = Math.round(bmp.height * k);
  c.getContext("2d").drawImage(bmp, 0, 0, c.width, c.height);
  bmp.close?.();
  return c.toDataURL("image/jpeg", 0.85); // drawing it again also drops where it was taken
}

// ---------- Orders ----------

const NEXT = { preparing: "🧺 Start preparing", packed: "📦 Packed", out_for_delivery: "🚚 Out for delivery", delivered: "✅ Mark as delivered", cancelled: "Cancel" };
const tone = (s) => ({ delivered: " active", cancelled: " sold", refunded: " sold", awaiting_payment: " served" }[s] || " dry");

async function orders(el, d, openID) {
  const all = await api.get(at("/orders")), of = (...st) => all.filter((o) => st.includes(o.status)), next = (l) => l.sort((a, b) => a.created_ms - b.created_ms), unpaid = of("awaiting_payment");
  // By stage, as selling sites do. What still needs work is oldest first, so the one to do next is on top.
  if (!all.length) el.append(h("div", { class: "card" }, empty("📦", "No orders here yet.")));
  else el.append(listTabs("shop-orders", [["pack", "To pack", next(of("paid", "preparing"))], ["ready", "Packed", next(of("packed"))], ["way", "On the way", next(of("out_for_delivery"))], ["delivered", "Delivered", of("delivered")],
    ...(unpaid.length ? [["unpaid", "Not paid", unpaid]] : []), ["off", "Cancelled", of("cancelled", "refunded")]], orderList));
  if (openID) orderModal(openID);
}

const orderList = (list) =>  list.length ? h("div", { class: "list" }, list.map((o) => h("button", { class: "item", onclick: () => orderModal(o.id) }, h("div", { class: "main-text" }, h("div", { class: "title" }, `${o.number} · ${o.name}`), h("div", { class: "meta wrap" }, `${o.items.map((i) => `${i.qty} × ${i.title}`).join(", ")} · ${when(o.created_ms)}`), h("div", { class: "meta wrap" }, o.mode === "pickup" ? "🏠 Collects from the farm" : `📍 ${[o.address.name || o.name, o.address.line1, o.address.city, o.address.postcode].filter(Boolean).join(", ")}`), h("div", { class: "row", style: { marginTop: "4px" } }, h("span", { class: "pill plain" + tone(o.status) }, o.status_label), h("b", null, money(o.total_minor, o.currency)))))))
    : h("div", { class: "card" }, empty("📦", "No orders here now."));

// weighModal takes the real weight of what is sold by weight; the price follows.
function weighModal(o, m) {
  const list = o.items.filter((i) => i.rate_minor), said = h("p", { role: "status" }), grams = (v) => Math.round(Number(String(v).replace(",", ".")) * 1000);
  const boxes = list.map((i) => field("w_" + i.id, `${i.qty} × ${i.title}: all together, kg`, { picks: "kg_one", required: true, inputmode: "decimal", value: i.weighed_g ? String(i.weighed_g / 1000) : "", hint: `Expected about ${kg(i.unit_g * i.qty)}, at ${money(i.rate_minor, o.currency)} a kg` }));
  const total = () => { const sums = list.map((i, n) => { const g = grams(boxes[n].querySelector("input").value); return g > 0 ? Math.round(i.rate_minor * g / 1000) : i.line_minor; }); said.textContent = `New total ${money(o.total_minor + sums.reduce((a, b, n) => a + b - list[n].line_minor, 0), o.currency)}, was ${money(o.total_minor, o.currency)}`; };
  for (const b of boxes) b.addEventListener("input", total);
  total();
  formModal("Weigh order " + o.number, "⚖️", [...boxes, said], "Save", async (f) => {
    const items = list.map((i) => ({ item: i.id, grams: grams(f["w_" + i.id]) }));
    if (items.some((x) => !(x.grams > 0))) throw new Error("Enter the weight in kg, for example 1.5.");
    await api.post(at(`/orders/${o.id}/weigh`), { items }); m.close();
  }, "Weighed. The customer is told");
}

const place = (a) => [a.line1, a.line2, [a.city, a.postcode].filter(Boolean).join(" "), a.region].filter(Boolean);
const shipFields = (o) => [field("courier", "Sent with (optional)", { picks: "courier", value: o.courier, hint: "For a company in the list, the customer gets a button to its tracking page." }),
  h("div", { class: "two" }, field("tracking", "Tracking number (optional)", { value: o.tracking, maxlength: 80 }), field("bill_no", "Bill or invoice number (optional)", { value: o.bill_no, maxlength: 80 }))];
const shipment = (f) => ({ courier: f.courier || "", tracking: f.tracking || "", bill_no: f.bill_no || "" });

// deliverModal asks before an order is marked delivered: it can't be taken back, and the farm's stock goes down.
function deliverModal(o, m) {
  if (o.to_weigh) return weighModal(o, m);
  if (o.over_minor) return toast(`It weighed less than was paid for. Refund ${money(o.over_minor, o.currency)} first.`, "bad");
  if (o.owed_minor) return toast(`${money(o.owed_minor, o.currency)} is still to pay. Take the balance first.`, "bad");
  const pickup = o.mode === "pickup";
  formModal(pickup ? "Has it been collected?" : "Has it been delivered?", "✅", [
    h("p", null, h("b", null, `Order ${o.number}: `), o.items.map((i) => `${i.qty} × ${i.title}`).join(", ")),
    h("p", null, pickup ? `Collected by ${o.name}.` : ["Delivered to ", h("b", null, o.address.name || o.name), `, ${place(o.address).join(", ")}.`]),
    pickup ? null : shipFields(o),
    o.live && !o.checked_by ? tick("healthy", "I checked the animals today: healthy and fit to travel", false) : null,
    field("note", "Note for the customer (optional)", { picks: "customer_note" }),
    h("p", { class: "muted small" }, "The customer is told, and what they bought comes off your farm's stock. This can't be undone."),
  ], pickup ? "Yes, collected" : "Yes, delivered", async (f) => { await api.post(at(`/orders/${o.id}/step`), { status: "delivered", ...shipment(f), note: f.note || "", healthy: !!f.healthy }); m?.close(); }, pickup ? "Collected. The customer is told" : "Delivered. The customer is told");
}

// orderModal shows one website order. The farm's own order book opens it too, by the id of its line.
export async function orderModal(id, deliver = false) {
  let o;
  try { o = await api.get(at("/orders/" + id)); } catch (ex) { return toast(ex.message, "bad"); }
  id = o.id;
  if (deliver && !o.to_weigh && !o.over_minor && !o.owed_minor) return deliverModal(o);
  const c = o.currency, a = o.address, again = () => { m.close(); rerender(); };
  // After a step the order opens again, ready for the next one.
  const reopen = (s) => { if (s !== "cancelled") setTimeout(() => orderModal(id), 300); };
  const run = (btn, fn, done) => busy(btn, async () => { try { await fn(); toast(done); again(); } catch (ex) { toast(ex.message, "bad"); } });
  const body = (s, f = {}) => ({ status: s, ...shipment(f), note: f.note || "", healthy: !!f.healthy });
  const step = (s) => {
    const check = o.live && !o.checked_by && s !== "preparing" && s !== "cancelled";
    const b = h("button", { class: "btn" + (s === o.next?.[0] && s !== "cancelled" ? " primary" : ""), type: "button" }, s === "delivered" && o.mode === "pickup" ? "✅ Handed over" : NEXT[s] || s);
    b.onclick = () => s === "delivered" ? deliverModal(o, m)
      : s === "out_for_delivery" || check ? formModal(NEXT[s], "", [s === "out_for_delivery" ? shipFields(o) : null, check ? tick("healthy", "I checked the animals today: healthy and fit to travel", false) : null, field("note", "Note for the customer (optional)", { picks: "customer_note" })], "Save", async (f) => { await api.post(at(`/orders/${id}/step`), body(s, f)); m.close(); reopen(s); }, "The customer is told")
      : run(b, async () => { await api.post(at(`/orders/${id}/step`), body(s)); reopen(s); }, "The customer is told");
    return b;
  };
  const sending = o.mode === "delivery" && ["paid", "preparing", "packed", "out_for_delivery", "delivered"].includes(o.status), known = o.courier || o.tracking || o.bill_no;
  const copy = async () => { try { await navigator.clipboard.writeText([a.name || o.name, ...place(a), "Phone " + (a.phone || o.phone)].join("\n")); toast("Address copied"); } catch { toast("Select the address to copy it", "bad"); } };
  const left = o.paid_minor - o.refunded_minor;
  const m = modal({ title: "Website order " + o.number, icon: "📦", wide: true, body: h("div", { class: "form", style: { gridTemplateColumns: "minmax(0, 1fr)" } },
    h("div", null, h("span", { class: "pill plain" + tone(o.status) }, o.status_label), o.test ? h("span", { class: "pill plain", style: { marginLeft: "6px" } }, "Test, no money taken") : null),
    o.to_weigh ? h("p", { class: "small warn-text" }, "⚖️ Weigh it before it leaves. The total is only about right until then.") : null,
    o.over_minor ? h("p", { class: "small warn-text" }, `It weighed less than was paid for. Refund ${money(o.over_minor, c)}.`) : null,
    h("div", { class: "row", style: { flexWrap: "wrap" } }, o.items.some((i) => i.rate_minor) && ["paid", "preparing", "packed"].includes(o.status) ? h("button", { class: "btn" + (o.to_weigh ? " primary" : ""), type: "button", onclick: () => weighModal(o, m) }, o.to_weigh ? "⚖️ Weigh" : "⚖️ Weigh again") : null, o.next.map(step), isManager() && o.owed_minor > 0 && left > 0 ? h("button", { class: "btn", type: "button", onclick: () => formModal("Take the balance", "💵", [h("p", null, `${o.name} still pays ${money(o.owed_minor, c)}.`), field("method", "Paid by", { options: [["cash", "Cash"], ["upi", "UPI"], ["bank", "Bank transfer"]] })], "Paid in full", async (f) => { await api.post(at(`/orders/${id}/balance`), { method: f.method }); m.close(); }, "Saved as income") }, `💵 Take ${money(o.owed_minor, c)}`) : null,
      isManager() && left > 0 ? h("button", { class: "btn", type: "button", onclick: () => refundModal(o, c, left, m) }, "↩️ Refund") : null,
      o.invoice ? h("a", { class: "btn", href: at(`/orders/${id}/invoice`), target: "_blank" }, "🧾 Invoice") : null, (o.credits || []).map((x) => h("a", { class: "btn", href: at(`/orders/${id}/invoice?credit=${x.number}`), target: "_blank" }, `🧾 ${x.number}`))),
    h("div", { class: "two", style: { overflowWrap: "anywhere" } },
      h("div", { style: { minWidth: 0 } }, h("h4", null, o.mode === "pickup" ? "🏠 Collects from the farm" : "📍 Deliver to"),
        o.mode === "pickup" ? null : [h("b", null, a.name || o.name), place(a).map((x) => h("div", null, x)), h("div", null, h("a", { href: "tel:" + (a.phone || o.phone) }, a.phone || o.phone)),
          h("div", { class: "row", style: { flexWrap: "wrap", margin: "8px 0" } }, h("button", { class: "btn small", type: "button", onclick: copy }, "📋 Copy the address"), sending ? h("a", { class: "btn small", href: at(`/orders/${id}/label`), target: "_blank" }, "🖨️ Print address label") : null, h("a", { class: "btn small", target: "_blank", rel: "noopener noreferrer", href: "https://www.google.com/maps/search/?api=1&query=" + encodeURIComponent(place(a).join(", ")) }, "🗺️ Map"))],
        h("div", null, o.slot_on ? `${fmtDate(o.slot_on)}, ${o.slot}` : "Arrange a time with them"), o.checked_by ? h("div", { class: "small ok-text" }, "Health check: " + o.checked_by) : null, o.note ? h("div", { class: "small" }, "Note: " + o.note) : null),
      h("div", { style: { minWidth: 0 } }, h("h4", null, "Customer"), h("div", null, o.name), h("div", null, h("a", { href: "tel:" + o.phone }, o.phone)), h("div", null, h("a", { href: "mailto:" + o.email }, o.email)),
        h("h4", { style: { marginTop: "10px" } }, "Billing address"), o.mode === "delivery" && !o.billing ? h("div", { class: "small" }, "Same as delivery") : h("div", { class: "small" }, [(o.billing || a).name || o.name, ...place(o.billing || a)].join(", ")))),
    sending ? h("div", null, h("h4", null, "🚚 Shipping"), o.courier ? line("Sent with", o.courier) : null, o.tracking ? line("Tracking number", o.tracking) : null, o.bill_no ? line("Bill number", o.bill_no) : null,
      h("div", { class: "row", style: { flexWrap: "wrap", marginTop: "6px" } }, h("button", { class: "btn small", type: "button", onclick: () => formModal("Shipping details", "🚚", [...shipFields(o)], "Save", async (f) => { await api.put(at(`/orders/${id}/shipping`), shipment(f)); m.close(); }, "Saved. The customer can see it") }, known ? "✏️ Change shipping details" : "＋ Add shipping details"), o.track_url ? h("a", { class: "btn small", href: o.track_url, target: "_blank", rel: "noopener noreferrer" }, "Track it") : null)) : null,
    h("div", null, h("h4", null, "Items"), o.items.map((i) => line(itemText(i, c) + (i.returned_qty ? ` · ${i.returned_qty} taken back` : ""), money(i.line_minor, c))), o.fee_minor ? line("Delivery", money(o.fee_minor, c)) : null, line("Total", money(o.total_minor, c)), o.credit_minor ? line("Taken off", money(-o.credit_minor, c)) : null, line("Paid", money(o.paid_minor, c), "ok-text"), o.owed_minor ? line("Still to pay", money(o.owed_minor, c), "warn-text") : null, o.refunded_minor ? line("Refunded", money(o.refunded_minor, c)) : null),
    h("div", null, h("h4", null, "What happened"), events(o.events))) });
}
// refundModal takes items off an order one by one, or gives back an amount.
function refundModal(o, c, left, over) {
  const open = o.items.filter((i) => i.qty > (i.returned_qty || 0)), whole = !o.over_minor && open.length > 0;
  const reason = field("reason", "Why", { picks: "refund_reason", required: true, value: o.over_minor ? "It weighed less than expected" : "" });
  const back = o.status !== "delivered", rows = open.map((i) => {
    const max = i.qty - (i.returned_qty || 0);
    return h("div", { class: "fact" }, h("b", null, itemText(i, c)), h("div", { class: "two" }, field("n_" + i.id, `How many to refund (up to ${max})`, { type: "number", min: 0, max, step: 1, value: "0" }), h("div", { style: { alignSelf: "center" } }, tick("s_" + i.id, "Put back in stock", back))));
  });
  const items = h("div", { class: "form" }, rows, o.fee_minor ? tick("fee", `Refund the delivery charge too (${money(o.fee_minor, c)})`, false) : null);
  const sum = h("div", { class: "form" }, field("amount", `Amount (${c})`, { picks: "money", inputmode: "decimal", value: plain(o.over_minor || left) }));
  const how = field("how", "What to refund", { value: whole ? "items" : "amount", options: [...(whole ? [["items", "Some or all items"]] : []), ["amount", "An amount of money"]] });
  const draw = () => { const v = how.querySelector("select,input").value; items.hidden = v !== "items"; sum.hidden = v === "items"; };
  how.addEventListener("change", draw); draw();
  formModal("Refund order " + o.number, "↩️", [h("p", null, o.test ? "This was a test payment, so no real money moves." : "The money goes back the way it was paid."), how, items, sum, reason], "Refund", async (f) => {
    const body = { reason: f.reason };
    if (f.how === "items") {
      body.lines = open.map((i) => ({ id: i.id, qty: Number(f["n_" + i.id]) || 0, restock: !!f["s_" + i.id] })).filter((x) => x.qty > 0);
      body.fee = !!f.fee;
      if (!body.lines.length && !body.fee) throw new Error("Say how many of an item to refund.");
    } else body.amount_minor = amount(f.amount);
    await api.post(at(`/orders/${o.id}/refund`), body); over.close();
  }, "Refund started");
}

const DONE = { awaiting_payment: "Waiting for payment", paid: "Payment confirmed", preparing: "Preparing", packed: "Packed", out_for_delivery: "Out for delivery", delivered: "Delivered", cancelled: "Cancelled", refunded: "Refunded" };
const events = (list, withOrder) => h("div", { class: "list" }, list.map((e) => h("div", { class: "item" }, h("div", { class: "main-text" }, h("div", { class: "title" }, withOrder && e.number ? h("a", { href: "#/shop?tab=orders&order=" + e.order_id }, e.number) : null, withOrder && e.number ? " · " : "", e.note || DONE[e.status] || e.status), h("div", { class: "meta" }, `${when(e.at_ms)} · ${e.actor}`)))));

// ---------- The order agent ----------

async function log(el, d) {
  const r = await api.get(at("/log")), mail = { sent: "✅ Sent", queued: "⏳ Waiting", failed: "⚠️ Not sent" };
  el.append(h("p", { class: "muted" }, "Every 15 seconds the agent releases carts that ran out of time, checks payments, looks for late orders and wrong stock, and emails customers."));
  el.append(r.alerts.length ? alerts(r.alerts, d) : h("div", { class: "card", style: { marginBottom: "14px" } }, empty("✅", "Nothing is late and the stock agrees.")));
  if (!r.email_ready) el.append(note("Email isn't set up, so messages wait here unsent. Add the FARM_SMTP settings to turn it on."));
  el.append(h("div", { class: "grid cols-2 loose" }, h("div", { class: "card" }, h("h2", null, "Latest steps"), r.events.length ? events(r.events, true) : empty("🤖", "Orders will show here step by step.")),
    h("div", { class: "card" }, h("h2", null, "Emails to customers"), r.emails.length ? h("div", { class: "list" }, r.emails.map((m) => h("details", { class: "item", style: { display: "block" } }, h("summary", null, h("b", null, m.subject), h("div", { class: "meta wrap" }, `${m.to} · ${when(m.created_ms)} · ${mail[m.status] || m.status}${m.error ? ": " + m.error : ""}`)), h("p", { class: "small", style: { whiteSpace: "pre-line", overflowWrap: "anywhere" } }, m.body)))) : empty("✉️", "No emails yet."))));
}

// ---------- The key to customers' details ----------

// locked is all there is to see until the recovery key is entered: nothing about customers can be read.
function locked(el) {
  const owner = isOwner();
  el.append(h("div", { class: "page-head" }, h("h1", null, "🛒 Website shop")), h("div", { class: "card", style: { maxWidth: "560px" } }, h("h2", null, "🔒 Customers' details are locked"),
    h("p", null, "They are encrypted, and the key isn't on this computer. The website is closed until it is back. The rest of the farm works as usual."),
    owner ? unlockForm() : h("p", { class: "muted" }, "Ask the farm's owner to enter the recovery key here.")));
}

function unlockForm() {
  const err = h("p", { class: "error-text", role: "alert" }), btn = h("button", { class: "btn primary" }, "Open");
  const form = h("form", { class: "form", onsubmit: (e) => { e.preventDefault(); err.textContent = ""; busy(btn, async () => { try { await api.post(at("/unlock"), { key: formData(form).key }); toast("Customers' details are open again"); rerender(); } catch (ex) { err.textContent = ex.message; } }); } },
    field("key", "Recovery key", { required: true, autocomplete: "off", hint: "14 groups of 4 letters and numbers" }), err, btn);
  return form;
}

function keyCard(d) {
  const show = () => {
    const err = h("p", { class: "error-text", role: "alert" }), btn = h("button", { class: "btn primary" }, "Show the key");
    const form = h("form", { class: "form", onsubmit: (e) => { e.preventDefault(); err.textContent = ""; busy(btn, async () => { try { const r = await api.post(at("/recovery-key"), { password: formData(form).password }); reveal(r.key); } catch (ex) { err.textContent = ex.message; } }); } },
      field("password", "Your Farm Manager password", { type: "password", required: true, autocomplete: "current-password" }), err, btn);
    const m = modal({ title: "Recovery key", icon: "🔑", body: form });
    const reveal = (key) => {
      const kept = h("button", { class: "btn primary", type: "button" }, "I have written it down");
      kept.onclick = () => busy(kept, async () => { try { await api.post(at("/recovery-key/saved"), {}); m.close(); toast("Good. Keep it somewhere safe"); rerender(); } catch (ex) { toast(ex.message, "bad"); } });
      form.replaceWith(h("div", { class: "form" }, h("p", null, "Write this on paper, or keep it in a password manager. Don't keep it only on this computer, and don't send it to anyone."),
        h("p", { style: { fontFamily: "ui-monospace, Consolas, monospace", fontSize: "1.1rem", lineHeight: "1.9", wordSpacing: ".4em", padding: "12px", border: "1px solid var(--border)", borderRadius: "12px", userSelect: "all" } }, key.split("-").join(" ")), kept));
    };
  };
  return h("div", { class: "card" }, h("h2", null, "Customers' details"), line("Encrypted", "✅ Yes", "ok-text"), line("Recovery key written down", d.key_saved ? "✅ Yes" : "Not yet", d.key_saved ? "ok-text" : "muted"),
    h("p", { class: "muted small" }, "Names, phone numbers, emails and addresses are encrypted with a key that only this computer's user can open. If the computer is lost or replaced, the recovery key is the only way to read them from a backup."),
    isOwner() ? h("button", { class: "btn", type: "button", onclick: show }, "🔑 Show the recovery key") : null);
}

// ---------- Setup ----------

function setup(el, d) {
  const s = d.settings, yes = (on, text) => line(text, on ? "✅ Ready" : "Not set", on ? "ok-text" : "muted");
  const save = (btn, fn, done) => busy(btn, async () => { try { await fn(); toast(done); rerender(); } catch (ex) { toast(ex.message, "bad"); } });
  const btn = h("button", { class: "btn primary" }, "Save");
  const missing = [(d.listings || []).some((l) => l.status === "live") ? "" : "Nothing is on sale yet, so customers would see an empty shop.", d.zones?.length ? "" : "No delivery area is set, so customers can only collect from the farm."].filter(Boolean);
  const form = h("form", { class: "form card", onsubmit: (e) => { e.preventDefault(); const f = formData(form); save(btn, () => api.put(at("/settings"), { name: f.name, open: f.open, settings: { ...s, chat_off: !f.chat, ...Object.fromEntries(["tagline", "about", "phone", "email", "address", "tax_number", "food_licence", "dog_breeder_reg", "live_fish_policy", "live_animal_policy", "refund_policy"].map((k) => [k, f[k]])), pack_hours: whole(f.pack_hours, "the hours"), dispatch_hours: whole(f.dispatch_hours, "the hours") } }), "Saved"); } },
    h("h2", null, "The shop"), tick("open", "Open: customers can see and buy", d.open), missing.length ? h("p", { class: "warn-text" }, missing.join(" ")) : null, tick("chat", "Assistant: customers can ask about products, nutrients and their orders", !s.chat_off), field("name", "Shop name", { required: true, value: d.name }), field("tagline", "Welcome line", { value: s.tagline }), field("about", "About the farm", { type: "textarea", value: s.about }),
    h("div", { class: "two" }, field("phone", "Phone customers can call", { type: "tel", value: s.phone }), field("email", "Email", { type: "email", value: s.email })), field("address", "Address on invoices", { type: "textarea", value: s.address, hint: "Everyone who opens the shop can see this" }),
    h("div", { class: "two" }, field("tax_number", inIndia() ? "GSTIN" : "VAT or tax number (optional)", { value: s.tax_number }), field("food_licence", inIndia() ? "FSSAI number" : "Food business number (optional)", { value: s.food_licence })), field("dog_breeder_reg", inIndia() ? "Dog breeder registration" : "Dog breeding licence", { value: s.dog_breeder_reg, hint: inIndia() ? "From the State Animal Welfare Board. Needed before puppies can be sold." : "From your local council. Needed before puppies can be sold." }),
    field("refund_policy", "If something is wrong", { type: "textarea", value: s.refund_policy }), field("live_fish_policy", "Live fish terms", { type: "textarea", value: s.live_fish_policy }), field("live_animal_policy", "Animals and birds terms", { type: "textarea", value: s.live_animal_policy }),
    h("div", { class: "two" }, field("pack_hours", "Warn me if not packed within (hours)", { picks: "hours", type: "number", min: 1, step: 1, value: String(s.pack_hours) }), field("dispatch_hours", "Warn me if not sent within (hours)", { picks: "hours", type: "number", min: 1, step: 1, value: String(s.dispatch_hours) })), h("div", null, btn));

  const kinds = [["", "Everything except live animals"], ...d.categories.map((x) => [x.id, x.name])], zones = h("div", { class: "stack" }), slots = h("div", { class: "stack" });
  const cut = () => h("button", { class: "btn ghost small", type: "button", onclick: (e) => e.target.closest("fieldset").remove() }, "✕ Remove");
  const group = (...kids) => h("fieldset", { class: "form", style: { border: "1px solid var(--border)", borderRadius: "12px", padding: "12px" } }, kids);
  const zone = (z = {}) => zones.append(group(h("div", { class: "two" }, field("category", "What", { value: z.category || "", options: kinds }), field("prefixes", inIndia() ? "PIN codes, or how they begin" : "Postcodes, or how they begin", { value: z.prefixes || "", placeholder: inIndia() ? "600, 601204" : "BN, TN22" })), h("div", { class: "two" }, field("fee", `Delivery fee (${cur()})`, { picks: "fee", inputmode: "decimal", value: plain(z.fee_minor) }), field("free", `Free above (${cur()})`, { picks: "free_above", inputmode: "decimal", value: plain(z.free_minor) })), cut()));
  const slot = (x = {}) => slots.append(group(h("div", { class: "two" }, field("mode", "For", { value: x.mode || "delivery", options: [["delivery", "Delivery"], ["pickup", "Pickup or farm visit"]] }), field("weekday", "Day", { value: String(x.weekday ?? 6), options: DAYS.map((n, i) => [String(i), n]) })), h("div", { class: "two" }, field("from", "From", { type: "time", value: x.from || "07:00" }), field("to", "To", { type: "time", value: x.to || "09:00" })), field("capacity", "Most orders", { picks: "count", type: "number", min: 1, step: 1, value: String(x.capacity || 20) }), cut()));
  d.zones.forEach(zone); d.slots.forEach(slot);
  const read = (box) => [...box.querySelectorAll("fieldset")].map((f) => formData({ elements: f.elements }));
  const go2 = h("button", { class: "btn primary", type: "button" }, "Save delivery");
  go2.onclick = () => save(go2, () => api.put(at("/delivery"), { zones: read(zones).map((z) => ({ id: "", category: z.category, prefixes: z.prefixes, fee_minor: amount(z.fee), free_minor: amount(z.free) })), slots: read(slots).map((x) => ({ id: "", mode: x.mode, weekday: Number(x.weekday), from: x.from, to: x.to, capacity: whole(x.capacity, "the most orders") })) }), "Delivery saved");
  el.append(h("div", { class: "grid cols-2 loose" }, form, h("div", { class: "stack" }, keyCard(d),
    h("div", { class: "card" }, h("h2", null, "Connections"), yes(d.payments !== "sandbox", "Real payments (Razorpay)"), yes(d.email_ready, "Email"), yes(d.google, "Sign in with Google"), yes(d.instagram, "Sign in with Instagram"), yes(d.chat_model, "AI model for the shop's assistant"), d.chat_model ? null : h("p", { class: "muted small" }, "Without a model the assistant still answers the usual questions, by fixed rules."), h("p", { class: "muted small" }, "Keys go in the settings file on this computer, never here. The guide docs/SHOP.md lists them."), line("Address", d.url)),
    h("div", { class: "card" }, h("h2", null, "Where you deliver"), h("p", { class: "muted small" }, "Anything not covered here can still be collected from the farm."), zones, h("button", { class: "btn small", type: "button", style: { margin: "10px 0" }, onclick: () => zone() }, "＋ Add an area"), h("h2", null, "Delivery and pickup times"), slots, h("button", { class: "btn small", type: "button", style: { margin: "10px 0" }, onclick: () => slot() }, "＋ Add a time"), h("div", null, go2)), foodCard())));
}

// What each food on sale was matched to, so that a wrong match can be hidden.
function foodCard() {
  const box = h("div", { class: "card", hidden: true });
  const draw = async () => {
    const list = await api.get(at("/nutrition"));
    box.hidden = !list.length;
    box.replaceChildren(h("h2", null, "Nutrition shown to customers"), h("p", { class: "muted small" }, "Typical figures from USDA FoodData Central, on each product's page and in the assistant. Hide one if it was matched to the wrong food."),
      ...list.map((x) => h("div", { class: "row between", style: { padding: "8px 0", borderTop: "1px solid var(--border)" } }, h("div", null, h("strong", null, x.title), h("p", { class: "muted small" }, x.hidden ? "Hidden" : x.food || "Not found yet")),
        x.food || x.hidden ? h("button", { class: "btn small", type: "button", "aria-label": (x.hidden ? "Show nutrition for " : "Hide nutrition for ") + x.title, onclick: (e) => busy(e.currentTarget, async () => { try { await api.put(at(`/listings/${x.id}/nutrition`), { hide: !x.hidden }); await draw(); } catch (ex) { toast(ex.message, "bad"); } }) }, x.hidden ? "Show" : "Hide") : null)));
  };
  draw().catch(() => {});
  return box;
}
