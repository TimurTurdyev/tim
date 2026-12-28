// Карточка сайта: своего и чужого. Разовая проверка и мониторинг стоят рядом, каждый со своим временем. Вкладки собирает Go,
// страница их только рисует. Живет в памяти окна. Внешнее попадает сюда только текстом.
import { h, render } from "./vendor/preact/index.js";
import * as ask from "./ask.js";
import { glyph, stamp } from "./ask.js";
import * as explore from "./explore.js";
import * as all from "./overview.js";
import * as sites from "./sites.js";
import * as visit from "./visit.js";

/** @import { LookDiff, LookPart, LookRow, LookTab, LookValue, Once, Site, SiteLook, View } from "./types.js" */
/** @import { Note } from "./told.js" */

const longText = 200;
const names = [["", "Обзор"], ["visit", "Браузер"], ["dns", "DNS"], ["http", "HTTP"], ["ssl", "SSL"], ["mail", "Почта"], ["domain", "Домен"], ["seo", "SEO"], ["speed", "Скорость"], ["report", "Отчет"]];
/** Ветка схемы: имя, значок, вкладка с подробностями. */
const parts = { site: ["Сайт", "globe", "http"], mail: ["Почта", "mail", "mail"], dns: ["DNS", "server", "dns"] };
let tab = "", entered = false;
/** Открыть сайт движком Safari умеет только окно на Mac. */
let mac = true;
const shownNames = () => names.filter(([id]) => mac || id !== "visit");
/** Чью карточку показывали последней: у другого имени она начинается с обзора. */
let shown = "";
/** Раскрытые длинные записи. @type {Set<string>} */
const wide = new Set();
/** @type {ask.Host} */
let host;
/** @type {HTMLElement | null} */
let root = null;

/** @param {string} l */
const tone = (l) => l === "bad" || l === "warn" ? l : "";

/** Копируется ровно тот текст, что на экране, и успех называется только после ответа буфера. @param {string} text @param {string} said */
async function copy(text, said) {
  /** @type {{ error?: string }} */
  let done;
  try {
    done = await (await fetch("/api/tool/copy", { method: "POST", body: text, cache: "no-store" })).json();
  } catch {
    done = { error: "не скопировано: tim не ответил" };
  }
  host.toast(done.error ? done.error.charAt(0).toUpperCase() + done.error.slice(1) : said);
}

/** Сохраняется показанный отчет, даже если пока выбирали место, пришел новый. @param {string} name @param {string} page */
async function save(name, page) {
  const head = new TextEncoder().encode(JSON.stringify({ name })), size = new Uint8Array(4);
  new DataView(size.buffer).setUint32(0, head.length);
  /** @type {{ path?: string, error?: string }} */
  let done;
  try {
    done = await (await fetch("/api/tool/save", { method: "POST", body: new Blob([size, head, page]), cache: "no-store" })).json();
  } catch {
    done = { error: "Не сохранено: tim не ответил" };
  }
  if (done.error || done.path) host.toast(done.error ?? `Отчет сохранен: ${done.path?.split("/").at(-1)}`);
}

/** @param {string} id */
function pick(id) {
  if (tab === id) return;
  tab = id;
  host.redraw();
  root?.querySelector(".o-body")?.scrollTo(0, 0);
}

/** Карточка уже на экране. */
export const on = () => !!root;
/** На какой вкладке откроется карточка. @param {string} id */
export const turn = (id) => { tab = id; };

/** @param {string} name @param {boolean} sure */
export function fill(name, sure) {
  if (name !== shown) wide.clear();
  entered = false;
  ask.fill(name, sure);
}

/** Cmd+R: повторить то, что уже проверяли. @param {View} v */
export function again(v) {
  const o = ask.card();
  if (o && tab === "domain") return explore.again(o, v, host);
  if (o && tab === "visit") return o.visit && !o.visit.busy ? visit.start(o) : undefined;
  if (o?.done && !o.busy) ask.start();
}

export function leave() {
  if (!root) return;
  ask.leave();
  entered = false;
  render(null, root);
  root = null;
}

