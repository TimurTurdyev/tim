"""Раздел "Инструменты": каждый на примере, работа в редакторе, очистка, сохранение и приватность.
Данные только выдуманные. Сторожевой адрес слышит любое обращение, даже без самих данных."""
import base64, gzip, http.server, json, os, pathlib, struct, subprocess, threading, time, zlib

MARK = "MARKER-7f3a91"
# Что должно быть в результате примера.
EXPECT = {
    "json": '"id": 90071992547409931', "sql": "LEFT JOIN customers", "xml": "<customer>Анна</customer>", "time": "2026-12-23T", "cron": "по будням", "table": "Чай, зеленый",
    "yaml": "total: 4310.50", "number": "3735928559", "diff": "store: redis", "lists": "vera@example.com", "text": "Символов", "escape": "C:\\\\temp\\nСказал", "markdown": "Выпуск 2.4",
    "base64": "0J/RgNC40LLQtdGCLCDQvNC40YA=", "b64image": "data:image/png;base64,iVBOR", "jwt": "Подпись верна", "url": "чай", "html": "&lt;a href=", "gzip": "H4sI", "qr": "байт",
    "cert": "shop.example.com, www.example.com", "hash": "5d41402abc4b2a76b9719d911017c592", "password": "Стойкость", "uuid": "-4", "fake": "@example.com", "steps": "[SECRET-1]", "lorem": ".", "jsonpath": "Чай зеленый", "regex": "3h", "redact": "Authorization: [SECRET-1]",
    "xsd": "это не число", "image": "байт", "vision": "Протанопия"}
# Плохой ввод и слова ошибки.
WRONG = {
    "json": ('{"a": 1,}', "Лишняя запятая"), "sql": ("select 'x", "Кавычка не закрыта"), "xml": ("<a><b></a>", "Закрывающий тег"), "time": ("вчера", "Дату не понять"), "cron": ("* * *", "5 полей"),
    "table": ('{"a": 1}', "Нужен массив"), "yaml": ("{", "JSON обрывается"), "number": ("12x", "Это не целое число"), "escape": None, "base64": None, "jwt": ("abc", "Токен не разобрать"),
    "url": ("http://[::1", "Адрес не разобрать"), "cert": ("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----", "Сертификат поврежден"), "jsonpath": ("[1", "JSON обрывается"), "xsd": ("<a", "XML")}


class Canary(http.server.BaseHTTPRequestHandler):
    hits = []

    def do_GET(self):
        Canary.hits.append(self.path)
        self.send_response(200)
        self.end_headers()

    do_POST = do_HEAD = do_GET

    def log_message(self, *_):
        pass


def run(c, home):
    js, ok, wait, click = c.js, c.ok, c.wait, c.click
    out = "text('#t-out')"

    def put(selector, text):
        js(f"($('{selector}').value = {json.dumps(text)}, $('{selector}').dispatchEvent(new Event('input', {{bubbles: true}})), 1)")

    def go(tool):
        js(f"window.tim.go('tools', {json.dumps(tool)})")

    def knob(name, value):
        js(f"(k => (k.value = {json.dumps(value)}, k.dispatchEvent(new Event('input', {{bubbles: true}})), 1))($('[data-knob={name}]'))")

    def press(code, chars="", cmd=False, shift=False):
        arg = f"{code}|{chars}|{'c' if cmd else ''}|{'s' if shift else ''}"
        js(f"fetch('/api/do?' + new URLSearchParams([['what', 'press'], ['arg', {json.dumps(arg)}]]), {{method: 'POST'}}) && 1")
        time.sleep(.12)

    canary = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Canary)
    threading.Thread(target=canary.serve_forever, daemon=True).start()
    trap = f"http://127.0.0.1:{canary.server_port}"
    js(f"fetch('{trap}/control', {{mode: 'no-cors'}}).catch(() => 0) && 1")
    time.sleep(.3)
    ok("сторожевой адрес слышит обращения", Canary.hits == ["/control"], str(Canary.hits))
    js(f"(new Image().src = '{trap}/img', document.head.insertAdjacentHTML('beforeend', '<link rel=stylesheet href=\"{trap}/css\"><style>@font-face {{font-family: x; src: url({trap}/font)}} .probe {{font-family: x; background: url({trap}/bg)}}</style>'), document.body.insertAdjacentHTML('beforeend', '<i class=probe>x</i><iframe src=\"{trap}/frame\"></iframe>'), 1)")
    time.sleep(.6)
    ok("чужие картинки, стили, шрифты и рамки закрыты политикой страницы", Canary.hits == ["/control"], str(Canary.hits))
    js("(document.querySelectorAll('.probe, iframe, link[href^=http]').forEach(x => x.remove()), 1)")

    # Соединения самой программы: до инструментов и во время них.
    seen, stop = set(), threading.Event()

    def sockets():
        text = subprocess.run(["lsof", "-nP", "-a", "-p", str(c.window.pid), "-i"], capture_output=True, text=True).stdout
        return {line.split()[8] for line in text.splitlines()[1:]}

    def watch():
        while not stop.is_set():
            seen.update(sockets())
            stop.wait(.1)

    # Проверка почты держит свои соединения открытыми еще минуту: новыми они не считаются.
    before = sockets()
    print("     открыто до инструментов:", before or "ничего", flush=True)
    threading.Thread(target=watch, daemon=True).start()

    # Одна часть при отладке: TIM_PART=inventing check.py --tools
    parts = {"matches": lambda: matches(c, home, js, ok, wait, click, put, go, out), "cleaning": lambda: cleaning(c, home, js, ok, wait, click, put, go, out),
             "waiting": lambda: waiting(c, home, js, ok, wait, click, put, go, out),
             "seeing": lambda: seeing(c, home, js, ok, wait, click, go, knob, out),
             "chaining": lambda: chaining(c, home, js, ok, wait, click, put, go, out),
             "inventing": lambda: inventing(c, home, js, ok, wait, click, put, go, knob, out)}
    only = os.environ.get("TIM_PART")
    if only:
        (home / "Saved").mkdir()
        return parts[only]()

    js("window.tim.go('now')")
    c.key("Digit6", meta=True)
    ok("в каталоге все инструменты", wait(f"document.querySelectorAll('[data-open]').length === {len(EXPECT)} && document.querySelectorAll('.t-group').length === 7"), js("text('#t-list')"))
    for tool, want in EXPECT.items():
        go(tool)
        click("[data-t=sample]") if js("!!$('[data-t=sample]')") else None
        ok(f"{tool}: пример", wait(f"{out}.includes({json.dumps(want)})", 6), js(out)[:300])
    for tool, bad in WRONG.items():
        go(tool)
        if bad is None:
            knob("mode", "off")
            bad = ("\\x", "Неизвестная последовательность") if tool == "escape" else ("при вет", "Такого символа")
        put("#t-text", bad[0])
        if tool in ("jsonpath", "xsd"):
            put("#t-more", "$.a" if tool == "jsonpath" else "<a/>")
        ok(f"{tool}: ошибка названа", wait(f"text('.fault').includes({json.dumps(bad[1])})", 4), js(out)[:300])

    maze(c, js, ok, wait, click, put, go, knob, out)
    editor(c, js, ok, wait, click, put, go, press, out)
    files(c, home, js, ok, wait, click, put, go, out)
    leaving(c, home, js, ok, wait, click, put, go, press, out)
    for part in parts.values():
        part()
    photo(c, js, ok, wait, click, go, knob, out)
    privacy(c, home, js, ok, wait, click, put, go, knob, out, trap)

    stop.set()
    foreign = {s for s in seen - before if not all(p.startswith(("127.0.0.1", "[::1]", "*")) for p in s.replace("(LISTEN)", "").split("->"))}
    ok("во время работы инструментов программа наружу не соединялась", not foreign, f"новые {foreign}, прежние {before}")
    canary.shutdown()
    js("window.tim.go('now')")


