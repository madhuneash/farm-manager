// Sell elsewhere: which online markets take each product, whether its photos are right, and the words ready to post.

import { api } from "../api.js";
import { h, clear, modal, field, formData, busy, toast, empty, money, listTabs } from "../ui.js";
import { farmPath, cur } from "../state.js";

const at = (p = "") => farmPath("/shop" + p);
const SAYS = { yes: ["✅", "Can sell"], check: ["⚠️", "Check first"], no: ["⛔", "Not allowed"] };
const put = (el, ...parts) => el.append(...parts.flat(9).filter((x) => x != null && x !== false));
const link = (url, text) => h("a", { href: url, target: "_blank", rel: "noopener" }, text);
const SERVICES = { gemini: ["Gemini", "aistudio.google.com", "Gemini needs billing turned on for pictures. About 3 US cents each."], openai: ["OpenAI", "platform.openai.com", "OpenAI may ask you to verify your organization first. It bills you for each picture."] };
const host = (u) => { try { return new URL(u).hostname.replace(/^www\./, ""); } catch { return "source"; } };
const DETAILS = {
  amazon: [["brand", "Brand", "Write Generic if it has none"], ["mrp", "Maximum retail price printed on the pack", ""], ["net_weight", "Net weight or volume", "For example 1 litre"], ["barcode", "Barcode number, if it has one", ""]],
  indiamart: [["min_order", "Smallest order", "For example 50 kg"]], facebook: [], instagram: [],
};

let view = null, redraw = null;

export async function markets(el, { shrink, sell }) {
  const box = h("div");
  el.append(box);
  const load = async (v) => { view = v || await api.get(at("/markets")); if (box.isConnected) draw(); };
  // While the agent works, the page asks again by itself; an open form is left alone and told too.
  const busyNow = () => view.products.some((p) => p.status === "looking" || p.photos.some((x) => x.status === "looking" || (view.can_ask && !x.status)) || p.posts.some((x) => x.writing)) || view.ideas.some((g) => g.items.some((i) => i.status === "looking"));
  let timer = 0;
  const draw = () => {
    put(clear(box), 
      view.can_ask ? null : h("div", { class: "card small", style: { marginBottom: "14px" } }, "ℹ️ The fixed rules are used here. Set up an AI model and the agent also checks each product and photo."),
      listTabs("markets", [["products", "In your shop", view.products], ["ideas", "More to sell", view.ideas], ["accounts", "Your accounts", view.markets]], (rows, k) => k === "products" ? products(rows, { load, shrink }) : k === "ideas" ? ideas(rows, { load, sell }) : accounts(rows, { load })));
    redraw?.();
    clearTimeout(timer);
    if (busyNow()) timer = setTimeout(() => box.isConnected && load().catch(() => {}), 5000);
  };
  await load();
}

const post = (p, m) => p.posts.find((x) => x.market === m.id);
const verdict = (p, m) => p.verdicts.find((v) => v.market === m.id);

function agentLine(p, load) {
  if (p.status === "looking") return h("p", { class: "small muted", role: "status" }, "🔎 The agent is checking the markets' rules. It can take several minutes.");
  const again = view.can_ask ? h("button", { class: "btn small", onclick: (e) => busy(e.currentTarget, async () => { try { await load(await api.post(at("/markets/check"), { name: p.name, category: p.category, again: true })); } catch (ex) { toast(ex.message, "bad"); } }) }, p.status === "done" ? "🔎 Check again" : "🔎 Ask the agent") : null;
  return h("div", null,
    p.status === "failed" ? h("p", { class: "small warn-text" }, "The agent couldn't check it: " + p.error) : null,
    p.what ? h("p", { class: "small muted" }, "The agent says it is " + p.what + ".") : null,
    p.papers.length ? h("p", { class: "small" }, "📄 Papers to have: " + p.papers.join(", ")) : null,
    p.tips.length ? h("ul", { class: "small", style: { margin: "4px 0 8px", paddingLeft: "18px" } }, p.tips.map((t) => h("li", null, t))) : null,
    p.sources.length ? h("p", { class: "small muted" }, "From: ", p.sources.slice(0, 4).map((s, i) => [i ? " · " : "", link(s.url, s.title || host(s.url))])) : null, again);
}