/** Проверка пошла: смотреть на вывод, а Enter в поле ее уже не повторит. */
function begun() {
  root?.querySelector(".o-body")?.scrollTo(0, 0);
  document.getElementById(`card-${tab}`)?.focus();
}

export function wipe() {
  ask.wipe();
  wide.clear();
  tab = shown = "";
  entered = false;
}

/** @param {LookTab[]} list @param {string} seen чем кончился заход посетителя */
const tabs = (list, seen) => h("div", { key: "tabs", class: "q-tabs w-tabs" }, h("div", { role: "tablist", "aria-label": "Разделы карточки",
  onKeyDown: (/** @type {KeyboardEvent} */ e) => {
    const by = e.key === "ArrowRight" ? 1 : e.key === "ArrowLeft" ? -1 : 0;
    if (!by) return;
    e.preventDefault();
    const all = shownNames(), next = all[(all.findIndex(([id]) => id === tab) + by + all.length) % all.length]?.[0] ?? "";
    pick(next);
    document.getElementById(`card-${next}`)?.focus();
  } },
  shownNames().map(([id = "", title]) => {
    const l = id === "visit" ? seen : list.find((t) => t.id === id)?.level ?? "";
    return h("button", { key: id, id: `card-${id}`, role: "tab", "aria-selected": id === tab, tabIndex: id === tab ? 0 : -1, class: "quiet", onClick: () => pick(id) }, title, tone(l) && h("i", { class: `dot ${l}`, title: "Есть что поправить" }));
  })));

/** @param {LookPart} p */
const part = (p) => h("div", { key: p.id, class: "o-part", "data-part": p.id },
  h("div", { class: "o-kind dim" }, glyph(parts[p.id][1] ?? ""), parts[p.id][0], p.id === "site" && p.level !== "skip" && h("i", { class: `dot ${p.level}` })),
  h("b", { class: `sel wrap ${p.level === "skip" && !p.lines?.length ? "dim" : ""}` }, p.title), (p.lines ?? []).map((l) => h("div", { key: l, class: "small sel wrap" }, l)), p.note && h("div", { class: "small dim" }, p.note),
  h("button", { class: "o-link", "data-aim": parts[p.id][2], onClick: () => jump(parts[p.id][2] ?? "") }, "Подробно"));

/** @param {SiteLook} l */
const map = (l) => h("div", { key: "map", class: "o-map", role: "group", "aria-label": `Кто обслуживает ${l.show}` },
  h("div", { class: "o-root" }, h("span", { class: "sel wrap" }, l.show)), h("div", { class: "o-parts" }, l.parts.map(part)));

/** Кто из посетителей дошел до сайта, когда обычный запрос остановила защита. @param {Once} o @param {SiteLook} l */
function eyes(o, l) {
  const seen = o.visit;
  if (!mac || !/^(guard|wall|denied) /.test(l.verdict.key)) return null;
  if (!seen) return h("p", null, h("button", { id: "once-visit", class: "main", onClick: () => { visit.start(o); jump("visit"); } }, glyph("eye"), "Открыть как посетитель"));
  return h("p", { class: "o-eyes" }, h("i", { class: `dot ${seen.busy ? "info pulse" : visit.opened(seen)}` }), h("span", null, seen.busy ? "Открываю сайт как посетитель..." : `Как посетитель. ${seen.error ?? visit.said(seen)}`), h("button", { class: "o-link", onClick: () => jump("visit") }, "Подробно"));
}

