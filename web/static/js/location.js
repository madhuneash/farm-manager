// Where the farm is: state, district, and an exact point for the weather, the watering plan and local
// disease and scheme checks. Used in the new-farm form and in Farm setup → Settings.

import { api } from "./api.js";
import { h } from "./ui.js";

// locationFields builds the inputs. country() returns the farm's country code, for the place search.
// values() returns { region, district, latitude, longitude } (latitude/longitude null when unknown).
export function locationFields(country, v = {}) {
  const region = h("input", { name: "region", value: v.region || "", placeholder: "e.g. Tamil Nadu" });
  const district = h("input", { name: "district", value: v.district || "", placeholder: "e.g. Coimbatore" });
  const lat = h("input", { name: "latitude", type: "number", step: "0.0001", min: -90, max: 90, value: v.latitude ?? "", placeholder: "e.g. 11.0168" });
  const lon = h("input", { name: "longitude", type: "number", step: "0.0001", min: -180, max: 180, value: v.longitude ?? "", placeholder: "e.g. 76.9558" });
  const place = h("input", { placeholder: "Village, town or address, a Google Maps link, or 10.87, 79.09" });
  const status = h("div", { class: "hint" });
  const picks = h("div", { class: "chips" });

  const use = (p) => {
    lat.value = p.latitude.toFixed(4);
    lon.value = p.longitude.toFixed(4);
    picks.replaceChildren();
    if (p.source === "pin") {
      status.textContent = "✅ Exact point filled in. Check the state and district below are right.";
      return;
    }
    if (p.state) region.value = p.state;
    if (p.district) district.value = p.district;
    else if (!district.value) district.value = p.name;
    status.textContent = `✅ ${p.address || [p.name, p.district, p.state].filter(Boolean).join(", ")} filled in.`;
  };
  const search = async () => {
    const q = place.value.trim() || district.value.trim();
    if (q.length < 2) { status.textContent = "Type your village, town or district first."; return; }
    status.textContent = "Searching…";
    picks.replaceChildren();
    try {
      const found = await api.get(`/api/geocode?q=${encodeURIComponent(q)}&country=${encodeURIComponent(country() || "")}`);
      if (!found.length) { status.textContent = "No place found with that name. Try a nearby town, paste a Google Maps link to the farm, or use your current location."; return; }
      if (found.length === 1) { use(found[0]); return; }
      status.textContent = "Which one is it?";
      for (const p of found) {
        picks.append(h("button", { type: "button", class: "chip", onclick: () => use(p) }, p.address || [p.name, p.district, p.state].filter(Boolean).join(", ")));
      }
    } catch (ex) { status.textContent = ex.message; }
  };
  place.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); search(); } });
  const here = () => {
    if (!navigator.geolocation) { status.textContent = "This browser can't share its location: search for the place instead."; return; }
    status.textContent = "Finding you…";
    navigator.geolocation.getCurrentPosition((pos) => {
      lat.value = pos.coords.latitude.toFixed(4); lon.value = pos.coords.longitude.toFixed(4);
      status.textContent = "✅ Location filled in. Stand on the farm when you do this for the best result.";
    }, () => { status.textContent = "Couldn't get your location. Search for the place instead."; }, { timeout: 15000 });
  };

  const el = h("div", { class: "form" },
    h("h3", { style: { margin: "6px 0 0" } }, "📍 Where is the farm?"),
    h("p", { class: "hint", style: { marginTop: 0 } }, "Used for the weather, the watering plan, and disease alerts and government schemes near you." + (v.onboarding ? " You can change it later in Farm setup → Settings." : "")),
    h("div", { class: "row" }, place,
      h("button", { type: "button", class: "btn small", onclick: search }, "🔎 Find"),
      h("button", { type: "button", class: "btn small", onclick: here }, "📍 Use my current location")),
    h("p", { class: "hint", style: { margin: "2px 0 0" } }, "For the exact spot: in Google Maps, press and hold on your farm to drop a pin, tap Share, copy the link and paste it here. Or stand on the farm and use your current location."),
    picks, status,
    h("div", { class: "two" }, h("label", null, "State / region", region), h("label", null, "District (or county)", district)),
    h("div", { class: "two" }, h("label", null, "Latitude", lat), h("label", null, "Longitude", lon)),
    h("p", { class: "hint" }, "Only the place name or link you search for, and the location rounded to about 1 km for the weather, leave this device."));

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
