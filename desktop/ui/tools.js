// Раздел "Инструменты". Данные живут в полях на экране: их не видят общий поиск, команды и адреса запросов.
import * as album from "./album.js";
import * as hotkey from "./hotkey.js";
import { bytes, count, esc, icon } from "./html.js";
import * as recipes from "./recipes.js";
import * as rows from "./rows.js";
import { fits, groups, guess, tools } from "./toolspec.js";
import { outcome, paintWarn, refusal } from "./toolview.js";

/** @import { Tool, Knob } from "./toolspec.js" */
/** @import { ToolResult } from "./types.js" */
/** Что разделу нужно от окна. @typedef {{ alone?: boolean, open: (id: string) => void, home: () => void, ask: (title: string, text: string, yes: string, run: () => void) => void, toast: (text: string) => void }} Host */
/** Открытый инструмент: после ухода или очистки он заменяется новым, и запоздалый ответ узнает об этом. @typedef {{ tool: Tool, opts: Record<string, string>, file: File | null, busy: string, making: string, again: boolean, result: ToolResult | null, urls: string[], took: number, chosen?: boolean, rows: import("./rows.js").Row[], until: number }} Open */

const wait = 200;
/** @type {Host} */
let host;
/** @type {Open | null} */
let open = null;
/** @type {HTMLElement | null} */
let root = null;
/** @type {{ text: string } | null} */
let pending = null;
let timer = 0, slow = 0, last = 0;
let shown = "";
/** Результат унесли: после этого закрыть быстрое окно можно без вопроса. */
let kept = false;
/** Номер последней правки и той, по которой посчитан результат: пока они разные, на экране прошлый ответ. doing - какая считается сейчас. */
let edits = 0, counted = 0, doing = 0;
/** Что сделать с результатом, как только он досчитается. @type {(() => unknown) | null} */
let wanted = null;

/** @template {HTMLElement} T @param {string} q @returns {T | null} */
const $ = (q) => root?.querySelector(q) ?? null;
/** @param {string} q */
const field = (q) => /** @type {HTMLTextAreaElement | HTMLInputElement | null} */ ($(q));
const text = () => field("#t-text")?.value ?? "";
const more = () => field("#t-more")?.value ?? "";
export const filled = () => !!root && (many() && album.on() || !!text() || !!more() || !!open?.file || !!field("#t-paste")?.value || recipes.dirty());
export const taken = () => kept;
const picture = () => open?.tool.id === "image";
/** Очередь одна на программу и живет в основном окне. */
const many = () => picture() && !host.alone;
export const has = (/** @type {string | undefined} */ id) => tools.some((t) => t.id === id);
export const name = (/** @type {string | undefined} */ id) => tools.find((t) => t.id === id)?.title ?? "Инструменты";
/** Находки для Cmd+K. @param {string[]} words */
export const search = (words) => tools.filter((t) => fits(t, words));

/**
 * Показывает каталог или инструмент. Уже открытое не трогает: ввод, выделение и отмена остаются.
 * @param {HTMLElement} main @param {string | undefined} id @param {string} back @param {Host} by
 */
export function show(main, id, back, by) {
  host = by;
  const key = id ?? "";
  if (root === main && shown === key) {
    const b = $("#t-back");
    if (b && b.innerHTML !== back) b.innerHTML = back;
    return;
  }
  leave();
  root = main;
  shown = key;
  const tool = tools.find((t) => t.id === id);
  if (tool) mount(tool);
  else catalogue(back);
}

/** Уход из раздела: на экране и в памяти страницы данных не остается. */
export function leave() {
  drop();
  root?.replaceChildren();
  root = null;
  shown = "";
}

function drop() {
  clearTimeout(timer);
  clearTimeout(slow);
  if (open?.busy) halt(open.busy);
  unmake();
  kept = false;
  wanted = null;
  recipes.leave();
  if (many()) album.leave();
  for (const u of open?.urls ?? []) URL.revokeObjectURL(u);
  open = null;
}

/** Закрытие окна и кнопка "Очистить": поля создаются заново, поэтому отмена ввода прежнего не вернет. */
export function wipe() {
  if (!root) return;
  const main = root, back = $("#t-back")?.innerHTML ?? "", id = shown;
  pending = null;
  leave();
  show(main, id || undefined, back, host);
}

/** @param {string} id */
const halt = (id) => fetch("/api/tool/stop", { method: "POST", body: id });

/** @param {string} path @param {object} head @param {Uint8Array} [file] */
async function send(path, head, file = new Uint8Array()) {
  const h = new TextEncoder().encode(JSON.stringify(head)), body = new Uint8Array(4 + h.length + file.length);
  new DataView(body.buffer).setUint32(0, h.length);
  body.set(h, 4);
  body.set(file, 4 + h.length);
  return (await fetch(path, { method: "POST", body, cache: "no-store" })).json();
}

const promise = (/** @type {string} */ when) => `<span class="local">${icon("lock")}<b>Обработка на этом устройстве</b></span><span class="cut" id="t-when">${when}</span>`;

