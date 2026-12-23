// Farm setup: locations, species (with overrides), team and roles, farm settings, activity log.

import { api } from "../api.js";
import { h, clear, modal, field, formData, busy, toast, empty, label, confirmBox } from "../ui.js";
import { state, farmPath, isManager, isOwner, refreshFarmData, loadMe } from "../state.js";
import { go, rerender } from "../app.js";
import { speciesPicker } from "./auth.js";
import { locationFields, saveLocation } from "../location.js";

const TABS = [
  ["locations", "📍 Locations"],
  ["species", "🐾 Species"],
  ["team", "👥 Team"],
  ["phones", "📱 Phones"],
  ["settings", "⚙️ Settings"],
  ["activity", "🧾 Activity log"],
];

export async function farmPage(el, [tab = "locations"]) {
  el.append(h("div", { class: "page-head" }, h("div", null, h("h1", null, "⚙️ Farm setup"), h("p", { class: "sub" }, state.farm.name))),
    h("div", { class: "chips", style: { marginBottom: "16px" } }, TABS.filter(([t]) => (t !== "activity" || isOwner()) && (t !== "phones" || isManager())).map(([t, l]) =>
      h("a", { class: "chip" + (t === tab ? " on" : ""), href: `#/farm/${t}` }, l))));
  const body = h("div");
  el.append(body);
  await ({ locations, species: speciesTab, team, phones, settings, activity }[tab] || locations)(body);
}

const KIND_ICON = { shed: "🏚️", pen: "🚧", pond: "🌊", tank: "🫙", cage: "🐇", incubator: "🥚", field: "🌱", store: "📦" };

async function locations(el) {
  await refreshFarmData();
  el.append(h("div", { class: "card" },
    h("div", { class: "row between" }, h("h2", { style: { margin: 0 } }, "📍 Sheds, pens, ponds and tanks"),
      isManager() ? h("button", { class: "btn primary", onclick: addLocationModal }, "＋ Add location") : null),
    h("p", { class: "muted small" }, "Each place gets its own code (SHD-01, PND-02…). Print its QR label and stick it on the door or tank."),
    state.locations.length ? h("div", { class: "grid cols-3 stagger" }, state.locations.map((l) =>
      h("div", { class: "fact" },
        h("div", { class: "row" }, h("span", { style: { fontSize: "1.8rem" } }, KIND_ICON[l.kind] || "📍"),
          h("div", null, h("b", null, l.code), h("div", { class: "faint" }, `${l.name !== l.code ? l.name + " · " : ""}${label(l.kind)}`)),
          h("span", { class: "spacer" }), h("img", { src: farmPath(`/qr?tag=${encodeURIComponent(l.code)}`), alt: "", style: { width: "48px", height: "48px", borderRadius: "6px", background: "#fff" } })),
        h("div", { style: { marginTop: "8px" } }, h("b", null, l.count.toLocaleString()), " animals here", l.capacity ? ` · capacity ${l.capacity}` : ""),
        l.capacity ? h("div", { class: "progress", style: { marginTop: "6px" } }, h("span", { style: { width: `${Math.min(100, (l.count / l.capacity) * 100)}%` } })) : null))) :
      empty("📍", "No locations yet. Add your sheds, pens, ponds and tanks.")));
}

