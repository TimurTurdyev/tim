// Список строк в инструменте: поля генератора и шаги цепочки. Добавить, переставить, убрать.
import { esc, icon } from "./html.js";

/** @typedef {Record<string, string>} Row */
/** cells - что внутри строки; fresh - новая строка с учетом имеющихся. @typedef {{ title: string, add: string, most: number, start: () => Row[], fresh: (all: Row[]) => Row, cells: (row: Row, i: number) => string, opts: (all: Row[]) => Record<string, string> }} Rows */

/** @type {[string, string][]} */
const kinds = [["id", "Номер"], ["name", "Имя"], ["email", "Почта"], ["date", "Дата"], ["number", "Число"], ["bool", "Да или нет"], ["uuid", "UUID"]];

/** @type {Rows} */
export const fields = {
  title: "Поля", add: "Добавить поле", most: 32,
  start: () => [["id", "id"], ["name", "name"], ["email", "email"], ["created", "date"], ["total", "number"], ["active", "bool"]].map(([name = "", kind = ""]) => ({ name, kind })),
  fresh: (all) => {
    let n = all.length + 1;
    while (all.some((r) => r.name?.toLowerCase() === `field${n}`)) n++;
    return { name: `field${n}`, kind: "name" };
  },
  cells: (r, i) => `<input type="text" class="mono" data-cell="name" value="${esc(r.name ?? "")}" maxlength="63" aria-label="Имя поля ${i + 1}" spellcheck="false" autocomplete="off" autocapitalize="off"><select data-cell="kind" aria-label="Вид поля ${i + 1}">${kinds.map(([v, t]) => `<option value="${v}" ${v === r.kind ? "selected" : ""}>${t}</option>`).join("")}</select>`,
  // Запятая и двоеточие делят список, поэтому в имени они становятся знаком, который ядро назовет ошибкой.
  opts: (all) => ({ fields: all.map((r) => `${(r.name ?? "").replace(/[,:]/g, "?")}:${r.kind}`).join(",") }),
};

/** @param {Rows} of @param {Row[]} all */
export function draw(of, all) {
  /** @param {string} t @param {number} i @param {string} name @param {string} title @param {boolean} off */
  const b = (t, i, name, title, off) => `<button class="quiet" data-t="${t}" data-i="${i}" title="${title}" aria-label="${title}: ${i + 1}" ${off ? "disabled" : ""}>${icon(name)}</button>`;
  return all.map((r, i) => `<li data-i="${i}"><span class="n dim">${i + 1}</span>${of.cells(r, i)}<span class="acts">${b("row-up", i, "up", "Выше", !i)}${b("row-down", i, "down", "Ниже", i === all.length - 1)}${b("row-drop", i, "close", "Убрать", all.length === 1)}</span></li>`).join("");
}

/** Меняет список и говорит, на какую строку поставить фокус; -1 - ничего не изменилось. @param {Rows} of @param {Row[]} all @param {string} what @param {number} i */
export function change(of, all, what, i) {
  const [row] = all.slice(i, i + 1), to = what === "row-up" ? i - 1 : i + 1;
  if (what === "row-add") return all.length < of.most ? all.push(of.fresh(all)) - 1 : -1;
  if (!row) return -1;
  if (what === "row-drop") { all.splice(i, 1); return Math.min(i, all.length - 1); }
  if (to < 0 || to >= all.length) return -1;
  all.splice(i, 1);
  all.splice(to, 0, row);
  return to;
}
