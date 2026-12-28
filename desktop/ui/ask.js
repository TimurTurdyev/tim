// Строка "домен или URL": одна на раздел и на карточку. Имя разбирает Go, в сеть оно уходит только по кнопке или Enter.
import { h } from "./vendor/preact/index.js";
import { icon } from "./html.js";

/** @import { Once, View } from "./types.js" */
/** @typedef {{ act: (what: string, ...args: string[]) => unknown, redraw: () => void, toast: (text: string) => void, card: () => void }} Host */

/** Набранное и что о нем сказал Go. */
let name = "", known = "", label = "", trimmed = false, error = "", asked = 0;
/** Настройки запроса: кем представиться и свои заголовки. Заголовки - только для сайта, к которому их вписали. */
let as = "", own = "", ownFor = "", tuning = false, wrong = "";
const guises = [["", "tim, как обычно"], ["safari", "Safari"], ["chrome", "Chrome"], ["iphone", "iPhone"]];
/** Номер последней команды и чья карточка открыта у Go. */
let turn = 0, opened = "";
/** @type {Host} */
let host = { act: () => {}, redraw: () => {}, toast: () => {}, card: () => {} };
/** @type {View["onceGate"]} */
let gate = { era: 0, turn: 0 };
/** @type {Once | undefined} */
let last;

/** @param {string} name */
export const glyph = (name) => h("span", { class: "glyph", dangerouslySetInnerHTML: { __html: icon(name) } });
/** Рядом с другим временем той же минуты видны и секунды, иначе их не различить. @param {string | number | undefined} at @param {string | number} [beside] */
export function stamp(at, beside) {
  if (!at) return "";
  const minute = (/** @type {string | number} */ t) => Math.floor(new Date(t).getTime() / 60e3);
  return new Date(at).toLocaleString("ru", { day: "2-digit", month: "2-digit", year: "numeric", hour: "2-digit", minute: "2-digit", second: beside && minute(at) === minute(beside) ? "2-digit" : undefined }).replace(",", "");
}

/** @param {Record<string, string>} what @returns {Promise<{ host?: string, show?: string, trimmed?: boolean, error?: string }>} */
async function call(what) {
  try {
    return await (await fetch("/api/once", { method: "POST", body: new URLSearchParams(what) })).json();
  } catch {
    return { error: "tim не ответил, попробуй еще раз" };
  }
}

/** Последняя отправленная команда. @type {Promise<unknown>} */
let queue = Promise.resolve();
/** Сколько раз окно закрывали: команда из прежней жизни в сеть уже не уйдет. */
let life = 0;
/** Команды идут строго друг за другом: следующая уходит, когда Go ответил на прежнюю. Об отказе говорится вслух.
 * @param {string} what @param {Record<string, string>} [more] @returns {ReturnType<typeof call>} */
export function order(what, more = {}) {
  const now = life, sent = { do: what, era: String(gate.era), turn: String(turn = Math.max(turn, gate.turn) + 1), ...more };
  /** @type {ReturnType<typeof call>} */
  const going = queue.then(() => now === life ? call(sent) : {});
  queue = going;
  going.then((got) => { if (got.error && now === life) host.toast(got.error.charAt(0).toUpperCase() + got.error.slice(1)); });
  return going;
}

/** Карточку открыли, а Go ее еще не показал. */
export const pending = () => !!known && opened === known && last?.host !== known;
/** Что стоит в поле, даже если имя еще не разобрано. */
export const draft = () => name;
/** Имя, о котором сейчас речь. */
export const named = () => known;
/** Карточка этого имени, если Go ее уже показывает. */
export const card = () => last?.host === known ? last : undefined;

/** @param {View} v @param {Host} to */
export function sync(v, to) {
  host = to;
  gate = v.onceGate;
  last = v.once;
}

/** @param {{ host?: string, show?: string, trimmed?: boolean, error?: string }} got */
function take(got) {
  known = got.host ?? "";
  label = got.show && got.show !== known ? `${got.show} (${known})` : known;
  trimmed = !!got.trimmed;
  error = got.error ?? "";
}

/** @param {string} text @param {boolean} [open] показать карточку имени, как только оно станет известно */
async function type(text, open = false) {
  name = text;
  known = label = error = "";
  trimmed = false;
  const now = ++asked;
  host.redraw();
  if (!text.trim()) return;
  const got = await call({ do: "name", name: text });
  if (now !== asked) return;
  take(got);
  if (open) enter();
  host.redraw();
}

/** Чужому сайту вписанное не уходит. */
function part() {
  if (own && ownFor && ownFor !== known) {
    host.toast(`Заголовки были для ${ownFor}, сюда не отправлены`);
    own = wrong = "";
  }
  ownFor = own ? known : "";
}

/** Карточка без проверки: сеть за этим не стоит. */
function enter() {
  if (!known || opened === known) return;
  opened = known;
  part();
  order("open", { name: known });
}

/** Имя подставлено, проверка не начата. @param {string} text @param {boolean} sure имя из своих или недавних, оно уже точное */
export function fill(text, sure) {
  if (!sure) return type(text, true);
  asked++;
  name = known = label = text;
  trimmed = false;
  error = "";
  enter();
}

/** Как разбирать домен, если выбрали на вкладке: домен и вид разбора. @type {Record<string, string>} */
export const depth = {};

