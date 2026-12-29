// Обзор карточки: все, что известно о сайте, на одной странице. Разовую проверку, разбор домена и аудит ведет Go, здесь
// их только складывают: у каждой части свое время, а чего не собрали, так и сказано.
import { h } from "./vendor/preact/index.js";
import * as ask from "./ask.js";
import { glyph, stamp } from "./ask.js";
import * as explore from "./explore.js";
import { count, span } from "./html.js";
import * as runs from "./runs.js";
import { scheme } from "./scheme.js";

/** @import { Finding, Once, OverviewEvent, Result, Run, ServerRow, SiteLook, Tile, View } from "./types.js" */
/** Часть обзора: line - чей это итог, again - чем спросить снова.
 * @typedef {{ line: string, again: string, run?: Run, result?: Result, busy: boolean, error: string }} Part */
/** @typedef {{ domain: Part, guard: Part }} Parts */

const fixesShown = 6, serversShown = 10, eventsShown = 6, valuesShown = 3;
/** Плитка: имя, значок, чья она и куда ведет. @type {{ id: string, title: string, icon: string, from: "once" | keyof Parts, to: string }[]} */
const tiles = [
  { id: "site", title: "Сайт", icon: "globe", from: "once", to: "http" }, { id: "cert", title: "Сертификат", icon: "lock", from: "once", to: "ssl" },
  { id: "domain", title: "Домен", icon: "book", from: "domain", to: "domain" }, { id: "mail", title: "Почта", icon: "mail", from: "domain", to: "mail" },
  { id: "dns", title: "DNS", icon: "server", from: "domain", to: "dns" }, { id: "guard", title: "Безопасность", icon: "shield", from: "guard", to: "" },
  { id: "ports", title: "Порты", icon: "plug", from: "domain", to: "domain" }, { id: "lists", title: "Черные списки", icon: "hide", from: "domain", to: "domain" },
  { id: "speed", title: "Скорость", icon: "pulse", from: "once", to: "speed" }, { id: "seo", title: "SEO", icon: "search", from: "once", to: "seo" },
  { id: "tech", title: "Технологии", icon: "code", from: "domain", to: "domain" }, { id: "names", title: "Поддомены", icon: "steps", from: "domain", to: "domain" },
];
const rank = { bad: 0, warn: 1, info: 2, skip: 3, ok: 4 };
/** Что раскрыли на этой карточке. @type {Set<string>} */
const opened = new Set();

export const wipe = () => opened.clear();

/** @param {Run[]} list @param {string} host */
const guardOf = (list, host) => list.find((r) => r.line === `audit ${host}` || r.line === `audit ${host} --gentle`);

/** @param {Once} o @param {View} v @param {() => void} redraw @returns {Parts} */
function gather(o, v, redraw) {
  const list = v.runs ?? [], dom = explore.now(o.domain, list), run = dom.run ?? dom.other?.run, guard = guardOf(list, o.host);
  /** @param {string} line @param {Run | undefined} r @param {string} [again] @returns {Part} */
  const part = (line, r, again = line) => ({ line, again, run: r, result: runs.result(line, r, redraw), busy: !!r?.busy, error: r && !r.busy ? r.error ?? "" : "" });
  return { domain: part(run?.line ?? dom.line, run), guard: part(guard?.line ?? o.audit, guard, o.audit) }; // сайт мог стать чужим или своим
}

/** Идет хоть одна часть: секунды на экране должны идти. @param {View} v */
export const busy = (v) => !!v.once && (explore.busy(v) || !!guardOf(v.runs ?? [], v.once.host)?.busy);

/** @param {Run | undefined} r */
const going = (r) => span((Date.now() - (r?.started ?? Date.now())) / 1000);

