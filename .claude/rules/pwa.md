---
paths:
  - "web/src/offline/**"
  - "web/src/sw.js"
  - "web/src/main.tsx"
  - "web/src/screens/{Locked,LockSetting,Notices}.tsx"
  - "web/src/components/{InstallNote,PendingList,TransactionDialog}.tsx"
  - "web/public/**"
  - "web/vite.config.ts"
---

# Installed app and offline

- The service worker only keeps the files of the app. Data never goes through it.
- The outbox takes only new entries. Sending again must not duplicate, lose or bring back anything, also with two tabs, a lost answer or a locked app (423). Any change there needs a test of that.
- Another person may sign in on the same browser: clear what belongs to the one who left.
- The worker deletes only its own caches. Ad blockers keep something there too.
- Ad blockers such as AdGuard take `<link rel="manifest">` out of the page. Without it Android installs a page with the bar of the browser, so the app puts it back.
- Chrome on Android offers the installation as soon as the page loads, unless it is already installed. It does not depend on time of use, and its menu does not tell if the app is installed.
- The name, the icon and the colours of the manifest are inside the installed package. Only Chrome updates them, in a day or more. In the dark mode the status bar uses the manifest and ignores the page.
- iOS only has notifications in the installed app, and may ask for a touch right before showing a system question.
