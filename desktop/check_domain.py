"""Вкладка "Домен" карточки сайта: режимы, остановка, итог, карта и таблица. Ответы подставные, имена и адреса вымышлены."""
import base64, json, time


def run(c, home):
    js, view, ok, wait, click, key = c.js, c.view, c.ok, c.wait, c.click, c.key
    config, answers, target = home / ".config/tim/config.toml", home / "answers", home / "saved"
    answers.mkdir(exist_ok=True)
    target.mkdir(exist_ok=True)
    (home / "save-to").write_text(str(target))
    before, page, table = config.read_text(), b"<title>MARK-MAP</title>", b"PK\x03\x04MARK-TABLE\x00\xff"
    evil = "<img src=x onerror=\"document.title='взлом'\">"

    def reply(line, names=3, fail="", hold=False, files=True):
        rows = [[f"host{i}.client.invalid", {"text": "200", "level": "ok"}, f"192.0.2.{i % 250}", "Example Net", evil if i == 0 else "nginx"] for i in range(names)]
        blocks = [{"facts": [{"key": "NS", "value": "ns1.names.invalid", "level": "skip"}]}, {"heading": "Имена"},
                  {"table": {"columns": [{"title": t} for t in ("ИМЯ", "ОТВЕТ", "АДРЕС", "СЕТЬ", "ЧТО ТАМ")], "rows": rows}},
                  {"heading": "Что не так"}, {"findings": [{"area": "захват", "level": "bad", "text": "old.client.invalid можно захватить", "fix": "убрать CNAME"}]},
                  {"heading": "Откуда"}, {"note": f"имен {names}"}, {"next": [{"text": "карта и таблицы в браузере", "command": "tim domain client.invalid --map"}]}]
        body = {"fail": fail, "report": {"title": "client.invalid", "verdict": {"level": "bad", "text": "1 замечание"}, "blocks": blocks}}
        if files:
            body["files"] = [{"kind": k, "name": n, "data": base64.b64encode(d).decode()} for k, n, d in (("map", "domain-client.invalid.html", page), ("table", "domain-client.invalid.xlsx", table))]
        (answers / f"{line}.json").write_text(json.dumps(body))
        flag = answers / f"{line}.hold"
        flag.touch() if hold else flag.unlink(missing_ok=True)

    def size(width, height):
        c.tool("window_control", action="set_size", width=width, height=height)
        time.sleep(.3)

    def shot(name, light=False):
        js("($('#toast').classList.remove('on'), 1)")
        c.shot(name, light=light)

    def saved_as(suffix, data):
        end = time.time() + 5
        while time.time() < end:
            if any(f.read_bytes() == data for f in target.glob(f"*{suffix}")):
                return True
            time.sleep(.1)
        return False

    mode = lambda name: click(f"[name=domain-mode][value={name}]")
    ran = lambda line: view(f"v.runs?.filter(r => r.line === {json.dumps(line)}).length ?? 0")
    ended = lambda line: wait(f"(r => !!r && !r.busy)(v.runs?.find(r => r.line === {json.dumps(line)}))", 20, view)
    fits = lambda: js("document.documentElement.scrollWidth <= innerWidth && $('.o-body').scrollWidth <= $('.o-body').clientWidth && [...document.querySelectorAll('.once button')].every(b => b.getBoundingClientRect().right <= innerWidth + 1 && b.scrollWidth <= b.clientWidth + 1)")
    full, own, fast = "domain client.invalid", "domain client.invalid --own", "domain client.invalid --fast"

    config.write_text("sites = []\n")
    size(980, 560)
    for line in (full, own, fast):
        reply(line)
    count = view("v.runs?.length ?? 0")
    js("window.tim.go('sites')")
    wait("!!$('#once-name')")
    js("(e => { e.focus(); e.value = 'www.client.invalid'; e.dispatchEvent(new Event('input', {bubbles: true})); return 1 })($('#once-name'))")
    wait("!$('#once-go').disabled")
    js("window.tim.go('once', 'www.client.invalid')")
    click("#card-domain")
    ok("вкладка говорит, что покажет и что уйдет наружу", wait("text('.d-modes').includes('сторонние сервисы') && text('.d-modes').includes('домен не уходит') && text('#domain-go').includes('Разобрать client.invalid')"), js("text('.o-body')"))
    time.sleep(.4)
    ok("открытая вкладка ничего не запускает", view("v.runs?.length ?? 0") == count and js("text('.o-body').includes('Само ничего не начинается')"))
    ok("по умолчанию полный, выбор один", js("[...document.querySelectorAll('[name=domain-mode]:checked')].map(i => i.value).join()") == "full")
    ok("ничего не вылезает", fits())
    shot("domain-empty")

    # Только свои силы: идет, видно сколько, останавливается без итога.
    mode("own")
    reply(own, hold=True)
    click("#domain-go")
    ok("разбор идет, страница прежняя", wait("text('.o-body').includes('Разбираю client.invalid') && $('#card-domain').getAttribute('aria-selected') === 'true' && !!$('#domain-stop')"), js("text('#app')"))
    ok("запущен ровно выбранный режим", ran(own) == 1 and ran(full) == 0 and ran(fast) == 0)
    ok("режим на ходу не сменить", js("[...document.querySelectorAll('[name=domain-mode]')].every(i => i.disabled)"))
    shot("domain-busy")
    click("#domain-stop")
    ok("остановлен, итога нет", ended(own) and wait("text('.d-out').includes('Остановлено') && !$('[data-file]') && !$('.d-out .table')"), js("text('.d-out')"))

    reply(own, names=40)
    click("#domain-go")
    ok("итог на вкладке: имена, беда, источники", ended(own) and wait("document.querySelectorAll('.d-out .table > div').length === 41 && text('.d-out').includes('можно захватить') && text('.d-out').includes('Разбор своими силами, ') && text('.d-out h2').includes('1 замечание')"), js("text('.d-out')"))
    ok("чужой текст остался текстом", js("document.title !== 'взлом' && !$('.d-out img')"))
    ok("строка с командой карты не дублирует кнопки", js("!text('.d-out').includes('карта и таблицы в браузере')"))
    ok("беда стоит над именами", js("$('.d-out .finding').getBoundingClientRect().top < $('.d-out .table').getBoundingClientRect().top"))
    ok("имена видны целиком и в узком окне", js("[...document.querySelectorAll('.d-out .table > div > :first-child')].every(s => s.scrollWidth <= s.clientWidth)"))
    ok("итог помещается", fits(), js("[...document.querySelectorAll('.once button')].filter(b => b.scrollWidth > b.clientWidth + 1).map(b => b.innerText).join()"))
    shot("domain-done")
    shot("domain-done-light", light=True)

    runs = view("v.runs.length")
    click("[data-file=map][data-how=open]")
    ok("карта открыта из этого итога", wait("text('#toast').includes('Карта открыта')") and open((home / "browsed").read_text(), "rb").read() == page)
    click("[data-file=map][data-how=save]")
    ok("карта сохранена", saved_as(".html", page))
    click("[data-file=table]")
    ok("таблица сохранена без порчи", saved_as(".xlsx", table))
    ok("за файлами в сеть не ходили", view("v.runs.length") == runs)
    ok("сами файлы в страницу не попадают", js("1") == 1 and c.tool("js_eval", js=f"const r = await (await fetch('/api/run?' + new URLSearchParams({{line: {json.dumps(own)}}}))).json(); return r.files.join() === 'map,table' && !JSON.stringify(r).includes('MARK')") is True)

    # Повтор: прежний итог цел, пока идет новый и если его остановили.
    reply(own, names=5, hold=True)
    click("#domain-go")
    ok("идет повтор, прежний итог виден", wait("text('.o-body').includes('Ниже прежний итог') && document.querySelectorAll('.d-out .table > div').length === 41"), js("text('.o-body')"))
    click("#domain-stop")
    ok("остановка оставила прежний итог и файлы", ended(own) and wait("text('.d-out').includes('Остановлено') && document.querySelectorAll('.d-out .table > div').length === 41 && document.querySelectorAll('[data-file]').length === 3"), js("text('.d-out')"))

    # У каждого режима свой итог.
    mode("full")
    ok("у другого режима итога нет, о соседнем сказано", wait("!$('.d-out') && text('.o-body').includes('Уже есть: разбор своими силами')"), js("text('.o-body')"))
    reply(full, fail="не ответил за 15 мин")
    click("#domain-go")
    ok("отказ назван", ended(full) and wait("text('.d-out').includes('не ответил за 15 мин') && !$('[data-file]')"), js("text('.d-out')"))
    mode("own")
    ok("итог своих сил на месте", wait("document.querySelectorAll('.d-out .table > div').length === 41"))

    # Новый итог уже пришел, а на экране еще прежний: чужой файл под видом показанного не сохранится.
    reply(own, names=6)
    js("(window.realFetch = window.fetch, window.fetch = async (u, o) => { if (String(u).startsWith('/api/run?')) await new Promise(r => { window.letGo = r }); return realFetch(u, o); }, 1)")
    was = len(list(target.iterdir()))
    click("#domain-go")
    ended(own)
    wait("!!window.letGo")
    click("[data-file=table]")
    ok("файл не от показанного итога не сохранен", wait("text('#toast').includes('ришел новый итог')") and js("document.querySelectorAll('.d-out .table > div').length") == 41 and len(list(target.iterdir())) == was, js("text('#toast')"))
    js("(window.letGo(), window.fetch = window.realFetch, 1)")
    ok("новый итог показан и сохраняется", wait("document.querySelectorAll('.d-out .table > div').length === 7") and (click("[data-file=table]") or wait("text('#toast').startsWith('Сохранено')")) and len(list(target.iterdir())) == was + 1, js("text('#toast')"))

    # Уход с карточки разбор не гасит, итог ждет.
    mode("fast")
    reply(fast, names=7, hold=True)
    click("#domain-go")
    wait("!!$('#domain-stop')")
    js("window.tim.go('now')")
    reply(fast, names=7)
    ok("разбор дошел без карточки", ended(fast))
    js("window.tim.go('once', 'www.client.invalid')")
    wait("!!$('#card-domain')")
    click("#card-domain")
    ok("итог дождался", wait("document.querySelectorAll('.d-out .table > div').length === 8"), js("text('.o-body')"))

    # Страница самого разбора: те же файлы.
    js("window.tim.open(" + json.dumps(f"run:{own}") + ")")
    ok("на странице разбора те же кнопки", wait("document.querySelectorAll('.mod [data-file]').length === 3"), js("text('#app')"))
    ok("меняющая команда без вопроса не идет", c.tool("js_eval", js="await fetch('/api/do?' + new URLSearchParams([['what', 'run-here'], ['arg', 'sites add x.invalid']]), {method: 'POST'}); return 1") == 1 and (time.sleep(.5) or view("!v.runs.some(r => r.line.startsWith('sites'))")))

    # Свой сайт: сказано про порты.
    config.write_text('sites = ["shop.client.invalid"]\n')
    js("window.tim.go('once', 'api.client.invalid')")
    wait("!!$('#card-domain')")
    click("#card-domain")
    mode("full")
    ok("о проверке портов сказано и у соседнего имени своего сайта", wait("text('.o-body').includes('сам проверит порты')", 15), js("text('.o-body')"))
    size(1440, 900)
    mode("own")
    wait("!!$('.d-out .table')")
    ok("широкое окно", fits())
    shot("domain-wide")
    size(980, 560)
    config.write_text(before)
    js("window.tim.go('now')")
