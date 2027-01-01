// The breeding planner: which animal and how many to sell in a month, quarter, half-year or year in; the parents, eggs, brooder, room, feed and a
// month-by-month chart out. The engine does the sums. The last answers are remembered in this browser only.

import { api } from "../api.js";
import { h, clear, field, formData, busy, money, toMinor, currencyDigits, nDays } from "../ui.js";
import { state, farmPath, cur } from "../state.js";

const FT = 0.3048;
const s = (tag, attrs) => { const e = document.createElementNS("http://www.w3.org/2000/svg", tag); for (const k in attrs) e.setAttribute(k, attrs[k]); return e; };
const n0 = (v) => Math.round(v).toLocaleString();
const n1 = (v) => (Math.round(v * 10) / 10).toLocaleString();
const kg = (v) => v > 0 && v < 0.1 ? `${n1(v * 1000)} g` : `${v < 10 ? (Math.round(v * 100) / 100).toLocaleString() : n0(v)} kg`;
const line = (name, figure, detail) => h("div", { class: "line" }, h("div", null, h("span", null, name), h("b", null, figure)), detail ? h("div", { class: "muted small" }, detail) : null);
const up = (x) => x[0].toUpperCase() + x.slice(1);
const plural = (n, one, many = one + "s") => `${n0(n)} ${n === 1 ? one : many}`;
const PERIODS = [["month", "Every month", "every month"], ["quarter", "Every 3 months", "every 3 months"], ["half", "Every 6 months", "every 6 months"], ["year", "Every year", "every year"]];
const GROUPS = [["poultry", "Poultry"], ["livestock", "Livestock"], ["bees", "Bees"], ["fish_edible", "Fish and prawns for food"], ["fish_ornamental", "Aquarium fish"]];
const months = (days) => { const m = Math.round(days / 30.4 * 2) / 2; return m < 2 ? `${Math.round(days / 7)} weeks` : `about ${m} months`; };
const key = () => "fm-breeding-" + state.farm.id;
const last = () => { try { return JSON.parse(localStorage.getItem(key())) || {}; } catch { return {}; } };

