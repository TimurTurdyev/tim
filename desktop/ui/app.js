// Состояние окна и события. Данные приходят из Go целиком, страница помнит только, что выбрано и открыто.
import { age, ago, bytes, count, esc, icon, put, span } from "./html.js";
import * as album from "./album.js";
import * as asking from "./ask.js";
import * as logins from "./logins.js";
import * as once from "./once.js";
import * as pulse from "./pulse.js";
import * as requests from "./requests.js";
import * as sites from "./sites.js";
import * as siteList from "./sitelist.js";
import * as tools from "./tools.js";
import { ghosts, noteOf, noteOfRun } from "./told.js";
import * as views from "./views.js";
import * as web from "./web.js";

/** @import { Level, Mod, Result, Trouble, View } from "./types.js" */
/** @import { Ghost, Left } from "./told.js" */
/** Находка Cmd+K. does - что сделает Enter, text - слова, по которым ищется. @typedef {{ icon: string, title: string, note: string, kind: string, does: string, go: [string, string?], level?: Level, text?: string, near?: number, run?: string, typed?: boolean, type?: string }} Hit */
/** shown - находки на экране, pick - какая из них выбрана: обновление списка ее не подменит. lost - выбранная исчезла, сама новая не выберется. back - разбор, из которого вернулись: его итог виден до первой буквы. @typedef {{ query: string, pick: string, shown: Hit[], lost?: boolean, back?: string }} Search */
/** Место, куда можно вернуться: раздел, строка, фильтр, прокрутка и поиск, если пришли из него; left - что было на экране. @typedef {{ at: string, id?: string, filter: string, scroll: number, search: Search | null, left: Left, tab: string }} Place */

const maxFound = 7;
/** Сколько видна строка на месте ушедшей беды: недолго, а если на ней стоят, то дольше. */
const ghostKept = 2 * 60e3, ghostHeld = 10 * 60e3;
const inMenu = location.search === "?menu";

/** @type {View} */
let data = { mac: false, ports: null, portsAt: 0, portsError: "", servers: null, serversKnown: false, pulseGate: { era: 0, turn: 0 }, onceGate: { era: 0, turn: 0 }, recent: null, stars: null, logins: null, loginsKnown: false, loginsError: "", mods: null,
  sites: null, sitesKnown: false, sitesError: "", sitesLog: 0, troubles: null, summary: { mood: "asleep", text: "Собираю данные", note: "", slash: "", blink: "" }, runs: null, commands: null,
  disk: { known: false, at: 0, took: 0, size: 0, free: 0, system: 0, groups: null, places: null, notes: null, without: null, busy: false, started: 0, step: { where: "", done: 0, total: 0 } },
  machine: { at: 0, disk: 0, diskFree: 0, memFree: 0 } };
const sections = [{ id: "now", title: "Сейчас", icon: "pulse" }, { id: "ports", title: "Порты", icon: "plug" },
  { id: "sites", title: "Веб", icon: "globe" }, { id: "servers", title: "Серверы", icon: "server" }, { id: "disk", title: "Диск", icon: "disk" }, { id: "tools", title: "Инструменты", icon: "tools" }, { id: "requests", title: "Запросы", icon: "send" }];
/** Места внутри раздела: в меню слева их нет, выделен сам раздел. */
const inner = [{ id: "logins", title: "Входы SSH", icon: "lock", of: "servers" }, { id: "once", title: "Карточка сайта", icon: "globe", of: "sites" }];
const places = [...sections, ...inner];
let at = "now";
let filter = "";
/** @type {Record<string, string | undefined>} */
const chosen = {};
/** @type {Search | null} */
let search = null;
/** @type {(() => void) | null} */
let confirmed = null;
let menuHeight = 0;
/** @type {Place[]} */
const trail = [];
/** Человек сам выбрал строку в "Сейчас": до этого выбрана верхняя. */
let picked = false, settled = false;
/** Откуда запущен разбор, который вот-вот откроется. @type {Place | null} */
let from = null;
/** Вернулись из разбора: с чем сравнивать, в каком разделе и когда. До ухода из раздела. @type {{ left: Left, at: string, id?: string, shown: number } | null} */
let returned = null;
/** Итоги разборов: большие, поэтому берутся отдельно и только для открытого. @type {Record<string, { at: number, result?: Result }>} */
const results = {};

const root = document.documentElement;
/** @param {string} q @returns {HTMLElement | null} */
const $ = (q) => document.querySelector(q);
/** @param {string} what @param {...string} args */
const act = (what, ...args) => fetch(`/api/do?${new URLSearchParams([["what", what], ...args.map((a) => ["arg", a])])}`, { method: "POST" });
const isList = () => at !== "once" && at !== "tools" && at !== "requests" && places.some((s) => s.id === at);
/** Под каким именем помнится выбор на экране. */
const spot = () => at === "sites" ? web.spot() : at;
const openMod = () => data.mods?.find((m) => `mod:${m.name}` === at);
const covered = () => !!$("#over")?.childElementCount;

/** Строки бед, ушедших за время разбора. @returns {Ghost[]} */
const gone = () => at === "now" && returned ? ghosts(returned.left, data, returned.id) : [];

/** Ушедшие беды стоят на своих местах, но в счет не идут. @param {{ title: string, ids: string[], rows: string[] }[]} list @param {string} q */
function withGhosts(list, q) {
  const out = list.map((g) => ({ ...g, count: g.ids.length }));
  for (const g of gone()) {
    if (![g.title, g.was, g.text].join(" ").toLowerCase().includes(q)) continue;
    const row = views.ghostRow(g, g.id === chosen.now).replace("data-row", `tabindex="${g.id === chosen.now ? 0 : -1}" data-row`);
    let group = out.find((x) => x.title === views.troubleGroups[g.group]) ?? out.find((x) => !x.count);
    if (!group) out.unshift(group = { title: "После разбора", ids: [], rows: [], count: 0 });
    const place = Math.max(-1, ...g.before.map((id) => group.ids.indexOf(id))) + 1;
    group.ids.splice(place, 0, g.id);
    group.rows.splice(place, 0, row);
  }
  return out;
}

