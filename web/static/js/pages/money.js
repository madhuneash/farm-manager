// Money: setup costs, running costs and income; profit per species; investment and payback.

import { api, postQueued } from "../api.js";
import { h, clear, modal, field, formData, busy, toast, today, label, money, toMinor, fmtDate, empty, sections, promptBox, countMoney, nameAndCode } from "../ui.js";
import { state, farmPath, species, enabledSpecies, isManager, moneyFor, cur } from "../state.js";
import { rerender, query } from "../app.js";
import { openable, moneyView } from "./correct.js";

const KIND_ICON = { setup: "🏗️", running: "🔁", income: "💵" };

function periodRange(p) {
  const t = today();
  const y = t.slice(0, 4);
  switch (p) {
    case "month": return [t.slice(0, 8) + "01", t];
    case "year": return [y + "-01-01", t];
    case "12m": { const [y, m] = t.split("-").map(Number); return [new Date(Date.UTC(y, m - 12, 1)).toISOString().slice(0, 10), t]; }
    case "last_year": return [`${+y - 1}-01-01`, `${+y - 1}-12-31`];
    default: return ["2000-01-01", t];
  }
}

export async function moneyPage(el) {
  let period = query().get("period") || sessionStorage.getItem("fm.period") || "12m", kind = query().get("kind") || "", shown = false;
  const c = cur();
  const body = h("div", { class: "stack" });
  const csv = h("a", { class: "btn", download: "" }, "⬇️ Export CSV");
  const periodSel = h("select", { style: { maxWidth: "200px" }, onchange: () => { period = periodSel.value; sessionStorage.setItem("fm.period", period); load(); } },
    [["month", "This month"], ["year", "This year"], ["12m", "Last 12 months"], ["last_year", "Last year"], ["all", "All time"]].map(([v, l]) => h("option", { value: v, selected: v === period }, l)));

  el.append(h("div", { class: "page-head" },
    h("div", null, h("h1", null, "💰 Money"), h("p", { class: "sub" }, `What came in, what went out and what is left, in ${c}.`)),
    h("div", { class: "row" }, periodSel,
      csv,
      h("button", { class: "btn primary", onclick: () => addMoneyModal() }, "＋ Add entry"))),
    body);

  async function load() {
    const [from, to] = periodRange(period);
    csv.href = farmPath(`/reports/money.csv?from=${from}&to=${to}`);
    const [rep, entries, buyers] = await Promise.all([
      api.get(farmPath(`/reports/profit?from=${from}&to=${to}`)),
      api.get(farmPath(`/money?from=${from}&to=${to}&voided=1`)),
      api.get(farmPath("/buyers")).catch(() => []),
    ]);
    clear(body);
    const fmt = (v) => money(v, c);
    const tiles = [
      ["Income", rep.totals.income, "income", "💵"],
      ["Running costs", rep.totals.running, "cost", "🔁"],
      ["Profit", rep.totals.profit, rep.totals.profit >= 0 ? "income" : "cost", "📈"],
    ];
    const stats = h("div", { class: "stats stagger" }, tiles.map(([l, v, cls, ico]) => {
      const n = h("div", { class: "num" });
      countMoney(n, v, c);
      const see = (e) => { e.preventDefault(); kind = ""; drawEntries(); // money in and money out, listed together
        parts.querySelectorAll('[role="tab"]')[1].click(); parts.scrollIntoView({ block: "start" }); };
      return h("a", { class: "stat money " + cls, href: "#/money", onclick: see }, h("span", { class: "big-ico", style: { fontSize: "1.5rem" } }, ico), n, h("div", { class: "lbl" }, l));
    }));

    const payback = h("div", { class: "card" }, h("h2", null, "🏗️ Investment and payback"),
      h("div", { class: "facts" },
        h("div", { class: "fact" }, h("div", { class: "k" }, "Total invested (all time)"), h("div", { class: "v" }, fmt(rep.investment))),
        h("div", { class: "fact" }, h("div", { class: "k" }, "One-time costs in this period"), h("div", { class: "v" }, fmt(rep.totals.setup))),
        h("div", { class: "fact" }, h("div", { class: "k" }, "Depreciation in this period"), h("div", { class: "v" }, fmt(rep.totals.depreciation))),
        h("div", { class: "fact" }, h("div", { class: "k" }, "Net so far (all time)"), h("div", { class: "v " + (rep.cumulative_net >= 0 ? "pos" : "neg") }, fmt(rep.cumulative_net))),
        h("div", { class: "fact" }, h("div", { class: "k" }, "Monthly profit (recent)"), h("div", { class: "v " + (rep.avg_monthly_net >= 0 ? "pos" : "neg") }, fmt(rep.avg_monthly_net))),
        h("div", { class: "fact" }, h("div", { class: "k" }, "Payback"), h("div", { class: "v" },
          rep.recovered ? "✅ Recovered" : rep.payback_months != null ? `≈ ${rep.payback_months} months` : rep.investment ? "Not yet profitable" : "—"))),
      rep.investment ? h("div", { style: { marginTop: "12px" } },
        h("div", { class: "progress" }, h("span", { style: { width: `${Math.max(0, Math.min(100, ((rep.investment + rep.cumulative_net) / rep.investment) * 100))}%` } })),
        h("div", { class: "hint" }, "How much of the setup money has come back")) : null);

    const maxAbs = Math.max(1, ...rep.species.map((s) => Math.max(s.income, s.running + s.depreciation)));
    const bySpecies = h("div", { class: "card" }, h("h2", null, "🐾 Profit by species"),
      rep.species.length ? h("div", { class: "table-wrap" }, h("table", null,
        h("thead", null, h("tr", null, ["Species", "Income", "Running", "Depreciation", "Profit", "Cost per unit"].map((t, i) => h("th", { class: i ? "num" : "" }, t)))),
        h("tbody", null, rep.species.map((s) => {
          const sp = s.species_id === "_farm" ? { icon: "🏡", name: "Whole farm (not split)" } : s.species_id === "plants:all" ? { icon: "🪴", name: "House plants & nursery" } : s.species_id === "apiary:all" ? { icon: "🐝", name: "Apiary" } : s.species_id.startsWith("crop:") ? cropLabel(s.species_id) : species(s.species_id);
          const cpu = Object.entries(s.cost_per_unit || {}).map(([k, v]) => `${fmt(v)}/${k === "eggs" ? "egg" : k === "milk" ? "litre" : k}`).join(", ");
          return h("tr", null,
            h("td", null, `${sp.icon} ${sp.name}`, h("div", { class: "hbar" }, h("span", { style: { width: `${(s.income / maxAbs) * 100}%`, background: "var(--income)" } }))),
            h("td", { class: "num pos" }, fmt(s.income)), h("td", { class: "num neg" }, fmt(s.running)), h("td", { class: "num" }, fmt(s.depreciation)),
            h("td", { class: "num " + (s.profit >= 0 ? "pos" : "neg") }, fmt(s.profit)), h("td", { class: "num faint" }, cpu || "—"));
        })))) : empty("🐾", "No money recorded in this period."),
      h("p", { class: "hint" }, "Costs for the whole farm or a shed are split between the animals by how much they eat, and the crops by their land. Profit = income − running costs − depreciation."));

    const cats = h("div", { class: "card" }, h("h2", null, "🗂️ By category"),
      ["income", "running", "setup"].some((k) => Object.keys(rep.by_category[k] || {}).length) ? null : h("p", { class: "muted" }, "Nothing recorded in this period."),
      ["income", "running", "setup"].map((k) => {
        const entries = Object.entries(rep.by_category[k] || {}).sort((a, b) => b[1] - a[1]);
        if (!entries.length) return null;
        const max = entries[0][1];
        return h("div", { style: { marginBottom: "12px" } }, h("h3", null, `${KIND_ICON[k]} ${label(k)}`),
          entries.map(([cat, v]) => h("div", { style: { marginBottom: "6px" } }, h("div", { class: "row between small" }, h("span", null, label(cat)), h("b", null, fmt(v))),
            h("div", { class: "hbar" }, h("span", { style: { width: `${(v / max) * 100}%`, background: k === "income" ? "var(--income)" : k === "running" ? "var(--cost)" : "var(--info)" } })))));
      }).filter(Boolean));

    // The transactions themselves, all of them or one kind.
    const list = h("div", { class: "card" });
    const drawEntries = () => {
      const rows = entries.filter((e) => !kind || e.kind === kind), kept = rows.filter((e) => !e.voided_at);
      const sum = kept.reduce((n, e) => n + (e.kind === "income" ? e.amount_minor : -e.amount_minor), 0);
      clear(list).append(h("div", { class: "row between" }, h("h2", { style: { margin: 0 } }, `📒 Transactions (${kept.length})`), h("b", { class: sum < 0 ? "neg" : "pos" }, (sum < 0 ? "−" : "+") + fmt(Math.abs(sum)))),
        h("div", { class: "tabs list-tabs", role: "tablist", style: { marginTop: "8px" } }, [["", "All"], ["income", "Income"], ["running", "Running costs"], ["setup", "One-time costs"]].map(([k, l]) =>
          h("button", { type: "button", role: "tab", class: k === kind ? "on" : "", "aria-selected": String(k === kind), onclick: () => { kind = k; drawEntries(); } }, l, " ", h("span", { class: "n" }, String(entries.filter((e) => !e.voided_at && (!k || e.kind === k)).length))))),
        kind || !kept.some((e) => e.kind === "setup") ? "" : h("p", { class: "hint" }, "One-time costs, such as buying animals or building sheds, are in this list but not in Profit."),
        rows.length ? h("div", { class: "table-wrap" }, h("table", null,
        h("thead", null, h("tr", null, ["Date", "", "Category", "For", "Description", "Amount", ""].map((t, i) => h("th", { class: i === 5 ? "num" : "" }, t)))),
        h("tbody", null, rows.map((m) => openable(h("tr", { class: m.voided_at ? "voided" : "" },
          h("td", null, fmtDate(m.date)), h("td", { title: m.kind }, KIND_ICON[m.kind]), h("td", null, label(m.category)),
          h("td", null, m.link_type === "animal" || m.link_type === "batch" || m.link_type === "plot" ? h("a", { href: `#/${m.link_type}/${m.link_id}` }, m.link_label) :
            m.link_type === "species" ? `${species(m.link_id).icon} ${species(m.link_id).name}` : m.link_label),
          h("td", null, m.description || "—", m.useful_life_years ? h("div", { class: "faint" }, `lasts ${m.useful_life_years} years`) : null),
          h("td", { class: "num " + (m.kind === "income" ? "pos" : "neg") }, (m.kind === "income" ? "+" : "−") + fmt(m.amount_minor)),
          h("td", null, !m.voided_at && !m.source_event_id ? h("button", { class: "btn ghost small", title: "Void", onclick: () => voidEntry(m) }, "↩︎") : null)), () => moneyView(m)))))) :
        empty("📒", entries.length ? "Nothing of this kind in this period." : "No entries yet. Add your setup costs (sheds, ponds, equipment) first, then running costs and income."));
    };
    drawEntries();

    const buyerCard = h("div", { class: "card" }, h("h2", null, `🤝 Buyers (${buyers.length})`),
      buyers.length ? h("div", { class: "table-wrap" }, h("table", null,
        h("thead", null, h("tr", null, ["Buyer", "Phone", "Email", "Bought", "Last sale", "Paid in total"].map((t, i) => h("th", { class: i === 5 ? "num" : "" }, t)))),
        h("tbody", null, buyers.map((b) => h("tr", null,
          h("td", null, h("b", null, b.name)),
          h("td", null, b.phone ? h("a", { href: "tel:" + b.phone.replace(/[^0-9+]/g, "") }, b.phone) : "—"),
          h("td", null, b.email ? h("a", { href: "mailto:" + b.email }, b.email) : "—"),
          h("td", { class: "small" }, b.bought.slice(0, 3).map((x) => `${x.count ? x.count + " × " : ""}${x.subject}`).join(", ") + (b.bought.length > 3 ? ` +${b.bought.length - 3} more` : "")),
          h("td", null, fmtDate(b.last_date)),
          h("td", { class: "num pos" }, fmt(b.total_minor))))))) :
        empty("🤝", "No buyers yet. Add the buyer's name, phone and email when you record a sale."),
      h("p", { class: "hint" }, "From every sale with a buyer's name, all time. Your assistant can look these up too."));

    const parts = sections([["overview", "Overview", h("div", { class: "grid cols-2" }, payback, cats), bySpecies], ["entries", "Transactions", list], ["buyers", "Buyers", buyerCard]]);
    body.append(stats, parts);
    if (query().get("part") && !shown) parts.scrollIntoView({ block: "start" }); // opened from a figure on Home
    shown = true;
  }
  await load();
}

