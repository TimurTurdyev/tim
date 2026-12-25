"""Низ меню. Тема: меняется сразу во всех открытых окнах. Обновление: нет релиза, вышла новая, сбой, загрузка, перезапуск. Релиз и загрузка подставные."""
import json, time


def theme(c, home):
    c.js("fetch('/api/do?what=quick', {method: 'POST'}) && 1")
    c.wait("!!$('#t-paste')", 8, lambda e: c.js(e, "quick"))
    windows = ("main", "quick", "menu")
    look = lambda: [c.js("[matchMedia('(prefers-color-scheme: dark)').matches, getComputedStyle(document.body).backgroundColor].join(' ')", w) for w in windows]
    system = look()
    pressed = "[...document.querySelectorAll('nav .theme [aria-pressed=true]')].map(a => JSON.parse(a.dataset.args)).join()"
    for name, want in (("light", "false rgb(255, 255, 255)"), ("dark", "true rgb(32, 34, 39)")):
        c.click(f"nav .theme [data-args*={name}]")
        same = lambda: all(x == want for x in look())
        c.ok(f"тема {name} сразу во всех окнах", any(same() or time.sleep(.1) for _ in range(50)), str(look()))
        c.ok(f"выбрана {name}, и только она", c.wait(f"{pressed} === '{name}'"), c.js(pressed))
        c.ok(f"{name} запомнилась", f'"{name}"' in "".join(p.read_text() for p in (home / ".local/state/tim/window").glob("theme*")))
    c.click("nav .theme a")
    c.ok("вид вернулся к системному", any(look() == system or time.sleep(.1) for _ in range(50)), str(look()))


def run(c, home):
    theme(c, home)
    js, view, ok, wait, click = c.js, c.view, c.ok, c.wait, c.click
    release, hold, fail = home / "release.json", home / "release-hold", home / "release-fail"
    row = lambda: js("text('nav .ver')")
    fits = lambda: js("$('nav .ver').getBoundingClientRect().bottom <= innerHeight && $('nav .ver .cut').scrollWidth <= $('nav .ver .cut').clientWidth")

    ok("версия внизу меню", wait("text('nav .ver').includes('tim, v1.0.0')") and fits(), row())
    click("nav .ver")
    ok("релизов нет - так и сказано", wait("text('#toast').includes('Релизов еще нет')"), js("text('#toast')"))

    release.write_text(json.dumps({"tag_name": "v1.0.0"}))
    click("nav .ver")
    ok("новее нет", wait("text('#toast').includes('Новее этой версии нет')") and "v1.0.0" in row(), js("text('#toast')"))

    release.write_text(json.dumps({"tag_name": "v1.10.0"}))
    click("nav .ver")
    ok("вышла новая - появилась кнопка", wait("text('nav .ver.new').includes('Обновить до v1.10.0')") and fits(), row())
    ok("сказано, что обновится", "v1.0.0" in js("$('nav .ver').title") and "терминале" in js("$('nav .ver').title"))
    c.shot("update-new")
    c.shot("update-new-light", light=True)

    fail.write_text("нет прав менять ~/Applications")
    click("nav .ver")
    ok("сбой назван, прежняя версия работает", wait("text('#over').includes('нет прав менять') && text('#over').includes('прежняя')"), js("text('#over')"))
    c.key("Escape")
    ok("можно попробовать еще раз", wait("text('nav .ver.new').includes('Обновить до') && !$('#over').childElementCount"), row())
    fail.unlink()

    hold.touch()
    click("nav .ver")
    ok("виден ход загрузки", wait("text('nav .ver').includes('Скачиваю 45%')") and not (home / "installed").exists(), row())
    ok("во время загрузки нажать нечего", js("!$('nav .ver').dataset.act") is True)
    c.shot("update-load")
    hold.unlink()
    ok("после установки предлагает перезапуск", wait("text('nav .ver.new').includes('Перезапустить')") and (home / "installed").read_text() == "v1.10.0", row())
    ok("до перезапуска окно прежнее", view("v.update.version") == "v1.0.0")
    c.shot("update-done")
    js("setTimeout(() => $('nav .ver').click(), 200) && 1")  # окно выходит: ответить на сам щелчок оно не успеет
    c.window.wait(10)
    ok("окно вышло и просит открыть новое", (home / "reopened").exists() and (home / "reopened").read_text() == f"{home}/Applications/tim.app")
    return True