/** Группы списка с учетом фильтра. @returns {{ title: string, ids: string[], rows: string[], count?: number }[]} */
function groups() {
  const q = filter.toLowerCase(), on = chosen[spot()];
  /** @template {{ group: number }} T @param {string[]} titles @param {T[]} list @param {(x: T) => string} id @param {(x: T, on: boolean) => string} row */
  const split = (titles, list, id, row) => {
    // Tab заходит в список один раз: на выбранную строку, а без нее на первую.
    const order = titles.flatMap((_, i) => list.filter((x) => x.group === i)).map(id), stop = order.includes(on ?? "") ? on : order[0];
    return titles.map((title, i) => {
    const part = list.filter((x) => x.group === i);
    return { title, ids: part.map(id), rows: part.map((x) => row(x, id(x) === on).replace("data-row", `tabindex="${id(x) === stop ? 0 : -1}" data-row`)) };
  }).filter((g) => g.ids.length); };
  if (at === "now") return withGhosts(split(views.troubleGroups, (data.troubles ?? []).filter((t) => `${t.title} ${t.text}`.toLowerCase().includes(q)), (t) => t.id, views.troubleRow), q);
  if (at === "sites" && web.now() === "watch") return [];
  if (at === "sites" && web.now() !== "own") return [{ title: "", ids: web.found(data, q).map((b) => b.host), rows: [] }];
  if (at === "sites") return sites.found(data, q).map((g) => ({ title: g.title, ids: g.items.map((s) => s.name), rows: [] }));
  if (at === "disk") {
    const list = data.disk.places ?? [], top = Math.max(...list.map((p) => p.size));
    return split((data.disk.groups ?? []).map((g) => `${g.title}, ${bytes(g.total)}`), list.filter((p) => `${p.name} ${p.show ?? ""}`.toLowerCase().includes(q)), (p) => p.id, (p, on) => views.placeRow(p, on, top));
  }
  if (at === "logins") {
    const { titles, rows } = views.loginGroups(data.logins ?? []);
    return split(titles, rows.filter((l) => `${l.alias} ${l.user ?? ""} ${l.host ?? ""}`.toLowerCase().includes(q)), (l) => l.alias, views.loginRow).map((g) => ({ ...g, count: g.ids.length > 1 ? g.ids.length : 0 }));
  }
  return at === "ports"
    ? split(views.portGroups, (data.ports ?? []).filter((p) => views.portText(p).includes(q)), (p) => p.id, views.portRow)
    : split(views.serverGroups, (data.servers ?? []).filter((s) => s.name.toLowerCase().includes(q)), (s) => s.name, (s, on) => views.serverRow(s, on, !!data.pulse?.on && data.pulse.alias === s.name));
}

function draw() {
  if (inMenu) return drawMenu();
  const mod = openMod(), run = at.startsWith("run:");
  pulse.guard(at === "servers" ? chosen.servers : undefined, inFilter(chosen.servers), data, act);
  if (at !== "requests") requests.leave();
  if (at === "once" && !chosen.once && !asking.draft() && !once.on()) at = "sites";
  if (at !== "once") once.leave();
  if (at !== "once" && at !== "sites") asking.clear();
  if (at === "tools") return drawTools();
  tools.leave();
  if (at === "requests") return drawRequests();
  if (at === "once") return drawOnce();
  if (!mod && !run && !isList()) at = "now";
  fadeReturned();
  if (at === "now") pickTrouble();
  const app = $("#app"), kind = mod || run ? "mod" : at === "sites" || at === "servers" ? at : "list";
  if (app && app.dataset.kind !== kind) {
    if (app.dataset.kind === "sites") sites.leave([$("#web-top"), $(".scroll"), $("aside")]);
    pulse.leave($("#live"));
    app.dataset.kind = kind;
    app.innerHTML = `<nav></nav><main class="${kind}-view"><section><header></header>${kind === "sites" ? '<div id="web-top"></div>' : ""}<div class="cols"></div><div class="scroll"></div><footer></footer></section>${kind === "mod" ? "" : kind === "servers" ? '<aside><div id="before"></div><div id="live"></div><div id="after"></div></aside>' : "<aside></aside>"}</main>`;
  }
  put($("nav"), views.nav(data, inner.find((x) => x.id === at)?.of ?? at, data.mac ? "\u2318K" : "Ctrl K"));
  if (mod) drawMod(mod);
  else if (run) drawRun(at.slice(4));
  else drawList();
}

/** Раздел инструментов рисует себя сам и один раз: перерисовка окна его полей не касается. */
function drawTools() {
  const app = $("#app");
  if (app && app.dataset.kind !== "tools") {
    app.dataset.kind = "tools";
    app.innerHTML = '<nav></nav><main class="mod-view"><section class="tools"></section></main>';
    const section = $(".tools");
    if (section) tools.listen(section);
  }
  put($("nav"), views.nav(data, inner.find((x) => x.id === at)?.of ?? at, data.mac ? "\u2318K" : "Ctrl K"));
  const section = $(".tools"), id = tools.has(chosen.tools) ? chosen.tools : undefined;
  if (section) tools.show(section, id, backLink(), { open: openTool, home: () => jump("tools"), toast, ask: (title, text, yes, run) => ask(title, text, yes, "danger", run) });
}

/** Запросы, как и инструменты, рисуют себя сами. */
function drawRequests() {
  const app = $("#app");
  if (app && app.dataset.kind !== "requests") {
    app.dataset.kind = "requests";
    app.innerHTML = '<nav></nav><main class="mod-view"><section class="requests"></section></main>';
  }
  put($("nav"), views.nav(data, at, data.mac ? "\u2318K" : "Ctrl K"));
  const section = $(".requests");
  if (section) requests.show(section, backLink(), { ask, toast });
}

/** Карточка сайта рисует себя сама, выбор в списке под ней не меняется. */
function drawOnce() {
  const app = $("#app");
  if (app && app.dataset.kind !== "once") {
    app.dataset.kind = "once";
    app.innerHTML = '<nav></nav><main class="mod-view"><section class="once"></section></main>';
  }
  put($("nav"), views.nav(data, "sites", data.mac ? "\u2318K" : "Ctrl K"));
  const section = $(".once"), want = chosen.once;
  chosen.once = undefined;
  if (want) once.fill(want, !!data.sites?.some((s) => s.name === want) || !!data.recent?.some((b) => b.host === want));
  if (section) once.show(section, backLink(), data, { act, redraw, toast, card: () => {} }, (name) => note("sites", name));
}

/** Инструмент из каталога или из другого инструмента: Назад вернет туда. @param {string} id */
function openTool(id) {
  trail.push(here());
  go("tools", id);
}

/** Верхняя беда выбрана сразу. Пока данные собираются, выбор идет за худшей, потом обновление его не трогает. */
function pickTrouble() {
  const list = data.troubles ?? [], lost = !list.some((t) => t.id === chosen.now), was = lost && returned?.left.view.troubles?.find((t) => t.id === chosen.now);
  // У того же объекта теперь другая беда: сервер не ответил или ответил снова.
  if (was && was.ref) chosen.now = list.find((t) => t.from === was.from && t.ref === was.ref)?.id ?? chosen.now;
  if ((lost && ![...list, ...gone()].some((t) => t.id === chosen.now)) || (!picked && !settled && !returned)) chosen.now = list[0]?.id;
  settled ||= data.summary.mood !== "asleep";
}