export async function breedingPlanner(el) {
  const [guide, land] = await Promise.all([api.get(farmPath("/breeding/guide")), api.get(farmPath("/land")).catch(() => ({}))]);
  const feet = !["m2", "hectare"].includes(land.area_unit), c = cur(), digits = 10 ** currencyDigits(c);
  const out = h("div", { class: "stack", style: { marginTop: "16px" } }), rows = h("div", { class: "stack" });
  const err = h("p", { class: "error-text" }), show = h("button", { class: "btn primary" }, "🧮 Show my breeding plan");
  const was = last();
  let kind = guide.kinds.find((k) => k.id === was.kind) || guide.kinds[0];
  const draw = (v) => {
    const fish = kind.mode === "fish", bees = kind.mode === "bees";
    const animal = h("select", { name: "kind", onchange: (e) => {
      const now = formData(form); kind = guide.kinds.find((k) => k.id === e.target.value); clear(out);
      draw({ sell: now.sell, per: now.per, feed: now.feed_rate }); form.elements.kind.focus(); } },
    GROUPS.map(([g, words]) => h("optgroup", { label: words }, guide.kinds.filter((k) => k.group === g).map((k) => h("option", { value: k.id, selected: k === kind }, `${k.icon} ${k.name}`)))));
    const own = (name, text, usual, max, step) => field(name, text, { picks: { hatch_pct: "percent", young_born: "young" }[name] || name, first: [usual], type: "number", min: step, max, step: "any", value: v[name] || "", placeholder: `Usually ${usual.toLocaleString()}` });
    const loss = Math.round(1000 * (1 - (1 - kind.brood_loss_pct / 100) * (1 - kind.grow_loss_pct / 100))) / 10;
    clear(rows).append(
      h("div", { class: "two" }, h("label", null, "Animal", animal),
        field("sale_weeks", "Age when you sell them, in weeks", { picks: "weeks", first: [kind.sale_days / 7], type: "number", min: Math.ceil(kind.min_sale_days / 7), max: Math.floor(kind.max_sale_days / 7), value: v.sale_days ? v.sale_days / 7 : kind.sale_days / 7, hint: `Usually ${kind.sale_days / 7} weeks, ${months(kind.sale_days)}` })),
      h("div", { class: "two" }, field("sell", "How many to sell", { picks: "count", type: "number", min: 1, max: 1000000, value: v.sell || "", placeholder: "For example 20" }),
        field("per", "How often", { options: PERIODS.map(([id, words]) => [id, words]), value: v.per || "month" })),
      h("div", { class: "two" }, bees || kind.males_each ? null : field("females_per_male", kind.sets ? "Females with each male in one set" : "Females for each male", { picks: "females", first: [kind.females_per_male], type: "number", min: 1, max: kind.max_per_male, value: v.females_per_male || kind.females_per_male }),
        field("feed_rate", `A kg of feed (${c}, optional)`, { picks: "feed_rate", inputmode: "decimal", value: v.feed ?? (v.feed_rate ? String(v.feed_rate / digits) : "") })),
      h("details", { open: ["eggs_year", "hatch_pct", "litters_year", "young_born", "loss_pct"].some((x) => v[x]) }, h("summary", null, "I know my own results"),
        h("p", { class: "muted small" }, "Leave empty for the usual figures. Your own counts make the plan far better."),
        h("div", { class: "two" }, ...(kind.eggs_year ? [own("eggs_year", "Eggs from one hen in a year", kind.eggs_year, 365, 1), own("hatch_pct", "Chicks from 100 eggs set", kind.hatch_pct, 100, 1)]
          : [own("litters_year", fish ? "Times one female spawns in a year" : bees ? "New colonies from one colony in a year" : "Times one mother gives birth in a year", kind.litters_year, Math.max(12, 2 * kind.litters_year), 0.3),
            bees ? null : own("young_born", fish ? "Young from one spawning" : "Young born each time", kind.young_born, Math.max(25, 3 * kind.young_born), 0.5)]),
        own("loss_pct", `${bees ? "New colonies" : "Young"} that die before you sell them, of 100`, loss, fish ? 99 : 80, 0.1))));
  };
  const form = h("form", { class: "form" }, h("div", { class: "card" }, h("h2", null, "What do you want to sell?"),
    rows, err, h("div", { class: "modal-foot" }, show)));
  form.addEventListener("submit", async (e) => {
    e.preventDefault(); err.textContent = "";
    const d = formData(form), num = (x) => Number(d[x]) || 0;
    if (!num("sell")) { err.textContent = "Say how many you want to sell."; return; }
    const input = { kind: kind.id, sell: num("sell"), per: d.per, females_per_male: num("females_per_male"), sale_days: Math.round(num("sale_weeks") * 7), feed_rate: d.feed_rate ? toMinor(d.feed_rate, c) || 0 : 0,
      eggs_year: num("eggs_year"), hatch_pct: num("hatch_pct"), litters_year: num("litters_year"), young_born: num("young_born"), loss_pct: num("loss_pct") };
    try {
      const p = await busy(show, () => api.post(farmPath("/breeding/plan"), input));
      localStorage.setItem(key(), JSON.stringify(input));
      clear(out).append(...result(p, feet, c)); out.scrollIntoView({ behavior: "smooth", block: "start" });
    } catch (ex) { err.textContent = ex.message; clear(out); }
  });
  if (was.sell_month && !was.sell) was.sell = was.sell_month; // kept before the period could be chosen
  draw(was);
  el.append(h("div", { class: "page-head" }, h("div", null, h("h1", null, "🐣 Plan breeding"),
    h("p", { class: "sub" }, "Say what you want to sell and how often. The app works back to the parents, young, room and feed you need.")),
    h("a", { class: "btn", href: "#/planning" }, "All plans")), form, out);
  if (was.sell) api.post(farmPath("/breeding/plan"), was).then((p) => clear(out).append(...result(p, feet, c))).catch(() => {});
}

