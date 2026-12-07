// Быстрое окно: те же инструменты без остальных разделов. Закрытие стирает только его.
import { esc } from "./html.js";
import * as tools from "./tools.js";

const $ = (/** @type {string} */ q) => /** @type {HTMLElement | null} */ (document.querySelector(q));
const main = /** @type {HTMLElement} */ ($(".tools"));
/** @type {(() => void) | null} */
let agreed = null;
/** Куда вернуть курсор после вопроса. @type {Element | null} */
let was = null;
let fade = 0;

/** @param {string} text */
function toast(text) {
  const el = $("#toast");
  if (!el) return;
  el.textContent = text;
  el.classList.add("on");
  clearTimeout(fade);
  fade = setTimeout(() => el.classList.remove("on"), 5000);
}

/** @param {string} title @param {string} text @param {string} yes @param {() => void} run */
function ask(title, text, yes, run) {
  const over = $("#over");
  if (!over) return;
  was = document.activeElement;
  agreed = run;
  over.innerHTML = `<div class="box ask" role="dialog" aria-modal="true"><h1>${esc(title)}</h1><div class="text">${esc(text)}</div><div class="end"><button data-close>Отмена</button><button class="danger" data-yes>${esc(yes)}</button></div></div>`;
  // Случайный Enter отменяет.
  $("#over [data-close]")?.focus();
}

function cancel() {
  $("#over")?.replaceChildren();
  agreed = null;
  if (was instanceof HTMLElement && was.isConnected) was.focus();
}

/** @type {import("./tools.js").Host} */
const host = { alone: true, open: (id) => tools.show(main, id, "", host), home: () => { tools.show(main, undefined, "", host); ready(); }, toast, ask };

/** Окно открыли: курсор сразу там, куда вставлять. */
function ready() {
  if (agreed) return;
  const at = document.activeElement;
  if (at && at !== document.body) return;
  $("#t-paste, #t-text")?.focus();
}

function finish() {
  $("#over")?.replaceChildren();
  $("#toast")?.classList.remove("on");
  agreed = null;
  tools.leave();
  tools.show(main, undefined, "", host);
  fetch("/api/do?what=quick-close", { method: "POST" });
}

/** Просьба закрыть: Esc, кнопка окна, та же общая клавиша. */
function close() {
  if (agreed) return;
  if (tools.filled() && !tools.taken()) ask("Закрыть и стереть?", "Введенное здесь еще не скопировано и не сохранено. В основном окне ничего не изменится.", "Закрыть", finish);
  else finish();
}

tools.listen(main);
document.addEventListener("click", (e) => {
  const b = e.target instanceof Element ? e.target.closest("[data-yes],[data-close]") : null;
  if (!b) return;
  const run = agreed;
  if (b.hasAttribute("data-yes")) run?.(); else cancel();
});
document.addEventListener("keydown", (e) => {
  if (e.defaultPrevented) return;
  if (e.code === "Tab") document.documentElement.classList.add("keys");
  if (e.code === "Escape") { e.preventDefault(); return agreed ? cancel() : close(); }
  if (agreed) return;
  if (e.metaKey && e.code === "KeyW") { e.preventDefault(); return close(); }
  if (e.metaKey && e.code === "Enter") { e.preventDefault(); return void tools.forward(); }
  if (e.metaKey && e.code === "BracketLeft") { e.preventDefault(); return tools.filled() && !tools.taken() ? ask("Вернуться к списку?", "Введенное в этот инструмент сотрется.", "Вернуться", () => { cancel(); host.home(); }) : host.home(); }
  tools.key(e, e.metaKey);
});
addEventListener("pointerdown", () => document.documentElement.classList.remove("keys"));
for (const type of ["dragover", "drop"]) document.addEventListener(type, (e) => { if (e instanceof DragEvent && e.dataTransfer?.types.includes("Files")) e.preventDefault(); });

document.documentElement.classList.add("mac");
// @ts-ignore: у быстрого окна свой, короткий набор вызовов
window.tim = { close, ready, toast, dropped: tools.dropped };
tools.show(main, undefined, "", host);
ready();
