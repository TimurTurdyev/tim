// Окошки правки и удаления записи ~/.ssh/config: сначала точная разница, потом запись ровно ее.
import { esc } from "./html.js";

/** @import { Login, LoginAnswer, LoginPlan } from "./types.js" */
/** @typedef {{ popup: (html: string) => void, result: (title: string, text: string, copy: string) => void }} Host */

const fields = /** @type {const} */ ([["hostname", "host", "адрес"], ["user", "user", "пользователь"], ["port", "port", "порт"]]);

/** @param {Record<string, string>} what @returns {Promise<LoginAnswer>} */
async function call(what) {
  try {
    return await (await fetch(`/api/login?${new URLSearchParams(what)}`, { method: "POST" })).json();
  } catch {
    return { error: "tim не ответил, файл мог не измениться: проверь запись" };
  }
}

/** @param {LoginPlan} p */
const lines = (p) => p.diff.map((d) => `<div class="${d.sign === "+" ? "plus" : "minus"}">${esc(`${d.sign} ${d.line}  ${d.text.replaceAll("\t", "    ")}`)}</div>`).join("");

/** @param {"edit" | "drop"} kind @param {Login} l @param {Host} host */
export function open(kind, l, host) {
  const drop = kind === "drop";
  host.popup(`<div class="box ask login-box" role="dialog" aria-modal="true"><h1 class="wrap">${drop ? "Удалить запись" : "Поправить"} ${esc(l.alias)}${drop ? "?" : ""}</h1>${
    drop ? '<div class="text">Алиас исчезнет из этого файла. Ключи и сам сервер не меняются. Из ~/.ssh/config уйдут строки:</div>'
      : `<div class="fields">${fields.map(([key, id, title]) => `<label for="l-${id}">${title}</label>${l.own?.[key] ? `<input id="l-${id}" value="${esc(l.own[key])}" spellcheck="false" autocomplete="off">` : '<span class="dim">в записи не задан, добавь в редакторе</span>'}`).join("")}</div>`
  }<div class="lines sel" hidden></div><div class="text" id="l-note" role="status"></div><div class="end"><button data-close>Отмена</button><button class="${drop ? "danger" : "main"}" id="l-yes" disabled>${drop ? "Удалить запись" : "Записать"}</button></div></div>`);
  const box = document.querySelector(".login-box"), list = box?.querySelector(".lines"), note = box?.querySelector("#l-note"), yes = box?.querySelector("#l-yes");
  if (!box || !(list instanceof HTMLElement) || !note || !(yes instanceof HTMLButtonElement)) return;
  const calm = drop ? "Перед записью файл копируется. Как вернуть, tim покажет сразу после удаления." : "Остальное в ~/.ssh/config останется байт в байт. Перед записью делается копия.";
  /** Что показано: записать можно только это. @type {{ what: Record<string, string>, code: string } | null} */
  let seen = null;
  let turn = 0;
  /** @param {string} text @param {boolean} [bad] */
  const say = (text, bad = false) => { note.textContent = text; note.classList.toggle("bad", bad); };
  const values = () => Object.fromEntries(fields.map(([, id]) => [id, /** @type {HTMLInputElement | null} */ (box.querySelector(`#l-${id}`))?.value.trim() ?? ""]));
  /** @param {string} [before] что случилось до этого */
  const plan = async (before = "") => {
    const mine = ++turn;
    /** @type {Record<string, string>} */
    const what = drop ? { alias: l.alias, drop: "1" } : { alias: l.alias, ...values() };
    seen = null;
    yes.disabled = true;
    const empty = !drop && fields.some(([key, id]) => l.own?.[key] && !values()[id]), same = !drop && fields.every(([key, id]) => (l.own?.[key] ?? "") === values()[id]);
    const got = empty || same ? {} : await call(what);
    if (mine !== turn || !box.isConnected) return;
    list.hidden = !got.plan;
    list.innerHTML = got.plan ? lines(got.plan) : "";
    if (got.plan) seen = { what, code: got.plan.code };
    yes.disabled = !seen;
    say(before || got.error || (empty ? "Пустым значение не бывает: убрать строку можно в редакторе" : [...got.plan?.notes ?? [], calm].join("\n")), !!(before || got.error || empty));
  };
  yes.addEventListener("click", async () => {
    if (!seen) return;
    const { what, code } = seen;
    seen = null;
    yes.disabled = true;
    turn++;
    const got = await call({ ...what, code });
    if (got.done) return host.result(drop ? `Запись ${l.alias} удалена` : `Запись ${l.alias} изменена`, `Прежний файл скопирован. Команда ниже ${got.note}.\n\n${got.done.restore}\n\nЕсли файл открыт в редакторе, перечитай его там: иначе он вернет старое.`, got.done.restore);
    if (!box.isConnected) return;
    if (got.changed) return plan(got.error);
    say(got.error ?? "Не вышло", true);
  });
  box.addEventListener("input", () => plan());
  /** @type {HTMLElement | null} */ (box.querySelector("input") ?? box.querySelector("[data-close]"))?.focus();
  plan();
}
