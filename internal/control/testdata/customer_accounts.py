"""Run only under TestCustomerBrowser with the isolated controller and in-memory mail sink."""
import base64
import json
import os
import sys
from pathlib import Path
from urllib.parse import urlparse
from playwright.sync_api import sync_playwright, expect

engine, origin, admin_cookie, user_cookie, account, invite, handoff = json.load(sys.stdin)
assert urlparse(origin).hostname in ("127.0.0.1", "::1")
errors = []


def page_for(admin, width, route):
    ctx = browser.new_context(ignore_https_errors=True, service_workers="block", locale="zh-CN",
                              reduced_motion="reduce", viewport={"width": width, "height": 860})
    ctx.route("**/*", lambda r: r.continue_() if r.request.url.startswith(origin + "/") else r.abort())
    ctx.add_cookies([dict(name="__Host-hopaxis" if admin else "__Host-hopaxis-user",
                          value=admin_cookie if admin else user_cookie, url=origin + "/",
                          secure=True, httpOnly=True, sameSite="Strict")])
    page = ctx.new_page()
    page.set_default_timeout(6500)
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.goto(origin + route, wait_until="networkidle")
    return page


def click(page, name):
    expect(page.locator("body.busy")).to_have_count(0)
    page.locator(f'[data-do="{name}"]').first.click()


def save(page):
    expect(page.locator("body.busy")).to_have_count(0)
    page.locator("#sheet [type=submit]").click()


def check_width(page, name):
    if os.getenv("TMPDIR"):
        page.screenshot(path=str(Path(os.environ["TMPDIR"]) / (engine + "-" + name + ".png")))
    assert page.evaluate("document.documentElement.scrollWidth<=innerWidth+1"), name


def choose_two(page, selector):
    box = page.locator(selector)
    first = box.locator("[data-results] input[data-customer]").first
    first.check()
    expect(box.locator("[data-count]")).to_have_text("已选 1")
    box.locator("[data-directory=next]").click()
    expect(box.locator("[data-directory-status]")).to_contain_text("第 2 /")
    first.check()
    expect(box.locator("[data-count]")).to_have_text("已选 2")
    box.locator("[data-directory=prev]").click()
    expect(box.locator("[data-directory-status]")).to_contain_text("第 1 /")
    expect(first).to_be_checked()
    box.locator("[data-directory=chosen]").click()
    expect(box.locator("[data-unpick]")).to_have_count(2)
    box.locator("[data-directory=chosen]").click()


