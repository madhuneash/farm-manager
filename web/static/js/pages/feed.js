// Feed suggestions: brands that suit each kind of animal, with prices from sellers near the farm and buyers'
// ratings, found by the weekly check. The farmer chooses one, or adds it to the stock list.

import { api } from "../api.js";
import { h, money, toast, fmtDate, confirmBox, busy } from "../ui.js";
import { farmPath, species, isManager } from "../state.js";
import { rerender } from "../app.js";
import { amount } from "./stock.js";

const SELLER = { local_dealer: "🏪 Local dealer", cooperative: "🤝 Cooperative", government: "🏛️ Government outlet", online: "🛒 Online shop", brand: "🏷️ Brand" };

export async function feedSuggestions(el) {
  const res = await api.get(farmPath("/feed")).catch(() => null);
  if (!res) return;
  const cur = res.currency;
  const last = res.last_check;
  const running = last && last.status === "running";
  const need = Object.fromEntries(res.needs.map((n) => [n.species_id, n]));

  const head = h("div", { class: "row between" },
    h("h2", { style: { margin: 0 } }, "🏷️ Feed prices near you"),
    isManager() && res.can_check ? h("button", { class: "btn small", disabled: running, onclick: (e) => check(e.target) }, running ? "⏳ Checking…" : "🔄 Check prices now") : null);
  const about = h("p", { class: "muted small" },
    "Suggestions, not advice: your local agent looks up feeds that suit your animals, what sellers near you ask for them, and what buyers say. ",
    "Every link is opened to check it names the feed; a price that isn't on the page says so. Prices change: confirm with the seller before you buy.",
    res.scheduled ? ` Checked every week at ${res.check_at}.` : "");
  const status = last
    ? h("p", { class: "small" }, running ? "⏳ Checking now… this can take a while on a local model. You can leave this page." :
      last.status === "failed" ? `⚠️ The last check failed (${fmtDate(last.started_at.slice(0, 10))}): ${last.error}` :
        `Last checked ${fmtDate(last.started_at.slice(0, 10))}. ${last.summary}`)
    : h("p", { class: "small faint" }, res.can_check ? "Not checked yet." : "Price checks need a local agent or an AI key on this server: see docs/AGENT.md.");

  // One group per kind of animal; an offer for several animals shows under each.
  const groups = {};
  for (const o of res.offers) for (const sp of (o.species.length ? o.species : ["other"])) (groups[sp] ||= []).push(o);
  const sections = Object.keys(groups).sort().map((sp) => {
    const s = species(sp);
    const n = need[sp];
    return h("div", { style: { marginTop: "14px" } },
      h("h3", { style: { margin: "0 0 4px" } }, s ? `${s.icon} ${s.name}` : "Other"),
      n && n.kg_per_day ? h("p", { class: "faint small", style: { margin: "0 0 8px" } },
        `${n.head} head${n.groups.length ? " (" + n.groups.join(", ") + ")" : ""} · about ${n.kg_per_day} kg of bought feed a day${n.logged ? " (from your feed use)" : " (typical amount: log your feed use for your own figure)"}`) : null,
      h("div", { class: "grid cols-3" }, groups[sp].map((o) => offerCard(o, cur, n))));
  });
  // Feeds that run out within a few days, with what to buy and where.
  const low = res.running_out.length ? h("div", { class: "rem alert", style: { display: "block", margin: "10px 0" } },
    h("b", null, "🛒 Buy soon"),
    res.running_out.map((r) => h("div", { style: { marginTop: "6px" } },
      h("div", { style: { fontWeight: 700 } }, r.headline),
      h("div", { class: "small" }, `${amount(r, r.on_hand)} left, using about ${amount(r, r.avg_daily_use)} a day`),
      r.suggestion ? h("div", { class: "small" }, "👉 ", r.suggestion) : h("div", { class: "small faint" }, running ? "Looking for where to buy it…" : "No suggestion yet: press Check prices now.")))) : null;
  el.append(h("div", { class: "card", style: { marginTop: "16px" } }, head, low, about, status,
    sections.length ? sections : (last && last.status === "done" ? h("p", { class: "faint" }, "Nothing credible found in the last check.") : null)));
  el.append(shopsCard());
}