function result(p, feet, c) {
  const k = p.kind, y = p.cycle, a = p.parents, t = p.totals, fish = k.mode === "fish", bees = k.mode === "bees", every = PERIODS.find((x) => x[0] === p.input.per)[2];
  const area = (m2) => feet ? `${n0(m2 / FT / FT)} sq ft` : `${n1(m2)} m²`;
  const lines = (list, numbered) => h("div", { class: "list" }, list.map((x, i) => h("div", { class: "item" }, h("span", { class: "ico" }, numbered ? String(i + 1) : x.icon),
    h("div", { class: "main-text" }, h("div", { class: "title" }, x.title), h("div", { class: "small muted" }, x.detail)))));
  const start = p.hatching ? "eggs are set" : fish ? "spawning" : bees ? "colonies are divided" : "mating";
  const place = (x) => { const young = x.id === "brooder";
    return line(x.id === "parents" ? (bees ? "Colonies to divide" : "Parents") : young ? (fish ? "Newly hatched" : "Brooder") : bees ? "New colonies" : "Growing young", area(bees ? x.open_m2 : x.covered_m2), [
      `For ${n0(x.count)}: ${bees ? "open ground for the boxes" : x.water ? "pond or tank surface" : young ? "warm floor" : x.tiers ? `cages, ${x.tiers} high` : "under a roof"}`,
      x.open_m2 && !bees ? `, and ${area(x.open_m2)} of open ground` : "", x.set_m2 ? `. Each set: ${area(x.set_m2)}${x.set_open_m2 ? ` and a run of ${area(x.set_open_m2)}` : ""}` : ""].join("")); };
  return [
    h("div", { class: "card" }, h("h2", null, `${p.icon} To sell ${n0(p.input.sell)} ${every}`),
      h("div", { class: "lines" },
        bees ? line("Strong colonies to divide", n0(a.females))
          : [line("Females", n0(a.females), a.sets ? `${plural(a.sets, "set")}, each with ${p.input.females_per_male} females and 1 male` : k.males_each ? `${plural(k.males_each, "male")} for every female` : `1 male for every ${p.input.females_per_male} females`), line("Males", n0(a.males))],
        p.hatching ? [line("Eggs to set each week", n0(y.eggs_week), `${n0(y.eggs)} ${every}, from about ${n0(y.eggs_laid)} laid`),
          line("Eggs the incubator must hold", n0(y.incubator_eggs), y.broody_hens ? `or ${plural(y.broody_hens, "broody hen")} sitting at a time` : "")]
          : bees ? null : line(fish ? "Spawnings needed" : "Matings", n0(y.matings), fish ? `${up(every)}. One gives about ${n0(p.input.young_born)} young.` : up(every)),
        line(bees ? "New colonies" : p.hatching || fish ? "Hatched" : "Born", n0(y.young), `${up(every)}. ${n1(p.input.loss_pct)} of 100 die before the sale.`),
        line("First sale after", months(t.first_sale_days), `Counted from when the first ${start}`.replace("when the first spawning", "the first spawning").replace("when the first mating", "the first mating")),
        line("Feed a month", kg(t.feed_kg_month)), line("Feed for each one sold", kg(t.feed_each_kg), "The parents' feed is included."),
        t.feed_cost_month ? [line("Feed cost a month", money(t.feed_cost_month, c)), line("Feed cost for each one sold", money(t.feed_cost_each, c))] : null,
        t.covered_m2 ? line("Under a roof", area(t.covered_m2)) : null, t.open_m2 ? line("Open ground", area(t.open_m2)) : null, t.water_m2 ? line("Pond or tank surface", area(t.water_m2)) : null,
        t.water_l_day ? line("Drinking water a day", `${n0(t.water_l_day)} L`) : null),
      a.sets && a.can_sell > p.input.sell ? h("p", { class: "muted small" }, `Whole sets give a little more: up to ${n0(a.can_sell)} ${every}.`) : null,
      bees ? null : h("p", { class: "muted small" }, `The parents start at ${months(a.first_breed_days)} old. If you buy them younger, add that wait to the first sale.`)),
    h("div", { class: "card" }, h("h2", null, "📅 Month by month"), h("p", { class: "muted small" }, `Counted from the first ${p.hatching ? "eggs set" : fish ? "spawning" : bees ? "division" : "matings"}. From month ${t.full_month} it repeats.`), chart(p), table(p)),
    h("div", { class: "card" }, h("h2", null, "🌾 Feed for each stage of life"), h("div", { class: "table-wrap" }, h("table", null,
      h("thead", null, h("tr", null, h("th", null, "Stage"), h("th", { class: "num" }, "Age in days"), h("th", { class: "num" }, "At a time"), h("th", { class: "num" }, "Each eats"), h("th", { class: "num" }, "All, a month"))),
      h("tbody", null, p.hatching ? h("tr", null, h("td", null, "Eggs in the incubator"), h("td", { class: "num" }, `${nDays(k.carry_days)}`), h("td", { class: "num" }, n0(y.incubator_eggs)), h("td", { class: "num" }, "—"), h("td", { class: "num" }, "—")) : null,
        p.stages.map((x) => h("tr", null, h("td", null, up(x.name), h("div", { class: "faint small" }, x.feed)), h("td", { class: "num" }, `${x.from_days} to ${x.to_days}`), h("td", { class: "num" }, n0(x.count)), h("td", { class: "num" }, kg(x.each_kg)), h("td", { class: "num" }, kg(x.month_kg)))),
        h("tr", null, h("td", null, bees ? "Colonies to divide" : "Parents"), h("td", { class: "num" }, "all year"), h("td", { class: "num" }, n0(a.females + a.males)), h("td", { class: "num" }, "—"), h("td", { class: "num" }, kg(t.parents_feed_kg_month)))))),
      ["rabbit", "goat", "sheep", "cow", "buffalo", "horse"].includes(k.species) ? h("p", { class: "hint" }, "Green and dry fodder come on top of this.") : null),
    h("div", { class: "grid cols-2" },
      h("div", { class: "card" }, h("h2", null, "🏠 Room they need"), h("div", { class: "lines one" }, p.spaces.map(place),
        p.hatching ? [line("Feeder in the brooder", feet ? `${n1(y.brooder_feeder_cm / 30.48)} ft` : `${n0(y.brooder_feeder_cm)} cm`), line("Drinkers in the brooder", n0(y.brooder_drinkers)), y.nest_boxes ? line("Nest boxes", n0(y.nest_boxes)) : null] : null),
        fish || bees ? null : h("p", { class: "hint" }, "Paths between cages and pens are extra. ", h("a", { href: "#/planner" }, "Plan a farm"), " draws the sheds on your land.")),
      h("div", { class: "card" }, h("h2", null, "🧬 Keep the family healthy"),
        h("div", { class: "lines one" }, bees ? line("Old colonies to replace each year", n0(a.new_females_year))
          : [line("New females each year", n0(a.new_females_year), "The plan already keeps enough young females for this."), line("New males each year", n0(a.new_males_year))]),
        bees ? null : h("p", { class: "muted small" }, "Never use a son or brother as the new male. Swap males between sets or bring them from another farm, and check each pair under Check a pairing."), h("p", { class: "muted small" }, k.note))),
    h("div", { class: "grid cols-2" }, h("div", { class: "card" }, h("h2", null, "🧰 What else you need"), lines(k.needs),
      p.vaccines.length ? [h("h3", null, "💉 Vaccines before they are sold"), h("div", { class: "lines one" }, p.vaccines.map((v) => line(v.name, `Day ${v.age_days}`, v.disease === v.name ? "" : v.disease)))] : null),
      h("div", { class: "card" }, h("h2", null, "✅ What to do first"), lines(p.steps, true))),
    h("p", { class: "faint small" }, p.note, k.sources.length ? " Some figures come from: " : "", k.sources.flatMap((x, i) => [i ? ", " : "", h("a", { href: x, target: "_blank", rel: "noopener" }, new URL(x).hostname)]), k.sources.length ? ". The rest are typical values." : " These are typical values without a checked source.")];
}