const answers = (p, button) => h("div", { class: "market-list" }, view.markets.map((m) => {
  const v = verdict(p, m), [icon, text] = SAYS[v.answer];
  return h("div", { class: "market-row" }, h("span", { class: "market-icon", "aria-hidden": "true" }, m.icon),
    h("div", null, h("b", null, m.name), h("div", { class: "small" }, icon + " " + text + ". ", h("span", { class: "muted" }, v.why), v.source ? [" ", link(v.source, "See the rule")] : null)), button ? button(m, v) : null);
}));

function products(rows, on) {
  if (!rows.length) return h("div", { class: "card" }, empty("🌐", "Put a product in your shop first. Then you can see where else it can be sold."));
  return h("div", { class: "grid cols-2" }, rows.map((p) => h("div", { class: "card" },
    h("div", { class: "row" }, p.photos.length ? h("img", { class: "list-pic", src: at("/photos/" + p.photos[0].id), alt: "" }) : h("span", { style: { fontSize: "2rem" } }, p.icon || "🧺"),
      h("div", { style: { flex: 1, minWidth: 0 } }, h("h3", { style: { margin: 0 } }, p.name), h("div", { class: "faint small" }, p.price ? `${money(p.price, cur())} / ${p.unit}` : "No price yet"))),
    p.take_down ? h("p", { class: "small warn-text" }, `👀 ${p.take_down} Take it down where you posted it: ` + view.markets.filter((m) => post(p, m)?.status === "posted").map((m) => m.name).join(", ") + ".") : null,
    photoWarn(p),
    answers(p, (m, v) => v.answer === "no" ? null : h("button", { class: "btn small" + (post(p, m)?.status === "posted" ? "" : " primary"), onclick: () => prepare(p.listing_id, m, on) }, post(p, m)?.status === "posted" ? "Posted ✓" : post(p, m)?.status === "draft" ? "Continue" : "Prepare")),
    agentLine(p, on.load))));
}

function photoWarn(p) {
  const wrong = p.photos.find((x) => x.check?.match === "no");
  return wrong ? h("p", { class: "small bad-text" }, `⛔ A photo doesn't show this product. It shows: ${wrong.check.shows}`) : !p.photos.length ? h("p", { class: "small warn-text" }, "📷 It has no photo yet. Every market needs one.") : null;
}

function ideas(rows, { load, sell }) {
  if (!rows.length) return h("div", { class: "card" }, empty("🌱", "Add a crop on the Crops page. Everything that can be sold from it is then listed here."));
  return h("div", null, rows.map((g) => h("div", { class: "card", style: { marginBottom: "14px" } }, h("h2", null, "From your " + g.crop.toLowerCase()),
    h("div", { class: "list" }, g.items.map((i) => h("details", { class: "idea" },
      h("summary", null, h("span", { class: "idea-name" }, h("b", null, i.name), i.needs ? h("span", { class: "small muted" }, " needs " + i.needs) : null), h("span", { class: "idea-marks" }, view.markets.map((m) => { const v = verdict(i, m); return h("span", { title: m.name + ": " + SAYS[v.answer][1], role: "img", "aria-label": m.name + ": " + SAYS[v.answer][1], class: "mark " + v.answer }, m.icon); }))),
      answers(i), agentLine(i, load), h("button", { class: "btn small primary", style: { marginTop: "8px" }, onclick: () => sell(i.plot_id) }, "＋ Put it in your shop")))))));
}

