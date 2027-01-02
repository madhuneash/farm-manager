// Small helpers: elements, requests, money, pop-ups.

import { said, locale } from "./words.js";

// BASE is where the shop lives: "" at an address of its own, "/shop" when it shares one.
export const BASE = new URL(".", import.meta.url).pathname.slice(0, -1);

export function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    if ((k === "href" || k === "src") && v[0] === "/") { el.setAttribute(k, BASE + v); continue; }
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "class") el.className = v;
    else if (k in el && k !== "list" && typeof v !== "string") el[k] = v;
    else el.setAttribute(k, v === true ? "" : ["placeholder", "title", "aria-label", "alt"].includes(k) ? said(v) : v);
  }
  el.append(...kids.flat(5).filter((x) => x != null && x !== false).map((x) => (x instanceof Node ? x : tag === "option" && !("value" in (attrs || {})) ? String(x) : said(String(x)))));
  return el;
}

export class Problem extends Error {
  constructor(status, data) { super(data?.error || "Something went wrong"); this.status = status; this.code = data?.code; this.data = data || {}; }
}

export async function api(method, path, body) {
  let res;
  try {
    res = await fetch(BASE + "/api" + path, { method, credentials: "same-origin", headers: { ...(method !== "GET" && { "X-Requested-With": "farm-shop" }), ...(body && { "Content-Type": "application/json" }) }, body: body && JSON.stringify(body) });
  } catch { throw new Problem(0, { error: "No connection. Check the internet and try again." }); }
  const data = await res.json().catch(() => null);
  if (!res.ok) throw new Problem(res.status, data);
  return data;
}

let fmt = null, digits = 2;
export function setCurrency(code) { fmt = new Intl.NumberFormat(code === "INR" ? "en-IN" : locale(), { style: "currency", currency: code }); digits = fmt.resolvedOptions().maximumFractionDigits; }
export const money = (minor) => fmt.format(minor / 10 ** digits).replace(/\.00$/, "");
export const day = (iso) => new Date(iso + "T00:00:00").toLocaleDateString(locale(), { weekday: "short", day: "numeric", month: "short", year: "numeric" });
export const when = (ms) => new Date(ms).toLocaleString(locale(), { day: "numeric", month: "short", hour: "numeric", minute: "2-digit" });

export function toast(text, bad) {
  const p = h("p", { class: bad ? "bad" : "" }, text);
  document.getElementById("toast").append(p);
  setTimeout(() => p.remove(), bad ? 6000 : 3500);
}

// dialog opens a pop-up. firm ones can only be left with their own buttons.
export function dialog(title, body, { firm = false, onClose } = {}) {
  const d = h("dialog", { "aria-label": title });
  const close = () => d.close();
  d.append(h("div", { class: "dlg" }, h("div", { class: "row between" }, h("h2", null, title), firm ? null : h("button", { class: "x", type: "button", "aria-label": "Close", onclick: close }, "✕")), body));
  d.addEventListener("cancel", (e) => { if (firm) e.preventDefault(); });
  d.addEventListener("close", () => { d.remove(); onClose?.(); });
  document.body.append(d);
  d.showModal();
  return { close, el: d };
}

// busy stops a button being pressed twice.
export async function busy(btn, fn) {
  if (btn.disabled) return;
  btn.disabled = true;
  try { return await fn(); } finally { btn.disabled = false; }
}

// form builds a form whose problems show above its button.
export function form(fields, okText, submit) {
  const err = h("p", { class: "err", role: "alert" }), ok = h("button", { class: "btn go wide" }, okText);
  return h("form", { class: "stack", novalidate: true, oninput: () => { err.textContent = ""; }, onsubmit: (e) => {
    e.preventDefault();
    const f = e.currentTarget, first = [...f.elements].find((x) => !x.checkValidity());
    if (first) { err.textContent = first.dataset.say || first.validationMessage; first.focus(); return; }
    err.textContent = "";
    busy(ok, async () => { try { await submit(Object.fromEntries(new FormData(f)), f); } catch (ex) { if (!(ex instanceof Problem)) throw ex; err.textContent = ex.message; } });
  } }, fields, err, ok);
}

export const input = (name, text, attrs = {}) => h("label", null, text, h("input", { name, ...attrs }));
