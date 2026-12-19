// Shared app state: who is signed in, which farm is open, and cached reference data.

import { api } from "./api.js";
import { setCurrencyDigits } from "./ui.js";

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
  const me = await api.get("/api/me");
  state.user = me.user;
  state.farms = me.farms;
  return me;
}

export async function openFarm(id) {
  const f = state.farms.find((x) => x.id === id) || state.farms[0];
  if (!f) { state.farm = null; return null; }
  localStorage.setItem(FARM_KEY, f.id);
  state.farm = await api.get(`/api/farms/${f.id}`);
  await refreshFarmData();
  return state.farm;
}

export function savedFarmId() { return localStorage.getItem(FARM_KEY); }

export async function refreshFarmData() {
  const fp = farmPath("");
  [state.species, state.locations, state.healthProducts] = await Promise.all([
    api.get(fp + "/species"), api.get(fp + "/locations"), api.get(fp + "/health-products"),
  ]);
}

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
  return l ? (l.name && l.name !== l.code ? `${l.code} · ${l.name}` : l.code) : "—";
}

export function locationOptions(kinds) {
  const list = state.locations.filter((l) => !kinds || kinds.includes(l.kind));
  return [["", "— none —"], ...list.map((l) => [l.id, l.name && l.name !== l.code ? `${l.code} · ${l.name}` : l.code])];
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
