// Рецепты цепочки: выбрать, сохранить под именем, убрать. Данных здесь нет, только шаги и настройки.
import { esc } from "./html.js";

/** @typedef {{ tool: string, opt?: Record<string, string> }} Step */
/** @typedef {{ name: string, rev: string, steps: Step[] | null, broken?: string }} Recipe */
/** Что нужно от инструмента. @typedef {{ box: () => HTMLElement | null, steps: () => Step[], put: (steps: Step[]) => void, ask: (title: string, text: string, yes: string, run: () => void) => void, toast: (text: string) => void }} Host */

/** @type {Host | null} */
let host = null;
/** @type {Recipe[]} */
let list = [];
/** Открытый рецепт той версии, которую видел человек. @type {Recipe | null} */
let loaded = null;
/** Шаги, как они были открыты или сохранены. */
let clean = "";
let error = "";

const now = () => JSON.stringify(host?.steps() ?? []);
export const dirty = () => !!host && now() !== clean;
const name = () => /** @type {HTMLInputElement | null} */ (host?.box()?.querySelector("#r-name"));
const same = (/** @type {string} */ a, /** @type {string} */ b) => a.trim().toLowerCase() === b.trim().toLowerCase();

/** @param {Host} by */
export function enter(by) {
  host = by;
  loaded = null;
  clean = now();
  draw("");
  look();
}

export function leave() {
  host = null;
  loaded = null;
}

/** Другое окно или терминал могли поменять список. */
export async function look() {
  if (!host) return;
  take(await (await fetch("/api/recipes", { cache: "no-store" })).json());
}

/** @param {{ list: Recipe[], error?: string }} got */
function take(got) {
  const same = JSON.stringify(got.list) === JSON.stringify(list) && (got.error ?? "") === error;
  list = got.list;
  error = got.error ?? "";
  if (!same || !host?.box()?.childElementCount) draw(name()?.value ?? "");
  buttons();
}

/** @param {string} typed */
function draw(typed) {
  const box = host?.box();
  if (!box) return;
  const at = document.activeElement?.id;
  box.innerHTML = `<label><span>Рецепт</span><select id="r-pick" aria-label="Открыть рецепт"><option value="">${list.length ? "Не выбран" : "Пока нет"}</option>${list.map((r) => `<option value="${esc(r.name)}" ${loaded && same(r.name, loaded.name) ? "selected" : ""} ${r.broken ? "disabled" : ""}>${esc(r.name)}${r.broken ? " - не читается" : ""}</option>`).join("")}</select></label>
    <label><span>Имя</span><input type="text" id="r-name" maxlength="60" placeholder="разбор ответа" value="${esc(typed)}" spellcheck="false" autocomplete="off"></label><button data-t="r-save">Сохранить</button><button class="quiet" data-t="r-drop">Удалить</button>
    <p class="small ${error ? "bad" : "dim"}" id="r-note"></p>`;
  if (at === "r-pick" || at === "r-name") document.getElementById(at)?.focus();
  buttons();
}

/** Кнопки и подпись говорят, что случится. */
export function buttons() {
  const box = host?.box(), typed = name()?.value ?? "", mine = !!loaded && same(typed, loaded.name);
  if (!box) return;
  const save = box.querySelector("[data-t=r-save]"), drop = box.querySelector("[data-t=r-drop]"), say = box.querySelector("#r-note");
  if (save) save.textContent = mine ? "Обновить" : "Сохранить";
  save?.toggleAttribute("disabled", !typed.trim() || mine && !dirty());
  drop?.toggleAttribute("disabled", !loaded);
  if (say) say.textContent = error ? error.charAt(0).toUpperCase() + error.slice(1) : mine && dirty() ? "Шаги изменены, рецепт еще прежний" : "В рецепте только действия и настройки, данные в него не попадают";
}

/** @param {string} title */
function open(title) {
  const r = list.find((x) => x.name === title);
  const go = () => {
    if (!host) return;
    loaded = r ?? null;
    if (r?.steps) host.put(r.steps);
    clean = now();
    draw(r?.name ?? "");
  };
  if (!r || !dirty()) return r ? go() : (loaded = null, buttons());
  draw(name()?.value ?? "");
  host?.ask("Открыть другой рецепт?", "Несохраненные шаги заменятся.", "Открыть", go);
}

/** @param {object} what */
async function send(what) {
  const mine = host, got = await (await fetch("/api/recipes", { method: "POST", body: JSON.stringify(what), cache: "no-store" })).json();
  if (host !== mine || !host) return null;
  if (got.stale) loaded = null;
  const failed = got.error;
  take({ list: got.list, error: failed && !got.list.length ? failed : "" });
  if (got.stale) draw(name()?.value ?? "");
  if (failed) host.toast(failed.charAt(0).toUpperCase() + failed.slice(1));
  return failed ? null : got;
}

/** @type {Record<string, () => unknown>} */
export const does = {
  "r-save": async () => {
    const title = name()?.value ?? "", steps = host?.steps() ?? [], rev = loaded && same(title, loaded.name) ? loaded.rev : "";
    const got = await send({ do: "save", name: title, rev, steps });
    if (!got?.saved) return;
    loaded = got.saved;
    clean = JSON.stringify(steps);
    draw(got.saved.name);
    host?.toast(rev ? "Рецепт обновлен" : "Рецепт сохранен");
  },
  "r-drop": () => {
    const r = loaded;
    if (!r) return;
    host?.ask("Удалить рецепт?", `"${r.name}" пропадет и в терминале. Шаги на экране останутся.`, "Удалить", async () => {
      if (!await send({ do: "drop", name: r.name, rev: r.rev })) return;
      loaded = null;
      draw("");
      host?.toast("Рецепт удален");
    });
  },
};

/** @param {HTMLElement} el */
export function input(el) {
  if (el instanceof HTMLSelectElement && el.id === "r-pick") { open(el.value); return true; }
  if (el.id === "r-name") { buttons(); return true; }
  return false;
}

window.addEventListener("focus", () => look());
