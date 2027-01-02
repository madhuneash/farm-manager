// Where the farm is: state, district, and an exact point for the weather, the watering plan and local
// disease and scheme checks. Used in the new-farm form and in Farm setup → Settings.

import { api } from "./api.js";
import { h } from "./ui.js";

// locationFields builds the inputs. country() returns the farm's country code, for the place search.
// With v.look it is only the search, for looking at a place: v.look({ name, latitude, longitude }) gets the one picked.
// values() returns { region, district, latitude, longitude } (latitude/longitude null when unknown).
export function locationFields(country, v = {}) {
  const region = h("input", { name: "region", value: v.region || "", placeholder: "e.g. Tamil Nadu" });
  const district = h("input", { name: "district", value: v.district || "", placeholder: "e.g. Coimbatore" });
  const lat = h("input", { name: "latitude", type: "number", step: "0.0001", min: -90, max: 90, value: v.latitude ?? "", placeholder: "e.g. 11.0168" });
  const lon = h("input", { name: "longitude", type: "number", step: "0.0001", min: -180, max: 180, value: v.longitude ?? "", placeholder: "e.g. 76.9558" });
  const place = h("input", { type: "search", class: "combo-input", placeholder: "Search village, PIN code or paste a Maps link", autocomplete: "off",
    role: "combobox", "aria-expanded": "false", "aria-autocomplete": "list", "aria-label": "Search for the farm's place" });
  const spin = h("span", { class: "combo-spin", hidden: true });
  const clear = h("button", { type: "button", class: "combo-clear", "aria-label": "Clear", hidden: true }, "✕");
  const list = h("div", { class: "combo-list", role: "listbox", hidden: true });
  const status = h("div", { class: "hint" });
  const chosen = h("div", { class: "place-card", hidden: true });

  const newSession = () => (crypto.randomUUID ? crypto.randomUUID() : String(Math.random()).slice(2));
  let session = newSession(), timer = 0, asked = 0, rows = [], active = -1, pickedLabel = "";

  const showChosen = (title, sub) => {
    chosen.hidden = !(lat.value && lon.value);
    chosen.replaceChildren(h("span", { class: "place-card-icon" }, "📍"),
      h("div", null, h("b", null, title || "Farm location"), h("div", { class: "hint", style: { margin: 0 } }, sub || `${lat.value}, ${lon.value}`)));
  };
  showChosen("", "");
  const close = () => { list.hidden = true; place.setAttribute("aria-expanded", "false"); active = -1; };
  const busy = (on) => { spin.hidden = !on; clear.hidden = on || !place.value; };
  const use = (p, label) => {
    if (v.look) {
      close();
      return void v.look({ name: p.source === "pin" ? "" : [label || p.name, p.district].filter((x, i, a) => x && a.indexOf(x) === i).join(", "), latitude: p.latitude, longitude: p.longitude });
    }
    lat.value = p.latitude.toFixed(4);
    lon.value = p.longitude.toFixed(4);
    close();
    if (p.source === "pin") {
      showChosen("Exact point from your link", `${lat.value}, ${lon.value} · check the state and district below`);
      status.textContent = "";
      return;
    }
    if (p.state) region.value = p.state;
    if (p.district) district.value = p.district;
    else if (!district.value) district.value = p.name;
    pickedLabel = label || p.name;
    place.value = pickedLabel;
    busy(false);
    showChosen(p.address || [p.name, p.district, p.state].filter(Boolean).join(", "), `${lat.value}, ${lon.value}`);
    status.textContent = "";
    session = newSession();
  };
  // The typed text in bold inside a name, as search apps show it.
  const marked = (name) => {
    const q = place.value.trim(), at = q ? name.toLowerCase().indexOf(q.toLowerCase()) : -1;
    return at < 0 ? [h("b", null, name)] : [name.slice(0, at), h("b", null, name.slice(at, at + q.length)), name.slice(at + q.length)];
  };
  const render = (items, heading, empty) => {
    rows = items;
    active = -1;
    const kids = [];
    if (heading) kids.push(h("div", { class: "combo-head" }, heading));
    if (!items.length && empty) kids.push(h("div", { class: "combo-empty" }, empty));
    items.forEach((it, i) => kids.push(h("div", { class: "combo-row", role: "option", id: `combo-opt-${i}`,
      onmousedown: (e) => { e.preventDefault(); it.go(); }, onmousemove: () => mark(i) },
      h("span", { class: "combo-icon" }, it.icon),
      h("div", { class: "combo-text" }, h("div", { class: "combo-main" }, ...marked(it.main)), it.sub ? h("div", { class: "combo-sub" }, it.sub) : null),
      it.km >= 1 ? h("span", { class: "combo-km" }, `${Math.round(it.km)} km`) : null)));
    list.replaceChildren(...kids);
    list.hidden = !kids.length;
    place.setAttribute("aria-expanded", String(!list.hidden));
  };
  const mark = (i) => {
    active = i;
    list.querySelectorAll(".combo-row").forEach((r, j) => r.classList.toggle("on", j === i));
    if (i >= 0) place.setAttribute("aria-activedescendant", `combo-opt-${i}`);
  };

  const pick = async (sg) => {
    busy(true);
    status.textContent = "";
    try {
      const qs = sg.kind === "google"
        ? `id=${encodeURIComponent(sg.id)}&session=${encodeURIComponent(session)}`
        : new URLSearchParams({ name: sg.main, taluk: sg.taluk || "", district: sg.district || "", state: sg.state || "", pin: sg.pin || "" }).toString();
      use(await api.get(`/api/geocode/place?${qs}`), sg.main);
    } catch (ex) { status.textContent = ex.message; } finally { busy(false); }
  };
  const find = async (q) => {
    const n = ++asked;
    busy(true);
    try {
      const found = await api.get(`/api/geocode?q=${encodeURIComponent(q)}&country=${encodeURIComponent(country() || "")}`);
      if (n !== asked) return;
      render(found.map((p) => ({ icon: p.source === "pin" ? "📌" : "📍", main: p.name, km: 0,
        sub: p.source === "pin" ? "Tap to use this exact point" : (p.address || [p.district, p.state].filter(Boolean).join(", ")), go: () => use(p, p.name) })),
        "", "No place found with that name. Try a nearby town, or paste a Google Maps link to the farm.");
    } catch (ex) { if (n === asked) render([], "", ex.message); } finally { if (n === asked) busy(false); }
  };
  const suggest = async () => {
    const q = place.value.trim();
    if (q === pickedLabel) return;
    const pin = /^\d{6}$/.test(q.replace(/ /g, ""));
    const pointOrLink = /^https?:/.test(q) || /^-?\d+(\.\d+)?[ ,]+-?\d/.test(q);
    if (pointOrLink) return find(q);
    if (!pin && q.length < 3) { ++asked; busy(false); close(); return; }
    const n = ++asked;
    busy(true);
    const near = lat.value && lon.value ? `&near=${lat.value},${lon.value}` : "";
    try {
      const found = await api.get(`/api/geocode/suggest?q=${encodeURIComponent(q)}&country=${encodeURIComponent(country() || "")}&session=${encodeURIComponent(session)}${near}`);
      if (n !== asked) return; // a newer search is on its way
      render(found.map((sg) => ({ icon: sg.kind === "pin" ? "📮" : "📍", main: sg.main, sub: sg.secondary, km: sg.km || 0, go: () => pick(sg) })),
        found.length && found[0].kind === "pin" ? "Villages under this PIN code" : "", "No place found yet. Press Enter to search more widely, or try a nearby town.");
    } catch (ex) { if (n === asked) render([], "", ex.message); } finally { if (n === asked) busy(false); }
  };

  place.addEventListener("input", () => { clear.hidden = !place.value; clearTimeout(timer); timer = setTimeout(suggest, 300); });
  place.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown" && rows.length) { e.preventDefault(); mark((active + 1) % rows.length); }
    else if (e.key === "ArrowUp" && rows.length) { e.preventDefault(); mark((active - 1 + rows.length) % rows.length); }
    else if (e.key === "Escape") { close(); }
    else if (e.key === "Enter") {
      e.preventDefault();
      if (!list.hidden && rows.length) rows[Math.max(active, 0)].go();
      else if (place.value.trim().length >= 2) find(place.value.trim());
    }
  });
  place.addEventListener("focus", () => { if (rows.length && place.value.trim() !== pickedLabel) { list.hidden = false; place.setAttribute("aria-expanded", "true"); } });
  place.addEventListener("blur", () => setTimeout(close, 120));
  clear.addEventListener("click", () => { place.value = ""; pickedLabel = ""; ++asked; rows = []; close(); busy(false); place.focus(); });

  const here = () => {
    if (!navigator.geolocation) { status.textContent = "This browser can't share its location: search for the place instead."; return; }
    status.textContent = "Finding you…";
    navigator.geolocation.getCurrentPosition((pos) => {
      lat.value = pos.coords.latitude.toFixed(4); lon.value = pos.coords.longitude.toFixed(4);
      showChosen("Your current location", `${lat.value}, ${lon.value} · stand on the farm for the best result`);
      status.textContent = "";
    }, () => { status.textContent = "Couldn't get your location. Search for the place instead."; }, { timeout: 15000 });
  };
  [lat, lon].forEach((i) => i.addEventListener("input", () => showChosen("Farm location", "")));

  const el = v.look ? h("div", { class: "form look-place" }, h("div", { class: "combo" }, h("span", { class: "combo-search" }, "🔍"), place, spin, clear, list), status) : h("div", { class: "form" },
    h("h3", { style: { margin: "6px 0 0" } }, "📍 Where is the farm?"),
    h("p", { class: "hint", style: { marginTop: 0 } }, "Used for the weather, the watering plan, feed shops, and disease alerts and government schemes near you." + (v.onboarding ? " You can change it later in Farm setup → Settings." : "")),
    h("div", { class: "combo" }, h("span", { class: "combo-search" }, "🔍"), place, spin, clear, list),
    status, chosen,
    h("button", { type: "button", class: "btn soft wide", onclick: here }, "🎯 Use my current location"),
    h("p", { class: "hint", style: { margin: "2px 0 0" } }, "Tip: for the exact spot, drop a pin on your farm in Google Maps, tap Share and paste the link above."),
    h("details", { class: "more" }, h("summary", null, "State, district and exact point"),
      h("div", { class: "two" }, h("label", null, "State / region", region), h("label", null, "District (or county)", district)),
      h("div", { class: "two" }, h("label", null, "Latitude", lat), h("label", null, "Longitude", lon))),
    h("p", { class: "hint" }, "Only what you search for, and the location rounded to about 1 km for the weather, leave this device."));

  const values = () => ({
    region: region.value.trim(),
    district: district.value.trim(),
    latitude: lat.value === "" ? null : Number(lat.value),
    longitude: lon.value === "" ? null : Number(lon.value),
  });
  return { el, values };
}

// saveLand writes the district and point to the farm's land settings, keeping everything else there.
export async function saveLocation(farmPath, loc) {
  const land = await api.get(farmPath("/land")).catch(() => ({}));
  await api.put(farmPath("/land"), {
    total_area_m2: land.total_area_m2 || 0, area_unit: land.area_unit || "acre", soil: land.soil || "", water_source: land.water_source || "",
    district: loc.district, latitude: loc.latitude, longitude: loc.longitude,
  });
}
