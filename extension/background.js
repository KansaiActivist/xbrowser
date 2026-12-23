const api = globalThis.browser || globalThis.chrome;

const HOSTS = new Set(['x.com', 'www.x.com', 'twitter.com', 'www.twitter.com', 'mobile.twitter.com']);
const PATHS = new Set(['/intent/post', '/intent/tweet', '/share']);
const PARAMS = ['text', 'url', 'hashtags', 'via', 'related', 'in_reply_to'];
const KEEP_IN_BROWSER = /^\/(i\/(oauth|flow|api)|oauth|account|login|logout|signup|intent|share)(\/|2|$)/i;

function parseX(raw) {
  let u;
  try {
    u = new URL(raw);
  } catch (e) {
    return null;
  }
  return u.protocol === 'https:' && HOSTS.has(u.hostname) ? u : null;
}

function shareTarget(raw) {
  const u = parseX(raw);
  if (!u || !PATHS.has(u.pathname.replace(/\/+$/, ''))) return null;
  const q = new URLSearchParams();
  PARAMS.forEach((k) => {
    const v = u.searchParams.get(k);
    if (v) q.set(k, v);
  });
  return 'xbrowser://share?' + q.toString();
}

function openTarget(raw) {
  const u = parseX(raw);
  if (!u || KEEP_IN_BROWSER.test(u.pathname) || u.href.length > 2000) return null;
  return 'xbrowser://open?url=' + encodeURIComponent(u.href);
}

async function isBypassed(tabId) {
  const key = 'bypass_' + tabId;
  const got = await api.storage.session.get(key);
  return !!got[key];
}

async function onNavigate(details) {
  if (details.frameId !== 0) return;
  let target = shareTarget(details.url);
  if (!target) {
    const { redirect } = await api.storage.local.get('redirect');
    if (!redirect || (await isBypassed(details.tabId))) return;
    target = openTarget(details.url);
  }
  if (!target) return;
  const page = api.runtime.getURL('launch.html') + '?u=' + encodeURIComponent(target);
  try {
    await api.tabs.update(details.tabId, { url: page });
  } catch (e) {}
}

if (api) {
  api.webNavigation.onBeforeNavigate.addListener(onNavigate, {
    url: Array.from(HOSTS, (h) => ({ hostEquals: h }))
  });
  api.runtime.onMessage.addListener((msg, sender, reply) => {
    if (!msg || msg.type !== 'bypass' || !sender.tab) return false;
    api.storage.session.set({ ['bypass_' + sender.tab.id]: true }).then(() => reply(true));
    return true;
  });
  api.tabs.onRemoved.addListener((tabId) => {
    api.storage.session.remove('bypass_' + tabId);
  });
}

if (typeof module !== 'undefined') module.exports = { shareTarget, openTarget };
