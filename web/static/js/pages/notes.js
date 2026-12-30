// Reminders people write themselves ("Replace the queen tomorrow at 7"), on an animal, flock, hive, plot,
// house plant, compost bed or fodder store, or on the farm. Done, snoozed and cancelled ones stay in the history.

import { api } from "../api.js";
import { h, clear, modal, confirmBox, toast, field, formData, busy, empty, fmtDate, relDays, today } from "../ui.js";
import { farmPath } from "../state.js";

const SUGGEST = {
  hive: ["Replace the queen", "Check for queen cells", "Add a super", "Feed sugar syrup", "Treat for mites", "Harvest honey"],
  animal: ["Deworm", "Vaccinate", "Pregnancy check", "Hoof trim", "Call the vet"],
  batch: ["Vaccinate", "Deworm", "Change the litter", "Grade by size", "Clean the water tank", "Sell"],
  plot: ["Spray", "Weed", "Apply fertilizer", "Check for pests", "Harvest", "Prepare the land"],
  houseplant: ["Repot", "Prune", "Check for pests", "Take cuttings", "Move to more light"],
  store: ["Turn the heap", "Check moisture", "Harvest compost", "Seal the pit", "Buy more fodder"],
  farm: ["Pay the feed supplier", "Renew a licence", "Call the vet", "Service the pump", "Buy feed"],
};
const REPEATS = [["none", "Once"], ["daily", "Every day"], ["weekly", "Every week"], ["monthly", "Every month"], ["yearly", "Every year"], ["days", "Every few days"]];
const ROUTE = { animal: "animal", batch: "batch", hive: "hive", plot: "plot", houseplant: "houseplant", store: "store" };

function plusDays(n) {
  const d = new Date(today() + "T00:00:00");
  d.setDate(d.getDate() + n);
  return d.toISOString().slice(0, 10);
}

// "Tomorrow · 07:00 · every week · for Ravi"
export function noteWhen(n) {
  const rep = n.repeats === "days" ? `every ${n.repeat_days} days` : n.repeats && n.repeats !== "none" ? (REPEATS.find((r) => r[0] === n.repeats) || [, ""])[1].toLowerCase() : "";
  return [relDays(n.due_on), n.due_time, rep, n.assigned_name ? `for ${n.assigned_name}` : ""].filter(Boolean).join(" · ");
}

async function done(n, after) {
  const r = await api.post(farmPath(`/notes/${n.id}/done`));
  toast(r.next ? `✅ Done. Next one: ${fmtDate(r.next.due_on)}` : `✅ Done: ${n.title}`, "ok");
  after();
}

async function snooze(n, days, after) {
  const day = plusDays(days);
  await api.post(farmPath(`/notes/${n.id}/snooze`), { due_on: day, due_time: n.due_time });
  toast(`⏰ Moved to ${fmtDate(day)}`, "ok");
  after();
}

function noteRow(n, after, showSubject) {
  const overdue = n.days_left < 0;
  return h("div", { class: "rem " + (overdue ? "alert" : n.days_left === 0 ? "warn" : "info"), style: { alignItems: "flex-start" } },
    h("span", { class: "ico" }, overdue ? "🔴" : "🔔"),
    h("div", { class: "words" },
      h("div", { style: { fontWeight: 700 } }, n.title),
      showSubject && n.subject_type !== "farm" ? h("div", null, ROUTE[n.subject_type] ? h("a", { href: `#/${ROUTE[n.subject_type]}/${n.subject_id}` }, n.subject_label) : n.subject_label) : null,
      h("div", { class: "faint" }, noteWhen(n)),
      n.note ? h("div", { class: "faint", style: { whiteSpace: "pre-wrap" } }, n.note) : null),
    n.status === "open" ? h("div", { class: "actions", style: { margin: 0 } },
      h("button", { class: "btn small primary", onclick: () => done(n, after) }, "✔ Done"),
      h("button", { class: "btn small", title: "Move to tomorrow", onclick: () => snooze(n, 1, after) }, "⏰ Tomorrow"),
      h("button", { class: "btn small", title: "Edit", onclick: () => noteModal({ type: n.subject_type, id: n.subject_id, label: n.subject_label }, n, after) }, "✏️")) : null);
}

