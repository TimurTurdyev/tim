// Состояние окна и события. Данные приходят из Go целиком, страница помнит только, что выбрано и открыто.
import { age, ago, bytes, esc, icon, put, span } from "./html.js";
import * as views from "./views.js";

/** @import { Mod, Result, View } from "./types.js" */
/** @typedef {{ icon: string, title: string, note: string, go: [string, string?], run?: string, type?: string }} Hit */

const maxHits = 9;
const inMenu = location.search === "?menu";

/** @type {View} */
let data = { mac: false, ports: null, portsAt: 0, portsError: "", servers: null, serversKnown: false, mods: null,
  sites: null, sitesKnown: false, troubles: null, runs: null, commands: null,
  disk: { known: false, at: 0, took: 0, size: 0, free: 0, system: 0, groups: null, places: null, notes: null, without: null, busy: false, started: 0, step: { where: "", done: 0, total: 0 } },
  machine: { at: 0, disk: 0, diskFree: 0, memFree: 0 } };
const sections = [{ id: "now", title: "Сейчас", icon: "pulse" }, { id: "ports", title: "Порты", icon: "plug" },
  { id: "sites", title: "Сайты", icon: "globe" }, { id: "servers", title: "Серверы", icon: "server" }, { id: "disk", title: "Диск", icon: "disk" }];
let at = "now";
let filter = "";
/** @type {Record<string, string | undefined>} */
const chosen = {};
/** @type {{ query: string, pos: number } | null} */
let search = null;
/** @type {(() => void) | null} */
let confirmed = null;
let menuHeight = 0;
/** Итоги разборов: большие, поэтому берутся отдельно и только для открытого. @type {Record<string, { at: number, result?: Result }>} */
const results = {};

/** @param {string} q @returns {HTMLElement | null} */
const $ = (q) => document.querySelector(q);
/** @param {string} what @param {...string} args */
const act = (what, ...args) => fetch(`/api/do?${new URLSearchParams([["what", what], ...args.map((a) => ["arg", a])])}`, { method: "POST" });
const isList = () => sections.some((s) => s.id === at);
const openMod = () => data.mods?.find((m) => `mod:${m.name}` === at);

/** Группы списка с учетом фильтра. @returns {{ title: string, ids: string[], rows: string[] }[]} */
function groups() {
  const q = filter.toLowerCase(), on = chosen[at];
  /** @template {{ group: number }} T @param {string[]} titles @param {T[]} list @param {(x: T) => string} id @param {(x: T, on: boolean) => string} row */
  const split = (titles, list, id, row) => titles.map((title, i) => {
    const part = list.filter((x) => x.group === i);
    return { title, ids: part.map(id), rows: part.map((x) => row(x, id(x) === on)) };
  }).filter((g) => g.ids.length);
  if (at === "now") return split(views.troubleGroups, (data.troubles ?? []).filter((t) => `${t.title} ${t.text}`.toLowerCase().includes(q)), (t) => t.id, views.troubleRow);
  if (at === "sites") return split(views.siteGroups, (data.sites ?? []).filter((s) => s.name.toLowerCase().includes(q)), (s) => s.name, views.siteRow);
  if (at === "disk") {
    const list = data.disk.places ?? [], top = Math.max(...list.map((p) => p.size));
    return split((data.disk.groups ?? []).map((g) => `${g.title}, ${bytes(g.total)}`), list.filter((p) => `${p.name} ${p.show ?? ""}`.toLowerCase().includes(q)), (p) => p.id, (p, on) => views.placeRow(p, on, top));
  }
  return at === "ports"
    ? split(views.portGroups, (data.ports ?? []).filter((p) => views.portText(p).includes(q)), (p) => p.id, views.portRow)
    : split(views.serverGroups, (data.servers ?? []).filter((s) => s.name.toLowerCase().includes(q)), (s) => s.name, views.serverRow);
}

function draw() {
  if (inMenu) return drawMenu();
  const mod = openMod(), run = at.startsWith("run:");
  if (!mod && !run && !isList()) at = "now";
  const root = $("#app"), kind = mod || run ? "mod" : "list";
  if (root && root.dataset.kind !== kind) {
    root.dataset.kind = kind;
    root.innerHTML = `<nav></nav><main class="${kind}-view"><section><header></header><div class="cols"></div><div class="scroll"></div><footer></footer></section>${kind === "mod" ? "" : "<aside></aside>"}</main>`;
  }
  put($("nav"), views.nav(data, at, data.mac ? "\u2318K" : "Ctrl K"));
  if (mod) drawMod(mod);
  else if (run) drawRun(at.slice(4));
  else drawList();
}

