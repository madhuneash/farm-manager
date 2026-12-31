// Farm Manager web app: boot, router and the app shell (side nav, search, quick-add button).

import { api, ApiError, flushOutbox, outboxCount } from "./api.js";
import { h, clear, toast, modal, tools, formTouched, confirmLeave, closeModals } from "./ui.js";
import { initScene, cycleTheme, getThemeChoice, getLook, applyLook } from "./scene.js";
import { state, loadMeta, loadMe, openFarm, savedFarmId, farmPath, isManager, isOwner, enabledSpecies } from "./state.js";

// Pages load when they're first opened. [page] gives a function that loads its file and calls one of its functions.
const files = new Map();
const load = (file) => {
  if (!files.has(file)) files.set(file, import(`./pages/${file}.js`).catch((err) => { files.delete(file); throw err; }));
  return files.get(file);
};
const page = (file, name) => async (...args) => (await load(file))[name](...args);

const app = document.getElementById("app");

// On the public demo there are no accounts and nothing is kept for offline use: its own start page takes over.
const DEMO = !!document.querySelector("meta[name=farm-demo]");

// The menu: one entry for each part of the farm. The pages inside a part show under it while it is open, and all of them
// under "More" on a phone. [short] is the label in the narrow bottom bar.
const NAV = [
  { path: "dashboard", label: "Home", ico: "🏡", sub: [["ask", "Ask your farm", "💬"], ["weekly", "Weekly report", "📊"]] },
  { path: "animals", label: "Animals", ico: "🐄", sub: [["apiary", "Bees", "🐝"], ["fish", "Fish & water", "🐟"], ["housing", "Sheds & ponds", "🏠"], ["breeding", "Mating & births", "💞"], ["warnings", "Do better", "📈"]] },
  { path: "health", label: "Health & alerts", ico: "💉" },
  { path: "stock", label: "Feed & stock", ico: "🌽", short: "Feed", sub: [["fodder", "Fodder", "🌾"]] },
  { path: "crops", label: "Crops & land", ico: "🌱", short: "Crops", sub: [["plants", "House plants", "🪴"], ["compost", "Compost", "🪱"], ["rotations", "What to plant next", "🔄"]] },
  { path: "planning", label: "Planning", ico: "🗓️", sub: [["planner", "Plan a farm", "📐"], ["breeding/plan", "Plan breeding", "🐣"], ["reminders", "Reminders", "🔔"]] },
  { path: "shop", label: "Website shop", ico: "🛒" },
  { path: "money", label: "Money", ico: "💰", manager: true, sub: [["market", "Selling prices", "🏷️"], ["orders", "Orders & dues", "📦"], ["workers", "Workers & wages", "👷"]] },
  { path: "farm", label: "Farm setup", ico: "⚙️", short: "Farm" },
];
const MOBILE_NAV = ["dashboard", "animals", "crops", "planning"];
// A home with no animals (house plants only) gets a plant-first menu.
const HOME_NAV = ["dashboard", "plants", "money", "farm"];
const HOME_HIDE = ["animals", "health", "stock", "weekly", "rotations", "market", "orders", "workers"];
const MONEY_PAGES = ["money", "earners", "sell-time", "market", "orders", "workers"];
const homeMode = () => !enabledSpecies().length;
// SECTION maps a detail route to the menu entry it belongs to.
const SECTION = { animal: "animals", batch: "animals", plot: "crops", "past-trees": "crops", houseplant: "plants", "plant-guide": "plants", hive: "apiary", store: "compost", stores: "compost", help: "health", place: "housing", earners: "warnings", "sell-time": "warnings", deaths: "warnings", "animal-weather": "warnings" };

