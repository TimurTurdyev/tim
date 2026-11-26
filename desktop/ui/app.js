// Состояние окна и события. Данные приходят из Go целиком, страница помнит только, что выбрано и открыто.
import { age, esc, icon, put } from "./html.js";
import * as views from "./views.js";

/** @import { Mod, View } from "./types.js" */
/** @typedef {{ icon: string, title: string, note: string, go: [string, string?] }} Hit */

const maxHits = 9;
const inMenu = location.search === "?menu";

/** @type {View} */
let data = { mac: false, ports: null, portsAt: 0, portsError: "", servers: null, serversKnown: false, mods: null };
let at = "ports";
let filter = "";
/** @type {Record<string, string | undefined>} */
const chosen = {};
/** @type {{ query: string, pos: number } | null} */
let search = null;
/** @type {(() => void) | null} */
let confirmed = null;
let menuHeight = 0;

/** @param {string} q @returns {HTMLElement | null} */
const $ = (q) => document.querySelector(q);
/** @param {string} what @param {...string} args */
const act = (what, ...args) => fetch(`/api/do?${new URLSearchParams([["what", what], ...args.map((a) => ["arg", a])])}`, { method: "POST" });
const isList = () => at === "ports" || at === "servers";
const openMod = () => data.mods?.find((m) => `mod:${m.name}` === at);

/** Группы списка с учетом фильтра. @returns {{ title: string, ids: string[], rows: string[] }[]} */
function groups() {
  const q = filter.toLowerCase(), on = chosen[at];
  /** @template {{ group: number }} T @param {string[]} titles @param {T[]} list @param {(x: T) => string} id @param {(x: T, on: boolean) => string} row */
  const split = (titles, list, id, row) => titles.map((title, i) => {
    const part = list.filter((x) => x.group === i);
    return { title, ids: part.map(id), rows: part.map((x) => row(x, id(x) === on)) };
  }).filter((g) => g.ids.length);
  return at === "ports"
    ? split(views.portGroups, (data.ports ?? []).filter((p) => views.portText(p).includes(q)), (p) => p.id, views.portRow)
    : split(views.serverGroups, (data.servers ?? []).filter((s) => s.name.toLowerCase().includes(q)), (s) => s.name, views.serverRow);
}

function draw() {
  if (inMenu) return drawMenu();
  const mod = openMod();
  if (!mod && !isList()) at = "ports";
  const root = $("#app"), kind = mod ? "mod" : "list";
  if (root && root.dataset.kind !== kind) {
    root.dataset.kind = kind;
    root.innerHTML = `<nav></nav><main class="${kind}-view"><section><header></header><div class="cols server"></div><div class="scroll"></div><footer></footer></section>${mod ? "" : "<aside></aside>"}</main>`;
  }
  put($("nav"), views.nav(data, at, data.mac ? "\u2318K" : "Ctrl K"));
  if (mod) drawMod(mod);
  else drawList();
}

/** @param {Mod} m */
function drawMod(m) {
  const v = m.report?.verdict;
  put($("header"), `<h1>${esc(m.report?.title || m.title)}</h1><span class="grow ${v?.level ?? ""}">${esc(v?.text)}</span>${views.button("Файл мода", "code", "source", [m.name])}`);
  put($(".scroll"), views.modPage(m));
  put($("footer"), foot(age(m.at)));
}

function drawList() {
  const ports = at === "ports", servers = data.servers ?? [], old = views.forgotten(data).length;
  const waiting = servers.filter((s) => s.busy).length;
  const note = ports ? (old ? `забытых ${old}` : "забытых нет") : `на связи ${servers.filter((s) => s.group < 3).length} из ${servers.length}`;
  put($("header"), `<h1>${ports ? "Порты" : "Серверы"}</h1><span class="grow dim cut">${note}</span><input id="filter" placeholder="Фильтр" spellcheck="false" autocomplete="off">`);
  put($(".cols"), ports ? "" : "<i></i><i></i><span>диск</span><span>память</span><span>нагрузка</span>");
  const empty = filter ? "Ничего не нашлось" : ports ? (data.portsAt ? "Порты никто не слушает" : "Собираю порты...") : data.serversKnown ? "Серверов нет: tim берет их из ~/.ssh/config" : "Читаю ~/.ssh/config...";
  put($(".scroll"), groups().map((g) => `<div class="head">${g.title}<i>${g.ids.length}</i></div>${g.rows.join("")}`).join("") || `<div class="empty">${empty}</div>`);
  const p = ports && data.ports?.find((x) => x.id === chosen.ports), s = !ports && servers.find((x) => x.name === chosen.servers);
  put($("aside"), p ? views.portCard(p) : s ? views.serverCard(s) : `<div class="empty">${ports ? "Выбери порт слева" : "Выбери сервер слева"}</div>`);
  const newest = Math.max(0, ...servers.map((x) => x.at));
  put($("footer"), ports ? foot(age(data.portsAt), data.portsError) : foot(waiting ? `опрашиваю, осталось ${waiting}` : newest ? age(newest) : "нажми, чтобы опросить"));
}

