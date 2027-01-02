// Pages that help a farmer do better: the weekly report, early warnings, what earns most, when to sell, deaths, the
// weather for the animals and the next crop. And the farm's business: selling prices, orders, and workers.

import { api, newId } from "../api.js";
import { h, clear, modal, field, formData, busy, toast, empty, label, money, toMinor, fmtDate, today, confirmBox, currencyDigits, callName, listTabs, nDays } from "../ui.js";
import { state, farmPath, isManager, species, cur } from "../state.js";
import { go, query, rerender } from "../app.js";
import { locationFields } from "../location.js";

const fmt = (n) => (Math.round((Number(n) || 0) * 100) / 100).toLocaleString();
const day = (iso) => fmtDate(String(iso || "").slice(0, 10));
const plain = (minor) => minor ? String(minor / 10 ** currencyDigits(cur())) : "";
const head = (title, sub, ...actions) => h("div", { class: "page-head" }, h("div", null, h("h1", null, title), h("p", { class: "sub" }, sub)), actions.some(Boolean) ? h("div", { class: "row" }, actions) : null);
const line = (name, value, tone = "") => h("div", { class: "ledger-line" }, h("span", null, name), h("b", { class: tone }, value));
const steps = (list) => h("ul", { class: "small" }, (list || []).map((s) => h("li", null, s)));
const icon = (id) => id ? species(id).icon : "🌾";
const recordLink = (x) => x.subject_type === "stock" ? "#/stock" : x.subject_id ? `#/${x.subject_type === "location" ? "place" : x.subject_type}/${x.subject_id}` : "#/dashboard";
const reminderLink = (r) => ["order_due", "dues"].includes(r.kind) ? "#/orders" : r.kind === "shop" ? "#/shop?tab=orders&order=" + (r.subject_id || "") : r.kind === "weather" ? "#/animal-weather" : recordLink(r);
const insights = (list) => h("div", { class: "list" }, list.map((i) => h("div", { class: "item" }, h("span", { class: "ico" }, i.icon), h("div", { class: "main-text" }, h("div", { class: "title" }, i.title), i.detail ? h("div", { class: "meta wrap" }, i.detail) : null))));
const cardHead = (x, more) => h("div", { class: "row" }, h("span", { style: { fontSize: "1.8rem" } }, icon(x.species_id)), h("div", { style: { flex: 1, minWidth: 0 } }, h("h3", { style: { margin: 0 } }, h("a", { href: recordLink(x) }, x.label)), more || null));
async function send(btn, fn, done) { await busy(btn, async () => { try { await fn(); toast(done); rerender(); } catch (ex) { toast(ex.message, "bad"); } }); }
const act = (text, fn, done, kind = "") => { const b = h("button", { class: "btn small " + kind }, text); b.onclick = () => send(b, fn, done); return b; };

const only = (list) => { const sp = query().get("species"); return sp ? list.filter((x) => x.species_id === sp) : list; };
const forKind = () => { const sp = query().get("species"); return sp ? ` · ${species(sp).name}` : ""; };
const spans = (path, on) => h("nav", { class: "tabs list-tabs", "aria-label": "How far back" }, [[30, "30 days"], [90, "90 days"], [365, "1 year"]].map(([n, name]) => {
  const q = query(); q.set("days", n);
  return h("a", { class: n === on ? "on" : "", "aria-current": n === on ? "true" : null, href: `#/${path}?${q}` }, name);
}));

const SIGNAL = { eggs: "🥚 Eggs", milk: "🥛 Milk", feed: "🌾 Feed", weight: "⚖️ Weight" };

export async function warningsPage(el) {
  const d = await api.get(farmPath("/warnings"));
  const list = only(d.warnings || []), learning = (d.watched || []).filter((w) => w.days_needed > 0);
  el.append(head("🚨 Early warnings" + forKind(), "Eggs, milk, feed or weight below the usual, often before an animal looks sick"));
  el.append(list.length ? h("div", { class: "grid cols-2 loose" }, list.map((w) => h("div", { class: "card" }, cardHead(w),
    w.signals.map((g) => h("div", null, line(SIGNAL[g.what], `−${g.pct}%`, w.level === "alert" ? "bad-text" : "warn-text"), h("div", { class: "faint small" }, g.what === "weight" ? `Now ${fmt(g.recent)} kg, was ${fmt(g.usual)} kg` : `Now ${fmt(g.recent)} a day, usually ${fmt(g.usual)}`))),
    h("h4", null, "Check now"), steps(w.checks))))
    : h("div", { class: "card" }, empty(d.watched?.length ? "✅" : "🚨", d.watched?.length ? "Nothing has dropped. Everything is close to its usual amount." : "Log eggs, milk or feed each day. After about two weeks the app knows what is normal and warns you when something drops.")));
  if (learning.length) el.append(h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, "Still learning what is normal"), learning.map((w) => line(`${w.label} · ${(SIGNAL[w.what] || "").slice(3)}`, `${w.days_needed} more days`))));
}

const VERDICT = { breed: ["⭐ Breed from", "ok-text"], keep: ["✅ Keep", "ok-text"], watch: ["👀 Watch", "warn-text"], sell: ["🔻 Think of selling", "bad-text"], early: ["⏳ Too early to say", "muted"] };

export async function earnersPage(el) {
  const days = Number(query().get("days")) || 90, d = await api.get(farmPath("/earners?days=" + days)), c = d.currency, list = only(d.items || []);
  el.append(head("🏆 What earns most" + forKind(), "Which to keep, breed from or sell"), spans("earners", days));
  if (d.loose_income) el.append(h("p", { class: "muted small" }, `${money(d.loose_income, c)} of milk and egg money isn't counted for any animal, because no eggs or milk were logged.`));
  el.append(list.length ? h("div", { class: "grid cols-2 loose" }, list.map((e) => h("div", { class: "card" }, cardHead(e, h("b", { class: VERDICT[e.verdict][1] }, VERDICT[e.verdict][0])),
    line(e.net < 0 ? "Loss" : "Profit", money(e.net, c), e.net < 0 ? "bad-text" : "ok-text"), line("Brought in", money(e.income, c)), line("Costs", money(e.costs, c)),
    e.head > 1 ? line("For each animal, a month", money(e.net_head_month, c)) : null,
    e.cost_per_unit ? line({ egg: "Cost of one egg", litre: "Cost of a litre" }[e.unit] || "Cost of a kg", money(e.cost_per_unit, c)) : null,
    h("p", { class: "muted small" }, e.why)))) : h("div", { class: "card" }, empty("🏆", "Add your animals, then log eggs, milk, sales and costs. The best earners show here.")));
}

