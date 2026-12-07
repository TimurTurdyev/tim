// Общая клавиша быстрого окна: включается только здесь и только человеком.
import { esc } from "./html.js";

/** @typedef {{ on: boolean, key: string, mac: boolean, keys: string[], trouble?: string, error?: string }} Quick */

const show = (/** @type {string} */ key) => `\u2303\u2325${key}`;
/** @type {Quick | null} */
let now = null;
/** Буква, выбранная в списке, пока клавиша выключена. */
let letter = "";

/** @param {HTMLElement | null} box @param {boolean} alone в самом быстром окне кнопка его открытия не нужна */
export async function mount(box, alone) {
  if (!box) return;
  const fresh = /** @type {Quick} */ (await (await fetch("/api/quick", { cache: "no-store" })).json());
  now = fresh;
  letter = fresh.key;
  draw(box, alone);
  box.onclick = (e) => {
    const b = e.target instanceof Element ? e.target.closest("[data-k]") : null;
    if (!(b instanceof HTMLElement) || !now) return;
    if (b.dataset.k === "open") fetch("/api/do?what=quick", { method: "POST" });
    else set(box, alone, { on: !now.on, key: letter });
  };
  box.onchange = (e) => {
    if (!(e.target instanceof HTMLSelectElement) || !now) return;
    letter = e.target.value;
    if (now.on) set(box, alone, { on: true, key: letter });
  };
}

/** @param {HTMLElement} box @param {boolean} alone @param {{ on: boolean, key: string }} to */
async function set(box, alone, to) {
  now = await (await fetch("/api/quick", { method: "POST", body: JSON.stringify(to) })).json();
  // Отказ возвращает список к тому, что действует; выключенную клавишу можно сразу попробовать другую.
  if (now?.on) letter = now.key;
  draw(box, alone);
  box.querySelector("button")?.focus();
}

/** @param {HTMLElement} box @param {boolean} alone */
function draw(box, alone) {
  if (!now?.mac) return;
  const bad = now.error ?? (now.on && now.trouble ? `Клавиша включена, но не работает: ${now.trouble}` : "");
  const note = now.on ? "Работает, пока tim запущен. Если открывается и другая программа, выбери другую букву" : "Выключена. tim не занимает клавишу, пока не включишь";
  box.innerHTML = `<div><b>Быстрое окно</b> <span class="dim">- инструменты поверх любой программы</span><div class="${bad ? "bad" : "dim"} small">${esc(bad || note)}</div></div><span class="grow"></span>
    <select aria-label="Сочетание для быстрого окна">${now.keys.map((k) => `<option value="${k}" ${k === letter ? "selected" : ""}>${show(k)}</option>`).join("")}</select>
    <button data-k="toggle" aria-pressed="${now.on}">${now.on ? "Выключить" : "Включить"}</button>${alone ? "" : '<button data-k="open">Открыть</button>'}`;
}
