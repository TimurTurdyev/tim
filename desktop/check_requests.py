"""Раздел "Запросы": отправка, секреты, сравнение, полки, уход и закрытие. Сервер свой, данные вымышлены."""
import http.server, json, os, threading, time

SECRET = "canary-5d20c8-token"


class Server(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    seen, hold = [], threading.Event()

    def do_GET(self):
        body = self.rfile.read(int(self.headers.get("Content-Length") or 0))
        path = self.path.split("?")[0]
        Server.seen.append({"method": self.command, "path": self.path, "auth": self.headers.get("Authorization"), "token": self.headers.get("X-Token"), "port": self.server.server_port, "body": body.decode()})
        if path == "/slow":
            Server.hold.wait(20)
        n = self.server.version
        kind, code, extra = "application/json", 200, []
        out = json.dumps({"id": 17, "total": "@", "status": ["new", "paid"][n], "customer": {"name": "Анна", "city": "Казань"}, "items": [{"sku": f"TEA-{i}", "count": i} for i in range(1, 9)]}, ensure_ascii=False).replace('"@"', "90071992547409931.10")
        if path == "/html":
            kind, out = "text/html", "<h1>x</h1><img src=x onerror=\"window.pwned=1\"><script>window.pwned=1</script>"
        if path == "/bytes":
            kind, out = "image/png", ""
        if path == "/big":
            kind, out = "text/plain", "строка 0123456789\n" * 60000
        if path == "/none":
            code, out = 404, '{"error": "нет такого"}'
        if path == "/move":
            code, out, extra = 302, "", [("Location", "/orders")]
        data = bytes(range(256)) if path == "/bytes" else out.encode()
        self.send_response(code)
        for k, v in [("Content-Type", kind), ("X-Version", str(n)), ("Set-Cookie", f"sid=answer-cookie-{n}"), *extra]:
            self.send_header(k, v)
        self.send_header("Content-Length", str(len(data) + (50 if path == "/part" else 0)))
        self.end_headers()
        try:
            self.wfile.write(data)
        except OSError:
            pass
        if path == "/part":
            self.close_connection = True

    do_POST = do_PUT = do_PATCH = do_DELETE = do_HEAD = do_OPTIONS = do_GET

    def log_message(self, *_):
        pass


def serve(version):
    s = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Server)
    s.version = version
    threading.Thread(target=s.serve_forever, daemon=True).start()
    return s, f"http://127.0.0.1:{s.server_port}"