const SELL = { sell: ["🔻 Sell now", "bad-text"], soon: ["🗓️ Sell soon", "warn-text"], keep: ["✅ Keep feeding", "ok-text"], need: ["✏️ Something is missing", "muted"] };
const NEED = { price: "Say what you get for it", feed_price: "Log what the feed cost when you buy it", weight: "Weigh them twice, a week or more apart", feed: "Log the feed they eat" };

export async function sellTimePage(el) {
  const d = await api.get(farmPath("/sell-time")), c = d.currency, list = only(d.items || []);
  el.append(head("⚖️ Best time to sell" + forKind(), "When more feed costs more than it adds"));
  el.append(list.length ? h("div", { class: "grid cols-2 loose" }, list.map((x) => h("div", { class: "card" }, cardHead(x, h("b", { class: SELL[x.verdict][1] }, SELL[x.verdict][0])),
    x.detail ? h("p", null, x.detail) : null, x.sell_by ? line("Best sold by", day(x.sell_by)) : null, x.worth ? line("Worth now", money(x.worth, c)) : null,
    x.day_value || x.day_cost ? [line("A day adds", money(x.day_value || 0, c)), line("A day's feed costs", money(x.day_cost || 0, c))] : null,
    x.needs?.length ? [h("h4", null, "To work it out"), steps(x.needs.map((n) => NEED[n]))] : null,
    x.needs?.includes("price") ? h("button", { class: "btn small", onclick: () => priceModal(x.item, x.label, x.unit) }, "🏷️ Set the price") : null)))
    : h("div", { class: "card" }, empty("⚖️", "Animals kept for meat, eggs or milk show here, with the day their feed starts to cost more than it brings.")));
}

// bars: one colour, with each name and number written out.
function bars(list, name = (x) => x.name) {
  const top = Math.max(1, ...list.map((x) => x.count));
  return h("div", null, list.map((x) => h("div", { class: "named-bar", title: `${name(x)}: ${x.count}` }, line(name(x), fmt(x.count)), h("div", { class: "hbar-track" }, h("span", { style: { width: `${(x.count / top) * 100}%` } })))));
}

export async function deathsPage(el) {
  const days = Number(query().get("days")) || 90, d = await api.get(farmPath(`/deaths?days=${days}&species=${query().get("species") || ""}`));
  el.append(head("🕊️ Deaths" + forKind(), "What they have in common, and what to do"), spans("deaths", days));
  const month = (x) => new Date(x.name + "-01T00:00:00").toLocaleDateString(undefined, { month: "short", year: "numeric" });
  el.append(h("div", { class: "grid cols-2 loose" },
    h("div", { class: "card" }, h("h2", null, "In numbers"), line("Died", fmt(d.total), d.total ? "bad-text" : "ok-text"), line("Kept in that time", fmt(d.kept)), line("Share that died", fmt(d.pct) + "%")),
    h("div", { class: "card" }, h("h2", null, "What the records show"), insights(d.patterns || [])),
    ...(d.total ? [["By age", d.ages], ["By cause", d.causes, (x) => x.name], ["By place", d.places], ["By month", (d.months || []).slice(-12), month]].filter((p) => p[1]?.length).map(([title, list, name]) => h("div", { class: "card" }, h("h2", null, title), bars(list, name))) : []),
    d.total && d.flocks?.length ? h("div", { class: "card" }, h("h2", null, "By flock or batch"), d.flocks.map((f) => line(h("a", { href: "#/batch/" + f.batch_id }, f.label), `${f.count} of ${f.of}`))) : null));
}

const SKY = { heat: "🥵", rain: "🌧️", cold: "🥶", wind: "💨" }, HEAT = { warm: "🌤️ Warm: keep water full", hot: "🥵 Hot for them", danger: "🔴 Dangerous heat" };

// weatherPlaceModal looks at the weather of another place. The farm's own place, which the watering and the alerts go by, is set in Farm setup.
function weatherPlaceModal(d) {
  const find = locationFields(() => state.farm.country, { latitude: d.latitude, longitude: d.longitude, look: (p) => {
    m.close();
    go("animal-weather?" + new URLSearchParams({ lat: p.latitude.toFixed(2), lon: p.longitude.toFixed(2), name: p.name }));
  } });
  const m = modal({ title: "Weather in another place", icon: "📍", body: h("div", { class: "form" }, find.el,
    h("p", { class: "hint" }, "This only shows the weather there. Your farm's place, its warnings and its watering stay the same."),
    isManager() ? h("a", { class: "btn wide", href: "#/farm/settings", onclick: () => m.close() }, d.farm_place ? "🏡 Change my farm's place" : "🏡 Set my farm's place") : null) });
  find.el.querySelector("input").focus();
}

export async function animalWeatherPage(el) {
  const q = query(), at = q.get("lat") ? "?" + new URLSearchParams({ lat: q.get("lat"), lon: q.get("lon"), name: q.get("name") || "" }) : "";
  const d = await api.get(farmPath("/animal-weather" + at)), days = d.days || [], warns = d.warnings || [];
  el.append(head("🌦️ Weather for animals", "Heat, rain and cold in the days ahead"));
  if (d.place) el.append(h("div", { class: "card weather-place" }, h("span", { class: "place-card-icon" }, "📍"),
    h("div", { class: "words" }, h("b", null, d.place_name), h("div", { class: "muted small" }, d.elsewhere ? "Another place you looked up" : "Where your farm is")),
    h("div", { class: "row" }, d.elsewhere && d.farm_place ? h("a", { class: "btn", href: "#/animal-weather" }, "🏡 Back to my farm") : null,
      h("button", { class: "btn", type: "button", onclick: () => weatherPlaceModal(d) }, "🔍 Change place"))));
  if (!d.place) return void el.append(h("div", { class: "card" }, empty("📍", "Set where your farm is, and the app warns you before heat, heavy rain or cold.", h("div", { class: "row", style: { justifyContent: "center" } }, isManager() ? h("a", { class: "btn primary", href: "#/farm/settings" }, "Set the place") : null, h("button", { class: "btn", type: "button", onclick: () => weatherPlaceModal(d) }, "🔍 See another place")))));
  if (!days.length) return void el.append(h("div", { class: "card" }, empty("🌦️", "No forecast right now. Try again when the laptop is online.")));
  el.append(h("div", { class: "grid cols-2 loose" },
    h("div", { class: "stack" }, warns.length ? warns.map((w) => h("div", { class: "card" }, h("h2", null, `${SKY[w.kind]} ${w.title}`), h("p", { class: "muted" }, w.detail), h("h4", null, "Get ready"), steps(w.steps)))
      : h("div", { class: "card" }, empty("✅", "Nothing in the forecast to worry about for your animals."))),
    h("div", { class: "card" }, h("h2", null, "The days ahead"), days.map((x) => h("div", null, line(day(x.date), `${Math.round(x.tmax_c)}° / ${Math.round(x.tmin_c)}°`),
      h("div", { class: "faint small" }, [HEAT[x.heat], x.rain_mm >= 1 && `🌧️ ${fmt(x.rain_mm)} mm`].filter(Boolean).join(" · ") || "Comfortable"))), d.source ? h("p", { class: "faint small" }, "Forecast: " + d.source) : null)));
}

