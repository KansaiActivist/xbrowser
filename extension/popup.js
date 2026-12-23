const api = globalThis.browser || globalThis.chrome;
const box = document.getElementById('redirect');

if (!(navigator.language || '').startsWith('ja')) {
  document.documentElement.lang = 'en';
  document.getElementById('label').textContent = 'Show x.com in XBrowser';
  document.getElementById('hint').textContent = 'Sign-in (OAuth) pages stay in the browser.';
}

api.storage.local.get('redirect').then((v) => { box.checked = !!v.redirect; });
box.addEventListener('change', () => api.storage.local.set({ redirect: box.checked }));
