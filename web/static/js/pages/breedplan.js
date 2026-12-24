// The breeding planner: which animal and how many to sell each month in; the parents, eggs, brooder, room, feed and a
// month-by-month chart out. The engine does the sums. The last answers are remembered in this browser only.

import { api } from "../api.js";
import { h, clear, field, formData, busy, money, toMinor, currencyDigits } from "../ui.js";
import { state, farmPath, cur, species } from "../state.js";

const FT = 0.3048;
const s = (tag, attrs) => { const e = document.createElementNS("http://www.w3.org/2000/svg", tag); for (const k in attrs) e.setAttribute(k, attrs[k]); return e; };
const n0 = (v) => Math.round(v).toLocaleString();
const n1 = (v) => (Math.round(v * 10) / 10).toLocaleString();
const kg = (v) => `${v < 10 ? n1(v) : n0(v)} kg`;
const fact = (k, v, more) => h("div", { class: "fact" }, h("div", { class: "faint small" }, k), h("b", null, v), more ? h("div", { class: "faint small" }, more) : null);
const months = (days) => { const m = Math.round(days / 30.4 * 2) / 2; return m < 2 ? `${Math.round(days / 7)} weeks` : `about ${m} months`; };
const PLACE = { parents: "Parents", brooder: "Brooder", growing: "Growing young" };
const key = () => "fm-breeding-" + state.farm.id;
const last = () => { try { return JSON.parse(localStorage.getItem(key())) || {}; } catch { return {}; } };

export async function breedingPlanner(el) {
  const [guide, land] = await Promise.all([api.get(farmPath("/breeding/guide")), api.get(farmPath("/land")).catch(() => ({}))]);
  const feet = !["m2", "hectare"].includes(land.area_unit), c = cur(), digits = 10 ** currencyDigits(c);
  const out = h("div", { class: "stack", style: { marginTop: "16px" } }), chips = h("div", { class: "chips" }), rows = h("div", { class: "stack" });
  const err = h("p", { class: "error-text" }), show = h("button", { class: "btn primary" }, "🥚 Show my breeding plan");
  const was = last();
  let kind = guide.kinds.find((k) => k.id === was.kind) || guide.kinds[0];
  const draw = (v) => {
    clear(chips).append(...guide.kinds.map((k) => h("button", { type: "button", class: "chip" + (k === kind ? " on" : ""), "aria-pressed": String(k === kind), onclick: () => {
      const sell = form.elements.sell_month.value, feed = form.elements.feed_rate.value; kind = k; draw({ sell_month: sell, feed }); clear(out); } }, `${species(k.species).icon} ${k.name}`)));
    const own = (name, text, usual, max, step) => field(name, text, { type: "number", min: step, max, step, value: v[name] || "", placeholder: `Usually ${usual}` });
    const loss = Math.round(1000 * (1 - (1 - kind.brood_loss_pct / 100) * (1 - kind.grow_loss_pct / 100))) / 10;
    clear(rows).append(
      h("div", { class: "two" }, field("sell_month", "How many do you want to sell each month?", { type: "number", min: 1, max: 100000, value: v.sell_month || "", placeholder: "For example 20" }),
        field("sale_weeks", "Age when you sell them, in weeks", { type: "number", min: kind.min_sale_days / 7, max: kind.max_sale_days / 7, value: v.sale_days ? v.sale_days / 7 : kind.sale_days / 7, hint: `Usually ${kind.sale_days / 7} weeks, ${months(kind.sale_days)}` })),
      h("div", { class: "two" }, field("females_per_male", kind.sets ? "Females with each male in one set" : "Females for each male", { type: "number", min: 1, max: kind.max_per_male, value: v.females_per_male || kind.females_per_male }),
        field("feed_rate", `A kg of feed (${c}, optional)`, { inputmode: "decimal", value: v.feed ?? (v.feed_rate ? String(v.feed_rate / digits) : "") })),
      h("details", { open: ["eggs_year", "hatch_pct", "litters_year", "young_born", "loss_pct"].some((x) => v[x]) }, h("summary", null, "I know my own results"),
        h("p", { class: "muted small" }, "Leave empty for the usual figures. Your own counts make the plan far better."),
        h("div", { class: "two" }, ...(kind.eggs_year ? [own("eggs_year", "Eggs from one hen in a year", kind.eggs_year, 365, 1), own("hatch_pct", "Chicks from 100 eggs set", kind.hatch_pct, 100, 1)]
          : [own("litters_year", "Times one mother gives birth in a year", kind.litters_year, 12, 0.1), own("young_born", "Young born each time", kind.young_born, 25, 0.1)]),
        own("loss_pct", "Young that die before you sell them, of 100", loss, 80, 0.1))));
  };
  const form = h("form", { class: "form" }, h("div", { class: "card" }, h("h2", null, "What do you want to sell?"),
    chips, h("div", { style: { height: "12px" } }), rows, err, h("div", { class: "modal-foot" }, show)));
  form.addEventListener("submit", async (e) => {
    e.preventDefault(); err.textContent = "";
    const d = formData(form), num = (x) => Number(d[x]) || 0;
    if (!num("sell_month")) { err.textContent = "Say how many you want to sell each month."; return; }
    const input = { kind: kind.id, sell_month: num("sell_month"), females_per_male: num("females_per_male"), sale_days: Math.round(num("sale_weeks") * 7), feed_rate: d.feed_rate ? toMinor(d.feed_rate, c) || 0 : 0,
      eggs_year: num("eggs_year"), hatch_pct: num("hatch_pct"), litters_year: num("litters_year"), young_born: num("young_born"), loss_pct: num("loss_pct") };
    try {
      const p = await busy(show, () => api.post(farmPath("/breeding/plan"), input));
      localStorage.setItem(key(), JSON.stringify(input));
      clear(out).append(...result(p, feet, c)); out.scrollIntoView({ behavior: "smooth", block: "start" });
    } catch (ex) { err.textContent = ex.message; clear(out); }
  });
  draw(was);
  el.append(h("div", { class: "page-head" }, h("div", null, h("h1", null, "🐣 Plan breeding"),
    h("p", { class: "sub" }, "Say what you want to sell every month. The app works back to the parents, eggs, brooder, room and feed you need.")),
    h("a", { class: "btn", href: "#/planning" }, "All plans")), form, out);
  if (was.sell_month) api.post(farmPath("/breeding/plan"), was).then((p) => clear(out).append(...result(p, feet, c))).catch(() => {});
}

