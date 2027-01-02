// Small UI toolkit: safe element builder, modals, toasts, formatting.
// All user data goes in through textContent, never innerHTML, so names can't inject markup.

import { said, locale } from "./words.js";

const SPOKEN = new Set(["placeholder", "title", "aria-label", "alt"]);
export function h(tag, attrs, ...children) {
  const el = document.createElement(tag);
  if (attrs) {
    for (const [k, v] of Object.entries(attrs)) {
      if (v === undefined || v === null || v === false) continue;
      if (k === "class") el.className = v;
      else if (k === "style" && typeof v === "object") Object.assign(el.style, v);
      else if (k.startsWith("on") && typeof v === "function") el.addEventListener(k.slice(2).toLowerCase(), v);
      else if (k === "dataset") Object.assign(el.dataset, v);
      else if (k === "value") el.value = v;
      else if (k === "checked") el.checked = !!v;
      else if (v === true) el.setAttribute(k, "");
      else el.setAttribute(k, SPOKEN.has(k) ? said(v) : v);
    }
  }
  append(el, children, tag === "option" && attrs?.value === undefined || attrs?.dataset?.own !== undefined); // such an option's words are its value
  return el;
}

function append(el, children, asIs) {
  for (const c of children) {
    if (c === null || c === undefined || c === false) continue;
    if (Array.isArray(c)) append(el, c, asIs);
    else if (c instanceof Node) el.appendChild(c);
    else el.appendChild(document.createTextNode(asIs ? String(c) : said(String(c))));
  }
}

export function clear(el) { while (el.firstChild) el.removeChild(el.firstChild); return el; }

// ---------- Toasts ----------
export function toast(msg, kind = "") {
  const root = document.getElementById("toast-root");
  const t = h("div", { class: "toast " + kind }, msg);
  root.appendChild(t);
  setTimeout(() => t.remove(), 3700);
}

// ---------- Modal ----------
const openModals = [];
// formTouched says whether an open form holds something that isn't saved yet.
export const formTouched = () => openModals.some((m) => m.touched);
export const closeModals = () => [...openModals].reverse().forEach((m) => m.close());
export const confirmLeave = () => confirmBox("Close without saving?", "What you filled in here will be lost.", "Close", "Keep editing");
window.addEventListener("beforeunload", (e) => { if (formTouched()) e.preventDefault(); });

export function modal({ title, icon = "", body, wide = false, onClose }) {
  const root = document.getElementById("modal-root");
  const me = { touched: false };
  const close = () => {
    const at = openModals.indexOf(me);
    if (at < 0) return;
    openModals.splice(at, 1);
    back.remove();
    document.removeEventListener("keydown", onKey);
    onClose && onClose();
  };
  me.close = close;
  // A half-filled form asks before a tap outside, Escape or the ✕ closes it.
  const leave = async () => { if (!me.touched || await confirmLeave()) close(); };
  const onKey = (e) => { if (e.key === "Escape" && openModals.at(-1) === me) { e.stopImmediatePropagation(); leave(); } };
  const box = h("div", { class: "modal" + (wide ? " wide" : ""), role: "dialog", "aria-modal": "true", "aria-label": title },
    h("div", { class: "modal-head" },
      icon ? h("span", { style: { fontSize: "1.6rem" } }, icon) : null,
      h("h2", null, title),
      h("button", { class: "btn ghost icon x", type: "button", "aria-label": "Close", onclick: leave }, "✕")),
    body);
  const back = h("div", { class: "modal-back", onclick: (e) => { if (e.target === back) leave(); } }, box);
  for (const ev of ["input", "change"]) box.addEventListener(ev, () => { me.touched = true; });
  openModals.push(me);
  root.appendChild(back);
  document.addEventListener("keydown", onKey);
  const first = box.querySelector("input, select, textarea");
  if (first) setTimeout(() => first.focus(), 50);
  return { close, box };
}

export function confirmBox(title, text, okLabel = "Yes", noLabel = "Cancel") {
  return new Promise((resolve) => {
    let done = false;
    const m = modal({
      title, icon: "❓",
      body: h("div", null, h("p", null, text), h("div", { class: "modal-foot" },
        h("button", { class: "btn", onclick: () => { done = true; m.close(); resolve(false); } }, noLabel),
        h("button", { class: "btn primary", onclick: () => { done = true; m.close(); resolve(true); } }, okLabel))),
      onClose: () => { if (!done) resolve(false); },
    });
  });
}

