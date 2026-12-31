// On a touch screen, a swipe left or right goes to the next or the previous tab: first among the tabs inside the page, the
// innermost first, then among the pages of its section. The page stays under the finger and glides on when it is let go, while
// what is above the tabs stays where it is. The same as in the phone app.

const calm = matchMedia("(prefers-reduced-motion: reduce)");
let typed = false; // something was entered on the page itself, so a stray swipe must not leave it

// slides says whether something under the finger moves sideways itself: a wide table, a row of tabs, a drawing, a slider.
function slides(el, root) {
  for (; el && el !== root; el = el.parentElement) {
    if (el.matches("input, textarea, select, canvas")) return true;
    if (el.scrollWidth > el.clientWidth + 2 && /auto|scroll/.test(getComputedStyle(el).overflowX)) return true;
  }
  return false;
}

const tabRows = () => [...document.querySelectorAll(".main .tabs")].filter((r) => r.offsetParent && !r.closest("form, .swipe-picture"));

// step finds the tab a swipe leads to: [by] is 1 for the next and -1 for the one before. Null at the ends.
export function step(by) {
  for (const row of tabRows().reverse()) {
    const all = [...row.children].filter((x) => x.matches("button, a")), at = all.findIndex((x) => x.classList.contains("on"));
    if (at >= 0 && all[at + by]) return all[at + by];
  }
  if (typed) return null;
  const pages = [...document.querySelectorAll(".strip a")], at = pages.findIndex((x) => x.classList.contains("on"));
  return at < 0 ? null : pages[at + by] || null;
}

// below is what a tab moves: everything under its row, or the whole page for one of the section's pages.
const below = (tab) => {
  if (tab.closest(".strip")) return [...document.querySelectorAll("#view")];
  const row = tab.closest(".tabs"), all = [...row.parentElement.children];
  return all.slice(all.indexOf(row) + 1).filter((x) => !x.hidden);
};

// picture is a still copy of [els] lying exactly over them.
function picture(els) {
  const at = els.map((x) => x.getBoundingClientRect()), left = Math.min(...at.map((r) => r.left)), top = Math.min(...at.map((r) => r.top));
  const box = document.createElement("div");
  box.className = "main swipe-picture"; box.setAttribute("aria-hidden", "true"); box.inert = true;
  box.style.cssText = `left:${left}px;top:${top}px;width:${Math.max(...at.map((r) => r.right)) - left}px`;
  for (const x of els) {
    const copy = x.cloneNode(true), from = x.querySelectorAll("canvas");
    copy.querySelectorAll("canvas").forEach((c, i) => { try { c.getContext("2d").drawImage(from[i], 0, 0); } catch { /* a drawing that can't be copied stays blank */ } });
    copy.removeAttribute("id"); copy.style.transform = "";
    box.append(copy);
  }
  document.body.append(box);
  return box;
}

const put = (els, x) => { for (const e of els) e.style.transform = x ? `translate3d(${x}px,0,0)` : ""; };
let running = []; // the glides under way, so that a new touch can bring them to their end at once
const glide = (els, from, to, ms) => Promise.all(els.map((e) => { const a = e.animate([{ transform: `translate3d(${from}px,0,0)` }, { transform: `translate3d(${to}px,0,0)` }],
  { duration: calm.matches ? 0 : ms, easing: "cubic-bezier(.2,.75,.25,1)" }); running.push(a); return a.finished.catch(() => {}); }));

// built waits until the page that was opened stands in the place of [old].
const built = (old) => new Promise((done) => {
  const until = performance.now() + 1500;
  const look = () => { const now = document.querySelector("#view"); if ((now && now !== old && now.childElementCount) || performance.now() > until) done(now ? [now] : []); else requestAnimationFrame(look); };
  look();
});

// still: what glides in has made its entrance, so its cards don't rise as well.
const still = (els) => { els.forEach((e) => e.classList.add("still")); return els; };
let busy = false; // a page is still gliding
let moving = null; // the swipe under way: { by, w, x, els, old, back }