/** @param {string} line */
function drawRun(line) {
  const r = data.runs?.find((x) => x.line === line), have = results[line];
  if (r?.at && have?.at !== r.at) {
    results[line] = { at: r.at, result: have?.result };
    fetch(`/api/run?${new URLSearchParams({ line })}`).then((x) => x.json()).then((result) => { results[line] = { at: r.at, result }; redraw(); });
  }
  const rep = have?.result?.report, v = rep?.verdict;
  put($("header"), `<h1 class="cut">${esc(line.replace(" --fast", ""))}</h1><span class="grow cut ${v?.level ?? ""}">${esc(v?.text)}</span>${r?.busy ? views.button("Остановить", "stop", "halt", [line]) : views.runButton("Повторить", line, "refresh")}`);
  put($(".cols"), "");
  put($(".scroll"), views.runPage(r, have?.result));
  put($("footer"), `<span>${r?.busy ? `выполняю, ${span((Date.now() - r.started) / 1000)}` : age(r?.at ?? 0)}</span>`);
}

/** @param {Mod} m */
function drawMod(m) {
  const v = m.report?.verdict;
  put($("header"), `<h1>${esc(m.report?.title || m.title)}</h1><span class="grow ${v?.level ?? ""}">${esc(v?.text)}</span>${views.button("Файл мода", "code", "source", [m.name])}`);
  put($(".scroll"), views.modPage(m));
  put($("footer"), foot(age(m.at)));
}

/** Чем разделы отличаются друг от друга. @returns {{ note: string, cols?: string, empty: string, card: string, hint: string, foot: string, error?: string, tool?: string }} */
function section() {
  const servers = data.servers ?? [], sites = data.sites ?? [], id = chosen[at];
  /** @param {{ busy: boolean, at: number }[]} list @param {string} none */
  const state = (list, none) => {
    const waiting = list.filter((x) => x.busy).length;
    return waiting ? `проверяю, осталось ${waiting}` : list.some((x) => x.at) ? `данные ${ago(views.oldest(list))}` : none;
  };
  if (at === "now") {
    const t = data.troubles?.find((x) => x.id === id), n = views.urgent(data).length, ready = data.machine.at && data.portsAt;
    const busy = [...servers, ...sites].some((x) => x.busy);
    return { note: n ? "" : ready ? "все спокойно" : "", cols: views.tiles(data), empty: ready ? "Все спокойно" : "Смотрю, что происходит...", card: t ? views.troubleCard(data, t) : "", hint: data.troubles?.length ? "Выбери строку слева" : "",
      foot: age(Math.min(data.machine.at, data.portsAt)), error: data.portsError,
      tool: busy ? "<button disabled>Проверяю...</button>" : views.button("Сайты и серверы", "refresh", "outside") };
  }
  if (at === "ports") {
    const p = data.ports?.find((x) => x.id === id), old = views.forgotten(data).length;
    return { note: old ? `забытых ${old}` : "забытых нет", empty: data.portsAt ? "Порты никто не слушает" : "Собираю порты...", card: p ? views.portCard(p) : "", hint: "Выбери порт слева", foot: age(data.portsAt), error: data.portsError };
  }
  if (at === "sites") {
    const s = sites.find((x) => x.name === id);
    return { note: `в порядке ${sites.filter((x) => x.group === 2).length} из ${sites.length}`, cols: sites.length ? "<i></i><i></i><span>ответ</span><span>сертификат</span><span>почта</span><span>домен</span>" : "",
      empty: data.sitesKnown ? 'Сайтов нет: добавь их в ~/.config/tim/config.toml - sites = ["example.com"]' : "Читаю конфиг...", card: s ? views.siteCard(s) : "", hint: sites.length ? "Выбери сайт слева" : "", foot: state(sites, "нажми, чтобы проверить") };
  }
  if (at === "disk") {
    const d = data.disk, p = d.places?.find((x) => x.id === id);
    return { note: d.size ? `свободно ${bytes(d.free)} из ${bytes(d.size)}` : "", cols: views.measuring(d), empty: !d.known ? "Читаю прошлый замер..." : d.busy ? "Первый замер идет несколько минут" : "Диск еще не меряли",
      card: p ? views.placeCard(p) : views.diskCard(d, data.mac), hint: "", foot: d.busy ? d.at ? `прошлый замер ${ago(d.at)}` : "замера еще нет" : d.at ? `замер ${ago(d.at)}` : "нажми, чтобы померить", error: d.error,
      tool: d.busy ? views.button("Остановить", "stop", "disk-stop") : views.button(d.at ? "Померить заново" : "Померить", "refresh", "disk") };
  }
  const s = servers.find((x) => x.name === id);
  return { note: `на связи ${servers.filter((x) => x.group < 3).length} из ${servers.length}`, cols: "<i></i><i></i><span>диск</span><span>память</span><span>нагрузка</span>",
    empty: data.serversKnown ? "Серверов нет: tim берет их из ~/.ssh/config" : "Читаю ~/.ssh/config...", card: s ? views.serverCard(s) : "", hint: "Выбери сервер слева", foot: state(servers, "нажми, чтобы опросить") };
}