// promptBox asks for one line of text; resolves null if cancelled.
export function promptBox(title, label, placeholder = "") {
  return new Promise((resolve) => {
    let done = false;
    const input = h("input", { placeholder });
    const m = modal({
      title, icon: "✏️",
      body: h("form", { class: "form", onsubmit: (e) => { e.preventDefault(); done = true; m.close(); resolve(input.value.trim()); } },
        h("label", null, label, input),
        h("div", { class: "modal-foot" },
          h("button", { type: "button", class: "btn", onclick: () => { done = true; m.close(); resolve(null); } }, "Cancel"),
          h("button", { class: "btn primary" }, "OK"))),
      onClose: () => { if (!done) resolve(null); },
    });
  });
}

// ---------- Names ----------
// What the farmer calls a record, or its number until it has a name; and the name with the number after it.
export const callName = (o) => o.nickname || o.name || o.tag || o.code || "";
export const nameAndCode = (o) => [...new Set([o.nickname || o.name, o.tag || o.code])].filter(Boolean).join(" · ");

// ---------- Formatting ----------
const digitsCache = {};
export function setCurrencyDigits(map) { Object.assign(digitsCache, map); }
export function currencyDigits(cur) { return digitsCache[cur] ?? 2; }

export function money(minor, cur) {
  const d = currencyDigits(cur);
  const v = (minor || 0) / Math.pow(10, d);
  try {
    // Whole amounts show no decimals; others show all of them (₹35,767.60, not ₹35,767.6).
    const whole = Math.abs(v - Math.round(v)) < 1e-9;
    return new Intl.NumberFormat(locale(), { style: "currency", currency: cur, minimumFractionDigits: whole ? 0 : d, maximumFractionDigits: whole ? 0 : d }).format(v);
  } catch {
    return `${cur} ${v.toFixed(d)}`;
  }
}

// toMinor turns what the user typed ("1,250.50") into minor units, or null if it isn't a number.
export function toMinor(text, cur) {
  const clean = String(text).replace(/[,\s]/g, "");
  if (clean === "") return 0;
  if (!/^\d+(\.\d+)?$/.test(clean)) return null;
  const d = currencyDigits(cur);
  const [whole, frac = ""] = clean.split(".");
  if (frac.length > d) return null;
  return Number(whole) * Math.pow(10, d) + Number((frac + "0".repeat(d)).slice(0, d) || 0);
}

// The farm's own clock: "today" is the farm's day even when this computer is in another country.
let zone;
export function setZone(z) {
  try { new Intl.DateTimeFormat("en", { timeZone: z || undefined }); zone = z || undefined; } catch { zone = undefined; }
}
export function today() {
  const p = Object.fromEntries(new Intl.DateTimeFormat("en", { timeZone: zone, year: "numeric", month: "2-digit", day: "2-digit" }).formatToParts(new Date()).map((x) => [x.type, x.value]));
  return `${p.year}-${p.month}-${p.day}`;
}
// The hour on the farm's clock, and a day worded in this browser's language.
export const farmHour = () => Number(new Intl.DateTimeFormat("en", { timeZone: zone, hour: "numeric", hourCycle: "h23" }).format(new Date()));
export const dayWords = (opts) => new Date().toLocaleDateString(locale(), { ...opts, timeZone: zone });

export function fmtDate(iso) {
  if (!iso) return "—";
  const d = new Date(iso.length === 10 ? iso + "T00:00:00" : iso);
  return d.toLocaleDateString(locale(), { day: "numeric", month: "short", year: "numeric" });
}

export function daysFromToday(iso) {
  const a = new Date(today() + "T00:00:00"), b = new Date(iso + "T00:00:00");
  return Math.round((b - a) / 86400000);
}

export function relDays(iso) {
  const d = daysFromToday(iso);
  if (d === 0) return "today";
  if (d === 1) return "tomorrow";
  if (d === -1) return "yesterday";
  if (d > 730) return `in about ${Math.round(d / 365)} years`;
  return d > 0 ? `in ${d} days` : `${-d} days ago`;
}

