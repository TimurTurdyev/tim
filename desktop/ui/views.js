// Разделы окна: данные на входе, разметка на выходе. Состояния здесь нет.
import { ago, bytes, count, esc, icon, span } from "./html.js";
import * as reports from "./reports.js";

/** @import { Block, Cell, Column, Disk, Finding, Login, Mod, Place, Port, Result, Run, Server, Site, Trouble, Update, View } from "./types.js" */
/** @import { Ghost, Note } from "./told.js" */

export const portGroups = ["Забытые", "Проекты и программы", "Контейнеры", "Службы системы"];
export const serverGroups = ["Беда", "Есть замечания", "В порядке", "Не отвечают", "Еще не опрошены"];
export const troubleGroups = ["Требует внимания", "Замечания", "Скрытые"];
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

/** Слова о том, что не так: по ним находит поиск. @param {Site | Server} x */
export const troublesOf = (x) => ("checks" in x ? x.checks ?? [] : "findings" in x ? x.findings ?? [] : []).filter((c) => c.level === "bad" || c.level === "warn").map((c) => `${c.text} ${c.why ?? ""}`).join(" ");

/** @param {string} label @param {string} ic @param {string} what @param {(string | number)[]} args @param {string} cls */
export const button = (label, ic, what, args = [], cls = "") =>
  `<button class="${cls}" data-act="${what}" data-args="${esc(JSON.stringify(args.map(String)))}">${ic && icon(ic)}${esc(label)}</button>`;

/** @type {Record<string, string>} */
const lineIcons = { domain: "globe", mail: "mail", cert: "lock", why: "search", audit: "shield", server: "server", port: "plug", disk: "disk", top: "chip", hw: "chip" };
/** Значок разбора по его команде. @param {string} line */
export const lineIcon = (line) => reports.similar(line) ? "swap" : line.endsWith("--attacks") ? "shield" : lineIcons[line.split(" ")[0] ?? ""] ?? "report";

/** Кнопка разбора: команда tim выполняется, отчет открывается в окне. @param {string} label @param {string} line */
export const runButton = (label, line, cls = "", ic = lineIcon(line)) => `<button class="${cls}" data-run="${esc(line)}" title="tim ${esc(line)}">${icon(ic)}${esc(label)}</button>`;

