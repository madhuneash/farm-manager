// Checkout: first any items that ran out of time, then signing in, then where it goes, then paying.

import { h, api, Problem, money, day, toast, dialog, busy, form, input } from "./lib.js";
import { S, setCart, setMe, go, draw, liveItem, weighed } from "./shop.js";

export const askPassword = (kind) => input("password", kind === "new-password" ? "Password (8 or more characters)" : "Password", { type: "password", required: true, minlength: kind === "new-password" ? 8 : 1, maxlength: 72, autocomplete: kind, "data-say": kind === "new-password" ? "Use 8 or more characters" : "Enter your password" });

export async function checkout() {
  try { await api("POST", "/checkout/check"); } catch (ex) {
    if (ex.code === "expired") return expired();
    return toast(ex.message, true);
  }
  if (!S.me) return signIn(checkout, "Sign in to check out");
  details();
}

// expired is the pop-up that stands in the way until each timed-out item is removed or held again.
async function expired() {
  setCart(await api("GET", "/cart"));
  const box = h("div", { class: "stack" }), failed = {};
  let done = false;
  const d = dialog("Some items ran out of time", box, { firm: true, onClose: () => { draw(); if (done) checkout(); } });
  const act = async (i, method, path) => {
    try { setCart(await api(method, "/cart/" + i.id + path)); delete failed[i.id]; } catch (ex) { if (!(ex instanceof Problem)) throw ex; failed[i.id] = ex.message; }
  };
  const show = () => {
    const late = S.cart.items.filter((i) => i.expired || i.gone);
    if (!late.length) { done = S.cart.items.length > 0; d.close(); return; }
    const all = (fn) => (e) => busy(e.currentTarget, async () => { for (const i of late) await fn(i); show(); });
    const remove = (i) => act(i, "DELETE", ""), readd = (i) => (i.gone ? (failed[i.id] = "This is no longer for sale") : act(i, "POST", "/readd"));
    box.replaceChildren(h("p", null, `We hold items for ${S.shop.hold_minutes} minutes. These went back to the shop, so remove them or add them again.`),
      ...late.map((i) => h("div", { class: "card stack" }, h("div", { class: "row between" }, h("b", null, `${i.qty} × ${i.product.title}`), h("span", { class: "num" }, money(i.product.price * i.qty))),
        failed[i.id] ? h("p", { class: "err", role: "alert" }, failed[i.id].replace(/\.$/, "") + ". You can remove it and carry on.") : null,
        h("div", { class: "row" }, h("button", { class: "btn", onclick: (e) => busy(e.currentTarget, async () => { await remove(i); show(); }) }, "Remove item"), i.gone ? null : h("button", { class: "btn go", onclick: (e) => busy(e.currentTarget, async () => { await readd(i); show(); }) }, "Re-add to cart")))),
      ...late.length > 1 ? [h("div", { class: "row" }, h("button", { class: "btn", onclick: all(remove) }, "Remove all"), h("button", { class: "btn", onclick: all(readd) }, "Re-add all"))] : [],
      h("button", { class: "btn", onclick: () => d.close() }, "Back to my cart"));
  };
  show();
}

// ---------- Signing in ----------

export function signIn(next, title = "Sign in") {
  const box = h("div", { class: "stack" });
  let ok = false;
  const d = dialog(title, box, { onClose: () => ok && next?.() });
  const enter = async (r) => { await setMe(r.customer); ok = true; d.close(); };
  const email = () => input("email", "Email", { type: "email", required: true, autocomplete: "email", "data-say": "Enter a valid email address" });
  const swap = (text, fn) => h("button", { class: "btn", type: "button", onclick: fn }, text);
  const others = () => S.shop.google || S.shop.instagram ? [S.shop.google ? h("a", { class: "btn wide", href: "/auth/google" }, "Continue with Google") : null, S.shop.instagram ? h("a", { class: "btn wide", href: "/auth/instagram" }, "Continue with Instagram") : null, h("div", { class: "or" }, "or")] : [];
  const login = () => box.replaceChildren(...others().filter(Boolean), form([email(), askPassword("current-password")], "Sign in", async (f) => enter(await api("POST", "/login", f))), h("div", { class: "row between" }, swap("Create an account", register), swap("Forgot password", forgot)));
  const register = () => box.replaceChildren(...others().filter(Boolean), form([input("name", "Full name", { required: true, maxlength: 80, autocomplete: "name", "data-say": "Enter your name" }), email(), askPassword("new-password")], "Create account", async (f) => enter(await api("POST", "/register", f))), swap("I have an account", login));
  const forgot = () => box.replaceChildren(form([h("p", null, "We'll email you a link to choose a new password."), email()], "Send the link", async (f) => { await api("POST", "/forgot", f); box.replaceChildren(h("p", null, "If that email has an account here, a link is on its way. It works for an hour."), swap("Back", login)); }), swap("Back", login));
  login();
}

