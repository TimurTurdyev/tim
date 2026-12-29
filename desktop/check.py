#!/usr/bin/env python3
"""Сценарий для окна: проверочная сборка работает скрыто в своей временной домашней папке с выдуманными серверами,
модами и пробным процессом. Снимки - build/shots. Запуск: make check, одна часть - check.py --tools --logins, --album, --quick, --results, --once, --visit, --web, --domain, --overview, --servers, --sites или --requests."""
import check_album
import check_copies
import check_domain
import check_logins
import check_once
import check_overview
import check_quick
import check_requests
import check_results
import check_servers
import check_sites
import check_tools
import check_update
import check_visit
import check_web
import base64, contextlib, datetime, json, os, pathlib, socket, subprocess, sys, tempfile, time, urllib.request

HERE = pathlib.Path(__file__).resolve().parent
SHOTS = HERE / "build/shots"


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


PORT, MCP = free_port(), free_port()
KEEP = ("PATH", "LANG", "TMPDIR", "USER", "DISPLAY", "XAUTHORITY", "WAYLAND_DISPLAY", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS",
        "WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS", "LIBGL_ALWAYS_SOFTWARE")
failed, calls = [], 0

SSH = """#!/bin/sh
# Подставной ssh: alpha отвечает сразу, beta через 3 секунды, gamma не отвечает. Вход - из подставного конфига.
for a in "$@"; do case "$a" in -*|*=*|*" "*) ;; *) grep -q "^Host $a\\$" "$HOME/.ssh/config" && host=$a;; esac; done
get() { awk -v h="$host" -v k="$1" '$1=="Host"{on=($2==h)} on&&$1==k{print $2;exit}' "$HOME/.ssh/config"; }
name=$(get HostName) user=$(get User)
case "$*" in *-G*) echo "$host" >> "$HOME/ssh-g.log"; printf 'hostname %s\\nport 22\\nuser %s\\n' "${name:-$host.invalid}" "${user:-deploy}"; exit;; esac
echo "$host" >> "$HOME/ssh.log"
[ -e "$HOME/down-$host" ] && exit 255
[ -e "$HOME/slow-$host" ] && { rm "$HOME/slow-$host"; sleep 5; }
case "$host" in beta) sleep 3;; gamma) exit 255;; esac
cat "$HOME/server.txt"
"""
DU = """#!/bin/sh
# Подставной du: каждая папка весит 2 GB, а с файлом slow замер не кончается.
for last; do :; done
[ -e "$HOME/slow" ] && exec sleep 97
printf '2097152\\t%s\\n' "$last"
"""
GOOD = """#!/bin/sh
# tim: title="Пробный мод" every=5s icon=box
cat <<J
{"title": "Пробный мод", "verdict": {"level": "ok", "text": "живой"}, "blocks": [
 {"heading": "Раздел"}, {"facts": [{"key": "место", "value": "92%", "level": "warn"}]},
 {"table": {"columns": [{"title": "имя", "style": "key"}, {"title": "вес", "kind": "bytes"}, {"title": "возраст", "kind": "duration"}],
  "rows": [["первый", 1048576, 90], ["<b>второй</b>", 5368709120, 86400]]}},
 {"findings": [{"area": "диск", "level": "bad", "text": "кончается", "why": "осталось мало", "fix": "почистить"}]},
 {"next": [{"text": "Создать файл", "command": "echo сделано; touch @MARK@"}]}]}
J
"""


# Проверочное окно и все, что оно запускает, живет без внешней сети, расписания и уведомлений. На Linux такой ограды нет,
# там сеть подменена только внутри окна. mDNSResponder закрыть нельзя: без него WebKit не открывает страницу, поэтому Go
# в окне ищет имена сам (GODEBUG), а его запросы наружу ограда уже не пускает.
FENCE = """(version 1)(allow default)
(deny network-outbound (remote ip "*:*")) (allow network-outbound (remote ip "localhost:*"))
(deny process-exec (literal "/bin/launchctl") (literal "/usr/bin/osascript"))"""
FENCED = ["/usr/bin/sandbox-exec", "-p", FENCE] if sys.platform == "darwin" else []
PROBE = """import socket, subprocess
def no(f):
    try: f()
    except OSError: return True
def dial(kind):
    s = socket.socket(socket.AF_INET, kind); s.settimeout(3); s.connect(("192.0.2.1", 443)); s.send(b"x")
print(no(lambda: dial(socket.SOCK_STREAM)), no(lambda: dial(socket.SOCK_DGRAM)),
      no(lambda: subprocess.run(["/bin/launchctl", "version"])), no(lambda: subprocess.run(["/usr/bin/osascript", "-e", "1"])))"""


# launchctl на файлах: loaded - какое задание загружено, no-<действие> - действие отказывает.
LAUNCHCTL = """#!/bin/sh
cd "$HOME" || exit 1
case "$*" in *dev.tim.sites*) ;; *) exit 113 ;; esac
[ -f "no-$1" ] && exit 5
case "$1" in
print) [ -f loaded ] || exit 113; echo "path = $(cat loaded)"; echo "arguments = {"
  sed -n '/<array>/,/<\\/array>/s/.*<string>\\(.*\\)<\\/string>.*/\\1/p' copy; echo "}" ;;
bootstrap) echo "$3" > loaded; cp "$3" copy ;;
bootout) rm loaded ;;
esac
"""


def fence():
    """Ограда проверяется до окна: не держит - дальше нельзя."""
    if not FENCED:
        return
    out = subprocess.run([*FENCED, sys.executable, "-c", PROBE], capture_output=True, text=True).stdout.split()
    ok("из песочницы нет выхода в сеть, к расписанию и уведомлениям", out == ["True"] * 4, str(out))
    if out != ["True"] * 4:
        raise SystemExit("проверочное окно не изолировано")