const WEEK = { eggs: "Eggs", milk: "Milk", feed: "Feed used", harvest: "Harvest", born: "Born or hatched", died: "Died or culled", sold: "Sold", income: "Income", spent: "Spent" };
const shift = (iso, n) => { const d = new Date(iso + "T00:00:00Z"); d.setUTCDate(d.getUTCDate() + n); return d.toISOString().slice(0, 10); };

export async function weeklyPage(el) {
  const d = await api.get(farmPath("/weekly?week=" + (query().get("week") || ""))), after = shift(d.from, 7);
  const value = (x) => x.money ? money(x.value, cur()) : fmt(x.value) + (["kg", "litres"].includes(x.unit) ? " " + x.unit : "");
  const move = (x) => {
    const by = Math.round(Math.abs(x.value / x.before - 1) * 100);
    if (!(x.before > 0) || !x.value || !by) return null;
    const up = x.value > x.before, good = x.better && (x.better === "up") === up;
    return h("div", { class: "small " + (x.better && by >= 5 ? good ? "ok-text" : "warn-text" : "muted") }, `${up ? "▲" : "▼"} ${by}% against the week before`);
  };
  el.append(head("📊 Weekly report", `${day(d.from)} – ${day(d.to)}${d.running ? " · this week so far" : ""}`,
    h("a", { class: "btn", href: `#/weekly?week=${shift(d.from, -7)}` }, "← Week before"), after <= today() ? h("a", { class: "btn", href: `#/weekly?week=${after}` }, "Week after →") : null));
  el.append(h("div", { class: "grid cols-2 loose" },
    h("div", { class: "card" }, h("h2", null, "In numbers"), d.empty ? empty("📊", "Nothing was logged that week. Log eggs, milk, feed, sales or costs, and the report fills itself.") : d.numbers.map((x) => h("div", null, line(`${x.icon} ${WEEK[x.key] || label(x.key)}`, value(x)), move(x)))),
    h("div", { class: "stack" },
      d.good?.length ? h("div", { class: "card" }, h("h2", null, "👍 Went well"), insights(d.good)) : null,
      d.bad?.length ? h("div", { class: "card" }, h("h2", null, "👀 Needs a look"), insights(d.bad)) : null,
      d.next?.length ? h("div", { class: "card" }, h("h2", null, "➡️ Do next"), h("div", { class: "list" }, d.next.map((r, i) => h("a", { class: "item", href: reminderLink(r) }, h("span", { class: "ico" }, String(i + 1)),
        h("div", { class: "main-text" }, h("div", { class: "title" }, r.title), r.detail ? h("div", { class: "meta wrap" }, r.detail) : null))))) : null)));
}

const cropLine = (c) => h("div", { class: "item" }, h("span", { class: "ico" }, c.icon || "🌱"), h("div", { class: "main-text" }, h("div", { class: "title" }, c.name + (c.days ? ` · ${nDays(c.days)}` : "")), h("div", { class: "meta wrap" }, (c.reasons || []).join(". "))));

// nextCropCard is one plot's advice; the plot's own page shows all of it.
export function nextCropCard(p, full = false) {
  const remove = async (c) => { if (await confirmBox(`Remove ${c.name} from the plot's past?`, "The advice changes with it.", "Remove")) try { await api.del(farmPath("/past-crops/" + c.id)); rerender(); } catch (ex) { toast(ex.message, "bad"); } };
  return h("div", { class: "card" }, h("h2", null, "🔄 ", full ? "What to plant next" : h("a", { href: "#/plot/" + p.plot_id }, callName({ name: p.name, code: p.code }))),
    h("p", { class: "muted small" }, p.growing ? `Growing now: ${p.growing}.` : "Nothing is growing here now.", p.free_on ? ` Free from about ${day(p.free_on)}.` : ""),
    p.good?.length ? [h("h4", null, p.trees ? "Good between the rows" : "Good to plant next"), h("div", { class: "list" }, p.good.slice(0, full ? 99 : 3).map(cropLine))] : null,
    p.avoid?.length ? [h("h4", null, "⚠️ Better not now"), full ? h("div", { class: "list" }, p.avoid.map(cropLine)) : h("p", null, p.avoid.map((c) => c.name).join(", "))] : null,
    h("p", { class: "muted small" }, "💡 " + p.tip),
    p.past?.length ? [h("h4", null, "What grew here"), p.past.map((c) => line(`${c.icon || "🌱"} ${c.name}`, h("span", null, c.ended_on ? day(c.ended_on) : "Growing", c.id && isManager() ? h("button", { class: "btn ghost small", "aria-label": `Remove ${c.name}`, onclick: () => remove(c) }, "✕") : null)))] : null,
    isManager() ? h("button", { class: "btn small", onclick: () => pastCropModal(p.plot_id) }, "＋ What grew before") : null);
}

export async function rotationsPage(el) {
  const list = await api.get(farmPath("/rotations"));
  el.append(head("🔄 What to plant next", "Crops that follow well on each plot, and those to leave out"), list.length ? h("div", { class: "grid cols-2 loose" }, list.map((p) => nextCropCard(p)))
    : h("div", { class: "card" }, empty("🔄", "Add a crop plot first. Then the app can say what to plant after it.", h("a", { class: "btn primary", href: "#/crops" }, "Go to crops"))));
}
export const plotRotation = async (id) => { const [p] = await api.get(farmPath("/rotations?plot=" + id)); return p ? nextCropCard(p, true) : null; };

// formModal: one form, one button. [read] turns the fields into the body to send, or says what is wrong.
function formModal(title, ico, fields, text, save, done, after) {
  const err = h("p", { class: "error-text" }), btn = h("button", { class: "btn primary" }, text);
  const form = h("form", { class: "form", onsubmit: (e) => { e.preventDefault(); err.textContent = ""; busy(btn, async () => { try { await save(formData(form)); m.close(); toast(done); after ? after() : rerender(); } catch (ex) { err.textContent = ex.message; } }); } }, fields, err, h("div", { class: "modal-foot" }, btn));
  const m = modal({ title, icon: ico, body: form });
  return form;
}
const amount = (text, needed = true) => { const v = String(text || "").trim() ? toMinor(text, cur()) : 0; if (v == null || Number.isNaN(v) || v < 0 || (needed && !v)) throw new Error("Enter an amount of money."); return v; };
const number = (text) => { const v = Number(String(text || "0").replace(",", ".")); if (!(v >= 0)) throw new Error("Enter a number."); return v; };