/** @param {string} text @param {string} error */
const foot = (text, error = "") => `<a data-refresh title="Обновить">${icon("refresh")}<span>${esc(text)}</span></a><span class="bad cut">${esc(error)}</span>`;

function drawMenu() {
  const root = $("#app");
  if (!root) return;
  root.className = "menu";
  put(root, views.trayMenu(data));
  const h = Math.ceil(root.lastElementChild?.getBoundingClientRect().bottom ?? 0) + 8;
  if (h !== menuHeight) act("fit", String(menuHeight = h));
}

/** Без запроса сверху то, что требует внимания. @returns {Hit[]} */
function hits() {
  const words = (search?.query ?? "").toLowerCase().split(/\s+/).filter(Boolean);
  /** @param {string} t */
  const fits = (t) => words.every((w) => t.toLowerCase().includes(w));
  /** @type {Hit[]} */
  const servers = (words.length ? (data.servers ?? []).filter((s) => fits(s.name)) : views.troubled(data).slice(0, 3))
    .map((s) => ({ icon: "server", title: s.name, note: (views.serverGroups[s.group] ?? "").toLowerCase(), go: ["servers", s.name] }));
  /** @type {Hit[]} */
  const ports = (words.length ? (data.ports ?? []).filter((p) => fits(views.portText(p))).sort((a, b) => Number(!a.why) - Number(!b.why)) : views.forgotten(data).slice(0, 5))
    .map((p) => ({ icon: "plug", title: `${p.ports[0]}  ${p.project}`, note: p.why ? "забыт" : p.kind, go: ["ports", p.id] }));
  /** @type {Hit[]} */
  const sections = [{ icon: "plug", title: "Порты", note: "раздел", go: ["ports"] }, { icon: "server", title: "Серверы", note: "раздел", go: ["servers"] },
    ...(data.mods ?? []).map((m) => /** @type {Hit} */ ({ icon: m.icon, title: m.title, note: "мод", go: [`mod:${m.name}`] }))];
  const pages = sections.filter((h) => fits(h.title));
  return (words.length ? [...pages, ...servers, ...ports] : [...servers, ...ports, ...pages]).slice(0, maxHits);
}

function drawHits() {
  if (!search) return;
  const list = hits(), pos = search.pos = Math.max(0, Math.min(search.pos, list.length - 1));
  put($(".hits"), list.map((h, i) => `<div class="row ${i === pos ? "on" : ""}" data-hit="${i}">${icon(h.icon)}<span class="cut">${esc(h.title)}</span><span class="dim">${esc(h.note)}</span></div>`).join("") || '<div class="empty">Ничего не нашлось</div>');
}

/** @param {string} html */
function popup(html) {
  search = confirmed = null;
  put($("#over"), "");
  put($("#over"), html);
}
const close = () => popup("");

function find() {
  popup('<div class="box"><input id="query" placeholder="Порт, сервер, проект или мод" spellcheck="false" autocomplete="off"><div class="hits"></div></div>');
  search = { query: "", pos: 0 };
  drawHits();
  $("#query")?.focus();
}

/** @param {string} title @param {string} text @param {string} yes @param {string} cls @param {() => void} run */
function ask(title, text, yes, cls, run) {
  popup(`<div class="box ask"><h1>${esc(title)}</h1><div class="text">${esc(text)}</div><div class="end"><button data-close>Отмена</button><button class="${cls}" data-yes>${esc(yes)}</button></div></div>`);
  confirmed = run;
}

/** @param {string} title @param {string} text */
function result(title, text) {
  popup(`<div class="box ask"><h2 class="sel">${esc(title)}</h2><pre class="mono sel">${esc(text)}</pre><div class="end">${views.button("Скопировать", "", "copy", [text])}<button data-close>Закрыть</button></div></div>`);
}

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

/** @param {string} section @param {string} [id] */
function go(section, id) {
  close();
  const moved = section !== at;
  at = section;
  if (id) chosen[at] = id;
  if (moved || id) filter = "";
  draw();
  const input = /** @type {HTMLInputElement | null} */ ($("#filter")), scroll = $(".scroll");
  if (input) input.value = filter;
  if (moved && scroll) scroll.scrollTop = 0;
  blur();
  if (id) $(".scroll .row.on")?.scrollIntoView({ block: "center" });
}