def maze(c, js, ok, wait, click, put, go, knob, out):
    """Сквозные сценарии: ответ сервиса, токен, адрес."""
    go(None)
    put("#t-paste", '{"id": 17, "name": "Анна", "tags": ["a"]}')
    ok("по вставке предложены инструменты, но ничего не открыто", js("text('#t-guess').startsWith('JSON') && !!$('#t-paste')") is True)
    click("#t-guess [data-open=json]")
    ok("вставка перешла в инструмент", wait(f"{out}.includes('\"id\": 17')"), js(out))
    js("(s => (s.value = 'jsonpath', s.dispatchEvent(new Event('change', {bubbles: true})), 1))($('[data-next]'))")
    put("#t-more", "$.name")
    ok("ответ: из JSON в JSONPath", wait(f"{out}.includes('\"Анна\"') && !{out}.includes('17')"), js(out))
    js("(s => (s.value = 'diff', s.dispatchEvent(new Event('change', {bubbles: true})), 1))($('[data-next]'))")
    put("#t-more", '[\n  "Борис"\n]')
    ok("ответ: результат сравнен с прежним", wait("[...document.querySelectorAll('.diff mark')].map(m => m.textContent).join() === 'Анна,Борис'"), js(out))
    go(None)
    put("#t-paste", '{"id": 18}')
    js("$('#t-find').focus()")
    put("#t-find", "jsonpath")
    js("$('#t-find').dispatchEvent(new KeyboardEvent('keydown', {code: 'Enter', bubbles: true})) || 1")
    ok("Enter в поиске каталога не теряет вставку", wait("text('h1') === 'JSONPath' && $('#t-text').value === '{\"id\": 18}'"), js("text('h1')"))
    go("base64")
    knob("mode", "off")
    put("#t-text", "AAEC/w==")
    ok("двоичное: копировать нечего, есть файл", wait("!!$('[data-t=save]') && !$('[data-t=copy]')"), js(out))
    click("[data-t=swap]")
    ok("двоичное: обратно тот же Base64", wait(f"{out}.includes('AAEC/w==')"), js(out))
    go("table")
    put("#t-text", "[]")
    ok("пустой массив назван", wait(f"{out}.includes('нет ни одного значения')"), js(out))
    go("jwt")
    click("[data-t=sample]")
    wait(f"{out}.includes('Подпись верна')")
    put("#t-more", "")
    ok("токен: без ключа сказано, что подпись не проверена", wait(f"{out}.includes('Подпись не проверена') && {out}.includes('Действует до')"), js(out))
    put("#t-more", "другой")
    ok("токен: чужой ключ не сходится", wait(f"{out}.includes('не сходится')"), js(out))
    veil = lambda q: js(f"getComputedStyle($('{q}')).webkitTextSecurity")
    pem = "-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----"
    put("#t-more", pem)
    ok("ключ JWT прикрыт, строки PEM целы", veil("#t-more") == "disc" and js("$('#t-more').value") == pem, str(veil("#t-more")))
    click("[data-t=peek]")
    ok("ключ показан по просьбе", veil("#t-more") == "none" and js("$('[data-t=peek]').getAttribute('aria-pressed') === 'true'") is True)
    click("[data-t=wipe]")
    put("#t-more", "снова")
    ok("после очистки ключ опять прикрыт", veil("#t-more") == "disc")
    click("[data-t=peek]")
    go("hash")
    put("[data-knob=key]", "ключ")
    ok("ключ HMAC прикрыт", veil("[data-knob=key]") == "disc")
    click("[data-t=peek]")
    ok("ключ HMAC показан по просьбе", veil("[data-knob=key]") == "none")
    js("window.tim.wipe()")
    put("[data-knob=key]", "ключ")
    ok("после закрытия окна ключ HMAC опять прикрыт", veil("[data-knob=key]") == "disc")
    go("jwt")
    put("#t-more", "снова")
    ok("после ухода ключ JWT опять прикрыт", veil("#t-more") == "disc")
    go("url")
    put("#t-text", "https://example.com/a%20b?q=%D1%87%D0%B0%D0%B9+1&x")
    ok("адрес разобран без открытия", wait(f"{out}.includes('чай 1') && {out}.includes('/a b') && {out}.includes('(без значения)')"), js(out))
    for tool, text in (("base64", "Привет 👍"), ("yaml", '{"a": "012", "b": 1.10}'), ("escape", 'a"b\\'), ("html", "<b>&</b>"), ("gzip", "сжать 👍")):
        go(tool)
        put("#t-text", text)
        wait("!!$('.res')")
        there = js("text('.res')")
        click("[data-t=swap]")
        same = "(() => { try { return JSON.stringify(JSON.parse(text('.res'))) } catch { return '' } })()" if tool == "yaml" else "text('.res')"
        want = json.dumps(json.loads(text), separators=(",", ":"), ensure_ascii=False) if tool == "yaml" else text
        ok(f"{tool}: туда и обратно", wait(f"$('.res') && $('#t-text').value === {json.dumps(there)} && {same} === {json.dumps(want)}"), js(out))