function pastCropModal(plot) {
  const options = h("datalist", { id: "past-crops" });
  let found = [], timer;
  const form = formModal("What grew before", "🔄", [field("name", "Crop", { required: true, list: "past-crops", placeholder: "Type its name" }), options, h("div", { class: "two" }, field("from", "Planted on, if you know", { type: "date" }), field("to", "Harvested on", { type: "date", required: true }))], "Save",
    (f) => { const c = found.find((x) => x.name.toLowerCase() === f.name.trim().toLowerCase()); return api.post(farmPath(`/plots/${plot}/past-crops`), { crop_id: c?.id || "custom", name: f.name.trim(), planted_on: f.from || "", ended_on: f.to }); }, "🔄 Saved");
  form.elements.name.setAttribute("list", "past-crops");
  form.elements.name.addEventListener("input", (e) => { clearTimeout(timer); timer = setTimeout(async () => { found = (await api.get(farmPath("/crops/find?q=" + encodeURIComponent(e.target.value))).catch(() => ({}))).crops || []; clear(options).append(...found.slice(0, 8).map((c) => h("option", { value: c.name }))); }, 300); });
}

const PER = { egg: "for one egg", litre: "for a litre", kg: "for a kg" };
export function priceModal(item, name, unit) {
  formModal(name, "🏷️", [field("price", `What you get ${PER[unit] || "for a kg"} (${cur()})`, { picks: "price_kg", required: true, inputmode: "decimal" }), field("buyer", "From whom (optional)", { picks: "buyer" })], "Save",
    (f) => api.post(farmPath("/market/prices"), { item, price_minor: amount(f.price), market: f.buyer || "" }), "🏷️ Price saved");
}

export async function marketPage(el) {
  const d = await api.get(farmPath("/market")), c = d.currency, last = d.last_check, looking = last?.status === "running", items = d.items || [];
  const look = act("🔎 Look now", () => api.post(farmPath("/market/check"), {}), "Looking for prices. This can take up to half an hour.", "primary");
  el.append(head("🏷️ Selling prices", "What you get, and prices found near you", d.can_check && items.length ? looking ? h("button", { class: "btn", onclick: rerender }, "Refresh") : look : null));
  el.append(h("p", { class: "muted" }, looking ? "🔎 Looking for prices now. This can take up to half an hour." : !last ? "Not looked for yet." : last.status === "failed" ? "⚠️ The last look didn't work. " + (last.error || "") : `Looked on ${day(last.started_at)}${last.found ? "" : ": no recent price found for what you sell"}.`,
    d.scheduled ? " This laptop looks once a week." : "", " Every price shows its market, date and page."));
  if (!items.length) el.append(h("div", { class: "card" }, empty("🏷️", "Add your animals or crops, and what you can sell shows here.")));
  const groups = [["animals", "Animals"], ["crops", "Crops"]].map(([g, n]) => [g, n, items.filter((x) => x.group === g)]).filter((p) => p[2].length);
  const cards = (list) => h("div", { class: "grid cols-3" }, list.map((x) => h("div", { class: "card" },
      h("div", { class: "row" }, h("span", { style: { fontSize: "1.8rem" } }, x.icon), h("div", null, h("h3", { style: { margin: 0 } }, x.name), h("div", { class: "faint small" }, PER[x.unit]))),
      x.own ? [line("You get", money(x.own.price_minor, c)), h("div", { class: "faint small" }, [x.own.market, day(x.own.price_on)].filter(Boolean).join(" · "))] : null,
      x.sale ? [line("Your last sale", money(x.sale.price_minor, c)), h("div", { class: "faint small" }, day(x.sale.price_on))] : null,
      (x.web || []).map((w) => h("div", null, line(/^https?:/.test(w.url) ? h("a", { href: w.url, target: "_blank", rel: "noopener noreferrer" }, w.market) : w.market, money(w.price_minor, c) + (w.before_minor && w.before_minor !== w.price_minor ? w.price_minor > w.before_minor ? " ▲" : " ▼" : "")),
        h("div", { class: "faint small" }, day(w.price_on), w.high_minor > w.low_minor ? ` · ${money(w.low_minor, c)} – ${money(w.high_minor, c)}` : ""))),
      x.advice ? h("p", { class: "small" }, "💡 " + x.advice) : null,
      h("button", { class: "btn small", onclick: () => priceModal(x.item, x.name, x.unit) }, x.own ? "✏️ Change my price" : "✏️ Set my price"))));
  if (groups.length) el.append(groups.length > 1 ? listTabs("prices", groups, cards) : cards(items));
}

function payModal(title, owed, path, note) {
  const id = newId();
  formModal(title, "💵", [field("amount", `Amount (${cur()})`, { picks: "money", required: true, value: plain(Math.max(0, owed)), inputmode: "decimal" }), field("date", "Day", { type: "date", value: today(), max: today() }), h("p", { class: "faint small" }, note)], "Save",
    (f) => api.post(farmPath(path), { id, amount_minor: amount(f.amount), date: f.date }), "💵 Payment saved");
}
const payments = (list, path, c, name = "Paid") => (list || []).map((p) => line(`${name} ${name === "Paid" ? "" : "· "}${day(p.date)}`, h("span", null, money(p.amount_minor, c), h("button", { class: "btn ghost small", "aria-label": "Remove this payment", onclick: async () => {
  if (await confirmBox("Remove this payment?", "Its money entry goes too.", "Remove")) try { await api.del(farmPath(`/${path}/${p.id}`)); rerender(); } catch (ex) { toast(ex.message, "bad"); }
} }, "✕"))));

const ORDER_KIND = [["eggs", "Eggs"], ["milk", "Milk"], ["bird_sale", "Birds"], ["animal_sale", "Animals"], ["meat_sale", "Meat"], ["fish_sale", "Fish"], ["crop_sale", "Crops"], ["honey", "Honey"], ["manure", "Manure"], ["plant_sale", "Plants"], ["other", "Other"]];

