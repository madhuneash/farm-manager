// Shared app state: who is signed in, which farm is open, and cached reference data.

import { api } from "./api.js";
import { setCurrencyDigits, setPicks, setZone } from "./ui.js";

export const state = {
  user: null,
  farms: [],
  farm: null,       // the open farm, with .role
  meta: null,       // countries, currencies, catalog, categories
  species: [],      // this farm's species settings (catalog + overrides + enabled)
  locations: [],
  healthProducts: [],
};

const FARM_KEY = "fm.farm";

export async function loadMeta() {
  if (!state.meta) {
    state.meta = await api.get("/api/meta");
    setCurrencyDigits(state.meta.currency_digits);
  }
  return state.meta;
}

export async function loadMe() {
  const me = await api.get("/api/session"); // user is null when nobody is signed in
  state.user = me.user;
  state.farms = me.farms;
  state.firstVisit = !!me.first; // no account has been made on this computer yet
  return me;
}

export async function openFarm(id) {
  const f = state.farms.find((x) => x.id === id) || state.farms[0];
  if (!f) { state.farm = null; return null; }
  localStorage.setItem(FARM_KEY, f.id);
  state.farm = await api.get(`/api/farms/${f.id}`);
  setZone(state.farm.timezone);
  await refreshFarmData();
  return state.farm;
}

export function savedFarmId() { return localStorage.getItem(FARM_KEY); }

export async function refreshFarmData() {
  const fp = farmPath("");
  let picks;
  [state.species, state.locations, state.healthProducts, picks] = await Promise.all([
    api.get(fp + "/species"), api.get(fp + "/locations"), api.get(fp + "/health-products"), api.get(fp + "/picks").catch(() => ({})),
  ]);
  setPicks(picks);
}

// An answer typed under "Other" is in the drop-down the next time.
let soon;
window.addEventListener("fm:saved", () => {
  clearTimeout(soon);
  soon = setTimeout(() => { if (state.farm) api.get(farmPath("/picks")).then(setPicks, () => {}); }, 400);
});

export function farmPath(p) { return `/api/farms/${state.farm.id}${p}`; }

export function species(id) {
  return state.species.find((s) => s.id === id) || (state.meta?.species || []).find((s) => s.id === id) || { id, name: id, icon: "🐾" };
}

export function enabledSpecies() { return state.species.filter((s) => s.enabled); }

export function isManager() { return state.farm && (state.farm.role === "owner" || state.farm.role === "manager"); }
export function isOwner() { return state.farm && state.farm.role === "owner"; }

export function units() { return state.farm?.units || "metric"; }
export function cur() { return state.farm?.currency || "USD"; }

export function locationLabel(id) {
  const l = state.locations.find((x) => x.id === id);
  return l ? (l.name && l.name !== l.code ? `${l.name} · ${l.code}` : l.code) : "—";
}

// What belongs to which animal: anything opened from one animal, flock or kind of animal offers only its own places,
// medicines and money; without a kind (from the main pages) it offers everything.
export const isFish = (id) => !!id && String(species(id).category || "").startsWith("fish");
const isBird = (id) => species(id).category === "poultry";
const gives = (id, product) => (species(id).products || []).includes(product);
const WATERS = ["pond", "tank", "aquarium", "hatchery"];

function livesIn(sp, place) {
  if (!sp) return true;
  if (isFish(sp)) return WATERS.includes(place) || place === "cage";
  if (place === "store") return false;
  if (place === "incubator") return isBird(sp);
  return !WATERS.includes(place) || sp === "duck";
}

export const fits = (item, sp) => !sp || !item.species_id || item.species_id === sp;

// moneyFor gives the categories that make sense for one animal, flock or kind of animal; sex is an animal's own.
export function moneyFor(kind, sp, sex = "") {
  const all = state.meta.money_categories[kind];
  if (!sp) return all;
  const fish = isFish(sp), bird = isBird(sp), male = sex === "male";
  const own = kind === "setup" ? [fish ? "ponds_tanks" : "housing", "equipment", "utilities", "livestock_purchase", "fencing", "vehicle"]
    : kind === "running" ? ["feed", "medicine", "vet", "labour", "electricity", "water", "transport", "repairs", "insurance", "livestock_purchase", "breeding", "rent", ...(fish ? [] : ["bedding", "fodder"])]
      : fish ? ["fish_sale", "subsidy"]
        : [bird ? "bird_sale" : "animal_sale", "manure", "subsidy", ...(bird ? [] : ["breeding_fee"]), ...(gives(sp, "meat") ? ["meat_sale"] : []),
          ...(gives(sp, "milk") && !male ? ["milk"] : []), ...(gives(sp, "eggs") && !male ? ["eggs"] : [])];
  return all.filter((c) => c === "other" || own.includes(c));
}

export function locationOptions(sp = "", keep = "") {
  const list = state.locations.filter((l) => livesIn(sp, l.kind) || l.id === keep);
  return [["", "— none —"], ...list.map((l) => [l.id, l.name && l.name !== l.code ? `${l.name} · ${l.code}` : l.code])];
}

// Weight and temperature conversion for farms using imperial units. Data is always stored metric.
export const conv = {
  kgIn: (v) => units() === "imperial" ? v / 2.20462 : v,
  kgOut: (v) => units() === "imperial" ? v * 2.20462 : v,
  kgUnit: () => units() === "imperial" ? "lb" : "kg",
  cIn: (v) => units() === "imperial" ? (v - 32) * 5 / 9 : v,
  cOut: (v) => units() === "imperial" ? v * 9 / 5 + 32 : v,
  cUnit: () => units() === "imperial" ? "°F" : "°C",
};