/** Команда tim из подсказки. С местом, которое надо заполнить самому (<алиас>), кнопкой не станет. @param {string | undefined} text */
export function commandIn(text) {
  const m = /(?:^|[\s:-])tim ((?:[a-z][a-z0-9-]*)(?: [^\s\u0400-\u04ff;,()<>|&$`"']+)*)( <)?/.exec(text ?? "");
  return m && !m[2] ? m[1] ?? "" : "";
}

/** @param {[string, unknown, string?][]} list */
const facts = (list) => `<dl class="sel">${list.map(([k, v, c]) => `<dt>${esc(k)}</dt><dd class="${c ?? ""}">${esc(v)}</dd>`).join("")}</dl>`;

/** @param {Finding[]} list */
const findings = (list) => `<div class="sel">${list.map((f) => `<div class="finding"><i class="dot ${f.level ?? "info"}"></i><div>${esc(f.area ? `${f.area}: ${f.text}` : f.text)}${
  f.why ? `<p class="dim">${esc(f.why)}</p>` : ""}${f.fix ? `<p class="info">${esc(f.fix)}</p>` : ""}${commandIn(f.fix) ? runButton(`tim ${commandIn(f.fix)}`, commandIn(f.fix)) : ""}</div></div>`).join("")}</div>`;

/** @param {View} v @param {string} at @param {string} key */
export function nav(v, at, key) {
  /** @param {string} id @param {string} title @param {string} ic @param {string} tail */
  const link = (id, title, ic, tail) => `<a role="button" tabindex="0" data-go="${esc(id)}" class="${at === id ? "on" : ""}">${icon(ic)}<span class="cut">${esc(title)}</span>${tail}</a>`;
  /** @param {number} n @param {string} cls */
  const badge = (n, cls) => n ? `<b class="${cls}">${n}</b>` : "";
  /** @param {Mod} m */
  const lamp = (m) => {
    const l = m.error ? "bad" : m.report?.verdict?.level;
    return l === "warn" || l === "bad" ? `<i class="dot ${l}"></i>` : "";
  };
  return `<a role="button" tabindex="0" class="find" data-find>${icon("search")}<span>Найти</span><small>${key}</small></a>` +
    link("now", "Сейчас", "pulse", badge(urgent(v).length, urgent(v).some((t) => t.level === "bad") ? "bad" : "warn")) +
    link("ports", "Порты", "plug", badge(forgotten(v).length, "warn")) + link("sites", "Веб", "globe", badge((v.sites ?? []).filter((s) => s.group === 0).length, "bad")) +
    link("servers", "Серверы", "server", badge(troubled(v).length, "bad")) + link("disk", "Диск", "disk", v.disk.busy ? '<i class="dot info pulse"></i>' : "") + link("tools", "Инструменты", "tools", "") + link("requests", "Запросы", "send", "") +
    ((v.runs ?? []).length ? `<p>Разборы</p>${(v.runs ?? []).slice(0, 5).map((r) => link(`run:${r.line}`, reports.title(r.line, true), lineIcon(r.line), r.busy ? '<i class="dot info pulse"></i>' : r.error ? '<i class="dot warn"></i>' : "")).join("")}` : "") +
    `<p>Моды</p>${(v.mods ?? []).map((m) => link(`mod:${m.name}`, m.title, m.icon, lamp(m))).join("")}` +
    `<a role="button" tabindex="0" class="end" data-act="mods" data-args="[]">${icon("folder")}<span>Папка модов</span></a>` + themes(v.theme ?? "") + version(v.update);
}

/** @param {string} now */
const themes = (now) => `<div class="theme" role="group" aria-label="Тема">${[["", "auto", "Как в системе"], ["light", "sun", "Светлая тема"], ["dark", "moon", "Темная тема"]].map(([id = "", ic = "", title = ""]) =>
  `<a role="button" tabindex="0" data-act="theme" data-args="${esc(JSON.stringify([id]))}" aria-pressed="${id === now}" aria-label="${title}" title="${title}">${icon(ic)}</a>`).join("")}</div>`;

/** Версия внизу меню: по ней проверяют, нет ли новой, а вышедшую ставят. @param {Update} u */
function version(u) {
  /** @param {string} what @param {string} text @param {string} title */
  const link = (what, text, title, cls = "ver") => `<a role="button" tabindex="0" class="${cls}" data-act="${what}" data-args="[]" title="${esc(title)}">${icon("refresh")}<span class="cut">${esc(text)}</span></a>`;
  if (!u.version) return "";
  if (u.state === "load") return `<a class="ver wait" role="status">${icon("refresh")}<span class="cut">${u.share < 100 ? `Скачиваю ${u.share}%` : "Проверяю и ставлю..."}</span></a>`;
  if (u.state === "done") return link("update-restart", "Перезапустить tim", `Версия ${u.latest} стоит, откроется после перезапуска`, "ver new");
  if (u.latest && u.own) return link("update", `Обновить до ${u.latest}`, `Сейчас ${u.version}. Обновятся окно и tim в терминале`, "ver new");
  if (u.latest) return link("update-page", `Вышла ${u.latest}`, `Сейчас ${u.version}. Открыть страницу релиза`, "ver new");
  return link("update-look", u.state === "look" ? "Проверяю..." : `tim, ${u.version}`, "Проверить, нет ли новой версии");
}

/** @param {{ group: number }[]} list */
export const siteGap = (list) => list.some((s) => s.group === 3) ? `без данных ${list.filter((s) => s.group === 3).length}` : "";
/** Кого в счете "в порядке" нет не из-за бед. @param {{ group: number }[]} list */
export const serverGaps = (list) => [["без связи", 3], ["без данных", 4]].map(([word, g]) => [word, list.filter((s) => s.group === g).length]).filter(([, n]) => n).map((x) => x.join(" "));

/** @param {View} v */
export function tiles(v) {
  const m = v.machine, sites = v.sites ?? [], servers = v.servers ?? [], lost = forgotten(v).length;
  /** @param {string} title @param {string} main @param {string} note @param {string} to @param {string} age */
  const tile = (title, main, note, to, age = "") => `<div class="tile" role="button" tabindex="0" data-go="${to}"><div class="dim"><span class="cut">${title}</span><small>${age}</small></div><b class="cut">${main}</b><span class="dim cut" title="${note}">${note}</span></div>`;
  /** @param {{ group: number, at: number }[]} list */
  const fine = (list) => `${list.filter((x) => x.group === 2).length} из ${list.length}`;
  /** Под "0 из 3": чего не хватает для полной картины, иначе "в порядке". @param {{ group: number, at: number, busy: boolean }[]} list @param {string} none @param {string} gap */
  const when = (list, none, gap) => list.some((x) => x.busy) ? "проверяю..." : !list.some((x) => x.at) ? none : gap || "в порядке";
  /** @param {{ at: number }[]} list */
  const old = (list) => list.some((x) => x.at) ? span((Date.now() - oldest(list)) / 1000) : "";
  return tile(v.mac ? "Mac" : "Компьютер", m.diskFree ? bytes(m.diskFree) : m.at ? "-" : "...", m.diskFree ? "свободно" : m.at ? "не прочитан" : "собираю", "disk") +
    tile("Порты", v.portsAt && (!v.portsError || v.ports?.length) ? String(v.ports?.length ?? 0) : v.portsError ? "-" : "...", v.portsError ? "не прочитаны" : !v.portsAt ? "собираю" : lost ? `забытых ${lost}` : "забытых нет", "ports") +
    tile("Сайты", sites.length ? fine(sites) : v.sitesKnown ? "-" : "...", sites.length ? when(sites, "не проверены", siteGap(sites)) : v.sitesKnown ? "не заданы" : "собираю", "sites", old(sites)) +
    tile("Серверы", servers.length ? fine(servers) : v.serversKnown ? "-" : "...", servers.length ? when(servers, "не опрошены", serverGaps(servers)[0] ?? "") : v.serversKnown ? "не заданы" : "собираю", "servers", old(servers));
}

/** @param {Trouble} t @param {boolean} on */
export const troubleRow = (t, on) => `<div class="row trouble ${on ? "on" : ""} ${t.group === 2 ? "down" : ""}" data-row="${esc(t.id)}"><i class="dot ${
  t.level}"></i><span class="cut">${esc(t.title)}</span><span class="dim cut">${esc(t.text)}</span></div>`;

/** Карточка: что случилось, одно главное действие, остальное тихо, факты последними.
 * @param {{ title: string, sub: string, told?: string, cause: string, main: string, more: string[], tail?: string }} c */
const card = (c) => `${titled(c)}${c.told ?? ""}${c.cause}${c.main && `<div class="stack">${c.main}</div>`}${rest(c)}`;
/** @param {{ title: string, sub: string }} c */
const titled = (c) => `<div><h1 class="sel wrap">${esc(c.title)}</h1><div class="dim small">${esc(c.sub)}</div></div>`;
/** @param {{ more: string[], tail?: string }} c */
const rest = (c) => `${c.more.some(Boolean) ? `<div class="more">${c.more.join("")}</div>` : ""}${c.tail ?? ""}`;

/** @param {Finding[]} list */
const causes = (list) => `<div class="causes sel">${list.map((f) => `<div class="finding"><i class="dot ${f.level ?? "info"}"></i><div><b>${esc(f.area ? `${f.area}: ${f.text}` : f.text)}</b>${
  f.why && f.why !== f.text ? `<p>${esc(f.why)}</p>` : ""}${f.fix ? `<p class="info">${esc(f.fix)}</p>` : ""}</div></div>`).join("")}</div>`;

/** Команды из подсказок, для которых в карточке еще нет кнопки. @param {{ fix?: string }[]} list @param {string[]} have */
const fixes = (list, have) => [...new Set(list.map((f) => commandIn(f.fix)))].filter((c) => c && !have.includes(c)).map((c) => runButton(`tim ${c}`, c));

const day = 864e5;
/** Давность рядом с причиной; старше суток заметна. @param {number} at */
const seen = (at) => !at ? "" : Date.now() - at > day ? `<div class="seen warn">Данные старые: проверено ${ago(at)}</div>` : `<div class="seen dim">Проверено ${ago(at)}</div>`;
const unknown = '<div class="dim">Что с ним, пока неизвестно</div>', clean = '<div class="ok">Замечаний нет</div>';

/** @template {{ level?: string }} T @param {T[] | null | undefined} list @returns {T[]} */
const worst = (list) => [...list ?? []].sort((a, b) => severity.indexOf(a.level ?? "info") - severity.indexOf(b.level ?? "info"));

/** Справа, когда бед нет. @param {import("./types.js").Summary} s @param {boolean} busy */
export const nothing = (s, busy) => s.mood === "blank"
  ? card({ title: "Осталось проверить", sub: s.note, cause: '<div class="wrap">Сайты и серверы tim проверяет только по просьбе: это запросы в сеть.</div>',
    main: busy ? `<button class="main" disabled>${icon("refresh")}Проверяю...</button>` : button("Проверить сейчас", "refresh", "outside", [], "main"), more: [] })
  : s.mood === "asleep" ? "" : '<div class="empty">Здесь будет причина, если что-то случится</div>';

/** Чем кончился разбор, из которого вернулись. @param {Note | null} [n] */
const told = (n) => !n ? "" : `<div class="told ${n.tone}" role="status"><div class="dim small">tim ${esc(n.line)}${n.busy ? "" : `, ${ago(n.at)}`}</div>${
  n.lines.map((l) => `<div class="${l.tone} wrap">${esc(l.text)}</div>`).join("")}${n.left ? `<div class="dim">${esc(n.left)}</div>` : ""}</div>`;

/** На месте беды, которой больше нет. @param {Ghost} g @param {boolean} on */
export const ghostRow = (g, on) => `<div class="row trouble gone ${on ? "on" : ""}" data-row="${esc(g.id)}"><span class="${g.tone === "ok" ? "ok" : "dim"}">${icon(g.tone === "ok" ? "check" : "refresh")}</span><span class="cut">${
  esc(g.title)}</span><span class="cut ${g.tone === "ok" ? "ok" : "dim"}" title="${esc(g.text)}">${esc(g.text)}</span></div>`;

/** @param {View} v @param {Ghost} g @param {Note | null} n */
export function ghostCard(v, g, n) {
  const site = v.sites?.find((x) => x.name === g.ref), server = v.servers?.find((x) => x.name === g.ref);
  if (g.from === "sites" && site) return siteCard(site, "", n);
  if (g.from === "servers" && server) return serverCard(server, v.logins, "", n);
  return card({ title: g.title, sub: "", cause: `<div class="wrap">Было: ${esc(g.was)}</div><div class="dim">${esc(g.text)}</div>`, main: "", more: [] });
}

/** Карточка беды - это карточка того, с кем она случилась. @param {View} v @param {Trouble} t @param {Note | null} n */
export function troubleCard(v, t, n) {
  const port = v.ports?.find((x) => x.id === t.ref), site = v.sites?.find((x) => x.name === t.ref), server = v.servers?.find((x) => x.name === t.ref);
  const hide = t.group === 2 ? '<div class="dim small">Скрыто, пока не изменится</div>' + button("Больше не скрывать", "eye", "unmute", [t.id]) : button("Скрыть, пока не изменится", "hide", "mute", [t.id]);
  if (t.from === "ports" && port) return portCard(port, hide);
  if (t.from === "sites" && site) return siteCard(site, hide, n);
  if (t.from === "servers" && server) return serverCard(server, v.logins, hide, n);
  if (t.copies) return card({ title: "tim", sub: "эта программа", cause: causes([{ level: t.level, text: t.text[0]?.toUpperCase() + t.text.slice(1), why: t.why, fix: t.fix }]),
    main: button(t.copies.length > 1 ? "Оставить одну" : "Перенести в Программы", "check", "keep-one", [], "main"), more: [hide],
    tail: `<div class="copies">${t.copies.map((c) => `<div><b>${esc(c.version || "версия неизвестна")}</b> ${esc(c.place)}${c.note ? `<div class="dim">${esc(c.note)}</div>` : ""}<div class="mono sel">${esc(c.show)}</div>${
      button("Показать в Finder", "folder", "copy-show", [c.path], "quiet")}</div>`).join("")}</div>` });
  const line = t.command?.replace(/^tim /, "") ?? "";
  const main = t.from === "mod" ? `<button class="main" data-go="mod:${esc(t.ref)}">${icon("mod")}Открыть отчет</button>` : line && runButton("Разобрать", line, "main");
  return card({ title: t.title, sub: t.from === "mac" ? "эта машина" : t.from === "mod" ? "мод" : t.from === "domain" ? "домен" : "", cause: causes([{ level: t.level, text: t.text, why: t.why, fix: t.fix }]) + seen(t.from === "mac" ? v.machine.at : t.from === "mod" ? v.mods?.find((m) => m.name === t.ref)?.at ?? 0 : 0),
    main, more: [...fixes([t], [line]), hide], tail: t.command ? `<div class="mono sel">${esc(t.command)}</div>` : "" });
}

/** Главная кнопка - по самой тяжелой причине. @param {Site} s @param {string} [hide] @param {Note | null} [n] */
export function siteCard(s, hide = "", n = null) {
  const list = worst(s.checks?.filter((c) => c.level === "bad" || c.level === "warn")), why = list[0]?.name ?? "";
  /** @type {Record<string, [string, string]>} */
  const runs = { сертификат: ["Разобрать сертификат", `cert ${s.name}`], почта: [s.mail === s.name ? "Разобрать почту" : `Разобрать почту ${s.mail}`, `mail ${s.mail}`], домен: ["Разобрать домен", `domain ${s.name} --fast`],
    ...list.some((c) => c.name === "сайт" && c.level === "bad") ? { сайт: ["Почему не открывается", `why ${s.name}`] } : {} };
  const main = runs[why], audit = `audit ${s.name}`;
  // Проверка, на которую не ответили: без нее нельзя сказать, что все хорошо. Срок домена многие зоны не отдают вовсе.
  const missed = (s.checks ?? []).filter((c) => c.part || (c.level === "skip" && c.name !== "домен")).map((c) => c.name);
  const calm = missed.length ? `<div class="dim">Замечаний нет, но проверено не все: ${esc(missed.join(", "))}</div>` : clean;
  const apart = (s.checks ?? []).filter((c) => c.at && c.level !== "skip").map((c) => `<div class="seen dim">${esc(c.name)}: проверено ${ago(c.at ?? 0)}</div>`).join("") +
    (s.checks ?? []).filter((c) => c.retry).map((c) => `<div class="seen warn">${esc(c.name)}: DNS ответил не на все. Не прочитано: ${esc(c.retry?.unread)}, взято из ответа ${ago(c.retry?.since ?? 0)}</div>`).join("") +
    (s.checks ?? []).filter((c) => c.unread).map((c) => `<div class="seen warn">${esc(c.name)}: DNS не ответил про ${esc(c.unread)}</div>`).join("");
  /** @param {string} cls */
  const check = (cls) => s.busy ? `<button class="${cls}" disabled>${icon("refresh")}Проверяю...</button>` : button("Проверить сейчас", "refresh", "sites", [s.name], cls);
  return card({ title: s.name, sub: s.at ? "сайт" : "сайт, еще не проверяли", told: told(n),
    cause: (list.length ? causes(list.map((c) => ({ level: c.level, area: c.name, text: c.text, why: c.why, fix: c.fix }))) : s.at ? calm : unknown) + seen(s.at) + apart,
    main: main ? runButton(...main, "main") : check("main"),
    more: [main ? check("") : "", `<button data-go="sites" data-id="${esc(s.name)}">${icon("steps")}Проверка по шагам и история</button>`, ...Object.entries(runs).filter(([k]) => k !== why).map(([, r]) => runButton(...r)), runButton("Аудит снаружи", audit),
      ...fixes(list, [...Object.values(runs).map((r) => r[1]), `domain ${s.name}`, audit]), button("Открыть в браузере", "open", "site", [s.name]), hide],
    tail: s.checks?.length ? facts((s.checks ?? []).filter((c) => c.level !== "skip").map((c) => [c.name, c.text + (c.part ? ", прочитано не все" : ""), c.level === "ok" ? "" : c.level])) : "" });
}

/** @param {Port} p @param {boolean} on */
export const portRow = (p, on) => `<div class="row port ${on ? "on" : ""}" data-row="${esc(p.id)}"><b class="${p.why ? "warn" : ""}">${p.ports[0]}</b><span class="cut">${
  esc(p.project)}</span><span class="dim cut">${esc(p.container || p.engine ? "" : p.kind)}</span><span class="dim cut">${esc(p.agent)}</span><span class="dim right">${span(p.uptime)}</span></div>`;

/** @param {number} v @param {number} warn @param {number} bad */
const meter = (v, warn, bad) => `<div class="meter"><u class="${v >= bad ? "bad" : v >= warn ? "warn" : "info"}">${
  v < 0 ? "" : `<i style="width:${Math.min(v, 100)}%"></i>`}</u><span class="dim right">${v < 0 ? "-" : `${v}%`}</span></div>`;

/** Доли в строке - из полной проверки, наблюдение их не меняет. @param {Server} s @param {boolean} on @param {boolean} [live] */
export const serverRow = (s, on, live = false) => `<div class="row server ${on ? "on" : ""} ${s.group >= 3 ? "down" : ""} ${s.busy ? "busy" : ""}" data-row="${esc(s.name)}"><i class="dot ${
  serverLamps[s.group]}"></i><span class="watched"><span class="cut">${esc(s.name)}</span>${live ? `<span class="info" role="img" aria-label="идет наблюдение">${icon("eye")}</span>` : ""}</span>${meter(s.disk, 80, 92)}${meter(s.memory, 85, 95)}${meter(s.load, 80, 150)}</div>`;

/** @param {Port} p */
export function portCard(p, hide = "") {
  const what = p.container ? "контейнер" : p.engine ? "движок контейнеров" : p.agent ? p.agent : "не агент";
  /** @param {string} cls */
  const open = (cls) => button("Открыть в браузере", "open", "browse", [p.ports[0] ?? 0], cls);
  /** @param {string} cls */
  const folder = (cls) => p.dir ? button("Показать папку", "folder", "folder", [p.id], cls) : "";
  // Забыт - догадка: сначала видно, чей он и откуда, остановка стоит отдельно и спрашивает.
  const check = !!p.why && !!p.dir;
  return card({ title: p.project, sub: `${p.ports.length > 1 ? "порты" : "порт"} ${p.ports.join(", ")}, работает ${span(p.uptime)}`,
    cause: (p.why ? causes([{ level: "warn", text: "Похоже, забыт", why: p.why }]) : "") +
      facts([["поднял", p.agentTitle ? `${what}: ${p.agentTitle}` : what], ["папка", p.dir || "неизвестна"]]) +
      (p.neighbour ? `<div class="warn sel wrap">Этот же порт слушает ${esc(p.neighbour)}. Остановка его не тронет.</div>` : ""),
    main: check ? folder("main") : open("main"),
    more: [check ? open("") : folder(""), p.command ? button("Скопировать команду", "copy", "copy", [p.command]) : "",
      p.engine ? "" : `<button class="danger" data-stop="${esc(p.id)}">${icon("stop")}Остановить...</button>`, hide],
    tail: facts([["что", p.image ?? p.kind], ["память", bytes(p.memory)], ["процесс", p.pid || "чужой"], ...(p.network ? [/** @type {[string, string, string]} */ (["виден", "всем в этой сети", "warn"])] : [])]) +
      (p.engine ? '<div class="dim small">Это сам движок контейнеров: его остановка погасила бы все сразу.</div>' : "") + `<div class="mono sel">${esc(p.command)}</div>` });
}

/** @param {Place} p @param {boolean} on @param {number} top самое большое место */
export const placeRow = (p, on, top) => `<div class="row place ${on ? "on" : ""}" data-row="${esc(p.id)}"><span class="cut">${esc(p.name)}</span><span class="dim cut">${
  esc(p.show)}</span><div class="meter"><u class="info"><i style="width:${Math.round(p.size / Math.max(top, 1) * 100)}%"></i></u></div><span class="right">${bytes(p.size)}</span></div>`;

/** @param {Place} p */
export function placeCard(p) {
  const copy = p.command ? button("Скопировать команду", "terminal", "copy", [p.command]) : "";
  return card({ title: p.name, sub: "место на диске",
    cause: facts([["размер", bytes(p.size)], ...(p.show ? [/** @type {[string, string]} */ (["папка", p.show])] : []), ...(p.touched ? [/** @type {[string, string]} */ (["менялось", ago(p.touched)])] : [])]) +
      (p.warn ? `<div class="warn sel wrap">${esc(p.warn)}</div>` : "") + (p.hint ? `<div class="info sel wrap">${esc(p.hint)}</div>` : ""),
    main: p.show ? button("Показать папку", "folder", "place", [p.id], "main") : copy, more: p.show ? [button("Скопировать путь", "copy", "copy", [p.show]), copy] : [],
    tail: p.items?.length ? `<div class="items sel">${p.items.slice(0, 20).map((x) => `<span>${esc(x.name)}${x.note ? `<div class="dim small">${esc(x.note)}</div>` : ""}</span><span class="dim right">${bytes(x.size)}</span>`).join("")}</div>${p.items.length > 20 ? `<div class="dim">и еще ${p.items.length - 20}</div>` : ""}` : "" });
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

/** @param {Server} s @param {Login[] | null} logins @param {string} [hide] @param {Note | null} [n] */
const serverCard = (s, logins, hide = "", n = null) => card(serverParts(s, logins, hide, n));

/** Карточка вокруг наблюдения: оно сразу под именем, полная проверка ниже и названа своим именем.
 * @param {Server} s @param {Login[] | null} logins @param {Note | null} n @returns {[string, string]} */
export function serverAround(s, logins, n) {
  const c = serverParts(s, logins, "", n);
  return [titled(c), `<div class="part whole"><h2>Полная проверка</h2>${c.told}${c.cause}<div class="stack">${c.main}</div></div>${rest(c)}`];
}

/** Сервер ушел из списка, а наблюдение за ним еще на экране. @param {string} name @returns {[string, string]} */
export const serverGone = (name) => [titled({ title: name, sub: "сервера больше нет в списке" }), `<div class="more"><button data-go="logins" data-id="${esc(name)}">${icon("lock")}Входы SSH</button></div>`];

/** @param {Server} s @param {Login[] | null} logins @param {string} hide @param {Note | null} n */
function serverParts(s, logins, hide, n) {
  const mine = logins?.find((l) => l.alias === s.name), ways = mine ? beside(mine, logins ?? []).length + 1 : 0;
  const list = worst(s.findings), line = `server ${s.name}`, attacks = `${line} --attacks`;
  const cause = (s.error && !n?.failed ? causes([{ level: "warn", text: "Не ответил", why: s.error }]) : "") +
    (s.error && s.at ? `<div class="${Date.now() - s.at > day ? "warn" : "dim"}">Прошлые данные, сняты ${ago(s.at)}</div>` : "") +
    (s.news?.length ? `<div class="warn sel">Новое: ${esc(s.news.join(", "))}</div>` : "") + (list.length ? causes(list) : "");
  return { title: s.name, sub: `сервер${mine?.user ? `, вход ${mine.user}` : ""}${s.at || s.error ? "" : ", еще не опрашивали"}`, told: told(n), cause: (cause || (s.at ? clean : unknown)) + (s.error ? "" : seen(s.at)),
    main: s.busy ? `<button class="main" disabled>${icon("refresh")}Опрашиваю...</button>` : runButton(s.at && !s.error ? "Разобрать по ssh" : "Опросить по ssh", line, "main"),
    more: [runButton("Кто ломится", attacks), ...fixes(list, [line, attacks]), ways ? `<button data-go="logins" data-id="${esc(s.name)}">${icon("lock")}${ways > 1 ? `Входы на этот сервер: ${ways}` : "Вход SSH и опрос"}</button>` : "", button("Скопировать ssh", "terminal", "copy", [`tim ssh ${s.name}`]), hide],
    tail: s.at ? facts([["система", s.os], ["работает", span(s.uptime)], ["память", `${bytes(s.memUsed)} из ${bytes(s.memTotal)}`], ["нагрузка", s.loads.map((l) => l.toFixed(2)).join("  ")],
      ...(s.disks ?? []).map((d) => /** @type {[string, string]} */ ([d.mount, `${bytes(d.used)} из ${bytes(d.size)}`]))]) : "" };
}

/** Адрес машины: по нему видно, что два входа ведут на один сервер. @param {Login} l */
const machine = (l) => l.host && l.port ? `${l.host.toLowerCase()}:${l.port}` : "";
/** Другие входы на ту же машину. @param {Login} l @param {Login[]} all */
const beside = (l, all) => all.filter((x) => x.alias !== l.alias && machine(l) && machine(x) === machine(l) && !x.git);

/** Группы списка входов: по машинам, git последним. @param {Login[]} list */
export function loginGroups(list) {
  /** @type {Map<string, string>} */
  const titles = new Map();
  const rows = list.map((l) => {
    const id = l.git ? "git" : machine(l) || "?";
    titles.set(id, l.git ? "Доступ к git" : !machine(l) ? "Адрес записан не просто" : `${l.host}${l.port === "22" ? "" : `, порт ${l.port}`}`);
    return { ...l, id };
  });
  const order = [...titles.keys()].sort((a, b) => Number(a === "git") - Number(b === "git"));
  return { titles: order.map((id) => titles.get(id) ?? ""), rows: rows.map((l) => ({ ...l, group: order.indexOf(l.id) })) };
}

/** @param {Login} l */
const role = (l) => l.git ? "не опрашивается" : l.off ? "отключен" : l.polled ? "основной" : "запасной";
/** @param {Login} l @param {boolean} on */
export const loginRow = (l, on) => `<div class="row login ${on ? "on" : ""} ${l.off || l.git ? "down" : ""}" data-row="${esc(l.alias)}"><span class="cut">${
  esc(l.alias)}</span><span class="dim cut">${esc(l.user || "?")}</span><span class="dim cut">${role(l)}</span></div>`;

/** Чем кончилась последняя проверка через этот вход. Почему ssh не подключился, tim не различает. @param {Server} [s] */
function outcome(s) {
  if (!s?.at && !s?.error) return `<div class="dim">${s?.busy ? "Опрашиваю впервые..." : "Нет данных о проверке через этот вход"}</div>`;
  const last = s.error ? `<div class="warn">Не ответил${s.tried ? ` ${ago(s.tried)}` : ""}</div><div class="small sel wrap">${esc(s.error)}</div>` : `<div>Ответил ${ago(s.at)}</div>`;
  return last + (s.error ? `<div class="dim small">${s.at ? `Прошлый ответ ${ago(s.at)}` : "Прошлых ответов нет"}</div>` : "") + (s.busy ? '<div class="dim small">Опрашиваю снова...</div>' : "");
}

/** Следят только через основной вход: из остальных видно почему и куда идти. @param {Login} l @param {Login} [via] */
const watch = (l, via) => l.polled ? `<div>${toServer(l.alias, "Открыть сервер")}</div>`
  : `<div class="dim small">Следить вживую через этот вход нельзя: ${l.off ? "он отключен" : "он запасной"}.${via ? ` Через ${esc(via.alias)} можно.` : ""}</div>${via ? `<div>${toServer(via.alias, `Открыть ${via.alias}`)}</div>` : ""}`;
/** @param {string} name @param {string} label */
const toServer = (name, label) => `<button data-go="servers" data-id="${esc(name)}">${icon("server")}${esc(label)}</button>`;

/** Что меняет только tim, отдельно от того, что записано в самом ssh. @param {Login} l @param {Login[]} all @param {Server[]} servers */
export function loginCard(l, all, servers) {
  const via = beside(l, all).find((x) => x.polled), rest = beside(l, all).filter((x) => !x.off);
  const state = l.git ? "Это доступ к git, а не сервер: tim его не опрашивает."
    : l.off ? via ? `Отключен. Сервер опрашивается через ${via.alias}.` : "Отключен. Других включенных входов на этот сервер нет, в опросе его нет."
    : l.polled ? `Основной: tim опрашивает сервер через этот вход.${rest.length ? ` Если отключить, опрос пойдет через ${rest.find((x) => x.user === "root")?.alias ?? rest[0]?.alias}.` : ""}`
    : `Запасной: сервер опрашивается через ${via?.alias ?? "другой вход"}.`;
  const why = l.hand || l.handDrop, open = button("Открыть в редакторе", "open", "login-open", [l.alias]);
  return `<div><h1 class="sel wrap">${esc(l.alias)}</h1><div class="dim small">вход SSH</div></div><div class="part"><h2>Настройка опроса</h2><div class="wrap">${esc(state)}</div>${
    l.polled && !rest.length ? '<div class="warn wrap">Других включенных входов на этот сервер нет. Если отключить этот, сервер уйдет из автоматических проверок.</div>' : ""}${
    l.git ? "" : `<div>${l.off ? button("Опрашивать снова", "refresh", "login-on", [l.alias], "main") : button("Не опрашивать", "hide", "login-off", [l.alias])}</div><div class="dim small">Меняется только tim. Запись в SSH и tim ssh ${esc(l.alias)} остаются как есть.</div>${watch(l, via)}`}</div>` +
    (l.git ? "" : `<div class="part"><h2>Последняя проверка</h2>${l.polled ? outcome(servers.find((s) => s.name === l.alias)) : '<div class="dim wrap">Для автоматических проверок этот вход не используется</div>'}</div>`) +
    `<div class="part"><h2>Запись в SSH</h2>${facts([["адрес", l.host || "записан не просто"], ["пользователь", l.user || "записан не просто"], ["порт", l.port || "записан не просто"], ["где", `~/.ssh/config, строка ${l.line}`]])}${
    (l.notes ?? []).map((n) => `<div class="warn small wrap">${esc(n)}</div>`).join("")}${why ? `<div class="dim small wrap">${l.hand ? "Правится" : "Удаляется"} руками: ${esc(why)}.</div>` : ""}<div class="more">${
    l.hand ? "" : `<button data-login="edit" data-id="${esc(l.alias)}">${icon("code")}Поправить...</button>`}${open}${button("Скопировать путь и строку", "copy", "copy", [`~/.ssh/config:${l.line}`])}${
    l.handDrop ? "" : `<button class="danger" data-login="drop" data-id="${esc(l.alias)}">${icon("stop")}Удалить запись...</button>`}</div></div>`;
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
  // Лишнюю ширину берет только первая колонка: остальные не ездят при обновлении и растягивании окна. В тесноте ужимаются они, а не она.
  const grid = cols.map((c, i) => i === 0 ? "minmax(min(180px,40%),1fr)" : text(c) ? "minmax(0,170px)" : "minmax(0,90px)").join(" ");
  /** @param {string[]} cells */
  const line = (cells) => `<div style="grid-template-columns:${grid}">${cells.join("")}</div>`;
  /** @param {Cell | undefined} v @param {Column} c */
  const cell = (v, c) => {
    const mark = v !== null && typeof v === "object" ? v : undefined;
    const raw = mark ? mark.text : v;
    const shown = typeof raw !== "number" ? raw : raw === 0 ? "" : c.kind === "bytes" ? bytes(raw) : c.kind === "duration" ? span(raw) : raw;
    return `<span${text(c) && String(shown ?? "").length > 12 ? ` title="${esc(shown)}"` : ""} class="cut ${text(c) ? "" : "right"} ${mark?.level ?? (c.style === "muted" ? "dim" : "")} ${c.style === "key" ? "key" : ""}">${esc(shown)}</span>`;
  };
  return `<div class="table sel">${line(cols.map((c) => `<span class="cut ${text(c) ? "" : "right"}">${esc(c.title)}</span>`))}${
    rows.map((r) => line(cols.map((c, i) => cell(r[i], c)))).join("")}</div>`;
}

/** @param {import("./types.js").Report | undefined} report @param {boolean} mod */
function page(report, mod) {
  let next = -1;
  return (report?.blocks ?? []).map((b) => block(b, b.next ? ++next : next, mod)).join("");
}

/** Файлы к итогу разбора: карта и таблица. @param {string} line @param {Result | undefined} result */
export function fileButtons(line, result) {
  /** @param {string} label @param {string} ic @param {string} kind @param {string} how */
  const one = (label, ic, kind, how) => result?.files?.includes(kind) ? `<button data-file="${kind}" data-how="${how}" data-at="${result.at ?? 0}" data-line="${esc(line)}">${icon(ic)}${esc(label)}</button>` : "";
  return one("Открыть карту", "open", "map", "open") + one("Сохранить карту...", "save", "map", "save") + one("Сохранить Excel...", "save", "table", "save");
}

/** Имен бывают сотни, поэтому беды стоят над ними; карту предлагают кнопки, строка с командой лишняя. @param {Result | undefined} result */
function blocksOf(result) {
  if (!result?.files?.length) return result?.report;
  const list = (result.report?.blocks ?? []).filter((b) => !b.next?.some((s) => s.command.endsWith(" --map"))), at = list.findIndex((b) => b.findings);
  return { ...result.report, blocks: at < 1 ? list : [...list.splice(at - 1, 2), ...list] };
}

/** @param {Run | undefined} r @param {Result | undefined} result @param {boolean} [files] кнопки файлов над отчетом */
export function runPage(r, result, files = true) {
  const shelf = files && r ? fileButtons(r.line, result) : "";
  const body = result?.report ? (shelf && `<div class="steps">${shelf}</div>`) + (reports.detail(r?.line ?? "", result.report) || page(blocksOf(result), false)) : result?.text ? `<pre class="run-text sel">${esc(result.text)}</pre>` : "";
  const wait = reports.similar(r?.line ?? "") ? "Проверяю DNS похожих доменов..." : "Собираю данные...";
  return `<div class="mod">${r?.error ? `<div class="fail"><b class="bad">${body ? "Не вышло, ниже прошлый результат" : "Не вышло"}</b><div class="mono sel">${esc(r.error)}</div></div>` : ""}${
    r?.busy && body ? '<div role="status" class="info">Обновляю, ниже прошлый результат</div>' : ""}${
    body || (r?.error ? "" : !r || r.busy || r.at && !result ? `<div role="status" class="dim">${wait}</div>` : '<div class="dim">Готово, команда ничего не напечатала</div>')}</div>`;
}

/** @param {Mod} m */
export function modPage(m) {
  const blocks = page(m.report, true);
  return `<div class="mod">${m.error ? `<div class="fail"><b class="bad">${m.report ? "Мод сломался, ниже прошлые данные" : "Мод не сработал"}</b><div class="mono sel">${esc(m.error)}</div></div>` : ""}${
    blocks || (m.error ? "" : m.report ? '<div class="dim">Отчет пустой</div>' : '<div class="dim">Собираю данные...</div>')}</div>`;
}

/** Итог со Слэшем: шапка "Сейчас" и меню у значка. @param {View} v */
export function summary(v) {
  const s = v.summary;
  return `<svg class="slash ${s.mood}" viewBox="0 0 28 20" aria-hidden="true"><path d="${s.slash}"/>${s.blink && `<path d="${s.blink}"/>`}</svg><div class="grow sum"><h1 class="cut">${esc(s.text)}</h1><div class="dim small cut" title="${esc(s.note)}">${esc(s.note)}</div></div>`;
}

/** @param {View} v */
export function trayMenu(v) {
  const list = urgent(v), rest = (v.troubles ?? []).filter((t) => t.group === 1), shown = 9;
  /** @param {string[]} args */
  const to = (...args) => `data-act="show" data-args="${esc(JSON.stringify(args))}"`;
  return `<div class="top" ${to("now")}>${summary(v)}</div>` +
    list.slice(0, shown).map((t) => `<div class="row" ${to("now", t.id)}><i class="dot ${t.level}"></i><span class="cut">${esc(t.title)}</span><span class="dim cut">${esc(t.text)}</span></div>`).join("") +
    (list.length > shown ? `<div class="row" ${to("now")}><i></i><span class="dim">и еще ${list.length - shown}</span></div>` : "") +
    (rest[0] ? `<div class="row one" ${to("now", rest[0].id)}><i></i><span class="dim">${count(rest.length, "замечание", "замечания", "замечаний")}</span></div>` : "") +
    `<hr><div class="row" data-act="open" data-args="[]"><span>Открыть tim</span><i></i><span class="dim">${v.mac ? "\u2303\u2325T" : "Ctrl Alt T"}</span></div>${v.mac ? '<div class="row" data-act="quick" data-args="[]"><span>Быстрые инструменты</span></div>' : ""}<div class="row" data-act="quit" data-args="[]"><span>Выйти</span></div>`;
}
