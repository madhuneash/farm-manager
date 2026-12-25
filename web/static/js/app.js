// Farm Manager web app: boot, router and the app shell (side nav, search, quick-add button).

import { api, ApiError, flushOutbox, outboxCount } from "./api.js";
import { h, clear, toast, modal, formTouched, confirmLeave, closeModals } from "./ui.js";
import { initScene, cycleTheme, getThemeChoice, getLook, applyLook } from "./scene.js";
import { state, loadMeta, loadMe, openFarm, savedFarmId, farmPath, isManager, isOwner, enabledSpecies } from "./state.js";
import { authPage, onboardingPage } from "./pages/auth.js";
import { dashboardPage } from "./pages/dashboard.js";
import { animalsPage, animalProfile, batchProfile, addAnimalModal, addBatchModal } from "./pages/animals.js";
import { breedingPage } from "./pages/breeding.js";
import { healthPage, vaccineModal, addProductModal } from "./pages/health.js";
import { moneyPage, addMoneyModal } from "./pages/money.js";
import { stockPage, itemModal } from "./pages/stock.js";
import { fishPage, waterModal } from "./pages/fish.js";
import { farmPage } from "./pages/farm.js";
import { housingPage, placePage, plannerPage, placeModal } from "./pages/housing.js";
import { scanPage, findTag } from "./pages/scan.js";
import { quickEventModal } from "./pages/events.js";
import { cropsPage, plotProfile, plotModal } from "./pages/crops.js";
import { pastTreesPage } from "./pages/trees.js";
import { helpPage } from "./pages/help.js";
import { plantsPage, houseplantProfile, guidePage, plantModal, plantBook } from "./pages/plants.js";
import { apiaryPage, hiveProfile, hiveModal } from "./pages/apiary.js";
import { remindersPage, noteModal } from "./pages/notes.js";
import { planningPage } from "./pages/planning.js";
import { warningsPage, earnersPage, sellTimePage, deathsPage, animalWeatherPage, weeklyPage, rotationsPage, marketPage, ordersPage, workersPage, sayModal } from "./pages/improve.js";
import { storesPage, storeProfile, storeModal } from "./pages/stores.js";

const app = document.getElementById("app");

// The menu, group by group. [short] is the label in the narrow bottom bar.
const NAV = [
  { path: "dashboard", label: "Today", ico: "🏡", group: "" },
  { path: "weekly", label: "Weekly report", ico: "📊", group: "" },
  { path: "planning", label: "Coming up", ico: "🗓️", group: "Planning", short: "Planning" },
  { path: "planner", label: "Plan a farm", ico: "📐", group: "Planning" },
  { path: "breeding/plan", label: "Plan breeding", ico: "🐣", group: "Planning" },
  { path: "reminders", label: "Reminders", ico: "🔔", group: "Planning" },
  { path: "animals", label: "All animals", ico: "🐄", group: "Animals", short: "Animals" },
  { path: "apiary", label: "Bees", ico: "🐝", group: "Animals" },
  { path: "fish", label: "Fish & water", ico: "🐟", group: "Animals" },
  { path: "housing", label: "Sheds & ponds", ico: "🏠", group: "Animals" },
  { path: "breeding", label: "Mating & births", ico: "💞", group: "Animals" },
  { path: "health", label: "Health & alerts", ico: "💉", group: "Animals" },
  { path: "warnings", label: "Do better", ico: "📈", group: "Animals" },
  { path: "stock", label: "Feed & stock", ico: "🌽", group: "Feed" },
  { path: "fodder", label: "Fodder", ico: "🌾", group: "Feed" },
  { path: "crops", label: "Crops & land", ico: "🌱", group: "Crops", short: "Crops" },
  { path: "rotations", label: "What to plant next", ico: "🔄", group: "Crops" },
  { path: "plants", label: "House plants", ico: "🪴", group: "Crops", short: "Plants" },
  { path: "compost", label: "Compost", ico: "🪱", group: "Crops" },
  { path: "money", label: "Money", ico: "💰", group: "Money and setup", manager: true },
  { path: "market", label: "Selling prices", ico: "🏷️", group: "Money and setup", manager: true },
  { path: "orders", label: "Orders & dues", ico: "📦", group: "Money and setup", manager: true },
  { path: "workers", label: "Workers & wages", ico: "👷", group: "Money and setup", manager: true },
  { path: "farm", label: "Farm setup", ico: "⚙️", group: "Money and setup", short: "Farm" },
];
const MOBILE_NAV = ["dashboard", "animals", "crops", "planning"];
// A home with no animals (house plants only) gets a plant-first menu.
const HOME_NAV = ["dashboard", "plants", "money", "farm"];
const HOME_HIDE = ["animals", "breeding", "health", "fish", "stock", "warnings", "weekly", "rotations", "market", "orders", "workers"];
const MONEY_PAGES = ["money", "earners", "sell-time", "market", "orders", "workers"];
const homeMode = () => !enabledSpecies().length;
// SECTION maps a detail route to the menu entry it belongs to.
const SECTION = { animal: "animals", batch: "animals", plot: "crops", "past-trees": "crops", houseplant: "plants", "plant-guide": "plants", hive: "apiary", store: "compost", stores: "compost", help: "health", place: "housing", earners: "warnings", "sell-time": "warnings", deaths: "warnings", "animal-weather": "warnings" };

