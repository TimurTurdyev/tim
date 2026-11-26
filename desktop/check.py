#!/usr/bin/env python3
"""Сценарий для окна: проверочная сборка работает скрыто в своей временной домашней папке с выдуманными серверами,
модами и пробным процессом. Снимки - build/shots. Запуск: make check."""
import json, os, pathlib, subprocess, sys, tempfile, time, urllib.request

HERE = pathlib.Path(__file__).resolve().parent
SHOTS = HERE / "build/shots"
PORT, MCP = 47812, 9099
KEEP = ("PATH", "LANG", "TMPDIR", "USER", "DISPLAY", "XAUTHORITY", "WAYLAND_DISPLAY", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS",
        "WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS", "LIBGL_ALWAYS_SOFTWARE")
failed, calls = [], 0

SSH = """#!/bin/sh
# Подставной ssh: alpha отвечает сразу, beta через 3 секунды, gamma не отвечает.
for a in "$@"; do case "$a" in alpha|beta|gamma) host=$a;; esac; done
case "$*" in *-G*) printf 'hostname %s.invalid\\nport 22\\nuser deploy\\n' "$host"; exit;; esac
case "$host" in beta) sleep 3;; gamma) exit 255;; esac
cat "@SAMPLE@"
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
    path = SHOTS / f"{name}.png"
    path.unlink(missing_ok=True)
    what = ("menu-" if window == "menu" else "") + ("shot-light" if light else "shot")
    tool("js_eval", js=f"await fetch('/api/do?' + new URLSearchParams({{what: '{what}', arg: {json.dumps(str(path))}}}), {{method: 'POST'}}); return 1")
    for _ in range(30):
        time.sleep(.1)
        if path.exists():
            return


def scenario(home, probe, mark):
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

    click("[data-stop]")
    shot("stop")
    key("Escape")
    ok("отмена не останавливает", probe.poll() is None and js("!$('.box')") is True)
    click("[data-stop]")
    click("[data-yes]")
    ok("остановлен и пропал", wait(f"!v.ports.some(p => p.ports.includes({PORT}))", 15, view) and probe.wait(5) is not None)
    ok("итог показан", wait("text('#toast').startsWith('Остановлено')"), js("text('#toast')"))

    key("Digit2", meta=True)
    ok("до опроса данных нет", wait("text('.scroll').includes('Еще не опрошены') || text('.scroll').toLowerCase().includes('еще не опрошены')"))
    click("[data-refresh]")
    ok("быстрый сервер не ждет медленного", wait("v.servers.find(s => s.name === 'alpha').at > 0 && v.servers.find(s => s.name === 'beta').busy", 10, view))
    ok("недоступный помечен", wait("v.servers.find(s => s.name === 'gamma').group === 3", 20, view))
    ok("медленный дошел", wait("v.servers.find(s => s.name === 'beta').at > 0", 20, view))
    click("[data-row=alpha]")
    ok("карточка сервера", wait("text('aside').includes('Ubuntu')"))
    shot("servers")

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
    ok("удаленный мод пропал", wait("document.querySelectorAll('[data-go^=mod]').length === 2 && text('h1') === 'Порты'"))

    tool("window_control", action="set_size", width=980, height=480)
    time.sleep(.3)
    ok("узкое окно без прокрутки вбок", js("document.documentElement.scrollWidth <= innerWidth") is True)
    shot("narrow")
    ok("меню у значка", js("$('.menu').textContent.includes('Открыть tim')", "menu") is True)
    shot("menu", window="menu")


def main():
    SHOTS.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as tmp:
        home = pathlib.Path(tmp).resolve()
        for d in ("bin", ".ssh", ".config/tim/commands", "Dev/shop"):
            (home / d).mkdir(parents=True)
        mark = home / "mark"
        (home / ".ssh/config").write_text("Host alpha\nHost beta\nHost gamma\n")
        files = {"bin/ssh": SSH.replace("@SAMPLE@", str(HERE.parent / "internal/srvinfo/testdata/ubuntu.txt")),
                 ".config/tim/commands/tim-good": GOOD.replace("@MARK@", str(mark)),
                 ".config/tim/commands/tim-bad": '#!/bin/sh\n# tim: title=Плохой\necho \'{"blocks":[{"chart":1}]}\'\n',
                 ".config/tim/commands/tim-hang": "#!/bin/sh\n# tim: title=Зависший\nsleep 100\n"}
        for name, text in files.items():
            (home / name).write_text(text)
            (home / name).chmod(0o755)
        # Окружение чистое: метки того, кто запустил проверку, не должны попасть к пробному процессу.
        env = {k: os.environ[k] for k in KEEP if k in os.environ}
        env |= {"HOME": str(home), "PATH": f"{home}/bin:{env['PATH']}", "WAILS_MCP_PORT": str(MCP)}
        log = open(HERE / "build/check.log", "w")
        probe = subprocess.Popen([sys.executable, "-m", "http.server", str(PORT), "--bind", "127.0.0.1"], cwd=home / "Dev/shop", env=env, stdout=log, stderr=log)
        window = subprocess.Popen([HERE / "build/tim-desktop-check"], env=env, stdout=log, stderr=log)
        try:
            for _ in range(80):
                time.sleep(.25)
                try:
                    rpc("tools/list", {})
                    break
                except OSError:
                    pass
            scenario(home, probe, mark)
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
            for p in (window, probe):
                if p.poll() is None:
                    p.terminate()
                    try:
                        p.wait(10)
                    except subprocess.TimeoutExpired:
                        p.kill()
    print(f"\nне прошло: {', '.join(failed)}" if failed else "\nвсе прошло")
    sys.exit(bool(failed))


main()