function drawList() {
  const s = section(), cols = $(".cols"), title = sections.find((x) => x.id === at)?.title;
  put($("header"), `<h1>${title}</h1><span class="grow dim cut">${s.note}</span><input id="filter" placeholder="Фильтр" spellcheck="false" autocomplete="off">${s.tool ?? ""}`);
  if (cols) cols.className = `cols ${at === "now" ? "tiles" : at === "sites" ? "site" : at === "disk" ? "measuring" : "server"}`;
  put(cols, s.cols ?? "");
  put($(".scroll"), groups().map((g) => `<div class="head">${g.title}<i>${g.ids.length}</i></div>${g.rows.join("")}`).join("") || `<div class="empty">${esc(filter ? "Ничего не нашлось" : s.empty)}</div>`);
  put($("aside"), s.card || `<div class="empty">${s.hint}</div>`);
  put($("footer"), foot(s.foot, s.error));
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

/** Разборы по запросу: набранная команда, подходящие по имени или все для домена. @returns {Hit[]} */
function commandHits() {
  const query = (search?.query ?? "").trim().replace(/^tim\s+/, ""), [name = "", ...rest] = query.split(/\s+/), list = data.commands ?? [];
  /** @param {string} line @param {string} note @returns {Hit} */
  const run = (line, note) => ({ icon: "report", title: line, note, go: [""], run: line });
  if (/^[^\s/]+\.[a-z\u0430-\u044f]{2,}$/i.test(query)) return ["domain", "mail", "audit", "cert"].map((c) => run(c === "domain" ? `${c} ${query} --fast` : `${c} ${query}`, "разбор"));
  const exact = list.find((c) => c.name === name);
  if (exact) return rest.length || !exact.arg ? [run([name, ...rest].join(" "), exact.hint)] : [{ icon: "report", title: `${name} ${exact.arg}`, note: exact.hint, go: [""], type: `${name} ` }];
  if (rest.length || name.length < 2) return [];
  return list.filter((c) => c.name.startsWith(name) || c.hint.toLowerCase().includes(name.toLowerCase())).slice(0, 4)
    .map((c) => c.arg ? { icon: "report", title: `${c.name} ${c.arg}`, note: c.hint, go: [""], type: `${c.name} ` } : run(c.name, c.hint));
}

/** Без запроса сверху то, что требует внимания. @returns {Hit[]} */
function hits() {
  const words = (search?.query ?? "").toLowerCase().split(/\s+/).filter(Boolean);
  /** @param {string} t */
  const fits = (t) => words.every((w) => t.toLowerCase().includes(w));
  /** @type {Hit[]} */
  const urgent = words.length ? [] : views.urgent(data).slice(0, 5).map((t) => ({ icon: "pulse", title: t.title, note: t.text, go: ["now", t.id] }));
  /** @type {Hit[]} */
  const sites = (words.length ? data.sites ?? [] : []).filter((s) => fits(s.name)).map((s) => ({ icon: "globe", title: s.name, note: (views.siteGroups[s.group] ?? "").toLowerCase(), go: ["sites", s.name] }));
  /** @type {Hit[]} */
  const servers = (words.length ? data.servers ?? [] : []).filter((s) => fits(s.name))
    .map((s) => ({ icon: "server", title: s.name, note: (views.serverGroups[s.group] ?? "").toLowerCase(), go: ["servers", s.name] }));
  /** @type {Hit[]} */
  const ports = (words.length ? data.ports ?? [] : []).filter((p) => fits(views.portText(p))).sort((a, b) => Number(!a.why) - Number(!b.why))
    .map((p) => ({ icon: "plug", title: `${p.ports[0]}  ${p.project}`, note: p.why ? "забыт" : p.kind, go: ["ports", p.id] }));
  /** @type {Hit[]} */
  const places = [...sections.map((s) => /** @type {Hit} */ ({ icon: s.icon, title: s.title, note: "раздел", go: [s.id] })),
    ...(data.mods ?? []).map((m) => /** @type {Hit} */ ({ icon: m.icon, title: m.title, note: "мод", go: [`mod:${m.name}`] }))];
  const pages = places.filter((h) => fits(`${h.title} ${h.go[0]}`));
  return (words.length ? [...commandHits(), ...pages, ...sites, ...servers, ...ports] : [...urgent, ...pages]).slice(0, maxHits);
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
  popup('<div class="box"><input id="query" placeholder="Порт, сайт, сервер, мод или команда: mail example.com" spellcheck="false" autocomplete="off"><div class="hits"></div></div>');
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

const refresh = () => { const m = openMod(); return at.startsWith("run:") ? act("run", at.slice(4)) : m ? act("mod", m.name) : act(at); };

/** @param {string} id */
function askStop(id) {
  const p = data.ports?.find((x) => x.id === id);
  if (p) ask(`Остановить ${p.project}?`, `${p.container ? "Контейнер" : p.kind}, порт ${p.ports.join(", ")}${p.container ? "" : `, процесс ${p.pid}`}${p.neighbour ? `\nНа этом порту останется ${p.neighbour}` : ""}\n${p.command.slice(0, 200)}`, "Остановить", "danger", () => act("stop", p.id));
}

/** @param {string} where номер блока и шага: 0:1 */
function askStep(where) {
  const m = openMod(), [b = 0, i = 0] = where.split(":").map(Number);
  const s = m?.report?.blocks?.filter((x) => x.next)[b]?.next?.[i];
  if (m && s) ask(s.text || "Выполнить команду?", s.command, "Выполнить", "", () => act("step", m.name, String(b), String(i), s.command));
}

const accept = () => { const run = confirmed; close(); run?.(); };
const openHit = (n = search?.pos ?? 0) => { const h = hits()[n]; if (!h) return;
  const input = /** @type {HTMLInputElement | null} */ ($("#query"));
  if (h.type && input) { input.value = h.type; search = { query: h.type, pos: 0 }; input.focus(); return drawHits(); }
  if (h.run) { close(); return act("run", h.run); }
  go(...h.go);
};
/** @param {string} line */
const askRun = (line) => ask("Выполнить команду?", `tim ${line}\nОна может что-то изменить на этой машине или на сервере.`, "Выполнить", "danger", () => act("run", line, "sure"));
/** Раздел, о котором Go только что сообщил: сначала данные, потом переход. @param {string} section */
const open = async (section) => { await pull(); go(section); };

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
  const t = e.target.closest("[data-run],[data-act],[data-row],[data-go],[data-find],[data-refresh],[data-stop],[data-step],[data-hit],[data-yes],[data-close]");
  if (!(t instanceof HTMLElement)) return;
  const d = t.dataset;
  if (d.run) act("run", d.run);
  else if (d.act) act(d.act, ...JSON.parse(d.args ?? "[]"));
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
    ? { KeyK: () => search ? close() : find(), KeyF: () => $("#filter")?.focus(), KeyR: refresh, ...Object.fromEntries(sections.map((s, i) => [`Digit${i + 1}`, () => go(s.id)])) }
    : { ArrowUp: () => step(-1), ArrowDown: () => step(1), Escape: () => { close(); blur(); }, Enter: document.activeElement instanceof HTMLButtonElement ? undefined : confirmed ? accept : search ? () => openHit() : undefined };
  const run = keys[e.code];
  if (run) { e.preventDefault(); run(); }
});
addEventListener("pointerdown", () => { held = true; });
for (const name of ["pointerup", "pointercancel", "blur"]) addEventListener(name, release);
$("#bar")?.addEventListener("dblclick", () => act("zoom"));
setInterval(redraw, 5000);
setInterval(() => { if (at === "disk" && data.disk.busy || data.runs?.some((r) => r.busy && at === `run:${r.line}`)) redraw(); }, 1000);

window.tim = { pull, open, askRun, find, go, toast, result };
pull();