export function age(dob) {
  if (!dob) return "—";
  const days = -daysFromToday(dob);
  if (days < 0) return "—";
  if (days < 60) return `${days} days`;
  const months = Math.floor(days / 30.44);
  if (months < 24) return `${months} months`;
  const y = Math.floor(months / 12), m = months % 12;
  return m ? `${y} y ${m} m` : `${y} years`;
}

export function label(s) {
  return String(s || "").replace(/_/g, " ").replace(/^\w/, (c) => c.toUpperCase());
}

// countMoney counts up in whole rupees (or dollars…); only the last frame shows the paise, if there are any.
export function countMoney(el, minor, cur) { countUp(el, minor, (v) => money(v, cur), 10 ** currencyDigits(cur)); }

// countUp animates a number from 0 for stat tiles. Every step is a multiple of [unit].
export function countUp(el, target, fmt = (n) => Math.round(n).toLocaleString(), unit = 1) {
  if (matchMedia("(prefers-reduced-motion: reduce)").matches) { el.textContent = fmt(target); return; }
  const start = performance.now(), dur = 900;
  const step = (t) => {
    const p = Math.min(1, (t - start) / dur);
    const eased = 1 - Math.pow(1 - p, 3);
    el.textContent = fmt(p < 1 ? Math.round(target * eased / unit) * unit : target);
    if (p < 1) requestAnimationFrame(step);
  };
  requestAnimationFrame(step);
}

export function empty(icon, text, action) {
  return h("div", { class: "empty" }, h("span", { class: "big" }, icon), h("p", null, text), action || null);
}

// field builds a labelled input. opts: {type, value, options:[[value,label]], hint, required, step, min, placeholder}
export function field(name, labelText, opts = {}) {
  let input;
  if (opts.options) {
    input = h("select", { name, required: opts.required });
    for (const o of opts.options) {
      const [v, l] = Array.isArray(o) ? o : [o, label(o)];
      input.appendChild(h("option", { value: v, selected: String(v) === String(opts.value ?? "") }, l));
    }
  } else if (opts.type === "textarea") {
    input = h("textarea", { name, placeholder: opts.placeholder, value: opts.value ?? "" });
  } else {
    input = h("input", {
      name, type: opts.type || "text", value: opts.value ?? "", required: opts.required, step: opts.step,
      min: opts.min, max: opts.max, placeholder: opts.placeholder, inputmode: opts.inputmode, autocomplete: opts.autocomplete,
    });
  }
  const list = opts.options || opts.type === "textarea" ? [] : answersFor(input, opts);
  return h("label", null, labelText, list.length || opts.list ? pickOrType(input, list) : input, opts.hint ? h("div", { class: "hint" }, opts.hint) : null);
}

// ---------- Boxes to pick from or type into ----------
let answers = {};
// setPicks keeps the answers forms offer: what this farm entered before, then the usual ones.
export const setPicks = (map) => { answers = map || {}; };

// answersFor lists what a box offers. opts.picks names the kind of answer; opts.first holds answers of this very
// form, such as how many there are, which come first. Numbers the box wouldn't accept are left out.
function answersFor(input, opts) {
  if (opts.list) return opts.list;
  if (!opts.picks) return [];
  const all = [...new Set([...(opts.first || []), ...(answers[opts.picks] || [])].filter((v) => v !== null && v !== undefined && v !== "").map(String))];
  if (input.type !== "number") return all;
  const min = input.min === "" ? -Infinity : +input.min, max = input.max === "" ? Infinity : +input.max;
  const whole = (input.step === "" || +input.step === 1);
  return all.filter((v) => !isNaN(v) && +v >= min && +v <= max && (!whole || Number.isInteger(+v)));
}