const routes = {
  dashboard: dashboardPage,
  animals: animalsPage,
  animal: (el, [id]) => animalProfile(el, id),
  batch: (el, [id]) => batchProfile(el, id),
  breeding: breedingPage,
  health: healthPage,
  money: moneyPage,
  stock: stockPage,
  fish: fishPage,
  crops: cropsPage,
  "past-trees": pastTreesPage,
  help: (el, args) => helpPage(el, args),
  plot: (el, [id]) => plotProfile(el, id),
  plants: plantsPage,
  houseplant: (el, [id]) => houseplantProfile(el, id),
  "plant-guide": (el, [id]) => guidePage(el, id),
  apiary: apiaryPage,
  hive: (el, [id]) => hiveProfile(el, id),
  reminders: remindersPage,
  stores: (el) => storesPage(el),
  fodder: (el) => storesPage(el, "fodder"),
  compost: (el) => storesPage(el, "compost"),
  planning: planningPage,
  weekly: weeklyPage,
  warnings: warningsPage,
  earners: earnersPage,
  "sell-time": sellTimePage,
  deaths: deathsPage,
  "animal-weather": animalWeatherPage,
  rotations: rotationsPage,
  market: marketPage,
  orders: ordersPage,
  workers: workersPage,
  store: (el, [id]) => storeProfile(el, id),
  housing: housingPage,
  place: (el, [id]) => placePage(el, id),
  planner: plannerPage,
  farm: farmPage,
  scan: scanPage,
  find: (el, [tag]) => findTag(el, decodeURIComponent(tag || "")),
};

export function go(path) { location.hash = "#/" + path; }
// query returns the ?key=value part of the current hash route.
export function query() { return new URLSearchParams(location.hash.split("?")[1] || ""); }
export function rerender() { render(); }

async function boot() {
  initScene();
  registerServiceWorker();
  let at = location.hash;
  window.addEventListener("hashchange", async () => {
    const to = location.hash;
    if (to === at) return;
    if (formTouched()) { // stay on the page until the farmer says the form can go
      history.replaceState(null, "", at || "#/");
      if (!(await confirmLeave())) return;
      closeModals();
      if (location.hash !== to) { location.hash = to; return; }
    }
    closeModals();
    at = to;
    render();
  });
  window.addEventListener("online", () => { document.querySelector(".offline-bar")?.remove(); syncOutbox(); });
  window.addEventListener("offline", showOffline);
  if (!navigator.onLine) showOffline();
  try {
    await loadMeta();
  } catch {
    clear(app).append(h("div", { class: "boot" }, h("div", { class: "boot-logo" }, "🌧️"), h("p", null, "Can't reach the server. Check your connection and reload.")));
    return;
  }
  await render();
  syncOutbox();
}