/** Итог разбора живет до ухода из раздела, а строка ушедшей беды еще и недолго. */
function fadeReturned() {
  if (!returned) return;
  if (at !== returned.at) { returned = null; return; }
  if (data.runs?.some((r) => r.busy)) returned.shown = Date.now();
  if (Date.now() - returned.shown > (gone().some((g) => g.id === chosen.now) ? ghostHeld : ghostKept)) returned = null;
}

/** @param {string} from @param {string | undefined} ref */
const note = (from, ref) => returned && noteOf(returned.left, data, from, ref);

/** @param {string} line */
function drawRun(line) {
  const r = data.runs?.find((x) => x.line === line), have = results[line];
  if (r?.at && have?.at !== r.at) {
    results[line] = { at: r.at, result: have?.result };
    fetch(`/api/run?${new URLSearchParams({ line })}`).then((x) => x.json()).then((result) => { results[line] = { at: r.at, result }; redraw(); });
  }
  const rep = have?.result?.report, v = rep?.verdict;
  put($("header"), `${backLink()}<h1 class="cut">${esc(line.replace(" --fast", ""))}</h1><span class="grow cut ${v?.level ?? ""}">${esc(v?.text)}</span>${r?.busy ? views.button("Остановить", "stop", "halt", [line]) : views.runButton("Повторить", line, "", "refresh")}`);
  put($(".cols"), "");
  put($(".scroll"), views.runPage(r, have?.result));
  put($("footer"), `<span>${r?.busy ? `выполняю, ${span((Date.now() - r.started) / 1000)}` : age(r?.at ?? 0)}</span>`);
}

/** @param {Mod} m */
function drawMod(m) {
  const v = m.report?.verdict;
  put($("header"), `${backLink()}<h1>${esc(m.report?.title || m.title)}</h1><span class="grow ${v?.level ?? ""}">${esc(v?.text)}</span>${views.button("Файл мода", "code", "source", [m.name])}`);
  put($(".scroll"), views.modPage(m));
  put($("footer"), foot(age(m.at)));
}

/** Чем разделы отличаются друг от друга. @returns {{ note: string, cols?: string, empty: string, card: string, hint: string, foot: string, error?: string, tool?: string }} */
function section() {
  const servers = data.servers ?? [], list = data.sites ?? [], id = chosen[spot()];
  /** @param {{ busy: boolean, at: number }[]} some @param {string} none */
  const state = (some, none) => {
    const waiting = some.filter((x) => x.busy).length;
    return waiting ? `проверяю, осталось ${waiting}` : some.some((x) => x.at) ? `данные ${ago(views.oldest(some))}` : none;
  };
  if (at === "now") {
    const t = data.troubles?.find((x) => x.id === id), g = t ? undefined : gone().find((x) => x.id === id);
    const busy = [...servers, ...list].some((x) => x.busy);
    return { note: "", cols: views.tiles(data), empty: data.summary.mood === "asleep" ? "Собираю данные..." : data.summary.mood === "blank" ? "Срочного нет" : "Замечаний нет", card: t ? views.troubleCard(data, t, note(t.from, t.ref)) : g ? views.ghostCard(data, g, note(g.from, g.ref)) : views.nothing(data.summary, busy), hint: "",
      foot: data.machine.at && data.portsAt ? `эта машина и порты: ${ago(Math.min(data.machine.at, data.portsAt))}` : "смотрю эту машину и порты", error: data.portsError,
      tool: busy ? "<button disabled>Проверяю...</button>" : `<button data-act="outside" data-args="[]" title="Проверить сайты и серверы" aria-label="Проверить сайты и серверы">${icon("refresh")}<span class="lbl">Сайты и серверы</span></button>` };
  }
  if (at === "ports") {
    const p = data.ports?.find((x) => x.id === id), old = views.forgotten(data).length;
    return { note: !data.portsAt || data.portsError ? "" : old ? `забытых ${old}` : "забытых нет", empty: data.portsError ? "Порты не прочитаны" : data.portsAt ? "Порты никто не слушает" : "Собираю порты...", card: p ? views.portCard(p) : "", hint: "Выбери порт слева", foot: age(data.portsAt), error: data.portsError };
  }
  if (at === "sites" && web.now() === "watch") return { note: "", empty: "", card: "", hint: "", foot: state(list, "проверить все"), error: data.sitesError,
    tool: `<button data-act="sites" data-args="[]" ${list.length && !list.some((x) => x.busy) ? "" : "disabled"}>${icon("refresh")}Проверить все</button><button data-site="add">${icon("plus")}Добавить</button>` };
  if (at === "sites" && web.now() !== "own") return { note: "", empty: "", card: "", hint: data.recent?.length ? "Выбери проверку слева" : "", foot: web.memory,
    tool: `<button data-forget-all ${data.recent?.length ? "" : "disabled"}>${icon("close")}Забыть все</button>` };
  if (at === "sites") {
    return { note: list.length ? `ОК ${list.filter((x) => x.group === 2).length}/${list.length}` : "", cols: list.length ? "<i></i><i></i><span>HTTP</span><span>SSL</span><span>Почта</span><span>Домен</span>" : "",
      empty: data.sitesError && !list.length ? "Список сайтов не прочитан" : data.sitesKnown ? "В списке пока нет сайтов" : "Читаю конфиг...", card: "", hint: list.length ? "Выбери сайт слева" : "",
      tool: `<button data-site="add" title="Добавить сайт" aria-label="Добавить сайт">${icon("plus")}Добавить</button><button data-site="daily" title="${esc(siteList.dailyTitle(data.daily))}" aria-label="${esc(siteList.dailyTitle(data.daily))}">${icon("clock")}<span class="lbl">${esc(siteList.dailyLabel(data.daily))}</span></button>`, foot: state(list, "проверить все"), error: data.sitesError };
  }
  if (at === "disk") {
    const d = data.disk, p = d.places?.find((x) => x.id === id);
    return { note: d.size ? `свободно ${bytes(d.free)}` : "", cols: views.measuring(d), empty: !d.known ? "Читаю прошлый замер..." : d.busy ? "Первый замер идет несколько минут" : "Диск еще не меряли",
      card: p ? views.placeCard(p) : views.diskCard(d, data.mac), hint: "", foot: d.busy ? d.at ? `прошлый замер ${ago(d.at)}` : "замера еще нет" : d.at ? `замер ${ago(d.at)}` : "нажми, чтобы померить", error: d.error,
      tool: d.busy ? views.button("Остановить", "stop", "disk-stop") : views.button(d.at ? "Померить заново" : "Померить", "refresh", "disk") };
  }
  if (at === "logins") {
    const l = data.logins?.find((x) => x.alias === id);
    return { note: "", cols: data.logins?.length ? "<span>вход</span><span>пользователь</span><span>роль в tim</span>" : "", empty: data.loginsError ? "Входы не прочитаны" : data.loginsKnown ? "В ~/.ssh/config нет записей Host" : "Читаю ~/.ssh/config...",
      card: l ? views.loginCard(l, data.logins ?? [], servers) : "", hint: "Выбери вход слева", foot: "~/.ssh/config", error: data.loginsError };
  }
  const off = !servers.length && data.logins?.some((l) => l.off);
  const fine = servers.length ? `${[`в порядке ${servers.filter((x) => x.group === 2).length} из ${servers.length}`, ...views.serverGaps(servers)].join(", ")}; ` : "";
  return { note: "", tool: `<button data-go="logins">${icon("lock")}Входы SSH</button>`, cols: "<i></i><span>полная проверка</span><span>диск</span><span>память</span><span>нагрузка</span>",
    empty: data.loginsError ? `Опрос остановлен: ${data.loginsError}` : off ? "Все входы отключены. Вернуть - Входы SSH" : data.serversKnown ? "Серверов нет: tim берет их из ~/.ssh/config" : "Читаю ~/.ssh/config...", card: "", hint: "Выбери сервер слева", foot: fine + state(servers, "нажми, чтобы опросить").replace(/^данные/, "полная проверка") };
}

