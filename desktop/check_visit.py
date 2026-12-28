"""Сайт за защитой: настройки запроса и заход движком Safari на подставной сайт с этого же компьютера."""
import http.server, json, sys, threading, time

GATE = """<!doctype html><script>setTimeout(() => { document.cookie = "pass=1"; location.reload() }, 300)</script>"""
HOME = """<!doctype html><meta charset=utf-8><title>Магазин</title>@META@<style>body { margin: 0; font: 20px sans-serif; background: #dff } div { width: 900px }</style>
<h1>Витрина магазина</h1><p>Достаточно длинный текст, чтобы страница не показалась пустой.</p><img src="/gone.png" width=40 height=40><img src="/dot.svg" width=40 height=40>
<div>широкий блок</div><script>throw new Error("корзина не нашлась")</script>"""
DOT = "<svg xmlns='http://www.w3.org/2000/svg' width='40' height='40'><rect width='40' height='40' fill='red'/></svg>"


class Shop(http.server.BaseHTTPRequestHandler):
    mode, asked = "gate", []

    def do_GET(self):
        if self.path == "/204":
            self.send_response(204)
            return self.end_headers()
        if self.path != "/":
            found = self.path == "/dot.svg"
            if self.path == "/slow.js":
                time.sleep(14)
            return self.say(200 if found else 404, DOT if found else "", "image/svg+xml")
        Shop.asked.append((self.headers.get("User-Agent", ""), self.headers.get("Cookie", "")))
        if Shop.mode == "hang":
            time.sleep(6)
        if Shop.mode == "wall" or Shop.mode == "gate" and "pass=1" not in self.headers.get("Cookie", ""):
            return self.say(403 if Shop.mode == "wall" else 401, "<h1>Нельзя</h1>" if Shop.mode == "wall" else GATE)
        if Shop.mode == "slow":
            return self.say(200, HOME.replace("@META@", '<script async src="/slow.js"></script>'))
        if Shop.mode in ("again", "away"):
            return self.say(200, HOME.replace("@META@", "") + ("<script>location.reload()</script>" if Shop.mode == "again" else "<script>setTimeout(() => location.href = '/204', 300)</script>"))
        phone = "iPhone" in self.headers.get("User-Agent", "")
        self.say(200, HOME.replace("@META@", '<meta name="viewport" content="width=device-width">' if phone else ""))

    def say(self, code, body, kind="text/html; charset=utf-8"):
        data = body.encode()
        self.send_response(code)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        try:
            self.wfile.write(data)
        except OSError:
            pass

    def log_message(self, *_):
        pass