/** Что идет и чего нет. @param {Once} o @param {Parts} p @param {ask.Host} host */
function progress(o, p, host) {
  const parts = /** @type {[string, Part][]} */ ([["домен целиком", p.domain], ["безопасность", p.guard]]);
  const run = parts.filter(([, x]) => x.busy), rest = parts.filter(([, x]) => !x.busy && (x.error || !x.result));
  if (run.length) return h("div", { key: "going", class: "o-cap" }, h("div", { class: "o-wait info", role: "status" }, h("i", { class: "dot pulse" }), h("span", null, `Собираю: ${run.map(([name, x]) => `${name}, ${going(x.run)}`).join("; ")}`)),
    h("button", { id: "once-halt", onClick: () => { for (const [, x] of run) host.act("halt", x.line); } }, glyph("stop"), "Остановить"));
  if (!rest.length || o.busy) return null;
  const failed = rest.filter(([, x]) => x.error);
  return h("div", { key: "rest", class: "o-cap ov-rest" }, h("div", null,
    h("div", null, failed.length ? failed.map(([name, x]) => `Не собрано: ${name}. ${x.error}`).join("; ") : `Еще не собрано: ${rest.map(([name]) => name).join(" и ")}`),
    h("div", { class: "small dim" }, rest.some(([, x]) => x === p.domain) ? "Схема, серверы с портами, черные списки и история. Имя домена узнают crt.sh, Shodan и другие сервисы, займет около минуты" : "Заголовки, куки и забытые файлы. Займет до минуты")),
    h("button", { id: "once-rest", onClick: () => { for (const [, x] of rest) host.act("run-here", x.again); } }, glyph("search"), "Собрать остальное"));
}

/** Разбор знает о почте и DNS больше, но только если узнал. @param {Once} o @param {Parts} p @param {string} id @returns {Tile | undefined} */
function known(o, p, id) {
  const quick = o.tiles?.find((t) => t.id === id), deep = (id === "guard" ? p.guard : p.domain).result?.overview?.tiles?.find((t) => t.id === id);
  return deep && (deep.level !== "skip" || !quick) ? deep : quick;
}

/** @param {Once} o @param {Parts} p @param {(id: string) => void} pick */
const board = (o, p, pick) => h("div", { key: "board", class: "ov-board", role: "group", "aria-label": "Коротко обо всем" }, tiles.map((t) => {
  const got = known(o, p, t.id), part = t.from === "once" ? undefined : p[t.from], wait = part ? part.busy : o.busy, level = got?.level ?? "skip";
  const value = got?.value ?? (wait ? "собираю..." : part?.error ? "не вышло" : "не собрано");
  /** @type {Record<string, unknown>} */
  const go = t.to ? { onClick: () => pick(t.to) } : part?.run ? { "data-go": `run:${part.line}` } : { disabled: true };
  return h("button", { key: t.id, class: `ov-tile ${got ? "" : "none"}`, "data-tile": t.id, title: got?.note || undefined, ...go },
    h("span", { class: "ov-name" }, glyph(t.icon), t.title, h("i", { class: `dot ${wait ? "info pulse" : level}` })),
    h("b", { class: level === "bad" || level === "warn" ? level : "" }, value), h("small", null, got?.note ?? ""));
}));

/** Когда что узнали: проверки идут порознь. @param {Once} o @param {Parts} p */
const times = (o, p) => {
  const at = p.guard.result?.at ?? 0;
  return h("div", { key: "times", class: "small dim" }, [o.done && `Сайт ${stamp(o.done.ended)}`, p.domain.result?.at && `домен ${stamp(p.domain.result.at)}`, at && `безопасность ${stamp(at)}`].filter(Boolean).join(", "));
};

/** @param {string} id @param {number} all @param {number} shown @param {ask.Host} host */
const unfold = (id, all, shown, host) => all > shown && h("button", { key: "more", class: "quiet ov-more", "aria-expanded": opened.has(id), "data-unfold": id, onClick: () => { if (!opened.delete(id)) opened.add(id); host.redraw(); } }, opened.has(id) ? "Свернуть" : `Показать все, ${all}`);

