"""Окно tim в нескольких местах Mac. Список копий и уборка подставные: настоящих программ и Корзины проверка не касается."""
import json


def run(c, home):
    js, view, ok, wait, click = c.js, c.view, c.ok, c.wait, c.click
    own, second, loaded = home / "Applications/tim.app", home / "Applications/tim 2.app", home / "Downloads/tim-mac/tim.app"

    def put(*copies):
        for path, version, _ in copies:
            (path / "Contents").mkdir(parents=True, exist_ok=True)
            (path / "Contents/Info.plist").write_text(f"<key>CFBundleIdentifier</key><string>dev.tim.desktop</string><key>CFBundleShortVersionString</key><string>{version}</string>")
        (home / "copies.json").write_text(json.dumps([{"Path": str(p), "Version": v, "Window": True, "Home": p.parent.name == "Applications", **more} for p, v, more in copies]))
        look()

    look = lambda: js("fetch('/api/do?what=now', {method: 'POST'}) && 1")
    row, card = "[data-row='mac:copies']", lambda: js("text('aside')")
    has = "(v.troubles ?? []).some(t => t.id === 'mac:copies')"

    put((own, "v1.0.0", {"PID": 7}))
    ok("окно одно - беды нет", wait("v.machine.at > 0", 10, view) and view(has) is False)

    put((own, "v1.0.0", {"PID": 7}), (second, "v0.9.0", {"Blocked": True}), (loaded, "", {}))
    ok("три копии - беда в замечаниях", wait(has, 10, view) and view("v.troubles.find(t => t.id === 'mac:copies').group") == 1)
    click(row)
    ok("сказано, что останется и что уйдет", wait("text('aside').includes('Останется tim v1.0.0 в Программах') && text('aside').includes('в Корзину: 2 копии')"), card())
    ok("копии названы местом, версией и бедой", all(x in card() for x in ("Загрузки/tim-mac", "macOS может его не открыть", "открыто сейчас", "v0.9.0", "~/Applications/tim 2.app")), card())
    ok("своя остается - перезапуска не обещает", "заново" not in card())
    c.shot("copies")
    c.shot("copies-light", light=True)

    click("aside [data-act=mute]")
    ok("скрыта", wait("v.troubles.find(t => t.id === 'mac:copies').group === 2", 10, view))
    look()
    ok("и остается скрытой", wait(f"v.machine.at > {view('v.machine.at')}", 10, view) and view("v.troubles.find(t => t.id === 'mac:copies').group") == 2)
    put((own, "v1.0.0", {"PID": 7}), (second, "v0.9.0", {}), (loaded, "", {}), (home / "Desktop/tim.app", "v0.8.0", {}))
    ok("появилась новая копия - вернулась", wait("v.troubles.find(t => t.id === 'mac:copies').group === 1", 10, view))

    (home / "tidy-fail").write_text("~/Applications/tim 2.app не убрать, сделай это в Finder")
    click(row)
    click("aside [data-act=keep-one]")
    ok("отказ Корзины виден целиком", wait("text('#over').includes('сделай это в Finder')"), js("text('#over')"))
    c.key("Escape")
    (home / "tidy-fail").unlink()

    (home / "release.json").write_text(json.dumps({"tag_name": "v1.1.0"}))
    (home / "release-hold").touch()
    click("nav .ver")
    wait("!!$('nav .ver.new')")
    click("nav .ver")
    wait("text('nav .ver').includes('Скачиваю')")
    click("aside [data-act=keep-one]")
    ok("во время обновления папки не трогает", wait("text('#toast').includes('Сначала закончится обновление')") and second.exists(), js("text('#toast')"))
    (home / "release-hold").unlink()
    wait("text('nav .ver.new').includes('Перезапустить')")

    click("aside [data-act=keep-one]")
    ok("осталась одна, беда ушла, окно работает", wait(f"!{has}", 10, view) and own.exists() and not second.exists() and not loaded.exists(), str(view("v.troubles")))
    ok("так и сказано", wait("text('#toast').includes('Осталось одно окно tim')"), js("text('#toast')"))

    put((own, "v1.0.0", {"PID": 7}), (second, "v2.0.0", {}))
    ok("остается не эта - обещает перезапуск", wait(has, 10, view) and wait(f"!!$(\"{row}\")"))
    click(row)
    ok("и называет ее", wait("text('aside').includes('v2.0.0') && text('aside').includes('заново')"), card())
    js("setTimeout(() => $('aside [data-act=keep-one]').click(), 200) && 1")  # окно выходит: ответить на сам щелчок оно не успеет
    c.window.wait(10)
    ok("окно вышло и просит открыть оставшееся", (home / "reopened").exists() and (home / "reopened").read_text() == str(own), str(list(home.glob("reopened"))))
    return True
