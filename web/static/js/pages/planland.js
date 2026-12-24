// The planner's drawings: the land with any shape typed in by its sides, the blueprint from above, the farm in three
// dimensions, and the same outlines on a photo of the land.

import { api } from "../api.js";
import { h, clear, toast } from "../ui.js";
import { farmPath } from "../state.js";

export const FT = 0.3048;
const num = (v) => Number(String(v ?? "").replace(",", ".")) || 0;
const show = (m, by) => m ? String(Math.round(m / by * 10) / 10) : "";
const len = (m, feet) => `${Math.round((feet ? m / FT : m) * 10) / 10} ${feet ? "ft" : "m"}`;
export const svg = (tag, attrs, ...kids) => {
  const e = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v);
  e.append(...kids.filter((x) => x != null));
  return e;
};
export const FILL = { shed: "#5b86c4", pond: "#2fa8c9", store: "#f59e0b", sick: "#f43f5e", manure: "#8a5a3b" };
export const blockName = (b) => b.kind === "shed" || b.kind === "pond" ? `${b.name} ${b.kind}` : b.name;
const SHAPES = [["rect", "▭ Rectangle"], ["l", "⅃ L-shape"], ["triangle", "△ Triangle"], ["quad", "▱ Four uneven sides"], ["walk", "🚶 Walk round it"], ["area", "Only the area"]];
const DIRS = [["e", "→ East"], ["s", "↓ South"], ["w", "← West"], ["n", "↑ North"], ["ne", "↗ North-east"], ["se", "↘ South-east"], ["sw", "↙ South-west"], ["nw", "↖ North-west"]];
const CORNERS = [["ne", "↗ North-east"], ["nw", "↖ North-west"], ["se", "↘ South-east"], ["sw", "↙ South-west"]];
const THINGS = [["house", "🏠 House"], ["well", "🕳️ Well"], ["trees", "🌳 Trees"], ["other", "📦 Something else"]];
const THING_ICON = { house: "🏠", well: "🕳️", trees: "🌳", other: "📦" };

// ---------------------------------------------------------------- the land, seen from above

// landSvg draws one piece to scale with the length of each side, and whatever extra draws on it.
function landSvg(p, feet, { road = "", numbers = false, extra = () => [], label = "The land from above", tall = "46vh", text = 22 } = {}) {
  const W = p.east_west_m, H = p.north_south_m, k = 800 / Math.max(W, H * 1.2), out = text * 1.7 + 4, pad = out + 30;
  const words = (x, y, said, more = {}) => svg("text", { x, y, "text-anchor": "middle", "dominant-baseline": "central", fill: "currentColor", "font-size": text, ...more }, said);
  const pts = p.points.map(([x, y]) => [x * k, y * k]);
  const g = svg("g", { transform: `translate(${pad} ${pad})` }, svg("polygon", { points: pts.map((q) => q.join(",")).join(" "), fill: "currentColor", "fill-opacity": 0.06, stroke: "currentColor", "stroke-width": 2.5, "stroke-dasharray": "14 8", "stroke-linejoin": "round" }));
  if (road) {
    const s = { north: [0, -out - 24, W * k, 24], south: [0, H * k + out, W * k, 24], west: [-out - 24, 0, 24, H * k], east: [W * k + out, 0, 24, H * k] }[road], up = road === "west" || road === "east";
    const cx = s[0] + s[2] / 2, cy = s[1] + s[3] / 2;
    g.append(svg("rect", { x: s[0], y: s[1], width: s[2], height: s[3], rx: 4, fill: "currentColor", "fill-opacity": 0.28 }), words(cx, cy, "Road", { "font-size": Math.min(24, text), ...(up ? { transform: `rotate(-90 ${cx} ${cy})` } : {}) }));
  }
  pts.forEach((a, i) => { // each side's length, just outside it
    const b = pts[(i + 1) % pts.length], dx = b[0] - a[0], dy = b[1] - a[1], l = Math.hypot(dx, dy);
    if (l < text * 3) return;
    let turn = Math.atan2(dy, dx) * 180 / Math.PI;
    const x = (a[0] + b[0]) / 2 + dy / l * (text - 2), y = (a[1] + b[1]) / 2 - dx / l * (text - 2);
    if (turn > 90 || turn <= -90) turn += 180;
    g.append(words(x, y, len(l / k, feet), { transform: `rotate(${turn} ${x} ${y})` }));
  });
  for (const t of p.things || []) {
    const x = t.from_west_m * k, y = t.from_north_m * k, w = t.east_west_m * k, d = t.north_south_m * k;
    g.append(svg("rect", { x, y, width: w, height: d, fill: "currentColor", "fill-opacity": 0.22, stroke: "currentColor", "stroke-width": 1.5 }), words(x + w / 2, y + d / 2, THING_ICON[t.kind] || "📦", { "font-size": 26 }));
  }
  g.append(...extra(k, words));
  if (numbers) pts.forEach((q, i) => g.append(svg("circle", { cx: q[0], cy: q[1], r: text * 0.8, fill: "#e11d48" }), words(q[0], q[1], String(i + 1), { fill: "#fff", "font-weight": 700 })));
  g.append(words(W * k + pad - 22, -pad + 24, "N ↑", { "font-weight": 700 }));
  return svg("svg", { viewBox: `0 0 ${W * k + 2 * pad} ${H * k + 2 * pad}`, role: "img", "aria-label": label, style: `width:100%;max-height:${tall};display:block` }, g);
}