def rpc(method, params):
    global calls
    calls += 1
    body = json.dumps({"jsonrpc": "2.0", "id": calls, "method": method, "params": params}).encode()
    req = urllib.request.Request(f"http://127.0.0.1:{MCP}/mcp", body,
                                 {"Content-Type": "application/json", "Accept": "application/json, text/event-stream"})
    text = urllib.request.urlopen(req, timeout=15).read().decode()
    if text.startswith(("event:", "data:")):
        text = [line[5:] for line in text.splitlines() if line.startswith("data:")][-1]
    return json.loads(text)


def tool(name, window="main", **args):
    r = rpc("tools/call", {"name": name, "arguments": {"window": window, **args}})
    if "error" in r or r["result"].get("isError"):
        raise SystemExit(f"{name} {args}: {r}")
    text = r["result"]["content"][0]["text"]
    try:
        return json.loads(text)
    except ValueError:
        return text


def js(expr, window="main"):
    return tool("js_eval", window, js=f"const $ = (q) => document.querySelector(q), text = (q) => $(q)?.innerText ?? ''; return ({expr})")


def token(*parts):
    return ".".join([base64.urlsafe_b64encode(json.dumps(p).encode()).decode().rstrip("=") for p in parts] + ["c2lnbg"])


def view(expr):
    return tool("js_eval", js=f"const v = await (await fetch('/api/view')).json(); return ({expr})")


def key(code, meta=False):
    flags = "metaKey: true, ctrlKey: true" if meta else ""
    js(f"document.dispatchEvent(new KeyboardEvent('keydown', {{code: '{code}', bubbles: true, {flags}}}))")


def click(selector):
    js(f"$({json.dumps(selector)}).click() ?? 1")


def wait(expr, seconds=10, read=js):
    end = time.time() + seconds
    while time.time() < end:
        if read(expr) is True:
            return True
        time.sleep(.2)
    return False


def ok(what, good, more=""):
    print("ок  " if good else "НЕТ ", what, more if not good else "", flush=True)
    if not good:
        failed.append(what)


def shot(name, light=False, window="main"):
    js("document.getAnimations().forEach((a) => a.effect?.getTiming().iterations === Infinity || a.finish()) ?? 1")  # в скрытом окне кадров нет
    path = SHOTS / f"{name}.png"
    path.unlink(missing_ok=True)
    what = ("" if window == "main" else f"{window}-") + ("shot-light" if light else "shot")
    tool("js_eval", js=f"await fetch('/api/do?' + new URLSearchParams({{what: '{what}', arg: {json.dumps(str(path))}}}), {{method: 'POST'}}); return 1")
    for _ in range(30):
        time.sleep(.1)
        if path.exists():
            return


def saved_site(home, name, mail):
    checks = [("сайт", "ok", "200", ""), ("сертификат", "ok", "60 дн", ""), ("почта", mail, "плохо" if mail == "bad" else "ок", "почта: нет DMARC" if mail == "bad" else ""), ("домен", "ok", "200 дн", "")]
    row = {"Name": name, "Checks": [dict(zip(("Name", "Level", "Text", "Detail"), c)) for c in checks]}
    at = datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(hours=3)
    path = home / f".local/state/tim/checks/{name}.json"
    path.write_text(json.dumps({"fetched": at.isoformat(), "value": row}))


def ask(query):
    """Запрос в Cmd+K."""
    js("window.tim.find()")
    js(f"($('#query').value = {json.dumps(query)}, $('#query').dispatchEvent(new Event('input', {{bubbles: true}})))")


def back_section():
    """Возврат на то же место: строка, фильтр, прокрутка и поиск."""
    js("window.tim.go('sites')")
    js("($('#filter').value = 'mail', $('#filter').dispatchEvent(new Event('input', {bubbles: true})))")
    click("[data-row='mail.invalid']")
    ok("переход из меню возврата не оставляет", js("!$('[data-back]')") is True)
    click("aside [data-run='cert mail.invalid']")
    ok("из разбора видно, куда вернуться", wait("text('h1') === 'cert mail.invalid' && text('[data-back]') === 'Веб'"), js("text('header')"))
    key("Escape")
    same = "text('h1') === 'Веб' && $('#filter').value === 'mail' && $('.row.on').dataset.row === 'mail.invalid' && document.querySelectorAll('.row.site').length === 1"
    ok("Esc вернул строку и фильтр", wait(same), js("text('header')"))
    click("aside [data-run='cert mail.invalid']")
    wait("text('h1') === 'cert mail.invalid'")
    key("BracketLeft", meta=True)
    ok("Cmd+[ вернул туда же", wait(same))
    key("Escape")
    ok("дальше возвращаться некуда", js(same) is True)

    ask("DMARC")
    ok("поиск по причине", wait("text('[data-hit=\"sites mail.invalid\"]') && text('.does').includes('открыть карточку')"), js("text('.hits')"))
    ask("mail.invalid")
    ok("объект впереди разборов", js("$('.hits .on').dataset.hit") == "sites mail.invalid" and js("document.querySelectorAll('[data-hit^=\"mail \"]').length") == 1, js("text('.hits')"))
    runs = view("v.runs.length")
    js("$('#query').dispatchEvent(new KeyboardEvent('keydown', {code: 'ArrowDown', bubbles: true}))")
    second = js("$('.hits .on').dataset.hit")
    js("window.tim.pull()")
    time.sleep(.3)
    ok("обновление не сдвинуло находку", js("$('.hits .on').dataset.hit") == second != "sites mail.invalid", second)
    ask("mail.invalid")
    key("Enter")
    ok("Enter открыл карточку, сеть не тронута", wait("!$('.box') && text('aside h1') === 'mail.invalid'") and view("v.runs.length") == runs)
    key("Escape")
    ok("Esc вернул в поиск с запросом", wait("$('#query')?.value === 'mail.invalid'"))
    key("Escape")
    ok("еще Esc закрыл поиск", js("!$('.box') && $('#filter').value === 'mail'") is True)

    key("Digit1", meta=True)
    click("[data-row='site:mail.invalid']")
    js("window.tim.find()")
    hit = js("[...document.querySelectorAll('[data-hit]')].map(h => h.dataset.hit).find(h => h.startsWith('now ') && !h.includes('mail.invalid')) ?? ''")
    click(f"[data-hit={json.dumps(hit)}]")
    ok("находка без запроса открыта", wait(f"'now ' + $('.row.on')?.dataset.row === {json.dumps(hit)}"), hit)
    key("Escape")
    ok("Esc вернул в пустой поиск на ту же находку", wait(f"$('#query')?.value === '' && $('.hits .on').dataset.hit === {json.dumps(hit)}"), js("text('.hits')"))
    key("Escape")
    ok("и на прежнюю строку", js("!$('.box') && $('.row.on').dataset.row") == "site:mail.invalid")


