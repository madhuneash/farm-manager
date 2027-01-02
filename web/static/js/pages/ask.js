// "Ask your farm": questions about the farm's own records, answered by the AI the farmer set up. The conversation stays in
// this tab and is gone when it is closed. The one thing an answer can change is to add a reminder, which is shown from what was saved.

import { api } from "../api.js";
import { h, clear, fmtDate, busy, toast } from "../ui.js";
import { state, farmPath } from "../state.js";
import { sayDraft } from "./improve.js";

const IDEAS = ["What needs doing today?", "How much feed is left?", "Which animals need a vaccine soon?", "How are my crops doing?", "Remind me to clean the shed tomorrow", "We used 5 kg of feed today"];
let log = [], farm = "", waiting = false, slow = false;

export async function askPage(el) {
  if (farm !== state.farm.id) { farm = state.farm.id; log = []; }
  const list = h("div", { class: "ask-log", role: "log", "aria-live": "polite" });
  const text = h("textarea", { rows: 2, maxlength: 1500, placeholder: "Type your question", "aria-label": "Your question", onkeydown: (e) => { if (e.key === "Enter" && !e.shiftKey && !e.isComposing) { e.preventDefault(); send(text.value); } } });
  const go = h("button", { class: "btn primary" }, "Ask");
  const again = h("button", { type: "button", class: "btn small", onclick: () => { log = []; draw(); } }, "↺ Start again");
  el.append(h("div", { class: "page-head" }, h("div", null, h("h1", null, "💬 Ask your farm"), h("p", { class: "sub" }, "Answers come from your own records.")), again));
  if (!state.meta.agent_chat) {
    el.append(h("div", { class: "card" }, h("p", null, document.querySelector("meta[name=farm-demo]") ? "The online demo has no AI connected. In your own Farm Manager you can ask things like \"How much feed is left?\", with your own AI key or a model on your computer." : "This needs an AI. Add your own key for Claude, OpenAI or Gemini, or a model on this computer, to the settings file (.env), then restart Farm Manager. The steps are in docs/AGENT.md.")));
    return;
  }
  el.append(h("div", { class: "card" }, list, h("form", { class: "ask-form", onsubmit: (e) => { e.preventDefault(); send(text.value); } }, text, go),
    h("p", { class: "faint" }, "It can make mistakes, so check anything important. It can add reminders, print address labels and fill in an entry for you to save, and nothing else.")));

  function draw(problem) {
    again.style.display = log.length ? "" : "none";
    clear(list).append(...log.map((m) => h("div", { class: "ask-say" + (m.role === "user" ? " mine" : "") }, m.text,
      m.reminders?.map((r) => h("div", { class: "ask-saved" }, "🔔 Reminder added: ", h("strong", null, r.title), " · ", [fmtDate(r.due_on), r.due_time, r.about].filter(Boolean).join(" · "))),
      m.entry ? h("button", { type: "button", class: "btn small primary", style: { marginTop: "8px" }, onclick: (e) => busy(e.currentTarget, () => sayDraft(m.entry).catch((ex) => toast(ex.message, "bad"))) }, "✍️ Check and save the entry") : null,
      m.used?.length ? h("div", { class: "faint" }, "Looked at: " + m.used.join(", ")) : null)));
    if (waiting) list.append(h("div", { class: "ask-say" }, slow ? "⏳ Still waiting. The AI does one job at a time, so it may be finishing another one first. You can leave this open for up to 4 minutes." : "🔎 Looking through your records…"));
    if (problem) list.append(h("p", { class: "error-text", role: "alert" }, problem));
    if (!log.length && !waiting) list.append(h("div", { class: "chips" }, IDEAS.map((q) => h("button", { type: "button", class: "chip", onclick: () => send(q) }, q))));
    go.disabled = waiting;
    if (log.length) list.lastElementChild?.scrollIntoView({ block: "nearest" });
  }

  async function send(q) {
    q = q.trim();
    if (!q || waiting) return;
    const mine = farm;
    waiting = true;
    text.value = "";
    log.push({ role: "user", text: q });
    draw();
    let problem = "";
    const timer = setTimeout(() => { slow = true; if (list.isConnected) draw(); }, 30000);
    try {
      const a = await api.post(farmPath("/ask"), { turns: log.slice(-11).map(({ role, text }) => ({ role, text })) });
      if (mine === farm) log.push({ role: "assistant", ...a });
    } catch (ex) {
      problem = ex.message;
      if (mine === farm) log.pop();
      text.value = q;
    } finally { clearTimeout(timer); waiting = slow = false; }
    if (list.isConnected) { draw(problem); text.focus(); }
  }
  draw();
}