// Each route's file and page; a "$" before the name passes the first part of the route (an id) on its own.
const ROUTES = {
  dashboard: ["dashboard", "dashboardPage"],
  animals: ["animals", "animalsPage"], animal: ["animals", "$animalProfile"], batch: ["animals", "$batchProfile"],
  breeding: ["breeding", "breedingPage"],
  health: ["health", "healthPage"],
  money: ["money", "moneyPage"],
  stock: ["stock", "stockPage"],
  fish: ["fish", "fishPage"],
  crops: ["crops", "cropsPage"], plot: ["crops", "$plotProfile"], "past-trees": ["trees", "pastTreesPage"],
  help: ["help", "helpPage"],
  ask: ["ask", "askPage"],
  plants: ["plants", "plantsPage"], houseplant: ["plants", "$houseplantProfile"], "plant-guide": ["plants", "$guidePage"],
  apiary: ["apiary", "apiaryPage"], hive: ["apiary", "$hiveProfile"],
  reminders: ["notes", "remindersPage"],
  planning: ["planning", "planningPage"],
  weekly: ["improve", "weeklyPage"], warnings: ["improve", "warningsPage"], earners: ["improve", "earnersPage"], "sell-time": ["improve", "sellTimePage"],
  deaths: ["improve", "deathsPage"], "animal-weather": ["improve", "animalWeatherPage"], rotations: ["improve", "rotationsPage"],
  market: ["improve", "marketPage"], orders: ["improve", "ordersPage"], workers: ["improve", "workersPage"],
  stores: ["stores", "storesPage", ""], fodder: ["stores", "storesPage", "fodder"], compost: ["stores", "storesPage", "compost"], store: ["stores", "$storeProfile"],
  housing: ["housing", "housingPage"], place: ["housing", "$placePage"], planner: ["housing", "plannerPage"],
  shop: ["shop", "shopPage"],
  farm: ["farm", "farmPage"],
  scan: ["scan", "scanPage"], find: ["scan", "$findTag"],
};

// openPage loads a route's file and draws it in [el], unless the farmer has moved on meanwhile.
async function openPage(route, el, args, current) {
  const [file, name, fixed] = ROUTES[route] || ROUTES.dashboard;
  const mod = await load(file);
  if (!current()) return;
  if (route === "find") return mod.findTag(el, decodeURIComponent(args[0] || ""));
  if (fixed !== undefined) return mod[name](el, fixed || undefined);
  return name[0] === "$" ? mod[name.slice(1)](el, args[0]) : mod[name](el, args);
}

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
  // The first page's file comes along with the answers it needs, not after them.
  if (savedFarmId()) load((ROUTES[routeNow().route] || ROUTES.dashboard)[0]).catch(() => {});
  try {
    await Promise.all([loadMeta(), loadMe()]);
  } catch {
    clear(app).append(h("div", { class: "boot" }, h("div", { class: "boot-logo" }, "🌧️"), h("p", null, "Can't reach the server. Check your connection and reload.")));
    return;
  }
  await render(true);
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

