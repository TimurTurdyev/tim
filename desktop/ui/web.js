// Раздел "Веб": строка проверки и четыре вкладки над списком. Недавние и отчеты живут в памяти окна.
import { h, render } from "./vendor/preact/index.js";
import * as ask from "./ask.js";
import { glyph, stamp } from "./ask.js";
import { ago, count } from "./html.js";
import { dailyWord } from "./sitelist.js";

/** @import { Brief, View } from "./types.js" */

export const memory = "Только в памяти этого окна: закроешь его - забудется";
/** @type {[string, string][]} */
const names = [["own", "Мои сайты"], ["recent", "Недавние"], ["watch", "Мониторинг"], ["reports", "Отчеты"]];
let tab = "own";
/** Последние перемены своих сайтов: читаются, когда вкладка открыта. @type {{ at: number, list: { host: string, text: string, at: string }[], error?: string } | undefined} */
let news;

export const now = () => tab;
/** @param {string} id */
export const turn = (id) => { tab = names.some(([n]) => n === id) ? id : "own"; };
/** Под каким именем помнится выбор: у каждого списка он свой. */
export const spot = () => tab === "own" ? "sites" : `web:${tab}`;

/** @param {View} v @param {string} [q] @returns {Brief[]} */
export const found = (v, q = "") => (v.recent ?? []).filter((b) => (tab !== "reports" || b.at) && `${b.host} ${b.show}`.toLowerCase().includes(q));

/** @param {HTMLElement} box @param {View} v @param {(id: string) => void} pick */
export function drawTop(box, v, pick) {
  const many = { own: v.sites?.length, recent: v.recent?.length, watch: 0, reports: v.recent?.filter((b) => b.at).length };
  render([ask.form(true), h("div", { key: "tabs", class: "q-tabs w-tabs" }, h("div", { role: "tablist", "aria-label": "Что показать",
    onKeyDown: (/** @type {KeyboardEvent} */ e) => {
      const by = e.key === "ArrowRight" ? 1 : e.key === "ArrowLeft" ? -1 : 0;
      if (!by) return;
      e.preventDefault();
      pick(names[(names.findIndex(([id]) => id === tab) + by + names.length) % names.length]?.[0] ?? "own");
      document.getElementById(`web-${tab}`)?.focus();
    } },
    names.map(([id, title]) => h("button", { key: id, id: `web-${id}`, role: "tab", "aria-selected": id === tab, tabIndex: id === tab ? 0 : -1, class: "quiet", onClick: () => pick(id) }, title, h("i", null, many[/** @type {keyof typeof many} */ (id)] || "")))))], box);
}

/** @param {Brief} b */
const differs = (b) => !b.since ? "" : b.changes ? count(b.changes, "отличие", "отличия", "отличий") : "отличий нет";
/** Для узкого столбца: "отличий нет" при неполном ответе было бы неправдой. @param {Brief} b */
const short = (b) => b.unsure && !b.changes ? "не все ясно" : differs(b);

/** @param {HTMLElement} box @param {Brief[]} list @param {string | undefined} on @param {boolean} filtered */
export function drawRecent(box, list, on, filtered) {
  const stop = list.some((b) => b.host === on) ? on : list[0]?.host;
  render(list.length ? list.map((b) => h("div", { key: b.host, class: `row recent ${b.host === on ? "on" : ""}`, "data-row": b.host, role: "button", tabIndex: b.host === stop ? 0 : -1 },
    h("i", { class: `dot ${b.busy ? "info pulse" : b.level}` }), h("span", { class: "who" }, h("span", { class: "cut", title: b.show }, b.show), h("small", { class: "cut dim" }, b.busy ? "проверяю..." : ago(Date.parse(b.at ?? "")))),
    h("span", { class: `cut ${b.level === "bad" || b.level === "warn" ? b.level : ""}`, title: b.text }, b.text || "Жду ответа"), h("span", { class: `cut ${b.unsure ? "warn" : "dim"}`, title: b.unsure ? "Сравнить удалось не все" : undefined }, short(b))))
    : h("div", { key: "empty", class: "empty" }, filtered ? "Ничего не нашлось" : tab === "reports" ? "Отчетов пока нет" : "Разовых проверок пока нет",
      !filtered && h("p", null, `${tab === "reports" ? "Отчет для клиента появляется после разовой проверки. " : ""}Впиши имя сверху и нажми "Проверить". ${memory}.`)), box);
}

