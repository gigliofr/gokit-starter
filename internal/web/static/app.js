// Client minimo: sessione in cookie HttpOnly, token CSRF letto dal cookie
// csrf_token e rimandato nell'intestazione X-CSRF-Token (gokit/authx/session).
const $ = (id) => document.getElementById(id);

function csrf() {
  const m = document.cookie.match(/(?:^|; )csrf_token=([^;]+)/);
  return m ? decodeURIComponent(m[1]) : '';
}

async function api(method, path, body) {
  const res = await fetch(path, {
    method,
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf() },
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = res.status === 204 ? null : await res.json().catch(() => null);
  if (!res.ok) throw new Error((data && data.error) || `Errore ${res.status}`);
  return data;
}

function show(user) {
  $('guest').hidden = !!user;
  $('account').hidden = !user;
  if (user) $('who').textContent = user.email;
}

function say(text) { $('msg').textContent = text || ''; }

async function credentials(path) {
  const f = new FormData($('login'));
  try {
    show(await api('POST', path, { email: f.get('email'), password: f.get('password') }));
    say('');
  } catch (e) { say(e.message); }
}

$('login').addEventListener('submit', (e) => { e.preventDefault(); credentials('/api/v1/auth/login'); });
$('register').addEventListener('click', () => credentials('/api/v1/auth/register'));
$('logout').addEventListener('click', async () => { await api('POST', '/api/v1/auth/logout'); show(null); });
$('delete').addEventListener('click', async () => {
  const password = prompt('Conferma con la password: l\'account verrà eliminato.');
  if (!password) return;
  try { await api('DELETE', '/api/v1/me', { password }); show(null); say('Account eliminato.'); }
  catch (e) { say(e.message); }
});

// Il primo GET imposta il cookie csrf_token; poi controlla la sessione.
api('GET', '/api/v1/me').then(show).catch(() => show(null));
