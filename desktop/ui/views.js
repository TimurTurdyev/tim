// Разделы окна: данные на входе, разметка на выходе. Состояния здесь нет.
import { ago, bytes, count, esc, icon, span } from "./html.js";

/** @import { Block, Cell, Column, Disk, Finding, Mod, Place, Port, Result, Run, Server, Site, Trouble, View } from "./types.js" */

export const portGroups = ["Забытые", "Проекты и программы", "Контейнеры", "Службы системы"];
export const serverGroups = ["Беда", "Есть замечания", "В порядке", "Не отвечают", "Еще не опрошены"];
export const siteGroups = ["Беда", "Есть замечания", "В порядке", "Еще не проверены"];
export const troubleGroups = ["Требует внимания", "Замечания", "Скрытые"];
const siteCols = ["сайт", "сертификат", "почта", "домен"];
const siteLamps = ["bad", "warn", "ok", "skip"];
const serverLamps = ["bad", "warn", "ok", "skip", "skip"];
const severity = ["bad", "warn", "info", "ok", "skip"];

/** @param {View} v */
export const forgotten = (v) => (v.ports ?? []).filter((p) => p.group === 0);
/** @param {View} v */
export const troubled = (v) => (v.servers ?? []).filter((s) => s.group === 0);
/** @param {View} v */
export const urgent = (v) => (v.troubles ?? []).filter((t) => t.group === 0);
/** Самая давняя проверка: по ней видно, насколько можно верить списку. @param {{ at: number }[] | null} list */
export const oldest = (list) => Math.min(...(list ?? []).filter((x) => x.at).map((x) => x.at));

/** @param {Port} p */
export const portText = (p) => `${p.project} ${p.kind} ${p.ports.join(" ")} ${p.agent ?? ""} ${p.command}`.toLowerCase();

/** @param {string} label @param {string} ic @param {string} what @param {(string | number)[]} args @param {string} cls */
export const button = (label, ic, what, args = [], cls = "") =>
  `<button class="${cls}" data-act="${what}" data-args="${esc(JSON.stringify(args.map(String)))}">${ic && icon(ic)}${esc(label)}</button>`;

/** Кнопка разбора: команда tim выполняется, отчет открывается в окне. @param {string} label @param {string} line */
export const runButton = (label, line, ic = "report") => `<button data-run="${esc(line)}" title="tim ${esc(line)}">${icon(ic)}${esc(label)}</button>`;

