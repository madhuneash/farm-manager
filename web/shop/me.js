// The customer's own page: their delivery and billing addresses, and removing them or the whole account.

import { h, api, toast, dialog, busy, form, input } from "./lib.js";
import { S, setMe, go, draw } from "./shop.js";
import { forgetChat } from "./chat.js";
import { askPassword } from "./checkout.js";

const lines = (a, name, phone) => [a.name || name, a.line1, a.line2, [a.city, a.postcode].filter(Boolean).join(" "), a.region, phone].filter(Boolean).join("\n");

export function account() {
  const me = S.me;
  if (!me) { go("/"); return h("p", { class: "wait" }, "Sign in to see your account."); }
  const part = (title, text) => h("div", null, h("h3", null, title), h("p", { class: "pre" }, text));
  const a = me.address;
  return h("div", { class: "stack" }, h("h1", null, "Your account"),
    h("div", { class: "card stack" }, h("p", null, h("b", null, me.name), h("br"), h("span", { class: "soft" }, me.email)),
      h("div", { class: "row" }, h("a", { class: "btn", href: "/orders" }, "📦 My orders"), h("button", { class: "btn", onclick: (e) => busy(e.target, async () => { await api("POST", "/logout"); await left("Signed out"); }) }, "Sign out"))),
    h("div", { class: "card stack" }, h("h2", null, "Saved details"),
      a ? h("div", { class: "two" }, part("Delivery address", lines(a, me.name, a.phone || me.phone)), part("Billing address", me.billing ? lines(me.billing, me.name) : "Same as delivery")) : h("p", { class: "soft" }, "No address saved yet. Add one now, or at your first order."),
      h("div", { class: "row" }, h("button", { class: "btn go", onclick: change }, a ? "Change" : "Add an address"), a || me.phone ? h("button", { class: "btn", onclick: forget }, "Remove these details") : null),
      h("p", { class: "small soft" }, "Changing these doesn't change orders you have already placed.")),
    h("div", { class: "card stack" }, h("h2", null, "Privacy"),
      h("p", null, "Your name, email, phone number and addresses are stored encrypted. Your password can't be read by anyone, not even the farm."),
      h("p", null, "The farm keeps your orders, and the emails about them, for 3 years as its sales records. After that they go to a locked archive."),
      h("div", null, h("button", { class: "btn bad", onclick: remove }, "Delete my account"))));
}

async function left(said) { forgetChat(); await setMe(null); toast(said); go("/"); }

function change() {
  const me = S.me, a = me.address || {}, b = me.billing || {}, inIndia = S.shop.country === "IN";
  const boxes = (x, v, group) => [
    input(x + "line1", "House number and street", { required: true, maxlength: 120, autocomplete: group + "address-line1", value: v.line1 || "", "data-say": "Enter the house number and street" }),
    input(x + "line2", "Area or landmark (optional)", { maxlength: 120, autocomplete: group + "address-line2", value: v.line2 || "" }),
    h("div", { class: "two" }, input(x + "city", "Town or city", { required: true, maxlength: 60, autocomplete: group + "address-level2", value: v.city || "", "data-say": "Enter the town or city" }), input(x + "region", ["GB", "IE"].includes(S.shop.country) ? "County" : "State", { maxlength: 60, autocomplete: group + "address-level1", value: v.region || "" }),
      input(x + "postcode", inIndia ? "PIN code" : "Postcode", { required: true, inputmode: inIndia ? "numeric" : null, pattern: inIndia ? "\\s*[1-9][0-9]{2}\\s?[0-9]{3}\\s*" : null, maxlength: 10, autocomplete: group + "postal-code", value: v.postcode || "", "data-say": inIndia ? "Enter a 6-digit PIN code" : "Enter your postcode" }))];
  const bill = h("fieldset", { class: "stack plainset" }, h("h3", null, "Billing address"), input("b_name", "Name on the bill", { maxlength: 80, value: b.name || me.name || "" }), boxes("b_", b, "billing "));
  const same = h("input", { type: "checkbox", checked: !me.billing, onchange: () => { bill.hidden = bill.disabled = same.checked; if (!same.checked) bill.querySelector("input").focus(); } });
  bill.hidden = bill.disabled = !me.billing;
  const at = (v, x) => Object.fromEntries(["line1", "line2", "city", "region", "postcode"].map((k) => [k, v[x + k]]));
  const d = dialog("Your details", form([
    h("div", { class: "two" }, input("name", "Full name", { required: true, maxlength: 80, autocomplete: "name", value: me.name || "", "data-say": "Enter your full name" }), input("phone", "Mobile number", { type: "tel", required: true, autocomplete: "tel", value: me.phone || "", "data-say": "Enter a phone number we can call" })),
    h("h3", null, "Delivery address"),
    h("div", { class: "two" }, input("to", "Who receives it, if not you (optional)", { maxlength: 80, value: a.name || "" }), input("to_phone", "Their mobile number (optional)", { type: "tel", maxlength: 20, value: a.phone || "" })),
    boxes("", a, "shipping "),
    h("label", { class: "tick" }, same, "My billing address is the same"), bill,
  ], "Save", async (v) => {
    const r = await api("PUT", "/me/details", { name: v.name, phone: v.phone, address: { ...at(v, ""), name: v.to, phone: v.to_phone }, billing: same.checked ? null : { ...at(v, "b_"), name: v.b_name } });
    d.close(); await setMe(r.customer); toast("Saved"); draw();
  }));
}

function forget() {
  const d = dialog("Remove these details?", h("div", { class: "stack" }, h("p", null, "Your saved phone number and addresses will be removed. Your account and orders stay, and you can add the details again at any time."),
    h("div", { class: "row" }, h("button", { class: "btn bad", onclick: (e) => busy(e.currentTarget, async () => { try { const r = await api("DELETE", "/me/details"); d.close(); await setMe(r.customer); toast("Removed"); draw(); } catch (ex) { toast(ex.message, true); } }) }, "Remove"), h("button", { class: "btn", onclick: () => d.close() }, "Keep them"))));
}

function remove() {
  const d = dialog("Delete your account?", h("div", { class: "stack" }, h("p", null, "You won't be able to sign in any more, and your name, email, phone number, addresses and cart are removed. This can't be undone."),
    h("p", null, "The farm must keep a record of what you bought. Those orders stay locked for 3 years, and then only the items, dates and amounts are kept."),
    form([S.me.has_password ? askPassword("current-password") : h("label", { class: "tick" }, h("input", { type: "checkbox", required: true, "data-say": "Tick the box to go on" }), "Yes, delete my account")], "Delete my account", async (v) => {
      await api("POST", "/me/delete", { password: v.password || "" });
      d.close(); await left("Your account is deleted");
    }), h("button", { class: "btn", onclick: () => d.close() }, "Keep my account")));
  d.el.querySelector("form .btn").className = "btn danger wide";
}
