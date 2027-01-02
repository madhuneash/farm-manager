// The farm's shop: products, cart with 20-minute holds, orders and origin pages.

import { account } from "./me.js";
import { BASE, h, api, Problem, setCurrency, money, day, when, toast, dialog, busy, form, input } from "./lib.js";
import { checkout, signIn, askPassword } from "./checkout.js";
import { loadWords, picker } from "./words.js";
import { chatButton, forgetChat } from "./chat.js";

export const S = { shop: null, me: null, cart: { items: [], total: 0, due_now: 0 }, skew: 0 };
const main = document.getElementById("main");
const glyph = (d) => { const s = h("span", { class: "glyph", "aria-hidden": "true" }); s.innerHTML = `<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${d}</svg>`; return s; };
const G = { box: '<path d="M3 8l9-5 9 5v8l-9 5-9-5zM3 8l9 5 9-5M12 13v8"/>', me: '<circle cx="12" cy="8" r="4"/><path d="M4 21c0-4 4-6 8-6s8 2 8 6"/>', cart: '<path d="M3 4h2l2.5 11h10L20 7H6"/><circle cx="9" cy="20" r="1.4"/><circle cx="16" cy="20" r="1.4"/>' };
const ICONS = { produce: "🥕", field: "🌾", dairy: "🥛", eggs: "🥚", poultry: "🐔", meat: "🍗", ornamental: "🐠", fish: "🐟", puppies: "🐕", livestock: "🐐", honey: "🍯", plants: "🪴", compost: "🪱", bundle: "🧺", other: "🛍️" };
const catName = (id) => S.shop.categories.find((c) => c.id === id)?.name || "";
export const isLive = (id) => !!S.shop.categories.find((c) => c.id === id)?.live;
const now = () => Date.now() + S.skew;

// ---------- Moving between pages ----------