// The farmer's own key for cutting products out of photos. It is kept encrypted on this computer and never comes back here.
function pictureKey(load, after) {
  const box = h("div");
  modal({ title: "Key for cutting out photos", icon: "☁️", body: box, onClose: after });
  const draw = (now) => {
    const have = SERVICES[now.provider];
    const error = h("p", { class: "error-text" });
    const send = async (e, method, body) => {
      e.preventDefault(); error.textContent = "";
      try { await busy(e.submitter || e.currentTarget, async () => { now = method === "del" ? await api.del(at("/picture-key")) : await api.put(at("/picture-key"), body); }); await load(); draw(now); } catch (x) { error.textContent = x.message; }
    };
    const limit = field("limit", "Most pictures a month (0 = no limit)", { type: "number", min: 0, max: 9999, value: now.limit }); limit.style.marginTop = "12px";
    const what = h("p", { class: "small muted" });
    const service = field("provider", "Service", { options: Object.entries(SERVICES).map(([id, [name]]) => [id, name]), value: "gemini" }), pick = service.querySelector("select");
    const tell = () => { what.textContent = SERVICES[pick.value][2] + " Get a key at " + SERVICES[pick.value][1] + "."; };
    pick.addEventListener("change", tell); tell();
    put(clear(box), h("p", { class: "small muted" }, "Cuts a product out of its photo and puts it on white. This computer can do this free; a key is for photos it gets wrong, or when it is short of memory."),
      have ? h("p", null, h("b", null, "✅ A " + have[0] + " key is saved. "), "Paid pictures this month: " + now.used + (now.limit ? " / " + now.limit : "")) : null,
      h("form", { onsubmit: (e) => { const d = formData(e.target); send(e, "put", { provider: d.provider || "", key: d.key || "", limit: Number(d.limit) || 0 }); } },
        have ? null : [service, what, field("key", "API key", { type: "password", required: true, autocomplete: "new-password" })], limit, error,
        h("div", { class: "modal-actions" }, have ? h("button", { type: "button", class: "btn", onclick: (e) => send(e, "del") }, "Remove key") : null, h("button", { class: "btn primary" }, have ? "Save limit" : "Check and save"))),
      h("p", { class: "small muted" }, "The key is kept encrypted on this computer. It is used only when you press the paid button, and the photo then goes to that service."));
  };
  api.get(at("/picture-key")).then(draw, (x) => put(box, h("p", { class: "error-text" }, x.message)));
}

function accounts(rows, { load }) {
  return h("div", { class: "grid cols-2" }, rows.map((m) => {
    const done = view.done[m.id] || [];
    return h("div", { class: "card" }, h("h2", null, m.icon + " " + m.name), h("p", { class: "muted small" }, m.about),
      h("p", { class: "small" }, h("b", null, "You need: "), m.need.join("; ") + "."),
      h("ol", { class: "market-steps" }, m.steps.map((s) => h("li", null, h("label", null, h("input", { type: "checkbox", checked: done.includes(s.id), onchange: async (e) => { try { await api.put(at("/markets/steps"), { market: m.id, step: s.id, done: e.target.checked }); await load(); } catch (ex) { toast(ex.message, "bad"); } } }), h("span", null, s.text, s.url ? [" ", link(s.url, "Open")] : null))))),
      h("p", { class: "small muted" }, done.length >= m.steps.length ? "✅ Your account is ready. " : "You make the account yourself, because only you can prove who you are. ", m.how));
  }), h("div", { class: "card" }, h("h2", null, "☁️ Key for cutting out photos"), h("p", { class: "muted small" }, "Optional. Your own Gemini or OpenAI key, to put a product on a white background when this computer can't do it well."),
    h("button", { class: "btn", type: "button", onclick: () => pictureKey(load) }, "Set it up")));
}

const FIX = { square: "Make it square", bright: "Brighten it", white: "Plain white background" };

