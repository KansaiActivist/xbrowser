const api = globalThis.browser || globalThis.chrome;
const target = new URLSearchParams(location.search).get('u') || '';
const valid = /^xbrowser:\/\/(share|open)\?[\w%.~!*'();:@&=+$,\/?#\[\]-]*$/.test(target) && target.length < 8000;

const ja = (navigator.language || '').startsWith('ja');
if (!ja) {
  document.documentElement.lang = 'en';
  document.getElementById('title').textContent = 'Opening in XBrowser';
  document.getElementById('msg').textContent = 'If a browser dialog asks to open XBrowser, press "Open". This tab closes by itself once you come back. If nothing happens, press the button below. If it still does not open, turn on "Accept shares" in XBrowser settings and check "XBrowser location".';
  document.getElementById('open').textContent = 'Open in XBrowser';
  document.getElementById('close').textContent = 'Close';
}

const stay = document.getElementById('stay');
if (valid && target.startsWith('xbrowser://open?')) {
  const original = new URLSearchParams(target.slice(target.indexOf('?') + 1)).get('url') || '';
  if (/^https:\/\/((www|mobile)\.)?(x|twitter)\.com(\/|$)/.test(original)) {
    stay.hidden = false;
    stay.textContent = ja ? 'ブラウザーで開く' : 'Open in browser';
    stay.addEventListener('click', async () => {
      await api.runtime.sendMessage({ type: 'bypass' });
      location.replace(original);
    });
  }
}

let launched = false;
let closing = false;

async function closeSelf() {
  if (closing) return;
  closing = true;
  try {
    const tab = await api.tabs.getCurrent();
    await api.tabs.remove(tab.id);
  } catch (e) {
    window.close();
  }
}

let blurredAfterLaunch = false;

function launch() {
  if (!valid) return;
  launched = true;
  blurredAfterLaunch = false;
  location.href = target;
}

window.addEventListener('blur', () => {
  if (launched) blurredAfterLaunch = true;
});

function returnedToPage() {
  if (launched && blurredAfterLaunch && !document.hidden) setTimeout(closeSelf, 1500);
}

window.addEventListener('focus', returnedToPage);
document.addEventListener('visibilitychange', returnedToPage);

document.getElementById('open').addEventListener('click', launch);
document.getElementById('close').addEventListener('click', closeSelf);

if (valid) setTimeout(launch, 100);
