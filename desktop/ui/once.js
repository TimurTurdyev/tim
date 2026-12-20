// Разовая проверка: одно имя, его записи DNS и ответ по HTTPS. Спрашивает Go, и только по кнопке или Enter. Живет в
// памяти окна. Внешнее попадает сюда только текстом.
import { h, render } from "./vendor/preact/index.js";
import { ago, icon } from "./html.js";

/** @import { LookDiff, LookPart, LookRecord, LookValue, Once, SiteLook, SiteStep, View } from "./types.js" */
/** @typedef {{ act: (what: string, ...args: string[]) => unknown, redraw: () => void }} Host */

const longText = 200;
const stepLamps = { wait: "skip", ask: "info", done: "ok", fail: "bad", late: "bad", skip: "skip" };
/** Ветка схемы: имя, значок, куда ведет ссылка и ее подпись. */
const parts = { site: ["Сайт", "globe", "o-https", "Ответ по HTTPS"], mail: ["Почта", "mail", "o-mx", "Запись MX"], dns: ["DNS", "server", "o-dns", "Записи DNS"] };
/** Набранное имя и что о нем сказал Go: сети за этим нет. */
let name = "", known = "", label = "", trimmed = false, error = "", asked = 0;
let turn = 0, entered = false;
/** Каким номером запущена проверка этой страницы, 0 - никакой: уйти могут раньше, чем о ней придет первая весть. */
let mine = 0;
/** Раскрытые длинные записи. @type {Set<string>} */
const wide = new Set();
/** @type {Host} */
let host = { act: () => {}, redraw: () => {} };
/** @type {View["onceGate"]} */
let gate = { era: 0, turn: 0 };
/** @type {Once | undefined} */
let last;
/** @type {HTMLElement | null} */
let root = null;

/** @param {string} ic */
const glyph = (ic) => h("span", { class: "glyph", dangerouslySetInnerHTML: { __html: icon(ic) } });
/** @param {string} l */
const tone = (l) => l === "bad" || l === "warn" ? l : "";
/** @param {string} at */
const date = (at) => new Date(at).toLocaleDateString("ru");
/** @param {string} at */
const clock = (at) => new Date(at).toLocaleTimeString("ru", { hour: "2-digit", minute: "2-digit" });
/** @param {string} text @param {string} what */
const copy = (text, what) => h("button", { class: "copy", title: `Скопировать ${what}`, "aria-label": `Скопировать ${what}`, onClick: () => host.act("copy", text) }, glyph("copy"));

/** @param {Record<string, string>} what @returns {Promise<{ host?: string, show?: string, trimmed?: boolean, error?: string }>} */
async function call(what) {
  try {
    return await (await fetch("/api/once", { method: "POST", body: new URLSearchParams(what) })).json();
  } catch {
    return { error: "tim не ответил, попробуй еще раз" };
  }
}
/** @param {string} what @param {Record<string, string>} [more] */
const order = (what, more = {}) => call({ do: what, era: String(gate.era), turn: String(turn = Math.max(turn, gate.turn) + 1), ...more });

/** @param {string} text */
async function type(text) {
  name = text;
  known = label = error = "";
  trimmed = false;
  const now = ++asked;
  host.redraw();
  if (!text.trim()) return;
  const got = await call({ do: "name", name: text });
  if (now !== asked) return;
  known = got.host ?? "";
  label = got.show && got.show !== known ? `${got.show} (${known})` : known;
  trimmed = !!got.trimmed;
  error = got.error ?? "";
  host.redraw();
}

async function start() {
  const now = ++asked, sent = known;
  // От ссылки остается только имя: в пути и параметрах мог быть ключ.
  name = sent;
  trimmed = false;
  wide.clear();
  root?.querySelector(".o-body")?.scrollTo(0, 0);
  const going = order("start", { name: sent });
  mine = turn;
  host.redraw();
  const got = await going;
  if (now !== asked) return;
  known = got.host ?? "";
  label = got.show && got.show !== known ? `${got.show} (${known})` : known;
  error = got.error ?? "";
  host.redraw();
}

function stop() {
  mine = 0;
  order("stop");
}