function result(p, feet, c) {
  const k = p.kind, y = p.cycle, a = p.parents, t = p.totals, sell = p.input.sell_month;
  const area = (m2) => feet ? `${n0(m2 / FT / FT)} sq ft` : `${n1(m2)} m²`;
  const lines = (list, numbered) => h("div", { class: "list" }, list.map((x, i) => h("div", { class: "item" }, h("span", { class: "ico" }, numbered ? String(i + 1) : x.icon),
    h("div", { class: "main-text" }, h("div", { class: "title" }, x.title), h("div", { class: "small muted" }, x.detail)))));
  const group = `${n0(a.females)} females and ${n0(a.males)} male${a.males === 1 ? "" : "s"}`;
  return [
    h("div", { class: "card" }, h("h2", null, `${p.icon} To sell ${n0(sell)} every month`),
      h("div", { class: "grid cols-3" },
        fact("Parents", group, a.sets ? `${a.sets} set${a.sets === 1 ? "" : "s"} of ${p.input.females_per_male} females and 1 male` : `1 male for every ${p.input.females_per_male} females`),
        p.hatching ? fact("Eggs to set each week", n0(y.eggs_week), `${n0(y.eggs_month)} a month, from about ${n0(y.eggs_laid_month)} laid`) : fact("Matings each month", n0(y.matings_month)),
        p.hatching ? fact("Incubator for", `${n0(y.incubator_eggs)} eggs`, y.broody_hens ? `or ${n0(y.broody_hens)} broody hens sitting at a time` : "") : null,
        fact(p.hatching ? "Chicks hatched each month" : "Young born each month", n0(y.young_month), `${n1(p.input.loss_pct)} of 100 die before the sale`),
        fact("First sale", months(t.first_sale_days), p.hatching ? "after the first eggs are set" : "after the first mating"),
        fact("Feed each month", kg(t.feed_kg_month), t.feed_cost_month ? `about ${money(t.feed_cost_month, c)}` : ""),
        fact("Feed for each one sold", kg(t.feed_each_kg), t.feed_cost_each ? `about ${money(t.feed_cost_each, c)}, parents included` : "parents included"),
        fact("Under a roof", area(t.covered_m2), t.open_m2 ? `and ${area(t.open_m2)} of open ground` : ""),
        fact("Drinking water a day", `${n0(t.water_l_day)} L`)),
      a.sets && a.can_sell > sell ? h("p", { class: "muted small" }, `Whole sets give a little more: up to ${n0(a.can_sell)} a month.`) : null,
      h("p", { class: "muted small" }, `Buying grown parents? They start at ${months(a.first_breed_days)} old. If you buy them younger, add that wait to the first sale.`)),
    h("div", { class: "card" }, h("h2", null, "📅 Month by month"), h("p", { class: "muted small" }, `Counted from the first ${p.hatching ? "eggs set" : "matings"}. From month ${t.full_month} it repeats every month.`), chart(p), table(p)),
    h("div", { class: "card" }, h("h2", null, "🌾 Feed for each stage of life"), h("div", { class: "table-wrap" }, h("table", null,
      h("thead", null, h("tr", null, h("th", null, "Stage"), h("th", null, "Age in days"), h("th", { class: "num" }, "At a time"), h("th", { class: "num" }, "Each eats"), h("th", { class: "num" }, "All, a month"))),
      h("tbody", null, p.hatching ? h("tr", null, h("td", null, "Eggs in the incubator"), h("td", null, `${k.carry_days} days`), h("td", { class: "num" }, n0(y.incubator_eggs)), h("td", { class: "num" }, "—"), h("td", { class: "num" }, "—")) : null,
        p.stages.map((x) => h("tr", null, h("td", null, x.name, h("div", { class: "faint small" }, x.feed)), h("td", null, `${x.from_days} to ${x.to_days}`), h("td", { class: "num" }, n0(x.count)), h("td", { class: "num" }, kg(x.each_kg)), h("td", { class: "num" }, kg(x.month_kg)))),
        h("tr", null, h("td", null, "Parents"), h("td", null, "all year"), h("td", { class: "num" }, n0(a.females + a.males)), h("td", { class: "num" }, "—"), h("td", { class: "num" }, kg(t.parents_feed_kg_month)))))),
      ["rabbit", "goat", "sheep"].includes(k.species) ? h("p", { class: "hint" }, "Green and dry fodder come on top of this.") : null),
    h("div", { class: "grid cols-2" },
      h("div", { class: "card" }, h("h2", null, "🏠 Room they need"), h("div", { class: "list" }, p.spaces.map((x) => h("div", { class: "item" }, h("div", { class: "main-text" },
        h("div", { class: "title" }, `${PLACE[x.id]} · ${n0(x.count)}`),
        h("div", { class: "small muted" }, `${area(x.covered_m2)} ${x.id === "brooder" ? "of warm floor" : x.tiers ? `of cages, ${x.tiers} high` : "under a roof"}${x.open_m2 ? ` and ${area(x.open_m2)} of open ground` : ""}`,
          x.set_m2 ? `. Each set: ${area(x.set_m2)}${x.set_open_m2 ? ` and a run of ${area(x.set_open_m2)}` : ""}` : ""))))),
        p.hatching ? h("p", { class: "muted small" }, `In the brooder: ${feet ? `${n1(y.brooder_feeder_cm / 30.48)} ft` : `${n0(y.brooder_feeder_cm)} cm`} of feeder and ${y.brooder_drinkers} drinker${y.brooder_drinkers === 1 ? "" : "s"}.${y.nest_boxes ? ` For the hens: ${y.nest_boxes} nest box${y.nest_boxes === 1 ? "" : "es"}.` : ""}`) : null,
        h("p", { class: "hint" }, "Paths between cages and pens are extra. ", h("a", { href: "#/planner" }, "Plan a farm"), " draws the sheds on your land.")),
      h("div", { class: "card" }, h("h2", null, "🧬 Keep the family healthy"),
        h("p", null, `Each year, replace about ${a.new_females_year} female${a.new_females_year === 1 ? "" : "s"} and ${a.new_males_year} male${a.new_males_year === 1 ? "" : "s"} as they grow old. The plan already keeps enough young females for this.`),
        h("p", { class: "muted small" }, "Never use a son or brother as the new male. Swap males between sets or bring them from another farm, and check each pair under Check a pairing."), h("p", { class: "muted small" }, k.note))),
    h("div", { class: "grid cols-2" }, h("div", { class: "card" }, h("h2", null, "🧰 What else you need"), lines(k.needs),
      p.vaccines.length ? [h("h3", null, "💉 Vaccines before they are sold"), h("div", { class: "list" }, p.vaccines.map((v) => h("div", { class: "item" }, h("div", { class: "main-text" }, h("div", { class: "title" }, v.name), h("div", { class: "small muted" }, `From day ${v.age_days} · ${v.disease}`)))))] : null),
      h("div", { class: "card" }, h("h2", null, "✅ What to do first"), lines(p.steps, true))),
    h("p", { class: "faint small" }, p.note, k.sources.length ? " Some figures come from: " : "", k.sources.flatMap((x, i) => [i ? ", " : "", h("a", { href: x, target: "_blank", rel: "noopener" }, new URL(x).hostname)]), k.sources.length ? ". The rest are typical values." : " These are typical values without a checked source.")];
}