/** @param {HTMLElement} box @param {Brief | undefined} b @param {string} hint */
export function drawBrief(box, b, hint) {
  const report = tab === "reports";
  render(!b ? h("div", { key: "empty", class: "empty" }, hint) : h("div", { key: b.host, class: "card" },
    h("div", { class: "titled" }, h("h1", { class: "sel wrap" }, b.show), h("div", { class: `sel ${b.level === "skip" ? "dim" : b.level}` }, b.text || "Жду ответа"), b.at && h("div", { class: "small dim" }, `Разовая проверка ${stamp(b.at, b.since)}`)),
    b.since && h("div", { class: "dim" }, b.unsure && !b.changes ? `В том, что удалось сравнить с проверкой ${stamp(b.since, b.at)}, отличий нет` : `${differs(b).replace(/^о/, "О")} от проверки ${stamp(b.since, b.at)}`, b.unsure && h("div", { class: "small warn" }, "Сравнить удалось не все, подробности в карточке")),
    h("div", { class: "side" }, h("button", { class: "main", "data-go": "once", "data-id": b.host, "data-tab": report ? "report" : "" }, glyph(report ? "report" : "globe"), report ? "Открыть отчет" : "Открыть карточку")),
    h("div", { class: "more" }, h("button", { "data-go": "once", "data-id": b.host, "data-tab": report ? "" : "report" }, glyph(report ? "globe" : "report"), report ? "Открыть карточку" : "Отчет для клиента"),
      h("button", { "data-forget": b.host }, glyph("close"), "Забыть"))), box);
}

/** Что стоит на постоянной проверке и что недавно поменялось. @param {HTMLElement} box @param {View} v @param {() => void} again */
export function drawWatch(box, v, again) {
  const d = v.daily, own = v.sites ?? [], follows = own.filter((s) => s.follow), odd = v.sitesOdd ?? [];
  if (news?.at !== v.sitesLog) load(v.sitesLog, again);
  render(h("div", { key: "watch", class: "w-watch" },
    h("div", { class: "o-block" }, h("div", { class: "o-cap" }, h("h2", null, "Ежедневная проверка"), h("button", { "data-site": "daily" }, glyph("clock"), d?.on ? "Поменять" : "Настроить")),
      h("div", { class: d?.on && !d.other ? "ok" : d?.exists || d?.conflict || d?.error ? "warn" : "dim" }, dailyWord(d)),
      h("dl", null, h("dt", null, "охват"), h("dd", null, own.length ? `${count(own.length, "сайт", "сайта", "сайтов")} из списка` : "своих сайтов пока нет", odd.length > 0 && h("span", { class: "warn" }, `, не проверяются: ${odd.map((o) => o.host).join(", ")}`)),
        h("dt", null, "смотрит"), h("dd", null, "ответ главной страницы, срок сертификата, почту и срок домена"),
        h("dt", null, "не смотрит"), h("dd", null, "SEO, скорость и другие страницы: это видно разовой проверке"),
        h("dt", null, "уведомит"), h("dd", null, "на этой машине и только если стало хуже"))),
    h("div", { class: "o-block" }, h("h2", null, "Наблюдение, пока tim запущен"), follows.length ? follows.map((s) => h("div", { key: s.name, class: "o-cap" }, h("span", { class: "sel wrap" }, `${s.name}, раз в ${s.follow?.every} с`), h("button", { "data-act": "follow-stop", "data-args": JSON.stringify([s.name]) }, glyph("stop"), "Остановить")))
      : h("div", { class: "dim" }, own.length ? "Сейчас ни за кем. Включается в карточке своего сайта" : "Сначала добавь свой сайт")),
    h("div", { class: "o-block" }, h("h2", null, "Последние перемены"), news?.error && h("div", { class: "warn" }, news.error),
      news?.list.length ? h("div", { class: "w-news sel" }, news.list.map((c, i) => [h("span", { key: `at ${i}`, class: "dim" }, stamp(c.at)), h("b", { key: `host ${i}`, class: "wrap" }, c.host), h("span", { key: `text ${i}`, class: "wrap" }, c.text)])) : !news?.error && h("div", { class: "dim" }, news ? "Перемен в истории нет" : "Читаю..."))), box);
}

/** @param {number} at @param {() => void} again */
async function load(at, again) {
  news = { at, list: news?.list ?? [] };
  /** @type {{ list?: typeof news.list, error?: string }} */
  let got;
  try {
    got = await (await fetch("/api/sites/changes")).json();
  } catch {
    got = { error: "История не прочитана: tim не ответил" };
  }
  if (news.at !== at) return;
  news = { at, list: got.list ?? [], error: got.error };
  again();
}
