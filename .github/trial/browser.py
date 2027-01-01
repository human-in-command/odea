"""Signs in to Odea from a real browser at ORIGIN, then asks who is signed in."""

import json
import sys

from selenium import webdriver

origin, label = sys.argv[1:3]
CALL = """
const done = arguments[arguments.length - 1];
(async () => {
  const headers = {'Content-Type': 'application/json', 'X-Odea-Interface': '1'};
  const login = await fetch('/api/v3/ui/login', {method: 'POST', headers, body: JSON.stringify({login: 'emma', code: 'trial-pass-2027'})});
  const me = await fetch('/api/v3/ui/me', {headers});
  done({login: login.status, signed_in: me.status === 200, me: me.status, secure_context: window.isSecureContext,
        clipboard: !!navigator.clipboard, service_worker: 'serviceWorker' in navigator, notifications: 'Notification' in window && window.isSecureContext});
})().catch(e => done({error: String(e)}));
"""
for name in ("chrome", "firefox"):
    options = webdriver.ChromeOptions() if name == "chrome" else webdriver.FirefoxOptions()
    options.add_argument("--headless=new" if name == "chrome" else "-headless")
    browser = webdriver.Chrome(options=options) if name == "chrome" else webdriver.Firefox(options=options)
    try:
        browser.get(origin)
        answer = browser.execute_async_script(CALL)
        print("RESULT", name, label, json.dumps(answer))
    finally:
        browser.quit()