// noteModal adds a reminder (existing null) or changes one.
export function noteModal(subject, existing, onSaved) {
  const n = existing || {};
  const titleIn = field("title", "Remind me to…", { picks: "title", value: n.title || "", required: true, placeholder: "Replace the queen" });
  const chips = existing ? null : h("div", { class: "chips" }, (SUGGEST[subject.type] || SUGGEST.farm).map((s) =>
    h("button", { type: "button", class: "chip", onclick: () => { titleIn.querySelector("input").value = s; } }, s)));
  const dayIn = field("due_on", "Day", { type: "date", value: n.due_on || plusDays(1), required: true });
  const dayChips = h("div", { class: "chips" }, [["Today", 0], ["Tomorrow", 1], ["In 3 days", 3], ["Next week", 7], ["In a month", 30]].map(([l, d]) =>
    h("button", { type: "button", class: "chip", onclick: () => { dayIn.querySelector("input").value = plusDays(d); } }, l)));
  const every = field("repeat_days", "Every how many days", { picks: "days", type: "number", min: 1, max: 366, value: n.repeat_days || "" });
  const repeat = field("repeats", "Repeat", { options: REPEATS, value: n.repeats || "none" });
  const showEvery = () => { every.style.display = repeat.querySelector("select").value === "days" ? "" : "none"; };
  repeat.querySelector("select").addEventListener("change", showEvery);
  const save = h("button", { class: "btn primary", type: "submit" }, "Save");
  const cancelBtn = existing ? h("button", { class: "btn danger", type: "button", onclick: async () => {
    if (!(await confirmBox("Cancel this reminder?", "It stays in the history, marked cancelled.", "Cancel it"))) return;
    await api.del(farmPath(`/notes/${n.id}`));
    toast("Reminder cancelled", "ok");
    m.close();
    onSaved();
  } }, "🗑️ Cancel reminder") : null;
  const form = h("form", { class: "form" },
    titleIn, chips,
    h("div", { class: "two" }, dayIn, field("due_time", "Time (optional)", { type: "time", value: n.due_time || "" })),
    dayChips,
    h("div", { class: "two" }, repeat, every),
    field("note", "Note (optional)", { type: "textarea", value: n.note || "" }),
    h("div", { class: "actions" }, save, cancelBtn));
  showEvery();
  const m = modal({ title: (existing ? "Edit reminder" : "New reminder") + (subject.type !== "farm" && subject.label ? ` · ${subject.label}` : ""), icon: "🔔", body: form });
  form.onsubmit = (e) => {
    e.preventDefault();
    const d = formData(form);
    const body = { ...d, repeat_days: d.repeats === "days" ? Number(d.repeat_days) : 0, subject_type: subject.type, subject_id: subject.id || "" };
    busy(save, async () => {
      if (existing) await api.put(farmPath(`/notes/${n.id}`), body);
      else await api.post(farmPath("/notes"), body);
      toast(existing ? "🔔 Reminder changed" : "🔔 Reminder saved", "ok");
      m.close();
      onSaved();
    }).catch((err) => toast(err.message, "error"));
  };
}

// notesCard shows one thing's open reminders on its page, with an Add button.
export function notesCard(subject) {
  const list = h("div", { class: "list" });
  const card = h("div", { class: "card" },
    h("div", { class: "row", style: { justifyContent: "space-between" } },
      h("h2", null, "🔔 Reminders"),
      h("button", { class: "btn small", onclick: () => noteModal(subject, null, load) }, "＋ Add")),
    list);
  async function load() {
    const notes = await api.get(farmPath(`/notes?subject_type=${subject.type}&subject_id=${subject.id}`));
    clear(list);
    if (!notes.length) list.append(h("p", { class: "faint" }, "No reminders. Add one, like \"Replace the queen tomorrow\"."));
    else notes.forEach((n) => list.append(noteRow(n, load, false)));
  }
  load().catch((err) => list.append(h("p", { class: "error-text" }, err.message)));
  return card;
}

// remindersPage lists every reminder on the farm: open ones soonest first, then the history.
export async function remindersPage(el) {
  let history = false;
  const body = h("div");
  const tabs = h("div", { class: "chips" });
  const load = async () => {
    const notes = await api.get(farmPath(`/notes?status=${history ? "done" : "open"}`));
    clear(tabs).append(
      h("button", { class: "chip" + (history ? "" : " on"), onclick: () => { history = false; load(); } }, "Open"),
      h("button", { class: "chip" + (history ? " on" : ""), onclick: () => { history = true; load(); } }, "Done and cancelled"));
    clear(body);
    if (!notes.length) {
      body.append(empty(history ? "📭" : "🔔", history ? "Nothing finished yet." : "No reminders. Add one here or on any animal, hive, plot or plant."));
      return;
    }
    body.append(h("div", { class: "list" }, notes.map((n) => history
      ? h("div", { class: "rem info" },
          h("span", { class: "ico" }, n.status === "done" ? "✅" : "✖️"),
          h("div", { style: { flex: 1 } }, h("div", { style: { fontWeight: 700 } }, n.title),
            h("div", { class: "faint" }, [n.subject_type !== "farm" ? n.subject_label : "", `due ${fmtDate(n.due_on)}`, n.status === "done" ? `done ${fmtDate((n.done_at || "").slice(0, 10))}` : "cancelled"].filter(Boolean).join(" · ")),
            n.note ? h("div", { class: "faint" }, n.note) : null))
      : noteRow(n, load, true))));
  };
  el.append(h("div", { class: "card" },
    h("div", { class: "row", style: { justifyContent: "space-between" } },
      h("h1", null, "🔔 Reminders"),
      h("button", { class: "btn primary", onclick: () => noteModal({ type: "farm", id: "", label: "" }, null, load) }, "＋ New reminder")),
    h("p", { class: "faint" }, "Notes for yourself and the team, with a day and time. They show on the dashboard when they are near, and on the phone as a notice at their time."),
    tabs, body));
  await load();
}