/** @param {Once} o @param {SiteLook} l @param {string | number} [beside] другое время на том же экране */
function verdict(o, l, beside) {
  const v = l.verdict, look = eyes(o, l);
  return h("div", { key: "verdict", class: "o-verdict sel", role: "status" }, h("i", { class: `dot ${v.level}` }),
    h("div", null, h("h1", { class: tone(v.level) }, v.text), v.why && h("p", null, `${v.why}.`), v.fix && !(look && v.key.startsWith("guard ")) && h("p", null, h("b", null, "Что сделать: "), `${v.fix}.`),
      v.go && h("p", null, h("button", { onClick: () => { ask.fill(v.go ?? "", false); document.getElementById("once-name")?.focus(); } }, glyph("edit"), h("span", { class: "cut" }, `Вписать ${v.go}`))),
      look,
      l.ask && h("p", { class: "small dim" }, `Запрос отличался от обычного: ${[l.ask.as && `представились как ${l.ask.as}`, l.ask.own?.length && `свои заголовки ${l.ask.own.join(", ")}`].filter(Boolean).join(", ")}.`),
      l.tunnel && h("p", { class: "small dim" }, "Соединение шло через VPN: без него ответ может быть другим."),
      h("p", { class: "small dim" }, `Разовая проверка ${stamp(l.ended, beside)}`)));
}

/** Образцом станет итог, который сейчас на экране. @param {Once} o @param {LookDiff} d */
const diff = (o, d) => h("div", { key: "diff", class: "o-block o-diff" }, h("div", { class: "o-cap" }, h("h2", null, `Сравнение с проверкой ${stamp(d.since, o.done?.ended)}`), !o.busy && h("button", { class: "quiet", onClick: () => ask.order("base", { name: o.host, seen: o.done?.ended ?? "" }) }, "Взять текущий за образец")),
  (d.changes ?? []).map((c) => h("div", { key: c.name, class: "o-change sel" }, h("b", { class: c.tone === "info" ? "" : c.tone }, c.name),
    h("div", null, h("div", { class: "small dim" }, "Было"), (c.was ?? ["нет"]).map((t) => h("div", { key: t, class: "o-was wrap" }, t))),
    h("div", null, h("div", { class: "small dim" }, "Стало"), (c.now ?? ["нет"]).map((t) => h("div", { key: t, class: "wrap" }, t)), c.note && h("div", { class: "small dim" }, c.note)))),
  !d.changes?.length && h("div", { class: d.unsure?.length ? "" : "dim" }, d.unsure?.length ? "В том, что удалось сравнить, отличий нет" : "Ничего не изменилось"),
  d.ways && h("div", { class: "small dim" }, `${d.ways}.`),
  (d.unsure ?? []).length > 0 && h("div", { class: "small warn" }, `Не сравнить. ${d.unsure?.join("; ")}`));

/** @param {LookRow} r @param {LookValue} v */
function value(r, v) {
  const id = `${r.id} ${v.text}`, long = v.text.length > longText, open = wide.has(id), more = [v.note, v.ttl ? `TTL ${v.ttl} с` : ""].filter(Boolean).join(", ");
  return h("div", { key: `${v.text} ${v.note ?? ""}`, class: "o-value" }, h("div", null, h("span", { class: "sel" }, long && !open ? `${v.text.slice(0, longText)}...` : v.text),
    h("button", { class: "copy", title: `Скопировать ${r.name}`, "aria-label": `Скопировать ${r.name}`, onClick: () => copy(v.text, "Скопировано") }, glyph("copy")),
    long && h("button", { class: "copy o-more", "aria-expanded": open, onClick: () => { if (!wide.delete(id)) wide.add(id); host.redraw(); } }, open ? "Свернуть" : `Показать все, ${v.text.length} знаков`)),
    more && h("div", { class: "small dim" }, more));
}

/** @param {LookRow} r */
const said = (r) => r.text || (r.values?.length ? "" : r.state === "fail" ? "Ответа не было" : r.state === "none" ? "Записи нет" : "Есть");

/** @param {LookRow} r @param {number} top самый долгий замер вкладки */
const row = (r, top) => h("div", { key: r.id, class: "w-row", "data-record": r.id },
  h("div", { class: "w-name" }, h("i", { class: `dot ${r.state === "ask" ? "info pulse" : r.level}` }), h("span", null, r.name)),
  h("div", null, r.state === "ask" ? h("span", { class: "dim" }, "Жду ответа...") : said(r) && h("div", { class: `sel wrap ${tone(r.level) || (r.state === "ok" ? "" : "dim")}` }, r.state === "fail" && r.text && !tone(r.level) ? `Не узнали: ${r.text}` : said(r)),
    r.ms !== undefined && top > 0 && h("div", { class: "w-bar", "aria-hidden": "true" }, h("i", { style: { width: `${Math.max(1, Math.round(100 * r.ms / top))}%` } })),
    (r.values ?? []).map((v) => value(r, v)), r.note && h("div", { class: "small dim wrap" }, r.note), r.fix && h("div", { class: "info wrap" }, r.fix)));

