// The pages in Tamil or Hindi. Every text goes through said() as it is put on the page; what has no translation stays English.
const KEY = "fm-language";
export const LANGUAGES = [["en", "English"], ["ta", "தமிழ்"], ["hi", "हिन्दी"]];
export const language = () => { const v = localStorage.getItem(KEY) || ""; return LANGUAGES.some(([k]) => k === v) ? v : "en"; };
export const locale = () => ({ ta: "ta-IN-u-nu-latn", hi: "hi-IN-u-nu-latn" })[language()];
export function speak(lang) { localStorage.setItem(KEY, lang); location.reload(); }

let exact = null, patterns = [];
const known = new Map();
const escaped = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

export async function loadWords(folder) {
  const lang = language();
  document.documentElement.lang = lang;
  if (lang === "en") return;
  try {
    const all = await (await fetch(`${folder}/words-${lang}.json`)).json();
    exact = new Map();
    for (const [en, to] of Object.entries(all)) {
      if (!/\{\d\}/.test(en)) { exact.set(en, to); continue; }
      const parts = en.split(/\{(\d)\}/), fixed = parts.filter((_, i) => i % 2 === 0), longest = fixed.reduce((a, b) => b.length > a.length ? b : a, "");
      if (longest.trim().length > 2) patterns.push({ longest, size: fixed.join("").length, order: parts.filter((_, i) => i % 2), to, en: new RegExp("^" + fixed.map(escaped).join("([^]+?)") + "$") });
    }
    patterns.sort((a, b) => b.size - a.size); // the closest match first
  } catch { exact = null; return; }
  // Text put straight into an element (a message under a form, say) is translated too.
  const own = Object.getOwnPropertyDescriptor(Node.prototype, "textContent");
  Object.defineProperty(Element.prototype, "textContent", { ...own, set(v) { own.set.call(this, this.dataset?.own === undefined ? said(v) : v); } });
}

// A short pattern ("Open {}") only fits a number, a known word or a name, not the start of some other sentence.
const fits = (p, m) => p.size > 12 || m.slice(1).every((x) => !/[A-Za-z]{2}/.test(x) || part(x) !== x || /^[A-Z0-9]\S*( \S+){0,2}$/.test(x));

function find(s) {
  for (const p of patterns) {
    if (!s.includes(p.longest)) continue;
    const m = p.en.exec(s);
    if (m && fits(p, m)) return p.to.replace(/\{(\d)\}/g, (_, n) => { const i = p.order.indexOf(n); return i < 0 ? "" : part(m[i + 1]); });
  }
}
const part = (s) => exact.get(s) || exact.get(s[0]?.toUpperCase() + s.slice(1)) || s;

// said is the text in the chosen language. Signs around it (an icon, a full stop, a "+") stay as they are.
export function said(text) {
  if (!exact || typeof text !== "string" || !/[A-Za-z]{2}/.test(text)) return text;
  let out = known.get(text);
  if (out !== undefined) return out;
  const [, before, s, after] = /^([^\p{L}\p{N}]*)([^]*?)([\s.:!?…▾▴→]*)$/u.exec(text), end = after.trim(), whole = text.trim();
  const edge = (x) => text.match(/^\s*/)[0] + x + text.match(/\s*$/)[0];
  if ((out = exact.get(whole)) !== undefined) out = edge(out);
  else if ((out = exact.get(s + end)) !== undefined) out = before + out + text.match(/\s*$/)[0];
  else if ((out = exact.get(s)) !== undefined) out = before + out + after;
  else if ((out = exact.get(s + ".")?.replace(/[.।]$/, "")) !== undefined) out = before + out + after;
  else if (s.includes(" · ")) out = before + s.split(" · ").map((x) => said(x)).join(" · ") + after;
  else if ((out = find(whole)) !== undefined) out = edge(out);
  else if ((out = find(s + end)) !== undefined) out = before + out + text.match(/\s*$/)[0];
  else if ((out = find(s)) !== undefined) out = before + out + after;
  else if (/[.?!] [A-Z]/.test(s)) out = before + s.split(/(?<=[.?!]) (?=[A-Z])/).map((x) => said(x)).join(" ") + after;
  else out = text;
  if (known.size > 4000) known.clear();
  known.set(text, out);
  return out;
}

// picker is the language choice, each language in its own letters.
export function picker(h, cls) {
  return h("select", { class: cls, "aria-label": "Language / மொழி / भाषा", onchange: (e) => speak(e.target.value) },
    LANGUAGES.map(([k, name]) => h("option", { value: k, selected: k === language() }, name)));
}