function prepare(id, m, { load, shrink }) {
  const box = h("div"), now = () => view.products.find((p) => p.listing_id === id);
  const go = (fn) => async (e) => busy(e.currentTarget, async () => { try { await fn(); } catch (ex) { toast(ex.message, "bad"); } });
  const write = (w) => go(async () => load(await api.post(at("/markets/prepare"), { listing_id: id, market: m.id, write: w })));
  const pics = h("div"), form = h("form", { class: "form", onsubmit: (e) => e.preventDefault() }), err = h("p", { class: "error-text", role: "alert" });
  let shown = "";

  const drawPhotos = () => {
    const p = now(), file = h("input", { type: "file", accept: "image/jpeg,image/png,image/webp", "aria-label": "Add your own photo" });
    file.onchange = async () => { try { for (const f of file.files) await api.post(at(`/listings/${id}/photos`), { data: await shrink(f) }); await load(); } catch (ex) { toast(ex.message, "bad"); } };
    put(clear(pics), h("h3", null, "1. Photos"), p.photos.length ? h("div", { class: "market-photos" }, p.photos.map((x) => {
      const c = x.check, tone = x.status === "looking" ? "🔎 The agent is looking at it. It can take several minutes…" : !c ? (!x.status && view.can_ask ? "🔎 Waiting for the agent to look at it…" : x.status === "failed" ? "⚠️ Couldn't be checked: " + x.error : "⚠️ Not checked yet") : c.match === "yes" ? "✅ Shows the product" : c.match === "no" ? "⛔ Wrong picture" : "⚠️ The agent isn't sure";
      return h("div", { class: "market-photo" }, h("img", { src: at("/photos/" + x.id), alt: c?.shows || p.name }), h("div", { class: "small" }, h("b", null, tone), c ? h("div", null, "It shows " + c.shows) : null, c?.why ? h("div", { class: "muted" }, c.why) : null, c?.compared ? h("div", { class: "muted" }, "Beside similar products: " + c.compared) : null,
        c?.problems.map((t) => h("div", { class: "warn-text" }, "• " + t)), x.credit ? h("div", { class: "muted" }, "Sample picture, not yours. ", x.credit_url ? link(x.credit_url, x.credit) : x.credit) : null,
        h("div", { class: "row", style: { flexWrap: "wrap", marginTop: "6px" } }, h("button", { class: "btn small", type: "button", onclick: () => fix(x, load) }, "✏️ Improve"), view.can_ask && x.status !== "looking" ? h("button", { class: "btn small", type: "button", onclick: go(async () => load(await api.post(at(`/photos/${x.id}/check`), {}))) }, "🔎 Check") : null,
          h("button", { class: "btn small", type: "button", onclick: go(async () => { await api.del(at("/photos/" + x.id)); await load(); }) }, "🗑 Remove"))));
    })) : h("p", { class: "warn-text small" }, "Add at least one photo of the product."),
      h("div", { class: "row", style: { flexWrap: "wrap" } }, file, view.can_find ? h("button", { class: "btn small", type: "button", onclick: () => find(now(), load) }, "🖼️ Find a free picture") : null));
  };

  const drawWords = () => {
    const d = post(now(), m);
    if (!d) return void put(clear(form), h("p", { class: "muted" }, "Getting it ready…"));
    const key = JSON.stringify([d.title, d.body, d.details, d.url, d.status, d.writing, d.error]);
    if (key === shown) return; // what is being typed stays
    shown = key;
    const v = verdict(now(), m), sure = h("input", { type: "checkbox", name: "sure" });
    const save = (status) => { const f = formData(form), details = {}; for (const [k] of DETAILS[m.id]) details[k] = f["d_" + k] || ""; return api.put(at("/markets/posts"), { listing_id: id, market: m.id, status, title: f.title, body: f.body, details, url: f.url || "", sure: sure.checked }); };
    const send = (status, then) => async (e) => { err.textContent = ""; const b = e.currentTarget; await busy(b, async () => { try { const r = await save(status); if (then) await then(); await load(r); } catch (ex) { err.textContent = ex.message; } }); };
    const all = () => { const f = formData(form), credits = now().photos.map((x) => x.credit).filter(Boolean); return [f.title, "", f.body, ...DETAILS[m.id].filter(([k]) => f["d_" + k]).map(([k, n]) => `${n.split(",")[0]}: ${f["d_" + k]}`), ...new Set(credits)].join("\n"); };
    put(clear(form), h("h3", null, "2. Words"), d.writing ? h("p", { class: "small", role: "status" }, "✍️ The agent is writing. You can wait, or change the words yourself.") : d.error ? h("p", { class: "small warn-text" }, d.error) : null,
      field("title", `Title (at most ${m.title_max} letters)`, { value: d.title }), field("body", "Description", { type: "textarea", value: d.body }),
      DETAILS[m.id].map(([k, n, hint]) => field("d_" + k, n, { value: d.details[k] || "", hint })),
      view.can_ask && !d.writing && d.status === "draft" ? h("button", { class: "btn small", type: "button", onclick: write(true) }, "✍️ Let the agent write it") : null,
      h("h3", null, "3. Post it"), h("p", { class: "small muted" }, m.how), v.answer === "check" ? h("p", { class: "small warn-text" }, "⚠️ " + v.why, v.source ? [" ", link(v.source, "See the rule")] : null) : null,
      h("label", { style: { display: "flex", gap: "10px", alignItems: "center" } }, sure, h("span", null, "I looked at the photo and the market's rules myself")),
      err, h("div", { class: "row", style: { flexWrap: "wrap" } },
        h("button", { class: "btn primary", type: "button", onclick: send("ready", async () => { await navigator.clipboard?.writeText(all()).catch(() => {}); window.open(m.open, "_blank", "noopener"); toast("Copied. Paste it into " + m.name + "."); }) }, `📋 Copy and open ${m.name}`),
        now().photos.length ? h("a", { class: "btn", href: at("/photos/" + now().photos[0].id), download: "product.jpg" }, "⬇️ Save the photo") : null),
      field("url", "Link to your post, if you have it", { value: d.url, placeholder: "https://" }),
      h("div", { class: "row", style: { flexWrap: "wrap" } }, d.status === "posted" ? h("button", { class: "btn", type: "button", onclick: send("down", () => toast("Marked as taken down")) }, "I took it down") : null,
        h("button", { class: "btn", type: "button", onclick: send("posted", () => toast("Marked as posted")) }, d.status === "posted" ? "Save" : "✓ I posted it"), h("button", { class: "btn", type: "button", onclick: send(d.status === "posted" ? "posted" : "draft", () => toast("Saved")) }, "Save for later")));
  };
  box.append(pics, form);
  modal({ title: "Sell on " + m.name, icon: m.icon, body: box, wide: true, onClose: () => { redraw = null; } });
  redraw = () => { if (!now()) return; drawPhotos(); drawWords(); };
  redraw();
  if (!post(now(), m) || post(now(), m).status === "down") api.post(at("/markets/prepare"), { listing_id: id, market: m.id, write: false }).then(load, (ex) => toast(ex.message, "bad"));
}