async function orderModal(o = null) {
  const { fromStock, stockOptions } = await import("./money.js");
  const stock = await api.get(farmPath("/stock-left" + (o ? "?except=" + o.id : ""))).catch(() => []);
  const from = h("div");
  const drawFrom = (cat, value = "") => clear(from).append(...(fromStock(cat) ? [field("stock_key", "Taken from your stock when delivered", { options: stockOptions(stock, cat), value })] : []));
  drawFrom(o?.category || "eggs", o?.stock_key || "");
  setTimeout(() => document.querySelector('.modal [name="category"]')?.addEventListener("change", (e) => drawFrom(e.target.value)), 0);
  formModal(o ? "Change the order" : "New order", "📦", [
    h("div", { class: "two" }, field("customer", "Customer", { picks: "buyer", required: true, value: o?.customer || "" }), field("phone", "Phone (optional)", { type: "tel", value: o?.phone || "" })),
    h("div", { class: "two" }, field("category", "What kind", { value: o?.category || "eggs", options: ORDER_KIND }), field("item", "What they ordered", { picks: "order_item", required: true, value: o?.item || "" })),
    h("div", { class: "two" }, field("qty", "How much", { picks: "kg_day", value: o?.qty || "", inputmode: "decimal" }), field("unit", "Unit", { picks: "unit", value: o?.unit || "", placeholder: "kg, litres, trays" })),
    from,
    h("div", { class: "two" }, field("amount", `Price of the order (${cur()})`, { picks: "money", value: plain(o?.amount_minor), inputmode: "decimal" }), field("due", "Wanted on", { type: "date", required: true, value: o?.due_on || today() })),
    field("notes", "Notes", { value: o?.notes || "" })], "Save", (f) => {
    const b = { customer: f.customer, phone: f.phone || "", item: f.item, category: f.category, qty: number(f.qty), unit: f.unit || "", amount_minor: amount(f.amount, false), due_on: f.due, notes: f.notes || "", stock_key: f.stock_key || "" };
    return o ? api.put(farmPath("/orders/" + o.id), b) : api.post(farmPath("/orders"), b);
  }, "📦 Order saved");
}

// "60 eggs", not "60 eggs Eggs".
const orderText = (o) => !o.qty ? o.item : fromWebsite(o) && o.unit ? `${fmt(o.qty)} × ${o.unit} ${o.item}` : o.unit.toLowerCase() === o.item.toLowerCase() ? `${fmt(o.qty)} ${o.unit}` : `${fmt(o.qty)} ${o.unit} ${o.item}`.replace("  ", " ");

// A website order is also in this list. It is opened and delivered here as well, by the shop's own pop-ups.
const fromWebsite = (o) => o.id.startsWith("web-");
const website = (o, deliver) => async () => (await import("./shop.js")).orderModal(o.id, deliver);

export async function ordersPage(el) {
  const d = await api.get(farmPath("/orders")), c = d.currency, all = d.orders || [];
  const status = (o, s, done) => () => api.post(farmPath(`/orders/${o.id}/status`), { status: s });
  const open = all.filter((o) => o.status === "open"), owing = all.filter((o) => o.status === "delivered" && o.owed > 0);
  el.append(head("📦 Orders and dues", "Who ordered what, and who owes you", h("button", { class: "btn primary", onclick: () => orderModal() }, "＋ New order")));
  if (!all.length) return void el.append(h("div", { class: "card" }, empty("📦", "Write down who wants what and by when. The app reminds you, and keeps count of who still owes you.")));
  const dues = d.dues?.length ? h("div", { class: "card", style: { marginBottom: "14px" } }, h("h2", null, "Still to be paid"), line("In all", money(d.total_owed, c), "warn-text"), d.dues.map((x) => h("div", null, line(x.customer, money(x.owed, c)), h("div", { class: "faint small" }, `Since ${day(x.since)}`, x.phone ? [" · ", h("a", { href: "tel:" + x.phone.replace(/[^\d+]/g, "") }, x.phone)] : null)))) : null;
  const parts = [["deliver", "To deliver", open], ["due", "To be paid", owing], ["done", "Finished", all.filter((o) => o.status === "delivered" && !owing.includes(o))], ["off", "Cancelled", all.filter((o) => o.status === "cancelled")]];
  el.append(listTabs("orders", parts, (list, id) => [id === "due" ? dues : null, !list.length ? h("div", { class: "card" }, empty("📦", "No orders here now.")) : h("div", { class: "grid cols-3" }, list.map((o) => h("div", { class: "card" },
    line(o.customer, o.amount_minor ? money(o.amount_minor, c) : ""), h("div", null, orderText(o)),
    h("div", { class: "small " + (o.status === "open" && o.due_on < today() ? "bad-text" : "faint") }, o.status === "open" ? `Due ${day(o.due_on)}` : o.status === "delivered" ? `✅ Delivered ${day(o.delivered_on)}` : "Cancelled"),
    o.notes ? h("div", { class: fromWebsite(o) ? "small" : "faint small", style: { overflowWrap: "anywhere" } }, o.notes) : null, fromWebsite(o) ? o.payments?.map((p) => line(`Paid ${day(p.date)}`, money(p.amount_minor, c))) : payments(o.payments, "order-payments", c), o.paid && o.owed > 0 ? line("Still to pay", money(o.owed, c), "warn-text") : null,
    fromWebsite(o) ? h("div", { class: "row", style: { marginTop: "10px", flexWrap: "wrap" } }, o.status === "open" && o.qty ? h("button", { class: "btn small primary", onclick: website(o, true) }, "🚚 Mark as delivered") : null, h("button", { class: "btn small", onclick: website(o) }, "📦 Open the order"))
    : h("div", { class: "row", style: { marginTop: "10px", flexWrap: "wrap" } },
      o.status === "open" ? act("🚚 Delivered", status(o, "delivered"), "🚚 Marked delivered", "primary") : null,
      o.status !== "cancelled" && o.owed > 0 ? h("button", { class: "btn small", onclick: () => payModal(`Paid by ${o.customer}`, o.owed, `/orders/${o.id}/payments`, "Saved as income too.") }, "💵 Paid") : null,
      h("button", { class: "btn small", onclick: () => orderModal(o) }, "✏️ Edit"),
      o.status === "open" && !o.paid ? act("Cancel the order", status(o, "cancelled"), "Order cancelled") : null,
      o.status !== "open" ? act("Open again", status(o, "open"), "Open again") : null))))]));
}

function workerModal(w = null) {
  formModal(w ? "Change the worker" : "Add a worker", "👷", [
    h("div", { class: "two" }, field("name", "Name", { required: true, value: w?.name || "" }), field("phone", "Phone (optional)", { type: "tel", value: w?.phone || "" })),
    h("div", { class: "two" }, field("pay", "Paid by", { value: w?.pay || "day", options: [["day", "The day"], ["month", "The month"]] }), field("rate", `Pay for a day or month (${cur()})`, { picks: "wage", required: true, value: plain(w?.rate_minor), inputmode: "decimal" })),
    h("div", { class: "two" }, field("from", "Started on", { type: "date", required: true, value: w?.started_on || today() }), w ? field("left", "Left on, if they left", { type: "date", value: w.left_on || "" }) : null)], "Save", (f) => {
    const b = { name: f.name, phone: f.phone || "", pay: f.pay, rate_minor: amount(f.rate), started_on: f.from, left_on: f.left || "", notes: w?.notes || "" };
    return w ? api.put(farmPath("/workers/" + w.id), b) : api.post(farmPath("/workers"), b);
  }, "👷 Worker saved");
}

