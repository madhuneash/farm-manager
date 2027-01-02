// Today's tasks (only what someone asked to be reminded of) and, behind the bell, the alerts: disease news, vaccination,
// government help, and what the farm's own records say. Each finding shows the day it was published.

import { api } from "../api.js";
import { h, toast, fmtDate, relDays, today } from "../ui.js";
import { farmPath } from "../state.js";
import { rerender } from "../app.js";
import { noteModal } from "./notes.js";
import { remindersList } from "./dashboard.js";

export const PARTS = [["disease", "🦠", "Disease"], ["vaccination", "💉", "Vaccination"], ["scheme", "🏛️", "Subsidies and schemes"], ["care", "🚜", "Farm care"]];
const BY_KIND = { note: "task", disease: "disease", vaccine_due: "vaccination", benefit: "scheme" };
export const groupOf = (r) => r.group || BY_KIND[r.kind] || "care";
export const isCamp = (b) => b.kind === "vaccination_camp" || b.kind === "health_camp";

// "Published 3 Dec 2026", or when it was found where the source gave no date.
export const publishedLine = (f) => f.reported_on ? `Published ${fmtDate(f.reported_on)}` : `No date given. Found ${fmtDate((f.found_at || "").slice(0, 10))}`;
const dayOf = (f) => f.reported_on || (f.found_at || "").slice(0, 10);
export const newestFirst = (list) => [...list].sort((a, b) => dayOf(b).localeCompare(dayOf(a)));

// fold is a card whose heading folds it away; whether it is open is remembered in this browser.
export function fold(name, title, count, ...body) {
  const key = "fm.fold." + name;
  const el = h("details", { class: "card fold", open: localStorage.getItem(key) !== "closed" },
    h("summary", null, h("h2", null, title, h("span", { class: "spacer" }), count ? h("span", { class: "pill" }, count) : null)), body);
  el.addEventListener("toggle", () => localStorage.setItem(key, el.open ? "open" : "closed"));
  return el;
}

function taskRow(r) {
  const late = r.days_left < 0;
  const act = async (e, path, body, msg) => {
    e.target.disabled = true;
    try { await api.post(farmPath(`/notes/${r.note_id}/${path}`), body); toast(msg, "ok"); rerender(); } catch (ex) { toast(ex.message, "err"); e.target.disabled = false; }
  };
  const tomorrow = () => { const d = new Date(today() + "T12:00:00"); d.setDate(d.getDate() + 1); return d.toISOString().slice(0, 10); };
  return h("div", { class: "rem task " + (late ? "alert" : r.days_left === 0 ? "warn" : "info") },
    h("div", { class: "grow" }, h("div", { style: { fontWeight: 700 } }, r.subject_id ? h("a", { href: `#/${r.subject_type}/${r.subject_id}` }, r.title) : r.title),
      h("div", { class: "small " + (late ? "neg" : "muted") }, [relDays(r.date), r.time].filter(Boolean).join(" · ")),
      r.detail ? h("div", { class: "small", style: { whiteSpace: "pre-wrap" } }, r.detail) : null),
    r.note_id ? h("div", { class: "actions", style: { margin: 0 } },
      h("button", { class: "btn small primary", onclick: (e) => act(e, "done", {}, `✅ Done: ${r.title}`) }, "✔ Done"),
      r.days_left <= 0 ? h("button", { class: "btn small", onclick: (e) => act(e, "snooze", { due_on: tomorrow(), due_time: r.time || "" }, "⏰ Moved to tomorrow") }, "⏰ Tomorrow") : null) : null);
}

const MOST_TASKS = 4; // Home shows the next few; the Reminders page has them all

export function tasksCard(reminders) {
  const now = reminders.filter((r) => groupOf(r) === "task" && r.days_left <= 0);
  const urgent = reminders.filter((r) => r.level === "alert" && groupOf(r) !== "task").length;
  return h("div", { class: "card" }, h("h2", null, "📋 Today's tasks", h("span", { class: "spacer" }), now.length ? h("span", { class: "pill" }, now.length) : null),
    now.length ? h("div", { class: "list" }, now.slice(0, MOST_TASKS).map(taskRow)) : h("p", { class: "muted" }, urgent ? "No tasks of yours for today, but look at the alerts." : "No tasks for today."),
    urgent ? h("p", null, h("a", { href: "#/health" }, `🔔 ${urgent} urgent ${urgent === 1 ? "alert" : "alerts"}`)) : null,
    h("div", { class: "actions" }, h("button", { class: "btn small primary", onclick: () => noteModal({ type: "farm", id: "", label: "" }, null, rerender) }, "＋ Add a task"),
      h("a", { class: "btn small", href: "#/reminders" }, now.length > MOST_TASKS ? `All ${now.length} tasks` : "All reminders")));
}

// alertsSheet is what the bell opens: the way into each kind of alert, then what is late or urgent.
export function alertsSheet(reminders) {
  const urgent = reminders.filter((r) => r.level === "alert");
  return [h("div", { class: "list" }, PARTS.map(([k, ico, name]) => {
    const n = reminders.filter((r) => groupOf(r) === k).length;
    return h("a", { class: "item", href: "#/health?tab=" + k }, h("span", { class: "ico" }, ico), h("div", { class: "main-text" }, h("div", { class: "title" }, name)),
      n ? h("span", { class: "pill" }, n) : h("span", { class: "faint" }, "None"));
  })), h("div", null, h("h3", null, "Needs attention"), urgent.length ? remindersList(urgent, 12) : h("p", { class: "muted" }, "All quiet. Nothing is late."))];
}

export const careList = (reminders) => remindersList(reminders.filter((r) => groupOf(r) === "care"));
