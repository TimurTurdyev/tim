// Разделы окна: данные на входе, разметка на выходе. Состояния здесь нет.
import { bytes, esc, icon, span } from "./html.js";

/** @import { Block, Cell, Column, Finding, Mod, Port, Server, View } from "./types.js" */

export const portGroups = ["Забытые", "Проекты и программы", "Контейнеры", "Службы системы"];
export const serverGroups = ["Беда", "Есть замечания", "В порядке", "Не отвечают", "Еще не опрошены"];
const serverLamps = ["bad", "warn", "ok", "skip", "skip"];
const severity = ["bad", "warn", "info", "ok", "skip"];

/** @param {View} v */
export const forgotten = (v) => (v.ports ?? []).filter((p) => p.group === 0);
/** @param {View} v */
export const troubled = (v) => (v.servers ?? []).filter((s) => s.group === 0);

/** @param {Port} p */
export const portText = (p) => `${p.project} ${p.kind} ${p.ports.join(" ")} ${p.agent ?? ""} ${p.command}`.toLowerCase();

/** @param {string} label @param {string} ic @param {string} what @param {(string | number)[]} args @param {string} cls */
export const button = (label, ic, what, args = [], cls = "") =>
  `<button class="${cls}" data-act="${what}" data-args="${esc(JSON.stringify(args.map(String)))}">${ic && icon(ic)}${esc(label)}</button>`;

/** @param {[string, unknown, string?][]} list */
const facts = (list) => `<dl class="sel">${list.map(([k, v, c]) => `<dt>${esc(k)}</dt><dd class="${c ?? ""}">${esc(v)}</dd>`).join("")}</dl>`;

/** @param {Finding[]} list */
const findings = (list) => `<div class="sel">${list.map((f) => `<div class="finding"><i class="dot ${f.level ?? "info"}"></i><div>${esc(f.area ? `${f.area}: ${f.text}` : f.text)}${
  f.why ? `<div class="dim">${esc(f.why)}</div>` : ""}${f.fix ? `<div class="info">${esc(f.fix)}</div>` : ""}</div></div>`).join("")}</div>`;

/** @param {View} v @param {string} at @param {string} key */
export function nav(v, at, key) {
  /** @param {string} id @param {string} title @param {string} ic @param {string} tail */
  const link = (id, title, ic, tail) => `<a data-go="${esc(id)}" class="${at === id ? "on" : ""}">${icon(ic)}<span class="cut">${esc(title)}</span>${tail}</a>`;
  /** @param {number} n @param {string} cls */
  const count = (n, cls) => n ? `<b class="${cls}">${n}</b>` : "";
  /** @param {Mod} m */
  const lamp = (m) => {
    const l = m.error ? "bad" : m.report?.verdict?.level;
    return l === "warn" || l === "bad" ? `<i class="dot ${l}"></i>` : "";
  };
  return `<a class="find" data-find>${icon("search")}<span>Найти</span><small>${key}</small></a>` +
    link("ports", "Порты", "plug", count(forgotten(v).length, "warn")) + link("servers", "Серверы", "server", count(troubled(v).length, "bad")) +
    `<p>Моды</p>${(v.mods ?? []).map((m) => link(`mod:${m.name}`, m.title, m.icon, lamp(m))).join("")}` +
    `<a class="end" data-act="mods" data-args="[]">${icon("folder")}<span>Папка модов</span></a>`;
}

/** @param {Port} p @param {boolean} on */
export const portRow = (p, on) => `<div class="row port ${on ? "on" : ""}" data-row="${esc(p.id)}"><b class="${p.why ? "warn" : ""}">${p.ports[0]}</b><span class="cut">${
  esc(p.project)}</span><span class="dim cut">${esc(p.container || p.engine ? "" : p.kind)}</span><span class="dim cut">${esc(p.agent)}</span><span class="dim right">${span(p.uptime)}</span></div>`;

/** @param {number} v @param {number} warn @param {number} bad */
const meter = (v, warn, bad) => `<div class="meter"><u class="${v >= bad ? "bad" : v >= warn ? "warn" : "info"}">${
  v < 0 ? "" : `<i style="width:${Math.min(v, 100)}%"></i>`}</u><span class="dim right">${v < 0 ? "-" : `${v}%`}</span></div>`;

/** @param {Server} s @param {boolean} on */
export const serverRow = (s, on) => `<div class="row server ${on ? "on" : ""} ${s.group >= 3 ? "down" : ""} ${s.busy ? "busy" : ""}" data-row="${esc(s.name)}"><i class="dot ${
  serverLamps[s.group]}"></i><span class="cut">${esc(s.name)}</span>${meter(s.disk, 80, 92)}${meter(s.memory, 85, 95)}${meter(s.load, 80, 150)}</div>`;

/** @param {Port} p */
export function portCard(p) {
  const what = p.container ? "контейнер" : p.engine ? "движок контейнеров" : p.agent ? p.agent : "не агент";
  return `<div><h1 class="sel">${esc(p.project)}</h1>${p.why ? `<div class="warn">Похоже, забыт: ${esc(p.why)}</div>` : ""}</div>` +
    facts([[p.ports.length > 1 ? "порты" : "порт", p.ports.join(", ")], ["что", p.image ?? p.kind], ["работает", span(p.uptime)],
      ["память", bytes(p.memory)], ["процесс", p.pid || "чужой"], ["поднял", what], ...(p.network ? [/** @type {[string, string, string]} */ (["виден", "всем в этой сети", "warn"])] : [])]) +
    (p.agentTitle ? `<div class="dim clamp">${esc(p.agentTitle)}</div>` : "") +
    `<div class="stack">${button("Открыть в браузере", "globe", "browse", [p.ports[0] ?? 0])}${p.dir ? button("Показать папку", "folder", "folder", [p.id]) : ""}${
      p.command ? button("Скопировать команду", "copy", "copy", [p.command]) : ""}${
      p.engine ? '<div class="dim small">Это сам движок контейнеров: его остановка погасила бы все сразу.</div>'
        : `<button class="danger" data-stop="${esc(p.id)}">${icon("stop")}Остановить...</button>`}</div><div class="mono sel">${esc(p.command)}</div>`;
}