def keyboard(home):
    """Ходьба с клавиатуры: по кругу, внутри вопроса и обратно на кнопку, с которой он открыт."""
    js("window.tim.go('ports')")
    wait("!!$('.row.port')")
    where = "(e => e?.matches('.scroll .row') ? 'строка' : e?.closest('nav') ? 'меню' : e?.closest('aside') ? 'карточка' : e?.id)(document.activeElement)"
    seen = []
    for _ in range(40):
        key("Tab")
        seen.append(js(where))
    ok("Tab обходит меню, фильтр и список, в список заходит один раз", {"меню", "filter", "строка"} <= set(seen) and "строка строка" not in " ".join(map(str, seen)), str(seen))
    click("[data-row]")
    js("$('[data-stop]')?.focus()")
    if js("!!$('[data-stop]')"):
        click("[data-stop]")
        inside = []
        for _ in range(5):
            inside.append(js("!!document.activeElement.closest('#over')"))
            key("Tab")
        key("Escape")
        ok("Tab не выходит из вопроса, Esc возвращает на кнопку", all(inside) and js("document.activeElement?.hasAttribute('data-stop')") is True, str(inside))
    ok("окно тащат за шапку, а не за кнопки", js("[getComputedStyle($('header')), getComputedStyle($('#filter'))].map(s => s.getPropertyValue('--wails-draggable').trim())") in (["drag", "no-drag"], ["", ""]))


def states(home):
    """Итог и причины карточек по подставленным ответам: настоящих таких состояний здесь не добиться."""
    js("window.realFetch = window.fetch")
    fake = """(window.fetch = async (u, o) => { const r = await realFetch(u, o); if (String(u) !== '/api/view') return r; const v = await r.json(); (%s)(v); return new Response(JSON.stringify(v)); }, window.tim.pull(), 1)"""
    js("window.tim.go('now')")
    was = js("($('.row.on').focus(), $('.row.on').dataset.row)")
    js(fake % "v => { const old = Date.now() - 3 * 864e5; v.sites[0].at = old; v.troubles.unshift({id: 'port:x', group: 0, level: 'bad', from: 'mac', title: 'новая', text: 'хуже прежней'}); }")
    ok("новая беда сверху не крадет выбор", wait("!!$('[data-row=\"port:x\"]')") and js("$('.row.on').dataset.row") == was, was)
    ok("фокус остался на своей строке", js("document.activeElement?.dataset.row") == was, js("document.activeElement?.outerHTML.slice(0, 120)"))
    js(fake % "v => { v.ports = []; v.portsError = 'x'; v.mods[0].at = Date.now() - 3 * 864e5; v.troubles.unshift({id: 'mod:x', group: 0, level: 'warn', from: 'mod', ref: v.mods[0].name, title: 'мод', text: 'не так'}); }")
    ok("плитка портов говорит об ошибке", wait("text('.tile[data-go=ports]').includes('не прочитаны')"), js("text('.tiles')"))
    js("window.tim.go('now', 'mod:x')")
    ok("у беды мода видна давность", "3 дн назад" in js("text('aside .seen.warn')"), js("text('aside')"))
    ask("mail.invalid")
    js(fake % "v => { v.sites = v.sites.filter(s => s.name !== 'mail.invalid'); v.troubles = v.troubles.filter(t => t.ref !== 'mail.invalid'); }")
    ok("исчезла карточка - разбор не выбрался сам", wait("!$('[data-hit^=sites]') && !!$('[data-hit^=mail]')") and js("!$('.hits .on')") is True, js("text('.hits')"))
    runs = view("v.runs.length")
    ask("other.invalid")
    key("Enter")
    ok("незнакомый домен: Enter без выбора ничего не запускает", js("!$('.hits .on') && !!$('.box')") is True and view("v.runs.length") == runs, js("text('.does')"))
    key("ArrowDown")
    ok("стрелка выбирает разбор явно", js("$('.hits .on')?.dataset.hit") == "domain other.invalid --fast")
    key("Escape")
    name = view("v.sites[0].name")
    js(fake % "v => { v.sites[0].at = Date.now() - 3 * 864e5; }")
    js(f"window.tim.go('sites', {json.dumps(name)})")
    ok("старые данные названы старыми", wait("text('aside .seen.warn').includes('3 дн назад')"), js("text('aside')"))
    js("(window.fetch = realFetch, window.tim.pull(), 1)")