function dayModal(workers) {
  const rows = h("div");
  const mark = (w, date) => w.days?.find((x) => x.date === date);
  const here = (date) => workers.filter((w) => w.started_on <= date && (!w.left_on || w.left_on >= date));
  const draw = (date) => clear(rows).append(...(here(date).length ? here(date).map((w) => field("w_" + w.id, w.name, { value: String(mark(w, date)?.part ?? 1), options: [["1", "Full day"], ["0.5", "Half day"], ["0", "Absent"]] })) : [h("p", { class: "muted" }, "Nobody was working for you on that day.")]));
  const form = formModal("Who worked", "✅", [field("date", "Day", { type: "date", required: true, value: today(), max: today() }), rows], "Save",
    (f) => api.post(farmPath("/work-days"), { days: here(f.date).map((w) => ({ worker_id: w.id, date: f.date, part: Number(form.elements["w_" + w.id].value), extra_minor: mark(w, f.date)?.extra_minor || 0, note: mark(w, f.date)?.note || "" })) }), "✅ Day saved");
  form.elements.date.addEventListener("change", (e) => draw(e.target.value)); draw(today());
}

export async function workersPage(el) {
  const now = today().slice(0, 7), at = (m) => api.get(farmPath("/workers?month=" + m)), marked = (x) => (x.workers || []).some((w) => w.month_days || w.days?.length || w.payments?.length);
  let month = query().get("month") || now, d = await at(month);
  if (!query().get("month") && !marked(d)) { // early in a month nothing is marked yet: show the last one that was
    const last = shift(now + "-01", -1).slice(0, 7), was = await at(last);
    if (marked(was)) [month, d] = [last, was];
  }
  const c = d.currency, list = d.workers || [];
  const next = shift(month + "-28", 7).slice(0, 7), before = shift(month + "-01", -1).slice(0, 7);
  el.append(head("👷 Workers and wages", new Date(month + "-01T00:00:00").toLocaleDateString(undefined, { month: "long", year: "numeric" }),
    list.length ? h("button", { class: "btn primary", onclick: () => dayModal(list) }, "✅ Mark a day") : null, h("button", { class: "btn" + (list.length ? "" : " primary"), onclick: () => workerModal() }, "＋ Add a worker"),
    list.length ? h("a", { class: "btn", href: "#/workers?month=" + before }, "← Month before") : null, next <= today().slice(0, 7) ? h("a", { class: "btn", href: "#/workers?month=" + next }, "Month after →") : null));
  if (!list.length) return void el.append(h("div", { class: "card" }, empty("👷", "Add the people who work for you. Mark their days with one tap, and the app works out what you owe.")));
  const gone = list.filter((w) => w.left_on && w.left_on < today()), here = list.filter((w) => !gone.includes(w));
  const paid = list.flatMap((w) => (w.payments || []).map((p) => ({ ...p, name: w.name }))).sort((a, b) => b.date.localeCompare(a.date)), owed = list.reduce((n, w) => n + Math.max(0, w.owed), 0);
  const days = (w, part) => (w.days || []).filter((x) => x.part === part).length;
  const card = (w, wages) => h("div", { class: "card" }, h("h3", { style: { margin: 0 } }, "👷 " + w.name),
    h("div", { class: "faint small" }, `${money(w.rate_minor, c)} ${w.pay === "month" ? "a month" : "a day"}`, w.phone ? [" · ", h("a", { href: "tel:" + w.phone.replace(/[^\d+]/g, "") }, w.phone)] : null, w.left_on ? ` · left ${day(w.left_on)}` : ""),
    line("Days worked", fmt(w.month_days)), !wages && days(w, 0.5) ? line("Half days", String(days(w, 0.5))) : null, !wages && days(w, 0) ? line("Absent", String(days(w, 0))) : null, line("Earned", money(w.month_earned, c)),
    wages ? [line("Paid", money(w.month_paid, c)), line(w.owed < 0 ? "Paid ahead, in all" : "You owe, in all", money(Math.abs(w.owed), c), w.owed > 0 ? "warn-text" : "ok-text")] : null,
    h("div", { class: "row", style: { marginTop: "10px" } }, wages ? h("button", { class: "btn small primary", onclick: () => payModal(`Pay ${w.name}`, w.owed, `/workers/${w.id}/payments`, "Saved as a labour cost too.") }, "💵 Pay") : null, h("button", { class: "btn small", onclick: () => workerModal(w) }, "✏️ Edit")));
  const cards = (l, wages) => h("div", { class: "grid cols-3" }, l.map((w) => card(w, wages)));
  el.append(listTabs("workers", [["days", "Days worked", here], ["wages", "Wages", list.filter((w) => here.includes(w) || w.owed)], ["paid", "Payments", paid], ...(gone.length ? [["left", "Left work", gone]] : [])], (rows, id) =>
    id === "paid" ? h("div", { class: "card" }, rows.length ? [line("In all", money(rows.reduce((n, p) => n + p.amount_minor, 0), c)), rows.map((p) => payments([p], "worker-payments", c, p.name))] : empty("💵", "No payments in this month."))
      : id === "wages" ? [owed ? h("div", { class: "card", style: { marginBottom: "14px" } }, line("You owe, in all", money(owed, c), "warn-text")) : null, cards(rows, true)] : cards(rows, id === "left")));
}

// ---- say what you did

const SAY = [
  ["Animals", [["feed", "🌾 Feed used"], ["eggs", "🥚 Eggs"], ["milk", "🥛 Milk"], ["weight", "⚖️ Weight"], ["treatment", "💊 Medicine given"], ["vaccination", "💉 Vaccine given"], ["deworming", "🪱 Deworming"], ["sick", "🤒 Fell sick"], ["heat", "🌡️ In heat"], ["mating", "💞 Mating"], ["birth", "🍼 A birth"], ["hatch", "🐣 Chicks hatched"], ["death", "🕊️ A death"], ["sale", "🤝 Animals or young plants sold"]]],
  ["Crops and plants", [["harvest", "🧺 Harvest"], ["watering", "💧 Watering"], ["fertilizer", "🌱 Fertilizer"], ["spray", "🧴 Spraying"], ["weeding", "🌿 Weeding"], ["pruning", "✂️ Pruning"], ["ploughing", "🚜 Ploughing"], ["sowing", "🌰 Sowing or planting"], ["compost", "🟤 Compost taken out"], ["turning", "🔄 Compost turned"]]],
  ["Bees", [["honey", "🍯 Honey"], ["inspection", "🔍 Hive checked"]]],
  ["Money and the rest", [["feed_bought", "🛍️ Feed bought"], ["expense", "💸 An expense"], ["income", "💵 Money received"], ["credit", "🧾 Sold, to be paid later"], ["note", "📝 A note"], ["reminder", "🔔 A reminder"]]]];