def run(c, home):
    js, ok, wait, click, key, shot, view = c.js, c.ok, c.wait, c.click, c.key, c.shot, c.view
    one, a = serve(0)
    two, b = serve(1)
    seen = Server.seen

    def put(selector, text, event="input"):
        js(f"((el) => (el.focus(), el.value = {json.dumps(text)}, el.dispatchEvent(new Event('{event}', {{bubbles: true}})), 1))(document.querySelector({json.dumps(selector)}))")

    def tab(name, side="#q-left"):
        js(f"([...document.querySelectorAll('{side} [role=tab]')].find(x => x.innerText.startsWith('{name}'))?.click(), 1)")

    def push(label, where="#app"):
        return js(f"(b => (b?.click(), !!b))([...document.querySelectorAll('{where} button')].find(x => (x.innerText.trim() || x.getAttribute('aria-label') || '').startsWith({json.dumps(label)}) && !x.disabled))")

    def size(width, height):
        c.tool("window_control", action="set_size", width=width, height=height)
        time.sleep(.3)

    def url(text, origin=None):
        put("#q-url", text)
        js("($('#q-url').blur(), 1)")
        if origin:
            wait(f"text('.q-target').includes({json.dumps(origin)})")

    def send(yes=False):
        was = len(seen)
        click("#q-go")
        if yes:
            wait("!!$('[data-yes]')")
            click("[data-yes]")
        wait("$('#q-go')?.innerText === 'Отправить' && (!!$('.q-status') || !!$('.invite .bad') || !!$('.q-target .bad'))")
        return seen[was:]

    def book(q=None):
        return c.tool("js_eval", js=f"return await (await fetch('/api/request/book', {{method: 'POST', body: JSON.stringify({json.dumps(q or {})})}})).json()")

    def seed(q):
        r = book(q)
        ok(f"заготовка {q['do']}", not r.get("error"), str(r)[:300])
        return r["saved"]

    dev = seed({"do": "save-env", "env": {"id": "", "rev": "", "name": "dev", "vars": [{"name": "base", "value": a}, {"name": "id", "value": "17"}, {"name": "token", "secret": True}]}})
    test = seed({"do": "save-env", "env": {"id": "", "rev": "", "name": "test", "vars": [{"name": "base", "value": b}, {"name": "id", "value": "17"}, {"name": "token", "secret": True}]}})
    shop = seed({"do": "save-collection", "collection": {"id": "", "rev": "", "name": "shop"}})
    seed({"do": "save-request", "request": {"id": "", "rev": "", "collection": shop["id"], "name": "заказ", "template": {"method": "GET", "url": "{{base}}/orders/{{id}}", "query": [{"name": "limit", "value": "2"}], "auth": {"kind": "bearer", "value": "{{token}}"}}}})
    seed({"do": "save-request", "request": {"id": "", "rev": "", "collection": shop["id"], "name": "новый заказ", "template": {"method": "POST", "url": "{{base}}/orders", "body_kind": "json", "body": '{\n  "customer": "Анна",\n  "id": {{id}}\n}'}}})

    size(980, 560)
    js("window.tim.find()")
    js("($('#query').value = 'запросы', $('#query').dispatchEvent(new Event('input', {bubbles: true})))")
    ok("раздел находится в Cmd+K", wait("$('.hits .on')?.innerText.startsWith('Запросы')"), js("text('.hits')"))
    key("Enter")
    ok("раздел открыт, ничего не ушло", wait("text('h1') === 'Запросы' && document.activeElement.id === 'q-url'") and not seen, str(seen))
    shot("requests-empty")
    push("Показать пример")
    ok("пример показан, но не отправлен", wait("$('#q-body')?.value.includes('Анна') && text('.q-target').includes('http://localhost:8080')") and not seen, js("text('.q-target')"))

    # Шаблон, окружение, секрет.
    push("Шаблоны")
    ok("полка открыта", wait("document.querySelectorAll('.q-item').length === 2"), js("text('#q-panel')"))
    shot("requests-book")
    push("GET")
    ok("без окружения сказано, чего не хватает", wait("text('.q-target').includes('base')"), js("text('.q-target')"))
    put("#q-env", dev["id"], "change")
    ok("цель видна до отправки", wait(f"text('.q-target').includes({json.dumps(a + '/orders/17?limit=2')}) && text('.q-target').includes('token')"), js("text('.q-target')"))
    ok("отправка без секрета отказывает", send() == [] and wait("text('.q-target').includes('Не уйдет') && !!document.activeElement.closest('.q-veil')"), js("text('.q-target') + document.activeElement.outerHTML.slice(0, 200)"))
    put(".q-veil input", SECRET)
    ok("секрет прикрыт", js("getComputedStyle($('.q-veil input')).webkitTextSecurity") == "disc")
    got = send()
    ok("ушло ровно одно, с секретом", len(got) == 1 and got[0]["auth"] == "Bearer " + SECRET and got[0]["path"] == "/orders/17?limit=2", str(got))
    ok("ответ читается, число точное", wait("text('.q-status') === '200 OK' && text('#q-out').includes('90071992547409931.10') && text('#q-out').includes('Казань')"), js("text('#q-right')"))
    shot("requests-dark")
    shot("requests-light", light=True)
    ok("кнопки и поля не обрезаны", js("[...document.querySelectorAll('.requests button, .requests select')].filter(x => x.getClientRects().length && (r => r.right > innerWidth + .5 || r.width < 16)(x.getBoundingClientRect())).length") == 0)
    ok("страница не шире окна", js("document.documentElement.scrollWidth <= innerWidth && (m => m.scrollWidth <= m.clientWidth)($('.requests'))"))

    # Закрепить, сменить окружение, отправить, сравнить.
    tab("Заголовки", "#q-right")
    push("Показать", "#q-out")
    ok("скрытый заголовок открывается по кнопке", wait("text('#q-out').includes('answer-cookie-0')"))
    tab("Тело", "#q-right")
    push("Закрепить")
    put("#q-env", test["id"], "change")
    ok("другое окружение: цель другая, секрет стерт, закрепленный на месте", wait(f"text('.q-target').includes({json.dumps(b)}) && text('.q-pin').includes('Закреплен прежний: 200') && text('.q-pin').includes('dev')") and js("[...document.querySelectorAll('.q-veil input')].every(x => !x.value)"), js("text('.requests')"))
    ok("без нового секрета не уходит", send() == [])
    put(".q-veil input", SECRET + "-2")
    got = send()
    ok("второй сервер получил свой секрет", [(x["port"], x["auth"]) for x in got] == [(two.server_port, f"Bearer {SECRET}-2")], str(got))
    ok("сравнение показано само: строки и заголовки", wait("text('#q-out').includes('X-Version') && document.querySelectorAll('.q-out .diff mark').length > 0 && text('.q-legend').includes('закрепленный, dev') && text('.q-legend').includes('новый, test')"), js("text('#q-out')"))
    ok("секретный заголовок в сравнении скрыт", js("!text('#q-out').includes('answer-cookie')") is True)
    wait("!$('#toast').classList.contains('on')", 12)
    shot("requests-diff")
    shot("requests-diff-light", light=True)
    size(1280, 800)
    shot("requests-wide")
    size(980, 560)
    tab("Заголовки", "#q-right")
    ok("cookie нового ответа снова прикрыта", wait("text('#q-out').includes('Set-Cookie') && !text('#q-out').includes('answer-cookie')"))
    push("Скопировать")
    ok("копия скрытых заголовков спрашивает", wait("text('.ask').includes('Set-Cookie')") and not (home / "clipboard").exists(), js("text('.ask')"))
    shot("requests-export")
    key("Escape")
    time.sleep(.3)
    ok("отмена: в буфере пусто", not (home / "clipboard").exists())
    push("Скопировать")
    wait("!!$('[data-yes]')")
    click("[data-yes]")
    ok("после согласия заголовки скопированы", wait("text('#toast') === 'Скопировано'") and "answer-cookie-1" in (home / "clipboard").read_text())
    tab("Тело", "#q-right")
    put("#q-find", "казань")
    ok("поиск в ответе", wait("text('#q-right .q-tabs').includes('1 из 1')"), js("text('#q-right .q-tabs')"))
    push("Скопировать")
    ok("копия полная", wait("text('#toast') === 'Скопировано'") and json.loads((home / "clipboard").read_text())["status"] == "paid")
    saves = home / "Answers"
    saves.mkdir()
    (home / "save-to").write_text(str(saves))
    push("Сохранить тело в файл")
    ok("ответ сохранен файлом", wait("text('#toast').startsWith('Сохранено: response.json')") and b"90071992547409931.10" in (saves / "response.json").read_bytes() and (saves / "response.json").stat().st_mode & 0o777 == 0o600, str(list(saves.iterdir())))

    push("Снимок ответа")
    ok("снимок предупреждает о заголовках", wait("text('.ask').includes('Set-Cookie')") and len(list(saves.iterdir())) == 1, js("text('.ask')"))
    key("Escape")
    time.sleep(.3)
    ok("отмена: снимка нет", len(list(saves.iterdir())) == 1)
    push("Снимок ответа")
    wait("!!$('[data-yes]')")
    click("[data-yes]")
    ok("снимок сохранен", wait("text('#toast').includes('response-snapshot.json')"), js("text('#toast')"))

    # Изменяющий запрос: снимок и согласие.
    push("Шаблоны")
    wait("!!$('.q-item')")
    push("POST")
    wait(f"text('.q-target').includes({json.dumps(b)}) && $('#q-method').value === 'POST'")
    was = len(seen)
    click("#q-go")
    ok("вопрос с методом и целью, Enter безопасен", wait(f"text('.ask').includes('POST') && text('.ask').includes({json.dumps(b)}) && document.activeElement.hasAttribute('data-close')") and len(seen) == was, js("text('.ask')"))
    shot("requests-ask")
    key("Escape")
    time.sleep(.3)
    ok("отказ: ничего не ушло", len(seen) == was)
    got = send(yes=True)
    ok("после согласия ушло одно тело", [x["body"] for x in got] == ['{\n  "customer": "Анна",\n  "id": 17\n}'], str(got))

    # Окружение изменили в другом процессе между показом и отправкой.
    now = next(e for e in book()["environments"] if e["id"] == test["id"])
    for x in now["vars"]:
        if x["name"] == "base":
            x["value"] = a
    book({"do": "save-env", "env": now})
    was = len(seen)
    click("#q-go")
    ok("чужая правка окружения: ничего не ушло, цель показана новая", wait(f"text('.q-target').includes({json.dumps(a)}) && text('#toast').includes('Окружение изменили')") and len(seen) == was and not js("!!$('.ask')"), js("text('.requests')"))

    # Окружение правят из терминала, цель та же: секреты все равно стираются, цель пересчитана.
    put("#q-env", dev["id"], "change")
    push("Шаблоны")
    wait("!!$('.q-item')")
    push("GET")
    wait("$('#q-url').value === '{{base}}/orders/{{id}}'")
    tab("Значения")
    put(".q-veil input", SECRET)
    now = next(e for e in book()["environments"] if e["id"] == dev["id"])
    next(x for x in now["vars"] if x["name"] == "id")["value"] = "18"
    book({"do": "save-env", "env": now})
    push("История")
    ok("полка увидела правку окружения", wait("text('#toast').includes('Окружение изменилось')"), js("text('.requests')"))
    ok("нетронутый шаблон в истории не назван измененным", js("[...document.querySelectorAll('.q-run')].filter(x => x.innerText.includes('shop/')).every(x => !x.innerText.includes(', изменен\\n'))") is True, js("text('#q-panel')"))
    key("Escape")
    ok("цель пересчитана", wait("text('.q-target').includes('/orders/18')"), js("text('.q-target')"))
    ok("поле секрета пустое", wait("!$('#q-panel') && [...document.querySelectorAll('.q-veil input')].every(x => !x.value)"))
    ok("старый секрет не уходит", send() == [])

    # Медленный предпросмотр одного запроса не подменяет другой, логин Basic на диск не идет.
    push("Новый запрос")
    js("(window.slowKeep = window.fetch, window.keeps = 0, window.fetch = async (u, o) => { const r = await window.slowKeep(u, o); if (String(u).endsWith('/keep') && window.keeps++ === 0) await new Promise(f => setTimeout(f, 1500)); return r }, 1)")
    url(a + "/first", a + "/first")
    key("KeyS", meta=True)
    wait("window.keeps === 1")
    key("Escape")
    url(a + "/second", a + "/second")
    tab("Доступ")
    put("[aria-label=Авторизация]", "basic", "change")
    wait("!!$('#q-left input[aria-label=Имя]')")
    put("#q-left input[aria-label=Имя]", "anna-" + SECRET)
    put(".q-veil input", SECRET)
    key("KeyS", meta=True)
    wait("text('#q-panel').includes('/second')")
    time.sleep(1.8)
    ok("предпросмотр остался от своего запроса", js("text('#q-panel').includes('/second') && !text('#q-panel').includes('/first')") is True, js("text('#q-panel')"))
    ok("логин и пароль названы несохраняемыми", js("text('#q-panel').includes('имя для Basic, пароль')") is True, js("text('#q-panel')"))
    put("#q-panel input[aria-label^=Например]", "второй")
    js("(b => (b.click(), b.click(), 1))($('#q-panel > .q-end .main'))")
    ok("сохранен один раз и не просит сохранить снова", wait("text('header').includes('shop/второй') && !text('header').includes('изменен')"), js("text('header')"))
    ok("на диске то, что показано", [r["template"]["url"] for r in book()["requests"] if r["name"] == "второй"] == [a + "/second"])
    ok("после сохранения логин и пароль еще в деле", len(send()) == 1 and (seen[-1]["auth"] or "").startswith("Basic "), str(seen[-1]))
    js("(window.fetch = window.slowKeep, 1)")

    # Обычная переменная в авторизации не годится: она пережила бы смену сервера.
    now = next(e for e in book()["environments"] if e["id"] == test["id"])
    now["vars"].append({"name": "open", "value": "demo"})
    book({"do": "save-env", "env": now})
    push("Новый запрос")
    push("Шаблоны")
    wait("!!$('.q-item')")
    key("Escape")
    put("#q-env", test["id"], "change")
    url(a + "/plain", a + "/plain")
    tab("Доступ")
    put("[aria-label=Авторизация]", "bearer", "change")
    put(".q-veil input", "{{open}}")
    ok("обычная переменная в авторизации не уходит, сказано почему", send() == [] and wait("text('.q-target').includes('open обычная')"), js("text('.q-target')"))

    # Окружение изменили, пока открыт вопрос: уйти по старой цели нельзя.
    put("[aria-label=Авторизация]", "", "change")
    put("#q-method", "POST", "change")
    url("{{base}}/late", a + "/late")
    was = len(seen)
    click("#q-go")
    wait("!!$('[data-yes]')")
    now = next(e for e in book()["environments"] if e["id"] == test["id"])
    next(x for x in now["vars"] if x["name"] == "base")["value"] = b
    book({"do": "save-env", "env": now})
    click("[data-yes]")
    ok("согласие на прежнюю цель не действует, показана новая", wait(f"text('#toast').includes('запрос не ушел') && text('.q-target').includes({json.dumps(b)})") and len(seen) == was, js("text('.requests')"))
    ok("новое согласие шлет на новую цель", [x["port"] for x in send(yes=True)] == [two.server_port])

    # Ответ на прежний адрес подписан.
    push("Новый запрос")
    if js("!!$('[data-yes]')"):
        click("[data-yes]")
    Server.hold.clear()
    url(a + "/slow", a + "/slow")
    click("#q-go")
    wait("text('.invite').includes('Жду ответ')")
    url(b + "/new", b + "/new")
    Server.hold.set()
    ok("поздний ответ подписан своим запросом", wait(f"text('.q-status') === '200 OK' && text('#q-other').includes({json.dumps('GET ' + a + '/slow')})"), js("text('#q-right')"))
    shot("requests-other")
    send()
    ok("на свой ответ подписи нет", js("!$('#q-other')") is True)

    # Пример не стирает набранное молча.
    push("Новый запрос")
    if js("!!$('[data-yes]')"):
        click("[data-yes]")
    put("[aria-label='Вид тела']", "text", "change")
    put("#q-body", "мой черновик")
    push("Показать пример")
    ok("пример спрашивает про набранное", wait("text('.ask').includes('пропадут')"), js("text('.ask')"))
    key("Escape")
    ok("черновик на месте", js("$('#q-body').value") == "мой черновик")

    # Виды ответов.
    push("Снять")
    push("Новый запрос")
    if js("!!$('[data-yes]')"):
        click("[data-yes]")

    def plain(path):
        url(a + path, a + path)
        return send()
    plain("/html")
    ok("HTML остался текстом", wait("text('#q-out').includes('<script>')") and js("!window.pwned && !$('#q-out img') && !$('#q-out h1')") is True)
    plain("/bytes")
    ok("байты названы байтами", wait("text('#q-out').includes('Это байты')"), js("text('#q-out')"))
    plain("/big")
    ok("большой ответ: начало на экране, об этом сказано", wait("text('#q-out').includes('На экране начало')"), js("text('#q-out').slice(0, 200)"))
    push("Скопировать")
    ok("копируется целиком", wait("text('#toast') === 'Скопировано'") and len((home / "clipboard").read_text()) == 18 * 60000, str(len((home / "clipboard").read_text())))
    plain("/part")
    ok("оборванный не выдан за целый", wait("text('#q-out').includes('только часть') && !!$('[aria-label=\"Сохранить пришедшую часть\"]')"), js("text('#q-right')"))
    push("Сохранить пришедшую часть")
    ok("про часть сказано до сохранения", wait("text('.ask').includes('только часть')") and not (saves / "response-part.json").exists(), js("text('.ask')"))
    click("[data-yes]")
    ok("файл части назван частью", wait("text('#toast').includes('response-part.json') && text('#toast').includes('только часть')"), js("text('#toast')"))
    got = plain("/move")
    ok("редирект не пройден", len(got) == 1 and wait("text('#q-right').includes('/orders')"), str(got))
    plain("/none")
    ok("404 - ответ, а не ошибка", wait("text('.q-status').startsWith('404') && text('#q-out').includes('нет такого')"))
    url("http://127.0.0.1:1/x", "127.0.0.1:1")
    send()
    ok("нет соединения: причина словами", wait("text('.invite').includes('никто не отвечает') && text('.invite').includes('не дошел')"), js("text('#q-right')"))

    # Остановка, двойная отправка, уход, поздний ответ.
    Server.hold.clear()
    url(a + "/slow", a + "/slow")
    was = len(seen)
    js("($('#q-go').click(), $('#q-go').click(), 1)")
    key("Enter", meta=True)
    ok("ожидание видно", wait("text('.invite').includes('Жду ответ') && $('#q-go').innerText === 'Остановить'"))
    time.sleep(1.2)
    ok("двойной отправки нет", len(seen) == was + 1, str(seen[was:]))
    shot("requests-wait")
    click("#q-go")
    ok("остановлено", wait("text('.invite').includes('Остановлено')"), js("text('#q-right')"))
    shot("requests-stopped")
    click("#q-go")
    wait("text('.invite').includes('Жду ответ')")
    key("Digit1", meta=True)
    ok("уход во время запроса спрашивает", wait("text('.ask').includes('Запрос еще идет')"), js("text('.ask')"))
    key("Escape")
    ok("отказ оставил все на месте", js("$('#q-url')?.value") == a + "/slow")
    key("Digit1", meta=True)
    wait("!!$('[data-yes]')")
    click("[data-yes]")
    ok("ушли", wait("$('nav .on').dataset.go === 'now'"))
    Server.hold.set()
    key("Digit7", meta=True)
    time.sleep(.5)
    ok("раздел пустой, поздний ответ не вернулся", js("$('#q-url').value === '' && text('.invite').includes('Здесь появится')") is True, js("text('.requests')"))

    # Секрет привязан к цели.
    url(a + "/x", a + "/x")
    tab("Заголовки")
    put(".q-pair input[aria-label=Заголовок]", "X-Token")
    put(".q-pair input[aria-label^=Секрет]", SECRET)
    url(b + "/x", b + "/x")
    ok("сменился сервер - секрет стерт", wait("$('.q-pair input[aria-label^=Секрет]').value === '' && text('#toast').includes('Цель сменилась')"), js("text('#toast')"))
    put(".q-pair input[aria-label^=Секрет]", SECRET)
    ok("с новым секретом уходит", [x["token"] for x in send()] == [SECRET])

    # Сохранение с предпросмотром.
    key("KeyS", meta=True)
    ok("предпросмотр говорит, что не сохранится", wait("text('#q-panel').includes('Останется на диске') && text('#q-panel').includes('Не сохранится: значение заголовка X-Token')"), js("text('#q-panel')"))
    ok("секрета в предпросмотре нет", js(f"!document.body.innerText.includes({json.dumps(SECRET)})") is True)
    put("#q-panel input[aria-label^=Например]", "токен")
    shot("requests-save")
    js("($('#q-panel > .q-end .main').click(), 1)")
    ok("сохранено", wait("text('header').includes('shop/токен') && !text('header').includes('изменен')"), js("text('header')"))
    ok("на диске без секрета", SECRET not in (home / ".config/tim/requests/book.json").read_text())

    # Закрытие окна с черновиком.
    url(b + "/y", b + "/y")
    ok("правка видна", wait("text('header').includes('изменен')"))
    js("fetch('/api/do?' + new URLSearchParams([['what', 'system-close']]), {method: 'POST'}) && 1")
    ok("закрытие спрашивает про черновик", wait("text('.ask').includes('Запрос не сохранен')"), js("text('#over')"))
    key("Escape")
    ok("черновик цел", js("$('#q-url').value") == b + "/y")
    js("fetch('/api/do?' + new URLSearchParams([['what', 'system-close']]), {method: 'POST'}) && 1")
    wait("!!$('[data-yes]')")
    click("[data-yes]")
    ok("после закрытия раздел пуст", wait("$('#q-url')?.value === '' && text('.invite').includes('Здесь появится')"), js("text('.requests')"))
    js("fetch('/api/do?' + new URLSearchParams([['what', 'system-close']]), {method: 'POST'}) && 1")
    time.sleep(.5)
    ok("пустой раздел закрывается без вопроса", js("!$('.ask')") is True)

    # История и окружения.
    push("История")
    ok("история без адресов, с нынешними шаблонами", wait("document.querySelectorAll('.q-run').length > 10 && text('#q-panel').includes('shop/заказ')") and js(f"!text('#q-panel').includes('127.0.0.1')") is True, js("text('#q-panel')"))
    shot("requests-history")
    was = len(seen)
    js("([...document.querySelectorAll('.q-run')].findLast(x => x.innerText.includes('shop/заказ'))?.click(), 1)")
    ok("из истории открыт шаблон, без отправки", wait("$('#q-url')?.value === '{{base}}/orders/{{id}}'") and len(seen) == was)
    click("[data-panel=env]")
    ok("окружения", wait("$('.q-envs .on')?.innerText.includes('dev') && document.querySelectorAll('.q-var').length === 4"), js("text('#q-panel')"))
    shot("requests-env")
    shot("requests-env-light", light=True)
    key("Escape")
    ok("Esc закрыл полку", js("!$('#q-panel') && !!$('#q-url')") is True)
    where = "(e => e?.id || e?.getAttribute('aria-label') || e?.innerText)(document.activeElement)"
    walk = []
    for _ in range(45):
        key("Tab")
        walk.append(js(where))
    ok("Tab обходит все", {"q-method", "q-url", "q-go", "q-env"} <= set(walk), str(walk))
    push("История")
    wait("!!$('.q-run')")
    push("Стереть историю")
    wait("!!$('[data-yes]')")
    click("[data-yes]")
    ok("история стерта", wait("text('#q-panel').includes('Запусков еще не было')"), js("text('#q-panel')"))
    key("Escape")

    # Отправка не запускается общими путями.
    was = len(seen)
    js("window.tim.find()")
    js(f"($('#query').value = {json.dumps('request ' + a)}, $('#query').dispatchEvent(new Event('input', {{bubbles: true}})))")
    key("Enter")
    key("Escape")
    js(f"fetch('/api/do?' + new URLSearchParams([['what', 'run'], ['arg', {json.dumps('request ' + a)}], ['arg', 'sure']]), {{method: 'POST'}}) && 1")
    ok("из строки команд запрос не уходит", wait("text('#toast').includes('Запросы отсюда не отправляются')") and len(seen) == was, js("text('#toast')"))
    ok("в запусках его нет", view("(v.runs ?? []).every(r => !r.line.includes('request'))") is True)
    ok("чужой адрес запроса отвергнут", c.tool("js_eval", js="return (await (await fetch('/api/request/look?x=1', {method: 'POST', body: '{}'})).json()).error ?? ''") != "")

    leaks = [str(p.relative_to(home)) for p in home.rglob("*") if p.is_file() and SECRET.encode() in p.read_bytes()]
    ok("контрольной строки нет ни в одном файле", not leaks and SECRET not in (c.HERE / "build/check.log").read_text(errors="replace"), str(leaks))
    js("window.tim.go('now')")
    if js("!!$('[data-yes]')"):
        click("[data-yes]")
    one.shutdown()
    two.shutdown()