/** Команда tim из подсказки. С местом, которое надо заполнить самому (<алиас>), кнопкой не станет. @param {string | undefined} text */
export function commandIn(text) {
  const m = /(?:^|[\s:-])tim ((?:[a-z][a-z0-9-]*)(?: [^\s\u0400-\u04ff;,()<>|&$`"']+)*)( <)?/.exec(text ?? "");
  return m && !m[2] ? m[1] ?? "" : "";
}

/** @param {[string, unknown, string?][]} list */
const facts = (list) => `<dl class="sel">${list.map(([k, v, c]) => `<dt>${esc(k)}</dt><dd class="${c ?? ""}">${esc(v)}</dd>`).join("")}</dl>`;

/** @param {Finding[]} list */
const findings = (list) => `<div class="sel">${list.map((f) => `<div class="finding"><i class="dot ${f.level ?? "info"}"></i><div>${esc(f.area ? `${f.area}: ${f.text}` : f.text)}${
  f.why ? `<div class="dim">${esc(f.why)}</div>` : ""}${f.fix ? `<div class="info">${esc(f.fix)}</div>` : ""}${commandIn(f.fix) ? runButton(`tim ${commandIn(f.fix)}`, commandIn(f.fix)) : ""}</div></div>`).join("")}</div>`;

/** @param {View} v @param {string} at @param {string} key */
export function nav(v, at, key) {
  /** @param {string} id @param {string} title @param {string} ic @param {string} tail */
  const link = (id, title, ic, tail) => `<a data-go="${esc(id)}" class="${at === id ? "on" : ""}">${icon(ic)}<span class="cut">${esc(title)}</span>${tail}</a>`;
  /** @param {number} n @param {string} cls */
  const badge = (n, cls) => n ? `<b class="${cls}">${n}</b>` : "";
  /** @param {Mod} m */
  const lamp = (m) => {
    const l = m.error ? "bad" : m.report?.verdict?.level;
    return l === "warn" || l === "bad" ? `<i class="dot ${l}"></i>` : "";
  };
  return `<a class="find" data-find>${icon("search")}<span>Найти</span><small>${key}</small></a>` +
    link("now", "Сейчас", "pulse", badge(urgent(v).length, urgent(v).some((t) => t.level === "bad") ? "bad" : "warn")) +
    link("ports", "Порты", "plug", badge(forgotten(v).length, "warn")) + link("sites", "Сайты", "globe", badge((v.sites ?? []).filter((s) => s.group === 0).length, "bad")) +
    link("servers", "Серверы", "server", badge(troubled(v).length, "bad")) + link("disk", "Диск", "disk", v.disk.busy ? '<i class="dot info pulse"></i>' : "") +
    ((v.runs ?? []).length ? `<p>Разборы</p>${(v.runs ?? []).slice(0, 5).map((r) => link(`run:${r.line}`, r.line.replace(" --fast", ""), "report", r.busy ? '<i class="dot info pulse"></i>' : r.error ? '<i class="dot warn"></i>' : "")).join("")}` : "") +
    `<p>Моды</p>${(v.mods ?? []).map((m) => link(`mod:${m.name}`, m.title, m.icon, lamp(m))).join("")}` +
    `<a class="end" data-act="mods" data-args="[]">${icon("folder")}<span>Папка модов</span></a>`;
}

/** @param {View} v */
export function tiles(v) {
  const m = v.machine, sites = v.sites ?? [], servers = v.servers ?? [], old = forgotten(v).length;
  /** @param {string} title @param {string} main @param {string} note @param {string} to */
  const tile = (title, main, note, to) => `<div class="tile" ${`data-go="${to}"`}><span class="dim">${title}</span><b>${main}</b><span class="dim cut">${note}</span></div>`;
  /** @param {{ group: number, at: number }[]} list */
  const fine = (list) => `${list.filter((x) => x.group === 2).length} из ${list.length}`;
  /** @param {{ group: number, at: number, busy: boolean }[]} list @param {string} none */
  const when = (list, none) => list.some((x) => x.busy) ? "проверяю..." : list.some((x) => x.at) ? `в порядке, ${span((Date.now() - oldest(list)) / 1000)}` : none;
  return tile(v.mac ? "Mac" : "Компьютер", m.at ? `${bytes(m.diskFree)}` : "...", m.at ? "диск, свободно" : "", "disk") +
    tile("Порты", v.portsAt ? String(v.ports?.length ?? 0) : "...", old ? `забытых ${old}` : "забытых нет", "ports") +
    tile("Сайты", sites.length ? fine(sites) : "-", sites.length ? when(sites, "не проверены") : "нет в конфиге", "sites") +
    tile("Серверы", servers.length ? fine(servers) : "-", servers.length ? when(servers, "не опрошены") : "нет в ssh config", "servers");
}

/** @param {Trouble} t @param {boolean} on */
export const troubleRow = (t, on) => `<div class="row trouble ${on ? "on" : ""} ${t.group === 2 ? "down" : ""}" data-row="${esc(t.id)}"><i class="dot ${
  t.level}"></i><span class="cut">${esc(t.title)}</span><span class="dim cut">${esc(t.text)}</span></div>`;

/** Карточка беды - это карточка того, с кем она случилась. @param {View} v @param {Trouble} t */
export function troubleCard(v, t) {
  const port = v.ports?.find((x) => x.id === t.ref), site = v.sites?.find((x) => x.name === t.ref), server = v.servers?.find((x) => x.name === t.ref);
  const body = t.from === "ports" && port ? portCard(port) : t.from === "sites" && site ? siteCard(site) : t.from === "servers" && server ? serverCard(server)
    : `<div><h1 class="sel">${esc(t.title)}</h1><div class="${t.level} sel">${esc(t.text)}</div></div>` + (t.why ? `<div class="sel wrap">${esc(t.why)}</div>` : "") +
      (t.fix ? `<div class="info sel wrap">${esc(t.fix)}</div>` : "") + (t.command ? runButton("Разобрать", t.command.replace(/^tim /, "")) + `<div class="mono sel">${esc(t.command)}</div>` : "") +
      (t.from === "mod" ? `<button data-go="mod:${esc(t.ref)}">${icon("mod")}Открыть отчет</button>` : "");
  return body + (t.group === 2 ? button("Больше не скрывать", "", "unmute", [t.id]) + '<div class="dim small">Скрыто, пока не изменится</div>'
    : button("Скрыть, пока не изменится", "hide", "mute", [t.id], "quiet"));
}

/** @param {Site} s @param {boolean} on */
export const siteRow = (s, on) => `<div class="row site ${on ? "on" : ""} ${s.group === 3 ? "down" : ""} ${s.busy ? "busy" : ""}" data-row="${esc(s.name)}"><i class="dot ${siteLamps[s.group]}"></i><span class="cut">${
  esc(s.name)}</span>${siteCols.map((name) => {
  const c = s.checks?.find((x) => x.name === name);
  return `<span class="cut ${c?.level === "bad" || c?.level === "warn" ? c.level : "dim"}">${esc(!c || c.level === "skip" ? "-" : c.text)}</span>`;
}).join("")}</div>`;

/** @param {Site} s */
export function siteCard(s) {
  const list = [...s.checks ?? []].filter((c) => c.level === "bad" || c.level === "warn").sort((a, b) => severity.indexOf(a.level) - severity.indexOf(b.level));
  return `<h1 class="sel">${esc(s.name)}</h1>` + (s.at ? facts([...(s.checks ?? []).filter((c) => c.level !== "skip").map((c) => /** @type {[string, string, string]} */ ([c.name, c.text, c.level === "ok" ? "" : c.level])),
    ["проверен", ago(s.at)]]) : '<div class="dim">Этот сайт еще не проверяли</div>') +
    findings(list.map((c) => ({ area: c.name, level: c.level, text: c.why || c.text, fix: c.fix }))) +
    `<div class="stack">${s.busy ? '<button disabled>Проверяю...</button>' : button("Проверить сейчас", "refresh", "sites", [s.name])}${button("Открыть в браузере", "globe", "site", [s.name])}${
      runButton("Разобрать домен", `domain ${s.name} --fast`)}${runButton("Почта", `mail ${s.name}`)}${runButton("Аудит", `audit ${s.name}`)}${runButton("Сертификат", `cert ${s.name}`)}</div>`;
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
    (p.neighbour ? `<div class="warn sel wrap">Этот же порт слушает ${esc(p.neighbour)}. Остановка его не тронет.</div>` : "") +
    `<div class="stack">${button("Открыть в браузере", "globe", "browse", [p.ports[0] ?? 0])}${p.dir ? button("Показать папку", "folder", "folder", [p.id]) : ""}${
      p.command ? button("Скопировать команду", "copy", "copy", [p.command]) : ""}${
      p.engine ? '<div class="dim small">Это сам движок контейнеров: его остановка погасила бы все сразу.</div>'
        : `<button class="danger" data-stop="${esc(p.id)}">${icon("stop")}Остановить...</button>`}</div><div class="mono sel">${esc(p.command)}</div>`;
}

/** @param {Place} p @param {boolean} on @param {number} top самое большое место */
export const placeRow = (p, on, top) => `<div class="row place ${on ? "on" : ""}" data-row="${esc(p.id)}"><span class="cut">${esc(p.name)}</span><span class="dim cut">${
  esc(p.show)}</span><div class="meter"><u class="info"><i style="width:${Math.round(p.size / Math.max(top, 1) * 100)}%"></i></u></div><span class="right">${bytes(p.size)}</span></div>`;

/** @param {Place} p */
export function placeCard(p) {
  return `<div><h1 class="sel wrap">${esc(p.name)}</h1>${p.show ? `<div class="mono sel">${esc(p.show)}</div>` : ""}</div>` +
    facts([["размер", bytes(p.size)], ...(p.touched ? [/** @type {[string, string]} */ (["менялось", ago(p.touched)])] : [])]) +
    (p.warn ? `<div class="warn sel wrap">${esc(p.warn)}</div>` : "") + (p.hint ? `<div class="info sel wrap">${esc(p.hint)}</div>` : "") +
    `<div class="stack">${p.show ? button("Показать папку", "folder", "place", [p.id]) + button("Скопировать путь", "copy", "copy", [p.show]) : ""}${
      p.command ? button("Скопировать команду", "terminal", "copy", [p.command]) : ""}</div>` +
    (p.items?.length ? `<div class="items sel">${p.items.slice(0, 20).map((x) => `<span>${esc(x.name)}${x.note ? `<div class="dim small">${esc(x.note)}</div>` : ""}</span><span class="dim right">${bytes(x.size)}</span>`).join("")}</div>${p.items.length > 20 ? `<div class="dim">и еще ${p.items.length - 20}</div>` : ""}` : "");
}

/** Ход замера. Папки разного веса, поэтому счет папок и время, а не проценты. @param {Disk} d */
export function measuring(d) {
  if (!d.busy) return "";
  const s = d.step, gone = span((Date.now() - d.started) / 1000);
  return `<div class="cut">${s.total && s.done === s.total ? "Свожу итог" : s.total ? `${s.where === "~" ? "Домашняя папка" : esc(s.where)}: ${s.done} из ${s.total}` : "Начинаю замер"}</div><div class="meter wide"><u class="info"><i class="pulse" style="width:${
    s.total ? Math.round(s.done / s.total * 100) : 0}%"></i></u></div><div class="dim right">идет ${gone}${d.took ? `, прошлый занял ${span(d.took)}` : ""}</div>`;
}

/** Правая часть, пока место не выбрано. @param {Disk} d @param {boolean} mac */
export function diskCard(d, mac) {
  // Свои папки важнее служебных из Library, которых всегда десятки.
  const inside = (/** @type {string} */ x) => Number(x.startsWith("~/Library/")), without = [...d.without ?? []].sort((a, b) => inside(a) - inside(b)), shown = 6;
  return (d.size ? facts([["свободно", `${bytes(d.free)} из ${bytes(d.size)}`], ...(d.system ? [/** @type {[string, string]} */ (["система", bytes(d.system)])] : [])]) : "") +
    (without.length ? `<div class="warn sel">Без прав не прочитано, в размерах этого нет:<div class="mono">${without.slice(0, shown).map(esc).join("<br>")}${without.length > shown ? `<br>и еще ${without.length - shown}` : ""}</div></div>${
      mac ? button("Дать доступ к диску", "disk", "access") + '<div class="dim small">Включи tim в списке, выйди из него и открой снова.</div>' : ""}` : "") +
    (d.notes ?? []).map((n) => `<div class="warn sel wrap">${esc(n)}</div>`).join("") +
    `<div class="dim">Окно само ничего не удаляет. Убрать лишнее в Корзину: tim disk.</div>${button("Скопировать tim disk", "terminal", "copy", ["tim disk"])}` +
    (mac && !d.at ? '<div class="dim small">Во время замера macOS спросит доступ к папкам: без него их размер не узнать.</div>' : "");
}

/** @param {Server} s */
export function serverCard(s) {
  const list = [...s.findings ?? []].sort((a, b) => severity.indexOf(a.level ?? "info") - severity.indexOf(b.level ?? "info"));
  return `<h1 class="sel">${esc(s.name)}</h1>` + (s.error ? `<div class="warn sel">Не ответил: ${esc(s.error)}${s.at ? ". Ниже прошлые данные" : ""}</div>` : "") +
    (s.news?.length ? `<div class="warn sel">Новое: ${esc(s.news.join(", "))}</div>` : "") +
    (s.at ? facts([["система", s.os], ["работает", span(s.uptime)], ["память", `${bytes(s.memUsed)} из ${bytes(s.memTotal)}`],
      ["нагрузка", s.loads.map((l) => l.toFixed(2)).join("  ")], ...(s.disks ?? []).map((d) => /** @type {[string, string]} */ ([d.mount, `${bytes(d.used)} из ${bytes(d.size)}`])),
      ["снято", ago(s.at)]]) : s.error ? "" : '<div class="dim">Этот сервер еще не опрашивали</div>') +
    `<div class="stack">${runButton("Кто ломится", `server ${s.name} --attacks`)}${button("Скопировать ssh", "terminal", "copy", [`tim ssh ${s.name}`])}</div>` + findings(list);
}

/** @param {any} f */
function fact(f) {
  const tone = f.level === "info" ? "dim" : f.level === "skip" ? "" : f.level ?? "";
  // "~" в конце - значение обрезано, копировать обрезок нельзя.
  const copy = f.value.endsWith("~") ? "" : `<button class="copy" title="Скопировать" data-act="copy" data-args="${esc(JSON.stringify([f.value]))}">${icon("copy")}</button>`;
  return `<dt>${esc(f.key)}</dt><dd class="${tone}">${esc(f.value)}${copy}</dd>`;
}

/** @param {Block} b @param {number} next номер блока next среди таких же @param {boolean} mod шаги мода выполняются через оболочку, у разбора - только команды tim */
function block(b, next, mod) {
  if (b.heading !== undefined) return `<h2>${esc(b.heading)}</h2>`;
  if (b.note !== undefined) return `<div class="dim small sel">${esc(b.note)}</div>`;
  if (b.facts) return `<dl class="sel">${b.facts.map(fact).join("")}</dl>`;
  if (b.findings) return findings(b.findings);
  if (b.next) return `<div class="steps">${b.next.map((s, i) => commandIn(s.command) === s.command.replace(/^tim /, "") ? runButton(s.text || s.command, commandIn(s.command)) : !mod ? button(s.text || s.command, "copy", "copy", [s.command]) : `<button data-step="${next}:${i}" title="${esc(s.command)}">${esc(s.text || s.command)}</button>`).join("")}</div>`;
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
    const shown = typeof raw !== "number" ? raw : raw === 0 ? "" : c.kind === "bytes" ? bytes(raw) : c.kind === "duration" ? span(raw) : raw;
    return `<span class="cut ${text(c) ? "" : "right"} ${mark?.level ?? (c.style === "muted" ? "dim" : "")} ${c.style === "key" ? "key" : ""}">${esc(shown)}</span>`;
  };
  return `<div class="table sel">${line(cols.map((c) => `<span class="cut ${text(c) ? "" : "right"}">${esc(c.title)}</span>`))}${
    rows.map((r) => line(cols.map((c, i) => cell(r[i], c)))).join("")}</div>`;
}

/** @param {import("./types.js").Report | undefined} report @param {boolean} mod */
function page(report, mod) {
  let next = -1;
  return (report?.blocks ?? []).map((b) => block(b, b.next ? ++next : next, mod)).join("");
}

/** @param {Run | undefined} r @param {Result | undefined} result */
export function runPage(r, result) {
  const body = result?.report ? page(result.report, false) : result?.text ? `<pre class="out sel">${esc(result.text)}</pre>` : "";
  return `<div class="mod">${r?.error ? `<div class="fail"><b class="bad">${body ? "Не вышло, ниже прошлый результат" : "Не вышло"}</b><div class="mono sel">${esc(r.error)}</div></div>` : ""}${
    body || (r?.error ? "" : !r || r.busy ? '<div class="dim">Собираю данные...</div>' : '<div class="dim">Готово, команда ничего не напечатала</div>')}</div>`;
}

/** @param {Mod} m */
export function modPage(m) {
  const blocks = page(m.report, true);
  return `<div class="mod">${m.error ? `<div class="fail"><b class="bad">${m.report ? "Мод сломался, ниже прошлые данные" : "Мод не сработал"}</b><div class="mono sel">${esc(m.error)}</div></div>` : ""}${
    blocks || (m.error ? "" : m.report ? '<div class="dim">Отчет пустой</div>' : '<div class="dim">Собираю данные...</div>')}</div>`;
}

/** @param {View} v */
export function trayMenu(v) {
  const list = urgent(v), notes = (v.troubles ?? []).filter((t) => t.group === 1).length, shown = 9;
  /** @param {string[]} args */
  const to = (...args) => `data-act="show" data-args="${esc(JSON.stringify(args))}"`;
  return (list.length ? `<div class="head">${troubleGroups[0]}<i>${list.length}</i></div>` : '<div class="row"><i class="dot ok"></i><span>Все спокойно</span></div>') +
    list.slice(0, shown).map((t) => `<div class="row" ${to("now", t.id)}><i class="dot ${t.level}"></i><span class="cut">${esc(t.title)}</span><span class="dim cut">${esc(t.text)}</span></div>`).join("") +
    (list.length > shown ? `<div class="row" ${to("now")}><i></i><span class="dim">и еще ${list.length - shown}</span></div>` : "") +
    (notes ? `<div class="row" ${to("now")}><i></i><span class="dim">${count(notes, "замечание", "замечания", "замечаний")}</span></div>` : "") +
    `<hr><div class="row" data-act="open" data-args="[]"><span>Открыть tim</span><i></i><span class="dim">${v.mac ? "\u2303\u2325T" : "Ctrl Alt T"}</span></div><div class="row" data-act="quit" data-args="[]"><span>Выйти</span></div>`;
}