def editor(c, js, ok, wait, click, put, go, press, out):
    go("text")
    js("$('#t-text').focus()")
    for ch, code in (("a", 0), ("b", 11), ("c", 8)):
        press(code, ch)
    ok("настоящий ввод доходит до поля", wait("$('#t-text').value === 'abc'", 3), js("$('#t-text').value"))
    press(123, "\uf702")
    press(36, "\r")
    press(49, " ")
    ok("стрелки, Enter и пробел работают как в редакторе", wait("$('#t-text').value === 'ab\\n c'", 3), js("JSON.stringify([$('#t-text').value, $('#t-text').selectionStart])"))
    press(126, "\uf700")
    ok("стрелка вверх двигает курсор, а не список", js("$('#t-text').selectionStart < 3 && document.activeElement.id === 't-text'") is True)
    js("($('#t-text').setSelectionRange(1, 3), 1)")
    was = js("window.keep = $('#t-text')") and 1
    for _ in range(4):
        js("(window.tim.pull(), 1)")
        time.sleep(.15)
    time.sleep(5.5)
    ok("обновления окна не трогают поле и выделение", js("window.keep === $('#t-text') && window.keep.isConnected && window.keep.selectionStart === 1 && window.keep.selectionEnd === 3 && document.activeElement === window.keep") is True, str(was))
    press(-1)
    ok("отмена ввода жива после обновлений", wait("$('#t-text').value !== 'ab\\n c'", 3), js("$('#t-text').value"))
    go("json")
    put("#t-text", "[1]")
    wait("!!$('[data-t=copy]')")
    js("$('#t-text').focus()")
    press(48, "\t")
    ok("Tab уходит к следующему элементу", js("document.activeElement.id !== 't-text' && !!document.activeElement.closest('.tools')") is True, js("document.activeElement.outerHTML.slice(0, 200)"))
    go("text")
    put("#t-text", "данные")
    js("$('#t-text').focus()")
    press(53, "\x1b")
    press(53, "\x1b")
    ok("Esc не закрывает инструмент с данными", js("!!$('#t-text') && $('#t-text').value.length > 0 && document.activeElement !== $('#t-text')") is True)
    js("$('#t-text').focus()")
    press(40, "k", cmd=True)
    ok("Cmd+K открывает поиск, данные остаются", wait("!!$('#query') && $('#query').value === '' && $('#t-text').value.length > 0", 3))
    c.key("Escape")
    click("[data-t=sample]")
    ok("пример поверх данных спрашивает", wait("text('.ask').includes('Заменить данные примером')"))
    c.key("Escape")
    ok("отказ ничего не меняет", js("!$('#t-text').value.includes('Номер')") is True)
    go("json")
    click("[data-t=sample]")
    wait("!!$('#t-in')")
    js("$('#t-text').focus()")
    press(3, "f", cmd=True)
    ok("Cmd+F ищет в результате", js("document.activeElement.id === 't-in'") is True)
    put("#t-in", "sku")
    ok("найденное посчитано", js("text('#t-hits')") == "1 из 2", js("text('#t-hits')"))
    put("#t-text", '{\n  "a": 1\n  "b": 2\n}')
    wait("!!$('.fault button')")
    click(".fault button")
    ok("нажатие на ошибку ставит курсор на место", js("[document.activeElement.id, $('#t-text').selectionStart].join()") == "t-text,13", js("[document.activeElement.id, $('#t-text').selectionStart].join()"))

    for query, first, note in (("jwt", "JWT", "инструмент по имени"), ("пароль", "Пароли", "инструмент по псевдониму"), ("сравн", "Сравнить тексты", "инструмент по началу слова")):
        c.ask(query)
        ok(f"Cmd+K: {note}", wait(f"text('.hits .row').startsWith({json.dumps(first)})"), js("text('.hits')"))
    c.ask("cert")
    ok("Cmd+K: имя команды остается за командой", js("text('.hits .head').startsWith('Разобрать') && text('.hits').includes('Сертификат')") is True, js("text('.hits')"))
    c.ask("jwt")
    c.key("Enter")
    ok("Cmd+K открывает инструмент", wait("text('h1') === 'JWT' && !$('#over').childElementCount"))
    c.key("BracketLeft", meta=True)
    ok("Назад возвращает в поиск", wait("$('#query')?.value === 'jwt'"))
    c.key("Escape")
    for n, section in enumerate(("now", "ports", "sites", "servers", "disk", "tools"), 1):
        c.key(f"Digit{n}", meta=True)
        ok(f"Cmd+{n} - {section}", js("$('nav .on').dataset.go") == section)


def files(c, home, js, ok, wait, click, put, go, out):
    """Файл: выбор, сохранение новой копией. Место выбирает подставное окно из файла save-to."""
    place = home / "Saved"
    place.mkdir()
    go("hash")
    js("(d => (d.items.add(new File([new Uint8Array([0, 255, 1])], 'x.bin')), $('#t-file').files = d.files, $('#t-file').dispatchEvent(new Event('change', {bubbles: true})), 1))(new DataTransfer())")
    ok("хеш файла по байтам", wait(f"text('.t-file').includes('x.bin') && {out}.includes('SHA512')"), js(out))
    go("json")
    put("#t-text", '{"a":1}')
    wait("!!$('[data-t=save]')")
    click("[data-t=save]")
    time.sleep(.4)
    ok("отмена сохранения ничего не создает", not list(place.iterdir()))
    (home / "save-to").write_text(str(place))
    (place / "data.json").write_text("прежнее")
    (place / "victim").write_text("чужое")
    (place / "data 2.json").symlink_to(place / "victim")
    click("[data-t=save]")
    ok("занятое имя и ссылка целы, файл сохранен рядом", wait("text('#toast') === 'Сохранено: data 3.json'") and (place / "data.json").read_text() == "прежнее" and (place / "victim").read_text() == "чужое"
       and (place / "data 3.json").read_text() == '{\n  "a": 1\n}', js("text('#toast')"))
    (home / "save-to").write_text(str(home / "nowhere"))
    click("[data-t=save]")
    ok("сбой сохранения назван", wait("text('#toast').startsWith('Не сохранено') || text('#toast').startsWith('не сохранено')"), js("text('#toast')"))
    ok("буфер без команды не тронут", not (home / "clipboard").exists())
    click("[data-t=copy]")
    ok("копирование по кнопке", wait("text('#toast') === 'Скопировано'") and (home / "clipboard").read_text() == '{\n  "a": 1\n}')
    (home / "clipboard").unlink()


def leaving(c, home, js, ok, wait, click, put, go, press, out):
    """После ухода, очистки и закрытия окна данных нет, запоздалый ответ их не возвращает."""
    empty = f"!document.body.innerHTML.includes('{MARK}') && ![...document.querySelectorAll('textarea, input')].some(x => x.value.includes('{MARK}'))"

    def fill():
        go("base64")
        js("$('#t-text').focus()")
        put("#t-text", MARK)
        wait("!!$('.res')")

    fill()
    press(0, "a")
    click("[data-t=wipe]")
    ok("Очистить стирает ввод и результат", js(f"{empty} && $('#t-text').value === '' && !$('.res')") is True)
    press(-1)
    time.sleep(.2)
    ok("отмена после очистки ничего не возвращает", js(empty) is True)
    fill()
    js("window.tim.go('ports')")
    c.key("BracketLeft", meta=True)
    js("window.tim.go('tools', 'base64')")
    ok("после ухода в другой раздел поле пустое", js(empty) is True)
    fill()
    go("url")
    js("window.tim.go('tools', 'base64')")
    ok("после другого инструмента поле пустое", js(empty) is True)
    go("regex")
    put("#t-more", "(a+)+$")
    put("#t-text", "a" * 60 + "! " + MARK)
    ok("долгую операцию видно", wait("text('#t-state').includes('Считаю')", 3))
    c.tool("window_control", action="close")
    ok("закрытие окна стирает поля сразу", wait(empty, 2))
    put("#t-text", "новое")
    time.sleep(3)
    ok("запоздалый ответ не вернул данных", js(f"{empty} && $('#t-text').value === 'новое'") is True, js(out))
    go("image")
    click("[data-t=sample]")
    wait("document.querySelectorAll('.both img').length === 2")
    urls = js("(window.old = [...document.querySelectorAll('.both img')].map(x => x.src), window.freed = [], window.realFree = URL.revokeObjectURL, URL.revokeObjectURL = (u) => (freed.push(u), realFree.call(URL, u)), window.old.length)")
    c.tool("window_control", action="close")
    time.sleep(.3)
    gone = js("(URL.revokeObjectURL = realFree, old.every(u => freed.includes(u)))")
    ok("превью картинок освобождены", urls == 2 and gone is True)