// fix shows a tidied copy beside the photo before anything is kept. The product itself is never redrawn.
function fix(x, load) {
  const want = new Set(x.check?.fixes?.length ? x.check.fixes : ["square", "bright"]), out = h("div", { class: "market-before" }), err = h("p", { class: "error-text", role: "alert" });
  const cloud = view.cutters.find((c) => c !== "local");
  let how = view.cutters.includes("local") ? "local" : ""; // the cloud costs money, so it is only used when asked for
  const ask = (save) => api.post(at(`/photos/${x.id}/edit`), { cut: want.has("white") ? how : "", square: want.has("square"), bright: want.has("bright"), white: want.has("white"), save });
  const keep = h("button", { class: "btn primary", type: "button", disabled: true }, "Use this one");
  let turn = 0;
  const show = async (note = "") => {
    const mine = ++turn;
    keep.disabled = true; err.textContent = note;
    put(clear(out), h("figure", null, h("img", { src: at("/photos/" + x.id), alt: "" }), h("figcaption", { class: "small" }, "Now")));
    if (!want.size) return;
    const wait = h("p", { class: "small muted", role: "status" }, want.has("white") && how ? "✂️ Cutting the product out…" : "Working…"); out.append(wait);
    try { const r = await ask(false); if (mine !== turn) return; wait.remove(); out.append(h("figure", null, h("img", { src: r.photo, alt: "" }), h("figcaption", { class: "small" }, "After"))); keep.disabled = false; if (r.cut_off) err.textContent = "The product runs off the edge of this photo. Take it again from further back for the best result."; } catch (ex) {
      if (mine !== turn) return;
      wait.remove();
      if (!want.has("white") || want.size < 2) return void (err.textContent = ex.message);
      want.delete("white"); ticks.querySelector("[name=white]").checked = false; // the other improvements still help
      show("Left as it is: " + ex.message);
    }
  };
  const ticks = h("div", null, Object.entries(FIX).map(([k, t]) => h("label", { style: { display: "flex", gap: "10px", alignItems: "center", margin: "6px 0" } }, h("input", { type: "checkbox", name: k, checked: want.has(k), onchange: (e) => { want[e.target.checked ? "add" : "delete"](k); show(); } }), h("span", null, t))));
  const m = modal({ title: "Improve the photo", icon: "✏️", body: h("div", null, ticks, cloud ? h("button", { class: "btn small", type: "button", onclick: () => { how = "cloud"; want.add("white"); ticks.querySelector("[name=white]").checked = true; show(); } }, `☁️ Cut it out with ${cloud} (paid)`) : h("button", { class: "btn small", type: "button", onclick: () => { m.close(); pictureKey(load, () => fix(x, load)); } }, "☁️ Add a key for a cloud cut-out"), out, err, h("p", { class: "small muted" }, "The product itself is never changed, and your first photo stays."), h("div", { class: "modal-foot" }, keep)) });
  keep.onclick = () => busy(keep, async () => { try { await ask(true); m.close(); toast("The new photo is in front"); await load(); } catch (ex) { err.textContent = ex.message; } });
  show();
}