/** @param {boolean} [all] вместе с разбором домена и безопасностью */
export async function start(all = false) {
  if (!known) return;
  const now = ++asked, sent = known;
  part();
  if (own) {
    const checked = await call({ do: "name", name: sent, as, own });
    if (now !== asked) return;
    wrong = checked.error ?? "";
    if (wrong) {
      tuning = true;
      host.redraw();
      return;
    }
  }
  tuning = false;
  const how = { as, own };
  // От ссылки остается только имя: в пути и параметрах мог быть ключ.
  name = opened = sent;
  trimmed = false;
  const picked = Object.entries(depth).find(([domain]) => sent === domain || sent.endsWith(`.${domain}`))?.[1] ?? "full";
  const going = all ? order("all", { name: sent, ...how, mode: picked === "full" ? "" : `--${picked}` }) : order("start", { name: sent, ...how });
  host.card();
  const got = await going;
  if (now !== asked) return;
  take(got);
  host.redraw();
}

export const stop = () => { order("stop"); };

/** Ушли с карточки: проверка кончается, законченный итог остается в недавних. Имя, которое еще разбирали, не откроется. */
export function leave() {
  clear();
  if (!opened) return;
  opened = "";
  order("leave");
}

/** Набранное не хранится: в ссылке мог быть ключ. */
export function clear() {
  name = known = label = error = "";
  trimmed = false;
  asked++;
}

/** Окно закрыли. */
export function wipe() {
  life++;
  queue = Promise.resolve();
  opened = "";
  as = own = ownFor = wrong = "";
  tuning = false;
  clear();
}

/** @param {boolean} busy */
const tune = (busy) => h("div", { id: "once-tune", class: "o-tune" },
  h("label", { for: "once-as" }, "Представиться"),
  h("div", null, h("select", { id: "once-as", value: as, disabled: busy, onChange: (/** @type {Event} */ e) => { if (e.currentTarget instanceof HTMLSelectElement) { as = e.currentTarget.value; host.redraw(); } } },
    guises.map(([id, name]) => h("option", { key: id, value: id }, name))), h("span", { class: "small dim" }, "Меняются только заголовки. Защиту, которая проверяет браузер скриптом, так не пройти")),
  h("label", { for: "once-own" }, "Свои заголовки"),
  h("div", null, h("textarea", { id: "once-own", value: own, rows: 3, readOnly: busy, spellcheck: false, autocomplete: "off", autocapitalize: "off", "aria-describedby": "once-own-about", placeholder: "Cookie: session=...\nили целиком команда из браузера: Скопировать как cURL",
    onInput: (/** @type {Event} */ e) => { if (e.currentTarget instanceof HTMLTextAreaElement) { own = e.currentTarget.value; ownFor = own ? known : ""; wrong = ""; host.redraw(); } } }),
    h("span", { id: "once-own-about", class: `small ${wrong ? "bad" : "dim"}`, role: "status" }, wrong ? wrong.charAt(0).toUpperCase() + wrong.slice(1) : "Уходят только в запрос к главной этого сайта и забываются вместе с окном. В отчет значения не попадают")));

/** @param {boolean} home строка раздела: проверка откроет карточку */
export function form(home) {
  const o = card(), busy = !home && !!o?.busy, again = !home && !!o?.done;
  return h("div", { key: "form", class: "o-form" },
    h("div", { class: "o-line" },
      h("input", { id: "once-name", value: name, readOnly: busy, placeholder: "Домен или URL: example.com", "aria-label": "Домен или URL", spellcheck: false, autocomplete: "off", autocapitalize: "off", "aria-describedby": "once-about",
        onInput: (/** @type {Event} */ e) => { if (e.currentTarget instanceof HTMLInputElement) type(e.currentTarget.value); },
        onKeyDown: (/** @type {KeyboardEvent} */ e) => { if (e.key === "Enter") { e.preventDefault(); if (!e.repeat && !busy) start(); } } }),
      h("button", { id: "once-tuning", class: as || own ? "on" : "", "aria-expanded": tuning, "aria-controls": "once-tune", "aria-label": "Настройки запроса", title: "Настройки запроса: кем представиться и свои заголовки", onClick: () => { tuning = !tuning; host.redraw(); } }, glyph("tune"), as || own ? h("span", null, [guises.find(([id]) => id === as && id)?.[1], own.trim() && "свои заголовки"].filter(Boolean).join(", ")) : null),
      h("button", { id: "once-go", class: busy ? "" : "main", disabled: !busy && !known, onKeyDown: (/** @type {KeyboardEvent} */ e) => { if (e.repeat) e.preventDefault(); }, onClick: () => busy ? stop() : start() },
        glyph(busy ? "stop" : again ? "refresh" : "search"), busy ? "Остановить" : again ? "Проверить еще раз" : "Проверить"),
      h("button", { id: "once-all", disabled: busy || !known, title: "Разовая проверка, домен целиком и безопасность", onClick: () => start(true) }, glyph("steps"), "Все о сайте")),
    tuning && tune(busy),
    h("div", { id: "once-about", class: `small ${error ? "bad" : "dim"}`, role: "status" }, error ? error.charAt(0).toUpperCase() + error.slice(1)
      : `${trimmed ? `Из ссылки взято имя ${label}. ` : ""}${known ? `Проверю https://${label}/` : "Свой сайт или сайт клиента"}: публичный DNS (Cloudflare или Google) и HTTPS к корню, без записи в историю мониторинга${known ? ". \"Все о сайте\" разберет и домен целиком, его имя узнают crt.sh, Shodan и другие сервисы" : ""}`));
}