def run(c, home):
    js, view, ok, wait, click = c.js, c.view, c.ok, c.wait, c.click
    config, net = home / ".config/tim/config.toml", home / "net.json"
    guard = {"addrs": ["192.0.2.17"], "zone": "client.invalid", "status": 401, "body": '<script src="/__qrator/qauth.js"></script>'}
    net.write_text(json.dumps({"client.invalid": guard, "other.invalid": {"addrs": ["192.0.2.30"], "zone": "other.invalid", "body": "<title>Другой</title>"}}))
    config.write_text("sites = []\n")
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Shop)
    server.daemon_threads = True
    threading.Thread(target=server.serve_forever, daemon=True).start()
    (home / "visit-url").write_text(f"http://localhost:{server.server_address[1]}/")

    def put(where, value):
        js(f"(e => {{ e.focus(); e.value = {json.dumps(value)}; e.dispatchEvent(new Event(e.tagName === 'SELECT' ? 'change' : 'input', {{bubbles: true}})); return 1 }})($('{where}'))")

    def shot(name, light=False):
        js("($('#toast').classList.remove('on'), 1)")
        c.shot(name, light=light)

    done = lambda: wait("!v.once?.busy && !!v.once?.done", 20, view)
    fits = lambda: js("document.documentElement.scrollWidth <= innerWidth && $('.o-body').scrollWidth <= $('.o-body').clientWidth && [...document.querySelectorAll('.once button')].every(b => b.getBoundingClientRect().right <= innerWidth)")
    c.tool("window_control", action="set_size", width=980, height=680)
    time.sleep(.3)

    # Настройки запроса: ошибка видна до сети, значения не видны нигде.
    js("window.tim.go('sites')")
    wait("!!$('#once-name')")
    put("#once-name", "client.invalid")
    wait("!$('#once-go').disabled")
    click("#once-tuning")
    ok("настройки раскрыты", wait("!!$('#once-as') && !!$('#once-own')"), js("text('.o-form')"))
    put("#once-as", "chrome")
    put("#once-own", "Cookie sid=topsecret")
    click("#once-go")
    ok("ошибка в заголовке названа, проверка не начата", wait("text('#once-own-about').includes('Имя: значение')") and view("!v.once?.busy && !v.once?.done"), js("text('.o-form')"))
    ok("строка с настройками не вылезает", js("[...document.querySelectorAll('.o-line > *, .o-tune > *, .o-tune span, #once-about')].every(b => b.getBoundingClientRect().right <= $('main').getBoundingClientRect().right)"))
    shot("visit-tune-wrong")
    put("#once-own", "Cookie: sid=topsecret")
    click("#once-go")
    ok("защита названа защитой", done() and wait("text('.o-verdict').includes('защита Qrator') && !!$('.o-verdict > .dot.info')"), js("text('.o-body')"))
    ok("сказано, чем запрос отличался, без значений", js("text('.o-verdict').includes('представились как Chrome, свои заголовки Cookie')") and view("!JSON.stringify(v).includes('topsecret')"), js("text('.o-verdict')"))
    ok("ничего не вылезает", fits())
    ok("настройки свернулись, но названы", js("!$('#once-tune') && text('#once-tuning') === 'Chrome, свои заголовки'"), js("text('.o-form')"))
    shot("visit-guard")

    # Заход посетителя: защита пускает после скрипта, с телефона видны свои беды.
    click("#once-visit")
    ok("открыта вкладка браузера", wait("$('#card-visit').getAttribute('aria-selected') === 'true' && !!$('.v-side')"), js("text('.once')"))
    ok("заход закончен", wait("!!v.once?.visit && !v.once.visit.busy", 40, view), str(view("v.once?.visit")))
    seen = view("v.once.visit") or {}
    desk, phone = ({s["side"]: s for s in seen.get("sides") or []}.get(k, {}) for k in ("desk", "phone"))
    ok("защита пустила оба экрана", desk.get("codes") == phone.get("codes") == [401, 200] and "защита проверила браузер и пустила" in desk.get("text", ""), str(seen))
    rows = lambda s: {r["id"].split("-")[1]: r for r in s.get("rows") or []}
    ok("битая картинка и ошибка скрипта замечены", "не загрузились 1" in rows(desk).get("images", {}).get("text", "") and "корзина не нашлась" in rows(desk).get("errors", {}).get("note", ""), str(rows(desk)))
    ok("на телефоне страница шире экрана", "шире экрана" in rows(phone).get("wide", {}).get("text", "") and "wide" not in rows(desk), str(rows(phone)))
    ok("снимки на экране", wait("[...document.querySelectorAll('.v-shot')].length === 2 && [...document.querySelectorAll('.v-shot')].every(i => i.complete && i.naturalWidth > 300)", 10), js("[...document.querySelectorAll('.v-shot')].map(i => i.naturalWidth)"))
    agents = [a for a, _ in Shop.asked]
    ok("сайт видел Safari и iPhone, cookie из настроек не ушла", any("iPhone" in a for a in agents) and all("Safari/" in a for a in agents) and not any("topsecret" in k for _, k in Shop.asked), str(Shop.asked))
    ok("ничего не вылезает у посетителя", fits())
    shot("visit-done")
    shot("visit-done-light", light=True)
    c.key("ArrowLeft")
    click("[id='card-']")
    ok("в обзоре сказано, что посетитель сайт видит", wait("text('.o-eyes').includes('пустила') && !!$('.o-eyes .dot.ok')"), js("text('.o-verdict')"))
    shot("visit-overview")

    # Отказ и остановка.
    Shop.mode = "wall"
    click("#card-visit")
    click("#visit-go")
    ok("отказ назван отказом", wait("!v.once.visit?.busy && v.once.visit?.sides?.every(s => s.text.includes('тоже не пустили: код 403'))", 40, view), str(view("v.once.visit")))
    Shop.mode = "slow"
    click("#visit-go")
    ok("бесконечная загрузка не держит до упора", wait("!v.once.visit?.busy && v.once.visit?.sides?.every(s => s.text === 'Открывается: защита проверила браузер и пустила' && s.rows.some(r => r.id.endsWith('-time') && r.level === 'warn'))", 16, view), str(view("v.once.visit")))
    Shop.mode = "away"
    click("#visit-go")
    ok("уход на пустой ответ не портит итог", wait("!v.once.visit?.busy && v.once.visit?.sides?.every(s => s.level === 'ok' && s.codes.join() === '200' && s.rows.some(r => r.id.endsWith('-time') && r.level === 'info'))", 12, view), str(view("v.once.visit")))
    Shop.mode = "again"
    click("#visit-go")
    ok("вечная перезагрузка названа, ответы не копятся", wait("!v.once.visit?.busy && v.once.visit?.sides?.every(s => s.moves > 20 && s.codes.length === 6 && s.rows.some(r => r.id.endsWith('-codes') && r.note.includes('заново')))", 40, view), str(view("v.once.visit")))
    Shop.mode = "hang"
    click("#visit-go")
    wait("!!$('#visit-stop')")
    click("#visit-stop")
    ok("остановка убирает незаконченный заход", wait("!v.once.visit", 10, view) and wait("!!$('.o-intro #visit-go')"), js("text('.o-body')"))

    # Другой сайт: чужие заголовки не уходят.
    click("[id='card-']")
    click("#once-tuning")
    put("#once-name", "other.invalid")
    wait("!$('#once-go').disabled")
    click("#once-go")
    ok("заголовки одного сайта другому не отправлены", wait("v.once?.host === 'other.invalid' && !!v.once.done && !v.once.done.ask?.own", 20, view) and js("text('#once-tuning') === 'Chrome' && !$('#once-tune')"), str(view("v.once?.done?.ask")))
    js("window.tim.wipe()")
    server.shutdown()
    marks = [str(p) for p in home.rglob("*") if p.is_file() and b"topsecret" in p.read_bytes()]
    ok("на диске значений нет", not marks, str(marks))