const SAY_WHO = { batch: "Flocks and batches", animal: "Animals", plot: "Crops", hive: "Beehives", houseplant: "House plants", propagation: "Young plants", store: "Compost and fodder" };
const TONGUES = [["en-IN", "English"], ["ta-IN", "தமிழ்"], ["hi-IN", "हिन्दी"]];

// sayModal turns a spoken or typed sentence into an entry. Nothing is saved until it has been looked at.
export function sayModal() {
  const Speech = window.SpeechRecognition || window.webkitSpeechRecognition;
  let tongue = localStorage.getItem("fm-say") || "en-IN";
  const mic = h("button", { class: "btn", type: "button" }, "🎤 Speak"), langs = h("select", { "aria-label": "Language", onchange: (e) => { tongue = e.target.value; localStorage.setItem("fm-say", tongue); } }, TONGUES.map(([v, n]) => h("option", { value: v, selected: v === tongue }, n)));
  const form = formModal("Say what you did", "🎤", [field("text", "What happened", { required: true, placeholder: "The chickens ate 5 kg today" }), Speech ? h("div", { class: "row" }, langs, mic) : null,
    h("p", { class: "faint small" }, "In English, Tamil or Hindi. For example: “12 eggs yesterday”, “கோழி இன்று 5 கிலோ தீவனம் சாப்பிட்டது”, “दवा खरीदी 350 रुपये”. Harvests, medicines, watering, honey, sales and notes work too.")], "Next",
  async (f) => { draftsModal(await api.post(farmPath("/say"), { text: f.text })); }, "Check it, then save", () => {});
  // Browsers stop at a pause, so listening starts again and the words are joined, until the button is pressed or ten seconds pass
  // without a new word. Closing the form ends it too.
  const QUIET = 10, hint = h("p", { class: "faint small", role: "status" }), box = form.elements.text;
  mic.closest(".row")?.after(hint);
  let ear = null, before = "", last = 0, done = false, timer = 0;
  const stop = () => { clearInterval(timer); const e = ear; ear = null; if (e) { e.onend = e.onresult = e.onerror = null; e.abort(); } mic.textContent = "🎤 Speak"; mic.classList.remove("primary"); hint.textContent = ""; };
  const send = () => { stop(); if (box.value.trim()) form.requestSubmit(); else toast("Nothing was heard. Check the microphone, or type it.", "warn"); };
  const finish = () => { if (done || !ear) return; done = true; ear.stop(); setTimeout(() => { if (done && ear) send(); }, 2500); };
  const listen = () => {
    ear = new Speech(); ear.lang = tongue; ear.continuous = true; ear.interimResults = true;
    ear.onresult = (e) => { const all = [before, ...[...e.results].map((r) => r[0].transcript.trim())].filter(Boolean).join(" "); if (all !== box.value) { box.value = all; last = Date.now(); } };
    ear.onerror = (e) => { if (e.error === "no-speech" || e.error === "aborted" || done) return; stop(); toast(e.error === "network" ? "Speaking needs the internet, and it could not be reached. Try again, or type it." : e.error === "not-allowed" || e.error === "service-not-allowed" ? "The microphone is not allowed. Allow it for this page in the browser." : "Couldn't hear that. Try again, or type it.", "warn"); };
    ear.onend = () => { if (done) return send(); before = box.value.trim(); setTimeout(() => { if (ear && !done) listen(); }, 100); };
    ear.start();
  };
  mic.onclick = () => {
    if (ear) return finish();
    before = ""; box.value = ""; done = false; last = Date.now(); mic.textContent = "✓ I have finished"; mic.classList.add("primary");
    timer = setInterval(() => {
      if (!form.isConnected) return stop();
      const left = Math.ceil(QUIET - (Date.now() - last) / 1000);
      hint.textContent = left > 5 ? "👂 Listening. Take your time, pauses are fine. Press the button when you have finished." : `Nothing more heard. It finishes by itself in ${Math.max(0, left)} seconds.`;
      if (left <= 0) finish();
    }, 300);
    listen();
  };
}

// sayDraft opens the entry for a sentence that came from elsewhere, such as the AI's conversation.
export async function sayDraft(text) { draftsModal(await api.post(farmPath("/say"), { text })); }

// groupedSelect is a drop-down with headings: groups are [heading, [[value, words]…]].
const groupedSelect = (name, value, groups) => h("select", { name }, groups.filter(([, l]) => l.length).map(([g, l]) => {
  const list = l.map(([v, w]) => h("option", { value: v, selected: v === value }, w));
  return g ? h("optgroup", { label: g }, list) : list;
}));

// draftsModal shows each thing that was said, one after the other, and what could not be understood.
function draftsModal(d) {
  const all = [d, ...(d.more || [])];
  const next = (i) => { if (i < all.length) draftModal(all[i], all.length > 1 ? `${i + 1} of ${all.length}` : "", i === 0 ? d.left : "", () => next(i + 1)); };
  next(0);
}

