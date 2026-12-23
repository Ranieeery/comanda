---
name: diagnose-phone
description: Find out why Comanda misbehaves on a real Android phone, through the USB cable. Use when a problem only happens on the phone, such as installing, notifications, the lock, offline or a colour of the system.
---

# Diagnose on the phone

Ask for the cable early. Guessing costs the person more than turning on USB debugging.

1. Ask the person to turn on USB debugging and accept the computer. Say what will be looked at: only the tab of Comanda and its package. Do not read other tabs, take screenshots or change anything without asking.
2. `adb devices`, then `adb forward tcp:9333 localabstract:chrome_devtools_remote`. `http://localhost:9333/json` lists the tabs: use only the one of Comanda.
3. Through the DevTools protocol, ask:
   - `Page.getAppManifest` and `Page.getInstallabilityErrors`
   - `document.head.innerHTML`, compared with what `curl` gets from the server. A difference means that something in between changes the page, such as an ad blocker.
   - `caches.keys()`, the state of the service worker and the permissions
4. For the installed app, find its package:
   `adb shell cmd package query-activities --brief --user 0 -a android.intent.action.VIEW -c android.intent.category.BROWSABLE -d <address>`
   The metadata of the APK has `displayMode`, `startUrl` and `webManifestUrl`. An empty manifest address or `minimal-ui` means that Chrome did not see an app.
5. When the reason is in Chrome, read its source before stating a rule. What articles say about installation is often old.
6. Never print values or descriptions of what the person recorded.
7. At the end, `adb forward --remove tcp:9333`, and tell the person that USB debugging can be turned off.