// shopsCard lists feed shops near the farm from Google Maps, loaded when asked (each look is a paid search past
// Google's free allowance, and Google's terms don't allow keeping a copy).
function shopsCard() {
  const body = h("div");
  const btn = h("button", { class: "btn small", onclick: () => load() }, "📍 Show feed shops near me");
  async function load() {
    btn.disabled = true;
    body.replaceChildren(h("p", { class: "small faint" }, "Looking on Google Maps…"));
    try {
      const r = await api.get(farmPath("/feed/shops"));
      btn.remove();
      if (!r.available) {
        body.replaceChildren(h("p", { class: "small" }, "Shop lists come from Google Maps and need a Google Maps key on your laptop: see docs/GOOGLE-MAPS.md."));
        return;
      }
      if (!r.shops.length) {
        body.replaceChildren(h("p", { class: "small faint" }, `Google Maps lists no feed shops within about ${r.radius_km} km.`));
        return;
      }
      body.replaceChildren(
        h("div", { class: "grid cols-2" }, r.shops.map((sh) => h("div", { class: "card" },
          h("div", { class: "row between" }, h("b", null, sh.name), sh.closed ? h("span", { class: "pill sick" }, "Closed") : null),
          h("div", { class: "small" }, [sh.rating ? `⭐ ${sh.rating.toFixed(1)} (${sh.reviews} reviews)` : "No ratings yet",
            sh.distance_km ? `about ${sh.distance_km} km away` : null, sh.for.length ? "for " + sh.for.map((id) => species(id)?.name || id).join(", ").toLowerCase() : null].filter(Boolean).join(" · ")),
          sh.address ? h("div", { class: "small faint" }, sh.address) : null,
          sh.phone ? h("div", { class: "small" }, "📞 ", h("a", { href: "tel:" + sh.phone.replace(/[^\d+]/g, "") }, sh.phone)) : null,
          (sh.said || []).length ? h("details", { class: "small" }, h("summary", null, "💬 What customers say"),
            sh.said.map((x) => h("p", { class: "muted" }, "⭐".repeat(x.rating || 0), " “", x.text, "” ", h("span", { class: "faint" }, x.when)))) : null,
          sh.maps_url ? h("a", { class: "small", href: sh.maps_url, target: "_blank", rel: "noopener noreferrer" }, "Open in Google Maps") : null))),
        h("p", { class: "faint small" }, r.attribution, ". Ratings are for the shop, not a feed. The weekly price check asks your agent what these shops stock."));
    } catch (e) {
      btn.disabled = false;
      body.replaceChildren(h("p", { class: "small neg" }, e.message));
    }
  }
  return h("div", { class: "card", style: { marginTop: "16px" } },
    h("div", { class: "row between" }, h("h2", { style: { margin: 0 } }, "📍 Feed shops near you"), btn),
    h("p", { class: "muted small" }, "Shops on Google Maps around your farm, with their ratings, phone numbers and what customers say."), body);
}

