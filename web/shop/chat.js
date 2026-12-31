// The shop's assistant: a window beside the shop. What was said stays in this tab and is gone when it is closed.

import { BASE, h, api, Problem } from "./lib.js";
import { S, add, pic, priceLine } from "./shop.js";
import { signIn } from "./checkout.js";

const KEY = "farm-chat";
let log = [], box = null, busy = false;
try { log = JSON.parse(sessionStorage.getItem(KEY)) || []; } catch { /* start afresh */ }
const keep = () => { try { sessionStorage.setItem(KEY, JSON.stringify(log.slice(-20))); } catch { /* full or blocked */ } };
export const forgetChat = () => { log = []; keep(); if (box) fill(); };

const IDEAS = ["What has a lot of protein?", "Which food has iron?", "Where is my order?", "What is fresh today?"];

export function chatButton() {
  document.getElementById("ask")?.remove();
  if (!S.shop.chat) return;
  document.body.append(h("button", { id: "ask", type: "button", "aria-haspopup": "dialog", onclick: open }, h("span", { "aria-hidden": "true" }, "💬"), " Ask us"));
}

function open() {
  if (box) return;
  const list = h("div", { class: "chat-log", role: "log", "aria-live": "polite", tabindex: "0", "aria-label": "Conversation" });
  const text = h("textarea", { rows: "1", maxlength: "600", placeholder: "Type your question", "aria-label": "Your question", onkeydown: (e) => { if (e.key === "Enter" && !e.shiftKey && !e.isComposing) { e.preventDefault(); send(text.value); } } });
  const go = h("button", { class: "btn go", type: "submit" }, "Send");
  const el = h("dialog", { class: "chat", "aria-label": "Shop assistant" },
    h("div", { class: "chat-top" }, h("div", null, h("h2", null, "Ask " + S.shop.name), h("p", { class: "small" }, "An automatic assistant. It can make mistakes.")),
      h("button", { class: "x", type: "button", "aria-label": "Start again", title: "Start again", onclick: forgetChat }, "↺"), h("button", { class: "x", type: "button", "aria-label": "Close", onclick: () => el.close() }, "✕")),
    list, h("form", { class: "chat-ask", onsubmit: (e) => { e.preventDefault(); send(text.value); } }, text, go));
  el.addEventListener("close", () => { el.remove(); box = null; document.getElementById("ask")?.focus(); });
  // It isn't a blocking window: with room beside it, shopping goes on. On a phone it covers the page, so a link closes it.
  el.addEventListener("click", (e) => { if (e.target.closest("a[href^='" + BASE + "/']") && matchMedia("(max-width: 900px)").matches) el.close(); });
  el.addEventListener("keydown", (e) => { if (e.key === "Escape") el.close(); });
  document.body.append(el);
  box = { el, list, text, go };
  el.show();
  fill();
  text.focus();
}

function fill() {
  box.list.replaceChildren(h("div", { class: "say" }, h("p", null, "Hello! Ask me what we have, what a food contains, whether we deliver to you, or where your order is.")),
    ...log.map((m) => m.role === "user" ? h("div", { class: "say mine" }, h("p", null, m.text)) : answer(m)));
  if (!log.length) box.list.append(h("div", { class: "chips" }, IDEAS.map((q) => h("button", { class: "chip", type: "button", onclick: () => send(q) }, q))));
  end();
}
const end = () => { box.list.scrollTop = box.list.scrollHeight; };

function answer(m) {
  const r = m.reply || {};
  return h("div", { class: "say" }, h("p", { class: "pre" }, m.text),
    r.products?.map((p, i) => h("div", { class: "chat-card" }, h("a", { href: "/p/" + p.slug, tabindex: "-1", "aria-hidden": "true" }, pic(p, true)), h("div", null, h("a", { href: "/p/" + p.slug }, h("strong", null, p.title)), r.has?.[i] ? h("p", { class: "small has" }, r.has[i]) : null, priceLine(p, true)),
      h("button", { class: "btn", type: "button", "aria-label": "Add " + p.title + " to cart", onclick: (e) => add(p, 1, e.currentTarget) }, "Add"))),
    r.orders?.map((o) => h("div", { class: "chat-order" }, h("a", { href: "/order/" + o.id }, h("strong", null, o.number)), " ", h("span", { class: "badge" }, o.status), h("p", { class: "small" }, o.items), h("p", { class: "small soft" }, [o.total, o.slot, [o.courier, o.tracking].filter(Boolean).join(" ")].filter(Boolean).join(" · ")),
      o.track_url ? h("a", { class: "small", href: o.track_url, target: "_blank", rel: "noopener noreferrer" }, "Track the parcel") : null)),
    r.sign_in && !S.me ? h("button", { class: "btn go", type: "button", onclick: () => { box.el.close(); signIn(() => { open(); send(m.asked); }); } }, "Sign in") : null,
    r.figures ? h("p", { class: "small soft" }, "Typical figures from USDA FoodData Central, not tests of this farm's food, and not medical advice.") : null);
}

async function send(q) {
  q = (q || "").trim();
  if (!q || busy || !box) return;
  busy = true;
  box.text.value = "";
  box.go.disabled = true;
  log.push({ role: "user", text: q });
  keep(); fill();
  const wait = h("div", { class: "say" }, h("p", { class: "dots", "aria-label": "Looking it up" }, h("i"), h("i"), h("i")));
  box.list.append(wait); end();
  let m;
  try {
    const reply = await api("POST", "/chat", { turns: log.slice(-9).map(({ role, text }) => ({ role, text })) });
    m = { role: "assistant", text: reply.text, reply, asked: q };
    log.push(m); keep();
  } catch (ex) {
    if (!(ex instanceof Problem)) throw ex;
    log.pop(); keep();
    if (box) { fill(); box.list.append(h("p", { class: "err", role: "alert" }, ex.message)); box.text.value = q; end(); }
  } finally {
    busy = false;
    if (box) { box.go.disabled = false; if (m) { fill(); box.list.lastElementChild.scrollIntoView({ block: "nearest" }); } box.text.focus(); }
  }
}
