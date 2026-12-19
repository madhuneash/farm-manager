// Sign in / sign up, and the new-farm setup (country → currency, species picker).

import { api } from "../api.js";
import { h, clear, field, formData, busy, toast } from "../ui.js";
import { state } from "../state.js";

export function authPage(el, onDone) {
  let mode = "login";
  const err = h("p", { class: "error-text" });
  const form = h("form", { class: "form" });
  const tabs = h("div", { class: "tabs", role: "tablist" });

  const draw = () => {
    clear(tabs).append(
      h("button", { type: "button", class: mode === "login" ? "on" : "", onclick: () => { mode = "login"; draw(); } }, "Sign in"),
      h("button", { type: "button", class: mode === "register" ? "on" : "", onclick: () => { mode = "register"; draw(); } }, "Create account"));
    err.textContent = "";
    clear(form).append(...[
      mode === "register" ? field("name", "Your name", { required: true, autocomplete: "name" }) : null,
      field("email", "Email", { type: "email", required: true, autocomplete: "email" }),
      field("password", "Password", { type: "password", required: true, autocomplete: mode === "login" ? "current-password" : "new-password",
        hint: mode === "register" ? "At least 8 characters" : null }),
      err,
      h("button", { class: "btn primary", type: "submit" }, mode === "login" ? "Sign in 🚜" : "Create account 🌱")].filter(Boolean));
  };
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const btn = form.querySelector("button[type=submit]");
    try {
      await busy(btn, () => api.post(mode === "login" ? "/api/auth/login" : "/api/auth/register", formData(form)));
      onDone();
    } catch (ex) {
      err.textContent = ex.message;
    }
  });
  draw();

  el.append(h("div", { class: "auth" }, h("div", { class: "auth-card" },
    h("div", { class: "auth-hero" },
      h("img", { class: "logo-img big", src: "icon-192.png", alt: "Farm Manager" }),
      h("h1", null, "Farm Manager"),
      h("p", null, "Livestock, poultry and fish: births, health, feed and profit in one place.")),
    h("div", { class: "card" }, tabs, form),
    h("p", { class: "center faint", style: { marginTop: "14px" } }, "Free and open source · works on phone and computer"))));
}

const GROUPS = [
  ["livestock", "🐄 Livestock"],
  ["poultry", "🐔 Poultry"],
  ["fish_edible", "🐟 Edible fish"],
  ["fish_ornamental", "🐠 Ornamental fish"],
];

export function speciesPicker(selected, catalog) {
  const wrap = h("div", { class: "stack" });
  for (const [cat, title] of GROUPS) {
    const items = catalog.filter((s) => s.category === cat);
    if (!items.length) continue;
    const grid = h("div", { class: "species-grid" });
    for (const s of items) {
      const opt = h("button", { type: "button", class: "species-opt" + (selected.has(s.id) ? " on" : ""), "aria-pressed": selected.has(s.id) ? "true" : "false",
        title: s.notes || s.name,
        onclick: () => {
          if (selected.has(s.id)) selected.delete(s.id); else selected.add(s.id);
          opt.classList.toggle("on", selected.has(s.id));
          opt.setAttribute("aria-pressed", selected.has(s.id) ? "true" : "false");
        } },
        h("span", { class: "e" }, s.icon), h("span", null, s.name),
        s.scientific_name ? h("span", { class: "sci" }, s.scientific_name) : null);
      grid.append(opt);
    }
    wrap.append(h("div", null, h("h3", null, title), grid));
  }
  return wrap;
}

