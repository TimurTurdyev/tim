// Окошки раздела "Веб": список, наблюдение и ежедневная проверка. Каждое рисуется от своего состояния, поэтому ответ,
// пришедший во время набора, не трогает ни поле, ни курсор. Записать можно только ту разницу, что на экране.
import { h, render } from "./vendor/preact/index.js";
import { count, span } from "./html.js";

/** @import { Daily, SiteAnswer, SitePlan, View } from "./types.js" */
/** @typedef {{ popup: (html: string) => void, result: (title: string, text: string, copy: string) => void, act: (what: string, ...args: string[]) => unknown, pick: (name: string) => void }} Host */
/** @typedef {import("./vendor/preact/index.js").ComponentChildren} Kids */

const paces = [30, 60, 300];
const lost = "tim не ответил, проверь список заново";

/** @param {string} path @param {Record<string, string>} what @returns {Promise<any>} */
async function call(path, what) {
  try {
    return await (await fetch(`/api/${path}`, { method: "POST", body: new URLSearchParams(what) })).json();
  } catch {
    return { error: lost };
  }
}

/** Пустое окошко с местом для Preact. @param {Host} host @param {string} name */
function frame(host, name) {
  host.popup(`<div class="box ask login-box site-box" role="dialog" aria-modal="true" aria-label="${name}"></div>`);
  const box = document.querySelector(".site-box");
  return box instanceof HTMLElement ? box : null;
}

/** @param {Daily | undefined} d */
export const dailyLabel = (d) => d?.on ? `Каждый день в ${d.at}` : "Каждый день";
/** @param {Daily | undefined} d */
export const dailyTitle = (d) => d?.on ? `Ежедневная проверка в ${d.at}` : d?.exists || d?.loaded || d?.conflict || d?.error ? "Ежедневная проверка: нужно внимание" : "Ежедневная проверка выключена";

/** @param {Daily | undefined} d */
export const dailyWord = (d) => !d ? "Узнаю, что стоит сейчас..." : d.error ? d.error : d.foreign ? "Под этим именем стоит чужое задание" : d.on ? `Включена, каждый день в ${d.at}${d.other ? ", но не по этому списку" : ""}` : d.conflict ? "Включить нельзя" : d.stale ? "Система держит не то задание, что в файле. Время и список не подтвердить: включи заново или выключи" : d.exists ? "Файл задания есть, но система его не запускает" : "Выключена";

/** @param {string} kind @param {string} name @param {View} data @param {Host} host */
export function open(kind, name, data, host) {
  if (kind === "daily") return daily(data, host);
  if (kind === "follow") return follow(name, data, host);
  return list(kind === "edit" ? name : "", data, host, kind === "add" ? name : "");
}

