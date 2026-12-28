// Сайт глазами посетителя: страницу невидимо открывает настоящий движок Safari со скриптами. Ведет заход Go, здесь только показ.
import { h } from "./vendor/preact/index.js";
import * as ask from "./ask.js";
import { glyph, stamp } from "./ask.js";

/** @import { LookRow, Once, Visit, VisitSide } from "./types.js" */

const sides = { desk: ["С компьютера", "Снимок: сайт на компьютере"], phone: ["С телефона", "Снимок: сайт на телефоне"] };

/** @param {Once} o */
export const start = (o) => { ask.order("visit", { name: o.host }); };

/** @param {string} l */
const tone = (l) => l === "bad" || l === "warn" ? l : "";

/** Худшее из увиденного, для точки на вкладке. @param {Visit | undefined} v */
export const level = (v) => ["bad", "warn"].find((l) => v?.sides?.some((s) => !s.busy && (s.level === l || s.rows?.some((r) => r.level === l)))) ?? "";

/** Худшее из того, открылся ли сайт: мелочи самой страницы сюда не входят. @param {Visit} v */
export const opened = (v) => v.error ? "bad" : ["bad", "warn", "info"].find((l) => v.sides?.some((s) => s.level === l)) ?? "ok";

/** Одной фразой для обзора. @param {Visit} v */
export function said(v) {
  const list = v.sides ?? [], [a] = list;
  return a && list.every((s) => s.text === a.text) ? a.text : list.map((s) => `${sides[s.side][0]?.toLowerCase()}: ${s.text.charAt(0).toLowerCase()}${s.text.slice(1)}`).join("; ");
}

/** @param {LookRow} r */
const row = (r) => h("div", { key: r.id, class: "v-row", "data-record": r.id }, h("span", { class: "dim" }, r.name),
  h("div", null, h("div", { class: `sel wrap ${tone(r.level)}` }, r.text), r.note && h("div", { class: "small dim sel wrap" }, r.note)));

/** @param {VisitSide} s */
const side = (s) => h("section", { key: s.side, class: "v-side", "data-side": s.side },
  h("h2", null, sides[s.side][0]),
  s.busy ? h("div", { class: "info v-said" }, h("i", { class: "dot pulse" }), h("span", null, s.codes?.length ? `Ответ ${(s.moves ?? 0) > s.codes.length ? s.codes.at(-1) : s.codes.join(", потом ")}, жду страницу...` : "Открываю..."))
    : h("div", { class: `v-said ${tone(s.level)}` }, h("i", { class: `dot ${s.level}` }), h("b", { class: "sel" }, s.text)),
  s.shot && h("img", { class: `v-shot ${s.side}`, src: `/api/visit/shot?id=${s.shot}`, alt: sides[s.side][1] }),
  !!s.rows?.length && h("div", null, s.rows.map(row)));

/** @param {Once} o */
export function draw(o) {
  const v = o.visit;
  if (!v) return h("div", { key: "novisit", class: "o-intro" }, h("b", null, "Увидеть сайт как посетитель"),
    h("p", { class: "dim" }, "tim невидимо откроет главную движком Safari: со скриптами и картинками, с компьютера и с телефона. Так проходится проверка браузера, на которой останавливается обычный запрос."),
    h("p", { class: "dim" }, "Сайт увидит обычный заход, его счетчики тоже. Вход и cookie из твоего браузера сюда не попадают, после захода все стирается. Настройки запроса здесь не действуют."),
    h("div", null, h("button", { id: "visit-go", class: "main", onClick: () => start(o) }, glyph("eye"), "Открыть как посетитель")));
  return h("div", { key: "visit", class: "v-page" },
    h("div", { class: "o-cap" }, h("span", { class: "dim", role: "status" }, v.busy ? `Открываю https://${o.show}/ движком Safari` : `Движок Safari на этом Mac, ${stamp(v.ended)}`),
      v.busy ? h("button", { id: "visit-stop", onClick: () => { ask.order("unvisit"); } }, glyph("stop"), "Остановить") : h("button", { id: "visit-go", onClick: () => start(o) }, glyph("refresh"), "Открыть еще раз")),
    v.error && h("div", { class: "bad" }, v.error.charAt(0).toUpperCase() + v.error.slice(1)),
    h("div", { class: "v-sides" }, (v.sides ?? []).map(side)));
}