// pickOrType hangs a list under a text box: pick from it, or type anything. Typing narrows the list, and the arrow
// opens all of it without the keyboard. The form reads the box as before.
let combos = 0;
function pickOrType(input, list) {
  const id = "combo" + ++combos, ul = h("ul", { class: "combo-list", role: "listbox", id, hidden: true });
  const arrow = h("button", { type: "button", class: "combo-arrow", tabindex: -1, "aria-label": "Show the list" });
  const box = h("span", { class: "combo" }, input, arrow, ul);
  for (const [k, v] of Object.entries({ role: "combobox", "aria-expanded": "false", "aria-controls": id, "aria-autocomplete": "list", autocomplete: "off" })) input.setAttribute(k, v);
  let at = -1;
  const rows = () => [...ul.children];
  const mark = (n) => { at = n; rows().forEach((li, i) => li.setAttribute("aria-selected", String(i === n))); const li = rows()[n]; if (li) { input.setAttribute("aria-activedescendant", li.id); li.scrollIntoView({ block: "nearest" }); } else input.removeAttribute("aria-activedescendant"); };
  const outside = (e) => { if (!box.contains(e.target)) shut(); };
  const shut = () => { ul.hidden = true; input.setAttribute("aria-expanded", "false"); mark(-1); document.removeEventListener("pointerdown", outside, true); };
  const choose = (v) => { input.value = v; shut(); for (const ev of ["input", "change"]) { quiet = true; input.dispatchEvent(new Event(ev, { bubbles: true })); quiet = false; } };
  let quiet = false;
  const open = (all) => {
    if (input.disabled || input.readOnly) return;
    const v = input.value.trim().toLowerCase(), fits = all || !v ? list : list.filter((x) => x.toLowerCase().includes(v));
    if (!fits.length || (!all && fits.length === 1 && fits[0].toLowerCase() === v)) return shut();
    clear(ul).append(...fits.map((x, i) => h("li", { role: "option", id: `${id}-${i}`, class: x.toLowerCase() === v ? "on" : "", onclick: (e) => { e.preventDefault(); e.stopPropagation(); choose(x); } }, x)));
    ul.hidden = false; at = -1; input.setAttribute("aria-expanded", "true"); document.addEventListener("pointerdown", outside, true);
    ul.scrollIntoView({ block: "nearest" });
  };
  ul.addEventListener("mousedown", (e) => e.preventDefault()); // the box keeps the keyboard
  arrow.addEventListener("click", (e) => { e.preventDefault(); e.stopPropagation(); ul.hidden ? open(true) : shut(); });
  input.addEventListener("click", () => { if (ul.hidden) open(true); });
  input.addEventListener("input", () => { if (!quiet) open(false); });
  input.addEventListener("blur", () => setTimeout(() => { if (!box.contains(document.activeElement)) shut(); }, 0));
  input.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      // Opened from a name that is in the list: start there, not at the top, so Enter can't swap it for the first one.
      const here = ul.hidden ? (open(true), rows().findIndex((li) => li.classList.contains("on"))) : -1;
      if (here >= 0) return mark(here);
      const n = rows().length; if (n) mark((at + (e.key === "ArrowDown" ? 1 : at < 0 ? 0 : -1) + n) % n); }
    else if (e.key === "Enter" && !ul.hidden && at >= 0) { e.preventDefault(); choose(rows()[at].textContent); }
    else if (e.key === "Escape" && !ul.hidden) { e.preventDefault(); e.stopPropagation(); shut(); }
  });
  input.placeholder ||= "Choose or type";
  return box;
}

export function formData(form) {
  const out = {};
  for (const el of form.elements) {
    if (!el.name) continue;
    if (el.type === "checkbox") out[el.name] = el.checked;
    else out[el.name] = el.value;
  }
  return out;
}

// busy disables a button while a promise runs.
export async function busy(btn, fn) {
  const old = btn.textContent;
  btn.disabled = true;
  btn.textContent = "";
  btn.append(h("span", { class: "spin" }, "⏳"), " Saving…");
  try { return await fn(); } finally { btn.disabled = false; btn.textContent = old; }
}