/** Добавить сайт, а с name - поменять его имя или убрать. @param {string} name @param {View} data @param {Host} host @param {string} fresh имя, которое предложить */
function list(name, data, host, fresh) {
  const box = frame(host, name ? "Изменить сайт" : "Добавить сайт");
  if (!box) return;
  const odd = data.sitesOdd?.find((o) => o.item === name), label = odd?.host ?? name;
  let value = label || fresh, drop = false, busy = false, note = "", turn = 0;
  /** @type {SitePlan | null} */
  let plan = null;
  /** @type {Record<string, string>} */
  let shown = {};

  const consequences = () => {
    const s = data.sites?.find((x) => x.name === name), out = [];
    if (s?.follow) out.push("Наблюдение за ним остановится.");
    if (s?.steps?.busy || s?.busy) out.push("Идущая проверка остановится, ее ответ не запишется.");
    if (data.daily?.on) out.push(drop && data.sites?.length === 1 ? "Ежедневная проверка останется включенной, но проверять ей будет нечего." : `Ежедневная проверка в ${data.daily.at} возьмет новый список сама.`);
    return out;
  };
  const ask = async (/** @type {string} */ before = "") => {
    const mine = ++turn;
    plan = null;
    note = before;
    const what = drop ? { was: name } : { host: value.trim(), ...(name ? { was: name } : {}) };
    if (!drop && (!value.trim() || value.trim() === name)) return draw();
    draw();
    /** @type {SiteAnswer} */
    const got = await call("sites", what);
    if (mine !== turn || !box.isConnected) return;
    plan = got.plan ?? null;
    shown = what;
    note = before || got.error || "";
    draw();
  };
  const write = async () => {
    if (!plan || busy) return;
    const { code, host: fresh } = plan;
    busy = true;
    draw();
    /** @type {SiteAnswer} */
    const got = await call("sites", { ...shown, code });
    busy = false;
    if (got.done) {
      if (fresh) host.pick(fresh);
      if (!box.isConnected) return;
      const title = drop ? `${label} убран из списка` : odd ? `Запись исправлена: ${fresh}` : name ? `${name} заменен на ${fresh}` : `${fresh} добавлен`;
      return host.result(title, `${got.error ? `${got.error}\n\n` : ""}${got.done.backup ? "Прежний файл скопирован. " : ""}Команда ниже ${got.note}.\n\n${got.done.restore}\n\nЕсли файл открыт в редакторе, перечитай его там: иначе он вернет старое.`, got.done.restore);
    }
    if (!box.isConnected) return;
    if (got.changed) return ask(got.error);
    plan = null;
    note = got.error ?? lost;
    draw();
  };
  const draw = () => render([
    h("h1", { key: "title", class: "wrap" }, drop ? `Убрать ${label} из списка?` : odd ? `Исправить запись ${label}` : name ? `Изменить ${name}` : "Добавить сайт"),
    drop ? h("div", { key: "about", class: "text" }, "Сам сайт не меняется, tim просто перестает его проверять. Прошлая история останется на диске.")
      : h("div", { key: "field", class: "fields" }, h("label", { for: "site-name" }, "Имя сайта"), h("input", { id: "site-name", value, placeholder: "example.com", spellcheck: false, autocomplete: "off", autocapitalize: "off", disabled: busy,
        onInput: (/** @type {Event} */ e) => { if (e.currentTarget instanceof HTMLInputElement) { value = e.currentTarget.value; ask(); } },
        onKeyDown: (/** @type {KeyboardEvent} */ e) => { if (e.key === "Enter" && plan) { e.preventDefault(); write(); } } })),
    plan && h("div", { key: "where", class: "text" }, `В ${plan.file} поменяется только это:`),
    plan && h("div", { key: "diff", class: "lines sel" }, plan.diff.map((d) => h("div", { key: `${d.sign}${d.line}`, class: d.sign === "+" ? "plus" : "minus" }, `${d.sign} ${d.line}  ${d.text}`))),
    h("div", { key: "note", class: `text ${note ? "bad" : ""}`, role: "status" }, note || (plan ? [...plan.notes ?? [], ...name ? consequences() : [], "Перед записью делается копия. В сеть tim сейчас не ходит."].join("\n") : drop ? "" : "Проверяется главная страница по https. Проверка начнется, только когда ее запустишь.")),
    h("div", { key: "end", class: "end" }, name && !drop && h("button", { class: "danger quiet", onClick: () => { drop = true; ask(); }, disabled: busy }, "Убрать из списка"), h("span", { class: "grow" }),
      h("button", { "data-close": "" }, "Отмена"), h("button", { class: drop ? "danger" : "main", id: "site-yes", disabled: !plan || busy, onClick: write }, busy ? "Записываю..." : drop ? "Убрать" : name ? "Изменить" : "Добавить")),
  ], box);
  ask();
  const field = box.querySelector("input");
  field?.focus();
  field?.select();
}

/** @param {string} name @param {View} data @param {Host} host */
function follow(name, data, host) {
  const box = frame(host, "Следить за сайтом"), now = data.sites?.find((s) => s.name === name)?.follow;
  if (!box) return;
  let every = now?.every ?? 60;
  const draw = () => render([
    h("h1", { key: "title", class: "wrap" }, `Следить за ${name}`),
    h("div", { key: "pace", class: "fields" }, h("span", { class: "dim" }, "Раз в"), h("div", { class: "pick", role: "group", "aria-label": "Как часто" },
      paces.map((p) => h("button", { key: p, "aria-pressed": p === every, "data-pace": p, onClick: () => { every = p; draw(); } }, span(p))))),
    h("div", { key: "about", class: "text" }, `tim будет открывать https://${name}/ раз в ${span(every)}, пока запущен. Окно можно закрыть, выход из tim наблюдение останавливает.\nЕсли сайт не ответит два раза подряд, придет уведомление. Еще одно - когда он вернется.`),
    h("div", { key: "end", class: "end" }, h("button", { "data-close": "" }, "Отмена"), h("button", { class: "main", id: "follow-yes", disabled: now?.every === every, onClick: () => { host.popup(""); host.act("follow", name, String(every)); } }, now ? "Поменять" : "Следить")),
  ], box);
  draw();
  /** @type {HTMLElement | null} */ (box.querySelector('[aria-pressed="true"]'))?.focus();
}