// blueprint draws a piece of the plan from above, to scale, with north at the top.
export function blueprint(p, i, feet) {
  const blocks = p.blocks.filter((b) => b.piece === i);
  return landSvg(p.pieces[i], feet, { road: p.input.road, tall: "70vh", text: innerWidth < 700 ? 34 : 22, label: `Blueprint of the farm: ${blocks.map((b) => `${b.number} ${blockName(b)}`).join(", ")}`, extra: (k, words) => blocks.flatMap((b) => {
    const x = b.x * k, y = b.y * k, w = b.length_m * k, d = b.width_m * k;
    return [b.yard_m ? svg("rect", { x, y: y + d, width: w, height: b.yard_m * k, fill: "#10b981", "fill-opacity": 0.2, stroke: "#10b981", "stroke-dasharray": "8 6" }) : null,
      svg("rect", { x, y, width: w, height: d, fill: FILL[b.kind] }, svg("title", {}, blockName(b))),
      svg("circle", { cx: x + w / 2, cy: y + d / 2, r: innerWidth < 700 ? 28 : 17, fill: "#0a1128", "fill-opacity": 0.8 }), words(x + w / 2, y + d / 2, String(b.number), { fill: "#fff", "font-weight": 700 })].filter(Boolean);
  }) });
}

const blank = () => ({ shape: "rect", things: [], sides: [], steps: [], corner: "ne" });