def matches(c, home, js, ok, wait, click, put, go, out):
    """Регулярное выражение: одно совпадение или все, границы соседних и пустые."""
    marks = "[...document.querySelectorAll('.found mark')].map(m => `[${m.textContent}]`).join('')"
    cells = "[...document.querySelectorAll('.hits tbody tr')].map(r => r.children[0].textContent + r.children[1].textContent).join()"
    go("regex")
    click("[data-t=sample]")
    ok("регулярное: в примере видно 3h", wait(f"{marks} === '[3h]' && $('#t-text').value === '3hello'"), js(out))
    c.shot("regex-sample")
    put("#t-more", "\\D{0,1}")
    put("#t-text", "hello")
    ok("регулярное: сначала только первое", wait(f"{marks} === '[h]' && {cells} === '1h'") and js("$('[data-knob=first]').checked") is False, js(out))
    c.shot("regex-first")
    click("[data-knob=first]")
    ok("регулярное: с g все шесть, последнее пустое", wait(f"{marks} === '[h][e][l][l][o][]' && {cells} === '1h,2e,3l,4l,5o,6'"), js(out))
    tones = js("[...document.querySelectorAll('.found mark')].map(m => getComputedStyle(m).backgroundColor)")
    ok("соседние совпадения разного тона", all(x != y for x, y in zip(tones, tones[1:])), str(tones))
    ok("пустое видно на экране и в таблице", js("$('.found .hollow').getBoundingClientRect().width >= 3 && getComputedStyle($('.hits tbody tr:last-child td:last-child'), '::before').content.includes('пусто')") is True)
    ok("текст в окне без значков", js("$('.found').textContent") == "hello")
    click("[data-t=copy]")
    ok("в копии нет значков", wait("text('#toast') === 'Скопировано'") and (home / "clipboard").read_text() == "h\ne\nl\nl\no\n\n")
    (home / "clipboard").unlink()
    c.shot("regex-all")
    c.shot("regex-all-light", light=True)
    c.tool("window_control", action="set_size", width=980, height=560)
    time.sleep(.3)
    ok("регулярное: 980x560 без прокрутки вбок", js("document.documentElement.scrollWidth <= innerWidth") is True)
    c.shot("regex-980")
    c.tool("window_control", action="set_size", width=1080, height=680)
    put("#t-text", "hello42\nмир 👍")
    ok("регулярное: цифры, перенос и эмодзи", wait(f"{marks} === '[h][e][l][l][o][][][\\n][м][и][р][ ][👍][]' && $('.found').textContent === $('#t-text').value"), js(marks))
    c.shot("regex-lines")
    put("#t-text", "hello")
    put("#t-more", "\\D{,3}")
    ok("регулярное: {,3} объяснен, замены нет", wait(f"{out}.includes('Повтор пишется {{0,3}}') && {out}.includes('Совпадений нет')") and js("$('#t-more').value") == "\\D{,3}", js(out))
    c.shot("regex-upto")
    put("#t-more", "\\D{0,3}")
    ok("регулярное: с {0,3} подсказки нет", wait(f"!{out}.includes('Повтор пишется')"), js(out))
    put("#t-more", "zzz")
    ok("регулярное: совпадений нет", wait(f"{out}.includes('Совпадений нет') && !$('mark')"), js(out))


def cleaning(c, home, js, ok, wait, click, put, go, out):
    """Обезличивание: счет, переключатели, в копию идет только результат."""
    go("redact")
    click("[data-t=sample]")
    ok("обезличивание: счет по видам", wait(f"{out}.includes('5 замен, разных 5') && {out}.includes('2 замены, разных 1') && {out}.includes('3 замены, разных 2')"), js(out))
    ok("обезличивание: сказано проверить самому", js(f"{out}.includes('Просмотри результат')") is True)
    c.shot("redact")
    c.shot("redact-light", light=True)
    put("#t-text", f"password={MARK} from 192.0.2.17")
    ok("обезличивание: правка меняет результат", wait("text('.res') === 'password=[SECRET-1] from [IP-1]'"), js(out))
    click("[data-t=copy]")
    ok("в буфер идет только обезличенное", wait("text('#toast') === 'Скопировано'") and (home / "clipboard").read_text() == "password=[SECRET-1] from [IP-1]")
    (home / "clipboard").unlink()
    click("[data-knob=keep-ip]")
    ok("обезличивание: сказано, что не проверялось", wait(f"{out}.includes('остались как есть: IP-адреса')"), js(out))
    ok("обезличивание: IP можно оставить", wait("text('.res') === 'password=[SECRET-1] from 192.0.2.17'"), js(out))
    c.tool("window_control", action="set_size", width=980, height=560)
    time.sleep(.3)
    ok("обезличивание: 980x560 без прокрутки вбок", js("document.documentElement.scrollWidth <= innerWidth") is True)
    c.shot("redact-980")
    c.tool("window_control", action="set_size", width=1080, height=680)


def waiting(c, home, js, ok, wait, click, put, go, out):
    """Кнопки результата сразу после правки: наружу уходит ответ на новый ввод, а не прежний."""
    clip = home / "clipboard"

    def copied():
        for _ in range(60):
            if clip.exists() and clip.read_text():
                return clip.read_text()
            time.sleep(.1)
        return ""

    old, new = "password=[SECRET-1] old", "password=[SECRET-1] new"
    js("(window.quickly = window.fetch, window.fetch = async (u, o) => { if (u === '/api/tool') await new Promise(r => setTimeout(r, 700)); return window.quickly(u, o); }, 1)")

    def stale(tool="redact", first="password=a old", then="password=b new", shown=old):
        go(tool)
        put("#t-text", first)
        wait(f"text('.res') === {json.dumps(shown)}")
        put("#t-text", then)

    stale()
    click("[data-t=copy]")
    ok("копия ждет: на экране еще прежний ответ", js("text('.res')") == old and not clip.exists(), js(out))
    ok("в буфер ушел новый ответ", copied() == new)
    clip.unlink()
    place = home / "Waited"
    place.mkdir()
    (home / "save-to").write_text(str(place))
    stale()
    click("[data-t=save]")
    ok("файл ждет нового ответа", wait("text('#toast').includes('Сохранено')") and [p.read_text() for p in place.iterdir()] == [new], js("text('#toast')"))
    (home / "save-to").unlink()
    stale()
    js("(s => (s.value = 'escape', s.dispatchEvent(new Event('change', {bubbles: true})), 1))($('[data-next]'))")
    ok("Дальше несет новый ответ", wait(f"text('h1') === 'Экранирование' && $('#t-text').value === {json.dumps(new)}"), js("$('#t-text').value"))
    stale()
    click("[data-t=copy]")
    click("[data-t=wipe]")
    time.sleep(1.2)
    ok("очистка отменяет ожидавшую копию", not clip.exists() and js("$('#t-text').value") == "" and not js("!!$('.res')"))
    stale()
    click("[data-t=copy]")
    put("#t-text", "")
    time.sleep(1.2)
    ok("стертый ввод отменяет копию", not clip.exists() and not js("!!$('.res')"))
    stale("json", "[1]", "[1", "[\n  1\n]")
    click("[data-t=copy]")
    ok("при ошибке копировать нечего", wait("!!$('.fault')") and not clip.exists(), js(out))
    def chain():
        go("json")
        go("steps")
        if js("!!$('.ask [data-yes]')"):
            click(".ask [data-yes]")
        click("[data-t=wipe]")
        click("[data-t=sample]")
        if wait("!!$('.ask [data-yes]') || text('.res').includes('[SECRET-1]')") and js("!!$('.ask [data-yes]')"):
            click(".ask [data-yes]")
        wait("text('.res').includes('[SECRET-1]')")
        put("#t-text", base64.b64encode(json.dumps({"token": MARK}).encode()).decode())
        click("[data-t=copy]")

    for what, act in {"номер шага": "[data-t=row-until][data-i='1']", "перестановка": "[data-t=row-up][data-i='2']", "удаление шага": "[data-t=row-drop][data-i='2']", "остановка": None}.items():
        chain()
        if act:
            click(act)
        else:
            wait("$('[data-t=stop]') && ($('[data-t=stop]').click(), true)")
        time.sleep(1.8)
        ok(f"{what} отменяет ожидавшую копию", not clip.exists(), clip.read_text() if clip.exists() else "")
        clip.unlink(missing_ok=True)
    chain()
    got = copied()
    ok("без вмешательства копируется обезличенное", "[SECRET-1]" in got and MARK not in got, js(out))
    clip.unlink(missing_ok=True)
    chain()
    click("[data-t=sample]")
    wait("!!$('.ask [data-yes]')")
    click(".ask [data-yes]")
    time.sleep(1.8)
    ok("повторный пример: чужого в буфере нет", not clip.exists() or MARK not in clip.read_text())
    clip.unlink(missing_ok=True)
    big = "(async () => { const b = new Uint8Array(3 << 20).fill(97), z = new Response(new Blob([b]).stream().pipeThrough(new CompressionStream('gzip'))); const d = new Uint8Array(await z.arrayBuffer()); let s = ''; for (const c of d) s += String.fromCharCode(c); window.zipped = btoa(s); })() && 1"
    js(big)
    wait("!!window.zipped")
    go("gzip")
    click("[data-t=wipe]")
    js("(s => (s.value = 'off', s.dispatchEvent(new Event('input', {bubbles: true})), 1))($('[data-knob=mode]'))")
    put("#t-text", base64.b64encode(gzip.compress(b"small")).decode())
    wait("text('.res') === 'small'")
    js("($('#t-text').value = window.zipped, $('#t-text').dispatchEvent(new Event('input', {bubbles: true})), 1)")
    click("[data-t=copy]")
    ok("начало большого результата не копируется", wait(f"{out}.includes('Показаны первые')") and not clip.exists(), js(out)[:200])
    js("(window.fetch = window.quickly, 1)")


