#!/usr/bin/env python3
"""Native SQLite and synthetic managed/external location reports on an isolated panel."""
from playwright.sync_api import expect

from isolated_next import run


def exercise(lab):
    page = lab.page
    info = lab.call("database/health")
    assert info["driver"] == "sqlite" and info["db_path"] == str(lab.root / "controller/controller.db")
    assert not info.get("data_volume") and not info.get("db_volume")
    box = lab.loc("#database-health")
    content = box.locator(".details").first
    help_box = box.locator("#database-storage")
    command = box.locator("#database-mounts")
    panel_volume = "hopaxis-panel-data"

    def load(response=None):
        if response:
            page.route(lab.api + "database/health", lambda r: r.fulfill(json=response), times=1)
            page.reload(wait_until="networkidle")
        else:
            page.goto(lab.origin + "/admin#database", wait_until="networkidle")
        expect(help_box).to_be_visible()
        help_box.locator("summary").click()
        for secret in ("data_dir", "db_path", "profile", "data_volume", "db_volume"):
            value = (response or info).get(secret)
            if value and value != "sqlite":
                assert value not in box.locator("#database-support").input_value()

    def language(code):
        page.evaluate("async code => (await import('/assets/i18n.js')).setLanguage(code)", code)
        expect(lab.loc("html")).to_have_attribute("lang", code)

    load()
    expect(content).to_contain_text(info["db_path"])
    expect(command).to_have_count(0)
    language("en")
    expect(content).to_contain_text("Primary file")
    expect(help_box).to_contain_text("How to locate your data")
    language("zh-CN")
    expect(content).to_contain_text("主库文件")
    panel = dict(info, data_dir="/data/installations/synthetic", data_volume=panel_volume)
    panel.pop("db_path")
    copied = panel["data_dir"] + "/controller.db"
    load(dict(panel, db_path=copied))
    expect(content).to_contain_text(copied)
    expect(command).to_have_value("docker volume inspect --format '{{.Name}} {{.Mountpoint}}' " + panel_volume)
    for driver, container_path in (("mysql", "/var/lib/mysql"), ("postgres", "/var/lib/postgresql/data")):
        volume = "hopaxis-panel-" + driver
        load(dict(panel, driver=driver, profile="web:hopaxis_managed." + driver,
                  db_path=container_path, db_volume=volume))
        expect(content).to_contain_text(volume)
        expect(content).to_contain_text(container_path)
        expect(content).to_contain_text(panel_volume)
        expect(command).to_have_value("docker volume inspect --format '{{.Name}} {{.Mountpoint}}' "
                                      + volume + " " + panel_volume)
        expect(content).not_to_contain_text("controller.db")
        language("en")
        expect(content).to_contain_text("Path in database container")
        language("zh-CN")
        load(dict(panel, driver=driver, profile="web:example." + driver))
        expect(content.locator("dt", has_text="数据位置").locator("..")).to_contain_text("自备数据库服务器")
        expect(content.locator("dt", has_text="面板数据卷").locator("..")).to_contain_text(panel_volume)
        expect(command).to_have_value("docker volume inspect --format '{{.Name}} {{.Mountpoint}}' " + panel_volume)
        language("en")
        expect(content).to_contain_text("Your database server")
        expect(content).to_contain_text("web:example." + driver)
        language("zh-CN")
    # Never echo untrusted API strings into copyable commands.
    load(dict(panel, driver="mysql", data_volume="not-a-volume; touch BAD", profile="web:example.mysql"))
    expect(command).to_have_count(0)
    page.set_viewport_size({"width": 320, "height": 690})
    assert page.evaluate("document.documentElement.scrollWidth<=innerWidth + 1")
    lab.evidence("storage-locations", dict(native=True, reinstalled=True, managed=True, external=True))


if __name__ == "__main__":
    run(exercise)