/** @param {Server} s */
export function serverCard(s) {
  const list = [...s.findings ?? []].sort((a, b) => severity.indexOf(a.level ?? "info") - severity.indexOf(b.level ?? "info"));
  return `<h1 class="sel">${esc(s.name)}</h1>` + (s.error ? `<div class="warn sel">Не ответил: ${esc(s.error)}${s.at ? ". Ниже прошлые данные" : ""}</div>` : "") +
    (s.at ? facts([["система", s.os], ["работает", span(s.uptime)], ["память", `${bytes(s.memUsed)} из ${bytes(s.memTotal)}`],
      ["нагрузка", s.loads.map((l) => l.toFixed(2)).join("  ")], ...(s.disks ?? []).map((d) => /** @type {[string, string]} */ ([d.mount, `${bytes(d.used)} из ${bytes(d.size)}`])),
      ["снято", `${span((Date.now() - s.at) / 1000)} назад`]]) : s.error ? "" : '<div class="dim">Этот сервер еще не опрашивали</div>') +
    button("Скопировать ssh", "terminal", "copy", [`tim ssh ${s.name}`]) + findings(list);
}

/** @param {Block} b @param {number} next номер блока next среди таких же */
function block(b, next) {
  if (b.heading !== undefined) return `<h2>${esc(b.heading)}</h2>`;
  if (b.note !== undefined) return `<div class="dim small sel">${esc(b.note)}</div>`;
  if (b.facts) return facts(b.facts.map((f) => [f.key, f.value, f.level === "info" ? "dim" : f.level]));
  if (b.findings) return findings(b.findings);
  if (b.next) return `<div class="steps">${b.next.map((s, i) => `<button data-step="${next}:${i}" title="${esc(s.command)}">${esc(s.text || s.command)}</button>`).join("")}</div>`;
  return b.table ? table(b.table.columns, b.table.rows ?? []) : "";
}

/** @param {Column[]} cols @param {Cell[][]} rows */
function table(cols, rows) {
  /** @param {Column} c */
  const text = (c) => (c.kind ?? "text") === "text";
  // Лишнюю ширину берет только первая колонка: остальные не ездят при обновлении и растягивании окна.
  const grid = cols.map((c, i) => i === 0 ? "minmax(0,1fr)" : text(c) ? "170px" : "90px").join(" ");
  /** @param {string[]} cells */
  const line = (cells) => `<div style="grid-template-columns:${grid}">${cells.join("")}</div>`;
  /** @param {Cell | undefined} v @param {Column} c */
  const cell = (v, c) => {
    const mark = v !== null && typeof v === "object" ? v : undefined;
    const raw = mark ? mark.text : v;
    const shown = typeof raw !== "number" ? raw : c.kind === "bytes" ? bytes(raw) : c.kind === "duration" ? span(raw) : raw;
    return `<span class="cut ${text(c) ? "" : "right"} ${mark?.level ?? (c.style === "muted" ? "dim" : "")} ${c.style === "key" ? "key" : ""}">${esc(shown)}</span>`;
  };
  return `<div class="table sel">${line(cols.map((c) => `<span class="cut ${text(c) ? "" : "right"}">${esc(c.title)}</span>`))}${
    rows.map((r) => line(cols.map((c, i) => cell(r[i], c)))).join("")}</div>`;
}

/** @param {Mod} m */
export function modPage(m) {
  let next = -1;
  const blocks = (m.report?.blocks ?? []).map((b) => block(b, b.next ? ++next : next)).join("");
  return `<div class="mod">${m.error ? `<div class="fail"><b class="bad">${m.report ? "Мод сломался, ниже прошлые данные" : "Мод не сработал"}</b><div class="mono sel">${esc(m.error)}</div></div>` : ""}${
    blocks || (m.error ? "" : m.report ? '<div class="dim">Отчет пустой</div>' : '<div class="dim">Собираю данные...</div>')}</div>`;
}

/** @param {View} v */
export function trayMenu(v) {
  const bad = troubled(v), old = forgotten(v);
  /** @param {string} title @param {number} n */
  const head = (title, n) => `<div class="head">${title}<i>${n}</i></div>`;
  /** @param {string[]} args */
  const to = (...args) => `data-act="show" data-args="${esc(JSON.stringify(args))}"`;
  return (bad.length || old.length ? "" : '<div class="row"><i class="dot ok"></i><span>Все спокойно</span></div>') +
    (bad.length ? head("Серверы с бедой", bad.length) + bad.slice(0, 5).map((s) => `<div class="row" ${to("servers", s.name)}><i class="dot bad"></i><span class="cut">${esc(s.name)}</span></div>`).join("") : "") +
    (old.length ? head("Забытые процессы", old.length) + old.slice(0, 6).map((p) => `<div class="row" ${to("ports", p.id)}><b class="warn">${p.ports[0]}</b><span class="cut">${esc(p.project)}</span><span class="dim">${span(p.uptime)}</span></div>`).join("") : "") +
    `<hr><div class="row" data-act="open" data-args="[]"><span>Открыть tim</span><i></i><span class="dim">${v.mac ? "\u2303\u2325T" : "Ctrl Alt T"}</span></div><div class="row" data-act="quit" data-args="[]"><span>Выйти</span></div>`;
}
