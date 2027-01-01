"""Does what a person does at ORIGIN: first account or sign-in, then a reload. Prints what the page shows."""

import sys
import time

from selenium import webdriver
from selenium.webdriver.common.by import By

origin, label = sys.argv[1:3]
options = webdriver.ChromeOptions()
for argument in ("--headless=new", "--window-size=1280,900", "--lang=en", "--host-resolver-rules=MAP *.sslip.io 127.0.0.1"):
    options.add_argument(argument)
if origin.startswith("http:"):
    options.add_argument("--disable-features=HttpsUpgrades,HttpsFirstBalancedModeAutoEnable")
options.set_capability("acceptInsecureCerts", origin.startswith("https:"))
browser = webdriver.Chrome(options=options)


def see(step):
    time.sleep(5)
    browser.save_screenshot(f"/tmp/shots/{label}-{step}.png")
    text = " / ".join(browser.find_element(By.TAG_NAME, "body").text.split("\n"))[:260]
    print(f"RESULT {label}, {step}, at {browser.current_url}: {text}")


def fill(values, button):
    for name, value in values.items():
        box = browser.find_element(By.ID, name)
        if box.is_displayed() and box.get_attribute("value") != value:
            box.click()
            time.sleep(0.3)
            box.send_keys(value)
            if box.get_attribute("value") != value:
                raise SystemExit(f"{name} was not typed as asked")
    browser.find_element(By.ID, button).click()


try:
    browser.get(origin)
    see("opened")
    if browser.find_element(By.ID, "setup-form").is_displayed():
        fill({"setup-name": "Emma", "setup-email": "emma@example.test", "setup-login": "emma", "setup-code": "trial-pass-2027", "setup-code2": "trial-pass-2027"}, "setup-go")
        see("account created")
    browser.get(origin)
    see("opened again")
    status = browser.execute_async_script("const d=arguments[0];const h={'Content-Type':'application/json','X-Odea-Interface':'1'};"
        "fetch('/api/v3/ui/login',{method:'POST',headers:h,body:JSON.stringify({login:'emma',code:'trial-pass-2027'})}).then(async l=>d([l.status,(await fetch('/api/v3/ui/me',{headers:h})).status]))")
    print(f"RESULT {label}, sign-in then next request: {status}")
    browser.get(origin)
    see("after sign-in")
finally:
    browser.quit()