function find(p, load) {
  const list = h("div", { class: "market-open" }), q = field("q", "Look for", { value: p.name.split(",")[0] }), err = h("p", { class: "error-text", role: "alert" });
  const look = h("button", { class: "btn", type: "submit" }, "🔍 Look");
  const form = h("form", { class: "form", onsubmit: (e) => { e.preventDefault(); run(); } }, q, look);
  const run = () => busy(look, async () => {
    err.textContent = ""; clear(list);
    try {
      const found = await api.get(at("/pictures?q=" + encodeURIComponent(q.querySelector("input").value)));
      if (!found.length) return void (err.textContent = "No free picture was found. Try a simpler word.");
      list.append(...found.map((o) => h("figure", null, h("img", { src: o.thumb, alt: o.title }), h("figcaption", { class: "small" }, o.title, h("div", { class: "muted" }, link(o.page, o.credit)),
        h("button", { class: "btn small primary", type: "button", onclick: (e) => busy(e.currentTarget, async () => { try { await api.post(at(`/listings/${p.listing_id}/open-photo`), { picture: o.id }); m.close(); toast("Added as a sample picture"); await load(); } catch (ex) { err.textContent = ex.message; } }) }, "Use it")))));
    } catch (ex) { err.textContent = ex.message; }
  });
  const m = modal({ title: "Free pictures", icon: "🖼️", wide: true, body: h("div", null, h("p", { class: "small muted" }, "Openly licensed pictures from Wikimedia Commons that may be used for selling. The maker's name is shown with them. Your own photo is always better: buyers expect to get what they see, and Amazon wants the real product as its main picture."), form, err, list) });
  run();
}