// ---------- Details ----------

async function details() {
  const { slots } = await api("GET", "/delivery"), me = S.me, a = me.address || {}, items = S.cart.items, inIndia = S.shop.country === "IN";
  const fish = items.some((i) => i.product.category === "ornamental"), live = items.some((i) => liveItem(i.product) && i.product.category !== "ornamental");
  const later = items.map((i) => i.product.preorder_on).filter(Boolean).sort().pop() || "";
  const when = h("div"), where = h("p", { class: "small soft", role: "status" });
  let mode = "delivery", delivers = null;
  const pickSlot = () => {
    const mine = slots.filter((s) => s.mode === mode), opts = mine.flatMap((s) => s.dates.filter((d) => d >= later).map((d) => [d, s])).sort((x, y) => (x[0] + x[1].from).localeCompare(y[0] + y[1].from)).slice(0, 40);
    when.replaceChildren(!mine.length ? h("p", { class: "small soft" }, `We'll contact you to arrange the ${mode === "pickup" ? "pickup or farm visit" : "delivery"}.`) : !opts.length ? h("p", { class: "err" }, "No times are free in the next two months. Please call us.")
      : h("label", null, mode === "pickup" ? "Pickup or farm visit" : "Delivery time", h("select", { name: "slot", required: true, "data-say": "Choose a day and time" }, h("option", { value: "" }, "Choose a day and time"), opts.map(([d, s]) => h("option", { value: s.id + "|" + d }, `${day(d)}, ${s.from}–${s.to}`)))));
  };
  const check = async (pin) => {
    if (!pin.trim() || inIndia && !/^\s*[1-9]\d{2}\s?\d{3}\s*$/.test(pin)) { // not filled in yet: nothing to check
      delivers = null; where.textContent = ""; return; }
    delivers = null;
    try { delivers = (await api("GET", "/delivery?postcode=" + encodeURIComponent(pin))).delivers; } catch { /* asked again on the next change */ }
    if (!delivers) { where.textContent = ""; return; }
    const no = items.filter((i) => !delivers[i.product.category]).map((i) => i.product.title);
    where.textContent = no.length ? `We can't deliver ${no.join(", ")} there. Choose pickup, or take ${no.length > 1 ? "them" : "it"} out of the cart.` : "✓ We deliver there.";
    where.className = no.length ? "err" : "small stock-ok";
  };
  // One address is enough for most people. Unticking a box opens boxes for the other one: "ship" when it goes
  // somewhere else, "bill" when the invoice does. Only one can be off, or the first address would have no use.
  let other = !me.billing ? "" : a.name ? "ship" : "bill";
  const first = (other === "ship" ? me.billing : me.address) || {}, second = (other === "ship" ? me.address : me.billing) || {};
  const pinBox = (name, v, group) => input(name, inIndia ? "PIN code" : "Postcode", { required: true, inputmode: inIndia ? "numeric" : null, pattern: inIndia ? "\\s*[1-9][0-9]{2}\\s?[0-9]{3}\\s*" : null, maxlength: 10, autocomplete: group + "postal-code", value: v || "", "data-say": inIndia ? "Enter a 6-digit PIN code" : "Enter your postcode", onchange: () => recheck() });
  const boxes = (x, v, group) => [input(x + "line1", "House number and street", { required: true, maxlength: 120, autocomplete: group + "address-line1", value: v.line1 || "", "data-say": "Enter the house number and street" }), input(x + "line2", "Area or landmark (optional)", { maxlength: 120, autocomplete: group + "address-line2", value: v.line2 || "" }),
    h("div", { class: "two" }, input(x + "city", "Town or city", { required: true, maxlength: 60, autocomplete: group + "address-level2", value: v.city || "", "data-say": "Enter the town or city" }), input(x + "region", ["GB", "IE"].includes(S.shop.country) ? "County" : "State", { maxlength: 60, autocomplete: group + "address-level1", value: v.region || "" }), pinBox(x + "postcode", v.postcode, group))];
  const tick = (what, text) => h("label", { class: "tick" }, h("input", { type: "checkbox", checked: other !== what, onchange: (e) => { other = e.target.checked ? "" : what; layout(); if (other) extra.querySelector("input").focus(); } }), text);
  const shipTick = tick("ship", "Deliver to this address"), billTick = tick("bill", "My billing address is the same");
  const head = h("h3"), xHead = h("h3"), xName = input("x_name", "Full name", { required: true, maxlength: 80, "data-say": "Enter the name for this address" }), xPhone = input("x_phone", "Their mobile number (optional)", { type: "tel", maxlength: 20, value: second.phone || "" });
  xName.querySelector("input").value = second.name || "";
  const extra = h("fieldset", { class: "stack plainset" }, xHead, xName, xPhone, boxes("x_", second, "section-other "));
  const pin = () => f.elements[other === "ship" ? "x_postcode" : "postcode"].value;
  const recheck = () => mode === "delivery" ? check(pin()) : null;
  const layout = () => {
    const away = mode === "delivery" && other;
    head.textContent = mode === "pickup" ? "Your address, for the invoice" : other === "ship" ? "Billing address" : other === "bill" ? "Delivery address" : "Address";
    xHead.textContent = other === "ship" ? "Deliver to" : "Billing address";
    shipTick.hidden = billTick.hidden = mode === "pickup";
    shipTick.querySelector("input").checked = other !== "ship"; billTick.querySelector("input").checked = other !== "bill";
    extra.hidden = extra.disabled = !away;
    xPhone.hidden = other !== "ship";
    where.hidden = mode === "pickup";
    recheck();
  };
  const way = (v, text) => h("label", { class: "tick" }, h("input", { type: "radio", name: "mode", value: v, checked: v === mode, onchange: () => { mode = v; layout(); pickSlot(); } }), text);
  const f = form([
    input("name", "Full name", { required: true, maxlength: 80, autocomplete: "name", value: me.name || "", "data-say": "Enter your full name" }),
    h("div", { class: "two" }, input("email", "Email, for your invoice", { type: "email", required: true, autocomplete: "email", value: me.email || "", "data-say": "Enter a valid email address" }), input("phone", "Mobile number", { type: "tel", required: true, autocomplete: "tel", value: me.phone || "", "data-say": "Enter a phone number we can call" })),
    h("div", { class: "stack", role: "radiogroup", "aria-label": "How you get it" }, way("delivery", "Have it delivered"), way("pickup", "I'll collect it from the farm")),
    head, boxes("", first, ""), shipTick, billTick, extra, where, when,
    input("note", "Note for the farm (optional)", { maxlength: 300 }),
    fish ? h("label", { class: "tick" }, h("input", { type: "checkbox", name: "ok_fish", required: true, "data-say": "Please accept the live fish terms" }), h("span", null, h("b", null, "Live fish: "), S.shop.live_fish_policy)) : null,
    live ? h("label", { class: "tick" }, h("input", { type: "checkbox", name: "ok_live", required: true, "data-say": "Please accept the live animal terms" }), h("span", null, h("b", null, "Animals and birds: "), S.shop.live_animal_policy)) : null,
  ], "Continue to payment", async (v) => {
    const [slot_id = "", slot_on = ""] = (v.slot || "").split("|");
    const at = (x) => ({ line1: v[x + "line1"], line2: v[x + "line2"], city: v[x + "city"], region: v[x + "region"], postcode: v[x + "postcode"] });
    const more = v.mode === "delivery" && other ? { ...at("x_"), name: v.x_name, phone: other === "ship" ? v.x_phone : "" } : null;
    const r = await api("POST", "/checkout", { name: v.name, email: v.email, phone: v.phone, address: more && other === "ship" ? more : at(""), billing: !more ? null : other === "ship" ? at("") : more, mode: v.mode, slot_id, slot_on, note: v.note, accept_live: fish || live });
    S.me = (await api("GET", "/me")).customer;
    d.close();
    pay(r.order, r.payment);
  });
  const d = dialog("Your details", f);
  pickSlot();
  layout();
}

