// Что изменилось, пока смотрели разбор: снимок данных при уходе против нынешних. Приписывается только то, что сказал сам разбор.

/** @import { Check, Level, Run, Server, Site, Told, Trouble, View } from "./types.js" */
/** Снимок при уходе. @typedef {{ since: number, view: View }} Left */
/** good - стало лучше, bad и warn - хуже или ответа нет, dim - все как было. @typedef {{ tone: "ok" | "warn" | "bad" | "dim", text: string }} Line */
/** @typedef {{ line: string, at: number, busy: boolean, lines: Line[], left: string, unsure: string, failed: boolean, tone: Line["tone"] }} Note */
// left - какие беды остались, unsure - почему об остальном сказать нельзя, failed - ответа не было.
/** Строка на месте ушедшей беды. after - id строки, за которой она стояла. @typedef {{ id: string, group: number, before: string[], from: Trouble["from"], ref: string, title: string, was: string, text: string, tone: Line["tone"] }} Ghost */

/** @type {Record<string, [string, string]>} имя и что сказать, когда беда ушла */
const words = { сайт: ["ответ сайта", "сайт теперь отвечает нормально"], сертификат: ["сертификат", "сертификат теперь в порядке"], почта: ["почта", "почта теперь в порядке"], домен: ["регистрация", "регистрация теперь в порядке"] };
/** @param {Level | undefined} l */
const ill = (l) => l === "bad" || l === "warn";
/** @param {Check} c */
const saying = (c) => c.why || c.text;
/** @param {Level} l @returns {Line["tone"]} */
const toneOf = (l) => l === "bad" ? "bad" : "warn";

/** Разборы, которые ответили после ухода или еще отвечают; новые первыми. @param {Left} left @param {View} v */
const runsSince = (left, v) => (v.runs ?? []).filter((r) => r.busy || r.ended >= left.since).sort((a, b) => Number(b.busy) - Number(a.busy) || b.ended - a.ended);

/** @param {Told} t @param {Check | undefined} was @param {Check | undefined} now @returns {Line | null} */
function siteLine(t, was, now) {
  const [name] = words[t.check ?? ""] ?? [t.check ?? ""];
  if (t.state === "unknown") return { tone: "warn", text: `${name}: ответа нет, показано прежнее` };
  if (t.state === "partial") return { tone: "warn", text: `${name}: DNS ответил не на все, недостающее осталось прежним` };
  // Новее ответа разбора уже что-то есть: это сказал не он.
  if (t.state !== "taken" || !now || now.level !== t.level || now.text !== t.text) return null;
  if (ill(now.level)) {
    if (!was || was.level === "skip") return { tone: toneOf(now.level), text: `${name}: ${saying(now)}` };
    if (!ill(was.level)) return { tone: toneOf(now.level), text: `${name}: появилась проблема, ${saying(now)}` };
    return was.level === now.level && saying(was) === saying(now) ? { tone: "dim", text: `${name}: без изменений, ${saying(now)}` }
      : { tone: toneOf(now.level), text: `${name}: было "${saying(was)}", теперь "${saying(now)}"` };
  }
  if (was && ill(was.level)) return { tone: "ok", text: words[t.check ?? ""]?.[1] ?? `${name}: теперь в порядке` };
  return { tone: "dim", text: !was || was.level === "skip" ? `${name}: в порядке` : `${name}: без изменений, в порядке` };
}

/** @param {Site} s @param {Set<string>} named о чем уже сказано */
const others = (s, named) => (s.checks ?? []).filter((c) => ill(c.level) && !named.has(c.name)).map((c) => words[c.name]?.[0] ?? c.name);

/** Что беспокоит на сервере: по каждому месту худший уровень и слова. @param {Server | undefined} s @returns {Map<string, { level: Level, text: string }>} */
function worries(s) {
  /** @type {Map<string, { level: Level, text: string }>} */
  const out = new Map((s?.news ?? []).map((x) => [x, { level: "warn", text: "" }]));
  for (const f of s?.findings ?? []) {
    if (!ill(f.level)) continue;
    const key = f.area ?? f.text, was = out.get(key);
    out.set(key, { level: was?.level === "bad" || f.level === "bad" ? "bad" : "warn", text: [was?.text, f.text].filter(Boolean).join(", ") });
  }
  return out;
}

/** @param {Told} t @param {Server | undefined} was @param {Server} now @returns {{ lines: Line[], kept: string[] } | null} */
function serverNote(t, was, now) {
  if (t.state !== "taken" || now.at !== t.at || now.group === 3) return null;
  const before = worries(was), after = worries(now), known = !!was?.at;
  const gone = [...before.keys()].filter((x) => !after.has(x)), fresh = [...after.keys()].filter((x) => !before.has(x));
  /** @type {Line[]} */
  const lines = [];
  /** @type {string[]} */
  const kept = [];
  if (was?.group === 3) lines.push({ tone: "ok", text: "снова отвечает" });
  if (gone.length) lines.push({ tone: "ok", text: `больше нет: ${gone.join(", ")}` });
  if (fresh.length) lines.push({ tone: fresh.some((x) => after.get(x)?.level === "bad") ? "bad" : "warn", text: `${known ? "появилось" : "замечания"}: ${fresh.join(", ")}` });
  for (const [key, x] of after) {
    const old = before.get(key);
    if (!old) continue;
    if (old.level === x.level && old.text === x.text) { kept.push(key); continue; }
    const how = old.level === x.level ? "изменилось" : x.level === "bad" ? "стало хуже" : "стало легче";
    lines.push({ tone: x.level === "bad" ? "bad" : "warn", text: `${key} - ${how}: было "${old.text}", теперь "${x.text}"` });
  }
  if (!lines.length) lines.push({ tone: "dim", text: known ? "без изменений" : "ответил" });
  return { lines, kept };
}