def now_section(home):
    ok("первая строка выбрана сама", wait("$('.row.trouble')?.classList.contains('on') && text('aside h1').length > 0"), js("text('aside')"))
    ok("без выбора ничего не запущено", view("(v.runs ?? []).length + v.sites.filter(s => s.busy).length") == 0)
    ok("первым открыт раздел Сейчас", wait("$('nav .on').dataset.go === 'now' && document.querySelectorAll('.tile').length === 4"))
    ok("беда сайта из прошлой проверки", wait("$('[data-row=\"site:mail.invalid\"] .dot')?.className === 'dot bad'"), js("text('.scroll')"))
    ok("исправный сайт не в списке", js("!$('[data-row=\"site:fine.invalid\"]')") is True)
    ok("находка мода в общем списке", wait("text('[data-row=\"mod:good:диск\"]').includes('кончается')"), js("text('.scroll')"))
    ok("Mac измерен", wait("v.machine.at > 0 && v.machine.diskFree > 0", 15, view))
    click("[data-row='site:mail.invalid']")
    ok("карточка сайта на месте", wait("text('aside').includes('нет DMARC')"), js("text('aside')"))
    shot("now-dark")
    shot("now-light", light=True)
    urgent = view("v.troubles.filter(t => t.group === 0).length")
    click("[data-act=mute]")
    ok("скрытая беда не считается", wait(f"v.troubles.filter(t => t.group === 0).length === {urgent - 1} && v.troubles.find(t => t.id === 'site:mail.invalid').group === 2", 5, view))
    ok("скрытое записано", "site:mail.invalid" in (home / ".local/state/tim/window/muted.json").read_text())
    ok("скрытая внизу", wait("text('.scroll').includes('Скрытые')"))
    click("[data-act=unmute]")
    ok("скрытая возвращается", wait("v.troubles.find(t => t.id === 'site:mail.invalid').group === 0", 5, view))

    head = js("text('header h1')")
    ok("итог один в окне и в меню", head and wait(f"$('.top h1')?.textContent === {json.dumps(head)}", 5, lambda x: js(x, "menu")), js("$('.top')?.textContent", "menu"))
    key("Digit3", meta=True)
    ok("сайты со временем проверки", wait("document.querySelectorAll('.row.site').length === 2 && text('footer').includes('3 ч назад')"), js("text('footer')"))
    click("[data-row='fine.invalid']")
    shot("sites")
    click("[data-act=sites]")
    ok("один сайт проверен отдельно", wait("v.sites.find(s => s.name === 'fine.invalid').group === 0 && !v.sites.some(s => s.busy)", 60, view), str(view("v.sites")))
    ok("второй не тронут", view("v.sites.find(s => s.name === 'mail.invalid').at < Date.now() - 3600e3") is True)
    ok("новая беда сразу в списке", view("v.troubles.some(t => t.id === 'site:fine.invalid')") is True)


def neighbour(home, twin):
    """Две программы на одном порту: остановка гасит только ту, что на карточке."""
    port, pids = twin[0].port, {str(p.pid): p for p in twin}
    row = view(f"v.ports.filter(p => p.ports.includes({port})).map(p => [p.id, p.pid, p.neighbour ?? ''])")
    if len(row) != 1 or row[0][1] not in pids:
        raise SystemExit(f"порт {port} держат не только пробные процессы: {row}")
    mine = pids.pop(row[0][1])
    other = next(iter(pids.values()))
    ok("сосед по порту назван", str(other.pid) in row[0][2], str(row))
    js(f"window.tim.go('ports', {json.dumps(row[0][0])})")
    click("[data-stop]")
    ok("Enter в вопросе безопасен", js("document.activeElement?.hasAttribute('data-close')") is True)
    ok("вопрос говорит о соседе", wait(f"text('.ask').includes('останется') && text('.ask').includes('{mine.pid}')"), js("text('.ask')"))
    click("[data-yes]")
    ok("остановлен только выбранный", wait("text('#toast').startsWith('Остановлено')") and mine.poll() is not None and other.poll() is None, js("text('#toast')"))


def run_section(home):
    """Разборы без сети: подставной ssh, свои порты и домен .invalid."""
    key("KeyK", meta=True)
    js("($('#query').value = 'server al', $('#query').dispatchEvent(new Event('input', {bubbles: true})))")
    js("($('#query').value = 'server alpha', $('#query').dispatchEvent(new Event('input', {bubbles: true})))")
    ok("команда в поиске", wait("text('.hits .on').startsWith('server alpha') && text('.does').includes('выполнить tim server alpha')"), js("text('.hits')"))
    key("Enter")
    ok("разбор открыт и пришел", wait("text('h1') === 'Сервер alpha' && text('.mod').length > 200", 20), js("text('.mod')"))
    ok("разбор в меню слева", js("!!$('[data-go=\"run:server alpha\"]')") is True)
    shot("run")
    js("window.tim.go('servers', 'beta')")
    js("fetch('/api/do?' + new URLSearchParams([['what', 'run'], ['arg', 'server beta']]), {method: 'POST'}) && 1")
    ok("долгий разбор видно", wait("text('h1') === 'Сервер beta' && text('footer').includes('выполняю')", 5), js("text('footer')"))
    click("[data-act=halt]")
    ok("разбор остановлен", wait("text('.fail').includes('Остановлено')", 5), js("text('.mod')"))
    js("fetch('/api/do?' + new URLSearchParams([['what', 'run'], ['arg', 'mod new probe']]), {method: 'POST'}) && 1")
    ok("меняющая команда спрашивает", wait("text('.ask').includes('tim mod new probe')", 5), js("text('#over')"))
    shot("run-ask")
    key("Escape")
    time.sleep(.5)
    ok("без согласия не выполнена", not (home / ".config/tim/commands/tim-probe").exists())
    js("window.tim.go('sites', 'mail.invalid')")
    ok("разборы в карточке сайта", js("[...document.querySelectorAll('aside [data-run]')].map(b => b.dataset.run).includes('mail mail.invalid')") is True)
    click("aside [data-run='cert mail.invalid']")
    ok("ошибка команды словами", wait("text('h1') === 'cert mail.invalid' && text('.fail').length > 20", 15), js("text('.mod')"))
    back_section()
    keyboard(home)
    states(home)