async function voidEntry(m) {
  const reason = await promptBox("Void this entry?", "Reason", "e.g. entered twice");
  if (reason === null) return;
  await api.post(farmPath(`/money/${m.id}/void`), { reason });
  toast("↩︎ Voided");
  rerender();
}

// addMoneyModal adds a setup cost, running cost or income, linked to the farm, a species, a place, an animal or a batch.
const STOCKED = { milk: "milk", eggs: "eggs", crop_sale: "crop", honey: "honey" };
export const stockWord = (key) => ({ eggs: "eggs", milk: "litres" })[key.split(":")[0]] || "kg";
// stockOptions is what a sale can be taken from, so the website stops offering what is sold.
export const stockOptions = (list, category) => [["", "Work it out from the words"], ...list.filter((x) => x.key.split(":")[0] === STOCKED[category]).map((x) => [x.key, `${x.label} · ${x.left} ${stockWord(x.key)} left`]), ["none", "Not from stock"]];
export const fromStock = (category) => category in STOCKED;

export async function addMoneyModal(preset = {}) {
  const c = cur();
  const kinds = isManager() ? [["running", "🔁 Running cost"], ["setup", "🏗️ Setup cost"], ["income", "💵 Income"]] : [["running", "🔁 Running cost"]];
  let kind = preset.kind || "running";
  const err = h("p", { class: "error-text" });
  const tabs = h("div", { class: "tabs" });
  const catWrap = h("div");
  const lifeWrap = h("div");
  const linkTarget = h("div");
  const stockWrap = h("div");
  const [stock, animals, batches, plots, apiary] = await Promise.all([api.get(farmPath("/stock-left")).catch(() => []), api.get(farmPath("/animals")), api.get(farmPath("/batches")), api.get(farmPath("/plots")), api.get(farmPath("/apiary")).catch(() => null)]);
  const hives = apiary?.apiary?.hives || [];

  const linkSel = h("select", { name: "link_type" },
    [["farm", "Whole farm (shared out)"], ["species", "A species"], ["location", "A shed / pond / tank"], ["animal", "One animal"], ["batch", "One batch / flock / lot"], ["plot", "A crop plot"], ["hive", "One beehive"], ["apiary", "The apiary (all hives)"]].map(([v, l]) => h("option", { value: v }, l)));
  const drawTarget = () => {
    clear(linkTarget);
    const t = linkSel.value;
    let opts = null;
    if (t === "species") opts = enabledSpecies().map((s) => [s.id, `${s.icon} ${s.name}`]);
    if (t === "location") opts = state.locations.map((l) => [l.id, `${l.code} ${l.name !== l.code ? l.name : ""}`]);
    if (t === "animal") opts = animals.map((a) => [a.id, `${species(a.species_id).icon} ${nameAndCode(a)}`]);
    if (t === "batch") opts = batches.map((b) => [b.id, `${species(b.species_id).icon} ${nameAndCode(b)}`]);
    if (t === "plot") opts = plots.map((p) => [p.id, `${p.icon} ${(p.name !== p.code && p.name) || p.crop_name} · ${p.code}`]);
    if (t === "hive") opts = hives.map((x) => [x.id, `🐝 ${nameAndCode(x)}`]);
    if (opts) linkTarget.append(field("link_id", "Which one", { options: opts.length ? opts : [["", "— none yet —"]], value: preset.link_id }));
  };
  linkSel.addEventListener("change", drawTarget);
  if (preset.link_type) linkSel.value = preset.link_type;

  const draw = () => {
    clear(tabs).append(...kinds.map(([v, l]) => h("button", { type: "button", class: kind === v ? "on" : "", onclick: () => { kind = v; draw(); } }, l)));
    clear(catWrap).append(field("category", "Category", { options: moneyFor(kind, preset.species, preset.sex).map((x) => [x, label(x)]) }));
    const cat = catWrap.querySelector("[name=category]");
    const drawStock = () => {
      clear(stockWrap);
      if (kind !== "income" || !fromStock(cat.value)) return;
      const from = field("stock_key", "Taken from", { options: stockOptions(stock, cat.value), value: "" });
      stockWrap.append(h("div", { class: "two" }, from, field("stock_qty", `How much was sold (${cat.value === "eggs" ? "eggs" : cat.value === "milk" ? "litres" : "kg"})`, { picks: cat.value === "eggs" ? "eggs" : "litres", inputmode: "decimal" })),
        h("p", { class: "hint" }, "It comes out of your stock, so the website can't sell it again."));
    };
    cat.addEventListener("change", drawStock);
    drawStock();
    clear(lifeWrap).append(kind === "setup" ? field("useful_life_years", "How many years will it last? (optional)", { picks: "years", type: "number", min: 1, max: 50,
      hint: "Used to spread the cost over its life (depreciation), so yearly profit is fair. Leave empty to skip." }) : h("span"));
  };
  draw();
  drawTarget();

  const form = h("form", { class: "form" }, tabs,
    h("div", { class: "two" }, catWrap, field("amount", `Amount (${c})`, { picks: "money", required: true, inputmode: "decimal", placeholder: "0" })),
    h("div", { class: "two" }, field("date", "Date", { type: "date", value: today(), max: today(), required: true }), preset.link_id ? h("label", null, "For", h("b", { style: { display: "block", padding: "9px 0" } }, preset.name), h("span", { hidden: true }, linkSel, linkTarget)) : h("label", null, "For", linkSel)),
    preset.link_id ? null : linkTarget, stockWrap,
    field("description", "Description", { picks: "money_for", placeholder: "e.g. 10 bags cattle feed, cow shed roof, milk to dairy" }),
    lifeWrap, err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Save")));
  const m = modal({ title: "Add money entry", icon: "💸", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    try {
      const amount = toMinor(d.amount, c);
      if (!amount) throw new Error("Enter an amount more than zero");
      if (d.link_type !== "farm" && !d.link_id) throw new Error("Choose which one this is for");
      const body = { kind, category: d.category, amount_minor: amount, date: d.date, description: d.description, link_type: d.link_type, link_id: d.link_type === "farm" ? "" : d.link_id };
      if (kind === "setup" && d.useful_life_years) body.useful_life_years = Number(d.useful_life_years);
      if (kind === "income" && fromStock(d.category)) {
        body.stock_key = d.stock_key || "";
        body.stock_qty = Number(String(d.stock_qty || "0").replace(",", "."));
        if (Number.isNaN(body.stock_qty)) throw new Error("How much was sold must be a number");
      }
      const res = await busy(form.querySelector("button.primary"), () => postQueued(farmPath("/money"), body));
      m.close();
      toast(res.queued ? "📴 Saved on this device; will send when online" : `${KIND_ICON[kind]} Saved ${money(amount, c)}`);
      if (!res.queued) rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}

// cropLabel names a crop row in the profit report ("crop:tomato", "crop:custom:Taro").
function cropLabel(key) {
  const id = key.slice(5);
  if (id === "fallow") return { icon: "🟫", name: "Fallow land" };
  if (id.startsWith("custom:")) return { icon: "🌱", name: id.slice(7) + " (crop)" };
  const c = (state.meta.crops || []).find((x) => x.id === id);
  return c ? { icon: c.icon, name: c.name + " (crop)" } : { icon: "🌱", name: id };
}