/** Имя подставлено, но проверка не начата. @param {string} text */
export function fill(text) {
  entered = false;
  type(text);
}

/** Cmd+R: повторить то, что уже проверяли. */
export function again() {
  if (last?.done && !last.busy && known === last.host) start();
}

/** Ушли с экрана: проверка кончается, законченный итог остается до другого имени или закрытия окна. */
export function leave() {
  if (mine) stop();
  if (name !== known) { name = known; trimmed = false; error = ""; asked++; }
  entered = false;
  if (root) render(null, root);
  root = null;
}

/** Окно закрыли. */
export function wipe() {
  name = known = label = error = "";
  mine = 0;
  trimmed = false;
  asked++;
  wide.clear();
  entered = false;
}

/** @param {Once | undefined} o */
function form(o) {
  const busy = !!o?.busy, same = !!o?.done && known === o.host;
  return h("div", { key: "form", class: "o-form" },
    h("div", { class: "o-line" }, h("label", { for: "once-name" }, "Имя сайта"),
      h("input", { id: "once-name", value: name, readOnly: busy, placeholder: "example.com", spellcheck: false, autocomplete: "off", autocapitalize: "off", "aria-describedby": "once-about",
        onInput: (/** @type {Event} */ e) => { if (e.currentTarget instanceof HTMLInputElement) type(e.currentTarget.value); },
        onKeyDown: (/** @type {KeyboardEvent} */ e) => { if (e.key === "Enter") { e.preventDefault(); if (!e.repeat && !busy && known) start(); } } }),
      h("button", { id: "once-go", class: busy ? "" : "main", disabled: !busy && !known, onKeyDown: (/** @type {KeyboardEvent} */ e) => { if (e.repeat) e.preventDefault(); }, onClick: () => busy ? stop() : start() },
        glyph(busy ? "stop" : same ? "refresh" : "search"), busy ? "Остановить" : same ? "Проверить еще раз" : "Проверить")),
    h("div", { id: "once-about", class: `small ${error ? "bad" : "dim"}`, role: "status" }, error ? error.charAt(0).toUpperCase() + error.slice(1)
      : `${trimmed ? `Из ссылки взято имя ${label}. ` : label !== known ? `${label}. ` : "Только имя домена. "}Публичный DNS (Cloudflare или Google) и HTTPS к корню сайта. Без записи в список и историю.`));
}

/** К подробностям в этом же отчете: фокус уходит туда же, чтобы дальше идти с клавиатуры. @param {string} id */
function aim(id) {
  const to = document.getElementById(id);
  to?.scrollIntoView({ block: "center" });
  to?.focus({ preventScroll: true });
}

/** @param {LookPart} p */
const part = (p) => h("div", { key: p.id, class: "o-part", "data-part": p.id },
  h("div", { class: "o-kind dim" }, glyph(parts[p.id][1] ?? ""), parts[p.id][0], p.id === "site" && p.level !== "skip" && h("i", { class: `dot ${p.level}` })),
  h("b", { class: `sel wrap ${p.level === "skip" && !p.lines?.length ? "dim" : ""}` }, p.title), (p.lines ?? []).map((l) => h("div", { key: l, class: "small sel wrap" }, l)), p.note && h("div", { class: "small dim" }, p.note),
  h("button", { class: "o-link", "data-aim": parts[p.id][2], onClick: () => aim(parts[p.id][2] ?? "") }, parts[p.id][3], glyph("down")));

/** @param {SiteLook} l */
const map = (l) => h("div", { key: "map", class: "o-map", role: "group", "aria-label": `Кто обслуживает ${l.show}` },
  h("div", { class: "o-root" }, h("span", { class: "sel wrap" }, l.show)), h("div", { class: "o-parts" }, l.parts.map(part)));

/** @param {SiteLook} l */
function verdict(l) {
  const v = l.verdict;
  return h("div", { key: "verdict", class: "o-verdict sel", role: "status" }, h("i", { class: `dot ${v.level}` }),
    h("div", null, h("h1", { class: tone(v.level) }, v.text), v.why && h("p", null, `${v.why}.`), v.fix && h("p", null, h("b", null, "Что сделать: "), `${v.fix}.`),
      v.go && h("p", null, h("button", { onClick: () => { fill(v.go ?? ""); document.getElementById("once-name")?.focus(); } }, glyph("edit"), h("span", { class: "cut" }, `Вписать ${v.go}`))),
      l.tunnel && h("p", { class: "small dim" }, "Соединение шло через VPN: без него ответ может быть другим."),
      h("p", { class: "small dim" }, `${l.show}, проверено ${ago(Date.parse(l.ended ?? ""))}`)));
}