export function go(path) { history.pushState(null, "", BASE + path); draw(true); }
document.addEventListener("click", (e) => {
  const a = e.target.closest("a[href^='/']");
  if (!a || a.target || a.hasAttribute("download") || e.ctrlKey || e.metaKey || e.shiftKey || !a.getAttribute("href").startsWith(BASE + "/")) return;
  const to = a.getAttribute("href").slice(BASE.length);
  if (/^\/(api|auth)\//.test(to)) return;
  e.preventDefault();
  go(to);
});
addEventListener("popstate", () => draw(true));

let turn = 0, live = null;
export async function draw(moved) {
  const mine = ++turn, [, page = "", arg = ""] = location.pathname.slice(BASE.length).split("/"), q = new URLSearchParams(location.search);
  live = null;
  const view = { "": home, p: product, cart, orders, order, trace, about, account, reset, unsubscribe }[page] || missing;
  let out;
  try { out = await view(decodeURIComponent(arg), q); } catch (ex) {
    if (!(ex instanceof Problem)) throw ex;
    out = ex.code === "sign_in" ? h("div", { class: "card stack" }, h("h1", null, "Sign in to see this"), h("div", null, h("button", { class: "btn go", onclick: () => signIn(() => draw()) }, "Sign in")))
      : h("p", { class: "wait" }, ex.status === 404 ? "We couldn't find that page." : ex.message);
  }
  if (mine !== turn) return;
  main.replaceChildren(...[out].flat());
  document.title = (main.querySelector("h1")?.textContent || S.shop.name) + (page ? " · " + S.shop.name : "");
  if (moved) { scrollTo(0, 0); main.focus({ preventScroll: true }); }
  tick();
}
const missing = () => h("p", { class: "wait" }, "We couldn't find that page.");

export function setCart(c) { S.cart = c; S.skew = c.now_ms - Date.now(); header(); }
export async function setMe(me) { S.me = me; setCart(await api("GET", "/cart")); }

function header() {
  const n = S.cart.items.filter((i) => !i.expired && !i.gone).reduce((a, i) => a + i.qty, 0);
  document.getElementById("top").replaceChildren(h("div", { class: "bar" },
    h("a", { class: "brand", href: "/" }, h("span", { class: "ico", "aria-hidden": "true" }, "🌱"), h("span", null, S.shop.name)),
    S.me ? h("a", { class: "link", href: "/orders" }, glyph(G.box), h("span", { class: "word" }, "My orders")) : null,
    h("button", { class: "link", onclick: () => S.me ? go("/account") : signIn(() => draw()) }, glyph(G.me), h("span", { class: "word" }, S.me ? S.me.name.split(" ")[0] || "Account" : "Sign in")),
    h("a", { class: "link", href: "/cart" }, glyph(G.cart), h("span", { class: "word" }, "Cart"), h("span", { class: "count", "aria-label": `${n} items` }, n))));
}

function footer() {
  const s = S.shop;
  document.getElementById("foot").replaceChildren(h("div", null,
    h("div", null, h("strong", null, s.name), s.address ? h("p", { class: "pre" }, s.address) : null),
    h("div", null, s.phone ? h("p", null, "Phone ", h("a", { href: "tel:" + s.phone }, s.phone)) : null, s.email ? h("p", null, h("a", { href: "mailto:" + s.email }, s.email)) : null, s.food_licence ? h("p", null, `${s.country === "IN" ? "FSSAI" : "Food business"} ${s.food_licence}`) : null, s.dog_breeder_reg ? h("p", null, "Dog breeder registration " + s.dog_breeder_reg) : null),
    h("div", null, h("a", { href: "/about" }, "Delivery, refunds and animal care"), picker(h, "language"))));
}

// ---------- Products ----------

export const pic = (p, small) => h("div", { class: "pic" }, p.photos.length ? h("img", { src: "/api/photos/" + p.photos[0], alt: small ? "" : p.title, loading: "lazy" }) : h("span", { "aria-hidden": "true" }, p.icon || ICONS[p.category] || "🌾"));

function stockLine(p) {
  if (p.available > 0) return h("p", { class: "small stock-ok" }, p.preorder_on ? (p.available > 100 ? "Open for pre-order" : `${p.available} left to pre-order`) : `${p.available} in stock`);
  if (p.sold) return h("p", { class: "small stock-no" }, "Sold");
  return h("p", { class: "small stock-no" }, p.reserved ? "Reserved" : "Out of stock", p.awaiting_payment > 0 ? h("span", { class: "badge sun", style: "margin-left:8px" }, `${p.awaiting_payment} awaiting payment`) : null);
}

// How a price reads: for a unit, or for a kg with about what one comes to.
export const kg = (g) => g < 1000 ? g + " g" : +(g / 1000).toFixed(2) + " kg";
export const liveItem = (p) => isLive(p.category) || p.category === "fish" && p.purpose === "breeding";
const perKg = (p) => isLive(p.category) || p.category === "fish" ? " / kg live weight" : " / kg";
const one = (p) => p.unit_label === "each" ? "each" : p.unit_label;
export const priceLine = (p, small) => [h("p", null, h("span", { class: "price num" }, money(p.rate || p.price)), h("span", { class: "soft" + (small ? " small" : "") }, p.rate ? perKg(p) : " / " + p.unit_label)),
  p.rate ? h("p", { class: "small soft" }, `About ${kg(p.unit_g)}, ${money(p.price)} ${one(p)}`) : null];
const FOR = { meat: "For meat", breeding: "For breeding", grow: "To grow out" };
const forWhat = (p) => p.purpose ? (p.category === "eggs" ? "For hatching" : FOR[p.purpose]) : p.grow_out ? FOR.grow : "";
const tags = (p) => [p.stage, forWhat(p)].filter(Boolean).map((x) => h("span", { class: "badge" }, x));
export const weighed = (i) => i.rate_minor ? `${i.weighed_g ? kg(i.weighed_g) + " weighed" : "about " + kg(i.unit_g * i.qty)}${i.qty > 1 ? " in total," : ""} at ${money(i.rate_minor)} a kg` : "";
// What one of an ordered item is, and its weight. "each" says nothing beside a weight.
export const sized = (i) => [i.rate_minor && i.unit_label === "each" ? "" : i.unit_label, weighed(i)].filter(Boolean).join(", ");

export async function add(p, qty, btn) {
  await busy(btn, async () => {
    try {
      setCart(await api("POST", "/cart", { listing_id: p.id, qty }));
      toast(`${p.title} is in your cart, held for ${S.shop.hold_minutes} minutes`);
      draw();
    } catch (ex) {
      toast(ex.message, true);
      if (ex.code === "stock") draw();
    }
  });
}

const productCard = (p) => h("article", { class: "card product" + (p.available ? "" : " out") }, h("a", { href: "/p/" + p.slug, tabindex: "-1", "aria-hidden": "true" }, pic(p, true)),
  h("div", { class: "body" }, h("div", { class: "tags" }, h("span", { class: "badge" }, catName(p.category)), p.preorder_on ? h("span", { class: "badge sun" }, "Pre-order") : null, tags(p)),
    h("h3", null, h("a", { href: "/p/" + p.slug }, p.title)), priceLine(p, true), stockLine(p),
    p.available ? h("button", { class: "btn go", "aria-label": "Add " + p.title + " to cart", onclick: (e) => add(p, 1, e.currentTarget) }, "Add to cart") : h("a", { class: "btn", href: "/p/" + p.slug }, p.reserved || p.sold ? "See details" : "Tell me when it's back")));

async function home(_, q) {
  let list = await api("GET", "/products"), cat = q.get("c") || "", use = q.get("for") || "", find = q.get("q") || "";
  const grid = h("div", { class: "grid" }), none = h("p", { class: "wait" });
  const chips = h("div", { class: "chips scroll", role: "group", "aria-label": "Kinds of product" });
  const useOf = (p) => p.category === "eggs" ? "" : p.purpose || (p.grow_out ? "grow" : "");
  const show = () => {
    const words = find.toLowerCase().split(/\s+/).filter(Boolean);
    const hits = list.filter((p) => (!cat || p.category === cat) && (!use || useOf(p) === use) && words.every((w) => `${p.title} ${p.description} ${catName(p.category)} ${p.stage || ""} ${forWhat(p)}`.toLowerCase().includes(w)));
    grid.replaceChildren(...hits.map(productCard));
    none.textContent = hits.length ? "" : list.length ? "Nothing matches. Try another word or kind." : "Nothing is for sale right now. Please look again soon.";
    none.hidden = !!hits.length;
    const kinds = S.shop.categories.filter((c) => list.some((p) => p.category === c.id));
    chips.replaceChildren(...[{ id: "", name: "Everything" }, ...kinds].map((c) => h("button", { class: "chip", "aria-pressed": String(c.id === cat), onclick: () => { cat = c.id; keep(); } }, c.id ? ICONS[c.id] + " " : "", c.name)),
      ...Object.entries(FOR).filter(([k]) => list.some((p) => useOf(p) === k)).map(([k, n]) => h("button", { class: "chip", "aria-pressed": String(k === use), onclick: () => { use = use === k ? "" : k; keep(); } }, n)));
  };
  const keep = () => { const p = new URLSearchParams(); if (cat) p.set("c", cat); if (use) p.set("for", use); if (find) p.set("q", find); history.replaceState(null, "", BASE + "/" + (p.size ? "?" + p : "")); show(); };
  show();
  live = async () => { const fresh = await api("GET", "/products"); if (JSON.stringify(fresh) !== JSON.stringify(list)) { list = fresh; show(); } };
  return [h("section", { class: "hero" }, h("div", null, h("h1", null, S.shop.tagline || "Fresh from our farm to your home"), S.shop.about ? h("p", { class: "pre" }, S.shop.about) : null,
    h("div", { class: "promise" }, h("span", null, "✓ Live stock from our farm records"), h("span", null, "✓ See where everything comes from"))), h("div", { class: "art", "aria-hidden": "true" }, "🐄🥕", h("br"), "🥚🐠")),
  h("div", { class: "tools" }, h("input", { type: "search", placeholder: "Search the shop", "aria-label": "Search the shop", value: find, oninput: (e) => { find = e.target.value; keep(); } }), chips), grid, none];
}

async function product(slug) {
  const p = await api("GET", "/products/" + encodeURIComponent(slug));
  const big = pic(p), most = Math.max(1, Math.min(p.available, p.max_per_cart));
  let n = 1;
  const out = h("output", null, 1), less = h("button", { type: "button", "aria-label": "One fewer", disabled: true, onclick: () => set(n - 1) }, "−"), more = h("button", { type: "button", "aria-label": "One more", disabled: most < 2, onclick: () => set(n + 1) }, "+");
  const set = (v) => { n = Math.max(1, Math.min(most, v)); out.textContent = n; less.disabled = n <= 1; more.disabled = n >= most; };
  const thumbs = p.photos.length > 1 ? h("div", { class: "thumbs" }, p.photos.map((id, i) => h("button", { "aria-label": `Photo ${i + 1}`, "aria-pressed": String(!i), onclick: (e) => { big.firstChild.src = BASE + "/api/photos/" + id; for (const b of thumbs.children) b.setAttribute("aria-pressed", String(b === e.currentTarget)); } }, h("img", { src: "/api/photos/" + id, alt: "" })))) : null;
  const seen = JSON.stringify([p.available, p.awaiting_payment, p.price]);
  live = async () => { const f = await api("GET", "/products/" + encodeURIComponent(slug)); if (JSON.stringify([f.available, f.awaiting_payment, f.price]) !== seen && !main.contains(document.activeElement?.closest("form"))) draw(); };
  const policy = p.category === "ornamental" ? S.shop.live_fish_policy : liveItem(p) ? S.shop.live_animal_policy : "";
  return [h("p", { style: "margin-bottom:14px" }, h("a", { href: "/?c=" + p.category }, "← " + catName(p.category))),
    h("div", { class: "detail" + (p.available ? "" : " out") }, h("div", null, big, thumbs, p.credits?.length ? h("p", { class: "small" }, "Sample picture. " + p.credits.join(" · ")) : null), h("div", { class: "stack" },
      h("div", { class: "tags" }, h("span", { class: "badge" }, catName(p.category)), p.preorder_on ? h("span", { class: "badge sun" }, "Pre-order · around " + day(p.preorder_on)) : null, tags(p)),
      h("h1", null, p.title), priceLine(p), p.rate ? h("p", { class: "small" }, "We weigh it before it leaves. You pay for the real weight, so the price can change a little.") : null,
      p.deposit ? h("p", { class: "small" }, `Pay ${money(p.deposit)} now to reserve, and the rest when you collect.`) : null, stockLine(p), p.use_by ? h("p", { class: "small soft" }, "Best before " + day(p.use_by) + ", or later") : null,
      p.available ? h("div", { class: "row" }, most > 1 ? h("div", { class: "qty", role: "group", "aria-label": "How many" }, less, out, more) : null, h("button", { class: "btn go", style: "flex:1", onclick: (e) => add(p, n, e.currentTarget) }, "Add to cart"))
        : p.reserved || p.sold ? null : h("div", { class: "card" }, form([h("h3", null, "Email me when it's back"), input("email", "Your email", { type: "email", required: true, autocomplete: "email", value: S.me?.email || "", "data-say": "Enter a valid email address" })], "Email me", async (f, el) => {
          await api("POST", "/wait", { listing_id: p.id, email: f.email });
          el.replaceChildren(h("p", null, "✓ We'll send one email when it's back in stock."));
        })),
      p.description ? h("p", { class: "pre" }, p.description) : null,
      p.facts?.length ? h("section", null, h("h2", { style: "margin-bottom:8px" }, "From our farm records"), h("dl", { class: "facts" }, p.facts.map((f) => h("div", null, h("dt", null, f.label), h("dd", null, f.value))))) : null,
      p.nutrition ? h("section", null, h("h2", { style: "margin-bottom:8px" }, "Nutrition in 100 g"), h("dl", { class: "facts" }, p.nutrition.facts.map((f) => h("div", null, h("dt", null, f.label), h("dd", null, f.value)))),
        h("p", { class: "small soft", style: "margin-top:8px" }, `Typical figures for "${p.nutrition.food}" from USDA FoodData Central. This farm's food was not tested.`)) : null,
      p.care ? h("section", null, h("h2", null, "Care"), h("p", { class: "pre" }, p.care)) : null, policy ? h("section", null, h("h2", null, "Good to know"), h("p", { class: "pre soft" }, policy)) : null))];
}

// ---------- Cart ----------

const left = (i) => Math.max(0, i.expires_ms - now());
const clock = (ms) => { const s = Math.ceil(ms / 1000); return `${String(Math.floor(s / 60)).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}`; };

export async function change(method, path, body, btn) {
  try { await busy(btn, async () => setCart(await api(method, "/cart/" + path, body))); draw(); return true; } catch (ex) { toast(ex.message, true); setCart(await api("GET", "/cart")); draw(); return false; }
}

function cartItem(i) {
  const p = i.product, late = i.expired || i.gone, btn = (text, cls, fn) => h("button", { class: "btn " + cls, onclick: (e) => fn(e.currentTarget) }, text);
  return h("article", { class: "card item" + (late ? " late" : "") }, pic(p, true), h("div", { class: "info" },
    h("div", { class: "row between" }, h("h3", null, h("a", { href: "/p/" + p.slug, style: "color:inherit" }, p.title)), h("span", { class: "price num" }, money(p.price * i.qty))),
    h("p", { class: "small soft" }, p.rate ? `About ${kg(p.unit_g * i.qty)}${i.qty > 1 ? " in total," : ""} at ${money(p.rate)} a kg` : `${money(p.price)} / ${p.unit_label}`, p.deposit ? ` · ${money(p.deposit * i.qty)} now to reserve` : ""),
    i.gone ? h("p", { class: "keep" }, h("span", { class: "badge bad" }, "No longer for sale")) : i.expired ? h("p", { class: "keep" }, h("span", { class: "badge bad" }, "Expired — reservation released"))
      : h("p", { class: "small" }, "Held for you ", h("span", { class: "timer", "data-ends": i.expires_ms }, clock(left(i)))),
    h("div", { class: "row keep" },
      late ? h("span", { class: "soft" }, "Quantity " + i.qty) : h("div", { class: "qty", role: "group", "aria-label": "How many " + p.title }, h("button", { "aria-label": "One fewer", disabled: i.qty <= 1, onclick: (e) => change("PUT", i.id, { qty: i.qty - 1 }, e.currentTarget) }, "−"), h("output", null, i.qty),
        h("button", { "aria-label": "One more", disabled: i.qty >= p.max_per_cart || p.available < 1, onclick: (e) => change("PUT", i.id, { qty: i.qty + 1 }, e.currentTarget) }, "+")),
      i.expired && !i.gone ? btn("Re-add to cart", "go", (b) => change("POST", i.id + "/readd", null, b).then((ok) => ok && toast(`${p.title} is held for another ${S.shop.hold_minutes} minutes`))) : null, btn("Remove", "", (b) => change("DELETE", i.id, null, b)))));
}

async function cart(_, q) {
  setCart(await api("GET", "/cart"));
  const c = S.cart, came = q.get("signin");
  if (came) {
    history.replaceState(null, "", BASE + "/cart");
    if (came === "ok") { if (c.items.length) setTimeout(checkout); else toast("You're signed in"); } else toast(came === "cancelled" ? "Sign-in was cancelled" : "That sign-in didn't work. Please try again.", true);
  }
  if (!c.items.length) return h("div", { class: "wait stack" }, h("h1", null, "Your cart is empty"), h("p", null, h("a", { class: "btn go", href: "/" }, "See what's fresh")));
  return [h("h1", { style: "margin-bottom:16px" }, "Your cart"), h("div", { class: "cart" }, h("div", { class: "stack" }, c.items.map(cartItem)),
    h("aside", { class: "card stack" }, h("div", { class: "sum" }, h("div", null, h("span", null, "Items"), h("span", { class: "num" }, money(c.total))), c.due_now !== c.total ? h("div", null, h("span", null, "To pay when you collect"), h("span", { class: "num" }, money(c.total - c.due_now))) : null,
      h("div", { class: "total" }, h("span", null, "To pay now"), h("span", { class: "num" }, money(c.due_now)))), h("p", { class: "small soft" }, c.items.some((i) => i.product.rate) ? "What is sold by weight is weighed before it leaves. You then pay the rest, or get the difference back. " : "", "Delivery, if any, is added at checkout."), h("button", { class: "btn go wide", onclick: (e) => busy(e.currentTarget, checkout) }, "Checkout")))];
}

// Every second: move the countdowns; when one ends, ask the shop how things stand.
let asked = 0;
function tick() {
  for (const el of document.querySelectorAll("[data-ends]")) {
    const ms = Number(el.dataset.ends) - now();
    el.textContent = clock(Math.max(0, ms));
    el.classList.toggle("soon", ms < 120000);
  }
  if (S.cart.items.some((i) => !i.expired && left(i) <= 0) && Date.now() - asked > 1500) {
    asked = Date.now();
    api("GET", "/cart").then((c) => { setCart(c); if (location.pathname === BASE + "/cart") draw(); if (c.items.some((i) => i.expired)) toast("An item in your cart ran out of time. You can add it again.", true); }, () => {});
  }
}

// ---------- Orders ----------

const FLOW = { delivery: ["paid", "preparing", "packed", "out_for_delivery", "delivered"], pickup: ["paid", "preparing", "packed", "delivered"] };
const stepName = (o, s) => ({ awaiting_payment: "Order placed", paid: "Payment confirmed", preparing: o.live ? "Preparing and health check" : "Preparing", packed: o.mode === "pickup" ? "Packed, ready for pickup" : "Packed", out_for_delivery: "Out for delivery", delivered: o.mode === "pickup" ? "Collected" : "Delivered", cancelled: "Cancelled", refunded: "Refunded" }[s]);

// sent shows how an order travels: the company, its number to copy, and its own tracking page.
const sent = (o) => !(o.courier || o.tracking || o.bill_no) ? null : h("div", { class: "sent" }, o.courier ? h("div", null, "Sent with ", h("b", null, o.courier)) : null,
  o.tracking ? h("div", { class: "row" }, h("span", null, "Tracking number ", h("b", { class: "num" }, o.tracking)), h("button", { class: "btn small", type: "button", onclick: async () => { try { await navigator.clipboard.writeText(o.tracking); toast("Number copied"); } catch { toast("Press and hold the number to copy it", true); } } }, "Copy")) : null,
  o.bill_no ? h("div", null, "Bill number ", h("b", { class: "num" }, o.bill_no)) : null,
  o.track_url ? h("div", null, h("a", { class: "btn go", href: o.track_url, target: "_blank", rel: "noopener noreferrer" }, "Track with " + o.courier), o.track_url.includes(encodeURIComponent(o.tracking)) ? null : h("p", { class: "soft small" }, "Enter the tracking number on their page.")) : null);
const placed = (a) => [a.line1, a.line2, `${a.city} ${a.postcode}`, a.region].filter(Boolean).flatMap((x) => [x, h("br")]);

async function orders() {
  const list = await api("GET", "/orders");
  if (!list.length) return h("div", { class: "wait stack" }, h("h1", null, "No orders yet"), h("p", null, h("a", { class: "btn go", href: "/" }, "See what's fresh")));
  return [h("h1", { style: "margin-bottom:16px" }, "My orders"), h("div", { class: "stack" }, list.map((o) => h("article", { class: "card row between" }, h("div", null, h("h3", null, h("a", { href: "/order/" + o.id }, "Order " + o.number)), h("p", { class: "soft small" }, `${when(o.created_ms)} · ${o.items.map((i) => i.title).join(", ")}`), sent(o)),
    h("div", { class: "row" }, h("span", { class: "badge" + (["cancelled", "refunded"].includes(o.status) ? " bad" : "") }, o.status_label), h("b", { class: "num" }, money(o.total_minor)), o.invoice ? h("a", { class: "btn", href: `/api/orders/${o.id}/invoice?pdf=1`, download: true }, "Invoice") : null))))];
}

// cancelling asks once more on the page itself before the order is cancelled.
function cancelling(o) {
  const box = h("div", { class: "stack" });
  const ask = () => box.replaceChildren(h("p", null, h("b", null, "Cancel this order?"), o.paid_minor ? " What you paid goes back the way you paid it." : ""),
    h("div", { class: "row" }, h("button", { class: "btn", type: "button", onclick: start }, "Keep it"), h("button", { class: "btn danger", type: "button", onclick: (e) => busy(e.currentTarget, async () => {
      try { await api("POST", `/orders/${o.id}/cancel`, {}); toast("Your order is cancelled"); draw(); } catch (ex) { toast(ex.message, true); }
    }) }, "Cancel the order")));
  const start = () => box.replaceChildren(h("button", { class: "btn", type: "button", onclick: ask }, "Cancel this order"), h("p", { class: "small soft" }, "You can cancel until the farm starts to prepare it."));
  start();
  return box;
}

async function order(id) {
  const o = await api("GET", "/orders/" + encodeURIComponent(id)), at = Object.fromEntries(o.events.filter((e) => e.kind === "status").map((e) => [e.status, e.at_ms]));
  live = async () => { const f = await api("GET", "/orders/" + encodeURIComponent(id)); if (f.status !== o.status || f.events.length !== o.events.length) draw(); };
  const ended = ["cancelled", "refunded"].includes(o.status);
  const steps = ["awaiting_payment", ...(ended ? FLOW[o.mode].filter((s) => at[s]) : FLOW[o.mode]), ...(ended ? [o.status] : [])];
  return [h("div", { class: "row between", style: "margin-bottom:16px" }, h("h1", null, "Order " + o.number), o.invoice ? h("div", { class: "row" }, h("a", { class: "btn", href: `/api/orders/${o.id}/invoice`, target: "_blank" }, "View invoice"), h("a", { class: "btn", href: `/api/orders/${o.id}/invoice?pdf=1`, download: true }, "Download PDF")) : null),
    o.test ? h("p", { class: "note", style: "border-radius:12px;margin-bottom:14px" }, "Test order. No money was taken.") : null,
    h("div", { class: "cart" }, h("div", { class: "stack" }, h("section", { class: "card" }, h("h2", { style: "margin-bottom:14px" }, "Progress"), h("ol", { class: "steps" }, steps.map((s, n) => h("li", { class: (at[s] || !ended && n < steps.indexOf(o.status) ? "done" : "") + (ended && s === o.status ? " stop" : ""), "aria-current": s === o.status ? "step" : null }, stepName(o, s), at[s] ? h("small", null, when(at[s])) : null)))),
      o.notes.length ? h("section", { class: "card stack" }, h("h2", null, "What to expect"), o.notes.map((n) => h("p", null, n))) : null,
      h("section", { class: "card" }, h("h2", null, "Items"), o.items.map((i) => h("div", { class: "row between", style: "padding:10px 0;border-top:1px solid var(--edge);margin-top:8px" }, h("span", null, `${i.qty} × ${i.title} `, h("span", { class: "soft small" }, sized(i)), i.returned_qty ? h("span", { class: "small stock-no" }, h("br"), i.returned_qty < i.qty ? `${i.returned_qty} taken back` : "Taken back") : null), h("b", { class: "num" }, money(i.line_minor)))), h("p", { class: "small", style: "margin-top:8px" }, h("a", { href: "/trace/" + o.trace_code }, "See where these came from")))),
    h("aside", { class: "card stack" }, h("div", null, h("h2", null, o.mode === "pickup" ? "Pickup" : "Delivery"), h("p", null, o.slot_on ? `${day(o.slot_on)}, ${o.slot}` : "We'll contact you to arrange a time."), sent(o)),
      h("div", null, h("h3", null, o.mode === "pickup" ? "Your details" : "Delivery address"), h("p", { class: "small" }, o.address.name || o.name, h("br"), placed(o.address), o.address.phone || o.phone)),
      o.mode === "pickup" ? null : h("div", null, h("h3", null, "Billing address"), h("p", { class: "small" }, o.billing ? [o.billing.name || o.name, h("br"), placed(o.billing)] : "Same as delivery")),
      h("div", { class: "sum" }, [["Items", o.goods_minor], o.fee_minor && ["Delivery", o.fee_minor]].filter(Boolean).map(([a, b]) => h("div", null, h("span", null, a), h("span", { class: "num" }, money(b)))), h("div", { class: "total" }, h("span", null, "Total"), h("span", { class: "num" }, money(o.total_minor))),
        [["Paid", o.paid_minor], o.owed_minor && ["Still to pay", o.owed_minor], o.over_minor && ["To be refunded", o.over_minor], o.credit_minor && ["Taken off this order", -o.credit_minor], o.refunded_minor && ["Refunded", o.refunded_minor]].filter(Boolean).map(([a, b]) => h("div", null, h("span", null, a), h("span", { class: "num" }, money(b))))),
      o.credits?.length ? h("div", null, h("h3", null, "Credit notes"), o.credits.map((c) => h("p", { class: "small" }, h("a", { href: `/api/orders/${o.id}/invoice?credit=${c.number}`, target: "_blank" }, c.number), ` · ${money(c.amount_minor)} · ${day(c.issued_on)}`))) : null,
      o.can_cancel ? cancelling(o) : null))];
}

async function trace(code) {
  const t = await api("GET", "/trace/" + encodeURIComponent(code));
  return h("div", { class: "stack" }, h("h1", null, "Where it came from"), h("p", { class: "soft" }, `${t.farm} · order ${t.number} · ${when(t.created_ms)}`), t.items.map((i) => h("section", { class: "card" }, h("h2", null, i.title), h("p", { class: "soft small" }, `${i.qty} × ${i.unit_label}`),
    i.origin?.length ? h("dl", { class: "facts", style: "margin-top:10px" }, i.origin.map((f) => h("div", null, h("dt", null, f.label), h("dd", null, f.value)))) : h("p", null, "No farm records are linked to this item."))), h("p", { class: "small soft" }, "As the farm's records stood when the order was placed."));
}

function about() {
  const s = S.shop, part = (t, v) => v ? h("section", { class: "card" }, h("h2", { style: "margin-bottom:6px" }, t), h("p", { class: "pre" }, v)) : null;
  const res = h("div");
  const check = form([h("h2", null, "Do we deliver to you?"), input("pin", s.country === "IN" ? "PIN code" : "Postcode", { required: true, inputmode: s.country === "IN" ? "numeric" : null, autocomplete: "postal-code" })], "Check", async (f) => {
    const { delivers } = await api("GET", "/delivery?postcode=" + encodeURIComponent(f.pin)), yes = s.categories.filter((c) => delivers[c.id]).map((c) => c.name);
    res.replaceChildren(h("p", null, yes.length ? "Yes: " + yes.join(", ") + ". Everything else can be collected from the farm." : "Not yet, but you can collect from the farm."));
  });
  return h("div", { class: "stack" }, h("h1", null, "Delivery, refunds and animal care"), h("div", { class: "card stack" }, check, res), part("If something is wrong", s.refund_policy), part("Live fish", s.live_fish_policy), part("Animals and birds", s.live_animal_policy));
}

const reset = (_, q) => h("div", { class: "card", style: "max-width:460px;margin:0 auto" }, h("h1", { style: "margin-bottom:14px" }, "Choose a new password"), form([askPassword("new-password")], "Save", async (f) => { const r = await api("POST", "/reset", { token: q.get("t") || "", password: f.password }); await setMe(r.customer); toast("Your password is changed"); go("/orders"); }));

const unsubscribe = (_, q) => { const box = h("div", { class: "card stack", style: "max-width:460px;margin:0 auto" }, h("h1", null, "Stop these emails?"), h("button", { class: "btn go", onclick: (e) => busy(e.currentTarget, async () => { await api("POST", "/unsubscribe", { token: q.get("t") || "" }); box.replaceChildren(h("h1", null, "Done"), h("p", null, "We won't email you about that product.")); }) }, "Yes, stop them")); return box; };

// ---------- Start ----------

(async () => {
  await loadWords(BASE);
  try {
    S.shop = await api("GET", "/shop");
    setCurrency(S.shop.currency);
    if (S.shop.test) document.body.prepend(h("p", { class: "note" }, "Test shop: payments are pretend and no money is taken."));
    const [me, c] = await Promise.all([api("GET", "/me"), api("GET", "/cart")]);
    S.me = me.customer;
    setCart(c);
    footer();
    chatButton();
    await draw();
    setInterval(tick, 1000);
    setInterval(() => { if (!document.hidden && live && !document.querySelector("dialog:modal")) live().catch(() => {}); }, 10000);
  } catch (ex) {
    if (!(ex instanceof Problem)) throw ex;
    main.replaceChildren(h("div", { class: "wait stack" }, h("h1", null, ex.code === "closed" ? "The shop is closed" : "We can't open the shop"), h("p", null, ex.code === "closed" ? "Please come back soon." : ex.message)));
  }
})();