function drawList() {
  const s = section(), cols = $(".cols"), scroll = $(".scroll"), title = places.find((x) => x.id === at)?.title;
  put($("header"), `${backLink()}${at === "now" ? views.summary(data) : `<h1>${title}</h1><span class="grow dim cut">${s.note}</span>`}<input id="filter" placeholder="Фильтр" spellcheck="false" autocomplete="off">${s.tool ?? ""}`);
  if (cols) cols.className = `cols ${at === "now" ? "tiles" : at === "sites" ? "site" : at === "disk" ? "measuring" : at === "logins" ? "login" : "server"}`;
  put(cols, s.cols ?? "");
  const top = $("#web-top"), part = at === "sites" ? web.now() : "", main = $("main");
  if (main) main.dataset.tab = part;
  if (top) {
    asking.sync(data, { act, redraw, toast, card: () => { once.turn(""); follow("once"); } });
    web.drawTop(top, data, showPart);
  }
  if (part === "watch" && scroll) web.drawWatch(scroll, data, redraw);
  else if (part && part !== "own" && scroll) web.drawRecent(scroll, web.found(data, filter.toLowerCase()), chosen[spot()], !!filter);
  else if (at === "sites" && scroll) sites.drawRows(scroll, sites.found(data, filter.toLowerCase()), chosen.sites, filter ? "Ничего не нашлось" : s.empty, !filter && data.sitesKnown && !data.sitesError, filter ? [] : data.sitesOdd ?? []);
  else put(scroll, groups().map((g) => `<div class="head">${g.title}<i>${(g.count ?? g.ids.length) || ""}</i></div>${g.rows.join("")}`).join("") || `<div class="empty">${esc(filter ? "Ничего не нашлось" : s.empty)}</div>`);
  const aside = $("aside"), card = `${spot()} ${chosen[spot()]}`;
  const one = data.sites?.find((x) => x.name === chosen.sites);
  if (part && part !== "own" && aside) web.drawBrief(aside, web.found(data).find((b) => b.host === chosen[spot()]), s.hint);
  else if (at === "sites" && aside) sites.drawCard(aside, one, !!one && !!data.stars?.includes(one.name), one ? note("sites", one.name) || null : null, s.hint, data.sitesLog, redraw);
  else if (at === "servers") drawServer(s.hint);
  else put(aside, s.card || `<div class="empty">${s.hint}</div>`);
  if (aside && aside.dataset.card !== card) { aside.dataset.card = card; aside.scrollTop = 0; }
  put($("footer"), part === "recent" || part === "reports" ? `<span class="cut">${esc(s.foot)}</span>` : foot(s.foot, s.error));
  stir();
}

/** Вкладка раздела "Веб": у каждой свой список, фильтр прежнего ей не нужен. @param {string} id */
function showPart(id) {
  if (web.now() === id) return;
  web.turn(id);
  filter = "";
  draw();
  const input = /** @type {HTMLInputElement | null} */ ($("#filter")), scroll = $(".scroll");
  if (input) input.value = "";
  if (scroll) scroll.scrollTop = 0;
}

/** @param {string} [name] */
const inFilter = (name = "") => name.toLowerCase().includes(filter.toLowerCase());

/** Карточка сервера: наблюдение в середине живет своей жизнью, остальное вокруг него. @param {string} hint */
function drawServer(hint) {
  const id = chosen.servers, s = data.servers?.find((x) => x.name === id), box = $("#live"), live = data.pulse?.alias === id ? data.pulse : undefined;
  const [before, after] = s ? views.serverAround(s, data.logins, note("servers", s.name) || null) : id && live ? views.serverGone(id) : [`<div class="empty">${hint}</div>`, ""];
  put($("#before"), before);
  if (box && id && (s || live)) pulse.draw(box, id, live, data.pulseGate, data.logins?.find((l) => l.alias === id), !s ? "Через этот вход tim сейчас на сервер не ходит" : inFilter(id) ? "" : "Сервер скрыт фильтром", act, redraw);
  else pulse.leave(box);
  put($("#after"), after);
}

const still = matchMedia("(prefers-reduced-motion: reduce)");
let mood = "";
/** Слэш подпрыгивает, когда меняется настроение. */
function stir() {
  const now = data.summary.mood, was = mood;
  mood = now;
  if (was && was !== now && !still.matches) $(".slash")?.animate([{ translate: "0 0" }, { translate: "0 -4px" }, { translate: "0 0" }], { duration: 160, easing: "ease-out" });
}
/** И изредка моргает, если есть чем. */
function blink() {
  const el = still.matches || document.hidden ? null : $(".slash");
  el?.classList.toggle("shut", !!data.summary.blink);
  setTimeout(() => el?.classList.remove("shut"), 130);
}

/** @param {string} text @param {string} error */
const foot = (text, error = "") => `<a role="button" tabindex="0" data-refresh title="Обновить">${icon("refresh")}<span>${esc(text)}</span></a><span class="bad cut">${esc(error)}</span>`;

