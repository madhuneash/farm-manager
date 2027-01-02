// Scan a QR tag with the camera (where the browser supports it) or type the ID.

import { api } from "../api.js";
import { h, clear, toast } from "../ui.js";
import { farmPath } from "../state.js";
import { go } from "../app.js";

export async function findTag(el, tag) {
  el.append(h("div", { class: "card center" }, h("p", null, `🔎 Looking for ${tag}…`)));
  const found = await api.get(farmPath("/lookup?q=" + encodeURIComponent(tag)));
  const exact = found.find((r) => r.tag.toUpperCase() === tag.toUpperCase()) || (found.length === 1 ? found[0] : null);
  if (!exact) {
    clear(el).append(h("div", { class: "card center" }, h("p", null, `Nothing on this farm has the ID ${tag}.`), h("a", { class: "btn", href: "#/animals" }, "Back to animals")));
    return;
  }
  go(exact.type === "location" ? "place/" + exact.id : `${exact.type}/${exact.id}`);
}

export async function scanPage(el) {
  let stream = null;
  const video = h("video", { playsinline: true, muted: true, style: { width: "100%", maxWidth: "420px", borderRadius: "16px", background: "#000" } });
  const status = h("p", { class: "muted" });
  const input = h("input", { placeholder: "Or type an ID, e.g. COW-26-0001", style: { maxWidth: "320px" } });
  const stop = () => { stream?.getTracks().forEach((t) => t.stop()); stream = null; };
  window.addEventListener("hashchange", stop, { once: true });

  el.append(h("div", { class: "page-head" }, h("div", null, h("h1", null, "📷 Scan a tag"), h("p", { class: "sub" }, "Point the camera at a QR label to open that animal, batch or place."))),
    h("div", { class: "card center" }, video, status,
      h("form", { class: "row", style: { justifyContent: "center", marginTop: "10px" }, onsubmit: (e) => { e.preventDefault(); if (input.value.trim()) { stop(); go("find/" + encodeURIComponent(input.value.trim())); } } },
        input, h("button", { class: "btn primary" }, "Open"))));

  if (!("BarcodeDetector" in window) || !navigator.mediaDevices?.getUserMedia) {
    video.remove();
    status.textContent = "This browser can't scan QR codes in the app. Use your phone's camera app on the label instead: it opens the right page directly.";
    return;
  }
  try {
    const detector = new window.BarcodeDetector({ formats: ["qr_code"] });
    stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: "environment" } });
    video.srcObject = stream;
    await video.play();
    status.textContent = "Looking for a QR code…";
    const tick = async () => {
      if (!stream) return;
      try {
        const codes = await detector.detect(video);
        if (codes.length) {
          const text = codes[0].rawValue;
          const m = text.match(/#\/find\/([^/?#]+)/);
          stop();
          toast("✅ Tag found");
          go("find/" + (m ? m[1] : encodeURIComponent(text.replace(/^farm-manager:/, ""))));
          return;
        }
      } catch { /* keep trying */ }
      setTimeout(tick, 300);
    };
    tick();
  } catch (ex) {
    status.textContent = "Couldn't open the camera: " + ex.message;
  }
}
