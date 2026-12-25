// The living background: time-of-day sky, stars, swaying grass, fireflies and gentle parallax.

const NS = "http://www.w3.org/2000/svg";
const THEME_KEY = "fm.theme"; // auto | day | dusk | night

function svg(tag, attrs) {
  const el = document.createElementNS(NS, tag);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
  return el;
}

// Seeded random so the scene looks the same on every load.
function rng(seed) {
  return () => {
    seed = (seed * 16807) % 2147483647;
    return (seed - 1) / 2147483646;
  };
}

export function timeOfDay(date = new Date()) {
  const h = date.getHours() + date.getMinutes() / 60;
  if (h >= 6.5 && h < 17.5) return "day";
  if ((h >= 17.5 && h < 19.5) || (h >= 5.5 && h < 6.5)) return "dusk";
  return "night";
}

export function getThemeChoice() { return localStorage.getItem(THEME_KEY) || "auto"; }

export function applyTheme(choice = getThemeChoice()) {
  localStorage.setItem(THEME_KEY, choice);
  // The professional look has no scene, so it always takes the day colours.
  const t = getLook() === "pro" ? "day" : choice === "auto" ? timeOfDay() : choice;
  document.documentElement.dataset.time = t;
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) meta.content = { day: "#3f8f4a", dusk: "#5b6fb8", night: "#071530" }[t];
  return t;
}

const LOOK_KEY = "fm.look"; // farm (animated scene) | pro (plain, professional)

export function getLook() { return localStorage.getItem(LOOK_KEY) === "pro" ? "pro" : "farm"; }

export function applyLook(look = getLook()) {
  localStorage.setItem(LOOK_KEY, look);
  if (look === "pro") document.documentElement.dataset.look = "pro";
  else delete document.documentElement.dataset.look;
  applyTheme();
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta && look === "pro") meta.content = "#1f5f8b";
  return look;
}

export function cycleTheme() {
  const order = ["auto", "day", "dusk", "night"];
  const next = order[(order.indexOf(getThemeChoice()) + 1) % order.length];
  applyTheme(next);
  return next;
}

export function initScene() {
  applyLook();
  const root = document.querySelector(".scene-svg");
  if (!root) return;
  const rand = rng(42);

  const stars = root.querySelector(".stars");
  for (let i = 0; i < 90; i++) {
    const s = svg("circle", { class: "star", cx: (rand() * 1600).toFixed(0), cy: (rand() * 480).toFixed(0), r: (rand() * 1.6 + .4).toFixed(1) });
    s.style.animationDelay = `${(-rand() * 3).toFixed(2)}s`;
    s.style.animationDuration = `${(2 + rand() * 3).toFixed(2)}s`;
    stars.appendChild(s);
  }

  const grass = root.querySelector(".grass");
  for (let x = -40; x < 1640; x += 9) {
    const hgt = 14 + rand() * 22, lean = (rand() - .5) * 10;
    const y = 880 + rand() * 20;
    const blade = svg("path", { class: "grass-blade", d: `M${x} ${y} q${lean} ${-hgt / 2} ${lean * 1.6} ${-hgt}` });
    blade.style.animationDelay = `${(-rand() * 3).toFixed(2)}s`;
    blade.style.animationDuration = `${(2.2 + rand() * 1.8).toFixed(2)}s`;
    grass.appendChild(blade);
  }

  const flies = root.querySelector(".fireflies");
  for (let i = 0; i < 26; i++) {
    const f = svg("circle", { class: "firefly", cx: (rand() * 1600).toFixed(0), cy: (560 + rand() * 300).toFixed(0), r: (1.5 + rand() * 1.5).toFixed(1) });
    f.style.animationDelay = `${(-rand() * 9).toFixed(2)}s`;
    f.style.animationDuration = `${(6 + rand() * 6).toFixed(2)}s`;
    flies.appendChild(f);
  }

  applyTheme();
  // Follow the clock while in auto mode.
  setInterval(() => { if (getThemeChoice() === "auto" && getLook() !== "pro") applyTheme("auto"); }, 60 * 1000);

  // Parallax: layers drift a little with the pointer (desktop) or the phone's tilt.
  if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  const layers = [...root.querySelectorAll(".parallax")].map((el) => ({ el, depth: Number(el.dataset.depth || 0) }));
  let tx = 0, ty = 0, pending = false;
  const apply = () => {
    pending = false;
    for (const l of layers) l.el.style.transform = `translate(${(tx * l.depth * 18).toFixed(1)}px, ${(ty * l.depth * 8).toFixed(1)}px)`;
  };
  const queue = () => { if (!pending) { pending = true; requestAnimationFrame(apply); } };
  window.addEventListener("pointermove", (e) => {
    tx = (e.clientX / innerWidth - .5) * -1;
    ty = (e.clientY / innerHeight - .5) * -1;
    queue();
  }, { passive: true });
  window.addEventListener("deviceorientation", (e) => {
    if (e.gamma == null) return;
    tx = Math.max(-1, Math.min(1, e.gamma / 30)) * -1;
    ty = Math.max(-1, Math.min(1, (e.beta - 40) / 40)) * -1;
    queue();
  }, { passive: true });
}