async function draftModal(d, place = "", left = "", then = () => {}) {
  const o = await api.get(farmPath("/say/options"));
  const rules = Object.fromEntries(o.kinds.map((k) => [k.kind, k]));
  const key = (s) => [s.type, s.id, s.crop_id || ""].join("|");
  const guessed = new Set((d.subjects || []).map(key));
  const box = h("div", { class: "form" });
  const kept = { kind: d.kind || "note", who: d.subject_id ? key({ type: d.subject_type, id: d.subject_id, crop_id: d.crop_id }) : "", item: d.item_id || o.items[0]?.id || "", bag: d.unit === "bag" ? "bag" : "kg", qty: d.qty || "", product: d.product || "",
    unit: d.kind === "harvest" ? d.unit || "" : "", one_kg: "", amount: plain(d.amount_minor), category: d.category || "other", title: d.title || (!d.kind || d.kind === "note" || d.kind === "reminder" ? d.text : ""), date: d.date || today() };
  let now = {}; // what the form asks for the chosen kind
  const draw = () => {
    const k = kept.kind, rule = rules[k] || {}, fits = o.subjects.filter((s) => s.kinds.includes(k));
    if (!fits.some((s) => key(s) === kept.who)) kept.who = rule.who && fits.length === 1 ? key(fits[0]) : "";
    const subject = fits.find((s) => key(s) === kept.who);
    const one = subject?.type === "animal" && (k === "death" || k === "sale"); // it is that animal
    const counted = rule.qty && !one && !(k === "watering" && subject && subject.type !== "plot") && !(["fertilizer", "spray"].includes(k) && subject?.type === "houseplant");
    const cash = rule.money && (rule.money === "need" || isManager());
    // A harvest is counted the way its crop is; the unit said is kept even when the crop isn't usually counted in it.
    const units = [...(subject?.units || [])];
    if (k === "harvest" && d.kind === "harvest" && d.unit && !units.some((u) => u.label === d.unit)) units.push({ label: d.unit, grams: d.unit_g || 0 });
    const inUnit = () => units.find((u) => u.label.toLowerCase() === kept.unit.trim().toLowerCase());
    if (!kept.unit && units.length) kept.unit = units[0].label;
    const unit = inUnit();
    if (k === "harvest" && unit) { if (now.unit !== unit.label || now.who !== kept.who) kept.one_kg = unit.grams ? String(unit.grams / 1000) : ""; kept.unit = unit.label; }
    now = { rule, one, counted, cash, harvest: k === "harvest", unit: unit?.label, who: kept.who, weight: unit?.weight ? unit.grams : 0 };
    const weighs = k === "harvest" && units.length ? field("one_kg", "About what one weighs (kg)", { value: kept.one_kg, inputmode: "decimal" }) : null;
    // A unit that is a weight itself needs no weight of one.
    now.fit = () => {
      const u = inUnit();
      if (u && u.label !== now.unit) { kept.one_kg = u.grams ? String(u.grams / 1000) : ""; if (weighs) weighs.querySelector("input").value = kept.one_kg; }
      Object.assign(now, { unit: u?.label, weight: u?.weight ? u.grams : 0 });
      if (weighs) weighs.style.display = u?.weight ? "none" : "";
    };
    now.fit();
    const subjects = Object.entries(SAY_WHO).map(([type, words]) => [words, fits.filter((s) => s.type === type).sort((a, b) => guessed.has(key(b)) - guessed.has(key(a))).map((s) => [key(s), (s.species ? icon(s.species) + " " : "") + s.name])]);
    const could = new Set(o.subjects.flatMap((s) => s.kinds));
    const kinds = SAY.map(([g, l]) => [g, l.filter(([v]) => v === d.kind || (!rules[v]?.who || could.has(v)) && (!["income", "credit"].includes(v) || isManager()))]);
    clear(box).append(...[h("label", null, "What it is", groupedSelect("kind", k, kinds)),
      k !== "feed_bought" && fits.length ? h("label", null, k === "feed" ? "Who ate it" : "Which one", groupedSelect("who", kept.who, [["", [["", rule.who ? "Choose" : k === "feed" ? "All of them" : "The farm"]]], ...subjects])) : null,
      rule.item ? h("div", { class: "two" }, field("item", "Feed", { value: kept.item, options: o.items.map((i) => [i.id, i.name]) }), field("bag", "Unit", { value: kept.bag, options: [["kg", "kg"], ["bag", "bags"]] })) : null,
      rule.product ? field("product", { vaccination: "Vaccine", treatment: "Medicine", deworming: "Medicine", credit: "What they took" }[k] || "What was used (optional)", { value: kept.product, required: rule.product === "need" }) : null,
      counted ? field("qty", { milk: "Litres", eggs: "Number of eggs", death: "How many", sale: "How many", sowing: "How many (optional)", credit: "How much (litres, eggs or kg)", harvest: "How many", birth: "How many", hatch: "How many", watering: "Litres (optional)", fertilizer: "Kg used (optional)", spray: "Kg used (optional)", honey: "How many kg", compost: "How many kg", weight: subject?.type === "batch" ? "Weight of one in kg" : "Weight in kg" }[k] || "How much",
        { picks: { milk: "litres", eggs: "eggs", death: "count", sale: "count", hatch: "count", birth: "young", weight: "kg_one", watering: "litres" }[k] || "kg_day", value: kept.qty, inputmode: "decimal", required: rule.qty === "need" }) : null,
      k === "harvest" && units.length ? field("unit", "Counted in", { value: kept.unit, list: units.map((u) => u.label), required: true }) : null,
      weighs,
      cash ? field("amount", rule.money === "need" ? `Amount (${cur()})` : `${k === "feed_bought" ? "Price paid" : "Sold for"} (${cur()}, optional)`, { picks: "money", value: kept.amount, inputmode: "decimal", required: rule.money === "need" }) : null,
      k === "reminder" ? field("title", "What to do", { picks: "title", value: kept.title, required: true }) : null,
      k === "credit" ? field("title", "Who took it", { picks: "customer", value: kept.title === d.text ? "" : kept.title, required: true }) : null,
      k === "note" ? field("title", "Note", { type: "textarea", value: kept.title }) : null,
      k !== "note" ? field("date", "Day", { type: "date", value: kept.date, max: k === "reminder" ? undefined : today(), required: true }) : null].filter(Boolean));
  };
  draw();
  box.addEventListener("input", (e) => { if (e.target.name in kept) kept[e.target.name] = e.target.value; if (e.target.name === "unit") now.fit(); });
  box.addEventListener("change", (e) => {
    if (!["kind", "who"].includes(e.target.name)) return;
    const name = e.target.name;
    kept[name] = e.target.value; draw();
    box.querySelector(`[name=${name}]`)?.focus();
  });
  formModal(place ? `Is this right? (${place})` : "Is this right?", "✅", [h("p", { class: "muted" }, `“${d.text}”`), left ? h("p", { class: "warn-text" }, `Not understood, so not included: “${left}”. Say that part again afterwards.`) : null, box], "Save", () => {
    const [type, id, crop] = kept.who.split("|"), k = kept.kind;
    if (now.rule.who && !id) throw new Error("Choose which one it was.");
    if (k === "note" && !kept.title.trim()) throw new Error("Write the note.");
    return api.post(farmPath("/say/save"), { ...d, kind: k, subject_type: type || "", subject_id: id || "", crop_id: crop || "", item_id: kept.item, product: now.rule.product ? kept.product.trim() : "", qty: now.one ? 1 : now.counted ? number(kept.qty) || 0 : 0,
      unit: now.harvest ? kept.unit.trim() : now.rule.item ? kept.bag : "kg", unit_g: now.harvest ? now.weight || (number(kept.one_kg) || 0) * 1000 : 0,
      amount_minor: now.cash && kept.amount ? amount(kept.amount) : 0, category: kept.category, title: kept.title || d.text, date: k === "note" ? "" : kept.date });
  }, "✅ Saved", then);
}

