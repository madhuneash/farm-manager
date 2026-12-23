// The Notes card on an animal, flock, hive, plot, house plant, store or stock item: anything worth remembering about
// it. Reminders (notes.js) have a day to be done; these don't. The farmer's assistant can read them.

import { api } from "../api.js";
import { h, clear, modal, confirmBox, toast, field, formData, busy, fmtDate } from "../ui.js";
import { farmPath } from "../state.js";

const url = (id = "") => farmPath("/written-notes" + (id ? "/" + id : ""));

function noteForm(subject, n, done) {
  const err = h("p", { class: "error-text" });
  const save = h("button", { class: "btn primary" }, "Save");
  const drop = async () => {
    if (!(await confirmBox("Remove this note?", "It is taken off this page on every device.", "Remove"))) return;
    try { await api.del(url(n.id)); m.close(); toast("Note removed"); done(); } catch (ex) { err.textContent = ex.message; }
  };
  const form = h("form", { class: "form" },
    field("text", "Note", { type: "textarea", value: n?.text || "", required: true }), err,
    h("div", { class: "modal-foot" },
      n ? h("button", { type: "button", class: "btn danger", onclick: drop }, "🗑️ Remove") : null,
      h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), save));
  const box = form.querySelector("textarea");
  box.rows = 6;
  box.maxLength = 4000;
  const id = crypto.randomUUID?.() || ""; // one id for this form, so a second click can't save it twice
  const m = modal({ title: `${n ? "Edit note" : "New note"} · ${subject.label}`, icon: "📝", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const { text } = formData(form);
    try {
      await busy(save, () => n ? api.put(url(n.id), { text }) : api.post(url(), { id, subject_type: subject.type, subject_id: subject.id, text }));
      m.close(); toast(n ? "📝 Note changed" : "📝 Note saved"); done();
    } catch (ex) { err.textContent = ex.message; }
  });
  box.focus();
}

// writtenCard shows one thing's notes, newest first, with an Add button. subject: { type, id, label }.
export function writtenCard(subject) {
  const list = h("div", { class: "list" }), title = h("h2", null, "📝 Notes");
  async function load() {
    const notes = await api.get(url() + `?subject_type=${subject.type}&subject_id=${subject.id}`);
    title.textContent = "📝 Notes" + (notes.length ? ` (${notes.length})` : "");
    clear(list);
    if (!notes.length) list.append(h("p", { class: "faint" }, "No notes yet. Write down anything worth remembering, such as habits or what the vet said."));
    for (const n of notes) list.append(h("div", { class: "rem info", style: { alignItems: "flex-start" } },
      h("div", { style: { flex: 1, minWidth: 0 } },
        h("div", { style: { whiteSpace: "pre-wrap", overflowWrap: "anywhere" } }, n.text),
        h("div", { class: "faint small" }, [fmtDate(n.created_at.slice(0, 10)), n.created_by_name, n.updated_at && `changed ${fmtDate(n.updated_at.slice(0, 10))}`].filter(Boolean).join(" · "))),
      h("button", { class: "btn small", "aria-label": "Edit note", onclick: () => noteForm(subject, n, refresh) }, "✏️ Edit")));
  }
  const refresh = () => load().catch((ex) => clear(list).append(h("p", { class: "error-text" }, ex.message)));
  refresh();
  return h("div", { class: "card" },
    h("div", { class: "row", style: { justifyContent: "space-between" } }, title,
      h("button", { class: "btn small", onclick: () => noteForm(subject, null, refresh) }, "＋ Add a note")),
    list);
}