// landEditor asks for the land piece by piece and draws each as it is typed. read() gives metres.
export function landEditor(from, unit, units, onchange) {
  let pieces = from?.length ? structuredClone(from).map((p) => ({ ...blank(), ...p, sides: p.sides || [], steps: p.steps || [], things: p.things || [] })) : [blank()];
  const box = h("div", { class: "stack", style: { marginTop: "14px" } }), total = h("p", { class: "muted small" });
  const feet = () => ["cent", "acre", "guntha", "sqft"].includes(unit), by = () => feet() ? FT : 1;
  let sketches = [], timer = 0, turn = 0;
  const changed = () => { onchange(); clearTimeout(timer); timer = setTimeout(draw, 250); };
  const read = () => pieces.map((p) => {
    const q = { name: p.name || "", shape: p.shape, things: p.things };
    if (p.shape === "rect" || p.shape === "l") Object.assign(q, { east_west_m: p.east_west_m || 0, north_south_m: p.north_south_m || 0 });
    if (p.shape === "l") Object.assign(q, { cut_ew_m: p.cut_ew_m || 0, cut_ns_m: p.cut_ns_m || 0, corner: p.corner || "ne" });
    if (p.shape === "triangle") q.sides = [0, 1, 2].map((i) => p.sides[i] || 0);
    if (p.shape === "quad") Object.assign(q, { sides: [0, 1, 2, 3].map((i) => p.sides[i] || 0), diagonal_m: p.diagonal_m || 0 });
    if (p.shape === "walk") q.steps = p.steps.filter((s) => s.m > 0);
    if (p.shape === "area") q.area_m2 = p.area_m2 || 0;
    return q;
  });
  const started = (q) => (q.east_west_m && q.north_south_m) || q.sides?.every(Boolean) || q.steps?.length > 1 || q.area_m2;
  async function draw() {
    const mine = ++turn, asked = read();
    let got;
    try { got = (await api.post(farmPath("/farm-plans/land"), { pieces: asked })).pieces; } catch { return; }
    if (mine !== turn) return;
    let m2 = 0;
    got.forEach((p, i) => {
      if (!sketches[i]) return;
      if (p.error) { clear(sketches[i]).append(h("p", { class: started(asked[i]) ? "error-text" : "faint small" }, started(asked[i]) ? "⚠️ " + p.error : "The drawing appears as you type.")); return; }
      m2 += p.area_m2;
      clear(sketches[i]).append(landSvg(p, feet(), { text: 34 }), h("p", { class: "small" }, h("b", null, areaWords(p.area_m2)), p.closing_m ? ` · the last side comes to ${len(p.closing_m, feet())}` : "", p.shape === "quad" && p.assumed ? " · without the diagonal this shape is a guess" : ""));
    });
    total.textContent = got.length > 1 && m2 ? `All the land together: ${areaWords(m2)}` : "";
  }
  const areaWords = (m2) => `${(Math.round(m2 / units[unit][1] * 100) / 100).toLocaleString()} ${units[unit][0]}`;
  // one length, typed in feet or metres and kept in metres
  const length = (label, get, set, hint) => {
    const i = h("input", { inputmode: "decimal", value: show(get(), by()), oninput: (e) => { set(num(e.target.value) * by()); changed(); } });
    return h("label", { class: "field" }, h("span", null, `${label} (${feet() ? "ft" : "m"})`), i, hint ? h("small", { class: "faint" }, hint) : null);
  };
  const pick = (label, options, get, set) => h("label", { class: "field" }, h("span", null, label), h("select", { onchange: (e) => { set(e.target.value); changed(); } }, options.map(([v, n]) => h("option", { value: v, selected: v === get() }, n))));
  const at = (o, k) => [() => o[k], (v) => { o[k] = v; }];
  function fields(p) {
    switch (p.shape) {
      case "rect": return [h("div", { class: "two", style: { alignItems: "end" } }, length("East to west", ...at(p, "east_west_m")), length("North to south", ...at(p, "north_south_m")))];
      case "l": return [h("p", { class: "muted small" }, "Give the full length and width as if no corner was missing, then the size of the corner that isn't yours."),
        h("div", { class: "two", style: { alignItems: "end" } }, length("Full east to west", ...at(p, "east_west_m")), length("Full north to south", ...at(p, "north_south_m"))),
        h("div", { class: "two", style: { alignItems: "end" } }, length("Missing corner, east to west", ...at(p, "cut_ew_m")), length("Missing corner, north to south", ...at(p, "cut_ns_m"))),
        pick("Which corner is missing?", CORNERS, ...at(p, "corner"))];
      case "triangle": return [h("div", { class: "two", style: { alignItems: "end" } }, length("South side", ...at(p.sides, 0)), length("East side", ...at(p.sides, 1))), length("West side", ...at(p.sides, 2))];
      case "quad": return [h("div", { class: "two", style: { alignItems: "end" } }, length("North side", ...at(p.sides, 0)), length("East side", ...at(p.sides, 1))), h("div", { class: "two", style: { alignItems: "end" } }, length("South side", ...at(p.sides, 2)), length("West side", ...at(p.sides, 3))),
        length("Across: north-west to south-east corner (optional)", ...at(p, "diagonal_m"), "Four sides alone can lean either way. This one measurement fixes the shape.")];
      case "walk": {
        if (!p.steps.length) p.steps = ["e", "s", "w"].map((dir) => ({ dir, m: 0 }));
        return [h("p", { class: "muted small" }, "Start at any corner and walk along the edge. Give each side's direction and length. The last side back to the start is worked out for you."),
          ...p.steps.map((s, i) => h("div", { class: "two", style: { alignItems: "end" } }, pick(`Side ${i + 1}`, DIRS, ...at(s, "dir")), h("div", { class: "row", style: { alignItems: "end", flexWrap: "nowrap" } }, length("Length", ...at(s, "m")), h("button", { type: "button", class: "btn", "aria-label": `Remove side ${i + 1}`, onclick: () => { p.steps.splice(i, 1); redraw(); } }, "✕")))),
          h("button", { type: "button", class: "btn", onclick: () => { p.steps.push({ dir: { e: "s", s: "w", w: "n", n: "e" }[p.steps.at(-1)?.dir] || "e", m: 0 }); redraw(); } }, "＋ Next side")];
      }
      default: return [h("label", { class: "field" }, h("span", null, `Area (${units[unit][0]})`), h("input", { inputmode: "decimal", placeholder: "50", value: p.area_m2 ? String(Math.round(p.area_m2 / units[unit][1] * 100) / 100) : "", oninput: (e) => { p.area_m2 = num(e.target.value) * units[unit][1]; changed(); } })),
        h("p", { class: "muted small" }, "The plan then guesses a rectangle. With the real sides it can place the sheds properly.")];
    }
  }
  function redraw() {
    sketches = [];
    clear(box).append(...pieces.map((p, i) => {
      const sketch = h("div", { class: "stack", style: { minWidth: 0 } }, h("p", { class: "faint small" }, "The drawing appears as you type."));
      sketches.push(sketch);
      return h("div", { class: "stack", style: i ? { borderTop: "1px solid var(--line, currentColor)", paddingTop: "14px" } : {} },
        pieces.length > 1 ? h("div", { class: "row", style: { justifyContent: "space-between" } }, h("b", null, `Piece ${i + 1}`), h("button", { type: "button", class: "btn", onclick: () => { pieces.splice(i, 1); redraw(); onchange(); } }, "Remove this piece")) : null,
        h("div", { class: "chips" }, SHAPES.map(([k, n]) => h("button", { type: "button", class: "chip" + (p.shape === k ? " on" : ""), "aria-pressed": String(p.shape === k), onclick: () => { p.shape = k; redraw(); onchange(); } }, n))),
        h("div", { class: "grid cols-2" }, h("div", { class: "stack", style: { minWidth: 0 } }, ...fields(p),
          ...p.things.map((t, n) => h("div", { class: "stack" }, h("div", { class: "row", style: { alignItems: "end", flexWrap: "nowrap" } }, pick("Already there", THINGS, ...at(t, "kind")), h("button", { type: "button", class: "btn", "aria-label": "Remove it", onclick: () => { p.things.splice(n, 1); redraw(); onchange(); } }, "✕")),
            h("div", { class: "two", style: { alignItems: "end" } }, length("Its size, east to west", ...at(t, "east_west_m")), length("Its size, north to south", ...at(t, "north_south_m"))),
            h("div", { class: "two", style: { alignItems: "end" } }, length("From the west edge", ...at(t, "from_west_m")), length("From the north edge", ...at(t, "from_north_m"))))),
          p.shape === "area" ? null : h("div", null, h("button", { type: "button", class: "btn", onclick: () => { p.things.push({ kind: "house", east_west_m: 0, north_south_m: 0, from_west_m: 0, from_north_m: 0 }); redraw(); } }, "＋ A house, well or trees on it"))), sketch));
    }), h("div", { class: "row", style: { flexWrap: "wrap" } }, pieces.length < 8 ? h("button", { type: "button", class: "btn", onclick: () => { pieces.push(blank()); redraw(); onchange(); } }, "＋ Another piece of land") : null, total));
    draw();
  }
  redraw();
  return { el: box, read, ready: () => read().every(started), setUnit: (u) => { unit = u; redraw(); } };
}