function drawMenu() {
  const app = $("#app");
  if (!app) return;
  app.className = "menu";
  put(app, views.trayMenu(data));
  stir();
  const h = Math.ceil(app.lastElementChild?.getBoundingClientRect().bottom ?? 0) + 8;
  if (h !== menuHeight) act("fit", String(menuHeight = h));
}

/** Разборы по запросу: набранная команда, подходящие по имени или все для домена. @returns {Hit[]} */
function commandHits() {
  const query = (search?.query ?? "").trim().replace(/^tim\s+/, ""), [name = "", ...rest] = query.split(/\s+/), list = data.commands ?? [];
  const base = { icon: views.lineIcon(query), kind: "Разобрать", go: /** @type {[string]} */ ([""]) };
  /** @param {string} line @param {string} note @returns {Hit} */
  const run = (line, note) => ({ ...base, title: line, icon: views.lineIcon(line), note, does: `выполнить tim ${line}`, run: line });
  /** @param {{ name: string, arg?: string, hint: string }} c @returns {Hit} */
  const type = (c) => ({ ...base, title: `${c.name} ${c.arg}`, icon: views.lineIcon(c.name), note: c.hint, does: "вписать команду", type: `${c.name} ` });
  if (/^[^\s/]+\.[a-z\u0430-\u044f]{2,}$/i.test(query)) return [...["domain", "mail", "audit", "cert"].map((c) => run(c === "domain" ? `${c} ${query} --fast` : `${c} ${query}`, "разбор")), /** @type {Hit} */ ({ icon: "check", title: `Разовая проверка ${query}`, note: "без списка", kind: "Разобрать", does: "открыть и вписать имя, в сеть не ходит", go: ["once", query] })];
  const exact = list.find((c) => c.name === name);
  if (exact) return [rest.length || !exact.arg ? { ...run([name, ...rest].join(" "), exact.hint), typed: true } : type(exact)];
  if (rest.length || name.length < 2) return [];
  return list.filter((c) => c.name.startsWith(name) || c.hint.toLowerCase().includes(name.toLowerCase())).slice(0, 4).map((c) => c.arg ? type(c) : run(c.name, c.hint));
}

/** Насколько похоже имя: целиком, с начала, внутри; 0 - слова нашлись только в описании. @param {string} title @param {string} q */
function near(title, q) {
  const t = title.toLowerCase();
  return t === q ? 3 : t.startsWith(q) ? 2 : t.includes(q) ? 1 : 0;
}

/** Сначала то, что лежит под рукой, разборы последними: они ходят в сеть и сами не запускаются. @returns {Hit[]} */
function hits() {
  const q = (search?.query ?? "").trim().toLowerCase(), words = q.split(/\s+/).filter(Boolean), list = data.troubles ?? [];
  /** @type {Hit[]} */
  const spots = [...places.filter((s) => s.id !== "once").map((s) => /** @type {Hit} */ ({ icon: s.icon, title: s.title, note: "раздел", kind: "Разделы", does: "открыть раздел", go: [s.id] })),
    ...(data.mods ?? []).map((m) => /** @type {Hit} */ ({ icon: m.icon, title: m.title, note: "мод", kind: "Разделы", does: "открыть отчет", go: [`mod:${m.name}`] }))];
  /** @param {Trouble} t @param {string} kind @returns {Hit} */
  const trouble = (t, kind) => ({ icon: "pulse", level: t.level, title: t.title, note: t.text, kind, does: "показать причину", text: `${t.title} ${t.text} ${t.why ?? ""}`, go: ["now", t.id] });
  if (!words.length) return [...views.urgent(data).slice(0, 5).map((t) => trouble(t, views.troubleGroups[0] ?? "")), ...spots.filter((p) => p.go[0] !== "logins")].slice(0, 10);

  /** @param {string} from @param {string} ref @param {string} ic @param {string} what @param {string} title @param {string} state @param {string} more @returns {Hit} */
  const thing = (from, ref, ic, what, title, state, more = "") => {
    const t = list.find((x) => x.from === from && x.ref === ref);
    return { icon: ic, level: t?.level, title, note: t && from === "sites" ? t.text : `${what}, ${t?.text ?? state}`, kind: "Найдено", does: `открыть карточку: ${what}`, text: `${title} ${t?.text ?? ""} ${more}`, go: [from, ref] };
  };
  const local = tools.search(words).map((t) => /** @type {Hit} */ ({ icon: "tools", title: t.title, note: t.hint, kind: "Инструменты", does: "открыть инструмент", go: ["tools", t.id], near: Math.max(near(t.title, q), t.id === q ? 3 : 0) })).sort((a, b) => (b.near ?? 0) - (a.near ?? 0)).slice(0, 5);
  const own = ["sites", "servers", "ports"];
  const found = [
    ...(data.sites ?? []).map((s) => thing("sites", s.name, "globe", "сайт", s.name, (sites.groups[s.group] ?? "").toLowerCase(), views.troublesOf(s))),
    ...(data.servers ?? []).map((s) => thing("servers", s.name, "server", "сервер", s.name, (views.serverGroups[s.group] ?? "").toLowerCase(), views.troublesOf(s))),
    ...(data.logins ?? []).filter((l) => !data.servers?.some((s) => s.name === l.alias)).map((l) => /** @type {Hit} */ ({ icon: "lock", title: l.alias, note: `вход SSH, ${l.off ? "отключен" : l.git ? "git" : "запасной"}`, kind: "Найдено", does: "открыть запись", text: `${l.alias} ${l.host ?? ""}`, go: ["logins", l.alias] })),
    ...(data.ports ?? []).map((p) => thing("ports", p.id, "plug", `порт ${p.ports[0]}`, p.project, p.kind, views.portText(p))).map((h, i) => ({ ...h, near: data.ports?.[i]?.ports.includes(Number(q)) ? 3 : 0 })),
    ...list.filter((t) => !own.includes(t.from)).map((t) => trouble(t, "Найдено")),
    ...spots.map((p) => ({ ...p, kind: "Найдено", text: `${p.title} ${p.go[0]}${p.go[0] === "sites" ? " сайты разовая проверка мониторинг недавние отчеты" : ""}` })),
  ].filter((h) => words.every((w) => h.text?.toLowerCase().includes(w))).map((h) => ({ ...h, near: Math.max(h.near ?? 0, near(h.title, q)) })).sort((a, b) => b.near - a.near).slice(0, maxFound);
  const runs = commandHits(), command = q.replace(/^tim\s+/, "").split(/\s+/)[0];
  // Набранное имя команды - явный выбор, оно выше похожих находок.
  const named = (data.commands ?? []).some((c) => c.name === command) && found[0]?.near !== 3;
  // Названный инструмент выше похожих находок, но не выше команды с тем же именем.
  if (local[0]?.near === 3 && !named && found[0]?.near !== 3) return [...local, ...found, ...runs];
  return named ? [...runs, ...found, ...local] : [...found, ...local, ...runs];
}