// ---------- Paying ----------

async function finish(order, body) {
  const o = await api("POST", `/orders/${order.id}/pay`, body);
  setCart(await api("GET", "/cart"));
  if (o.pending) toast("Your bank is still confirming the payment. We'll email you.");
  else if (o.status === "awaiting_payment") return false;
  else if (o.status === "cancelled") toast("Something sold out before the payment arrived. Your money is being refunded.", true);
  else toast("Thank you! Your order is confirmed.");
  go("/order/" + order.id);
  return true;
}

function pay(order, page) {
  const line = (a, b, cls) => h("div", { class: cls }, h("span", null, a), h("span", { class: "num" }, money(b)));
  const sum = h("div", { class: "card sum" }, order.items.map((i) => line(`${i.qty} × ${i.title}${i.rate_minor ? ", " + weighed(i) : ""}`, i.line_minor)), order.mode === "delivery" ? line("Delivery", order.fee_minor) : null, line("Total", order.total_minor), order.due_now_minor !== order.total_minor ? line("When you collect", order.total_minor - order.due_now_minor) : null, line("To pay now", order.due_now_minor, "total"));
  const err = h("p", { class: "err", role: "alert" }), ends = Math.min(...S.cart.items.map((i) => i.expires_ms));
  const send = (body, btn) => busy(btn, async () => { err.textContent = ""; try { if (await finish(order, body)) d.close(); else err.textContent = "The payment didn't go through. Your items are still held, so you can try again."; } catch (ex) { if (!(ex instanceof Problem)) throw ex; say(ex.message); } });
  const say = (msg) => { err.textContent = msg; if (!err.isConnected) toast(msg, true); };
  const main = h("button", { class: "btn go wide" }, page.provider === "sandbox" ? `Pay ${money(order.due_now_minor)} (test)` : `Pay ${money(order.due_now_minor)}`);
  main.onclick = () => page.provider === "sandbox" ? send({ result: "paid" }, main) : busy(main, () => razorpay(order, page, (body) => { main.disabled = false; send(body, main); }, say));
  const d = dialog("Payment", h("div", { class: "stack" }, sum, h("p", { class: "small" }, "Held for you ", h("span", { class: "timer", "data-ends": ends }, "…")), err, main, page.provider === "sandbox" ? h("button", { class: "btn wide", onclick: (e) => send({ result: "fail" }, e.currentTarget) }, "Make the test payment fail") : h("p", { class: "small soft" }, "UPI, cards and netbanking, taken by Razorpay. We never see your card.")), { onClose: () => location.pathname === "/cart" && draw() });
}

let script = null;
async function razorpay(order, page, done, fail) {
  script ||= new Promise((ok, no) => document.head.append(h("script", { src: "https://checkout.razorpay.com/v1/checkout.js", onload: ok, onerror: () => { script = null; no(); } })));
  try { await script; } catch { return fail("The payment page couldn't load. Check the internet and try again."); }
  const rz = new window.Razorpay({ key: page.key, order_id: page.order_id, amount: page.amount, currency: page.currency, name: S.shop.name, description: "Order " + order.number, prefill: { name: order.name, email: order.email, contact: order.phone }, theme: { color: "#1f5134" },
    handler: (r) => done({ razorpay_payment_id: r.razorpay_payment_id, razorpay_signature: r.razorpay_signature }) });
  rz.on("payment.failed", (r) => fail(r.error?.description || "The payment didn't go through. You can try again."));
  document.querySelectorAll("dialog[open]").forEach((x) => { x.close(); }); // a browser dialog would sit on top of Razorpay's own window
  rz.open();
}
