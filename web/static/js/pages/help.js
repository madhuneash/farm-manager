// Help with a sick animal, a pest or a crop disease: describe it, add photos, and the AI helper finds the likely causes
// with organic and inorganic remedies. Answers stay on the record they are about.

import { api } from "../api.js";
import { h, clear, toast, confirmBox, fmtDate } from "../ui.js";
import { state, farmPath, isManager, enabledSpecies } from "../state.js";
import { query } from "../app.js";

// sellCard is the way onto the website shop from a record's own page.
export function sellCard(type, id) {
  return h("div", { class: "card" }, h("h2", null, "🛒 Sell on the website"), h("p", { class: "muted small" }, "Put it in your online shop. Its stock and details follow this record."),
    h("div", { class: "actions" }, h("a", { class: "btn", href: `#/shop?about=${type}:${id}` }, "Publish to website")));
}

const MAX_PHOTOS = 3;

// helpLink opens the questions about one record, a kind of animal, or the crops.
export function helpLink(type = "", id = "", name = "", cls = "btn") {
  return h("a", { class: cls, href: type ? `#/help/${type}/${id}?name=${encodeURIComponent(name)}` : "#/help" }, "🩺 Ask for help");
}

// helpCard is the way in on a record's own page.
export function helpCard(type, id, name) {
  return h("div", { class: "card" }, h("h2", null, "🩺 Something wrong, or a question?"),
    h("p", { class: "muted small" }, "Describe it or add a photo to get the likely cause and the remedies."), h("div", { class: "actions" }, helpLink(type, id, name)));
}

// photo resizes a picture to at most 1280 px as JPEG (which also drops where it was taken), small enough for the server.
async function photo(file) {
  const bmp = await createImageBitmap(file).catch(() => null);
  if (!bmp) throw new Error("That file isn't a photo the browser can read.");
  try {
    for (const [px, quality] of [[1280, 0.82], [1100, 0.72], [900, 0.6]]) {
      const scale = Math.min(1, px / Math.max(bmp.width, bmp.height));
      const c = h("canvas");
      c.width = Math.round(bmp.width * scale); c.height = Math.round(bmp.height * scale);
      c.getContext("2d").drawImage(bmp, 0, 0, c.width, c.height);
      const url = c.toDataURL("image/jpeg", quality);
      if (url.length < 800_000) return url;
    }
  } finally { bmp.close?.(); }
  throw new Error("That photo is too large. Try a smaller one.");
}

// What a question can be about: this farm's own kinds first, then every other animal the app knows, as a farmer may ask for a friend.
function groups() {
  const kind = (s, group) => ({ type: "species", id: s.id, name: s.name, icon: s.icon, group });
  const of = (s) => s.category === "poultry" ? "Poultry" : s.category === "livestock" ? "Livestock" : s.category === "fish_ornamental" ? "Ornamental fish" : "Fish and prawns for food";
  const others = state.species.filter((s) => !s.enabled).map((s) => kind(s, of(s)));
  return [...enabledSpecies().map((s) => kind(s, "On your farm")), { type: "crops", id: "", name: "Crops", icon: "🌾", group: "On your farm" }, { type: "species", id: "bees", name: "Bees", icon: "🐝", group: "On your farm" },
    ...["Poultry", "Livestock", "Fish and prawns for food", "Ornamental fish"].flatMap((g) => others.filter((x) => x.group === g))];
}

const BACK = { animal: (id) => `animal/${id}`, batch: (id) => `batch/${id}`, plot: (id) => `plot/${id}`, hive: (id) => `hive/${id}`, houseplant: (id) => `houseplant/${id}`,
  species: (id) => id === "bees" ? "apiary" : `animals?species=${id}`, crops: () => "crops" };

