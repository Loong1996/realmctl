// Lensing the static wallpaper independently keeps text and icons perfectly
// sharp. The filter only needs an updated normal map when the form resizes.
const reduced = matchMedia("(prefers-reduced-transparency: reduce), (prefers-contrast: more), (forced-colors: active)");

function normalMap(width, height, radius) {
  const map = document.createElement("canvas");
  map.width = width;
  map.height = height;
  const ctx = map.getContext("2d");
  if (!ctx) return "";
  const bitmap = ctx.createImageData(width, height);
  const rim = 17;
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      // Outward normal of the nearest point on a rounded rectangle.
      const dx = x - Math.max(radius, Math.min(x, width - radius));
      const dy = y - Math.max(radius, Math.min(y, height - radius));
      const length = Math.hypot(dx, dy);
      const depth = radius - length;
      if (depth > rim || !length) continue;
      const t = Math.max(0, depth / rim);
      const offset = -124 * (1 - Math.sqrt(t)) / length;
      const i = (y * width + x) * 4;
      bitmap.data[i] = 128 + offset * dx;
      bitmap.data[i + 1] = 128 + offset * dy;
      bitmap.data[i + 3] = Math.round(255 * (1 - t) ** 2);
    }
  }
  ctx.putImageData(bitmap, 0, 0);
  return map.toDataURL();
}

let observer;
export function lens(form) {
  observer?.disconnect();
  if (!form || reduced.matches || !window.ResizeObserver) return;
  const layer = document.createElement("div");
  layer.className = "lens";
  layer.setAttribute("aria-hidden", "true");
  form.prepend(layer);
  observer = new ResizeObserver(() => {
    const radius = parseFloat(getComputedStyle(form).borderTopLeftRadius);
    const map = normalMap(form.offsetWidth, form.offsetHeight, radius);
    if (map) document.querySelector("#rim feImage").setAttribute("href", map);
  });
  observer.observe(form);
}

// A small moving specular highlight follows input only on the glass surface
// under the pointer. No animation loop or motion sensors are needed.
const still = matchMedia("(prefers-reduced-motion: reduce)");
let frame;
function light(event) {
  if (reduced.matches || still.matches) return;
  const target = event.target.closest(".login, .sheet, .tools .btn, .tools .icon-btn, .side nav a");
  if (!target) return;
  cancelAnimationFrame(frame);
  frame = requestAnimationFrame(() => {
    const bounds = target.getBoundingClientRect();
    target.style.setProperty("--light-x", (event.clientX - bounds.left) + "px");
    target.style.setProperty("--light-y", (event.clientY - bounds.top) + "px");
  });
}
document.addEventListener("pointermove", light, { passive: true });
document.addEventListener("pointerdown", light, { passive: true });