/** @param {SiteLook} l */
const notes = (l) => (l.notes ?? []).length > 0 && h("div", { key: "notes", class: "o-block sel" }, h("h2", null, "Еще стоит поправить"), (l.notes ?? []).map((n) => h("div", { key: n.text, class: "finding" }, h("i", { class: `dot ${n.level}` }), h("div", null, h("div", null, n.text), n.fix && h("p", { class: "dim" }, `${n.fix}.`)))));

/** @param {LookDiff} d */
const diff = (d) => h("div", { key: "diff", class: "o-block o-diff" }, h("div", { class: "o-cap" }, h("h2", null, `Сравнение с проверкой в ${clock(d.since)}`), h("button", { class: "quiet", onClick: () => order("base") }, "Взять текущий за образец")),
  (d.changes ?? []).map((c) => h("div", { key: c.name, class: "o-change sel" }, h("b", { class: c.tone === "info" ? "" : c.tone }, c.name),
    h("div", null, h("div", { class: "small dim" }, "Было"), (c.was ?? ["нет"]).map((t) => h("div", { key: t, class: "o-was wrap" }, t))),
    h("div", null, h("div", { class: "small dim" }, "Стало"), (c.now ?? ["нет"]).map((t) => h("div", { key: t, class: "wrap" }, t)), c.note && h("div", { class: "small dim" }, c.note)))),
  !d.changes?.length && h("div", { class: d.unsure?.length ? "" : "dim" }, d.unsure?.length ? "В том, что удалось сравнить, отличий нет" : "Ничего не изменилось"),
  (d.unsure ?? []).length > 0 && h("div", { class: "small warn" }, `Не сравнить. ${d.unsure?.join("; ")}`));

/** @param {LookRecord} r @param {LookValue} v */
function value(r, v) {
  const id = `${r.type} ${v.text}`, long = v.text.length > longText, open = wide.has(id);
  return h("div", { key: `${v.text} ${v.note ?? ""}`, class: "o-value" }, h("div", null, h("span", { class: "sel" }, long && !open ? `${v.text.slice(0, longText)}...` : v.text), copy(v.text, r.type),
    long && h("button", { class: "copy o-more", "aria-expanded": open, onClick: () => { if (!wide.delete(id)) wide.add(id); host.redraw(); } }, open ? "Свернуть" : `Показать все, ${v.text.length} знаков`)),
    v.note && h("div", { class: "small dim" }, v.note));
}

/** @param {LookRecord} r */
const record = (r) => [h("dt", { key: r.type }, r.type), h("dd", { key: `${r.type}=`, "data-record": r.type, ...(r.type === "MX" ? { id: "o-mx", tabIndex: -1 } : {}) },
  r.state === "ask" ? h("span", { class: "dim" }, "Жду ответа...") : r.state === "fail" ? h("span", { class: "warn" }, `Не проверено: ${r.why}`) : r.state === "none" ? h("span", { class: "dim" }, r.why) : (r.values ?? []).map((v) => value(r, v)),
  r.via && r.values?.length ? h("div", { class: "small dim" }, `записи взяты у ${r.via}, куда ведет CNAME`) : null)];

/** @param {SiteStep} s @param {boolean} busy */
const step = (s, busy) => h("li", { key: s.id, class: `hop is-${s.state}` }, h("i", { class: `dot ${s.state === "done" && tone(s.level) ? s.level : stepLamps[s.state]}` }), h("b", null, s.name),
  h("div", null, h("div", { class: s.state === "fail" || s.state === "late" ? "bad" : s.state === "done" ? tone(s.level) : "dim" }, s.state === "ask" ? "Жду ответа..." : s.state === "wait" ? (busy ? "Еще не дошла очередь" : "Не проверялось") : s.text), s.note && h("div", { class: "small dim" }, s.note)));