export async function helpPage(el, [type = "", id = ""]) {
  const known = groups().find((g) => g.type === type && g.id === id);
  const name = known?.name || query().get("name") || "";
  el.append(h("div", { class: "page-head" }, h("div", null,
    type && BACK[type] ? h("a", { href: "#/" + BACK[type](id), class: "small" }, "← Back") : null,
    h("h1", null, "🩺 Ask for help" + (name ? ": " + name : "")),
    h("p", { class: "sub" }, "Describe what is wrong or add a photo to get the likely cause and the remedies, organic and inorganic."))));

  let about = type ? { type, id } : null;
  let photos = [];
  const question = h("textarea", { rows: 4, maxlength: 1000, placeholder: "e.g. She is thin, has loose dung and pale gums. What should I do?" });
  const shots = h("div", { class: "photos", hidden: true });
  const file = h("input", { type: "file", accept: "image/*", multiple: true, hidden: true });
  const add = h("button", { type: "button", class: "btn", onclick: () => file.click() }, "📷 Add photos");
  const send = h("button", { type: "button", class: "btn primary" }, "🔎 Find the cause and remedy");
  const problem = h("p", { class: "error-text" });
  const all = groups();
  const aboutSel = h("select", { "aria-label": "What is it about?", onchange: () => { const g = all[aboutSel.value]; about = g ? { type: g.type, id: g.id } : null; draw(); } }, h("option", { value: "" }, "Choose an animal or crop"),
    [...new Set(all.map((g) => g.group))].map((name) => h("optgroup", { label: name }, all.map((g, i) => g.group === name ? h("option", { value: i }, `${g.icon} ${g.name}`) : null).filter(Boolean))));
  const answers = h("div", { class: "stack", style: { marginTop: "16px" } });

  const fail = (msg) => { problem.textContent = msg ? "⚠️ " + msg : ""; problem.hidden = !msg; };
  const draw = () => {
    shots.hidden = !photos.length;
    clear(shots).append(...photos.map((p) => h("figure", null, h("img", { src: p, alt: "Photo to send" }),
      h("figcaption", null, h("button", { type: "button", class: "link", onclick: () => { photos = photos.filter((x) => x !== p); draw(); } }, "✕ Remove")))));
    add.disabled = photos.length >= MAX_PHOTOS;
    send.disabled = !about || (!question.value.trim() && !photos.length);
  };
  question.addEventListener("input", draw);
  file.addEventListener("change", async () => {
    const files = [...file.files].slice(0, MAX_PHOTOS - photos.length);
    file.value = "";
    fail("");
    for (const f of files) {
      try { photos.push(await photo(f)); } catch (ex) { fail(ex.message); }
    }
    draw();
  });
  send.addEventListener("click", async () => {
    fail("");
    send.disabled = true;
    try {
      await api.post(farmPath("/help"), { subject_type: about.type, subject_id: about.id, question: question.value.trim(), language: "en", images: photos });
      question.value = ""; photos = [];
      await load();
    } catch (ex) { fail(ex.message); }
    draw();
  });

  el.append(h("div", { class: "card" }, h("div", { class: "form" },
    type ? null : h("div", null, h("label", null, "What is it about?", aboutSel),
      h("p", { class: "faint small" }, "For one animal, flock or plot, ask on its own page: its age and treatments then go with the question.")),
    h("label", null, "What do you see, or want to know?", question),
    shots, h("p", { class: "faint small" }, "Up to 3 photos, close and sharp, in daylight: the sore part, the leaf's both sides, or the whole animal."),
    h("div", { class: "row" }, add, send), file, problem,
    h("p", { class: "faint small" }, "The question, the photos and this record's details go to the AI helper, and crop photos to Pl@ntNet."))), answers);
  draw();
  fail("");

  const load = async () => {
    const list = await api.get(farmPath("/help" + (type ? `?subject_type=${type}&subject_id=${encodeURIComponent(id)}` : "")));
    clear(answers).append(h("h2", null, `Earlier questions${list.length ? ` (${list.length})` : ""}`));
    if (!list.length) answers.append(h("div", { class: "card" }, h("p", { class: "muted" }, "Nothing asked yet.")));
    list.forEach((q, i) => answers.append(card(q, i === 0, !type, load)));
    if (list.some((q) => q.status === "pending")) setTimeout(() => { if (document.body.contains(answers)) load().catch(() => {}); }, 5000);
  };
  await load();
}