def mail_section(home):
    """Явный разбор почты доходит до карточки, "Сейчас" и счетчиков. Ответ команды подставной, запись проверок настоящая."""
    now = datetime.datetime.now(datetime.timezone.utc)

    def answer(level, text, minutes, unread="", domain="mail.invalid", error=""):
        check = {"Name": "почта", "Level": level, "Text": text, "Detail": "почта: нет DMARC" if level == "bad" else "", "At": (now - datetime.timedelta(minutes=minutes)).isoformat()}
        at = check["At"]
        part = lambda n: {"Name": n, "Level": "skip", "Miss": at} if n in unread else {"Name": n, "Level": "bad", "Why": ["нет DMARC"], "At": at} if n == "DMARC" and level == "bad" else {"Name": n, "Level": "ok", "At": at}
        parts = {"Unread": unread, "Parts": [part(n) for n in ("MX", "SPF", "DKIM", "DMARC")]}
        body = {"error": error} if error else {"report": {"title": domain, "blocks": [{"note": "подставной"}]}, "answers": [{"domain": domain, "check": check | parts}]}
        (home / "answers" / f"mail {domain}.json").write_text(json.dumps(body))

    def run(domain="mail.invalid"):
        was = view(f"v.runs.find(r => r.line === 'mail {domain}')?.at ?? 0")
        js(f"fetch('/api/do?' + new URLSearchParams([['what', 'run'], ['arg', 'mail {domain}']]), {{method: 'POST'}}) && 1")
        wait(f"(r => !!r && !r.busy && (r.at > {was} || !!r.error))(v.runs.find(r => r.line === 'mail {domain}'))", 10, view)

    (home / "answers").mkdir(exist_ok=True)
    saved_site(home, "mail.invalid", "bad")
    saved_site(home, "www.mail.invalid", "bad")
    (home / ".config/tim/config.toml").write_text('sites = ["mail.invalid", "fine.invalid", "www.mail.invalid", "new.invalid"]\n')
    mail = "(n => v.sites.find(s => s.name === n)?.checks?.find(c => c.name === 'почта'))"
    trouble = "v.troubles.find(t => t.id === 'site:mail.invalid')"

    answer("bad", "плохо", 170)
    run()
    answer("skip", "-", 3, unread="DMARC")
    run()
    ok("неполный ответ не стер беду и назван", view(f"{mail}('mail.invalid').level === 'bad' && {trouble}.text.includes('прочитано не все')"), str(view(f"[{mail}('mail.invalid'), {trouble}]")))
    js("window.tim.go('now', 'site:mail.invalid')")
    ok("карточка показывает, что не прочитано, и записи не советует", wait("text('aside').includes('Не прочитано: DMARC') && text('aside').includes('(прежний ответ)') && !text('aside').includes('добавить')"), js("text('aside')"))

    answer("ok", "ок", 2, domain="www.mail.invalid")
    run("www.mail.invalid")
    ok("разбор поддомена не меняет почту домена", view(f"{mail}('mail.invalid').level === 'bad' && {mail}('www.mail.invalid').level === 'bad'"))
    js("window.tim.go('sites', 'www.mail.invalid')")
    ok("у поддомена кнопка называет домен почты", wait("text('aside [data-run=\"mail mail.invalid\"]').includes('почту mail.invalid')"), js("text('aside')"))

    urgent = view("v.troubles.filter(t => t.group === 0).length")
    js("window.tim.go('now', 'site:mail.invalid')")
    answer("ok", "ок", 1)
    click("aside [data-run='mail mail.invalid']")
    ok("разбор открыт", wait("text('h1') === 'mail mail.invalid' && text('.mod').includes('подставной')"), js("text('.mod')"))
    key("Escape")
    ok("после возврата беды нет", wait("text('h1') !== 'mail mail.invalid' && !$('[data-row=\"site:mail.invalid\"]:not(.gone)')"), js("text('.scroll')"))
    ok("счетчики сошлись", view(f"v.troubles.filter(t => t.group === 0).length === {urgent - 2} && v.summary.text.split(' ').includes('{urgent - 2}')"), str(view("v.summary")) + str(urgent))
    ok("остальные проверки прежней давности", view("v.sites.find(s => s.name === 'mail.invalid').at < Date.now() - 3 * 3600e3 + 60e3") is True)
    js("window.tim.go('sites', 'mail.invalid')")
    ok("в карточке своя давность почты", wait("[...document.querySelectorAll('aside dt')].find(e => e.textContent === 'почта')?.nextElementSibling.textContent.includes('ок 1 мин назад') && text('aside').includes('3 ч назад')"), js("text('aside')"))

    answer("skip", "-", 0, unread="SPF")
    run()
    js("window.tim.go('sites', 'mail.invalid')")
    ok("сбой после хорошего ответа не выглядит спокойным", wait("!$('aside .card > .ok') && text('aside').includes('проверено не все')") and view("v.sites.find(s => s.name === 'mail.invalid').group === 3"), js("text('aside')"))
    answer("ok", "ок", 0)
    run()

    answer("bad", "плохо", 30)
    run()
    ok("запоздалый ответ не стер свежий", view(f"{mail}('mail.invalid').level") == "ok")
    answer("bad", "плохо", 0, error="Остановлено")
    run()
    ok("ошибка разбора ничего не меняет", view(f"{mail}('mail.invalid').level") == "ok")
    answer("bad", "плохо", 0)
    run()
    ok("и обратно: новая беда видна сразу", view(f"{mail}('mail.invalid').level === 'bad' && !!{trouble}") is True)
    answer("ok", "ок", 0, domain="new.invalid")
    run("new.invalid")
    ok("сайт без проверки не стал исправным", view(f"{mail}('new.invalid').level === 'ok' && v.sites.find(s => s.name === 'new.invalid').group === 3") is True)
    saved_site(home, "fine.invalid", "ok")


