"""Входы SSH в окне: опрос без отключенного входа, точная правка и удаление. Конфиг и ssh подставные."""
import json
import time

CONFIG = """Host alpha
    User deploy
Host beta
    User deploy
Host gamma
    User deploy

# магазин
Host shop
    HostName shop.invalid
    User deploy

# старый вход
Host shop-root
    HostName shop.invalid
    User root # тут был секрет hunter2

Host key
    HostName key.invalid
    User deploy
    IdentityFile ~/.ssh/id_x
"""


def run(c, home):
    conf, log = home / ".ssh/config", home / "ssh.log"
    before = conf.read_text()

    def text(value):
        conf.write_text(value)

    def fill(field, value):
        c.js(f"($('#l-{field}').value = {json.dumps(value)}, $('#l-{field}').dispatchEvent(new Event('input', {{bubbles: true}})))")

    def names():
        return c.view("v.servers.map(s => s.name).join(' ')")

    c.key("Digit4", meta=True)
    text(CONFIG)
    c.ok("правка файла подхвачена, под root один сервер", c.wait("v.servers.map(s => s.name).join(' ') === 'alpha beta gamma key shop-root'", 10, c.view), names())
    c.js("window.tim.go('servers', 'shop-root')")
    c.ok("в карточке сервера видно оба входа", c.wait("text('aside').includes('Входы на этот сервер: 2')"), c.js("text('aside')"))
    c.shot("logins-server")
    c.click("aside [data-go=logins]")
    c.ok("переход к этому входу", c.wait("$('.row.on')?.dataset.row === 'shop-root' && $('h1').innerText === 'Входы SSH'"), c.js("text('header')"))
    c.ok("в меню остались Серверы", c.js("$('nav .on').dataset.go") == "servers")
    def side():
        return c.js("text('aside')")

    c.ok("роли нейтральны, без точек", c.js("!document.querySelector('.login .dot') && $('[data-row=shop-root]').innerText.includes('основной') && $('[data-row=shop]').innerText.includes('запасной')"), c.js("text('.scroll')"))
    c.ok("нет данных - так и сказано", "Нет данных о проверке" in side() and "уйдет из автоматических" not in side(), side())
    c.shot("logins-dark")
    c.shot("logins-light", light=True)

    c.js("window.tim.go('logins', 'shop')")
    c.ok("запасной: в проверках не участвует, назван основной", c.wait("text('aside').includes('этот вход не используется') && text('aside').includes('через shop-root')"), side())
    c.shot("logins-spare")
    c.js("window.tim.go('servers')")
    c.click("[data-refresh]")
    c.wait("v.servers.find(s => s.name === 'gamma').tried > 0 && v.servers.find(s => s.name === 'alpha').at > 0 && !v.servers.some(s => s.busy)", 25, c.view)
    c.js("window.tim.go('logins', 'alpha')")
    c.ok("успех с давностью и предупреждение до нажатия", c.wait("text('aside').includes('Ответил ') && text('aside').includes('уйдет из автоматических проверок') && !!$('[data-act=login-off]')"), side())
    c.shot("logins-answered")
    c.js("window.tim.go('logins', 'gamma')")
    c.ok("отказ с давностью, роль прежняя", c.wait("/Не ответил .*(назад|только что)/.test(text('aside')) && $('.row.on').innerText.includes('основной')"), side())
    c.ok("отзыв доступа не выдуман", not any(w in side().lower() for w in ("отозван", "отзыв")), side())
    c.shot("logins-failed")
    c.shot("logins-failed-light", light=True)
    c.js("window.tim.go('logins', 'shop-root')")
    c.wait("$('.row.on')?.dataset.row === 'shop-root'")
    asked = home / "ssh-g.log"
    asked.write_text("")
    c.click("aside [data-act=login-off]")
    c.ok("опрос перешел на второй вход", c.wait("v.servers.map(s => s.name).join(' ') === 'alpha beta gamma key shop'", 10, c.view), names())
    c.ok("карточка объясняет", c.wait("text('aside').includes('опрашивается через shop')"), c.js("text('aside')"))
    c.ok("файл не тронут", conf.read_text() == CONFIG)
    time.sleep(2.5)
    c.ok("переключение не запускало ssh -G", asked.read_text() == "", asked.read_text())
    log.write_text("")
    c.js("window.tim.go('servers', 'shop')")
    c.ok("о втором входе честно: еще не опрашивали", c.js("text('aside').includes('еще не опрашивали')"))
    c.click("[data-refresh]")
    c.ok("второй вход ответил", c.wait("v.servers.find(s => s.name === 'shop').at > 0 && !v.servers.some(s => s.busy)", 25, c.view))
    c.ok("к отключенному не заходили", "shop\n" in log.read_text() and "shop-root" not in log.read_text(), log.read_text())
    (home / "down-shop").touch()
    c.key("Escape")

    c.js("window.tim.go('logins', 'shop')")
    c.key("Escape")
    c.click("[data-login=edit]")
    c.ok("пока ничего не поменяли, записать нельзя", c.wait("$('#l-yes')?.disabled === true && $('.lines').hidden"))
    c.ok("курсор в адресе", c.js("document.activeElement.id") == "l-host")
    fill("host", "new.invalid")
    c.ok("разница видна до записи", c.wait("text('.lines').includes('+ 10') && text('.lines').includes('new.invalid') && !$('#l-yes').disabled"), c.js("text('.login-box')"))
    c.shot("logins-edit-light", light=True)
    fill("host", "x; rm -rf")
    c.ok("непохожее на адрес не пройдет", c.wait("$('#l-yes').disabled && $('#l-note').classList.contains('bad')"), c.js("text('#l-note')"))
    fill("host", "new.invalid")
    c.wait("!$('#l-yes').disabled")
    changed = CONFIG.replace("# магазин", "# МАГАЗИН")
    text(changed)
    c.click("#l-yes")
    c.ok("смена файла после показа останавливает запись", c.wait("text('#l-note').includes('изменился после показа') && !$('#l-yes').disabled"), c.js("text('.login-box')"))
    c.ok("чужая правка цела", conf.read_text() == changed)
    c.click("#l-yes")
    c.ok("записано", c.wait("text('.box').includes('изменена') && text('.box').includes('cp ')"), c.js("text('.box')"))
    c.shot("logins-done")
    c.ok("поменялось только значение", conf.read_text() == changed.replace("HostName shop.invalid", "HostName new.invalid", 1))
    c.key("Escape")
    c.ok("прежний ответ не выдан за новый вход", c.wait("v.servers.find(s => s.name === 'shop')?.at === 0", 10, c.view), str(c.view("v.servers.find(s => s.name === 'shop')")))

    c.js("window.tim.go('logins', 'key')")
    c.ok("сложная запись - руками", c.wait("text('aside').includes('IdentityFile') && !$('[data-login]')"), c.js("text('aside')"))
    c.shot("logins-hand")
    c.click("[data-act=login-open]")
    for _ in range(30):
        if (home / "open.log").exists():
            break
        time.sleep(.1)
    c.ok("редактор открыт с этим файлом", (home / "open.log").exists() and str(conf) in (home / "open.log").read_text())
    c.js("window.tim.go('logins', 'shop-root')")
    c.ok("секрет из комментария не вышел", "hunter2" not in json.dumps(c.view("v.logins")))
    c.js("window.tim.go('logins', 'alpha')")
    c.click("[data-login=drop]")
    c.ok("перед удалением видны строки", c.wait("text('.lines').includes('- 1  Host alpha') && !$('#l-yes').disabled"), c.js("text('.login-box')"))
    c.ok("случайный Enter отменяет", c.js("document.activeElement.hasAttribute('data-close')"))
    c.key("Escape")
    c.ok("отмена ничего не удалила", "Host alpha" in conf.read_text())
    c.js("window.tim.go('logins', 'shop')")
    c.click("[data-login=drop]")
    c.wait("!$('#l-yes').disabled")
    c.shot("logins-drop")
    c.click("#l-yes")
    c.ok("удалено, видно как вернуть", c.wait("text('.box').includes('удалена') && text('.box').includes('cp ')"))
    c.ok("комментарии соседей на месте", "# МАГАЗИН" in conf.read_text() and "# старый вход" in conf.read_text() and "Host shop\n" not in conf.read_text())
    c.key("Escape")
    c.ok("на сервер больше нет включенных входов", c.wait("v.servers.map(s => s.name).join(' ') === 'alpha beta gamma key'", 10, c.view), names())
    c.tool("window_control", action="set_size", width=980, height=560)
    time.sleep(.3)
    c.ok("980x560 без прокрутки вбок", c.js("document.documentElement.scrollWidth <= innerWidth") is True)
    c.shot("logins-980")

    marks = home / ".local/state/tim/ssh-off/off.json"
    good = marks.read_text()
    marks.write_text(good[:-1])
    c.js("window.tim.go('servers')")
    c.ok("битый список отключенных останавливает опрос", c.wait("v.servers.length === 0 && v.loginsError.includes('off.json')", 10, c.view), names())
    c.ok("в окне сказано почему", c.wait("text('main').includes('Опрос остановлен') && text('main').includes('не читается')"), c.js("text('main')"))
    log.write_text("")
    c.click("[data-refresh]")
    time.sleep(1)
    c.ok("ни к кому не заходили, список не затерт", log.read_text() == "" and marks.read_text() == good[:-1], log.read_text())
    c.shot("logins-broken")
    marks.write_text(good)

    text(before)
    (home / "down-shop").unlink()
    c.ok("все вернулось", c.wait("v.servers.length === 3", 10, c.view), names())