// chart shows the young on the farm each month, stacked by age from the youngest at the bottom.
function chart(p) {
  const W = 720, H = 250, left = 44, base = H - 28, top = 22, M = p.months, max = Math.max(1, ...M.map((m) => m.alive));
  const mag = 10 ** Math.floor(Math.log10(max / 3 || 1)), tick = Math.max(1, [1, 2, 5, 10].map((x) => x * mag).find((x) => max / x <= 4) || 1), step = (W - left) / M.length, bar = Math.min(44, step * 0.62);
  const yOf = (v) => base - (v / max) * (base - top), tip = h("p", { class: "small", role: "status", style: { minHeight: "2.8em", margin: "6px 0" } });
  const tell = (m) => { tip.textContent = `Month ${m.month}: ${n0(m.alive)} young on the farm (${p.stages.map((x, i) => `${x.name.toLowerCase()} ${n0(m.stages[i])}`).join(", ")}). ${n0(m.sold)} sold, ${kg(m.feed_kg)} of feed.`; };
  const svg = s("svg", { viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": `Young on the farm month by month, reaching ${n0(M[M.length - 1].alive)} in month ${M.length}`, style: "width:100%;height:auto;display:block" });
  for (let v = 0; v <= max; v += tick) svg.append(s("line", { x1: left, x2: W, y1: yOf(v), y2: yOf(v), stroke: "var(--border)" }), Object.assign(s("text", { x: left - 6, y: yOf(v) + 4, "text-anchor": "end", "font-size": 12, fill: "var(--text-soft)" }), { textContent: n0(v) }));
  M.forEach((m, j) => {
    const x = left + step * j + (step - bar) / 2, g = s("g", { tabindex: 0, "aria-label": `Month ${m.month}: ${m.alive} young, ${m.sold} sold` });
    g.append(s("rect", { x: left + step * j, y: 0, width: step, height: H, fill: "transparent" }));
    let up = 0; const topmost = m.stages.reduce((b, v, i) => v ? i : b, -1);
    m.stages.forEach((v, i) => { if (!v) return;
      const y1 = yOf(up), y0 = yOf(up += v), hgt = Math.max(1, y1 - y0 - (i === topmost ? 0 : 2)), r = i === topmost ? Math.min(4, hgt) : 0, y = y1 - hgt;
      g.append(s("path", { d: `M${x},${y1}V${y + r}Q${x},${y} ${x + r},${y}H${x + bar - r}Q${x + bar},${y} ${x + bar},${y + r}V${y1}Z`, class: "stage-" + i })); });
    if (j === M.length - 1) g.append(Object.assign(s("text", { x: x + bar / 2, y: yOf(m.alive) - 6, "text-anchor": "middle", "font-size": 13, "font-weight": 700, fill: "var(--text)" }), { textContent: n0(m.alive) }));
    g.append(Object.assign(s("text", { x: x + bar / 2, y: H - 8, "text-anchor": "middle", "font-size": 12, fill: "var(--text-soft)" }), { textContent: String(m.month) }));
    for (const ev of ["pointerenter", "focus", "click"]) g.addEventListener(ev, () => tell(m));
    svg.append(g);
  });
  tell(M[M.length - 1]);
  return h("div", { class: "breed-chart" }, h("div", { class: "row small", style: { flexWrap: "wrap", gap: "12px" } }, p.stages.map((x, i) => h("span", { class: "row", style: { gap: "6px" } }, h("i", { class: "swatch stage-" + i }), x.name))), svg, tip);
}

function table(p) {
  return h("div", { class: "table-wrap" }, h("table", null,
    h("thead", null, h("tr", null, h("th", null, "Month"), h("th", { class: "num" }, p.hatching ? "Eggs to set" : "Matings"), h("th", { class: "num" }, p.hatching ? "Hatched" : "Born"), h("th", { class: "num" }, "Young on the farm"), h("th", { class: "num" }, "Sold"), h("th", { class: "num" }, "Feed"))),
    h("tbody", null, p.months.map((m) => h("tr", null, h("td", null, String(m.month)), h("td", { class: "num" }, n0(p.hatching ? m.eggs : m.mated)), h("td", { class: "num" }, n0(m.born)), h("td", { class: "num" }, n0(m.alive)), h("td", { class: "num" }, n0(m.sold)), h("td", { class: "num" }, kg(m.feed_kg)))))));
}