/** @param {Hit} h */
const keyOf = (h) => h.run ?? h.type ?? h.go.join(" ");

function drawHits() {
  if (!search) return;
  const list = search.shown = hits(), first = list[0];
  let pos = list.findIndex((h) => keyOf(h) === search?.pick);
  if (pos < 0 && search.pick) search.lost = true;
  // Разбор ходит в сеть, поэтому сам выбирается, только когда набрано имя команды.
  if (pos < 0 && !search.lost && first && (!first.run || first.typed)) pos = 0;
  const on = list[pos];
  search.pick = on ? keyOf(on) : "";
  put($(".hits"), list.map((h, i) => `${h.kind !== list[i - 1]?.kind ? `<div class="head">${h.kind}</div>` : ""}<div class="row ${i === pos ? "on" : ""}" data-hit="${esc(keyOf(h))}"><span class="ic ${h.level ?? "dim"}">${icon(h.icon)}</span><span class="cut">${esc(h.title)}</span><span class="dim cut">${esc(h.note)}</span></div>`).join("") || '<div class="empty">Ничего не нашлось</div>');
  const last = search.back && returned ? noteOfRun(returned.left, data, search.back) : null;
  put($(".last"), last ? `<span class="cut ${last.note.tone}">${esc(`${last.ref}: ${last.note.lines.map((l) => l.text).join(", ")}`)}</span>` : "");
  put($(".does"), `<span class="cut">${on ? `<b>Enter</b> ${esc(on.does)}` : list.length ? "Выбери стрелками, что открыть" : ""}</span><span><b>Esc</b> закрыть</span>`);
}

/** Где стояли, когда открылось окошко. @type {Element | null} */
let stood = null;
/** @param {string} html */
function popup(html) {
  const over = $("#over"), was = covered();
  search = confirmed = null;
  if (html && !was) stood = document.activeElement;
  put(over, "");
  put(over, html);
  if (!html && was && stood instanceof HTMLElement && stood.isConnected) stood.focus();
}
const close = () => popup("");

function find(query = "", pick = "", back = "") {
  popup('<div class="box" role="dialog" aria-modal="true"><input id="query" placeholder="Порт, сайт, сервер, мод или команда: mail example.com" spellcheck="false" autocomplete="off"><div class="last" role="status"></div><div class="hits"></div><div class="does"></div></div>');
  search = { query, pick, shown: [], back };
  const input = /** @type {HTMLInputElement | null} */ ($("#query"));
  if (input) input.value = query;
  drawHits();
  input?.focus();
}

/** @param {string} title @param {string} text @param {string} yes @param {string} cls @param {() => void} run */
function ask(title, text, yes, cls, run) {
  popup(`<div class="box ask" role="dialog" aria-modal="true"><h1>${esc(title)}</h1><div class="text">${esc(text)}</div><div class="end"><button data-close>Отмена</button><button class="${cls}" data-yes>${esc(yes)}</button></div></div>`);
  confirmed = run;
  // Каждый вопрос что-то запускает или останавливает, поэтому случайный Enter отменяет.
  $("#over [data-close]")?.focus();
}