function card(q, open, showLabel, reload) {
  const body = h("div");
  if (q.photos?.length) body.append(h("div", { class: "photos" }, q.photos.map((p) => h("figure", null,
    h("img", { src: farmPath(`/photos/${p}`), alt: "Photo sent with the question", loading: "lazy", onclick: (e) => window.open(e.target.src, "_blank") })))));
  if (q.status === "pending") body.append(h("div", { class: "rem" }, h("span", { class: "ico spin" }, "⏳"),
    h("div", null, "Looking for the answer. This can take a few minutes. You can leave this page: the answer is kept here.")));
  if (q.status === "failed") body.append(h("p", { class: "error-text" }, "⚠️ " + (q.error || "No answer came. Ask again.")));
  if (q.status === "done") body.append(answer(q.result || {}));
  if (q.status !== "pending" && isManager()) body.append(h("div", { class: "actions" }, h("button", { class: "btn small", onclick: async () => {
    if (!(await confirmBox("Delete this question?", "The answer and its photos are deleted too.", "Yes, delete"))) return;
    try { await api.del(farmPath(`/help/${q.id}`)); await reload(); } catch (ex) { toast("⚠️ " + ex.message, "err"); }
  } }, "🗑️ Delete")));
  const first = q.status === "done" ? q.result?.causes?.[0]?.name : "";
  return h("details", { class: "card", open: open || q.status === "pending" },
    h("summary", { style: { cursor: "pointer" } }, h("b", null, q.question || "Photo question"),
      h("div", { class: "faint small" }, [showLabel ? q.label : "", fmtDate(q.created_at.slice(0, 10)), first].filter(Boolean).join(" · "))), body);
}

const URGENCY = { now: "🔴 Act now", soon: "🟠 Act within 2 or 3 days", watch: "🟡 Keep watching", none: "🟢 Nothing to worry about" };
const KIND = { disease: "Disease", pest: "Pest", parasite: "Parasite", deficiency: "Lack of a nutrient", injury: "Injury", weather: "Weather", poisoning: "Poisoning", care: "Care" };
const LIKELY = { high: "Very likely", medium: "Possible", low: "Less likely" };

function answer(r) {
  const sec = (title, body) => h("div", { style: { marginTop: "16px" } }, h("h3", null, title), body);
  const points = (title, list) => list?.length ? sec(title, h("ul", null, list.map((x) => h("li", null, x)))) : null;
  const line = (name, text) => text ? h("div", { class: "small" }, h("span", { class: "faint" }, name + ": "), text) : null;
  const remedies = (title, list) => list?.length ? sec(title, h("div", { class: "grid cols-2" }, list.map((m) => h("div", { class: "fact" },
    h("b", null, m.name), m.for ? h("div", { class: "faint small" }, m.for) : null,
    m.vet ? h("div", { class: "small" }, h("b", null, "⚕️ Only as a vet prescribes")) : null,
    line("Amount", m.amount), line("How to use", m.how), line("⏳ Waiting time", m.wait), line("🧤 Safety", m.safety))))) : null;
  const sources = (r.sources || []).filter((s) => /^https?:\/\//.test(s.url));
  const showUrgency = r.urgency && (r.urgency !== "none" || r.causes?.length);
  return h("div", { class: "advice" },
    r.photo_unread ? h("p", { class: "error-text" }, "📷 The AI helper could not see the photo. This answer comes only from the words and the records: describe the marks, colours and swelling, and ask again.") : null,
    showUrgency ? h("p", null, h("b", null, URGENCY[r.urgency]), r.urgency_why ? h("span", { class: "small" }, ` ${r.urgency_why}`) : null) : null,
    h("p", null, r.summary),
    points("Do this now", r.do_now),
    r.causes?.length ? sec("What it may be", h("div", { class: "grid cols-2" }, r.causes.map((c) => h("div", { class: "fact" }, h("b", null, c.name),
      h("div", { class: "faint small" }, [LIKELY[c.likelihood], KIND[c.kind], c.english !== c.name ? c.english : ""].filter(Boolean).join(" · ")),
      c.why ? h("div", { class: "small" }, c.why) : null,
      c.check?.length ? h("div", { class: "small", style: { marginTop: "6px" } }, h("span", { class: "faint" }, "🔍 To be sure, check"), h("ul", null, c.check.map((x) => h("li", null, x)))) : null)))) : null,
    r.unchecked ? h("p", { class: "error-text" }, "⚠️ No web page could be checked for this answer, so amounts of medicines and sprays are left out. Ask a vet or an agriculture officer.") : null,
    remedies("🌿 Organic and home remedies", r.organic),
    remedies("💊 Medicines and chemicals", r.inorganic),
    points("🚫 Avoid", r.avoid),
    points("To prevent it", r.prevention),
    points("For a surer answer", r.ask),
    sources.length ? sec("Where this comes from", h("ul", { class: "small" }, sources.map((s) => h("li", null, h("a", { href: s.url, target: "_blank", rel: "noopener noreferrer" }, s.title || new URL(s.url).host))))) : null,
    h("p", { class: "faint small", style: { marginTop: "12px" } }, "The AI helper can be wrong. Check with a vet before giving a medicine, and follow the label of every spray."));
}