// ---------------------------------------------------------------- three dimensions

const PART = { cage: "#e8c26a", post: "#64748b", cover: "#3f67a3", wall: "#8fb0dc", roof: "#3f67a3", yard: "#10b981", water: "#2fa8c9", heap: "#8a5a3b", thing: "#94a3b8", person: "#f43f5e" };
const KIND_WALL = { store: ["#fbd38d", "#d97706"], sick: ["#fda4af", "#be123c"] };

// seen projects a face with the camera's matrix, cutting off what lies behind the camera. m2 is how near that may be.
function seen(m, pts, near) {
  const c = pts.map(([x, y, z]) => m.map((r) => r[0] * x + r[1] * y + r[2] * z + r[3])), out = [];
  c.forEach((a, i) => {
    const b = c[(i + 1) % c.length];
    if (a[2] > near) out.push(a);
    if ((a[2] > near) !== (b[2] > near)) { const t = (near - a[2]) / (b[2] - a[2]); out.push(a.map((v, j) => v + (b[j] - v) * t)); }
  });
  return out.map((a) => [a[0] / a[2], a[1] / a[2]]);
}
const depth = (m, pts) => pts.reduce((n, [x, y, z]) => n + m[2][0] * x + m[2][1] * y + m[2][2] * z + m[2][3], 0) / pts.length;