function routeNow() {
  const [pathPart] = (location.hash.replace(/^#\/?/, "") || "dashboard").split("?");
  const [route, ...args] = pathPart.split("/");
  return { route, args };
}

let rendering = 0;
// render draws the page the address asks for; [asked] says loadMe() has just answered.
async function render(asked = false) {
  const ticket = ++rendering;
  const { route, args } = routeNow();

  // Signed in?
  if (!state.user) {
    if (!asked) await loadMe();
    if (!state.user) {
      if (DEMO) { location.replace("/demo?ended"); return; }
      if (route === "find") sessionStorage.setItem("fm.after", location.hash);
      const { authPage } = await load("auth");
      return authPage(clear(app), async () => { await loadMe(); afterLogin(); });
    }
  }
  if (!state.farms.length) {
    const { onboardingPage } = await load("auth");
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
  if (MONEY_PAGES.includes(route) && !isManager()) { go("dashboard"); return; }
  try {
    await openPage(route, main, args, () => ticket === rendering);
    // What the open menu already lists isn't repeated on the page beside it.
    const listed = new Set([...document.querySelectorAll(".side .nav a")].map((a) => a.getAttribute("href")));
    for (const t of main.querySelectorAll(".page-tools .tool")) t.classList.toggle("in-menu", listed.has(t.getAttribute("href")));
    // A page with its own add button doesn't need the floating one beside it.
    const own = [...main.querySelectorAll(".page-head .btn.primary")].some((b) => b.textContent.startsWith("＋"));
    if (ticket === rendering) document.querySelector(".fab")?.toggleAttribute("hidden", own);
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
  document.querySelector(".fab-back")?.remove(); // it belongs to the page it was opened on
  const section = route === "breeding" && args[0] === "plan" ? "breeding/plan" : SECTION[route] || route;
  // The menu as this farm and person see it. A home with only plants gets those first, and no animal pages.
  const parts = () => {
    let list = NAV.filter((n) => !n.manager || isManager());
    if (homeMode()) {
      list = list.map((n) => n.path === "crops" ? { path: "plants", label: "House plants", ico: "🪴", short: "Plants", sub: [["crops", "Crops & land", "🌱"], ["compost", "Compost", "🪱"]] } : n)
        .filter((n) => !HOME_HIDE.includes(n.path)).map((n) => ({ ...n, sub: (n.sub || []).filter(([p]) => !HOME_HIDE.includes(p)) }));
    }
    return list;
  };
  const inside = (n) => n.path === section || (n.sub || []).some(([p]) => p === section);
  const navLinks = () => parts().flatMap((n) => [
    h("a", { href: "#/" + n.path, class: section === n.path ? "active" : "" }, h("span", { class: "ico" }, n.ico), h("span", null, n.label)),
    ...(inside(n) ? (n.sub || []).map(([p, name, ico]) => h("a", { href: "#/" + p, class: "sub" + (section === p ? " active" : "") }, h("span", { class: "ico" }, ico), h("span", null, name))) : []),
  ]);
  const allPages = (close) => h("div", { class: "more-groups", onclick: (ev) => { if (ev.target.closest("a")) close(); } }, parts().map((n) => h("div", null,
    n.sub?.length ? h("h3", null, n.label) : null, tools([[n.ico, n.sub?.length && n.path === "animals" ? "All animals" : n.label, "#/" + n.path], ...(n.sub || []).map(([p, name, ico]) => [ico, name, "#/" + p])]))));
  const openAll = () => { const m = modal({ title: "All pages", icon: "🧭", body: allPages(() => m.close()) }); };

  const farmSelect = h("select", { class: "farm-select", "aria-label": "Farm", onchange: async (e) => {
    if (e.target.value === "__new") {
      const { onboardingPage } = await load("auth");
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
  const topbar = h("div", { class: "topbar" }, farmSelect, searchBox(), h("a", { class: "btn icon", href: "#/scan", title: "Scan a QR tag" }, "📷"), bell(), themeBtn, lookSwitch);
  const layout = h("div", { class: "shell" },
    h("aside", { class: "side" },
      h("a", { class: "brand", href: "#/dashboard" }, h("img", { class: "logo-img", src: "icon-192.png", alt: "" }), "Farm Manager"),
      h("nav", { class: "nav" }, navLinks()),
      h("div", { class: "side-foot" },
        h("div", null, `👤 ${state.user.name}`),
        h("div", null, `Role: ${state.farm.role}`),
        h("a", { href: "#", onclick: async (e) => { e.preventDefault(); await api.post("/api/auth/logout"); if (window.caches) for (const k of await caches.keys()) if (k.endsWith("-data")) await caches.delete(k); state.user = null; state.farm = null; location.hash = ""; render(); } }, "Sign out"),
        h("div", { style: { marginTop: "8px" } }, h("a", { href: "https://github.com/madhuneash/farm-manager", target: "_blank", rel: "noopener" }, "Open source on GitHub")))),
    h("main", { class: "main" }, topbar, view));
  app.append(layout);
  const pick = homeMode() ? HOME_NAV : MOBILE_NAV;
  const mobile = parts().filter((n) => pick.includes(n.path)).sort((a, b) => pick.indexOf(a.path) - pick.indexOf(b.path)).slice(0, 4);
  const inMore = !mobile.some(inside);
  app.append(h("nav", { class: "bottom-nav" }, mobile.map((n) =>
    h("a", { href: "#/" + n.path, class: inside(n) ? "active" : "" }, h("span", { class: "ico" }, n.ico), n.short || n.label)),
  h("a", { href: "#", class: inMore ? "active" : "", onclick: (e) => {
    e.preventDefault(); openAll();
  } }, h("span", { class: "ico" }, "☰"), "More")));
  app.append(fab());
  showActive();
  return view;
}

// bell counts what needs attention, and opens the alerts: a row for each kind, then what is late or due.
function bell() {
  const badge = h("span", { class: "badge", hidden: true });
  const at = h("button", { class: "btn icon bell", title: "Alerts", "aria-label": "Alerts", onclick: async () => {
    const [{ alertsSheet }, list] = await Promise.all([load("alerts"), api.get(farmPath("/reminders"))]);
    const m = modal({ title: "Alerts", icon: "🔔", body: h("div", { class: "stack", onclick: (e) => { if (e.target.closest("a")) m.close(); } }, alertsSheet(list)) });
  } }, "🔔", badge);
  api.get(farmPath("/reminders")).then((list) => { const n = list.filter((r) => r.level === "alert").length; badge.textContent = n > 99 ? "99+" : n; badge.hidden = !n; }).catch(() => {});
  return at;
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

// What the quick-add button opens, each from its own page's file.
const addAnimalModal = page("animals", "addAnimalModal");
const addBatchModal = page("animals", "addBatchModal");
const vaccineModal = page("health", "vaccineModal");
const addProductModal = page("health", "addProductModal");
const addMoneyModal = page("money", "addMoneyModal");
const itemModal = page("stock", "itemModal");
const waterModal = page("fish", "waterModal");
const placeModal = page("housing", "placeModal");
const quickEventModal = page("events", "quickEventModal");
const plotModal = page("crops", "plotModal");
const plantModal = page("plants", "plantModal");
const plantBook = page("plants", "plantBook");
const hiveModal = page("apiary", "hiveModal");
const noteModal = page("notes", "noteModal");
const sayModal = page("improve", "sayModal");
const storeModal = page("stores", "storeModal");

function fab() {
  let menu = null;
  const onKey = (e) => { if (e.key === "Escape") { close(); btn.focus(); } };
  const close = () => { menu?.remove(); menu = null; btn.setAttribute("aria-expanded", "false"); document.removeEventListener("keydown", onKey); };
  const item = (label, fn) => h("button", { class: "btn", onclick: () => { close(); fn(); } }, label);
  const btn = h("button", { class: "fab", title: "Quick add", "aria-label": "Quick add", "aria-haspopup": "dialog", "aria-expanded": "false", onclick: () => {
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
        boss && item("🛒 Sell on the website", () => go("shop?add=1")),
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
    menu = h("div", { class: "fab-back", onclick: (e) => { if (e.target === menu) close(); } },
      h("div", { class: "fab-menu", role: "dialog", "aria-modal": "true", "aria-label": "Quick add" },
        h("div", { class: "menu-head" }, h("h2", null, "＋ Quick add"), h("button", { class: "btn ghost icon", type: "button", "aria-label": "Close", onclick: close }, "✕")),
        groups.flatMap(([head, list]) => {
          const shown = list.filter(Boolean);
          return shown.length ? [h("div", { class: "nav-head" }, head), ...shown] : [];
        })));
    document.body.append(menu);
    btn.setAttribute("aria-expanded", "true");
    document.addEventListener("keydown", onKey);
    menu.querySelector(".menu-head .btn").focus({ preventScroll: true });
  } }, "＋");
  return btn;
}

function registerServiceWorker() {
  if (!DEMO && "serviceWorker" in navigator && location.protocol !== "file:") {
    navigator.serviceWorker.register("sw.js").catch(() => {});
  }
}

window.addEventListener("unhandledrejection", (e) => {
  const msg = e.reason?.message || String(e.reason);
  toast("⚠️ " + msg, "err");
});

export { isOwner };
boot();
