// "Sold on the website, waiting for handover": beside the farm's own count, which only goes down once the order is handed over.

import { api } from "./api.js";
import { h } from "./ui.js";
import { farmPath } from "./state.js";

let asked = null; // one question for every record on a page

function waiting() {
  const path = farmPath("/shop/waiting");
  if (!asked || asked.path !== path || Date.now() - asked.at > 3000) {
    asked = { path, at: Date.now(), list: api.get(path).catch(() => []) }; // the page is fine without it
  }
  return asked.list;
}

// soldWaiting is empty until it is known that some are waiting. In a list (short) it is words only, because the row is a link itself.
export function soldWaiting(kind, id, short = false) {
  const el = h(short ? "div" : "p", { class: "small warn-text sold-waiting", hidden: true });
  waiting().then((list) => {
    const w = Array.isArray(list) && list.find((x) => x.kind === kind && x.id === id);
    if (!w) return;
    const n = kind === "animal" || kind === "houseplant" ? "Sold" : `${kind === "store" ? `${(w.qty / 1000).toLocaleString()} kg` : w.qty.toLocaleString()} sold`;
    el.append(`🛒 ${n} on the website, waiting for handover`);
    if (!short) el.append(" · ", h("a", { href: "#/shop?tab=orders" }, w.orders.length > 3 ? `${w.orders.length} orders` : w.orders.join(", ")));
    el.hidden = false;
  });
  return el;
}