/** @param {SiteLook} l @param {boolean} busy */
const details = (l, busy) => h("div", { key: "details", class: "o-details" },
  h("div", { class: "o-block" }, h("h2", { id: "o-dns", tabIndex: -1 }, "Записи DNS"), h("dl", { class: "sel" }, l.records.flatMap(record)), h("div", { class: "small dim" }, "DKIM и DMARC лежат под другими именами, здесь их нет")),
  h("div", { class: "o-block" }, h("h2", { id: "o-https", tabIndex: -1 }, "Ответ по HTTPS"), !busy && l.steps.every((s) => s.state === "wait") ? h("div", { class: "dim" }, "Не проверялся: соединяться не с чем") : h("ol", { class: "sel hops" }, l.steps.filter((s) => s.id !== "dns").map((s) => step(s, busy))),
    l.cert && h("dl", { key: "cert", class: "sel" }, [["сертификат", `${date(l.cert.from)} - ${date(l.cert.till)}`], ["выдал", l.cert.issuer ?? "не сказано"], ["для имен", (l.cert.names ?? []).slice(0, 8).join(", ") + ((l.cert.names?.length ?? 0) > 8 ? ` и еще ${(l.cert.names?.length ?? 0) - 8}` : "")]].flatMap(([k, v]) => [h("dt", { key: k }, k), h("dd", { key: `${k}=` }, v)]))));

/** @param {string} text */
const letter = (text) => h("div", { key: "letter", class: "o-block o-letter" }, h("div", { class: "o-cap" }, h("h2", null, "Текст для клиента"), h("button", { id: "once-copy", onClick: () => host.act("copy", text) }, glyph("copy"), "Скопировать текст")), h("div", { class: "sel o-text" }, text));

/** @param {Once} o */
function waiting(o) {
  const l = o.live, ask = l?.records.filter((r) => r.state === "ask").map((r) => r.type) ?? [], at = l?.steps.find((s) => s.state === "ask" && s.id !== "route")?.name;
  return h("div", { key: "wait", class: "o-wait info", role: "status" }, h("i", { class: "dot pulse" }), `Проверяю ${o.show}: ${ask.length ? `DNS, осталось ${ask.join(", ")}` : at ? `HTTPS, ${at}` : "начинаю"}${o.done ? ". Ниже прежний итог" : ""}`);
}

/** @param {Once | undefined} o */
function body(o) {
  const l = o?.done ?? o?.live;
  if (o?.busy && known !== o.host) return waiting(o);
  if (!o || !l || known !== o.host) return h("div", { key: "empty", class: "empty" }, o?.halted && known === o.host ? "Проверка остановлена, итога нет" : h("div", { class: "o-intro" }, h("b", null, "Что с сайтом и кто его обслуживает"), h("p", null, "Впиши имя своего сайта или сайта клиента. Покажу, открывается ли он, что мешает и куда направлены сайт, почта и DNS. После правки проверь еще раз - увидишь, что изменилось.")));
  return [
    o.busy && waiting(o),
    o.done && o.halted && h("div", { key: "halted", class: "dim" }, "Повторная проверка остановлена, это прежний итог"),
    o.done && verdict(o.done), o.diff && diff(o.diff), map(l), o.done && notes(o.done), o.letter && letter(o.letter), details(l, !o.done),
  ];
}

/** @param {HTMLElement} box @param {string} back @param {View} v @param {Host} to */
export function show(box, back, v, to) {
  host = to;
  gate = v.onceGate;
  last = v.once;
  root = box;
  if (mine && gate.turn >= mine && !last?.busy) mine = 0;
  render([h("header", { key: "head" }, h("span", { class: "glyph", dangerouslySetInnerHTML: { __html: back } }), h("h1", null, "Разовая проверка"), h("span", { class: "grow" })), form(last), h("div", { key: "body", class: `scroll o-body ${last?.busy && last.done ? "o-old" : ""}` }, body(last))], box);
  if (entered) return;
  entered = true;
  const field = document.getElementById("once-name");
  if (field instanceof HTMLInputElement) { field.focus(); field.select(); }
}