def header_section():
    """Обе строки итога целиком на любой ширине, и до порога, и после."""
    fake = """(window.fetch = async (u, o) => { const r = await realFetch(u, o); if (String(u) !== '/api/view') return r; const v = await r.json();
      v.summary.text = '13 требуют внимания'; v.summary.note = 'не проверено 4, самая давняя 51 дн назад'; return new Response(JSON.stringify(v)); }, window.tim.pull(), 1)"""
    js("window.realFetch = window.fetch")
    js(fake)
    js("window.tim.go('now')")
    cut = []
    for back, width in [(b, w) for b in (False, True) for w in (980, 1040, 1041, 1076, 1080, 1140, 1200, 1201, 1260, 1320, 1321, 1440)]:
        if back and js("!$('[data-back]')"):
            ask("")
            click("[data-hit^='now ']")
            wait("!!$('[data-back]') && !$('.box')")
        tool("window_control", action="set_size", width=width, height=680)
        time.sleep(.3)
        if abs(js("innerWidth") - width) > 2 or js("[...document.querySelectorAll('.sum > *')].some(e => e.scrollWidth > e.clientWidth)") is not False:
            cut.append((back, width, js("innerWidth"), js("[...document.querySelectorAll('.sum > *')].map(e => [e.scrollWidth, e.clientWidth])")))
    ok("шапка не режет итог", wait("text('.sum h1').startsWith('13 ')") and not cut, str(cut))
    ok("проверено и с кнопкой возврата", js("!!$('[data-back]')") is True)
    ok("охват кнопки назван и без подписи", js("$('header [data-act=outside]').title") == "Проверить сайты и серверы")
    js("(window.fetch = realFetch, window.tim.pull(), 1)")


def disk_section(home):
    """Замер с подставным du: настоящий диск не читается."""
    key("Digit5", meta=True)
    ok("без замера сказано, что делать", wait("text('h1') === 'Диск' && text('.scroll').includes('еще не меряли')"), js("text('.scroll')"))
    click("header [data-act=disk]")
    ok("замер закончен, места на экране", wait("!v.disk.busy && v.disk.at > 0", 60, view) and wait("!!$('.row.place')"), str(view("v.disk"))[:300])
    ok("закрытая папка названа", view("v.disk.without") == ["~/Closed"], str(view("v.disk.without")))
    ok("своя папка среди мест", wait("[...document.querySelectorAll('.row.place')].some(r => r.innerText.includes('~/Dev/shop'))"), js("text('.scroll')")[:300])
    before = view("v.disk.at")
    shot("disk")
    js("[...document.querySelectorAll('.row.place')].find(r => r.innerText.includes('~/Dev/shop')).click() ?? 1")
    ok("карточка места", wait("text('aside').includes('2.0 GB') && !!$('aside [data-act=place]')"), js("text('aside')"))
    (home / "slow").touch()
    running = lambda: subprocess.run(["pgrep", "-f", "^sleep 97$"], capture_output=True).returncode == 0
    click("header [data-act=disk]")
    ok("ход замера виден", wait("text('.measuring').includes('идет')") and wait("!!$('[data-act=disk-stop]')"), js("text('.cols')"))
    ok("прошлые места на экране во время замера", js("!!$('.row.place')") is True)
    for _ in range(30):
        if running():
            break
        time.sleep(.1)
    was = running()
    shot("disk-busy")
    click("[data-act=disk-stop]")
    ok("остановка гасит и du", wait("!v.disk.busy", 5, view) and was and not running(), str(was))
    ok("прошлый замер цел", view("v.disk.at") == before and wait("text('footer').includes('остановлен')"), js("text('footer')"))
    (home / "slow").unlink()