def chaining(c, home, js, ok, wait, click, put, go, out):
    """Цепочка: шаги, промежуточный результат, рецепты вместе с терминалом."""
    book = home / ".config/tim/tool-recipes.json"
    res = "text('.res')"
    pick = lambda q, v: js(f"(s => (s.value = {json.dumps(v)}, s.dispatchEvent(new Event('input', {{bubbles: true}})), 1))($({json.dumps(q)}))")
    cli = lambda *a: subprocess.run([str(home / "tim-cli"), "tool", *a], capture_output=True, text=True, env={"HOME": str(home), "PATH": "/usr/bin:/bin"}, stdin=subprocess.DEVNULL)
    subprocess.run(["go", "build", "-o", str(home / "tim-cli"), "."], cwd=c.HERE.parent, check=True)
    go("steps")
    click("[data-t=sample]")
    ok("цепочка: пример в три шага", wait(f"{res}.includes('\"token\": \"[SECRET-1]\"') && document.querySelectorAll('li.step').length === 3"), js(out))
    c.shot("steps")
    c.shot("steps-light", light=True)
    click("[data-t=row-until][data-i='0']")
    ok("цепочка: виден результат первого шага", wait(f"{res}.startsWith('{{\"user\":\"anna@') && {out}.includes('шаг 1 из 3')"), js(out))
    click("[data-t=row-until][data-i='0']")
    ok("цепочка: снова весь результат", wait(f"{res}.includes('[SECRET-1]') && !{out}.includes('промежуточный')"), js(out))
    click("[data-t=row-up][data-i='1']")
    ok("цепочка: после перестановки ошибка с номером шага", wait("text('.fault').startsWith('Шаг 1, JSON')"), js(out))
    click("[data-t=row-down][data-i='0']")
    pick("li[data-i='1'] [data-cell=indent]", "none")
    ok("цепочка: настройка шага", wait(f"{res} === '{{\"user\":\"[EMAIL-1]\",\"token\":\"[SECRET-1]\",\"ip\":\"[IP-1]\"}}'"), js(out))
    whole = js(res)
    raw = js("$('#t-text').value")
    ok("рецепт: без имени не сохранить", js("$('[data-t=r-save]').disabled") is True and not book.exists())
    put("#r-name", "Разбор")
    click("[data-t=r-save]")
    ok("рецепт сохранен", wait("text('#toast') === 'Рецепт сохранен' && $('#r-pick').value === 'Разбор' && text('[data-t=r-save]') === 'Обновить'"), js("text('#toast')"))
    ok("рецепт: данных в файле нет", raw not in book.read_text() and "anna" not in book.read_text() and (book.stat().st_mode & 0o777) == 0o600)
    (home / "in.txt").write_text(raw)
    ran = cli("steps", "--recipe", "разбор", str(home / "in.txt"))
    ok("рецепт из окна работает в терминале так же", ran.stdout == json.dumps(whole, ensure_ascii=False, separators=(",", ":")) + "\n" if not isinstance(whole, str) else ran.stdout.rstrip("\n") == whole, ran.stdout + ran.stderr)

    seen = json.loads(cli("recipes", "show", "Разбор", "--json").stdout)["recipes"][0]["rev"]
    ok("терминал без версии рецепт не заменяет", cli("steps", "--step", "json sort", "--save", "Разбор", "--replace").returncode == 1 and "json sort" not in cli("recipes").stdout)
    ok("терминал правит рецепт", cli("steps", "--step", "json sort", "--save", "Разбор", "--replace", "--rev", seen).returncode == 0)
    ok("устаревшая команда терминала отклонена", cli("steps", "--step", "xml", "--save", "Разбор", "--replace", "--rev", seen).returncode == 1 and "json sort" in cli("recipes").stdout)
    click("[data-t=row-drop][data-i='2']")
    click("[data-t=r-save]")
    ok("устаревшая правка окна отклонена, шаги на экране целы", wait("text('#toast').includes('уже изменен')") and js("document.querySelectorAll('li.step').length") == 2 and "json sort" in cli("recipes").stdout, js("text('#toast')"))
    click("[data-t=r-save]")
    ok("занятое имя не перезаписывается", wait("text('#toast').includes('уже есть')") and "json sort" in cli("recipes").stdout, js("text('#toast')"))
    ok("терминал удалил и создал заново", cli("recipes", "rm", "Разбор", "-y").returncode == 0 and cli("steps", "--step", "xml", "--save", "Второй").returncode == 0)
    js("window.dispatchEvent(new Event('focus')) && 1")
    ok("окно увидело новый список", wait("[...$('#r-pick').options].map(o => o.value).join() === ',Второй'"), js("$('#r-pick').innerHTML"))
    pick("#r-pick", "Второй")
    ok("несохраненные шаги защищены вопросом", wait("text('.ask').includes('Открыть другой рецепт')"), js("text('#over')"))
    click(".ask [data-yes]")
    ok("рецепт из терминала открыт в окне", wait("document.querySelectorAll('li.step').length === 1 && $('[data-cell=tool]').value === 'xml' && $('#r-name').value === 'Второй'"), js("$('#t-rows').innerText"))
    click("[data-t=r-drop]")
    wait("text('.ask').includes('Удалить рецепт')")
    c.shot("steps-drop")
    c.key("Escape")
    ok("отказ оставляет рецепт", "Второй" in book.read_text())
    click("[data-t=r-drop]")
    wait("!!$('.ask [data-yes]')")
    click(".ask [data-yes]")
    ok("рецепт удален, шаги на экране", wait("text('#toast') === 'Рецепт удален'") and "Второй" not in book.read_text() and js("document.querySelectorAll('li.step').length") == 1, js("text('#toast')"))

    good = js("[...$('[data-cell=tool]').options].map(o => o.value)")
    refused = []
    for tool in good:
        pick("[data-cell=tool]", tool)
        put("#t-text", "[1]")
        wait("!text('#t-state').includes('Считаю')")
        time.sleep(.35)
        if js(f"/цепочк|настройка|не сказано/.test({out})"):
            refused.append(tool)
    ok("все действия окна приняты ядром", len(good) == 12 and not refused, str(refused))
    book.write_text("{")
    js("window.dispatchEvent(new Event('focus')) && 1")
    ok("битый файл назван", wait("text('#r-note').includes('не разобрать')"), js("text('#t-recipes')"))
    put("#r-name", "Новый")
    click("[data-t=r-save]")
    time.sleep(.3)
    ok("битый файл не перезаписан", book.read_text() == "{")
    book.unlink()
    click("[data-t=wipe]")
    click("[data-t=sample]")
    wait(f"{res}.includes('[SECRET-1]')")
    c.tool("window_control", action="set_size", width=980, height=560)
    time.sleep(.3)
    ok("цепочка: 980x560 без прокрутки вбок", js("document.documentElement.scrollWidth <= innerWidth && $('#t-rows').scrollWidth <= $('#t-rows').clientWidth && [...document.querySelectorAll('#t-cap > button')].every(b => b.getBoundingClientRect().right <= innerWidth)") is True)
    ok("цепочка: файл и рецепт названы по-разному", js("text('[data-t=save]').trim()") == "В файл" and js("text('[data-t=r-save]')") in ("Сохранить", "Обновить"))
    c.shot("steps-980")
    c.tool("window_control", action="set_size", width=1080, height=680)