/** @param {string} back */
function catalogue(back) {
  if (!root) return;
  root.innerHTML = `<header><span id="t-back">${back}</span><h1>Инструменты</h1><span class="grow"></span><input id="t-find" placeholder="Найти инструмент" spellcheck="false" autocomplete="off"></header>
    <div class="t-home"><label class="t-drop"><textarea id="t-paste" class="mono" placeholder="Вставь данные, подскажу подходящий инструмент" spellcheck="false" autocomplete="off" autocapitalize="off"></textarea><div id="t-guess"></div></label><div id="t-list"></div><div class="t-key" id="t-key"></div></div>
    <footer>${promise("Вставка сотрется при закрытии")}</footer>`;
  list();
  hint("");
  hotkey.mount($("#t-key"), !!host.alone);
}

function list() {
  const words = (field("#t-find")?.value ?? "").toLowerCase().split(/\s+/).filter(Boolean), found = tools.filter((t) => fits(t, words)), box = $("#t-list");
  if (!box) return;
  box.innerHTML = groups.map(([g, ic], i) => {
    const part = found.filter((t) => t.group === i);
    return part.length ? `<div class="t-group"><h2>${icon(ic)}${g}</h2>${part.map((t) => `<a role="button" tabindex="0" data-open="${t.id}"><b>${esc(t.title)}</b><span class="dim cut">${esc(t.hint)}</span></a>`).join("")}</div>` : "";
  }).join("") || '<div class="empty">Такого инструмента нет</div>';
}

/** Ключ прикрыт точками, а не type=password: так работает многострочный PEM и не приходит автозаполнение. */
const peek = `<button class="quiet peek" data-t="peek" title="Показать ключ" aria-label="Показать ключ" aria-pressed="false">${icon("eye")}</button>`;

/** Размеры, которых обычно хватает на сайте; свой пишется рядом. */
const usual = [["", "Как есть"], ["1920", "1920 - во всю ширину"], ["1280", "1280 - в статье"], ["800", "800 - карточка"], ["400", "400 - превью"], ["own", "Свой размер"]];
/** @param {Knob} k */
const sizes = (k) => `<label data-for="side"><span>${k.label}</span><select data-size aria-label="Размер для сайта">${usual.map(([v, t]) => `<option value="${v}">${t}</option>`).join("")}</select></label><label data-own hidden><input type="number" data-knob="side" min="1" max="20000" placeholder="точек" aria-label="${k.label}, точек"></label>`;

/** @param {Knob} k */
function knob(k) {
  if (k.id === "side" && !k.of) return sizes(k);
  const id = `data-knob="${k.id}"`, was = open?.opts[k.id] ?? "";
  if (k.of) return `<label data-for="${k.id}"><span>${k.label}</span><select ${id}>${k.of.map(([v, t]) => `<option value="${esc(v)}" ${v === was ? "selected" : ""}>${esc(t)}</option>`).join("")}</select></label>`;
  if (k.range) return `<label data-for="${k.id}"><span>${k.label}</span><input type="range" ${id} min="${k.min}" max="${k.max}" value="${was}"><output>${was}</output></label>`;
  if (k.max) return `<label data-for="${k.id}"><span>${k.label}</span><input type="number" ${id} min="${k.min}" max="${k.max}" value="${was}"></label>`;
  if (k.hold) return `<label data-for="${k.id}"><span>${k.label}</span><input type="text" ${id} ${k.secret ? 'class="veiled"' : ""} placeholder="${esc(k.hold)}" spellcheck="false" autocomplete="off">${k.secret ? peek : ""}</label>`;
  return `<label data-for="${k.id}" class="check"><input type="checkbox" ${id} ${(was === "on") !== !!k.flip ? "checked" : ""}><span>${k.label}</span></label>`;
}

/** @param {Tool} tool */
const start = (tool) => Object.fromEntries(tool.knobs.map((k) => [k.id, k.def ?? k.of?.[0]?.[0] ?? (k.on ? "on" : "")]));