function offerCard(o, cur, n) {
  const perKg = o.per_kg_minor ? money(o.per_kg_minor, cur) + "/kg" : null;
  const monthly = o.per_kg_minor && n && n.kg_per_day && o.species.length === 1 ? money(Math.round(o.per_kg_minor * n.kg_per_day * 30), cur) : null;
  const change = o.prev_price_minor && o.prev_price_minor !== o.price_minor
    ? h("span", { class: o.price_minor < o.prev_price_minor ? "pos" : "neg" }, ` ${o.price_minor < o.prev_price_minor ? "▼" : "▲"} was ${money(o.prev_price_minor, cur)}`) : null;
  const stars = o.rating ? `⭐ ${o.rating.toFixed(1)}${o.reviews ? ` (${o.reviews} reviews)` : ""}` : "No ratings shown";
  return h("div", { class: "card", style: { borderColor: o.chosen_at ? "var(--primary)" : undefined } },
    h("div", { class: "row between" }, h("b", null, [o.brand, o.product].filter(Boolean).join(" · ")),
      o.chosen_at ? h("span", { class: "pill active" }, "⭐ Chosen") : o.pick ? h("span", { class: "pill" }, "👍 Best pick") : null),
    h("div", { class: "faint small" }, [o.pack, o.kind !== "other" ? o.kind : null].filter(Boolean).join(" · ")),
    h("div", { style: { fontSize: "1.4rem", fontWeight: 800, margin: "6px 0 2px" } }, o.price_minor ? money(o.price_minor, cur) : "Price not given", change),
    h("div", { class: "small" }, [perKg, monthly ? `about ${monthly} a month` : null].filter(Boolean).join(" · ")),
    o.price_minor && !o.price_seen ? h("div", { class: "small neg" }, "Price not confirmed on the page: ask the seller.") : null,
    h("p", { class: "small", style: { margin: "6px 0 2px" } }, [SELLER[o.seller_type], o.seller, o.place, o.distance_km ? `about ${Math.round(o.distance_km)} km away` : null].filter(Boolean).join(" · ")),
    o.contact ? h("div", { class: "small" }, "📞 ", /\d{8}/.test(o.contact.replace(/[^\d]/g, "")) ? h("a", { href: "tel:" + o.contact.replace(/[^\d+]/g, "") }, o.contact) : o.contact) : null,
    o.ingredients || o.nutrition ? h("details", { class: "small", style: { margin: "4px 0" } }, h("summary", null, "🧾 What's in it"),
      o.ingredients ? h("div", null, h("b", null, "Ingredients: "), o.ingredients) : null,
      o.nutrition ? h("div", null, h("b", null, "Analysis: "), o.nutrition) : null) : h("div", { class: "faint small" }, "Ingredients not listed on the seller's page"),
    h("div", { class: "small" }, stars),
    o.review_summary ? h("p", { class: "muted small" }, "“", o.review_summary, "”") : null,
    o.why ? h("p", { class: "small" }, "✅ ", o.why) : null,
    h("div", { class: "faint small" }, o.price_on ? `Price seen ${fmtDate(o.price_on)} · ` : "", ...o.sources.map((s, i) => [i ? ", " : "", h("a", { href: s.url, target: "_blank", rel: "noopener noreferrer" }, s.title || "source")])),
    isManager() ? h("div", { class: "actions" },
      h("button", { class: "btn small" + (o.chosen_at ? "" : " primary"), onclick: (e) => choose(e.target, o, !o.chosen_at) }, o.chosen_at ? "Unchoose" : "⭐ Choose"),
      h("button", { class: "btn small", onclick: (e) => toStock(e.target, o) }, "＋ Add to my stock"),
      h("button", { class: "btn ghost small", title: "Hide this suggestion", onclick: () => dismiss(o) }, "✕")) : null);
}

async function check(btn) {
  try {
    await busy(btn, () => api.post(farmPath("/feed/check"), {}));
    toast("⏳ Checking feed prices… this can take a while");
    rerender();
  } catch (ex) { toast(ex.message, "error"); }
}

async function choose(btn, o, chosen) {
  try {
    await busy(btn, () => api.post(farmPath("/feed/choose"), { key: o.key, chosen }));
    rerender();
  } catch (ex) { toast(ex.message, "error"); }
}

async function toStock(btn, o) {
  try {
    const it = await busy(btn, () => api.post(farmPath("/feed/to-stock"), { key: o.key }));
    toast(`🌾 ${it.name} added to your stock. Record what you buy with ➕ Bought.`);
    rerender();
  } catch (ex) { toast(ex.message, "error"); }
}

async function dismiss(o) {
  if (!(await confirmBox("Hide this suggestion?", "It comes back if a later check finds a different price.", "Hide"))) return;
  try {
    await api.post(farmPath("/feed/dismiss"), { key: o.key });
    rerender();
  } catch (ex) { toast(ex.message, "error"); }
}