def inventing(c, home, js, ok, wait, click, put, go, knob, out):
    """Генератор: поля, порядок, форматы, целый файл."""
    go("fake")
    ok("строки: пример сразу", wait(f"{out}.includes('\"id\": 10,')"), js(out))
    was = js("JSON.parse(text('.res'))[0]")
    c.shot("fake")
    c.shot("fake-light", light=True)
    click("[data-t=row-down][data-i='0']")
    ok("строки: поле переставлено, значения те же", wait("text('.res').includes('{\"name\"')") and js("document.activeElement.dataset.t + document.activeElement.dataset.i") == "row-down1" and js("JSON.parse(text('.res'))[0]") == was, js(out)[:200])
    click("[data-t=row-drop][data-i='2']")
    click("[data-t=row-add]")
    ok("строки: одно поле убрано, другое добавлено", wait("text('.res').includes('field6') && !text('.res').includes('email')"), js(out)[:300])
    put("li:last-child [data-cell=name]", "name")
    ok("строки: повтор имени назван", wait("text('.fault').includes('Поле 6: имя уже занято полем 1')"), js(out)[:300])
    put("li:last-child [data-cell=name]", "a,b:id")
    ok("строки: чужие знаки в имени не принимаются", wait("text('.fault').includes('Поле 6: в имени')"), js(out)[:300])
    put("li:last-child [data-cell=name]", "order")
    knob("format", "sql")
    ok("строки: INSERT", wait("text('.res').startsWith('INSERT INTO \"users\" (\"name\", \"id\"')"), js(out)[:300])
    (home / "save-to").write_text(str(home / "Saved"))
    knob("rows", "10000")
    ok("строки: на экране начало, и об этом сказано", wait(f"{out}.includes('На экране начало')", 5))
    click("[data-t=save]")
    ok("строки: в файле все", wait("text('#toast').startsWith('Сохранено')") and (home / "Saved/rows.sql").read_text().count("\n  (") == 10000)
    knob("rows", "10001")
    ok("строки: лишнее не урезается молча", wait("text('.fault').includes('от 1 до 10000')"), js(out)[:300])
    knob("rows", "10")
    c.tool("window_control", action="set_size", width=980, height=560)
    time.sleep(.3)
    ok("строки: 980x560 без прокрутки вбок", js("document.documentElement.scrollWidth <= innerWidth && $('#t-rows').scrollWidth <= $('#t-rows').clientWidth && [...document.querySelectorAll('#t-cap > button')].every(b => b.getBoundingClientRect().right <= innerWidth)") is True)
    c.shot("fake-980")
    c.tool("window_control", action="set_size", width=1080, height=680)


def photo(c, js, ok, wait, click, go, knob, out):
    """Снимок больше 20 Мп: формат по умолчанию, отказ с действиями и исходный размер. Рисуется на месте."""
    def give(name, kind, w, h):
        js(f"""(() => {{ const k = document.createElement('canvas'); k.width = {w}; k.height = {h};
            const g = k.getContext('2d'), s = g.createLinearGradient(0, 0, {w}, {h}); s.addColorStop(0, '#0a5'); s.addColorStop(1, '#e62');
            g.fillStyle = s; g.fillRect(0, 0, {w}, {h}); for (let i = 0; i < 400; i++) {{ g.fillStyle = `hsl(${{i}} 60% 50%)`; g.fillRect(i * 97 % {w}, i * 61 % {h}, 90, 90); }}
            k.toBlob(b => {{ const d = new DataTransfer(); d.items.add(new File([b], '{name}', {{type: '{kind}'}})); $('#t-file').files = d.files; $('#t-file').dispatchEvent(new Event('change', {{bubbles: true}})); k.width = 0; }}, '{kind}', .8); return 1; }})()""")
    fmt = "$('[data-knob=to]').value"
    go("image")
    give("team.png", "image/png", 600, 400)
    ok("PNG по умолчанию идет в WebP", wait(f"{out}.includes('600 x 400')", 5) and js(fmt) == "webp")
    give("team-1.jpg", "image/jpeg", 7733, 5158)
    ok("большой JPEG остается JPEG в исходном размере", wait(f"{out}.includes('7733 x 5158')", 12) and js(fmt) == "jpeg", js(out))
    print("   снимок 7733x5158:", js("text('#t-state')"))
    knob("to", "webp")
    ok("отказ WebP называет размер и предлагает действия", wait("document.querySelectorAll('.fault button').length === 2", 5) and "7733 x 5158" in js(out), js(out))
    c.shot("photo-large")
    click("[data-t=shrink]")
    ok("уменьшение сохраняет выбранный WebP", wait(f"{out}.includes('1920 x 1280')", 8) and js(fmt) == "webp", js(out))
    give("team-2.jpg", "image/jpeg", 900, 600)
    ok("выбранный руками формат остается у нового файла", wait(f"{out}.includes('900 x 600')", 5) and js(fmt) == "webp", js(out))
    give("team-1.jpg", "image/jpeg", 7733, 5158)
    wait(f"{out}.includes('1920 x 1280')", 12)
    js("($('[data-knob=side]').value = '', $('[data-knob=side]').dispatchEvent(new Event('input', {bubbles: true})), 1)")
    wait("document.querySelectorAll('.fault button').length === 2", 5)
    click("[data-t=jpeg]")
    ok("\"Оставить JPEG\" отдает исходный размер", wait(f"{out}.includes('7733 x 5158') && !$('.fault')", 12) and js(fmt) == "jpeg", js(out))


def corner(path):
    """Размер PNG и цвет первой точки: у нее соседей слева и сверху нет, поэтому фильтр строки ее не меняет."""
    data = path.read_bytes()
    assert data[:8] == b"\x89PNG\r\n\x1a\n", path.name
    w, h, body, at = *struct.unpack(">II", data[16:24]), b"", 8
    while at < len(data):
        n = struct.unpack(">I", data[at:at + 4])[0]
        if data[at + 4:at + 8] == b"IDAT":
            body += data[at + 8:at + 8 + n]
        at += n + 12
    return (w, h), tuple(zlib.decompressobj().decompress(body, 64)[1:4])