/** @template T @param {string} id @param {T[]} list @param {number} shown */
const some = (id, list, shown) => opened.has(id) ? list : list.slice(0, shown);

/** @param {string} s */
const capital = (s) => s.charAt(0).toUpperCase() + s.slice(1);

/** Одно и то же могли заметить две проверки: о почте и портах разбор домена знает больше. @param {Once} o @param {Parts} p @param {ask.Host} host */
function fixes(o, p, host) {
  const deep = p.domain.result?.overview, owns = (deep?.owns ?? []).filter((area) => area !== "почта" || o.host === o.domain);
  const rest = [...o.done?.notes ?? [], ...p.guard.result?.overview?.fixes ?? []].filter((f) => !owns.includes(f.area ?? ""));
  /** @type {Map<string, Finding>} */
  const seen = new Map();
  for (const f of [...deep?.fixes ?? [], ...rest]) {
    const text = capital(f.text), serious = f.level === "bad" || f.level === "warn";
    if (f.level !== "ok" && (serious || f.fix) && !seen.has(text)) seen.set(text, { ...f, text });
  }
  const list = [...seen.values()].sort((a, b) => rank[a.level ?? "info"] - rank[b.level ?? "info"]);
  if (!list.length) return null;
  const heavy = list.filter((f) => f.level === "bad" || f.level === "warn").length;
  return h("div", { key: "fixes", class: "o-block sel", id: "ov-fixes" }, h("div", { class: "o-cap" }, h("h2", null, "Что исправить"), h("span", { class: "small dim" }, heavy ? count(heavy, "замечание", "замечания", "замечаний") : "Срочного нет")),
    some("fixes", list, fixesShown).map((f) => h("div", { key: f.text, class: "finding" }, h("i", { class: `dot ${f.level ?? "info"}` }), h("div", null, h("div", null, f.text), f.why && h("p", { class: "dim" }, capital(f.why)), f.fix && h("p", { class: "dim" }, h("b", null, "Что сделать: "), f.fix)))),
    unfold("fixes", list.length, fixesShown, host));
}

/** @param {NonNullable<NonNullable<Result["overview"]>["marks"]>} list */
const marks = (list) => h("div", { key: "marks", class: "o-block" }, h("div", { class: "o-cap" }, h("h2", null, "Защита домена и писем"), h("span", { class: "small dim" }, `есть ${list.filter((m) => m.state === "ok").length} из ${list.length}`)),
  h("div", { class: "ov-marks" }, list.map((m) => h("div", { key: m.name, class: `ov-mark ${m.state}`, "data-mark": m.name }, h("i", { class: `dot ${m.state === "ok" ? "ok" : "skip"}` }),
    h("div", null, h("b", null, m.name), h("span", { class: "dim" }, m.state === "ok" ? " есть" : m.state === "none" ? " нет" : " не узнали"), h("div", { class: "small dim" }, m.about))))));

/** Нарисованная схема: перерисовывается, когда пришли другие данные или сменилась ширина. @type {{ box: HTMLElement | null, data: object | null, room: number, view: ReturnType<typeof scheme> | null }} */
const drawn = { box: null, data: null, room: 0, view: null };
const eye = new ResizeObserver(paint);

function paint() {
  const svg = drawn.box?.querySelector("svg"), room = drawn.box?.clientWidth ?? 0;
  if (!(svg instanceof SVGSVGElement) || !drawn.view || !room || room === drawn.room) return;
  drawn.room = room;
  drawn.view.draw(svg, room, 40);
}

/** @param {HTMLElement | null} box */
function mount(box) {
  eye.disconnect();
  drawn.box = box;
  drawn.room = 0;
  if (box) eye.observe(box);
}

