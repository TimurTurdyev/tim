// Мелочи: разметка строкой, числа словами и обновление страницы без замены того, что не изменилось.

const icons = {
  tune: '<path d="M21 5h-7M10 5H3M21 12h-9M8 12H3M21 19h-5M12 19H3M14 3v4M8 10v4M16 17v4"/>',
  search: '<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>',
  plug: '<path d="M12 22v-5M9 8V2M15 8V2M18 8v5a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V8Z"/>',
  server: '<rect width="20" height="8" x="2" y="2" rx="2"/><rect width="20" height="8" x="2" y="14" rx="2"/><path d="M6 6h.01M6 18h.01"/>',
  disk: '<path d="M22 12H2M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11zM6 16h.01M10 16h.01"/>',
  box: '<path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16ZM3.3 7l8.7 5 8.7-5M12 22V12"/>',
  database: '<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M3 5v14a9 3 0 0 0 18 0V5M3 12a9 3 0 0 0 18 0"/>',
  star: '<path d="m12 2 3.1 6.3 6.9 1-5 4.9 1.2 6.8-6.2-3.2L5.8 21 7 14.2l-5-4.9 6.9-1z"/>',
  mod: '<rect width="16" height="16" x="4" y="4" rx="3"/><path d="M9 12h6M12 9v6"/>',
  folder: '<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>',
  refresh: '<path d="M3 12a9 9 0 0 1 15-6.7L21 8M21 3v5h-5M21 12a9 9 0 0 1-15 6.7L3 16M3 21v-5h5"/>',
  globe: '<circle cx="12" cy="12" r="10"/><path d="M2 12h20M12 2a15 15 0 0 1 0 20 15 15 0 0 1 0-20"/>',
  pulse: '<path d="M22 12h-4l-3 9L9 3l-3 9H2"/>',
  report: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8zM14 2v6h6M8 13h8M8 17h5"/>',
  hide: '<path d="M10.7 5.1A10.7 10.7 0 0 1 22 12a10.7 10.7 0 0 1-1.7 2.7M6.6 6.6A10.7 10.7 0 0 0 2 12a10.7 10.7 0 0 0 15.4 5.4M14.1 14.1a3 3 0 0 1-4.2-4.2M2 2l20 20"/>',
  eye: '<path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12Z"/><circle cx="12" cy="12" r="3"/>',
  copy: '<rect width="14" height="14" x="8" y="8" rx="2"/><path d="M4 16a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2"/>',
  stop: '<circle cx="12" cy="12" r="10"/><rect x="9" y="9" width="6" height="6" rx="1"/>',
  terminal: '<path d="m4 17 6-6-6-6M12 19h8"/>',
  back: '<path d="m15 18-6-6 6-6"/>',
  open: '<path d="M15 3h6v6M10 14 21 3M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>',
  lock: '<rect width="18" height="11" x="3" y="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>',
  mail: '<rect width="20" height="16" x="2" y="4" rx="2"/><path d="m22 7-10 6L2 7"/>',
  shield: '<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10Z"/>',
  chip: '<rect width="12" height="12" x="6" y="6" rx="2"/><path d="M9 2v4M15 2v4M9 18v4M15 18v4M2 9h4M2 15h4M18 9h4M18 15h4"/>',
  tools: '<path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94z"/>',
  swap: '<path d="M7 4 3 8l4 4M3 8h14M17 12l4 4-4 4M21 16H7"/>',
  indent: '<path d="M3 5h18M9 10h12M9 15h12M3 20h18"/>',
  spark: '<path d="M12 3v4M12 17v4M3 12h4M17 12h4M6 6l2.5 2.5M15.5 15.5 18 18M18 6l-2.5 2.5M8.5 15.5 6 18"/>',
  check: '<circle cx="12" cy="12" r="10"/><path d="m8 12 3 3 5-6"/>',
  image: '<rect width="18" height="18" x="3" y="3" rx="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-3.1-3.1a2 2 0 0 0-2.8 0L6 21"/>',
  save: '<path d="M12 3v12M7 10l5 5 5-5M4 21h16"/>',
  up: '<path d="m18 15-6-6-6 6"/>',
  down: '<path d="m6 9 6 6 6-6"/>',
  close: '<path d="M18 6 6 18M6 6l12 12"/>',
  steps: '<circle cx="5" cy="5" r="2"/><circle cx="5" cy="12" r="2"/><circle cx="5" cy="19" r="2"/><path d="M11 5h10M11 12h10M11 19h10"/>',
  send: '<path d="m22 2-7 20-4-9-9-4ZM22 2 11 13"/>',
  pin: '<path d="M12 17v5M9 3h6l-1 7 4 4v3H6v-3l4-4Z"/>',
  book: '<path d="M4 19V5a2 2 0 0 1 2-2h14v18H6a2 2 0 0 1-2-2 2 2 0 0 1 2-2h14"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  clock: '<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>',
  edit: '<path d="M12 20h9M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z"/>',
  sheet: '<path d="M6 3h8l4 4v14H6zM14 3v4h4M10.5 12 8.5 14l2 2M13.5 12l2 2-2 2"/>',
  auto: '<circle cx="12" cy="12" r="9"/><path d="M12 3a9 9 0 0 1 0 18Z" fill="currentColor"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
  moon: '<path d="M12 3a6.4 6.4 0 0 0 9 9 9 9 0 1 1-9-9Z"/>',
  code: '<path d="m16 18 6-6-6-6M8 6l-6 6 6 6"/>',
};