def seeing(c, home, js, ok, wait, click, go, knob, out):
    """Цветовое зрение: снимок 39,9 Мп виден сразу, полный файл готовится по кнопке и только для выбранного."""
    place = home / "Seen"
    place.mkdir()
    save_to, hold = home / "save-to", home / "save-hold"
    save_to.write_text(str(place))
    # Лишние запросы видны по счетчику, подготовку файла можно придержать.
    js("(window.asked = [], window.plain = window.fetch, window.fetch = (u, o) => { window.asked.push(u); return window.plain(u, o); }, 1)")
    asked = lambda: js("window.asked.filter(u => u.startsWith('/api/tool')).join()")

    def give(name, color, w=7733, h=5158, noise=False):
        fill = f"for (let y = 0; y < {h}; y += 500) {{ const d = g.createImageData({w}, 500), p = new Uint32Array(d.data.buffer); for (let i = 0; i < p.length; i++) p[i] = 0xff000000 | (Math.random() * 256 | 0) * 0x10101; g.putImageData(d, 0, y); }}" if noise else ""
        js(f"""(() => {{ const k = document.createElement('canvas'); k.width = {w}; k.height = {h}; const g = k.getContext('2d', {{willReadFrequently: true}});
            g.fillStyle = '{color}'; g.fillRect(0, 0, {w}, {h}); for (let i = 0; i < 400; i++) {{ g.fillStyle = `hsl(${{i}} 60% 50%)`; g.fillRect(200 + i * 97 % {w}, 200 + i * 61 % {h}, 90, 90); }} {fill}
            k.toBlob(b => {{ const d = new DataTransfer(); d.items.add(new File([b, '{MARK}'], '{name}', {{type: 'image/jpeg'}})); $('#t-file').files = d.files; window.photo = d.files[0]; window.given = performance.now(); $('#t-file').dispatchEvent(new Event('change', {{bubbles: true}})); k.width = 0; }}, 'image/jpeg', {.5 if noise else .8}); return 1; }})()""")

    shown = lambda size: wait(f"{out}.includes('Оригинал, {size}') && document.querySelectorAll('.gallery img').length === 5", 15)
    files = lambda: sorted(p.name for p in place.iterdir())
    near = lambda a, b: all(abs(x - y) <= 6 for x, y in zip(a, b))
    toast = lambda: js("text('#toast')")
    go("vision")
    give("red.jpg", "#ff0000")
    ok("зрение: снимок 7733x5158 показан во всех вариантах", shown("7733 x 5158"), js(out))
    print("   показ 7733x5158:", js("text('#t-state')"))
    c.shot("vision")
    c.shot("vision-light", light=True)
    js("(window.asked = [], 1)")
    click("[data-kind=gray]")
    js("($('[data-kind=tritan]').focus(), 1)")
    c.key("Enter")
    click("[data-kind=deutan]")
    ok("зрение: выбор варианта ничего не пересчитывает", js("$('.gallery .on').dataset.kind") == "deutan" and js("$('[data-knob=kind]').value") == "deutan" and asked() == "", asked())
    # Скрытое окно кадров не рисует: меряется клик вместе с раскладкой, без самой отрисовки.
    js("""(() => { const all = [...document.querySelectorAll('.gallery [data-kind]')], imgs = [...document.querySelectorAll('.gallery img')], spent = []; let kept = true;
        for (let i = 0; i < 20; i++) { const b = all[i % all.length]; b.focus(); const at = performance.now(); b.click(); b.getBoundingClientRect(); spent.push(performance.now() - at); kept &&= document.activeElement === b && b.classList.contains('on'); }
        window.picks = { kept, same: imgs.every((x, i) => x === document.querySelectorAll('.gallery img')[i]), most: Math.max(...spent).toFixed(1) }; return 1; })()""")
    ok("зрение: 20 переключений без пересоздания картинок, потери фокуса и запросов", js("window.picks.kept && window.picks.same") is True and asked() == "", str(js("JSON.stringify(window.picks)")) + asked())
    print("   20 переключений: клик с раскладкой до", js("window.picks.most"), "мс")
    click("[data-kind=deutan]")
    began = time.time()
    click("[data-t=save]")
    ok("зрение: выбранный вариант сохранен в полном размере", wait("text('#toast').includes('vision-deutan.png, 7733 x 5158')", 20), toast())
    print(f"   сохранение 7733x5158: {time.time() - began:.1f} с")
    size, first = corner(place / "vision-deutan.png")
    ok("зрение: в файле нужный вариант", size == (7733, 5158) and near(first, (163, 144, 0)), str((size, first)))
    ok("зрение: полный размер в страницу не приходил", asked() == "/api/tool/make", asked())

    hold.touch()
    click("[data-t=save]")
    wait("text('#t-state').includes('Готовлю')")
    time.sleep(2.5)
    click("[data-kind=gray]")
    hold.unlink()
    time.sleep(.6)
    ok("зрение: смена варианта отменяет сохранение даже при открытом выборе места", files() == ["vision-deutan.png"], str(files()))
    click("[data-t=save]")
    give("blue.jpg", "#0000ff", 7001, 5003)
    ok("зрение: показан второй снимок", shown("7001 x 5003"), js(out))
    time.sleep(1)
    ok("зрение: сохранение прежнего снимка отменено", files() == ["vision-deutan.png"], str(files()))
    click("[data-t=save]")
    ok("зрение: второй снимок сохраняется", wait("text('#toast').includes('vision-gray.png, 7001 x 5003')", 20), toast())
    size, first = corner(place / "vision-gray.png")
    ok("зрение: в файле второй снимок", size == (7001, 5003) and near(first, (76, 76, 76)), str((size, first)))
    js("(document.querySelector('[data-t=save]').click(), document.querySelector('[data-t=stop]').click(), 1)")
    time.sleep(2)
    ok("зрение: остановка сразу после нажатия", len(files()) == 2 and "Готовлю" not in js("text('#t-state')"), str(files()))
    save_to.unlink()
    click("[data-t=save]")
    ok("зрение: закрытый выбор места ничего не пишет", wait("!text('#t-state').includes('Готовлю')", 20) and len(files()) == 2)
    save_to.write_text(str(place))
    click("[data-t=save]")
    ok("зрение: после отказа можно повторить, прежний файл цел", wait("text('#toast').includes('vision-gray 2.png')", 20) and len(files()) == 3, toast())

    give("noise.jpg", "#888888", noise=True)
    ok("зрение: шумный снимок показан", shown("7733 x 5158"), js(out))
    click("[data-t=save]")
    ok("зрение: слишком большой PNG объяснен, варианты на месте", wait("text('.refused').includes('больше 32 МБ')", 20) and js("document.querySelectorAll('.gallery img').length") == 5 and js("$('.refused button').dataset.t") == "make-small", js(out))
    c.shot("vision-refused")
    c.tool("window_control", action="set_size", width=980, height=560)
    time.sleep(.3)
    ok("зрение: 980x560, все на месте", js("document.documentElement.scrollWidth <= innerWidth && [...document.querySelectorAll('#t-cap button, .refused button, .gallery button')].every(b => { const r = b.getBoundingClientRect(); return r.right <= innerWidth && r.height > 15; }) && $('.gallery').lastElementChild.getBoundingClientRect().bottom <= $('footer').getBoundingClientRect().top + 1") is True)
    c.shot("vision-980")
    c.tool("window_control", action="set_size", width=1080, height=680)
    js("(window.asked = [], (b => { const d = new DataTransfer(); d.items.add(window.photo); $('#t-file').files = d.files; $('#t-file').dispatchEvent(new Event('change', {bubbles: true})); b.click(); })($('[data-t=make-small]')), 1)")
    ok("зрение: другой снимок сразу убирает прежний отказ, старая кнопка ничего не сохраняет", js("!$('.refused')") is True and wait("text('#t-state').endsWith('мс')", 15) and "make" not in asked(), asked())
    click("[data-t=save]")
    wait("!!$('.refused')", 20)
    click("[data-t=make-small]")
    ok("зрение: уменьшение сохраняет сразу", wait("text('#toast').includes('1920 x 1280')", 20) and js("$('[data-knob=side]').value === '1920'") is True and not js("!!$('.refused')"), toast())
    click("[data-t=save]")
    click("[data-t=wipe]")
    was = files()
    time.sleep(2)
    ok("зрение: очистка отменяет сохранение и убирает снимок", files() == was and not js("!!$('.gallery')"), str(files()))
    js("(window.fetch = window.plain, 1)")
    save_to.unlink()