// sections splits a long page into parts, one shown at a time under a row of tabs. [parts] is [id, label, ...what it holds];
// a part with nothing in it is left out. The part that was open stays open when the page is drawn again.
const openPart = new Map();
// keepInView slides a row of tabs so the open one shows, with a little of the one before it.
export const keepInView = (row) => requestAnimationFrame(() => { const on = row.querySelector(".on"); if (on) row.scrollLeft = on.offsetLeft - row.offsetLeft - 44; });
export function sections(parts) {
  const list = parts.map(([id, name, ...body]) => [id, name, body.flat(Infinity).filter(Boolean)]).filter((p) => p[2].length);
  const at = location.hash, asked = new URLSearchParams(location.hash.split("?")[1] || "").get("part");
  const panes = list.map(([id, , body]) => h("div", { class: "stack part", role: "tabpanel", "data-part": id }, body));
  const tabs = list.map(([id, name]) => h("button", { type: "button", role: "tab", onclick: () => { openPart.set(at, id); show(id); } }, name));
  const row = h("div", { class: "tabs slide", role: "tablist" }, tabs);
  const show = (id) => { list.forEach((p, i) => { const on = p[0] === id; panes[i].hidden = !on; tabs[i].classList.toggle("on", on); tabs[i].setAttribute("aria-selected", String(on)); }); keepInView(row); };
  const first = openPart.get(at) || asked;
  if (list.length) show(list.some((p) => p[0] === first) ? first : list[0][0]);
  return h("div", { class: "parts" }, row, panes);
}

// strip is the pages of one section side by side, under the top bar: [icon, name, address, open?, how many].
export const strip = (items) => h("nav", { class: "strip", "aria-label": "Pages of this section" }, items.map(([ico, name, href, on, n]) =>
  h("a", { href, class: on ? "on" : "", "aria-current": on ? "page" : null }, h("span", { class: "ico" }, ico), name, n ? h("span", { class: "n" }, String(n)) : null)));

// listTabs splits a long list by where each thing stands, one part shown at a time: orders to pack, on the way, delivered.
// [parts] is [id, name, rows, count?]; the number beside a name says how many are there. [draw] builds what a part shows. The part picked
// stays picked while the app is open; until then the first with something in it shows.
const openList = new Map();
export const pickTab = (page, id) => openList.set(page, id);
export function listTabs(page, parts, draw) {
  const body = h("div", { role: "tabpanel" }), row = h("div", { class: "tabs list-tabs", role: "tablist" });
  const show = (id) => {
    const p = parts.find((x) => x[0] === id) || parts.find((x) => x[2].length) || parts[0];
    clear(row).append(...parts.map(([k, name, rows, count]) => h("button", { type: "button", role: "tab", "aria-selected": String(k === p[0]), class: k === p[0] ? "on" : "", onclick: () => { openList.set(page, k); show(k); } }, name, " ", h("span", { class: "n" }, String(count ?? rows.length)))));
    clear(body).append(...[draw(p[2], p[0])].flat().filter(Boolean));
    fold(body);
    keepInView(row);
  };
  show(openList.get(page));
  return h("div", null, row, body);
}
// fold shows the first 20 rows of a long list and a button for the rest.
export function fold(root) {
  for (const list of root.querySelectorAll(".list")) {
    const rows = [...list.children].slice(20);
    if (rows.length < 6 || list.dataset.folded) continue;
    list.dataset.folded = "1";
    rows.forEach((r) => { r.hidden = true; });
    const more = h("button", { type: "button", class: "btn small", onclick: () => {
      rows.splice(0, 50).forEach((r) => { r.hidden = false; });
      if (rows.length) more.textContent = `Show more (${rows.length} left)`; else more.remove();
    } }, `Show more (${rows.length} left)`);
    list.after(h("div", { class: "actions" }, more));
  }
}
// filled leaves out the parts with nothing in them (the first stays); useful says whether tabs would help at all.
export const filled = (parts) => parts.filter((p, i) => !i || p[2].length);
export const useful = (parts) => parts.length > 2 || (parts.length === 2 && parts[0][2].length !== parts[1][2].length);

// tools is a row of small pictures with their names, each leading to its page. The same on every page.
export const tools = (list) => h("div", { class: "tools" }, list.filter(Boolean).map(([ico, name, to]) =>
  h("a", { class: "tool", href: typeof to === "string" ? to : "#", onclick: typeof to === "function" ? (e) => { e.preventDefault(); to(); } : null }, h("span", { class: "ico" }, ico), h("span", null, name))));

// "1 day", "12 days", and "3–5 days" as it is.
export const nDays = (n) => `${n} ${String(n) === "1" ? "day" : "days"}`;