def scenario(home, probe, twin, mark):
    if "--tools" in sys.argv:
        return check_tools.run(sys.modules[__name__], home)
    if "--quick" in sys.argv:
        wait("!!$('nav')")
        js("(document.head.insertAdjacentHTML('beforeend', '<style>* { animation: none !important; transition: none !important }</style>'), 1)")
        js("(document.head.insertAdjacentHTML('beforeend', '<style>* { animation: none !important; transition: none !important }</style>'), 1)", "quick")
        return check_quick.run(sys.modules[__name__], home)
    if "--album" in sys.argv:
        wait("!!$('nav')")
        js("(document.head.insertAdjacentHTML('beforeend', '<style>* { animation: none !important; transition: none !important }</style>'), 1)")
        return check_album.run(sys.modules[__name__], home)
    if "--logins" in sys.argv:
        wait("!!$('nav')")
        js("(document.head.insertAdjacentHTML('beforeend', '<style>* { animation: none !important; transition: none !important }</style>'), 1)")
        return check_logins.run(sys.modules[__name__], home)
    if "--servers" in sys.argv:
        wait("!!$('nav')")
        js("(document.head.insertAdjacentHTML('beforeend', '<style>* { animation: none !important; transition: none !important }</style>'), 1)")
        return check_servers.run(sys.modules[__name__], home)
    if "--sites" in sys.argv:
        wait("!!$('nav')")
        return check_sites.run(sys.modules[__name__], home)
    if "--visit" in sys.argv:
        return check_visit.run(sys.modules[__name__], home)
    if "--once" in sys.argv:
        wait("!!$('nav')")
        js("(document.head.insertAdjacentHTML('beforeend', '<style>* { animation: none !important; transition: none !important }</style>'), 1)")
        return check_once.run(sys.modules[__name__], home)
    if "--web" in sys.argv:
        wait("!!$('nav')")
        js("(document.head.insertAdjacentHTML('beforeend', '<style>* { animation: none !important; transition: none !important }</style>'), 1)")
        return check_web.run(sys.modules[__name__], home)
    if "--domain" in sys.argv:
        wait("!!$('nav')")
        js("(document.head.insertAdjacentHTML('beforeend', '<style>* { animation: none !important; transition: none !important }</style>'), 1)")
        return check_domain.run(sys.modules[__name__], home)
    if "--overview" in sys.argv:
        wait("!!$('nav')")
        js("(document.head.insertAdjacentHTML('beforeend', '<style>* { animation: none !important; transition: none !important }</style>'), 1)")
        return check_overview.run(sys.modules[__name__], home)
    if "--update" in sys.argv:
        wait("!!$('nav')")
        js("(document.head.insertAdjacentHTML('beforeend', '<style>* { animation: none !important; transition: none !important }</style>'), 1)")
        return check_update.run(sys.modules[__name__], home)
    if "--copies" in sys.argv:
        wait("!!$('nav')")
        js("(document.head.insertAdjacentHTML('beforeend', '<style>* { animation: none !important; transition: none !important }</style>'), 1)")
        return check_copies.run(sys.modules[__name__], home)
    if "--requests" in sys.argv:
        wait("!!$('nav')")
        js("(document.head.insertAdjacentHTML('beforeend', '<style>* { animation: none !important; transition: none !important }</style>'), 1)")
        return check_requests.run(sys.modules[__name__], home)
    if "--results" in sys.argv:
        wait("!!$('nav')")
        return check_results.run(sys.modules[__name__], home)
    # В скрытом окне анимация стоит на первом кадре, и окошко на снимке было бы прозрачным.
    wait("!!$('nav')")
    js("(document.head.insertAdjacentHTML('beforeend', '<style>* { animation: none !important; transition: none !important }</style>'), 1)")
    now_section(home)
    key("Digit2", meta=True)
    ok("порты пришли", wait(f"v.ports?.some(p => p.ports.includes({PORT})) ?? false", 20, view))
    ok("серверы из ssh config", wait("v.servers?.length === 3", 10, view))
    ok("список портов на экране", wait("document.querySelectorAll('.row.port').length > 0"))
    ok("проект назван по папке", view(f"v.ports.find(p => p.ports.includes({PORT})).project") == "shop")

    key("KeyK", meta=True)
    ok("курсор сразу в поиске", js("document.activeElement?.id") == "query", js("document.activeElement?.outerHTML.slice(0, 80)"))
    js(f"($('#query').value = '{PORT}', $('#query').dispatchEvent(new Event('input', {{bubbles: true}})))")
    ok("поиск находит порт", wait("document.querySelectorAll('[data-hit]').length === 1"))
    shot("find")
    key("Enter")
    ok("Enter открывает карточку", wait(f"text('aside').includes('{PORT}') && !$('.box')"))
    shot("ports-dark")
    shot("ports-light", light=True)

    js("(getSelection().selectAllChildren($('aside h1')), $('.scroll').scrollTop = 40)")
    row, top = js("$('.row.on').dataset.row"), js("$('.scroll').scrollTop")
    before = view("v.portsAt")
    click("[data-refresh]")
    wait(f"v.portsAt > {before}", 10, view)
    time.sleep(.3)
    ok("обновление не сбивает выбор, прокрутку и выделение",
       js("$('.row.on').dataset.row") == row and js("$('.scroll').scrollTop") == top and js("String(getSelection()).trim()") == "shop")

    # Дальше сценарий останавливает процесс по-настоящему: только свой, чужой на том же порту не трогать.
    mine = view(f"v.ports.filter(p => p.ports.includes({PORT})).map(p => p.pid)")
    if mine != [str(probe.pid)] or js("$('[data-stop]').dataset.stop") != f"{probe.pid}-{PORT}":
        raise SystemExit(f"порт {PORT} держит не только пробный процесс: {mine}, дальше нельзя")
    click("[data-stop]")
    shot("stop")
    key("Escape")
    ok("отмена не останавливает", probe.poll() is None and js("!$('.box')") is True)
    click("[data-stop]")
    if js("$('.ask .text').innerText.includes('процесс " + str(probe.pid) + "')") is not True:
        raise SystemExit("окно спрашивает не о пробном процессе, дальше нельзя")
    click("[data-yes]")
    ok("остановлен и пропал", wait(f"!v.ports.some(p => p.ports.includes({PORT}))", 15, view) and probe.wait(5) is not None)
    ok("итог показан", wait("text('#toast').startsWith('Остановлено')"), js("text('#toast')"))
    neighbour(home, twin)

    key("Digit4", meta=True)
    ok("до опроса данных нет", wait("text('.scroll').includes('Еще не опрошены') || text('.scroll').toLowerCase().includes('еще не опрошены')"))
    click("[data-refresh]")
    ok("быстрый сервер не ждет медленного", wait("v.servers.find(s => s.name === 'alpha').at > 0 && v.servers.find(s => s.name === 'beta').busy", 10, view))
    ok("недоступный помечен", wait("v.servers.find(s => s.name === 'gamma').group === 3", 20, view))
    ok("медленный дошел", wait("v.servers.find(s => s.name === 'beta').at > 0", 20, view))
    ok("не ответивший - в замечаниях", view("v.troubles.find(t => t.id === 'server:gamma:silent')?.group") == 1)
    click("[data-row=alpha]")
    ok("карточка сервера", wait("text('aside').includes('Ubuntu')"))
    shot("servers")

    check_logins.run(sys.modules[__name__], home)
    run_section(home)
    mail_section(home)
    check_results.run(sys.modules[__name__], home)
    header_section()
    disk_section(home)
    check_tools.run(sys.modules[__name__], home)
    check_album.run(sys.modules[__name__], home)
    if sys.platform == "darwin":
        js("(document.head.insertAdjacentHTML('beforeend', '<style>* { animation: none !important; transition: none !important }</style>'), 1)", "quick")
        check_quick.run(sys.modules[__name__], home)
    ok("моды в меню", wait("document.querySelectorAll('[data-go^=mod]').length === 3"))
    click("[data-go='mod:good']")
    ok("отчет мода", wait("text('.mod').includes('5.0 GB') && text('.mod').includes('<b>второй</b>')"), js("text('.mod')"))
    shot("mod")
    click("[data-step]")
    ok("команда шага видна до запуска", "touch" in str(js("text('.ask')")) and not mark.exists())
    click("[data-yes]")
    ok("шаг выполнен, вывод показан", wait("text('.ask pre').includes('сделано')") and mark.exists())
    key("Escape")
    good = home / ".config/tim/commands/tim-good"
    good.write_text("#!/bin/sh\n# tim: title=Пробный every=5s\necho сломан >&2; exit 2\n")
    ok("сломанный мод показывает ошибку и прошлый отчет", wait("text('.mod').includes('сломан') && text('.mod').includes('5.0 GB')", 15))
    shot("mod-broken")
    click("[data-go='mod:bad']")
    ok("ошибка формата названа", wait("text('.fail').includes('неизвестный блок')"), js("text('.mod')"))
    ok("зависший мод не мешает и сам гаснет", wait("v.mods.find(m => m.name === 'hang').error?.includes('не ответил') ?? false", 30, view))
    (home / ".config/tim/commands/tim-bad").unlink()
    ok("удаленный мод пропал", wait("document.querySelectorAll('[data-go^=mod]').length === 2 && $('nav .on').dataset.go === 'now'"))

    tool("window_control", action="set_size", width=980, height=480)
    time.sleep(.3)
    ok("узкое окно без прокрутки вбок", js("document.documentElement.scrollWidth <= innerWidth") is True)
    shot("narrow")
    ok("меню у значка", js("$('.menu').textContent.includes('Открыть tim')", "menu") is True)
    shot("menu", window="menu")