/** Что разборы сказали об объекте с момента ухода. @param {Left} left @param {View} v @param {string} from @param {string | undefined} ref @returns {Note | null} */
export function noteOf(left, v, from, ref) {
  const site = from === "sites" ? v.sites?.find((s) => s.name === ref) : undefined, server = from === "servers" ? v.servers?.find((s) => s.name === ref) : undefined;
  if (!site && !server) return null;
  /** @type {Line[]} */
  const lines = [];
  /** @type {Set<string>} */
  const named = new Set();
  /** @type {Run | undefined} */
  let last;
  /** @type {string[]} */
  let kept = [];
  let whole = false, failed = false;
  for (const r of runsSince(left, v)) {
    for (const t of (r.told ?? []).filter((x) => x.from === from && x.ref === ref)) {
      if (whole || named.has(t.check ?? "")) continue;
      /** @type {(Line | null)[]} */
      let said = [];
      if (t.state === "asking") said = [{ tone: "dim", text: "разбор еще идет" }];
      else if (t.state === "stopped") said = [{ tone: "dim", text: "разбор остановлен, данные прежние" }];
      else if (t.state === "failed") said = [{ tone: "warn", text: server ? `не ответил: ${t.text}` : `ответа нет, данные прежние: ${t.text}` }];
      else if (site) said = [siteLine(t, left.view.sites?.find((s) => s.name === ref)?.checks?.find((c) => c.name === t.check), site.checks?.find((c) => c.name === t.check))];
      else if (server) {
        const n = serverNote(t, left.view.servers?.find((s) => s.name === ref), server);
        said = n?.lines ?? [];
        kept = n?.kept ?? [];
      }
      const good = said.filter((x) => x !== null);
      if (!good.length) continue;
      lines.push(...good);
      last ??= r;
      failed ||= t.state === "failed";
      if (t.check) named.add(t.check);
      else if (t.state !== "asking") whole = true;
    }
  }
  if (!last) return null;
  if (site) kept = others(site, named);
  // Одинаковые "без изменений" по каждой проверке ничего не говорят.
  const news = lines.filter((x) => x.tone !== "dim" || !x.text.endsWith("без изменений, в порядке"));
  const shown = news.length ? news : [{ tone: /** @type {const} */ ("dim"), text: "без изменений" }];
  const tones = shown.map((x) => x.tone), tone = tones.includes("bad") ? "bad" : tones.includes("warn") ? "warn" : tones.includes("ok") ? "ok" : "dim";
  return { line: last.line, at: last.ended, busy: last.busy, lines: shown, left: kept.length ? `Осталось: ${kept.join(", ")}` : "", unsure: site?.group === 3 ? site.at ? "Остальное проверено не все" : "Остальное еще не проверяли" : "", failed, tone };
}

/** Строки ушедших бед: те, о ком говорил разбор, и та, на которой стояли. @param {Left} left @param {View} v @param {string | undefined} id @returns {Ghost[]} */
export function ghosts(left, v, id) {
  const now = v.troubles ?? [], was = left.view.troubles ?? [];
  return was.filter((t) => !now.some((x) => x.id === t.id || (!!t.ref && x.from === t.from && x.ref === t.ref))).flatMap((t) => {
    const n = noteOf(left, v, t.from, t.ref), said = n?.lines.map((x) => x.text).join(", ");
    if (t.id !== id && (t.group === 2 || n?.tone !== "ok")) return [];
    const mine = was.filter((x) => x.group === t.group), text = n?.tone === "ok" ? `${said}${n.unsure && `. ${n.unsure}`}` : `в списке больше нет${n ? `; ${said}` : ", обновилось без разбора"}`;
    return [{ id: t.id, group: t.group, before: mine.slice(0, mine.indexOf(t)).map((x) => x.id), from: t.from, ref: t.ref ?? "", title: t.title, was: t.text, text, tone: n?.tone ?? "dim" }];
  });
}

/** Что сказал разбор, из которого вернулись в поиск; о других молчим. @param {Left} left @param {View} v @param {string} line @returns {{ ref: string, note: Note } | null} */
export function noteOfRun(left, v, line) {
  const own = { ...v, runs: (v.runs ?? []).filter((r) => r.line === line) };
  for (const t of own.runs[0]?.told ?? []) {
    const note = noteOf(left, own, t.from, t.ref);
    if (note) return { ref: t.ref, note };
  }
  return null;
}
