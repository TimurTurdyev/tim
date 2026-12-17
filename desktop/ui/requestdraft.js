// Черновик запроса: чистый вид, что в нем секрет и отличается ли он от сохраненного.

/** @import { Pair, Template } from "./types.js" */
/** Черновик, где все поля на месте. @typedef {{ method: string, url: string, query: Pair[], headers: Pair[], auth: { kind: string, header: string, user: string, value: string }, body_kind: string, body: string }} Draft */

export const methods = ["GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"];
/** @type {[string, string][]} */
export const auths = [["", "Без авторизации"], ["bearer", "Bearer"], ["basic", "Basic"], ["key", "Ключ в заголовке"]];
/** @type {[string, string][]} */
export const bodies = [["", "Без тела"], ["json", "JSON"], ["text", "Текст"]];

const secretName = /authorization|cookie|token|secret|password|passwd|api-?key|access-key|session|signature|credential|private|csrf|xsrf|jwt|^\s*x-auth\s*$/i;
const ref = /^\s*(?:(?:Bearer|Basic|Token|ApiKey|Api-Key|Key) )?\{\{\s*[\p{L}\p{N}_.-]+\s*\}\}\s*$/iu;
const open = (/** @type {string | undefined} */ v) => v && ref.test(v) ? v : "";

/** @param {Template} [t] @returns {Draft} */
export const asDraft = (t) => ({ method: t?.method ?? "GET", url: t?.url ?? "", query: structuredClone(t?.query ?? []), headers: structuredClone(t?.headers ?? []),
  auth: { kind: t?.auth?.kind ?? "", header: t?.auth?.header ?? "", user: t?.auth?.user ?? "", value: t?.auth?.value ?? "" }, body_kind: t?.body_kind ?? "", body: t?.body ?? "" });

/** Значение прячется, если так сказал человек или имя заголовка. @param {Pair} p @param {boolean} header */
export const hidden = (p, header) => !!p.secret || (header && secretName.test(p.name));

/** Что уйдет в Go: без пустых строк. @param {Draft} d @returns {Template} */
export const full = (d) => ({ ...d, query: d.query.filter((p) => p.name || p.value), headers: d.headers.filter((p) => p.name || p.value), body: d.body_kind ? d.body : "" });

/** То же без набранных секретов: для показа цели и сравнения с сохраненным. Ссылки {{имя}} остаются. @param {Draft} d @returns {Template} */
export function bare(d) {
  const t = full(d);
  const rows = (/** @type {Pair[] | undefined} */ list, /** @type {boolean} */ header) => (list ?? []).map((p) => hidden(p, header) ? { ...p, secret: true, value: open(p.value) } : p);
  return { ...t, query: rows(t.query, false), headers: rows(t.headers, true), auth: { ...d.auth, user: open(d.auth.user), value: open(d.auth.value) } };
}

/** Отпечаток того, что легло бы на диск: по нему видно несохраненное. Правила те же, что у Keep в Go. @param {Draft} d */
export function print(d) {
  const t = bare(d), a = d.auth, rows = (/** @type {Pair[] | undefined} */ list) => (list ?? []).map((p) => [p.name, p.value ?? "", !!p.bare, !!p.off, !!p.secret]);
  const auth = [a.kind, a.kind === "key" ? a.header.trim() ? a.header : "X-API-Key" : "", a.kind === "basic" ? open(a.user) : "", a.kind ? open(a.value) : ""];
  return JSON.stringify([t.method, t.url.trim(), rows(t.query), rows(t.headers), auth, t.body_kind, t.body]);
}

/** Набраны ли секреты прямо в запросе. @param {Draft} d */
export const typed = (d) => (!!d.auth.kind && [d.auth.value, d.auth.kind === "basic" ? d.auth.user : ""].some((v) => v && !ref.test(v))) || [...d.query.filter((p) => hidden(p, false)), ...d.headers.filter((p) => hidden(p, true))].some((p) => p.value && !ref.test(p.value));

/** Тот же черновик без набранных секретов. @param {Draft} d */
export const cleaned = (d) => ({ ...d, ...(({ query, headers, auth }) => ({ query: query ?? [], headers: headers ?? [], auth: asDraft({ method: "", url: "", auth }).auth }))(bare(d)) });

export const example = () => asDraft({ method: "POST", url: "http://localhost:8080/orders", body_kind: "json", body: '{\n  "customer": "Анна",\n  "items": [\n    { "sku": "TEA-250", "count": 2 }\n  ]\n}' });