export function onboardingPage(el, onDone, first) {
  const meta = state.meta;
  const selected = new Set(["cow", "goat", "chicken"]);
  const err = h("p", { class: "error-text" });
  const country = h("select", { name: "country", required: true },
    h("option", { value: "" }, "Choose your country…"),
    meta.countries.map((c) => h("option", { value: c.code }, c.name)));
  const currency = h("select", { name: "currency" }, meta.currencies.map((c) => h("option", { value: c }, c)));
  const unitsSel = h("select", { name: "units" }, h("option", { value: "metric" }, "Metric (kg, °C, litre)"), h("option", { value: "imperial" }, "Imperial (lb, °F, gallon)"));
  const note = h("div", { class: "hint" }, "Currency and units fill in from your country. You can change them.");
  // Guess the country from the browser's language (e.g. en-IN → India).
  const guess = (navigator.language || "").split("-")[1];
  if (guess && meta.countries.some((c) => c.code === guess)) country.value = guess;
  const syncCountry = () => {
    const c = meta.countries.find((x) => x.code === country.value);
    if (!c) return;
    currency.value = c.currency;
    unitsSel.value = c.units;
    note.textContent = `${c.name}: ${c.currency}, ${c.units} units. You can change them.`;
  };
  country.addEventListener("change", syncCountry);
  syncCountry();

  // Mode: a farm (animals, crops) or a home / small nursery with house plants only.
  let mode = "farm";
  const nameField = field("name", "Farm name", { required: true, placeholder: "e.g. Green Valley Farm" });
  const farmBits = h("div", { class: "form" });
  const modeBtn = (m, ico, title, sub) => h("button", { type: "button", class: "mode-card" + (m === mode ? " on" : ""), onclick: (e) => {
    mode = m;
    for (const b of e.currentTarget.parentElement.children) b.classList.toggle("on", b === e.currentTarget);
    farmBits.hidden = m !== "farm";
    nameField.firstChild.textContent = m === "farm" ? "Farm name" : "Name for your home or nursery";
    nameField.querySelector("input").placeholder = m === "farm" ? "e.g. Green Valley Farm" : "e.g. My home, Balcony jungle";
    submit.textContent = m === "farm" ? "Create my farm 🚜" : "Start with my plants 🪴";
  } }, h("span", { class: "big" }, ico), h("b", null, title), h("span", { class: "faint small" }, sub));
  const submit = h("button", { class: "btn primary", type: "submit" }, "Create my farm 🚜");
  const form = h("form", { class: "form" },
    h("div", { class: "mode-pick" },
      modeBtn("farm", "🚜", "A farm", "Animals, fish, crops and money"),
      modeBtn("home", "🪴", "House plants", "Indoor plants at home, or a small plant nursery")),
    nameField,
    h("div", { class: "two" }, h("label", null, "Country", country), field("region", "State / region (optional)")),
    h("div", { class: "two" }, h("label", null, "Currency", currency), h("label", null, "Units", unitsSel)),
    note,
    farmBits,
    err,
    h("div", { class: "row" },
      !first ? h("button", { type: "button", class: "btn", onclick: () => history.back() }, "Cancel") : null,
      h("span", { class: "spacer" }),
      submit));
  farmBits.append(
    h("h2", { style: { marginTop: "10px" } }, "What do you keep?"),
    h("p", { class: "muted", style: { marginTop: "-6px" } }, "Pick everything you farm. You can add more later. House plants are always included."),
    speciesPicker(selected, meta.species));

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const d = formData(form);
    if (mode === "farm" && !selected.size) { err.textContent = "Pick at least one animal or fish, or choose House plants above."; return; }
    try {
      const f = await busy(form.querySelector("button[type=submit]"), () =>
        api.post("/api/farms", { name: d.name, country: d.country, region: d.region, currency: d.currency, units: d.units, species: mode === "farm" ? [...selected] : [] }));
      toast(`🎉 ${f.name} is ready!`);
      onDone(f);
    } catch (ex) {
      err.textContent = ex.message;
    }
  });

  el.append(h("div", { class: "auth" }, h("div", { style: { width: "min(860px, 100%)" } },
    h("div", { class: "auth-hero" }, h("span", { class: "logo" }, "🏡"), h("h1", null, first ? `Welcome, ${state.user.name}!` : "New farm"),
      h("p", null, "Let's set up your farm, or just your house plants.")),
    h("div", { class: "card" }, form))));
}