/** @param {Tool} tool */
function mount(tool) {
  if (!root) return;
  open = { tool, opts: start(tool), file: null, busy: "", making: "", again: false, result: null, urls: [], took: 0, rows: tool.rows?.start() ?? [], until: 0 };
  /** @param {string} id @param {string} title @param {string} hold @param {boolean} [line] */
  const box = (id, title, hold, line) => `<div class="pane ${line ? "line" : ""}" id="${id}-pane"><div class="cap"><h2>${title}</h2><span class="grow"></span>${id === "t-text" && tool.file ? '<button class="quiet" data-t="pick">Выбрать файл</button>' : ""}${id === "t-more" && tool.secret ? peek : ""}</div>${line
    ? `<input id="${id}" class="mono" placeholder="${esc(hold)}" aria-label="${title}" spellcheck="false" autocomplete="off" autocapitalize="off">`
    : `<textarea id="${id}" class="mono ${id === "t-more" && tool.secret ? "veiled" : ""}" placeholder="${esc(hold)}" aria-label="${title}" spellcheck="false" autocomplete="off" autocapitalize="off" wrap="${tool.view === "diff" ? "off" : "soft"}"></textarea>`}</div>`;
  const second = tool.more ? box("t-more", tool.more, tool.moreHold ?? "", tool.line) : "", first = tool.input ? box("t-text", tool.input, tool.hold ?? "") : "";
  root.innerHTML = `<header><button class="back" data-t="home" title="Все инструменты" aria-label="Все инструменты">${icon("back")}<span class="lbl">Инструменты</span></button><h1 class="cut">${esc(tool.title)}</h1><span class="grow dim cut">${esc(tool.hint)}</span>${tool.view === "make" ? "" : '<button data-t="sample">Пример</button><button data-t="wipe">Очистить</button>'}</header>
    ${tool.knobs.length ? `<div class="knobs">${tool.knobs.map(knob).join("")}${tool.about ? `<p class="dim small">${esc(tool.about)}</p>` : ""}</div>` : ""}
    ${tool.id === "steps" ? '<div class="knobs" id="t-recipes"></div>' : ""}
    <div ${tool.file ? `data-file-drop-target="${tool.id}"` : ""} class="work ${tool.view} ${tool.line ? "lined" : ""} ${tool.rows ? "listed" : ""}">${tool.rows ? `<div class="ins">${tool.input ? first : ""}<div class="pane"><div class="cap"><h2>${tool.rows.title}</h2><span class="grow"></span><button class="quiet" data-t="row-add">${tool.rows.add}</button></div><ol id="t-rows"></ol></div></div>` : tool.input ? `<div class="ins">${tool.line ? second + first : first + second}</div>` : ""}<div class="pane out"><div class="cap" id="t-cap"></div><div id="t-out"></div></div></div>
    <footer>${promise("Данные сотрутся при закрытии")}<span class="grow"></span><span id="t-state"></span></footer>${tool.file ? `<input type="file" id="t-file" accept="${tool.file}" hidden>` : ""}`;
  adapt();
  lines();
  if (tool.id === "steps") recipes.enter({ box: () => $("#t-recipes"), steps: () => rows.asSteps(tools, open?.rows ?? []), ask: host.ask, toast: host.toast, put: (list) => {
    if (!open) return;
    open.rows = list.map((s) => ({ ...s.opt, tool: s.tool }));
    open.until = 0;
    lines();
    run(0);
  } });
  const got = pending, input = field("#t-text");
  pending = null;
  if (got && input) input.value = got.text;
  if (got && tool.swap && tool.id !== "url" && guess(got.text)[0] === tool.id) set("mode", tool.swap[1]);
  if (tool.id === "yaml" && got && /^\s*[{[]/.test(got.text)) set("mode", "yaml");
  input?.focus();
  input?.setSelectionRange(0, 0);
  if (many()) queue();
  run(0);
}

/** Строки списка: после перестановки фокус остается на той же строке. @param {number} [at] @param {string} [what] */
function lines(at, what) {
  const box = $("#t-rows"), of = open?.tool.rows;
  if (!box || !of || !open) return;
  box.innerHTML = rows.draw(of, open.rows, open.until);
  $("[data-t=row-add]")?.toggleAttribute("disabled", open.rows.length >= of.most);
  if (at === undefined) return;
  const li = box.children[at], same = li?.querySelector(`[data-t="${what}"]:not([disabled])`) ?? li?.querySelector("input, select, button:not([disabled])");
  if (same instanceof HTMLElement) same.focus();
}

/** @param {string} what @param {HTMLElement} [el] */
function reorder(what, el) {
  const of = open?.tool.rows, to = of && open ? rows.change(of, open.rows, what, Number(el?.dataset.i ?? -1)) : -1;
  if (to < 0 || !open) return;
  open.until = 0;
  lines(to, what);
  recipes.buttons();
  run(0);
}

/** Очередь картинок живет на месте результата. */
function queue() {
  const mine = open;
  album.enter({ cap: () => $("#t-cap"), out: () => $("#t-out"), opts: () => mine?.opts ?? {}, toast: host.toast, ask: host.ask, changed: () => {
    if (open !== mine) return;
    $(".knobs")?.toggleAttribute("inert", album.busy());
    if (!album.on()) return run(0);
    if (mine) mine.file = null;
    const when = $("#t-when");
    if (when) when.textContent = "Готовые файлы остаются в папке";
    status("");
    album.draw();
  } });
}

/** Программа сообщила об очереди. @param {string} [text] */
export const pictures = async (text) => { const left = await album.told(text); if (left) host?.toast(left); };

/** На инструмент бросили файл: содержимое отдает программа. @param {string} name */
export async function dropped(name) {
  const now = open, got = await fetch("/api/pics/dropped", { method: "POST", cache: "no-store" });
  if (!got.ok) return host.toast(await got.text());
  const data = await got.arrayBuffer(), ext = name.toLowerCase().split(".").at(-1) ?? "";
  if (open === now && now?.tool.file) take(new File([data], name, { type: ["jpg", "jpeg"].includes(ext) ? "image/jpeg" : "" }));
}

/** Настройки и поля, лишние для выбранного действия, скрыты. */
function adapt() {
  if (!open || !root) return;
  const { tool, opts } = open;
  for (const k of tool.knobs) $(`[data-for="${k.id}"]`)?.toggleAttribute("hidden", !!k.when && !k.when.slice(1).includes(opts[k.when[0]] ?? ""));
  const need = tool.needs?.[opts.mode ?? ""];
  root.querySelector(".work")?.classList.toggle("filed", need === "file");
  const pick = /** @type {HTMLInputElement | null} */ ($("#t-file"));
  if (pick) pick.accept = tool.id === "b64image" && opts.mode === "off" ? "text/plain,.txt" : tool.file ?? "";
  $("[data-t=pick]")?.toggleAttribute("hidden", need === "text");
  $("#t-text")?.toggleAttribute("hidden", need === "file");
  if (tool.id === "jwt") {
    const make = opts.mode === "make", caps = root.querySelectorAll(".ins h2");
    if (caps[0]) caps[0].textContent = make ? "Содержимое" : "Токен";
    if (caps[1]) caps[1].textContent = make ? "Ключ подписи" : "Ключ для проверки подписи";
    field("#t-text")?.setAttribute("placeholder", make ? '{"sub": "demo"}' : "Вставь JWT");
    field("#t-more")?.setAttribute("placeholder", make ? "Секрет или закрытый ключ PEM" : "Секрет или открытый ключ PEM. Без ключа токен только читается");
  }
  if (tool.id === "b64image") {
    const cap = root.querySelector(".ins h2");
    if (cap) cap.textContent = opts.mode === "off" ? "Base64 или data:" : "Картинка";
  }
  if (picture()) {
    const pick = /** @type {HTMLSelectElement | null} */ ($("[data-size]")), side = opts.side ?? "";
    const known = pick?.value !== "own" && usual.some(([v]) => v === side);
    if (pick) pick.value = known ? side : "own";
    $("[data-own]")?.toggleAttribute("hidden", known);
  }
  chosen();
}

function chosen() {
  const pane = $("#t-text-pane");
  if (!pane || !open) return;
  pane.querySelector(".t-file")?.remove();
  if (open.file) pane.insertAdjacentHTML("beforeend", `<div class="t-file"><b class="cut">${esc(open.file.name)}</b><span class="dim">${bytes(open.file.size)}</span><button class="quiet" data-t="unpick">Убрать</button></div>`);
  else if ($("#t-text")?.hidden) pane.insertAdjacentHTML("beforeend", `<div class="t-file"><button data-t="pick">Выбрать картинку</button><span class="dim">или перетащи сюда</span></div>`);
}

/** @param {string} id @param {string} v */
function set(id, v) {
  if (!open) return;
  open.opts[id] = v;
  const flip = !!open.tool.knobs.find((k) => k.id === id)?.flip;
  const el = /** @type {HTMLInputElement | HTMLSelectElement | null} */ ($(`[data-knob="${id}"]`));
  if (el instanceof HTMLInputElement && el.type === "checkbox") el.checked = (v === "on") !== flip;
  else if (el) el.value = v;
  adapt();
}

/** Любая правка отменяет отложенное действие: оно относилось к прежнему вводу и шагам. */
function run(after = wait) {
  edits++;
  wanted = null;
  unmake();
  $(".refused")?.remove();
  clearTimeout(timer);
  timer = setTimeout(work, after);
}

/** Одна операция за раз: новый ввод останавливает прежнюю и ждет ее конца. */
async function work() {
  const now = open, edit = edits;
  if (!now) return;
  if (many() && album.on()) return album.draw();
  const { tool } = now, need = tool.needs?.[now.opts.mode ?? ""] ?? (tool.view === "image" ? "file" : "text");
  if (now.busy) {
    now.again = true;
    halt(now.busy);
    return;
  }
  const empty = tool.view !== "make" && (need === "file" ? !now.file : need === "both" ? !now.file && !text() : !text() && !(tool.view === "diff" && more()));
  if (empty) { counted = edit; wanted = null; return render(null); }
  const id = (host.alone ? "q" : "") + ++last, began = performance.now(), withFile = need !== "text" && now.file;
  now.busy = id;
  doing = edit;
  slow = setTimeout(() => open === now && status('Считаю... <button class="quiet" data-t="stop">Остановить</button>'), 400);
  /** @type {ToolResult} */
  let r;
  try {
    const file = withFile ? new Uint8Array(await withFile.arrayBuffer()) : undefined;
    r = open === now ? await send("/api/tool", { id, tool: tool.id, text: withFile ? "" : text(), more: more(), opt: { ...now.opts, ...tool.rows?.opts(now.rows), ...(now.until ? { until: String(now.until) } : {}) }, name: withFile ? withFile.name : "" }, file) : {};
  } catch {
    r = { fault: { text: "файл не прочитан или данные не поместились", offset: -1 } };
  }
  if (open !== now) return;
  clearTimeout(slow);
  now.busy = "";
  if (now.again) {
    now.again = false;
    return work();
  }
  now.took = performance.now() - began;
  counted = edit;
  render(r);
  if (counted !== edits) return;
  const next = wanted;
  wanted = null;
  if (!r.fault) next?.();
}

/** @param {string} html */
function status(html) {
  const s = $("#t-state");
  if (s) s.innerHTML = html;
}

/** @param {ToolResult | null} r */
function render(r) {
  const out = $("#t-out"), cap = $("#t-cap");
  if (!open || !out || !cap) return;
  for (const u of open.urls) URL.revokeObjectURL(u);
  open.urls = [];
  open.result = r;
  const { tool } = open, body = !!r && !r.fault, text = body ? r.text ?? "" : "";
  const whole = !r?.partial, plain = body && !!text && whole && !r.table && !r.page && !r.diff && !r.marks;
  const next = plain ? tools.filter((t) => t.input && t.id !== tool.id) : [], likely = plain ? guess(text).filter((x) => x !== tool.id) : [];
  next.sort((a, b) => Number(likely.includes(b.id)) - Number(likely.includes(a.id)));
  const at = document.activeElement, held = at instanceof HTMLElement && cap.contains(at) ? at.id ? `#${at.id}` : at.dataset.t ? `[data-t="${at.dataset.t}"]` : "select" : "", query = field("#t-in")?.value ?? "";
  cap.innerHTML = `<h2>${tool.view === "diff" ? "Изменения" : "Результат"}</h2>${tool.view === "image" && open.file ? `<span class="dim cut">${esc(open.file.name)}</span><button data-t="pick">Другой файл</button>` : ""}${tool.view === "diff" && body ? (r.facts ?? []).map((f) => `<span class="dim">${f.key.toLowerCase()} <b>${f.value}</b></span>`).join("") : ""}<span class="grow"></span>` + (body ? `${plain && text.split("\n", 13).length > 12 ? '<input id="t-in" placeholder="Найти" aria-label="Найти в результате" spellcheck="false" autocomplete="off"><span id="t-hits" class="dim"></span>' : ""}
    ${tool.view === "make" ? '<button data-t="again">Другие</button>' : ""}${tool.swap && text && open.opts.mode !== "parse" ? `<button data-t="swap" class="only" title="Обратно: результат станет вводом" aria-label="Обратно: результат станет вводом">${icon("swap")}</button>` : ""}${next.length ? `<select data-next title="Открыть результат в другом инструменте" aria-label="Открыть результат в другом инструменте"><option value="">Дальше</option>${next.map((t) => `<option value="${t.id}">${esc(t.title)}</option>`).join("")}</select>` : ""}
    ${r.file || tool.later ? `<button data-t="save" title="Сохранить новым файлом" aria-label="Сохранить новым файлом">${icon("save")}${tool.id === "steps" ? "<span>В файл</span>" : '<span class="lbl">Сохранить</span>'}</button>` : ""}${text && whole ? '<button class="main" data-t="copy">Скопировать</button>' : ""}` : "");
  if (picture() && !r) out.innerHTML = many() && album.scanning() || album.invite(!!host.alone);
  else out.replaceChildren(outcome(tool, open.opts, r, open.urls));
  paintWarn(root);
  const find = field("#t-in");
  if (find && query) { find.value = query; seek(0); }
  if (held) $(`#t-cap ${held}`)?.focus();
  spent();
}

function spent() {
  const r = open?.result, text = r?.text ?? "";
  status(open && r && !r.fault ? `${text ? `${count([...text].length, "символ", "символа", "символов")}, ` : ""}${Math.max(1, Math.round(open.took))} мс` : "");
}

/** @param {number} by */
function seek(by) {
  const box = $("#t-out .res"), q = field("#t-in")?.value.toLowerCase() ?? "", hits = $("#t-hits");
  // @ts-ignore: описания CSS.highlights нет в выбранной версии типов
  const marks = window.CSS?.highlights, Mark = window.Highlight;
  marks?.clear();
  if (!box || !hits) return;
  if (!q) { hits.textContent = ""; return; }
  const all = (box.textContent ?? "").toLowerCase(), at = [];
  for (let i = all.indexOf(q); i >= 0 && at.length < 5000; i = all.indexOf(q, i + q.length)) at.push(i);
  const now = at.length ? (Number(box.dataset.at ?? 0) + by + at.length) % at.length : 0;
  box.dataset.at = String(now);
  hits.textContent = at.length ? `${now + 1} из ${at.length}` : "нет";
  if (!at.length || !marks) return;
  /** @type {Range[]} */
  const ranges = [];
  const walk = document.createTreeWalker(box, NodeFilter.SHOW_TEXT);
  let node = walk.nextNode(), from = 0;
  /** @param {number} n @returns {[Node, number] | null} */
  const spot = (n) => {
    while (node && n > from + (node.nodeValue?.length ?? 0)) { from += node.nodeValue?.length ?? 0; node = walk.nextNode(); }
    return node && [node, n - from];
  };
  for (const i of at) {
    const a = spot(i), b = a && spot(i + q.length);
    if (!a || !b) break;
    const r = document.createRange();
    r.setStart(...a);
    r.setEnd(...b);
    ranges.push(r);
  }
  marks.set("found", new Mark(...ranges));
  const cur = ranges[now];
  if (!cur) return;
  marks.set("found-now", new Mark(cur));
  cur.startContainer.parentElement?.scrollIntoView({ block: "nearest" });
  const spotAt = cur.getBoundingClientRect(), frame = box.getBoundingClientRect();
  if (spotAt.top < frame.top || spotAt.bottom > frame.bottom) box.scrollTop += spotAt.top - frame.top - frame.height / 2;
}

/** @param {File | null | undefined} f */
function take(f) {
  if (!open || !f) return;
  const most = open.tool.id === "image" || open.tool.later ? 32 : 16;
  if (f.size > most << 20) return host.toast(`Файл больше ${most} МБ: столько окно не обрабатывает`);
  if (many() && album.on()) return album.drop(() => take(f));
  open.file = f;
  kept = false;
  // Формат, выбранный руками, при новом файле остается.
  if (open.tool.id === "image" && !open.chosen) set("to", f.type === "image/jpeg" ? "jpeg" : start(open.tool).to ?? "");
  adapt();
  run(0);
}

/** Синтетическая картинка для примера: плавные переходы, резкие края и красное рядом с зеленым. @returns {Promise<File | null>} */
function drawing() {
  const c = document.createElement("canvas"), g = c.getContext("2d");
  c.width = 1600;
  c.height = 1000;
  if (!g) return Promise.resolve(null);
  const sky = g.createLinearGradient(0, 0, 0, 1000);
  for (const [at, color] of /** @type {[number, string][]} */ ([[0, "#1d3557"], [.45, "#e76f51"], [.7, "#f4a261"], [1, "#264653"]])) sky.addColorStop(at, color);
  g.fillStyle = sky;
  g.fillRect(0, 0, 1600, 1000);
  g.fillStyle = "#ffe8b0";
  g.beginPath(); g.arc(1120, 520, 110, 0, 7); g.fill();
  for (let k = 0; k < 4; k++) {
    g.fillStyle = ["#3d5a6c", "#2f4858", "#22353f", "#14232b"][k] ?? "#000";
    g.beginPath(); g.moveTo(0, 1000);
    for (let x = 0; x <= 1600; x += 8) g.lineTo(x, 560 + k * 90 - Math.sin(x / (170 - k * 22) + k * 2) * (90 - k * 14) - Math.sin(x / 37 + k) * 9);
    g.lineTo(1600, 1000); g.fill();
  }
  for (let i = 0; i < 26; i++) {
    g.fillStyle = i % 2 ? "#d62828" : "#2a9d46";
    g.beginPath(); g.arc(60 + i * 60, 930 - (i * 37 % 60), 17, 0, 7); g.fill();
  }
  g.fillStyle = "#fff";
  g.font = "600 64px -apple-system, sans-serif";
  g.fillText("Залив, 23 декабря", 70, 130);
  return new Promise((done) => c.toBlob((b) => done(b && new File([b], "zaliv.png", { type: "image/png" }))));
}

async function sample() {
  const now = open;
  if (!now) return;
  wanted = null;
  const s = now.tool.sample;
  for (const [k, v] of Object.entries(s.opts ?? {})) set(k, v);
  let value = s.text ?? "";
  if (s.made) value = (await send("/api/tool/sample", { tool: now.tool.id })).text ?? "";
  const picture = s.picture ? await drawing() : null;
  if (open !== now) return;
  if (s.picture && now.opts.mode === "off") set("mode", "on");
  now.file = null;
  const a = field("#t-text"), b = field("#t-more");
  if (a) a.value = value;
  if (b) b.value = s.more ?? "";
  if (s.rows) { now.rows = structuredClone(s.rows); now.until = 0; lines(); recipes.buttons(); }
  if (picture) take(picture);
  else { chosen(); run(0); }
}

/** Действие с результатом: пока на экране ответ на прежний ввод, оно ждет нового. @param {() => unknown} act */
function fresh(act) {
  if (!open) return;
  if (counted === edits && !open.busy) return act();
  if (!open.busy || doing !== edits) run(0);
  wanted = act;
}

/** @param {string} data */
const unpack = (data) => Uint8Array.from(atob(data), (c) => c.charCodeAt(0));

async function save() {
  const now = open, r = now?.result, edit = counted;
  if (!now || !r?.file) return;
  const data = r.file.data ? unpack(r.file.data) : new TextEncoder().encode(r.text ?? "");
  /** @type {{ path?: string, error?: string }} */
  const done = await send("/api/tool/save", { name: r.file.name }, data);
  if (done.path) kept = edit === edits;
  if (done.error || done.path) host.toast(done.error ?? `Сохранено: ${done.path?.split("/").at(-1)}`);
}

/** Снимок уходит программе, она готовит файл, спрашивает место и пишет: полный размер на странице не бывает. */
async function store() {
  const now = open, file = now?.file;
  if (!now?.result || !file || now.making || counted !== edits) return;
  const id = `${host.alone ? "q" : ""}make-${[...crypto.getRandomValues(new Uint32Array(4))].map((n) => n.toString(36)).join("")}`, opt = { ...now.opts };
  now.making = id;
  $(".refused")?.remove();
  status('Готовлю файл... <button class="quiet" data-t="stop">Остановить</button>');
  /** @type {{ path?: string, error?: string, size?: string, fault?: ToolResult["fault"] }} */
  let done;
  try {
    const data = new Uint8Array(await file.arrayBuffer());
    if (now.making !== id) return;
    done = await send("/api/tool/make", { id, tool: now.tool.id, opt, name: file.name }, data);
  } catch {
    done = { error: "файл не прочитан или данные не поместились" };
  }
  if (open !== now || now.making !== id) return;
  now.making = "";
  spent();
  if (done.path) kept = true;
  if (done.fault) $("#t-out")?.prepend(refusal(done.fault.text, !!done.fault.large, opt.to === "png"));
  else if (done.error || done.path) host.toast(done.error ?? `Сохранено: ${done.path?.split("/").at(-1)}, ${done.size}`);
}

/** Любая правка отменяет начатое сохранение: оно было про другой снимок или вариант. */
function unmake() {
  if (!open?.making) return;
  halt(open.making);
  open.making = "";
  spent();
}

/** Другой вариант или вид файла: снимки уже посчитаны, меняется только отметка. */
function chose() {
  unmake();
  kept = false;
  $(".refused")?.remove();
  for (const x of root?.querySelectorAll(".gallery [data-kind]") ?? []) {
    const on = /** @type {HTMLElement} */ (x).dataset.kind === open?.opts.kind;
    x.classList.toggle("on", on);
    x.setAttribute("aria-pressed", String(on));
  }
}

/** @param {string} text */
async function copy(text) {
  const edit = counted;
  const done = await (await fetch("/api/tool/copy", { method: "POST", body: text, cache: "no-store" })).json();
  if (!done.error) kept = edit === edits;
  host.toast(done.error ?? "Скопировано");
}

/** Дальше по делу: из вставки в первый подходящий инструмент, из инструмента - скопировать результат. */
export function forward() {
  if (!open) return $("#t-guess [data-open]")?.click();
  if (many() && album.on()) return;
  fresh(whole);
}

/** В буфер идет только полный результат, а не его начало. */
function whole() {
  const r = open?.result;
  if (r?.text && !r.partial) return copy(r.text);
}

/** Буфер читается только по этой кнопке. */
async function paste() {
  const to = field("#t-paste"), got = await (await fetch("/api/tool/paste", { method: "POST", cache: "no-store" })).json();
  if (!to?.isConnected) return;
  if (got.fault) return host.toast(got.fault.text.charAt(0).toUpperCase() + got.fault.text.slice(1));
  to.value = got.text;
  hint(to.value);
  to.focus();
}

/** @type {Record<string, (el: HTMLElement) => unknown>} */
const does = {
  sample: () => filled() ? host.ask("Заменить данные примером?", "Введенное в этот инструмент сотрется.", "Заменить", sample) : sample(),
  home: () => host.home(),
  wipe: () => many() && album.busy() ? album.drop(wipe) : wipe(),
  pick: () => $("#t-file")?.click(),
  unpick: () => { if (open) open.file = null; adapt(); run(0); },
  stop: () => { wanted = null; unmake(); if (open?.busy) halt(open.busy); },
  again: () => { if (open?.tool.id === "fake") set("seed", String((Number(open.opts.seed) + 1) % 2 ** 31)); run(0); },
  ...recipes.does,
  "row-until": (el) => {
    if (!open) return;
    const n = Number(el.dataset.i) + 1;
    open.until = n === open.until || n === open.rows.length ? 0 : n;
    lines(n - 1, "row-until");
    run(0);
  },
  "row-add": () => reorder("row-add"),
  "row-up": (el) => reorder("row-up", el),
  "row-down": (el) => reorder("row-down", el),
  "row-drop": (el) => reorder("row-drop", el),
  copy: () => fresh(whole),
  value: (el) => {
    const label = (/** @type {Element} */ x) => x.closest("dd")?.previousElementSibling?.textContent, want = label(el), all = () => /** @type {HTMLElement[]} */ ([...(root?.querySelectorAll("[data-t=value]") ?? [])]), same = () => all().filter((x) => label(x) === want), at = same().indexOf(el);
    fresh(() => { const now = same()[at]; if (now) return copy(now.dataset.value ?? ""); });
  },
  save: () => fresh(open?.tool.later ? store : save),
  "make-small": () => { set("side", "1920"); chose(); store(); },
  "make-jpeg": () => { set("to", "jpeg"); chose(); store(); },
  paste,
  ...album.does,
  swap: () => fresh(() => {
    const input = field("#t-text"), way = open?.tool.swap, r = open?.result?.text;
    if (!input || !way || !open || r === undefined) return;
    const data = open.result?.partial && open.result.file?.data, back = open.opts.mode === way[0] ? way[1] : way[0];
    if (data) {
      open.file = new File([unpack(data)], open.result?.file?.name ?? "data.bin");
      input.value = "";
      set("mode", back);
      return run(0);
    }
    if (r.length > 1 << 20 && new Blob([r]).size > 2 << 20) return host.toast("Больше 2 МБ в поле не войдет: сохрани файлом и выбери его здесь");
    open.file = null;
    input.value = r;
    set("mode", back);
    run(0);
  }),
  error: (el) => {
    const input = field(el.dataset.more ? "#t-more" : "#t-text"), at = Number(el.dataset.at);
    input?.focus();
    input?.setSelectionRange(at, at + 1);
    if (input instanceof HTMLTextAreaElement) input.scrollTop = (Number(el.dataset.line) - 4) * 18;
  },
  peek: (el) => {
    const veiled = !!el.closest(".pane, label")?.querySelector("input, textarea")?.classList.toggle("veiled"), title = veiled ? "Показать ключ" : "Скрыть ключ";
    el.title = title;
    el.setAttribute("aria-label", title);
    el.setAttribute("aria-pressed", String(!veiled));
  },
  shrink: () => { set("side", "1920"); run(0); },
  jpeg: () => { if (open) open.chosen = true; set("to", "jpeg"); run(0); },
  kind: (el) => { set("kind", el.dataset.kind ?? ""); chose(); },
};

/** Открывает инструмент из каталога и несет в него вставку. @param {string} id */
function choose(id) {
  const got = field("#t-paste")?.value;
  if (got) pending = { text: got };
  host.open(id);
}

/** Раздел сам ведет свои события: до общего обработчика окна доходит только возврат. @param {HTMLElement} main */
export function listen(main) {
  main.addEventListener("click", (e) => {
    const el = e.target instanceof Element ? e.target.closest("[data-t],[data-open],[data-back]") : null;
    if (el instanceof HTMLElement && "back" in el.dataset) return;
    e.stopPropagation();
    if (!(el instanceof HTMLElement)) return;
    if (el.dataset.open) {
      choose(el.dataset.open);
    } else does[el.dataset.t ?? ""]?.(el);
  });
  main.addEventListener("input", (e) => {
    e.stopPropagation();
    kept = false;
    wanted = null;
    const el = e.target;
    if (!(el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement)) return;
    if (el.id === "t-find") return list();
    if (el.id === "t-paste") return hint(el.value);
    if (el.id === "t-in") { $("#t-out .res")?.removeAttribute("data-at"); return seek(0); }
    if (el.classList.contains("cut-at")) return el.closest(".stage")?.setAttribute("style", `--cut: ${el.value}%`);
    if (el.type === "file" || !open) return;
    if ("size" in el.dataset) {
      const own = el.value === "own";
      if (!own) set("side", el.value); else adapt();
      if (own) { field("[data-knob=side]")?.focus(); return; }
      return many() && album.on() ? album.tuned() : run(0);
    }
    if (recipes.input(el)) return;
    const cell = el.dataset.cell ?? "", i = Number(el.closest("li")?.dataset.i), row = cell && open.rows[i];
    if (row) {
      row[cell] = el instanceof HTMLInputElement && el.type === "checkbox" ? el.checked !== ("flip" in el.dataset) ? "on" : "" : el.value;
      if (open.tool.rows?.turned?.(row, cell)) { lines(); /** @type {HTMLElement | null} */ ($(`#t-rows li[data-i="${i}"] [data-cell="${cell}"]`))?.focus(); }
      recipes.buttons();
    }
    if (el.dataset.knob) {
      if (el.dataset.knob === "to") open.chosen = true;
      open.opts[el.dataset.knob] = el instanceof HTMLInputElement && el.type === "checkbox" ? el.checked !== !!open.tool.knobs.find((k) => k.id === el.dataset.knob)?.flip ? "on" : "" : el.value;
      if (el.nextElementSibling instanceof HTMLOutputElement) el.nextElementSibling.value = el.value;
      adapt();
      if (many() && album.on()) return album.tuned();
      if (open.tool.later) return chose();
    }
    run();
  });
  main.addEventListener("change", (e) => {
    const el = e.target;
    if (el instanceof HTMLInputElement && el.type === "file") { take(el.files?.[0]); el.value = ""; }
    if (el instanceof HTMLSelectElement && "next" in el.dataset && el.value) {
      const to = el.value;
      el.value = "";
      fresh(() => {
        const text = open?.result?.partial ? "" : open?.result?.text ?? "";
        if (!text) return;
        if (text.length > 1 << 20 && new Blob([text]).size > 2 << 20) return host.toast("Больше 2 МБ в поле не войдет: сохрани файлом");
        pending = { text };
        host.open(to);
      });
    }
  });
  main.addEventListener("keydown", (e) => {
    if (e.target instanceof HTMLElement && e.target.id === "t-in" && e.code === "Enter") { e.preventDefault(); seek(e.shiftKey ? -1 : 1); }
  });
  for (const type of ["dragover", "drop"]) main.addEventListener(type, (e) => {
    if (!(e instanceof DragEvent) || !e.dataTransfer?.types.includes("Files")) return;
    e.preventDefault();
  });
}

/** @param {string} value */
function hint(value) {
  const box = $("#t-guess");
  if (box) box.innerHTML = (host.alone && !value ? '<button data-t="paste">Вставить из буфера</button>' : "") + guess(value).map((id, i) => `<button class="${i ? "" : "main"}" data-open="${id}">${esc(name(id))}</button>`).join("");
}

/** Клавиши, которые в инструментах значат свое. Вернет true, если общее действие окна не нужно. @param {KeyboardEvent} e @param {boolean} command */
export function key(e, command) {
  const el = e.target instanceof HTMLElement ? e.target : null, typing = !!el?.matches("textarea, input, select");
  if (command) {
    if (e.code === "KeyF") { e.preventDefault(); const f = field("#t-in") ?? field("#t-find"); f?.focus(); f?.select(); return true; }
    if (e.code === "KeyR") { e.preventDefault(); run(0); return true; }
    return false;
  }
  if (e.code === "Escape") {
    e.preventDefault();
    if (typing) el?.blur();
    else if (filled()) host.toast("Здесь есть данные. Уйти и стереть их - кнопкой слева вверху");
    else return false;
    return true;
  }
  if (e.code === "ArrowDown" || e.code === "ArrowUp") {
    const all = [...(root?.querySelectorAll("[data-open]") ?? [])], i = el ? all.indexOf(el) : -1;
    if (i >= 0 || (el?.id === "t-find" && e.code === "ArrowDown")) {
      e.preventDefault();
      const to = all[i + (e.code === "ArrowDown" ? 1 : -1)];
      if (to instanceof HTMLElement) to.focus();
    }
    return true;
  }
  if (el?.id === "t-find" && e.code === "Enter") { const one = $("#t-list [data-open]"); if (one) choose(one.dataset.open ?? ""); return true; }
  return false;
}