// paint draws the model far to near. ghost lets a photo show through.
function paint(g, m, plan, i, { ghost = false, line = 1.5, ground = true, text = 13 } = {}) {
  const land = plan.pieces[i].points.map(([x, y]) => [x, y, 0]), near = Math.max(...land.map((p) => depth(m, [p]))) * 0.02;
  const shape = (pts, fill, alpha, stroke, dash = []) => {
    if (pts.length < 2) return;
    g.beginPath(); pts.forEach((p, n) => n ? g.lineTo(...p) : g.moveTo(...p)); g.closePath();
    if (fill) { g.globalAlpha = alpha; g.fillStyle = fill; g.fill(); }
    g.globalAlpha = 1; g.strokeStyle = stroke; g.lineWidth = line; g.setLineDash(dash.map((d) => d * line)); g.lineJoin = "round"; g.stroke(); g.setLineDash([]);
  };
  shape(seen(m, land, near), ground ? "#7ba05b" : null, 0.35, ghost ? "#fff" : "#64748b", ghost ? [6, 4] : []);
  const blocks = new Map(plan.blocks.map((b) => [b.number, b])), groups = new Map();
  for (const f of plan.model) if (f.piece === i) {
    if (f.part === "yard" || f.part === "water") { shape(seen(m, f.points, near), PART[f.part], ghost ? 0.4 : 0.55, ghost ? "#fff" : "#0a1128"); continue; }
    const k = f.block || `${f.part}${f.part === "thing" ? JSON.stringify(f.points[0].slice(0, 2).map(Math.round)) : ""}`;
    groups.set(k, [...(groups.get(k) || []), f]);
  }
  const far = (l) => depth(m, l.flatMap((f) => f.points));
  for (const [k, faces] of [...groups].sort((a, b) => far(b[1]) - far(a[1]))) {
    const special = KIND_WALL[blocks.get(k)?.kind];
    for (const f of faces.sort((a, b) => depth(m, b.points) - depth(m, a.points))) shape(seen(m, f.points, near), special && f.part === "wall" ? special[0] : special && f.part === "roof" ? special[1] : PART[f.part], f.part === "cover" ? 0.16 : ghost ? 0.5 : 0.95, ghost ? "#fff" : "#0a1128");
  }
  for (const b of plan.blocks) if (b.piece === i) { // a picture of what each place is for, on top of everything
    const [q] = seen(m, [[b.x + b.length_m / 2, b.y + b.width_m / 2, b.kind === "pond" ? 0 : b.height_m * 1.2]], near);
    if (!q) continue;
    g.fillStyle = "#0a1128"; g.beginPath(); g.arc(q[0], q[1], text * 1.3, 0, 7); g.fill();
    g.fillStyle = "#fff"; g.beginPath(); g.arc(q[0], q[1], text * 1.2, 0, 7); g.fill();
    g.fillStyle = "#0a1128"; g.font = `${text * 1.7}px "Farm Stickers", system-ui, sans-serif`; g.textAlign = "center"; g.textBaseline = "alphabetic"; g.fillText(b.icon, q[0], q[1] + text * 0.61);
  }
}