/** @param {object} data */
function map(data) {
  if (drawn.data !== data) {
    drawn.data = data;
    drawn.view = scheme(data);
    drawn.room = 0;
    queueMicrotask(paint);
  }
  return h("div", { key: "scheme", class: "o-block" }, h("div", { class: "o-cap" }, h("h2", null, "Схема"), h("span", { class: "small dim" }, "Имена, адреса и сети. Наведи на узел - подсветится его цепочка")), h("div", { class: "ov-map", ref: mount }, h("svg", { role: "img", "aria-label": "Схема домена: имена, адреса и сети" })));
}

/** Флаг страны из двух букв ее кода. @param {string | undefined} code */
const flag = (code) => /^[A-Z]{2}$/.test(code ?? "") ? String.fromCodePoint(...[...code ?? ""].map((c) => 0x1f1a5 + c.charCodeAt(0))) : "";

/** @param {ServerRow} s */
const server = (s) => h("div", { key: s.ip, class: "ov-server", role: "row", "data-server": s.ip },
  h("div", { role: "cell" }, h("div", { class: "mono sel wrap" }, s.ip), s.ptr && h("div", { class: "small dim sel wrap" }, s.ptr)),
  h("div", { role: "cell" }, s.role, (s.hosts ?? 0) > 1 && h("div", { class: "small dim" }, count(s.hosts ?? 0, "имя", "имени", "имен"))),
  h("div", { role: "cell" }, h("div", { class: "sel wrap" }, s.owner || "не узнали"), h("div", { class: "small dim sel wrap" }, [s.cdn ? "CDN" : [flag(s.country), s.city || s.country].filter(Boolean).join(" "), s.asn && `AS${s.asn}`, s.prefix].filter(Boolean).join(" · "))),
  h("div", { role: "cell" }, s.ports?.length ? h("div", { class: "ov-ports sel" }, s.ports.map((n) => h("span", { key: n }, n))) : h("div", { class: "dim" }, s.blank),
    s.runs?.length ? h("div", { class: "small dim sel wrap" }, s.runs.join(", ")) : null, s.note && h("div", { class: `small wrap ${s.level}` }, s.note), (s.cve ?? 0) > 0 && h("div", { class: `small ${s.hosts ? "warn" : "dim"}` }, `${count(s.cve ?? 0, "уязвимость", "уязвимости", "уязвимостей")} по версии`)));

/** @param {ServerRow[]} list @param {string[]} notes @param {ask.Host} host */
function servers(list, notes, host) {
  /** @type {Map<string, number>} */
  const places = new Map();
  for (const s of list) if (s.country && !s.cdn) places.set(s.country, (places.get(s.country) ?? 0) + 1);
  return h("div", { key: "servers", class: "o-block" }, h("div", { class: "o-cap" }, h("h2", null, "Серверы и порты"), h("span", { class: "small dim" }, [count(list.length, "адрес", "адреса", "адресов"), ...[...places].sort((a, b) => b[1] - a[1]).slice(0, 5).map(([c, n]) => `${flag(c)} ${c} ${n}`)].join(" · "))),
    h("div", { class: "ov-servers", role: "table", "aria-label": "Серверы домена" }, h("div", { class: "ov-server small dim", role: "row" }, ["Адрес", "Зачем", "Чей и где", "Порты и что отвечает"].map((t) => h("div", { key: t, role: "columnheader" }, t))), some("servers", list, serversShown).map(server)),
    unfold("servers", list.length, serversShown, host), notes.map((n) => h("div", { key: n, class: "small dim" }, `${capital(n)}.`)));
}

/** @param {SiteLook} l @param {(id: string) => void} pick */
const records = (l, pick) => h("div", { key: "records", class: "o-block" }, h("div", { class: "o-cap" }, h("h2", null, "Записи DNS"), h("button", { class: "quiet", onClick: () => pick("dns") }, "Подробно")),
  h("dl", { class: "ov-records" }, l.records.flatMap((r) => [h("dt", { key: r.type }, r.type), h("dd", { key: `${r.type} is`, class: "sel wrap" },
    r.values?.length ? [...r.values.slice(0, valuesShown).map((x) => h("div", { key: x.text }, x.text.length > 160 ? `${x.text.slice(0, 160)}...` : x.text)), r.values.length > valuesShown && h("div", { key: "more", class: "small dim" }, `и еще ${r.values.length - valuesShown}`)] : h("span", { class: "dim" }, r.state === "none" ? "нет" : r.state === "ask" ? "жду ответа" : "не узнали"))])));