/** @param {LookTab | undefined} t @param {import("./vendor/preact/index.js").ComponentChildren} from откуда и когда эти сведения */
const sheet = (t, from) => [h("div", { key: "from", class: "dim o-from" }, from),
  h("div", { key: `sheet ${tab}`, class: "w-rows" }, (t?.rows ?? []).map((r) => row(r, Math.max(0, ...(t?.rows ?? []).map((x) => x.ms ?? 0))))),
  (t?.notes ?? []).map((n) => h("div", { key: n, class: "small dim" }, n))];

/** @param {Once} o */
function report(o) {
  if (!o.done || !o.letter) return h("div", { key: "none", class: "o-intro dim" }, h("b", null, "Отчета еще нет"), h("p", null, "Он появляется, когда разовая проверка дошла до конца. По данным мониторинга отчет не делается: они собраны в разное время."));
  const { letter, page = "", file = "" } = o;
  return [
    h("div", { key: "letter", class: "o-block o-letter" }, h("div", { class: "o-cap" }, h("h2", null, "Текст для клиента"), h("button", { id: "once-copy", onClick: () => copy(letter, "Отчет скопирован") }, glyph("copy"), "Скопировать текст")), h("div", { class: "sel o-text" }, letter)),
    h("div", { key: "page", class: "o-block" }, h("div", { class: "o-cap" }, h("h2", null, "Страница для печати"), h("button", { id: "once-save", onClick: () => save(file, page) }, glyph("save"), "Сохранить HTML...")),
      h("div", { class: "small dim" }, "Открой сохраненный файл в браузере и напечатай в PDF. Скриптов и внешних файлов в нем нет. Записей DNS, путей и сведений об этом компьютере нет ни там, ни в тексте."),
      h("iframe", { class: "w-page", title: "Как выглядит отчет", sandbox: "", srcdoc: page })),
  ];
}

/** @param {Once} o */
function waiting(o) {
  const l = o.live, asks = l?.records.filter((r) => r.state === "ask").map((r) => r.type) ?? [], at = l?.steps.find((s) => s.state === "ask" && s.id !== "route")?.name;
  return h("div", { key: "wait", class: "o-wait info", role: "status" }, h("i", { class: "dot pulse" }), `Проверяю https://${o.host}/: ${asks.length ? `DNS, осталось ${asks.join(", ")}` : at ? `HTTPS, ${at}` : "начинаю"}${o.done ? ". Ниже прежний итог" : ""}`);
}

/** Вкладку открыли с обзора: фокус идет за ней. @param {string} id */
function jump(id) {
  pick(id);
  document.getElementById(`card-${id}`)?.focus();
}

/** @param {Once} o @param {Site | undefined} own @param {Note | null} n @param {View} v */
function overview(o, own, n, v) {
  const news = o.diff?.changes?.length || o.diff?.unsure?.length ? o.diff : undefined;
  const known = all.draw(o, v, host, jump, () => o.done || o.live ? map(/** @type {SiteLook} */ (o.done ?? o.live)) : null);
  return [
    known ? [o.done && verdict(o, o.done, o.diff?.since ?? own?.open?.at), news && diff(o, news), known, o.diff && !news && diff(o, o.diff)] : !own && !o.busy && h("div", { key: "empty", class: "o-intro dim" }, h("b", null, o.halted ? "Проверка остановлена, итога нет" : "Это имя еще не проверяли"), h("p", null, "Проверка покажет, открывается ли сайт, что мешает и кто держит сайт, почту и DNS. После правки проверь еще раз - увидишь, что изменилось.")),
    o.differs && h("div", { key: "differs", class: "told warn w-differs" }, h("div", null, o.differs), h("button", { "data-act": "sites", "data-args": JSON.stringify([o.host]), disabled: own?.busy }, glyph("refresh"), own?.busy ? "Обновляю..." : "Обновить мониторинг")),
    own && h("div", { key: "own", class: "o-block w-own" }, h("div", { class: "o-cap" }, h("h2", null, `Мониторинг${own.open ? ` ${stamp(own.open.at, o.done?.ended)}` : ""}`), !o.done && h("span", { class: "small dim" }, "Это уже известно. DNS, почту, SEO и скорость проверит кнопка сверху")), h("div", { class: "card" }, sites.monitoring(own, n))),
  ];
}