// orbit is a camera going round the land, always showing all of it in a box w by d.
function orbit(p, turn, tilt, w, d, pad = 26) {
  const W = p.east_west_m, H = p.north_south_m, R = Math.hypot(W, H) * 1.5, s = Math.sin, c = Math.cos;
  const ahead = [s(turn) * c(tilt), -c(turn) * c(tilt), -s(tilt)], right = [c(turn), s(turn), 0], down = [-s(turn) * s(tilt), c(turn) * s(tilt), -c(tilt)];
  const eye = [W / 2 - ahead[0] * R, H / 2 - ahead[1] * R, -ahead[2] * R], row = (v) => [...v, -(v[0] * eye[0] + v[1] * eye[1] + v[2] * eye[2])];
  const m = [row(right), row(down), row(ahead)];
  const box = p.points.flatMap(([x, y]) => [0, 5].map((z) => seen(m, [[x, y, z]], 0)[0])).filter(Boolean), xs = box.map((q) => q[0]), ys = box.map((q) => q[1]);
  const x0 = Math.min(...xs), y0 = Math.min(...ys), k = Math.min((w - 2 * pad) / (Math.max(...xs) - x0), (d - 2 * pad) / (Math.max(...ys) - y0));
  const ox = (w - k * (Math.max(...xs) + x0)) / 2, oy = (d - k * (Math.max(...ys) + y0)) / 2;
  return [m[0].map((v, j) => v * k + m[2][j] * ox), m[1].map((v, j) => v * k + m[2][j] * oy), m[2]];
}
const ROAD_TURN = { south: 0, west: Math.PI / 2, north: Math.PI, east: -Math.PI / 2 }; // looking in from the road

export function farm3d(plan, i) {
  const canvas = h("canvas", { style: "width:100%;aspect-ratio:5/4;max-height:min(60vh,460px);display:block;touch-action:pan-y;cursor:grab", role: "img", tabindex: 0, "aria-label": "The farm in three dimensions. Turn it with the arrow keys." });
  let turn = ROAD_TURN[plan.input.road] + 0.5, tilt = 0.55;
  const draw = () => {
    const w = canvas.clientWidth, d = canvas.clientHeight, r = devicePixelRatio || 1;
    if (!w) return;
    canvas.width = w * r; canvas.height = d * r;
    const g = canvas.getContext("2d"); g.scale(r, r);
    const p = plan.pieces[i], m = orbit(p, turn, tilt, w, d);
    paint(g, m, plan, i);
    const ink = getComputedStyle(canvas).color, mark = (text, x, y) => { const [q] = seen(m, [[x, y, 0]], 0); if (q) { g.fillStyle = ink; g.font = "700 14px system-ui, sans-serif"; g.textAlign = "center"; g.fillText(text, q[0], q[1]); } };
    mark("N", p.east_west_m / 2, -p.north_south_m * 0.05);
    const o = 0.06; mark("Road", ...{ south: [p.east_west_m * 0.3, p.north_south_m * (1 + o)], north: [p.east_west_m * 0.25, -p.north_south_m * o], east: [p.east_west_m * (1 + o), p.north_south_m / 2], west: [-p.east_west_m * o, p.north_south_m / 2] }[plan.input.road]);
  };
  const move = (a, b) => { turn += a; tilt = Math.min(1.45, Math.max(0.15, tilt + b)); draw(); };
  let last = null;
  canvas.addEventListener("pointerdown", (e) => { last = [e.clientX, e.clientY]; canvas.setPointerCapture(e.pointerId); });
  canvas.addEventListener("pointermove", (e) => { if (last) { move((last[0] - e.clientX) * -0.008, (e.clientY - last[1]) * 0.006); last = [e.clientX, e.clientY]; } });
  for (const k of ["pointerup", "pointercancel"]) canvas.addEventListener(k, () => { last = null; });
  canvas.addEventListener("keydown", (e) => { const v = { ArrowLeft: [-0.15, 0], ArrowRight: [0.15, 0], ArrowUp: [0, 0.1], ArrowDown: [0, -0.1] }[e.key]; if (v) { e.preventDefault(); move(...v); } });
  new ResizeObserver(draw).observe(canvas);
  document.fonts.load("20px \"Farm Stickers\"", plan.blocks.map((b) => b.icon).join("")).then(draw, () => {}); // a canvas doesn't wait for its font
  const b = (label, text, x, y) => h("button", { type: "button", class: "btn", "aria-label": label, onclick: () => move(x, y) }, text);
  return h("div", { class: "stack" }, canvas, h("div", { class: "row", style: { flexWrap: "wrap" } }, b("Turn left", "⟲ Turn", -0.4, 0), b("Turn right", "Turn ⟳", 0.4, 0), b("Look from higher up", "Higher", 0, 0.2), b("Look from lower down", "Lower", 0, -0.2)),
    h("p", { class: "faint small" }, "Drag to look round. The small red figure is a person 1.7 m tall. Cage sheds are drawn without walls, so you can see the cages."));
}