/** @param {View} data @param {Host} host */
function daily(data, host) {
  const box = frame(host, "Ежедневная проверка");
  if (!box) return;
  let d = data.daily, at = d?.at || "09:30", busy = true, note = "", said = "";
  const scope = () => { const names = d?.names ?? []; return names.length ? `${count(names.length, "сайт", "сайта", "сайтов")}: ${names.slice(0, 4).join(", ")}${names.length > 4 ? ` и еще ${names.length - 4}` : ""}` : "пока ничего, список пуст"; }, skipped = () => d?.odd ? ` Еще ${count(d.odd, "запись", "записи", "записей")} списка tim не проверяет, их надо поправить.` : "";
  /** @param {string} what @param {string} text */
  const send = async (what, text) => {
    busy = true;
    note = said = "";
    draw();
    const got = await call("daily", what ? { do: what, at, code: d?.code ?? "" } : {});
    if (!box.isConnected) return;
    busy = false;
    d = got.state ?? d;
    note = got.error ?? "";
    said = note ? "" : text;
    if (!what && d?.at) at = d.at;
    draw();
  };
  const draw = () => {
    const stuck = !!d?.conflict || !!d?.error, there = !!d?.exists && !d.foreign && !d.error;
    render([
      h("h1", { key: "title" }, "Ежедневная проверка"),
      h("div", { key: "state", class: d?.on && !stuck && !d.other ? "ok" : stuck || there ? "warn" : "dim", role: "status" }, said || dailyWord(d)),
      d?.conflict && h("div", { key: "why", class: "text" }, d.conflict),
      h("div", { key: "time", class: "fields" }, h("label", { for: "daily-at" }, "Время"), h("input", { id: "daily-at", type: "time", value: at, disabled: busy || stuck, onInput: (/** @type {Event} */ e) => { if (e.currentTarget instanceof HTMLInputElement) { at = e.currentTarget.value; draw(); } } })),
      d?.other && h("div", { key: "other", class: "text warn" }, `В файле задания записан другой конфиг: ${d.other}. Что в нем за сайты, отсюда не видно. Кнопка ниже переведет задание на ${d.config}.`),
      h("div", { key: "scope", class: "text" }, `${d?.other ? "После перевода проверит" : "Проверит"} ${scope()}.${skipped()}\nОтвет, сертификат, почта и срок домена. Уведомления только на этом Mac. Серверы по SSH не проверяются.`),
      h("div", { key: "how", class: "dim small wrap" }, `Время местное. Работает и без открытого tim. Если машина в это время спит, проверка пройдет после пробуждения.${d?.file ? ` Задание: ${d.file}` : ""}`),
      note && h("div", { key: "note", class: "text bad", role: "alert" }, note),
      h("div", { key: "end", class: "end" }, there && h("button", { class: "danger quiet", id: "daily-off", disabled: busy, onClick: () => send("off", "Выключена") }, "Выключить"), h("span", { class: "grow" }), h("button", { "data-close": "" }, "Закрыть"),
        h("button", { class: "main", id: "daily-on", disabled: busy || stuck || !at || (d?.on && !d.other && at === d.at), onClick: () => send("on", `Включена, каждый день в ${at}`) }, busy && d ? "Минуту..." : d?.other ? "Перевести сюда" : d?.on ? "Сменить время" : "Включить")),
    ], box);
  };
  draw();
  /** @type {HTMLElement | null} */ (box.querySelector("[data-close]"))?.focus();
  send("", "");
}