/** @param {Once | undefined} o @param {Site | undefined} own @param {Note | null} n @param {View} v */
function body(o, own, n, v) {
  if (ask.pending()) return null;
  if (!o) return h("div", { key: "blank", class: "o-intro dim" }, h("p", null, ask.named() ? "Проверка этого имени начнется по кнопке или Enter." : "Впиши имя сайта. Пока его пишут, в сеть ничего не уходит."));
  if (tab === "domain") return explore.draw(o, v, host);
  if (tab === "visit") return visit.draw(o);
  const l = o.done ?? o.live, list = l?.tabs ?? o.known, sheetless = tab === "" || tab === "report" || !list;
  return [
    o.busy && sheetless && waiting(o),
    o.done && o.halted && h("div", { key: "halted", class: "dim" }, "Повторная проверка остановлена, это прежний итог"),
    tab === "" ? overview(o, own, n, v) : tab === "report" ? report(o) : list ? sheet(list.find((t) => t.id === tab), o.busy ? waiting(o) : !l ? "Мониторинг, разовой проверки еще не было" : l.ended ? `Разовая проверка ${stamp(l.ended)}` : "Разовая проверка идет")
      : h("div", { key: "none", class: "o-intro dim" }, "Еще не проверяли"),
  ];
}

/** @param {HTMLElement} box @param {string} back @param {View} v @param {ask.Host} to @param {(name: string) => Note | null} told */
export function show(box, back, v, to, told) {
  host = { ...to, card: begun };
  mac = v.mac;
  root = box;
  ask.sync(v, host);
  const o = ask.card(), name = o?.host ?? "", own = v.sites?.find((s) => s.name === name), star = !!own && !!v.stars?.includes(name);
  if (o && name !== shown) {
    all.wipe();
    if (shown) tab = tab === "report" ? tab : "";
    shown = name;
  }
  render([
    h("header", { key: "head" }, h("span", { class: "glyph", dangerouslySetInnerHTML: { __html: back } }), h("h1", { class: "cut" }, o?.show || name || "Проверить сайт"), h("span", { class: "grow dim cut" }, !name ? "" : own ? "мой сайт" : "нет в списке"),
      own ? h("button", { key: "star", "data-star": name, "aria-pressed": star, title: star ? "Убрать из избранного" : "В избранное, до закрытия окна" }, h("span", { class: `glyph ${star ? "w-star" : ""}` }, glyph("star")), h("span", { class: "lbl" }, star ? "В избранном" : "В избранное"))
        : name && h("button", { key: "add", "data-site": "add", "data-id": name }, glyph("plus"), "В мои сайты")),
    ask.form(false), tabs((o?.done ?? o?.live)?.tabs ?? o?.known ?? [], visit.level(o?.visit)),
    h("div", { key: "body", class: `scroll o-body ${o?.busy && o.done && tab !== "domain" ? "o-old" : ""}`, role: "tabpanel", "aria-labelledby": `card-${tab}` }, body(o, own, own ? told(name) : null, v))], box);
  if (own) sites.ensure(name, v.sitesLog, to.redraw);
  if (entered || ask.pending()) return;
  entered = true;
  // На готовом итоге фокус не в поле: там Enter снова пошел бы в сеть.
  const field = document.getElementById(o && (o.busy || o.done || own) ? `card-${tab}` : "once-name");
  field?.focus();
  if (field instanceof HTMLInputElement) field.select();
}
