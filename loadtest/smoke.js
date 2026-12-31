import http from 'k6/http';
import { check } from 'k6';
import {
  baseURL,
  authGet,
  defaultUser,
  ensureLoggedIn,
  getNotesList,
  isAuthenticatedNotesList,
} from './lib.js';

export const options = {
  vus: 3,
  duration: '30s',
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<800'],
    checks: ['rate>0.99'],
  },
};

const user = defaultUser();

function checkHTMLCache(res) {
  const cc = res.headers['Cache-Control'] || '';
  return cc.includes('no-store');
}

function checkHashedStaticCache(res) {
  const cc = res.headers['Cache-Control'] || '';
  return cc.includes('immutable') && /max-age=\d+/.test(cc);
}

export default function () {
  const hz = http.get(`${baseURL}/healthz`, { tags: { name: 'healthz' } });
  check(hz, { 'healthz ok': (r) => r.status === 200 && r.body === 'ok' });

  const home = authGet(`${baseURL}/`, { tags: { name: 'home' } });
  check(home, {
    'home 200': (r) => r.status === 200,
    'home no-store': (r) => checkHTMLCache(r),
  });
  const body = home.body || '';
  const cssPath = body.match(/href="(\/static\/app\.[^"]+\.css)"/);
  const jsPath = body.match(/src="(\/static\/app\.[^"]+\.js)"/);
  for (const m of [cssPath, jsPath]) {
    if (m) {
      const asset = authGet(`${baseURL}${m[1]}`, { tags: { name: 'static_hashed' } });
      check(asset, {
        'static 200': (r) => r.status === 200,
        'static cache': (r) => checkHashedStaticCache(r),
      });
    }
  }

  if (__ITER === 0) {
    const loginPage = authGet(`${baseURL}/login`, { tags: { name: 'login_get' } });
    check(loginPage, {
      'login 200': (r) => r.status === 200,
      'login no-store': (r) => checkHTMLCache(r),
    });
    ensureLoggedIn(user.email, user.password);
  }

  const notes = getNotesList('notes_list');
  check(notes, {
    'notes 200': (r) => r.status === 200,
    'notes authenticated': (r) => isAuthenticatedNotesList(r),
    'notes no-store': (r) => checkHTMLCache(r),
  });
}