const blur = () => { if (document.activeElement instanceof HTMLElement) document.activeElement.blur(); };

/** @param {number} by */
function step(by) {
  if (search) { search.pos += by; return drawHits(); }
  if (!isList() || confirmed) return;
  const ids = groups().flatMap((g) => g.ids), i = ids.indexOf(chosen[at] ?? "");
  chosen[at] = ids[i < 0 ? 0 : Math.max(0, Math.min(i + by, ids.length - 1))];
  draw();
  $(".scroll .row.on")?.scrollIntoView({ block: "nearest" });
}

const refresh = () => { const m = openMod(); return m ? act("mod", m.name) : act(at); };

/** @param {string} id */
function askStop(id) {
  const p = data.ports?.find((x) => x.id === id);
  if (p) ask(`Остановить ${p.project}?`, `${p.container ? "Контейнер" : p.kind}, порт ${p.ports.join(", ")}${p.container ? "" : `, процесс ${p.pid}`}\n${p.command.slice(0, 200)}`, "Остановить", "danger", () => act("stop", p.id));
}

/** @param {string} where номер блока и шага: 0:1 */
function askStep(where) {
  const m = openMod(), [b = 0, i = 0] = where.split(":").map(Number);
  const s = m?.report?.blocks?.filter((x) => x.next)[b]?.next?.[i];
  if (m && s) ask(s.text || "Выполнить команду?", s.command, "Выполнить", "", () => act("step", m.name, String(b), String(i), s.command));
}

const accept = () => { const run = confirmed; close(); run?.(); };
const openHit = (n = search?.pos ?? 0) => { const h = hits()[n]; if (h) go(...h.go); };

// Перерисовка под нажатой кнопкой мыши подменила бы строку, и клик ушел бы не туда.
let held = false, late = false;
function redraw() {
  if (held) { late = true; return; }
  draw();
  drawHits();
}
const release = () => setTimeout(() => { held = false; if (late) { late = false; redraw(); } });

async function pull() {
  data = await (await fetch("/api/view")).json();
  document.documentElement.classList.toggle("mac", data.mac && !inMenu);
  redraw();
}

document.addEventListener("click", (e) => {
  if (!(e.target instanceof Element)) return;
  if (e.target.id === "over") return close();
  const t = e.target.closest("[data-act],[data-row],[data-go],[data-find],[data-refresh],[data-stop],[data-step],[data-hit],[data-yes],[data-close]");
  if (!(t instanceof HTMLElement)) return;
  const d = t.dataset;
  if (d.act) act(d.act, ...JSON.parse(d.args ?? "[]"));
  else if (d.row) { chosen[at] = d.row; blur(); draw(); }
  else if (d.go) go(d.go);
  else if (d.stop) askStop(d.stop);
  else if (d.step) askStep(d.step);
  else if (d.hit) openHit(Number(d.hit));
  else if ("find" in d) find();
  else if ("refresh" in d) refresh();
  else if ("yes" in d) accept();
  else close();
});
document.addEventListener("input", (e) => {
  if (!(e.target instanceof HTMLInputElement)) return;
  if (e.target.id === "query") { search = { query: e.target.value, pos: 0 }; drawHits(); }
  if (e.target.id === "filter") { filter = e.target.value; draw(); }
});
document.addEventListener("keydown", (e) => {
  if (inMenu) return;
  const command = data.mac ? e.metaKey : e.ctrlKey;
  /** @type {Record<string, (() => unknown) | undefined>} */
  const keys = command
    ? { KeyK: () => search ? close() : find(), KeyF: () => $("#filter")?.focus(), KeyR: refresh, Digit1: () => go("ports"), Digit2: () => go("servers") }
    : { ArrowUp: () => step(-1), ArrowDown: () => step(1), Escape: () => { close(); blur(); }, Enter: document.activeElement instanceof HTMLButtonElement ? undefined : confirmed ? accept : search ? () => openHit() : undefined };
  const run = keys[e.code];
  if (run) { e.preventDefault(); run(); }
});
addEventListener("pointerdown", () => { held = true; });
for (const name of ["pointerup", "pointercancel", "blur"]) addEventListener(name, release);
$("#bar")?.addEventListener("dblclick", () => act("zoom"));
setInterval(redraw, 5000);

window.tim = { pull, find, go, toast, result };
pull();
