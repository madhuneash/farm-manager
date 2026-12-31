// On a touch screen, a swipe left or right goes to the next or the previous tab: first among the tabs inside the page, the
// innermost first, then among the pages of its section. The same as in the phone app.

const FAR = 64; // px
let typed = false; // something was entered on the page itself, so a stray swipe must not leave it

// slides says whether something under the finger moves sideways itself: a wide table, a row of tabs, a drawing, a slider.
function slides(el, root) {
  for (; el && el !== root; el = el.parentElement) {
    if (el.matches("input, textarea, select, canvas")) return true;
    if (el.scrollWidth > el.clientWidth + 2 && /auto|scroll/.test(getComputedStyle(el).overflowX)) return true;
  }
  return false;
}

// step finds the tab a swipe leads to: [by] is 1 for the next and -1 for the one before. Null at the ends.
export function step(by) {
  const rows = [...document.querySelectorAll(".main .tabs")].filter((r) => r.offsetParent && !r.closest("form"));
  for (const row of rows.reverse()) {
    const all = [...row.children].filter((x) => x.matches("button, a")), at = all.findIndex((x) => x.classList.contains("on"));
    if (at >= 0 && all[at + by]) return all[at + by];
  }
  if (typed) return null;
  const pages = [...document.querySelectorAll(".strip a")], at = pages.findIndex((x) => x.classList.contains("on"));
  return at < 0 ? null : pages[at + by] || null;
}

export function initSwipe() {
  let from = null;
  addEventListener("hashchange", () => { typed = false; });
  document.addEventListener("input", (e) => { if (e.target.type !== "search" && e.target.closest(".main")) typed = true; });
  document.addEventListener("touchstart", (e) => {
    const main = e.target.closest?.(".main"), t = e.touches[0];
    from = main && e.touches.length === 1 && !document.querySelector("#modal-root > *") && !slides(e.target, main) ? [t.clientX, t.clientY] : null;
  }, { passive: true });
  document.addEventListener("touchcancel", () => { from = null; }, { passive: true });
  document.addEventListener("touchend", (e) => {
    if (!from) return;
    const t = e.changedTouches[0], dx = t.clientX - from[0], dy = t.clientY - from[1];
    from = null;
    if (Math.abs(dx) < FAR || Math.abs(dx) < 2 * Math.abs(dy) || String(getSelection())) return;
    step(dx < 0 ? 1 : -1)?.click();
  }, { passive: true });
}
