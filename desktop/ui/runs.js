// Итоги разборов: большие, поэтому берутся отдельно и только для открытого. Файлы к ним страница не читает, их держит Go.

/** @import { Result, Run } from "./types.js" */

/** @type {Record<string, { at: number, result?: Result }>} */
const kept = {};

/** Последний итог строки; новый подтянется сам и попросит перерисовать. @param {string} line @param {Run | undefined} r @param {() => void} again */
export function result(line, r, again) {
  const have = kept[line];
  if (r?.at && have?.at !== r.at) {
    kept[line] = { at: r.at, result: have?.result };
    fetch(`/api/run?${new URLSearchParams({ line })}`).then((x) => x.json()).then((got) => { kept[line] = { at: r.at, result: got }; again(); });
  }
  return have?.result;
}

/** Открыть или сохранить файл показанного итога. @param {string} line @param {string} kind @param {string} how @param {(text: string) => void} toast */
export async function file(line, kind, how, toast) {
  /** @type {{ path?: string, error?: string }} */
  let done;
  try {
    done = await (await fetch("/api/run/file", { method: "POST", body: new URLSearchParams({ line, kind, do: how }) })).json();
  } catch {
    done = { error: "tim не ответил, попробуй еще раз" };
  }
  if (done.error) toast(done.error.charAt(0).toUpperCase() + done.error.slice(1));
  else if (done.path) toast(how === "save" ? `Сохранено: ${done.path.split("/").at(-1)}` : "Карта открыта в браузере");
}