function showOffline() {
  if (document.querySelector(".offline-bar")) return;
  document.body.appendChild(h("div", { class: "offline-bar" }, "📴 You're offline. New entries are saved on this device and sent when you're back online."));
}

async function syncOutbox() {
  if (!outboxCount()) return;
  const res = await flushOutbox();
  if (res.sent) toast(`✅ Sent ${res.sent} saved entr${res.sent === 1 ? "y" : "ies"} from offline`);
  for (const f of res.failed) toast(`⚠️ An offline entry was refused: ${f.reason}`, "err");
  if (res.sent && state.farm) render();
}

let rendering = 0;
async function render() {
  const ticket = ++rendering;
  const [pathPart] = (location.hash.replace(/^#\/?/, "") || "dashboard").split("?");
  const [route, ...args] = pathPart.split("/");

  // Signed in?
  if (!state.user) {
    try {
      await loadMe();
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        if (route === "find") sessionStorage.setItem("fm.after", location.hash);
        return authPage(clear(app), async () => { await loadMe(); afterLogin(); });
      }
      throw err;
    }
  }
  if (!state.farms.length) {
    return onboardingPage(clear(app), async (farm) => {
      await loadMe();
      await openFarm(farm.id);
      go("dashboard");
      render();
    }, true);
  }
  if (!state.farm) await openFarm(savedFarmId());
  if (ticket !== rendering) return;

  const main = shell(route, args);
  const handler = routes[route] || dashboardPage;
  if (MONEY_PAGES.includes(route) && !isManager()) { go("dashboard"); return; }
  try {
    await handler(main, args);
  } catch (err) {
    console.error(err);
    if (err instanceof ApiError && err.status === 401) { state.user = null; return render(); }
    main.append(h("div", { class: "card" }, h("p", { class: "error-text" }, "⚠️ " + err.message)));
  }
}

function afterLogin() {
  const after = sessionStorage.getItem("fm.after");
  sessionStorage.removeItem("fm.after");
  state.farm = null;
  if (after) location.hash = after; else render();
}

// markNav lights up a menu entry, for a page that only knows its group once it has loaded.
export function markNav(path) {
  for (const a of document.querySelectorAll(".side .nav a")) a.classList.toggle("active", a.getAttribute("href") === "#/" + path);
  showActive();
}

// showActive scrolls a long menu, never the page, so the open page's entry is in view.
function showActive() {
  const nav = document.querySelector(".side .nav"), on = nav?.querySelector("a.active");
  if (on) nav.scrollTop = Math.max(0, on.offsetTop - nav.offsetTop - nav.clientHeight + on.offsetHeight + 40);
}

function shell(route, args = []) {
  clear(app);
  document.querySelector(".fab-menu")?.remove(); // it belongs to the page it was opened on
  const section = route === "breeding" && args[0] === "plan" ? "breeding/plan" : SECTION[route] || route;
  const navItems = () => {
    const list = NAV.filter((n) => (!n.manager || isManager()) && !(homeMode() && HOME_HIDE.includes(n.path)));
    // A home's own plants come first; the groups stay whole.
    return homeMode() ? [...list.filter((n) => !n.group), ...list.filter((n) => n.group === "Crops"), ...list.filter((n) => n.group && n.group !== "Crops")] : list;
  };
  const navLinks = () => {
    const out = [];
    let group = "";
    for (const n of navItems()) {
      if (n.group !== group) { group = n.group; if (group) out.push(h("div", { class: "nav-head" }, group)); }
      out.push(h("a", { href: "#/" + n.path, class: section === n.path ? "active" : "" }, h("span", { class: "ico" }, n.ico), h("span", null, n.label)));
    }
    return out;
  };

  const farmSelect = h("select", { class: "farm-select", "aria-label": "Farm", onchange: async (e) => {
    if (e.target.value === "__new") {
      onboardingPage(clear(app), async (f) => { await loadMe(); await openFarm(f.id); go("dashboard"); render(); }, false);
      return;
    }
    await openFarm(e.target.value); go("dashboard"); render();
  } },
  state.farms.map((f) => h("option", { value: f.id, selected: f.id === state.farm.id }, `🏡 ${f.name}`)),
  h("option", { value: "__new" }, "＋ New farm…"));

  const themeLabels = { auto: "🕒", day: "☀️", dusk: "🌇", night: "🌙" };
  const themeBtn = h("button", { class: "btn icon theme-time", title: "Theme: follows the time of day (click to change)", onclick: () => {
    const t = cycleTheme();
    themeBtn.textContent = themeLabels[t];
    toast({ auto: "🕒 Theme follows the time of day", day: "☀️ Day theme", dusk: "🌇 Dusk theme", night: "🌙 Night theme" }[t]);
  } }, themeLabels[getThemeChoice()]);

  const lookSwitch = h("label", { class: "look-switch", title: "Switch between the animated farm look and a plain professional look" },
    h("input", { type: "checkbox", role: "switch", checked: getLook() === "pro", onchange: (e) => {
      applyLook(e.target.checked ? "pro" : "farm");
      toast(e.target.checked ? "Professional look" : "Animated farm look");
    } }), "Professional");

  const view = h("div", { id: "view" });
  const topbar = h("div", { class: "topbar" }, farmSelect, searchBox(), h("a", { class: "btn icon", href: "#/scan", title: "Scan a QR tag" }, "📷"), themeBtn, lookSwitch);
  const layout = h("div", { class: "shell" },
    h("aside", { class: "side" },
      h("a", { class: "brand", href: "#/dashboard" }, h("img", { class: "logo-img", src: "icon-192.png", alt: "" }), "Farm Manager"),
      h("nav", { class: "nav" }, navLinks()),
      h("div", { class: "side-foot" },
        h("div", null, `👤 ${state.user.name}`),
        h("div", null, `Role: ${state.farm.role}`),
        h("a", { href: "#", onclick: async (e) => { e.preventDefault(); await api.post("/api/auth/logout"); if (window.caches) await caches.delete("fm-v4-data"); state.user = null; state.farm = null; location.hash = ""; render(); } }, "Sign out"),
        h("div", { style: { marginTop: "8px" } }, h("a", { href: "https://github.com/madhuneash/farm-manager", target: "_blank", rel: "noopener" }, "Open source on GitHub")))),
    h("main", { class: "main" }, topbar, view));
  app.append(layout);
  const pick = homeMode() ? HOME_NAV : MOBILE_NAV;
  const mobile = navItems().filter((n) => pick.includes(n.path)).sort((a, b) => pick.indexOf(a.path) - pick.indexOf(b.path)).slice(0, 4);
  const inMore = !mobile.some((n) => n.path === section);
  app.append(h("nav", { class: "bottom-nav" }, mobile.map((n) =>
    h("a", { href: "#/" + n.path, class: section === n.path ? "active" : "" }, h("span", { class: "ico" }, n.ico), n.short || n.label)),
  h("a", { href: "#", class: inMore ? "active" : "", onclick: (e) => {
    e.preventDefault();
    const m = modal({ title: "All pages", icon: "☰", body: h("div", { class: "nav more-nav", onclick: (ev) => { if (ev.target.closest("a")) m.close(); } }, navLinks()) });
  } }, h("span", { class: "ico" }, "☰"), "More")));
  app.append(fab());
  showActive();
  return view;
}

function searchBox() {
  const results = h("div", { class: "search-results" });
  let timer;
  const input = h("input", { type: "search", placeholder: homeMode() ? "Find a plant by name, room or ID…" : "Find an animal, batch, plot, plant or place by ID or name…", "aria-label": "Search",
    oninput: () => {
      clearTimeout(timer);
      timer = setTimeout(async () => {
        const q = input.value.trim();
        clear(results);
        if (!q) return;
        const found = await api.get(farmPath("/lookup?q=" + encodeURIComponent(q)));
        const icon = { animal: "🐾", batch: "👥", location: "📍", plot: "🌱", houseplant: "🪴", propagation: "✂️" };
        results.append(h("div", { class: "card", style: { padding: "8px" } }, found.length ? h("div", { class: "list" }, found.map((r) =>
          h("a", { class: "item", href: r.type === "location" ? `#/place/${r.id}` : r.type === "propagation" ? "#/plants?tab=props" : `#/${r.type}/${r.id}`, onclick: () => { input.value = ""; clear(results); } },
            h("span", { class: "ico" }, icon[r.type]), h("div", { class: "main-text" }, h("div", { class: "title" }, [r.label.replace(/^ · /, ""), r.tag].filter(Boolean).join(" · ")), h("div", { class: "meta" }, r.type))))) :
          h("div", { class: "faint", style: { padding: "8px" } }, "Nothing found")));
      }, 200);
    },
    onkeydown: (e) => { if (e.key === "Escape") { input.value = ""; clear(results); } } });
  return h("div", { class: "search" }, h("span", { class: "ico" }, "🔎"), input, results);
}

function fab() {
  let menu = null;
  const close = () => { menu?.remove(); menu = null; };
  const item = (label, fn) => h("button", { class: "btn", onclick: () => { close(); fn(); } }, label);
  const btn = h("button", { class: "fab", title: "Quick add", "aria-label": "Quick add", onclick: () => {
    if (menu) return close();
    const farm = !homeMode(), boss = isManager();
    const stores = async () => (await api.get(farmPath("/stores"))).stores;
    const groups = [
      ["Every day", [
        farm && item("🎤 Say what you did", () => sayModal()),
        farm && item("📝 Record an event", () => quickEventModal()),
        farm && item("💧 Water test", () => waterModal()),
        item("💸 Add expense" + (boss ? " / income" : ""), () => addMoneyModal()),
        farm && boss && item("📦 Orders & dues", () => go("orders")),
        farm && boss && item("👷 Workers & wages", () => go("workers"))]],
      ["Animals", farm ? [
        item("🐄 Add animal", () => addAnimalModal()),
        item("👥 Add batch / flock / fish lot", () => addBatchModal()),
        item("🐓 Add breeding bird", () => addAnimalModal("", true)),
        boss && item("🐝 Add bee box", async () => hiveModal(null, (await api.get(farmPath("/apiary"))).apiary)),
        boss && item("🏠 Add shed, pen or pond", () => placeModal()),
        boss && item("💉 Add a vaccine", () => vaccineModal()),
        boss && item("💊 Add a medicine", () => addProductModal())] : []],
      ["Feed", farm && boss ? [
        item("🌽 Add feed or other stock", () => itemModal()),
        item("🌾 Add fodder store", async () => storeModal(null, await stores(), "fodder"))] : []],
      ["Crops", [
        farm && boss && item("🌱 Add crop plot", async () => plotModal(null, await api.get(farmPath("/land")))),
        boss && item("🪴 Add house plant", async () => plantModal(null, await plantBook())),
        item("📷 Identify a plant", () => go("plants?tab=identify")),
        farm && boss && item("🪱 Add compost bed", async () => storeModal(null, await stores(), "compost"))]],
      ["Planning", [
        item("🔔 Add a task", () => noteModal({ type: "farm", id: "", label: "" }, null, rerender)),
        boss && item("📐 Plan a new farm", () => go("planner")),
        item("🐣 Plan breeding", () => go("breeding/plan"))]],
    ];
    menu = h("div", { class: "fab-menu" }, groups.flatMap(([head, list]) => {
      const shown = list.filter(Boolean);
      return shown.length ? [h("div", { class: "nav-head" }, head), ...shown] : [];
    }));
    document.body.append(menu);
  } }, "＋");
  return btn;
}

function registerServiceWorker() {
  if ("serviceWorker" in navigator && location.protocol !== "file:") {
    navigator.serviceWorker.register("sw.js").catch(() => {});
  }
}

window.addEventListener("unhandledrejection", (e) => {
  const msg = e.reason?.message || String(e.reason);
  toast("⚠️ " + msg, "err");
});

export { isOwner };
boot();