// ---------------------------------------------------------------- on a photo

const PHOTO_MAX = 1800;

// farmPhoto lets the farmer mark the land's corners on their own photo, and draws the sheds where they would stand.
export function farmPhoto(plan, i, feet) {
  const p = plan.pieces[i], n = p.points.length;
  if (n < 4) return h("p", { class: "muted" }, "A photo needs at least four corners to work from, and this piece has three. The 3D view above shows it instead.");
  const file = h("input", { type: "file", accept: "image/*", hidden: true }), out = h("div", { class: "stack" });
  const choose = h("button", { type: "button", class: "btn primary", onclick: () => file.click() }, "🖼️ Choose a photo of the land");
  file.addEventListener("change", async () => {
    const f = file.files[0]; file.value = "";
    if (!f) return;
    try { const pic = await createImageBitmap(f, { imageOrientation: "from-image" }); choose.textContent = "🖼️ Another photo"; stage(pic); } catch { toast("That photo couldn't be read.", "bad"); }
  });
  function stage(pic) {
    const k = Math.min(1, PHOTO_MAX / Math.max(pic.width, pic.height)), W = Math.round(pic.width * k), H = Math.round(pic.height * k), M = Math.round(Math.max(W, H) * 0.12);
    const canvas = h("canvas", { width: W + 2 * M, height: H + 2 * M, style: "width:100%;max-height:80vh;object-fit:contain;display:block;touch-action:none;cursor:crosshair", role: "img", "aria-label": "Your photo with the corners of the land and the outlines of the sheds" });
    const g = canvas.getContext("2d"), start = orbit(p, ROAD_TURN[plan.input.road], 0.3, W, H * 0.6, W * 0.08);
    const marks = p.points.map(([x, y]) => { const [q] = seen(start, [[x, y, 0]], 0); return { x: q[0], y: q[1] + H * 0.38, on: true }; });
    const say = h("p", { class: "small", role: "status" }), toggles = h("div", { class: "chips" });
    let view = null, held = -1, asking = 0;
    const draw = (g, off, handles) => {
      g.drawImage(pic, off, off, W, H);
      g.save(); g.translate(off, off);
      if (view) paint(g, view.matrix, plan, i, { ghost: true, ground: false, line: Math.max(2, W / 600), text: Math.max(14, W / 55) });
      if (handles) marks.forEach((q, j) => {
        if (!q.on) return;
        const r = Math.max(14, W / 48);
        g.beginPath(); g.arc(q.x, q.y, r, 0, 7); g.fillStyle = "rgba(225,29,72,.8)"; g.fill(); g.lineWidth = 3; g.strokeStyle = "#fff"; g.stroke();
        g.fillStyle = "#fff"; g.font = `700 ${r}px system-ui, sans-serif`; g.textAlign = "center"; g.textBaseline = "middle"; g.fillText(String(j + 1), q.x, q.y);
      });
      g.restore();
    };
    const redraw = () => { g.fillStyle = "#1e293b"; g.fillRect(0, 0, canvas.width, canvas.height); draw(g, M, true); };
    const match = async () => {
      const mine = ++asking, use = marks.map((q, j) => [q, p.points[j]]).filter(([q]) => q.on);
      try {
        const v = await api.post(farmPath("/farm-plans/photo"), { width: W, height: H, land: use.map((x) => x[1]), marks: use.map(([q]) => [q.x, q.y]) });
        if (mine !== asking) return;
        view = v; say.className = "small" + (v.rough ? " error-text" : ""); say.textContent = v.rough ? "⚠️ The marks don't agree well yet. Move them exactly onto the corners." : `By these marks the photo was taken from about ${len(v.eye_m, feet)} above the ground. If that is far from true, a mark is off.`;
      } catch (e) { if (mine !== asking) return; view = null; say.className = "small error-text"; say.textContent = "⚠️ " + e.message; }
      redraw();
    };
    const where = (e) => { const r = canvas.getBoundingClientRect(), s = Math.min(r.width / canvas.width, r.height / canvas.height); return [(e.clientX - r.left - (r.width - canvas.width * s) / 2) / s - M, (e.clientY - r.top - (r.height - canvas.height * s) / 2) / s - M]; };
    canvas.addEventListener("pointerdown", (e) => {
      const [x, y] = where(e); let best = W / 8;
      marks.forEach((q, j) => { const d = Math.hypot(q.x - x, q.y - y); if (q.on && d < best) { best = d; held = j; } });
      if (held >= 0) canvas.setPointerCapture(e.pointerId);
    });
    canvas.addEventListener("pointermove", (e) => { if (held < 0) return; const [x, y] = where(e); marks[held].x = Math.min(W + M, Math.max(-M, x)); marks[held].y = Math.min(H + M, Math.max(-M, y)); redraw(); });
    for (const k of ["pointerup", "pointercancel"]) canvas.addEventListener(k, () => { if (held >= 0) { held = -1; match(); } });
    const drawToggles = () => clear(toggles).append(...marks.map((q, j) => h("button", { type: "button", class: "chip" + (q.on ? " on" : ""), "aria-pressed": String(q.on), onclick: () => { if (q.on && marks.filter((x) => x.on).length <= 4) { toast("At least four corners are needed."); return; } q.on = !q.on; drawToggles(); match(); } }, `Corner ${j + 1}`)));
    const save = h("button", { type: "button", class: "btn", onclick: () => {
      const c = document.createElement("canvas"); c.width = W; c.height = H; draw(c.getContext("2d"), 0, false);
      c.toBlob((b) => { const a = h("a", { href: URL.createObjectURL(b), download: "farm-plan-photo.jpg" }); a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 5000); }, "image/jpeg", 0.9);
    } }, "💾 Save this picture");
    drawToggles();
    clear(out).append(h("div", { class: "grid cols-2" }, h("div", { class: "stack" }, h("p", null, h("b", null, "Drag each red number onto its corner of the land in your photo.")), h("p", { class: "muted small" }, "The drawing shows which corner is which. If a corner is just outside the picture, drag its number into the dark border. Turn off a corner you can't see; four are enough."), n > 4 ? toggles : null), landSvg(p, feet, { road: plan.input.road, numbers: true, text: 34, tall: "30vh" })), canvas, say, h("div", { class: "row" }, save));
    redraw(); match();
  }
  return h("div", { class: "stack" }, h("p", { class: "muted small" }, "Stand back, or climb somewhere high, so that at least four corners of the land are in one picture. Don't crop it or use the wide-angle lens. The photo stays on this computer."), h("div", { class: "row" }, choose, file), out);
}