/** @param {string[] | null | undefined} list */
const side = (list) => list?.length ? list.slice(0, 4).join(", ") + (list.length > 4 ? ` и еще ${list.length - 4}` : "") : "нет";

/** @param {string | undefined} at */
const day = (at) => at ? new Date(at).toLocaleDateString("ru") : "";

/** @param {NonNullable<Result["overview"]>} all @param {ask.Host} host */
function past(all, host) {
  const events = all.events ?? [], moved = all.moved ?? [];
  return h("div", { key: "past", class: "o-block sel" }, h("div", { class: "o-cap" }, h("h2", null, "История"), all.since && h("span", { class: "small dim" }, `tim помнит с ${day(all.since)}${events.length ? "" : ", перемен не было"}`)),
    some("events", events, eventsShown).map((/** @type {OverviewEvent} */ e) => h("div", { key: `${e.at} ${e.what}`, class: "ov-event" }, h("span", { class: "small dim" }, day(e.at)), h("b", null, e.what), h("div", { class: "wrap" }, h("span", { class: "dim" }, side(e.was)), " -> ", side(e.now)))),
    unfold("events", events.length, eventsShown, host),
    moved.map((m) => h("div", { key: m.ip, class: "ov-event" }, h("span", { class: "small dim" }, "раньше"), h("b", { class: "mono" }, m.ip), h("div", { class: "wrap" }, [side(m.names), m.owner, [flag(m.country), m.country].filter(Boolean).join(" "), m.ptr].filter(Boolean).join(" · ")))),
    moved.length > 0 && h("div", { class: "small dim" }, "Старые адреса помнит чужая база DNS, даты она не говорит."));
}

/** @param {Once} o @param {(id: string) => void} pick */
const further = (o, pick) => h("div", { key: "further", class: "o-block" }, h("h2", null, "Еще проверить"), h("div", { class: "ov-further" },
  h("button", { "data-run": `domain ${o.domain} --twins`, title: "Сравнить написание доменов и проверить записи DNS и почты" }, glyph("swap"), "Похожие домены"),
  h("button", { "data-run": `mail ${o.domain}`, title: "SPF со всеми вложениями, DKIM, DMARC и готовые записи" }, glyph("mail"), "Почта подробно"),
  h("button", { "data-run": `http https://${o.host}`, title: "DNS, TCP, TLS и первый байт этого запроса" }, glyph("pulse"), "Фазы ответа"),
  o.done && h("button", { onClick: () => pick("report") }, glyph("report"), "Отчет для клиента")));

/** Обзор без вердикта и сравнения. small - маленькая схема разовой проверки, пока большой нет.
 * @param {Once} o @param {View} v @param {ask.Host} host @param {(id: string) => void} pick @param {() => import("./vendor/preact/index.js").ComponentChildren} small */
export function draw(o, v, host, pick, small) {
  const p = gather(o, v, host.redraw), deep = p.domain.result?.overview, l = o.done ?? o.live;
  if (!l && !p.domain.run && !p.guard.run) return null;
  return [
    progress(o, p, host), board(o, p, pick), times(o, p), fixes(o, p, host),
    deep?.scheme ? map(deep.scheme) : l && small(),
    deep?.servers?.length ? servers(deep.servers, deep.notes ?? [], host) : null,
    deep?.marks?.length ? marks(deep.marks) : null, l?.records?.length ? records(l, pick) : null, deep && past(deep, host), !o.busy && further(o, pick),
  ];
}
