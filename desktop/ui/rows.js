// Список строк в инструменте: поля генератора и шаги цепочки. Добавить, переставить, убрать.
import { esc, icon } from "./html.js";

/** @import { Knob, Tool } from "./toolspec.js" */
/** @typedef {Record<string, string>} Row */
/** cells - что внутри строки; turned - значение поменялось, вернуть true, если строку надо перерисовать; view - по номеру виден результат; fresh - новая строка с учетом имеющихся. @typedef {{ title: string, add: string, most: number, start: () => Row[], fresh: (all: Row[]) => Row, cells: (row: Row, i: number) => string, turned?: (row: Row, cell: string) => boolean, view?: boolean, opts: (all: Row[]) => Record<string, string> }} Rows */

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

/** Что годится в цепочку: текст в текст, без файлов и ключей. */
const chained = ["json", "yaml", "xml", "sql", "table", "text", "redact", "base64", "url", "html", "escape", "gzip"];
/** Действия, у которых без этой настройки шаг не понять. */
const needed = ["mode", "do"];

/** @param {Tool} t @param {Row} row */
function options(t, row) {
  const list = t.knobs.filter((k) => k.id !== "show").map((k) => k.of && needed.includes(k.id) ? { ...k, of: k.of.filter(([v]) => v !== "parse" && v !== "none") } : k);
  const value = (/** @type {Knob} */ k) => row[k.id] ?? k.of?.[0]?.[0] ?? "";
  return list.filter((k) => !k.when || k.when.slice(1).includes(value(list.find((x) => x.id === k.when?.[0]) ?? k))).map((k) => ({ k, v: value(k) }));
}

/** Шаги цепочки, как их хранит рецепт: только отличия от обычных настроек. @param {Tool[]} tools @param {Row[]} all */
export const asSteps = (tools, all) => all.map((row) => {
  const t = tools.find((x) => x.id === row.tool);
  return { tool: row.tool ?? "", opt: Object.fromEntries((t ? options(t, row) : []).filter(({ k, v }) => v && (needed.includes(k.id) || v !== k.of?.[0]?.[0])).map(({ k, v }) => [k.id, v])) };
});

/** Список инструментов приходит функцией: каталог сам ссылается на этот файл. @param {() => Tool[]} tools @returns {Rows} */
export const steps = (tools) => ({
  title: "Шаги", add: "Добавить шаг", most: 12, view: true,
  start: () => /** @type {Row[]} */ ([{ tool: "base64", mode: "off" }, { tool: "json" }]),
  fresh: () => ({ tool: "json" }),
  cells: (row, i) => {
    const t = tools().find((x) => x.id === row.tool);
    return `<select data-cell="tool" aria-label="Действие ${i + 1}">${chained.map((id) => `<option value="${id}" ${id === row.tool ? "selected" : ""}>${esc(tools().find((x) => x.id === id)?.title)}</option>`).join("")}</select>`
      + `<span class="set">${(t ? options(t, row) : []).map(({ k, v }) => k.of ? `<select data-cell="${k.id}" title="${esc(k.label)}" aria-label="${esc(k.label)}, шаг ${i + 1}">${k.of.map(([o, s]) => `<option value="${esc(o)}" ${o === v ? "selected" : ""}>${esc(s)}</option>`).join("")}</select>`
        : `<label class="check"><input type="checkbox" data-cell="${k.id}" ${k.flip ? "data-flip" : ""} ${(v === "on") !== !!k.flip ? "checked" : ""}><span>${esc(k.label)}</span></label>`).join("")}</span>`;
  },
  turned: (row, cell) => {
    if (cell === "tool") for (const k of Object.keys(row)) if (k !== "tool") delete row[k];
    return cell === "tool" || cell === "mode";
  },
  opts: (all) => ({ steps: JSON.stringify(asSteps(tools(), all)) }),
});

/** @param {Rows} of @param {Row[]} all @param {number} [until] до какого шага показан результат, 0 - весь */
export function draw(of, all, until = 0) {
  /** @param {string} t @param {number} i @param {string} name @param {string} title @param {boolean} off */
  const b = (t, i, name, title, off) => `<button class="quiet" data-t="${t}" data-i="${i}" title="${title}" aria-label="${title}: ${i + 1}" ${off ? "disabled" : ""}>${icon(name)}</button>`;
  return all.map((r, i) => `<li data-i="${i}" ${of.view ? 'class="step"' : ""}>${of.view ? `<button class="n" data-t="row-until" data-i="${i}" title="Показать результат этого шага" aria-label="Результат шага ${i + 1}" aria-pressed="${i + 1 === (until || all.length)}">${i + 1}</button>` : `<span class="n dim">${i + 1}</span>`}${of.cells(r, i)}<span class="acts">${b("row-up", i, "up", "Выше", !i)}${b("row-down", i, "down", "Ниже", i === all.length - 1)}${b("row-drop", i, "close", "Убрать", all.length === 1)}</span></li>`).join("");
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