/** @param {string} title @param {string} text @param {string} [copy] что скопировать, если не весь текст */
function result(title, text, copy = text) {
  popup(`<div class="box ask" role="dialog" aria-modal="true"><h2 class="sel">${esc(title)}</h2><pre class="mono sel">${esc(text)}</pre><div class="end">${views.button("Скопировать", "", "copy", [copy])}<button data-close>Закрыть</button></div></div>`);
  $("#over [data-close]")?.focus();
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

/** @returns {Place} */
const here = () => ({ at, id: at === "once" ? asking.named() : chosen[spot()], tab: web.now(), filter, scroll: $(".scroll")?.scrollTop ?? 0, search,
  // Стоят на ушедшей беде: сравнивать и дальше надо с тем временем, когда она была.
  left: returned && gone().some((g) => g.id === chosen.now) ? returned.left : { since: Date.now(), view: data } });

/** @param {Place} p */
const alive = (p) => places.some((s) => s.id === p.at) || !!data.mods?.some((m) => `mod:${m.name}` === p.at) || !!data.runs?.some((r) => `run:${r.line}` === p.at);

function backLink() {
  while (trail.length && !alive(/** @type {Place} */ (trail.at(-1)))) trail.pop();
  const p = trail.at(-1);
  const up = inner.find((x) => x.id === at);
  if (!p) return up ? `<button class="back" data-go="${up.of}">${icon("back")}<span class="cut">${sections.find((s) => s.id === up.of)?.title}</span></button>` : "";
  const title = p.search ? p.search.query.trim() ? `Поиск: ${p.search.query.trim()}` : "Поиск" : p.at === "tools" ? tools.name(p.id) : p.at === "once" ? p.id ?? "" : places.find((s) => s.id === p.at)?.title ?? data.mods?.find((m) => `mod:${m.name}` === p.at)?.title ?? p.at.slice(4).replace(" --fast", "");
  return `<button class="back" data-back title="Назад (Esc)">${icon("back")}<span class="cut">${esc(title)}</span></button>`;
}

/** Уход из запросов стирает несохраненное: сначала вопрос. Верно, если идти дальше должен ответ на него. @param {string} to @param {() => void} next */
function kept(to, next) {
  const lose = at === "requests" && to !== at ? requests.losing() : "";
  if (lose) ask("Уйти из запросов?", lose, "Уйти", "danger", () => { requests.leave(); next(); });
  return !!lose;
}

/** На то же место; из находки поиска - в поиск с тем же запросом. */
function back() {
  if (trail.length && kept("", back)) return;
  const p = trail.pop(), line = at.startsWith("run:") ? at.slice(4) : "";
  if (!p) return;
  close();
  ({ at, filter } = p);
  if (at === "sites") web.turn(p.tab);
  chosen[spot()] = p.id;
  picked = true;
  returned = { left: p.left, at, id: p.id, shown: Date.now() };
  draw();
  const input = /** @type {HTMLInputElement | null} */ ($("#filter")), scroll = $(".scroll");
  if (input) input.value = filter;
  if (scroll) scroll.scrollTop = p.scroll;
  if (at !== "tools" && at !== "requests" && at !== "once") blur();
  if (p.search) find(p.search.query, p.search.pick, line);
}

/** Переход из содержимого: Esc вернет сюда. @param {string} section @param {string} [id] @param {Place} [origin] */
function follow(section, id, origin = here()) {
  if (kept(section, () => follow(section, id, origin))) return;
  if (section !== origin.at || origin.search || (section === "tools" && id !== origin.id)) trail.push(origin);
  go(section, id);
}

/** Переход из меню слева, по цифре или от значка: возвращаться некуда. @param {string} section @param {string} [id] */
function jump(section, id) {
  if (kept(section, () => jump(section, id))) return;
  const past = trail.splice(0);
  if (section === "tools") chosen.tools = id;
  go(section, id, past);
}

/** Из списка в карточку: из отчетов - сразу к отчету. @param {string} name */
function openCard(name) {
  once.turn(web.now() === "reports" ? "report" : "");
  follow("once", name);
}

/** @param {string} line */
function run(line) {
  from = here();
  act("run", line);
}

/** Из разбора в раздел, откуда его открыли: итог виден и без кнопки Назад. @param {string} section @param {string} [id] @param {Place[]} [past] */
function go(section, id, past = trail) {
  close();
  const moved = section !== at, p = at.startsWith("run:") ? past.findLast((x) => x.at === section) : undefined;
  at = section;
  if (p && isList()) returned = { left: p.left, at, id: id ?? p.id, shown: Date.now() };
  if (id && at === "sites") web.turn("own");
  if (id) { chosen[spot()] = id; picked = true; }
  if (moved || id) filter = "";
  draw();
  if (section === "tools" || section === "requests" || section === "once") return;
  const input = /** @type {HTMLInputElement | null} */ ($("#filter")), scroll = $(".scroll");
  if (input) input.value = filter;
  if (moved && scroll) scroll.scrollTop = 0;
  blur();
  if (id) $(".scroll .row.on")?.scrollIntoView({ block: "center" });
}

/** Кто ходит клавишами, тот остается, где был; поле ввода отпускается всегда. */
function blur() {
  const el = document.activeElement;
  if (el instanceof HTMLElement && (el instanceof HTMLInputElement || !root.classList.contains("keys"))) el.blur();
}

/** WebKit по Tab обходит только поля ввода, поэтому обход свой; в окошке он не выходит наружу. @param {number} by */
function tab(by) {
  const list = [...document.querySelectorAll(`${covered() ? "#over" : "#app"} :is(button:not(:disabled), input, textarea, select, [tabindex="0"])`)].filter((x) => x.getClientRects().length);
  const i = list.indexOf(/** @type {Element} */ (document.activeElement)), next = list[i < 0 ? (by > 0 ? 0 : list.length - 1) : (i + by + list.length) % list.length];
  root.classList.add("keys");
  if (next instanceof HTMLElement) next.focus();
}

/** @param {number} by */
function step(by) {
  if (search) {
    const list = search.shown, i = list.findIndex((h) => keyOf(h) === search?.pick), h = list[Math.max(0, Math.min(i + by, list.length - 1))];
    search.pick = h ? keyOf(h) : "";
    search.lost = false;
    drawHits();
    return $(".hits .on")?.scrollIntoView({ block: "nearest" });
  }
  if (!isList() || confirmed) return;
  const ids = groups().flatMap((g) => g.ids), i = ids.indexOf(chosen[spot()] ?? "");
  picked = true;
  chosen[spot()] = ids[i < 0 ? 0 : Math.max(0, Math.min(i + by, ids.length - 1))];
  draw();
  const row = $(".scroll .row.on");
  row?.scrollIntoView({ block: "nearest" });
  if (document.activeElement?.matches(".scroll .row")) row?.focus();
}

const refresh = () => { const m = openMod(); return at === "once" ? once.again() : at.startsWith("run:") ? act("run", at.slice(4)) : m ? act("mod", m.name) : at === "sites" && web.now() !== "own" && web.now() !== "watch" ? undefined : act(at); };

/** @param {string} id */
function askStop(id) {
  const p = data.ports?.find((x) => x.id === id);
  if (p) ask(`Остановить ${p.project}?`, `${p.container ? "Контейнер" : p.kind}, порт ${p.ports.join(", ")}${p.container ? "" : `, процесс ${p.pid}`}${p.neighbour ? `\nНа этом порту останется ${p.neighbour}` : ""}\n${p.command.slice(0, 200)}`, "Остановить", "danger", () => act("stop", p.id));
}

/** @param {string} kind @param {string} id */
function openLogin(kind, id) {
  const l = data.logins?.find((x) => x.alias === id);
  if (l) logins.open(kind === "drop" ? "drop" : "edit", l, { popup, result });
}

/** @param {string} where номер блока и шага: 0:1 */
function askStep(where) {
  const m = openMod(), [b = 0, i = 0] = where.split(":").map(Number);
  const s = m?.report?.blocks?.filter((x) => x.next)[b]?.next?.[i];
  if (m && s) ask(s.text || "Выполнить команду?", s.command, "Выполнить", "", () => act("step", m.name, String(b), String(i), s.command));
}

const accept = () => { const run = confirmed; close(); run?.(); };
/** @param {string} [key] */
const openHit = (key = search?.pick) => { const h = search?.shown.find((x) => keyOf(x) === key); if (!h) return;
  const input = /** @type {HTMLInputElement | null} */ ($("#query"));
  if (h.type && input) { input.value = h.type; search = { query: h.type, pick: "", shown: [] }; input.focus(); return drawHits(); }
  if (h.run) { run(h.run); return close(); }
  follow(...h.go);
};
/** @param {string} line */
const askRun = (line) => ask("Выполнить команду?", `tim ${line}\nОна может что-то изменить на этой машине или на сервере.`, "Выполнить", "danger", () => act("run", line, "sure"));
/** Раздел, о котором Go только что сообщил: сначала данные, потом переход. @param {string} section */
const open = async (section) => {
  const origin = from ?? here();
  from = null;
  await pull();
  follow(section, undefined, origin);
};

// Перерисовка под нажатой кнопкой мыши подменила бы строку, и клик ушел бы не туда.
let held = false, late = false;
function redraw() {
  if (held) { late = true; return; }
  draw();
  drawHits();
}
const release = () => setTimeout(() => { held = false; if (late) { late = false; redraw(); } });

/** Номер последнего запроса и последнего показанного: ответы приходят не по порядку, старый не заменит новый. */
let asked = 0, shown = 0;
async function pull() {
  const turn = ++asked, fresh = await (await fetch("/api/view")).json();
  if (turn < shown) return;
  shown = turn;
  data = fresh;
  root.classList.toggle("mac", data.mac && !inMenu);
  redraw();
}

document.addEventListener("click", (e) => {
  if (!(e.target instanceof Element)) return;
  if (e.target.id === "over") return close();
  const t = e.target.closest("[data-run],[data-act],[data-row],[data-go],[data-find],[data-refresh],[data-stop],[data-step],[data-hit],[data-yes],[data-close],[data-back],[data-login],[data-log],[data-site],[data-star],[data-forget],[data-forget-all]");
  if (!(t instanceof HTMLElement)) return;
  const d = t.dataset;
  if (d.run) run(d.run);
  else if (d.act) act(d.act, ...JSON.parse(d.args ?? "[]"));
  else if (d.row) { picked = true; chosen[spot()] = d.row; blur(); draw(); }
  else if (d.go) { if (d.go === "once") once.turn(d.tab ?? ""); (t.closest("nav, .back") ? jump : follow)(d.go, d.id); }
  else if (d.star) asking.order("star", { name: d.star });
  else if (d.forget) asking.order("forget", { name: d.forget });
  else if ("forgetAll" in d) ask("Забыть разовые проверки?", `${count(data.recent?.length ?? 0, "имя", "имени", "имен")} вместе с итогами, сравнением и отчетами. Свои сайты и их история останутся.`, "Забыть", "danger", () => asking.order("clear"));
  else if (d.login) openLogin(d.login, d.id ?? "");
  else if (d.site) siteList.open(d.site, d.id ?? "", data, { popup, result, act, pick: (name) => { chosen.sites = name; if (at === "sites") web.turn("own"); draw(); } });
  else if (d.log) { sites.flip(d.log); draw(); }
  else if ("back" in d) back();
  else if (d.stop) askStop(d.stop);
  else if (d.step) askStep(d.step);
  else if (d.hit) openHit(d.hit);
  else if ("find" in d) find();
  else if ("refresh" in d) refresh();
  else if ("yes" in d) accept();
  else close();
});
document.addEventListener("input", (e) => {
  if (!(e.target instanceof HTMLInputElement)) return;
  if (e.target.id === "query") { search = { query: e.target.value, pick: "", shown: [] }; drawHits(); }
  if (e.target.id === "filter") { filter = e.target.value; draw(); }
});
document.addEventListener("keydown", (e) => {
  if (inMenu || e.defaultPrevented) return;
  const command = data.mac ? e.metaKey : e.ctrlKey, el = document.activeElement;
  // На выбранной строке Enter ведет дальше, в карточку.
  const row = at === "sites" && !covered() && el instanceof HTMLElement && el.dataset.row === chosen[spot()] ? el.dataset.row : undefined;
  const press = row && e.code === "Enter" ? () => { if (!e.repeat) openCard(row); } : el instanceof HTMLElement && el.matches("a, .row, .tile") ? () => el.click() : undefined;
  if (at === "tools" && !covered() && tools.key(e, command)) return;
  if (at === "requests" && !covered() && requests.key(e, command)) return;
  /** @type {Record<string, (() => unknown) | undefined>} */
  const keys = command
    ? { KeyK: () => search ? close() : find(), KeyF: () => $("#filter")?.focus(), KeyR: refresh, BracketLeft: () => covered() ? close() : back(), ...Object.fromEntries(sections.map((s, i) => [`Digit${i + 1}`, () => jump(s.id)])) }
    : { ArrowUp: () => step(-1), ArrowDown: () => step(1), Escape: () => covered() ? close() : at === "once" ? trail.length ? back() : jump("sites") : el instanceof HTMLInputElement ? blur() : back(), Tab: () => tab(e.shiftKey ? -1 : 1), Enter: search ? () => { if (!e.repeat) openHit(); } : press, Space: press };
  const run = keys[e.code];
  if (run) { e.preventDefault(); run(); }
});
addEventListener("pointerdown", () => { held = true; root.classList.remove("keys"); });
for (const name of ["pointerup", "pointercancel", "blur"]) addEventListener(name, release);
document.addEventListener("dblclick", (e) => {
  const row = at === "sites" && e.target instanceof Element ? e.target.closest(".scroll [data-row]") : null;
  if (row instanceof HTMLElement && row.dataset.row) return openCard(row.dataset.row);
  if (e.target instanceof Element && data.mac && e.target.closest("#bar, header") && !e.target.closest("button, input, select")) act("zoom");
});
setInterval(redraw, 5000);
setInterval(blink, 9000);
setInterval(() => { if (at === "servers" && data.pulse?.on || at === "disk" && data.disk.busy || data.runs?.some((r) => r.busy && at === `run:${r.line}`)) redraw(); }, 1000);

// Файл, брошенный мимо инструмента, не должен открыться вместо страницы.
for (const type of ["dragover", "drop"]) document.addEventListener(type, (e) => { if (e instanceof DragEvent && e.dataTransfer?.types.includes("Files")) e.preventDefault(); });

/** Закрывают окно или программу, а в них есть незаконченное. @param {string} how */
const askLeave = (how) => {
  const lose = [album.busy() && "Картинки еще сжимаются. Готовые останутся в папке, остальные сжаты не будут.", requests.losing()].filter(Boolean).join("\n"), done = how === "quit" ? "выйти" : "закрыть";
  if (!lose) return act(`${how}-sure`);
  ask(album.busy() ? "Остановить очередь картинок?" : how === "quit" ? "Выйти из tim?" : "Закрыть окно?", lose, album.busy() ? `Остановить и ${done}` : done.charAt(0).toUpperCase() + done.slice(1), "danger", () => act(`${how}-sure`));
};
/** Окно закрыли: ни набранного, ни имен разовых проверок в нем не остается, в том числе в поле и на пути назад. */
function wipeWeb() {
  once.wipe();
  web.turn("own");
  if (search || $(".site-box")) close();
  trail.length = 0;
  returned = from = null;
  for (const k of ["once", "web:recent", "web:reports"]) delete chosen[k];
  data = { ...data, once: undefined, recent: null, stars: null };
  if (at === "once") at = "sites";
  if (at === "sites") {
    filter = "";
    const input = /** @type {HTMLInputElement | null} */ ($("#filter"));
    if (input) input.value = "";
  }
  draw();
}
window.tim = { wipe: () => { tools.wipe(); requests.wipe(); wipeWeb(); }, pictures: tools.pictures, dropped: tools.dropped, askStop: askLeave, pull, open, askRun, find: () => find(), go: jump, toast, result };
pull();