const short = (m) => m.to > m.month ? `${m.month}–${m.to}` : String(m.month);
const named = (m) => `Month${m.to > m.month ? "s" : ""} ${short(m)}`;

// chart shows the young on the farm each month, stacked by age from the youngest at the bottom.
function chart(p) {
  const W = 720, H = 250, left = 44, base = H - 28, top = 22, M = p.months, max = Math.max(1, ...M.map((m) => m.alive));
  const mag = 10 ** Math.floor(Math.log10(max / 3 || 1)), tick = Math.max(1, [1, 2, 5, 10].map((x) => x * mag).find((x) => max / x <= 4) || 1), step = (W - left) / M.length, bar = Math.min(44, step * 0.62);
  const yOf = (v) => base - (v / max) * (base - top), tip = h("p", { class: "small", role: "status", style: { minHeight: "2.8em", margin: "6px 0" } });
  const tell = (m) => { tip.textContent = `${named(m)}: ${n0(m.alive)} young on the farm (${p.stages.map((x, i) => `${x.name.toLowerCase()} ${n0(m.stages[i])}`).join(", ")}). ${n0(m.sold)} sold, ${kg(m.feed_kg)} of feed.`; };
  const svg = s("svg", { viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": `Young on the farm month by month, reaching ${n0(M[M.length - 1].alive)} by month ${M[M.length - 1].to}`, style: "width:100%;height:auto;display:block" });
  for (let v = 0; v <= max; v += tick) svg.append(s("line", { x1: left, x2: W, y1: yOf(v), y2: yOf(v), stroke: "var(--border)" }), Object.assign(s("text", { x: left - 6, y: yOf(v) + 4, "text-anchor": "end", "font-size": 12, fill: "var(--text-soft)" }), { textContent: n0(v) }));
  M.forEach((m, j) => {
    const x = left + step * j + (step - bar) / 2, g = s("g", { tabindex: 0, "aria-label": `${named(m)}: ${m.alive} young, ${m.sold} sold` });
    g.append(s("rect", { x: left + step * j, y: 0, width: step, height: H, fill: "transparent" }));
    let up = 0; const topmost = m.stages.reduce((b, v, i) => v ? i : b, -1);
    m.stages.forEach((v, i) => { if (!v) return;
      const y1 = yOf(up), y0 = yOf(up += v), hgt = Math.max(1, y1 - y0 - (i === topmost ? 0 : 2)), r = i === topmost ? Math.min(4, hgt) : 0, y = y1 - hgt;
      g.append(s("path", { d: `M${x},${y1}V${y + r}Q${x},${y} ${x + r},${y}H${x + bar - r}Q${x + bar},${y} ${x + bar},${y + r}V${y1}Z`, class: "stage-" + i })); });
    if (j === M.length - 1) g.append(Object.assign(s("text", { x: x + bar / 2, y: yOf(m.alive) - 6, "text-anchor": "middle", "font-size": 13, "font-weight": 700, fill: "var(--text)" }), { textContent: n0(m.alive) }));
    g.append(Object.assign(s("text", { x: x + bar / 2, y: H - 8, "text-anchor": "middle", "font-size": 12, fill: "var(--text-soft)" }), { textContent: short(m) }));
    for (const ev of ["pointerenter", "focus", "click"]) g.addEventListener(ev, () => tell(m));
    svg.append(g);
  });
  tell(M[M.length - 1]);
  return h("div", { class: "breed-chart" }, h("div", { class: "row small", style: { flexWrap: "wrap", gap: "12px" } }, p.stages.map((x, i) => h("span", { class: "row", style: { gap: "6px" } }, h("i", { class: "swatch stage-" + i }), up(x.name)))), svg, tip);
}

function table(p) {
  return h("div", { class: "table-wrap" }, h("table", null,
    h("thead", null, h("tr", null, h("th", null, "Month"), h("th", { class: "num" }, p.hatching ? "Eggs to set" : p.kind.mode === "fish" ? "Spawnings" : p.kind.mode === "bees" ? "Divided" : "Matings"), h("th", { class: "num" }, p.hatching || p.kind.mode === "fish" ? "Hatched" : p.kind.mode === "bees" ? "New" : "Born"), h("th", { class: "num" }, "On the farm"), h("th", { class: "num" }, "Sold"), h("th", { class: "num" }, "Feed"))),
    h("tbody", null, p.months.map((m) => h("tr", null, h("td", null, short(m)), h("td", { class: "num" }, n0(p.hatching ? m.eggs : m.mated)), h("td", { class: "num" }, n0(m.born)), h("td", { class: "num" }, n0(m.alive)), h("td", { class: "num" }, n0(m.sold)), h("td", { class: "num" }, kg(m.feed_kg)))))));
}