function start(by) {
  const tab = step(by);
  if (!tab) return false;
  const els = below(tab);
  if (!els.length) return false;
  document.documentElement.classList.add("swiping");
  moving = { by, tab, els, x: 0, w: els[0].getBoundingClientRect().width + 24, old: null, back: null };
  if (tab.closest(".tabs")) { // the next part is here already, so it comes in beside the old one
    // Picking a tab may draw its row anew, so the row is looked up again each time.
    const nth = tabRows().indexOf(tab.closest(".tabs")), at = [...tab.parentElement.children].indexOf(tab) - by;
    moving.old = picture(els);
    tab.click();
    const row = tabRows()[nth];
    moving.els = row ? still(below(row.children[0])) : [];
    moving.back = () => tabRows()[nth]?.children[at]?.click();
  }
  return true;
}

function follow(dx) {
  const m = moving;
  m.x = m.by > 0 ? Math.max(-m.w, Math.min(0, dx)) : Math.min(m.w, Math.max(0, dx));
  if (m.old) { put([m.old], m.x); put(m.els, m.x + m.by * m.w); } else put(m.els, m.x);
}

async function letGo(speed, on) {
  const m = moving, to = on ? -m.by * m.w : 0;
  moving = null; busy = true;
  const ms = Math.max(170, Math.min(340, (2.2 * Math.abs(to - m.x)) / Math.max(Math.abs(speed), 0.9)));
  try {
    if (m.old) {
      put([m.old], to); put(m.els, to + m.by * m.w);
      await Promise.all([glide([m.old], m.x, to, ms), glide(m.els, m.x + m.by * m.w, to + m.by * m.w, ms)]);
      if (!on) m.back();
    } else if (on) {
      const [was] = m.els, old = picture([was]);
      m.old = old;
      put([old], to); was.style.visibility = "hidden";
      const gone = glide([old], m.x, to, ms);
      m.tab.click();
      const now = still(await built(was));
      await Promise.all([gone, glide(now, m.x + m.by * m.w, 0, ms)]);
      was.style.visibility = "";
    } else { put(m.els, 0); await glide(m.els, m.x, 0, ms); }
  } finally {
    put(m.els, 0); m.old?.remove(); running = [];
    document.documentElement.classList.remove("swiping");
    busy = false;
  }
}

export function initSwipe() {
  addEventListener("hashchange", () => { typed = false; });
  document.addEventListener("input", (e) => { if (e.target.type !== "search" && e.target.closest(".main")) typed = true; });
  document.addEventListener("touchstart", (e) => {
    const on = e.target, main = on.closest?.(".main"), t = e.touches[0];
    if (busy) for (const a of running) a.finish();
    if (moving || !main || e.touches.length !== 1 || document.querySelector("#modal-root > *") || slides(on, main)) return;
    const x0 = t.clientX, y0 = t.clientY;
    let past = [[e.timeStamp, x0]], from = 0;
    const move = (ev) => {
      const c = ev.touches[0], dx = c.clientX - x0, dy = c.clientY - y0;
      if (ev.touches.length > 1) return end(ev, true);
      past = [...past.filter(([at]) => ev.timeStamp - at < 90), [ev.timeStamp, c.clientX]];
      if (!moving) {
        if (Math.abs(dx) < 10 && Math.abs(dy) < 10) return;
        if (busy) return; // the last page is just settling: this swipe takes over when it has
        if (Math.abs(dx) < 1.3 * Math.abs(dy) || String(getSelection()) || !start(dx < 0 ? 1 : -1)) return stop();
        from = dx;
      }
      follow(dx - from);
    };
    const stop = () => { on.removeEventListener("touchmove", move); on.removeEventListener("touchend", end); on.removeEventListener("touchcancel", cancel); };
    const end = (ev, off = false) => {
      stop();
      if (!moving) return;
      const [t0, a] = past[0], [, b] = past.at(-1), speed = off ? 0 : (b - a) / Math.max(1, ev.timeStamp - t0), far = -moving.x * moving.by;
      // A flick decides by its direction; a slow drag by how far the page has come.
      letGo(speed, !off && (Math.abs(speed) > 0.35 ? -speed * moving.by > 0 && far > 24 : far > moving.w * 0.4));
    };
    const cancel = (ev) => end(ev, true);
    // On the thing touched, not the page: it keeps getting these even when its tab has been replaced.
    on.addEventListener("touchmove", move, { passive: true }); on.addEventListener("touchend", end); on.addEventListener("touchcancel", cancel);
  }, { passive: true });
}