/** @param {string} name */
export const icon = (name) => `<svg viewBox="0 0 24 24" aria-hidden="true">${icons[/** @type {keyof typeof icons} */ (name)] ?? icons.mod}</svg>`;

/** @param {unknown} v */
export const esc = (v) => String(v ?? "").replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);

/** @param {number} v */
export function bytes(v) {
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
  return `${v < 10 && i > 2 ? v.toFixed(1) : Math.round(v)} ${units[i]}`;
}

/** @param {number} s секунды */
export function span(s) {
  if (s < 60) return `${Math.floor(s)} с`;
  if (s < 3600) return `${Math.floor(s / 60)} мин`;
  if (s < 86400) return `${Math.floor(s / 3600)} ч`;
  return `${Math.floor(s / 86400)} дн`;
}

/** @param {number} at миллисекунды эпохи */
export function ago(at) {
  const s = (Date.now() - at) / 1000;
  return s < 5 ? "только что" : `${span(s)} назад`;
}

/** @param {number} at миллисекунды эпохи, 0 - данных не было */
export const age = (at) => at ? `данные ${ago(at)}` : "данных еще нет";

/** @param {number} n @param {string} one @param {string} few @param {string} many */
export function count(n, one, few, many) {
  const d = n % 10, h = n % 100;
  return `${n} ${d === 1 && h !== 11 ? one : d >= 2 && d <= 4 && (h < 12 || h > 14) ? few : many}`;
}

/**
 * Приводит содержимое el к разметке html, не трогая совпавшее: выделенный текст, прокрутка и фокус остаются.
 * @param {Element | null} el
 * @param {string} html
 */
export function put(el, html) {
  if (!el) return;
  const next = document.createElement("template");
  next.innerHTML = html;
  const focused = document.activeElement, was = el.contains(focused) ? mark(focused) : "";
  morph(el, next.content);
  // Узлы обновляются по порядку: если под фокусом оказалась другая строка или кнопка, Enter ушел бы не туда.
  if (!was || (focused?.isConnected && mark(focused) === was)) return;
  const same = [...el.querySelectorAll("button, a, .row, .tile")].find((x) => mark(x) === was);
  if (same instanceof HTMLElement) same.focus({ preventScroll: true });
  else if (focused instanceof HTMLElement) focused.blur();
}

/** Чем элемент управления отличается от соседей. @param {Element | null} x */
const mark = (x) => x instanceof HTMLElement ? Object.entries(x.dataset).join(";") : "";

/** @param {Node} from @param {Node} to */
function morph(from, to) {
  const have = [...from.childNodes], want = [...to.childNodes];
  want.forEach((w, i) => {
    const h = have[i];
    if (!h) from.appendChild(w);
    else if (h.nodeName !== w.nodeName) from.replaceChild(w, h);
    else if (h instanceof Element && w instanceof Element) {
      for (const a of [...h.attributes]) if (!w.hasAttribute(a.name)) h.removeAttribute(a.name);
      for (const a of w.attributes) if (h.getAttribute(a.name) !== a.value) h.setAttribute(a.name, a.value);
      morph(h, w);
    } else if (h.nodeValue !== w.nodeValue) h.nodeValue = w.nodeValue;
  });
  for (const h of have.slice(want.length)) h.remove();
}