with sync_playwright() as pw:
    driver = getattr(pw, engine)
    opts = {} if engine != "chromium" or Path(driver.executable_path).exists() else {"channel": "chrome"}
    browser = driver.launch(headless=True, **opts)
    try:
        user = page_for(False, 360, "/portal")
        click(user, "customer-profile")
        form = user.locator("#sheet")
        account_id = form.locator("#customer-account-id")
        expect(account_id).to_have_value(account)
        expect(account_id).to_have_accessible_name("账户 ID")
        expect(account_id).not_to_be_editable()
        expect(form).to_contain_text("更换登录邮箱后，账户 ID 保持不变")
        form.locator("[name=name]").fill("合成演示")
        # Keep the host clipboard untouched and check that copying preserves the draft.
        user.evaluate("""() => {
            Object.defineProperty(navigator, 'clipboard', {
                configurable: true, value: {writeText: async text => { window.copiedAccount = text }}
            })
        }""")
        copy = form.locator("[data-do=copy][data-id=customer-account-id]")
        copy.click()
        expect(copy).to_contain_text("已复制")
        assert user.evaluate("window.copiedAccount") == account
        expect(form.locator("[name=name]")).to_have_value("合成演示")
        assert form.locator(".sheet-body").evaluate("el => el.scrollWidth <= el.clientWidth + 1")
        form.locator("[name=note]").fill("演示备注")
        form.locator("[name=avatar]").select_option("upload")
        pixels = user.evaluate("""() => {const c=document.createElement('canvas');c.width=8;c.height=8;
            c.getContext('2d').fillRect(0,0,8,8);return c.toDataURL().split(',')[1]}""")
        form.locator("[name=file]").set_input_files(dict(name="synthetic.png", mimeType="image/png", buffer=base64.b64decode(pixels)))
        save(user)
        expect(user.locator(".portal-identity")).to_contain_text("合成演示")
        expect(user.locator(".portal-identity canvas")).to_be_visible()
        check_width(user, "profile")
        click(user, "access-email")
        verify = form.locator("[name=account]")
        expect(verify).to_be_visible()
        expect(verify).not_to_be_editable()
        expect(verify).to_have_accessible_name("账户 ID")
        expect(verify).to_have_value(account)
        form.locator("[name=email]").fill("changed@example.test")
        form.locator("[data-do=copy][data-id=verify-account-id]").click()
        expect(form.locator("[name=email]")).to_have_value("changed@example.test")
        assert verify.evaluate("el => new FormData(el.form).getAll('account')") == [account]
        expect(form).to_contain_text("账户 ID、余额、订单、订阅和线路保持不变")
        expect(form).to_contain_text("重新保存已订阅的邮件提醒")
        click(user, "close")
        admin = page_for(True, 1280, "/admin#commerce")
        choose_two(admin, "#customer-directory")
        search = admin.locator("#customer-directory [data-directory-query]")
        search.fill("演示备注")
        expect(admin.locator("#customer-directory [data-directory-status]")).to_contain_text("1 个匹配")
        expect(admin.locator("#customer-directory [data-count]")).to_have_text("已选 2")
        search.fill(account)
        expect(admin.locator("#customer-directory [data-results] bdi[dir=ltr]")).to_have_text(account)
        expect(admin.locator("#customer-directory [data-results]")).to_contain_text("primary@example.test")
        check_width(admin, "directory")
        click(admin, "biz-account")
        expect(admin.locator("#managed-account-id")).to_have_value(account)
        expect(admin.locator("#managed-account-id")).not_to_be_editable()
        click(admin, "customer-edit")
        form = admin.locator("#sheet")
        expect(form.locator("#customer-account-id")).to_have_value(account)
        expect(form.locator("[name=name]")).to_have_value("合成演示")
        form.locator("[name=limit]").fill("0")
        save(admin)
        expect(form).to_be_hidden()
        click(user, "customer-profile")
        expect(user.locator("#sheet")).to_contain_text("上传已关闭")
        click(admin, "biz-account")
        click(admin, "customer-mail")
        form.locator("[name=title]").fill("合成邮件")
        form.locator("[name=text]").fill("仅测试收件箱")
        save(admin)
        expect(form).to_contain_text("primary@example.test")
        save(admin)
        expect(form).to_be_hidden()
        click(admin, "biz-account")
        click(admin, "biz-reset")
        expect(form.locator("[name=new_password]")).to_be_visible()
        expect(form.locator("[name=password]")).to_be_visible()
        expect(form.locator("[name=otp]")).to_be_visible()
        click(admin, "back")
        click(admin, "customer-manage")
        expect(form).to_contain_text("关联管理员")
        form.locator("[data-id=promote]").click()
        expect(form.locator("[name=username]")).to_be_visible()
        check_width(admin, "promote")
        form.locator("[name=username]").fill("synthetic-staff")
        form.locator("[name=password]").fill("testing-credential-2026")
        form.locator("[name=reason]").fill("本机合成授权")
        form.locator("[name=confirm]").check()
        save(admin)
        expect(form).to_contain_text("已创建独立子管理员")
        click(admin, "close")
        click(admin, "biz-account")
        click(admin, "customer-manage")
        expect(form).to_contain_text("synthetic-staff")
        form.locator("[data-id=demote]").click()
        form.locator("[name=password]").fill("testing-credential-2026")
        form.locator("[name=reason]").fill("本机合成撤权")
        form.locator("[name=confirm]").check()
        save(admin)
        expect(form).to_be_hidden()
        admin.goto(origin + "/admin#bulletins", wait_until="networkidle")
        click(admin, "bulletin-create")
        choose_two(admin, "#bulletin-targets")
        assert form.locator("[name=accounts]:checked").count() == 2
        check_width(admin, "recipients")
        click(admin, "close")
        admin.goto(origin + "/admin#commerce", wait_until="networkidle")
        admin.locator("[data-do=biz-section][data-id=billing]").click()
        click(admin, "statement-open")
        form.locator("summary").filter(has_text="更换客户").click()
        form.locator("[data-directory-query]").fill("合成演示")
        form.locator("button[data-customer]").click()
        expect(form.locator("select[name=account]")).to_have_value(account)
        click(admin, "close")
        admin.goto(origin + "/admin#account-limits", wait_until="networkidle")
        limits = admin.locator("#account-limit-overview")
        limits.locator("summary").filter(has_text="按显示名").click()
        limits.locator("[data-directory-query]").fill("演示备注")
        limits.locator("button[data-customer]").click()
        expect(limits.locator("[name=account_search]")).to_have_value(account)
        expect(limits.locator("#account-limit-rows")).to_contain_text("primary@example.test")
        admin.goto(origin + "/admin#selfservice", wait_until="networkidle")
        services = admin.locator("#self-admin")
        services.locator("summary").filter(has_text="更换客户").click()
        services.locator("[data-directory-query]").fill("page02@")
        expect(services.locator("[data-directory-status]")).to_contain_text("1 个匹配")
        services.locator("button[data-customer]").click()
        expect(services.locator("select[name=self-account] option:checked")).to_contain_text("page02@example.test")
        signup = browser.new_context(ignore_https_errors=True, service_workers="block", locale="zh-CN")
        signup.route("**/*", lambda r: r.continue_() if r.request.url.startswith(origin + "/") else r.abort())
        join = signup.new_page()
        join.set_default_timeout(7000)
        join.on("pageerror", lambda e: errors.append(str(e)))
        join.goto(origin + "/portal#invite=" + invite, wait_until="networkidle")
        expect(join.locator("[data-do=google-signup]")).to_be_visible()
        signup.add_cookies([dict(name="__Host-hopaxis-oidc", value=handoff, url=origin + "/",
                                 secure=True, httpOnly=True, sameSite="Lax")])
        join.goto(origin + "/portal#auth-confirm")
        join.reload(wait_until="networkidle")
        expect(join.locator("#sheet")).to_contain_text("new-oidc@example.test")
        expect(join.locator("#sheet [name=invite]")).to_have_value(invite)
        join.locator("#sheet [name=password]").fill("synthetic-local-password")
        save(join)
        expect(join.locator(".portal-identity")).to_contain_text("new-oidc@example.test")
        assert join.evaluate("localStorage.getItem('hopaxis.portal.invitation.v1')") is None
        assert not errors, errors
        print(engine, "portal profile and upload, quota, isolated mail, reset review, promotion and demotion, directory, recipients, billing, account limits, self-service and Google signup handoff passed")
    finally:
        browser.close()