def privacy(c, home, js, ok, wait, click, put, go, knob, out, trap):
    before, runs = len(Canary.hits), c.view("JSON.stringify(v.runs ?? [])")
    evil = f'''# {MARK}
![pic]({trap}/md.png) [link]({trap}/link) <{trap}/auto>
<img src="{trap}/raw.png" onerror="fetch('{trap}/js')"><script>fetch('{trap}/script')</script>
<button data-run="cert example.invalid" data-act="quit" data-args="[]" id="evil">x</button>
<a data-go="ports" href="{trap}/a">y</a><style>@import "{trap}/style";</style>'''
    go("markdown")
    put("#t-text", evil)
    wait(f"text('.page').includes('{MARK}')")
    ok("превью без атрибутов, ссылок и картинок", js("[...document.querySelectorAll('.page *')].every(x => !x.attributes.length) && !$('.page img, .page a, .page script, .page button, .page style')") is True, js("$('.page')?.innerHTML"))
    js("([...document.querySelectorAll('.page, .page *')].forEach(x => x.click()), 1)")
    ok("нажатия внутри превью ничего не запускают", js("text('h1') === 'Markdown' && !$('#over').childElementCount") is True and c.view("JSON.stringify(v.runs ?? [])") == runs)
    ok("адрес ссылки виден текстом", js(f"text('.page').includes('{trap}/link')") is True)
    knob("show", "html")
    ok("Markdown показан разметкой HTML", wait("!$('.page') && text('.res').includes('<h1>')"), js(out))
    for tool, text, more in (
        ("xml", f'<!DOCTYPE a [<!ENTITY x SYSTEM "{trap}/dtd">]><?xml-stylesheet href="{trap}/xsl"?><a>{MARK}</a>', ""), ("xml", f'<!DOCTYPE a SYSTEM "{trap}/ext.dtd" [<!ENTITY x SYSTEM "{trap}/ent">]><a>&x;{MARK}</a>', ""),
        ("xsd", f'<a xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:noNamespaceSchemaLocation="{trap}/hint.xsd">{MARK}</a>', f'<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:include schemaLocation="{trap}/inc.xsd"/><xs:import namespace="u" schemaLocation="{trap}/imp.xsd"/><xs:element name="a"/></xs:schema>'),
        ("yaml", f'{{"$ref": "{trap}/ref", "m": "{MARK}"}}', ""), ("json", f'{{"$schema": "{trap}/schema", "m": "{MARK}"}}', ""), ("url", f"{trap}/open?m={MARK}", ""), ("html", f'<img src="{trap}/h.png">{MARK}', ""),
        ("table", f'[{{"a": "=WEBSERVICE(\\"{trap}/x\\")", "m": "{MARK}"}}]', ""), ("diff", f"<img src={trap}/d>{MARK}", "b"), ("lists", MARK, MARK), ("text", MARK, ""), ("escape", MARK, ""), ("base64", MARK, ""), ("gzip", MARK, ""),
        ("qr", f"{trap}/qr?{MARK}", ""), ("hash", MARK, ""), ("sql", f"select '{MARK}'", ""), ("regex", MARK, "M+"), ("redact", f"{trap}/r password={MARK}-1", ""), ("steps", MARK, ""), ("steps", base64.b64encode(json.dumps({"m": MARK, "u": trap}).encode()).decode(), ""), ("jsonpath", f'["{MARK}"]', "$[0]"), ("cert", MARK, ""), ("time", MARK, ""), ("cron", MARK, ""), ("number", MARK, ""),
        # Заголовок {"alg":"RS256","jku":".../jwks"}: ключ по ссылке из токена не берется.
        ("jwt", c.token({"alg": "RS256", "jku": f"{trap}/jwks", "x5u": f"{trap}/x5u"}, {"m": MARK}), "-----BEGIN PUBLIC KEY-----")):
        go(tool)
        if more:
            put("#t-more", more)
        put("#t-text", text)
        ok(f"{tool}: ответ есть и чужих узлов нет", wait(f"$('#t-out').childElementCount > 0 && !text('#t-state').includes('Считаю') && !$('#t-out img[src^=http], #t-out a, #t-out script')", 4), js("$('#t-out').innerHTML.slice(0, 300)"))
        time.sleep(.25)
    svg = f'<svg xmlns="http://www.w3.org/2000/svg"><image href="{trap}/svg"/></svg>'
    go("image")
    js(f"(d => (d.items.add(new File([{json.dumps(svg)}], 'a.png', {{type: 'image/png'}})), $('#t-file').files = d.files, $('#t-file').dispatchEvent(new Event('change', {{bubbles: true}})), 1))(new DataTransfer())")
    ok("SVG под видом картинки не принят", wait("text('.fault').includes('не картинка')"), js(out))
    time.sleep(.5)
    ok("ни одного обращения по адресам из данных", len(Canary.hits) == before, str(Canary.hits[before:]))
    ok("в адресах запросов данных нет", js(f"!performance.getEntriesByType('resource').some(e => decodeURIComponent(e.name).includes('{MARK}')) && !location.href.includes('{MARK}') && !JSON.stringify(history.state).includes('{MARK}')") is True)
    # Единственная запись - счетчик самого Wails.
    ok("в хранилищах страницы данных нет", c.tool("js_eval", js="return localStorage.length + Object.keys(sessionStorage).filter(k => !k.startsWith('__wails')).length + (await indexedDB.databases()).length + document.cookie.length") == 0
       and js(f"!JSON.stringify(sessionStorage).includes('{MARK}')") is True)
    ok("данные не ушли в общее состояние окна", c.view(f"!JSON.stringify(v).includes('{MARK}')") is True and c.view("JSON.stringify(v.runs ?? [])") == runs)
    js("window.tim.go('now')")
    js("window.tim.find()")
    ok("поиск данных не помнит", js(f"!document.body.innerHTML.includes('{MARK}')") is True)
    c.key("Escape")
    places = [home, c.HERE / "build/check.log"] + [pathlib.Path.home() / "Library" / d / n for d in ("WebKit", "Caches", "Saved Application State", "HTTPStorages", "Preferences") for n in ("tim-desktop-check", "dev.tim.desktop.check")]
    found = [str(f) for p in places if p.exists() for f in ([p] if p.is_file() else p.rglob("*")) if f.is_file() and not f.is_symlink() and os.access(f, os.R_OK) and MARK.encode() in f.read_bytes()]
    ok("в файлах, журнале и кэше WebKit данных нет", not found, str(found))