export function addLocationModal() {
  const err = h("p", { class: "error-text" });
  const form = h("form", { class: "form" },
    h("div", { class: "two" }, field("kind", "Type", { options: Object.keys(state.meta.location_kinds).map((k) => [k, `${KIND_ICON[k] || ""} ${label(k)}`]) }),
      field("name", "Name (optional)", { placeholder: "e.g. Cow shed, Nursery pond" })),
    h("div", { class: "two" }, field("capacity", "Capacity (optional)", { type: "number", min: 1 }), field("notes", "Notes")),
    err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Add")));
  const m = modal({ title: "Add location", icon: "📍", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    try {
      const l = await busy(form.querySelector("button.primary"), () => api.post(farmPath("/locations"), { kind: d.kind, name: d.name, notes: d.notes, capacity: d.capacity ? Number(d.capacity) : null }));
      await refreshFarmData();
      m.close(); toast(`📍 ${l.code} added`); rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}

async function speciesTab(el) {
  const selected = new Set(state.species.filter((s) => s.enabled).map((s) => s.id));
  const save = h("button", { class: "btn primary", onclick: async () => {
    await busy(save, async () => {
      for (const s of state.species) {
        const want = selected.has(s.id);
        if (want !== s.enabled) await api.put(farmPath(`/species/${s.id}`), { enabled: want, mode: s.mode, overrides: s.overrides || {} });
      }
      await refreshFarmData();
    });
    toast("🐾 Species saved");
    rerender();
  } }, "Save species");
  el.append(h("div", { class: "card" },
    h("div", { class: "row between" }, h("h2", { style: { margin: 0 } }, "🐾 What you keep"), isManager() ? save : null),
    h("p", { class: "muted small" }, "Tap to turn species on or off. Fish species bring their water ranges and growth stages with them."),
    speciesPicker(selected, state.species)));

  // Overrides for enabled species
  const rows = state.species.filter((s) => s.enabled);
  el.append(h("div", { class: "card", style: { marginTop: "16px" } }, h("h2", null, "🔧 Adjust values for your breeds"),
    h("p", { class: "muted small" }, "Your breeds may differ from the defaults (e.g. Murrah buffalo, Muscovy ducks). Changes apply only to this farm."),
    rows.length ? h("div", { class: "table-wrap" }, h("table", null,
      h("thead", null, h("tr", null, ["Species", "Track as", "Heat cycle (d)", "Pregnancy / incubation (d)", "Pregnancy check (d)", "Weaning (d)", ""].map((t) => h("th", null, t)))),
      h("tbody", null, rows.map(overrideRow)))) : empty("🐾", "Turn on species above first.")));
}

function overrideRow(s) {
  const num = (v) => h("input", { type: "number", min: 0, value: v ?? "", style: { width: "90px" }, disabled: !isManager() });
  const mode = h("select", { disabled: !isManager() }, h("option", { value: "individual" }, "Each animal"), h("option", { value: "batch" }, "Batches"));
  mode.value = s.mode;
  const heat = num(s.heat_cycle_days);
  const gest = num(s.gestation_days || s.incubation_days);
  const check = num(s.preg_check_days);
  const wean = num(s.weaning_days);
  const mammal = s.category === "livestock";
  const btn = h("button", { class: "btn small", disabled: !isManager(), onclick: async () => {
    const o = { ...(s.overrides || {}) };
    const set = (k, inp, def) => { const v = inp.value === "" ? null : Number(inp.value); if (v === null || v === def) delete o[k]; else o[k] = v; };
    const base = state.meta.species.find((x) => x.id === s.id) || {};
    if (mammal) { set("heat_cycle_days", heat, base.heat_cycle_days); set("gestation_days", gest, base.gestation_days); set("preg_check_days", check, base.preg_check_days); set("weaning_days", wean, base.weaning_days); }
    else if (s.category === "poultry") set("incubation_days", gest, base.incubation_days);
    await api.put(farmPath(`/species/${s.id}`), { enabled: true, mode: mode.value, overrides: o });
    await refreshFarmData();
    toast(`${s.icon} ${s.name} updated`);
  } }, "Save");
  return h("tr", null, h("td", null, `${s.icon} ${s.name}`), h("td", null, mode),
    h("td", null, mammal ? heat : "—"), h("td", null, mammal || s.category === "poultry" ? gest : "—"), h("td", null, mammal ? check : "—"), h("td", null, mammal ? wean : "—"), h("td", null, btn));
}

async function team(el) {
  const members = await api.get(farmPath("/members"));
  el.append(h("div", { class: "card" },
    h("div", { class: "row between" }, h("h2", { style: { margin: 0 } }, "👥 Team"), isOwner() ? h("button", { class: "btn primary", onclick: addMemberModal }, "＋ Add person") : null),
    h("p", { class: "muted small" }, "Workers can add daily entries (births, deaths, eggs, milk, feed used, treatments, running expenses). They can't see profit or delete anything. Managers can do everything except farm settings and the team."),
    h("div", { class: "list" }, members.map((m) => h("div", { class: "item" },
      h("span", { class: "ico" }, { owner: "👑", manager: "🧑‍🌾", worker: "👷" }[m.role]),
      h("div", { class: "main-text" }, h("div", { class: "title" }, m.name), h("div", { class: "meta" }, m.email)),
      h("span", { class: "pill" }, m.role),
      isOwner() && m.role !== "owner" ? h("button", { class: "btn ghost small danger", onclick: async () => {
        if (!(await confirmBox("Remove from farm?", `${m.name} will no longer see this farm.`, "Remove"))) return;
        await api.del(farmPath(`/members/${m.user_id}`));
        toast("Removed"); rerender();
      } }, "Remove") : null)))));
}

function addMemberModal() {
  const err = h("p", { class: "error-text" });
  const form = h("form", { class: "form" },
    field("email", "Their email", { type: "email", required: true, hint: "They need to create an account first with this email." }),
    field("role", "Role", { options: [["worker", "👷 Worker: daily entries only"], ["manager", "🧑‍🌾 Manager: everything except settings"]] }),
    err,
    h("div", { class: "modal-foot" }, h("button", { type: "button", class: "btn", onclick: () => m.close() }, "Cancel"), h("button", { class: "btn primary" }, "Add")));
  const m = modal({ title: "Add a person", icon: "👥", body: form });
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      await busy(form.querySelector("button.primary"), () => api.post(farmPath("/members"), formData(form)));
      m.close(); toast("👥 Added"); rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
}

async function settings(el) {
  const f = state.farm;
  const meta = state.meta;
  const err = h("p", { class: "error-text" });
  const country = h("select", { name: "country", disabled: !isOwner() }, meta.countries.map((c) => h("option", { value: c.code, selected: c.code === f.country }, c.name)));
  const currency = h("select", { name: "currency", disabled: !isOwner() }, meta.currencies.map((c) => h("option", { value: c, selected: c === f.currency }, c)));
  const unitsSel = h("select", { name: "units", disabled: !isOwner() }, h("option", { value: "metric" }, "Metric"), h("option", { value: "imperial" }, "Imperial"));
  unitsSel.value = f.units;
  country.addEventListener("change", () => {
    const c = meta.countries.find((x) => x.code === country.value);
    if (c) { currency.value = c.currency; unitsSel.value = c.units; }
  });
  const form = h("form", { class: "form" },
    field("name", "Farm name", { value: f.name, required: true }),
    h("label", null, "Country", country),
    h("div", { class: "two" }, h("label", null, "Currency", currency), h("label", null, "Units", unitsSel)),
    h("p", { class: "hint" }, "Changing currency doesn't convert old entries: reports show only entries in the current currency."),
    err,
    isOwner() ? h("div", { class: "row" }, h("span", { class: "spacer" }), h("button", { class: "btn primary" }, "Save settings")) : h("p", { class: "faint" }, "Only the owner can change settings."));
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      const d = formData(form);
      state.farm = await busy(form.querySelector("button.primary"), () => api.put(farmPath(""), { name: d.name, country: d.country, region: f.region, currency: d.currency, units: d.units, language: f.language }));
      await loadMe();
      toast("⚙️ Settings saved"); rerender();
    } catch (ex) { err.textContent = ex.message; }
  });
  el.append(h("div", { class: "card" }, h("h2", null, "⚙️ Farm settings"), form));

  // Where the farm is: the state lives on the farm (owner), the district and point on the land (manager).
  const land = await api.get(farmPath("/land")).catch(() => ({}));
  const loc = locationFields(() => country.value, { region: f.region, district: land.district, latitude: land.latitude, longitude: land.longitude });
  const lerr = h("p", { class: "error-text" });
  const save = h("button", { class: "btn primary" }, "Save location");
  const lform = h("form", { class: "form" }, loc.el, lerr,
    isManager() ? h("div", { class: "row" }, h("span", { class: "spacer" }), save) : h("p", { class: "faint" }, "Only an owner or manager can change the location."));
  lform.addEventListener("submit", async (e) => {
    e.preventDefault();
    const where = loc.values();
    if ((where.latitude == null) !== (where.longitude == null)) { lerr.textContent = "Give both latitude and longitude, or neither."; return; }
    try {
      await busy(save, async () => {
        if (isOwner() && where.region !== f.region) {
          state.farm = await api.put(farmPath(""), { name: f.name, country: f.country, region: where.region, currency: f.currency, units: f.units, language: f.language });
        }
        await saveLocation(farmPath, where);
      });
      await loadMe();
      toast("📍 Location saved"); rerender();
    } catch (ex) { lerr.textContent = ex.message; }
  });
  el.append(h("div", { class: "card" }, lform));
}

async function activity(el) {
  if (!isOwner()) { go("farm"); return; }
  const rows = await api.get(farmPath("/audit"));
  el.append(h("div", { class: "card" }, h("h2", null, "🧾 Who changed what"),
    rows.length ? h("div", { class: "table-wrap" }, h("table", null,
      h("thead", null, h("tr", null, ["When", "Who", "What", "Detail"].map((t) => h("th", null, t)))),
      h("tbody", null, rows.map((r) => h("tr", null, h("td", null, new Date(r.At).toLocaleString()), h("td", null, r.User), h("td", null, label(r.Action.replace(".", " "))), h("td", { class: "faint" }, r.Detail)))))) :
      empty("🧾", "Nothing yet.")));
}

// ---- Phones: pair the Farm Manager phone app. The phone keeps its own full copy and syncs with this computer.

function ago(iso) {
  if (!iso) return "never";
  const t = /[zZ]|[+-]\d\d:?\d\d$/.test(iso) ? iso : iso.replace(" ", "T") + "Z";
  const m = Math.round((Date.now() - new Date(t).getTime()) / 60000);
  if (m < 1) return "just now";
  if (m < 60) return m + " min ago";
  if (m < 1440) return Math.floor(m / 60) + " h ago";
  return Math.floor(m / 1440) + " days ago";
}

async function phones(el) {
  let info;
  try {
    info = await api.get("/api/link/phones");
  } catch (err) {
    el.append(h("div", { class: "card" }, h("h2", null, "📱 Phones"),
      h("p", { class: "muted" }, err.status === 404
        ? "This copy of Farm Manager can't pair phones: either it is the phone app itself, or the phone link was turned off (-link off) when it started."
        : "Couldn't load the paired phones: " + err.message)));
    return;
  }
  const list = h("div");
  const draw = () => {
    clear(list).append(info.phones.length
      ? h("div", { class: "grid cols-2 stagger" }, info.phones.map((p) => h("div", { class: "fact" },
          h("div", { class: "row" }, h("span", { style: { fontSize: "1.6rem" } }, "📱"),
            h("div", null, h("b", null, p.name), h("div", { class: "faint" }, "Paired " + ago(p.paired_at) + " · last sync " + ago(p.last_seen_at))),
            h("span", { class: "spacer" }),
            h("button", { class: "btn small", onclick: async () => {
              if (!(await confirmBox("Forget " + p.name + "?", "It stops syncing with this computer. Its own copy of the farm stays on the phone.", "Forget"))) return;
              await api.del("/api/link/phones/" + p.id);
              info.phones = info.phones.filter((x) => x.id !== p.id);
              toast("Forgot " + p.name);
              draw();
            } }, "Forget")))))
      : empty("📱", "No phones paired yet."));
  };
  draw();
  el.append(h("div", { class: "card" },
    h("div", { class: "row between" }, h("h2", { style: { margin: 0 } }, "📱 Phones"),
      h("button", { class: "btn primary", onclick: () => pairModal(info) }, "＋ Pair a phone")),
    h("p", { class: "muted small" }, "The phone app keeps a full copy of your farms on the phone and works with no signal. " +
      "Whenever it can reach this computer it syncs, so both have everything. Pair it with this computer’s Tailscale address and it syncs at home and away; " +
      "Tailscale carries the data encrypted between your own devices."),
    info.usb_only ? h("p", { class: "error-text" }, "⚠️ Farm Manager on this computer was started to accept phones only through a USB cable (its -link setting is 127.0.0.1). " +
      "Phones on Wi-Fi or Tailscale can't reach it: start it without -link, or with -link :8445.") : null,
    list));
}

// Tailscale gives each device an address in 100.64.0.0/10, reachable wherever both are online.
function isTailscale(a) {
  const m = /^100\.(\d+)\./.exec(a);
  return !!m && +m[1] >= 64 && +m[1] <= 127;
}

async function pairModal(info) {
  let code;
  try {
    code = await api.post("/api/link/pair-code");
  } catch (err) {
    toast(err.message, "err");
    return;
  }
  const addrs = code.addresses.length ? code.addresses : ["(no network address found: connect to Wi-Fi)"];
  const ts = code.addresses.filter(isTailscale);
  modal({ title: "Pair a phone", icon: "📱", body: h("div", null,
    h("p", null, "In the Farm Manager phone app, choose ", h("b", null, "Pair with my laptop"), " (or tap 💻) and type one of these addresses:"),
    h("div", { class: "chips" }, addrs.map((a) => h("span", { class: "chip on" }, a + ":" + code.port, isTailscale(a) ? " · Tailscale" : " · this Wi-Fi"))),
    ts.length ? h("p", { class: "muted small" }, "Use the Tailscale address (" + ts[0] + "): with Tailscale on in the phone, it syncs at home and away. The Wi-Fi address only works on this Wi-Fi.")
      : h("p", { class: "muted small" }, "Tailscale isn’t running on this computer, so the phone can sync only on this Wi-Fi. With Tailscale on both, it syncs anywhere."),
    h("p", null, "Check the phone shows exactly these characters:"),
    h("pre", { style: { whiteSpace: "pre-wrap", fontSize: ".95rem" } }, code.fingerprint),
    h("p", null, "Then type this code on the phone:"),
    h("div", { style: { fontSize: "2.4rem", fontWeight: 800, letterSpacing: ".15em", textAlign: "center" } }, code.code.replace(/(\d{4})(\d{4})/, "$1 $2")),
    h("p", { class: "muted small" }, "The code works once, for 10 minutes. Port " + code.port + " must be allowed through this computer's firewall on private networks."),
  ) });
}