window = None


@contextlib.contextmanager
def scratch():
    tmp = tempfile.TemporaryDirectory()
    try:
        yield tmp.name
    finally:
        # Гаснущее окно еще может дописывать файлы; ignore_cleanup_errors есть только с Python 3.10.
        with contextlib.suppress(OSError):
            tmp.cleanup()


def main():
    SHOTS.mkdir(parents=True, exist_ok=True)
    fence()
    with scratch() as tmp:
        home = pathlib.Path(tmp).resolve()
        for d in ("bin", ".ssh", ".config/tim/commands", ".local/state/tim/checks", "Dev/shop"):
            (home / d).mkdir(parents=True)
        mark = home / "mark"
        (home / ".ssh/config").write_text("Host alpha\nHost beta\nHost gamma\n")
        (home / ".config/tim/config.toml").write_text('sites = ["mail.invalid", "fine.invalid"]\n')
        saved_site(home, "mail.invalid", "bad")
        saved_site(home, "fine.invalid", "ok")
        (home / "Closed").mkdir(mode=0)
        files = {"bin/du": DU, "bin/ssh": SSH, "bin/route": '#!/bin/sh\necho "$@" >> "$HOME/route.log"\necho "  gateway: 198.51.100.1"\necho "interface: utun4"\n',
                 "bin/launchctl": LAUNCHCTL, "bin/tim": '#!/bin/sh\necho "$@" >> "$HOME/tim.log"\necho "  tim site daily [on]"\n',
                 "bin/osascript": '#!/bin/sh\necho "$@" >> "$HOME/notify.log"\n', "bin/open": '#!/bin/sh\necho "$@" >> "$HOME/open.log"\n', "server.txt": (HERE.parent / "internal/srvinfo/testdata/ubuntu.txt").read_text(),
                 ".config/tim/commands/tim-good": GOOD.replace("@MARK@", str(mark)),
                 ".config/tim/commands/tim-bad": '#!/bin/sh\n# tim: title=Плохой\necho \'{"blocks":[{"chart":1}]}\'\n',
                 ".config/tim/commands/tim-hang": "#!/bin/sh\n# tim: title=Зависший\nsleep 100\n"}
        for name, text in files.items():
            (home / name).write_text(text)
            (home / name).chmod(0o755)
        # Окружение чистое: метки того, кто запустил проверку, не должны попасть к пробному процессу.
        env = {k: os.environ[k] for k in KEEP if k in os.environ}
        env |= {"HOME": str(home), "PATH": f"{home}/bin:{env['PATH']}", "WAILS_MCP_PORT": str(MCP), "GODEBUG": "netdns=go"}
        log = open(HERE / "build/check.log", "w")
        probe = subprocess.Popen([sys.executable, "-m", "http.server", str(PORT), "--bind", "127.0.0.1"], cwd=home / "Dev/shop", env=env, stdout=log, stderr=log)
        both = free_port()
        listen = "import socket, time; s = socket.socket(socket.%s); s.bind(('%s', %d)); s.listen(); time.sleep(600)"
        twin = [subprocess.Popen([sys.executable, "-c", listen % (family, addr, both)], cwd=home / "Dev/shop", env=env, stdout=log, stderr=log)
                for family, addr in (("AF_INET", "127.0.0.1"), ("AF_INET6", "::1"))]
        twin[0].port = both
        global window
        window = subprocess.Popen([*FENCED, HERE / "build/tim-desktop-check"], env=env, stdout=log, stderr=log)
        try:
            for _ in range(80):
                time.sleep(.25)
                try:
                    rpc("tools/list", {})
                    break
                except OSError:
                    pass
            if scenario(home, probe, twin, mark) is True:  # окно уже вышло само
                return finish()
            hang = home / ".config/tim/commands/tim-hang"
            os.utime(hang)
            running = lambda: subprocess.run(["pgrep", "-f", str(hang)], capture_output=True).returncode == 0
            for _ in range(50):
                if running():
                    break
                time.sleep(.1)
            was = running()
            window.terminate()
            window.wait(10)
            time.sleep(.5)
            ok("выход гасит работающие моды", was and not running())
        finally:
            for p in (window, probe, *twin):
                if p.poll() is None:
                    p.terminate()
                    try:
                        p.wait(10)
                    except subprocess.TimeoutExpired:
                        p.kill()
    finish()


def finish():
    print(f"\nне прошло: {', '.join(failed)}" if failed else "\nвсе прошло")
    sys.exit(bool(failed))


main()
