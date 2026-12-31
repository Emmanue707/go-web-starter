import http from 'k6/http';
import { check, fail, sleep } from 'k6';

const defaultBase = __ENV.BASE_URL || 'http://127.0.0.1:8080';
const allowRemote = __ENV.ALLOW_REMOTE === '1';

export function parseHostFromBaseURL(url) {
  let s = String(url).trim();
  const schemeIdx = s.indexOf('://');
  if (schemeIdx !== -1) {
    s = s.slice(schemeIdx + 3);
  }
  const pathIdx = s.search(/[/?#]/);
  if (pathIdx !== -1) {
    s = s.slice(0, pathIdx);
  }
  if (s.startsWith('[')) {
    const end = s.indexOf(']');
    if (end === -1) {
      return s.slice(1).toLowerCase();
    }
    return s.slice(1, end).toLowerCase();
  }
  const colon = s.lastIndexOf(':');
  if (colon !== -1) {
    const maybePort = s.slice(colon + 1);
    if (/^\d+$/.test(maybePort)) {
      s = s.slice(0, colon);
    }
  }
  return s.toLowerCase();
}

function isLocalAllowedHost(host) {
  if (host === 'localhost' || host === '127.0.0.1' || host === '::1') {
    return true;
  }
  if (host !== '' && host.indexOf('.') === -1) {
    return true;
  }
  return false;
}

export function assertLocalBase(url) {
  const host = parseHostFromBaseURL(url);
  if (!isLocalAllowedHost(host) && !allowRemote) {
    fail(`BASE_URL host ${host} is not local; set ALLOW_REMOTE=1 to override`);
  }
  return url;
}

export const baseURL = assertLocalBase(defaultBase);

const csrfRe = /name="csrf_token" value="([^"]+)"/;

const vuSessions = {};
const vuSessionReady = {};
const vuLastLoginTry = {};
const vuFirstLoginAttempt = {};

function vuSessionID() {
  return vuSessions[__VU] || '';
}

function setVuSessionID(sid) {
  vuSessions[__VU] = sid;
}

function cookieHeader() {
  const sid = vuSessionID();
  if (!sid) {
    return {};
  }
  return { Cookie: `sid=${sid}` };
}

function mergeHeaders(extra) {
  return { ...cookieHeader(), ...(extra || {}) };
}

function sidFromSetCookie(res) {
  const sc = res.headers['Set-Cookie'];
  if (!sc) {
    return '';
  }
  const m = String(sc).match(/\bsid=([^;]+)/);
  return m ? m[1] : '';
}

export function authGet(url, params) {
  const p = params || {};
  return http.get(url, {
    ...p,
    headers: mergeHeaders(p.headers),
  });
}

export function authPost(url, body, params) {
  const p = params || {};
  return http.post(url, body, {
    ...p,
    headers: mergeHeaders(p.headers),
  });
}

export function getCSRFFromHTML(html) {
  const m = (html || '').match(csrfRe);
  return m ? m[1] : '';
}

export function isAuthenticatedNotesList(res) {
  if (res.status !== 200) {
    return false;
  }
  const body = res.body || '';
  return body.includes('Your notes') && body.includes('name="title"') && !body.includes('action="/login"');
}

function staggerBeforeLogin(gapSec, skip) {
  if (skip) {
    return;
  }
  const gap = gapSec > 0 ? gapSec : 0.4;
  const idx = __VU - 1;
  const batch = Math.floor(idx / 5);
  const within = idx % 5;
  sleep(batch * 12 + within * gap);
}

function clearVuSession() {
  delete vuSessions[__VU];
  vuSessionReady[__VU] = false;
}

export function hasSession() {
  return !!vuSessionReady[__VU];
}

export function login(email, password, options) {
  const opts = options || {};
  const gap = opts.loginGapSec;
  staggerBeforeLogin(gap != null ? gap : 0.4, !!opts.skipStagger);
  const loginPage = authGet(`${baseURL}/login`, { tags: { name: 'login_page' } });
  check(loginPage, { 'login page 200': (r) => r.status === 200 });
  const csrf = getCSRFFromHTML(loginPage.body);
  if (!csrf) {
    fail('missing csrf on login page');
  }
  const res = authPost(
    `${baseURL}/login`,
    `${encodeParam('csrf_token', csrf)}&${encodeParam('email', email)}&${encodeParam('password', password)}&${encodeParam('next', '/notes')}`,
    {
      headers: {
        'Content-Type': 'application/x-www-form-urlencoded',
        Origin: baseURL,
      },
      redirects: 0,
      tags: { name: 'login_submit' },
    },
  );
  const sid = sidFromSetCookie(res);
  if (sid) {
    setVuSessionID(sid);
  }
  if (res.status === 429) {
    return false;
  }
  if (res.status !== 303 && res.status !== 302) {
    fail(`login failed status=${res.status}`);
  }
  const landed = authGet(`${baseURL}/notes`, {
    redirects: 0,
    tags: { name: 'login_land' },
  });
  const ok = check(landed, {
    'login session': (r) => r.status === 200 && isAuthenticatedNotesList(r),
  });
  if (!ok) {
    clearVuSession();
    return false;
  }
  vuSessionReady[__VU] = true;
  return true;
}

export function ensureLoggedIn(email, password, options) {
  if (vuSessionReady[__VU]) {
    return;
  }
  if (__ITER !== 0) {
    fail('session not established on first iteration');
  }
  if (!login(email, password, options)) {
    fail('login failed');
  }
}

export function attemptLoginWithRetry(email, password, options) {
  if (hasSession()) {
    return;
  }
  const opts = options || {};
  const retrySec = opts.loginRetrySec != null ? opts.loginRetrySec : 5;
  const now = Date.now();
  const last = vuLastLoginTry[__VU] || 0;
  if (now - last < retrySec * 1000) {
    return;
  }
  vuLastLoginTry[__VU] = now;
  const isFirst = !vuFirstLoginAttempt[__VU];
  if (isFirst) {
    vuFirstLoginAttempt[__VU] = true;
  }
  const loginOpts = {
    ...opts,
    skipStagger: !isFirst || !!opts.skipStagger,
  };
  const ok = login(email, password, loginOpts);
  check(null, { 'login established': () => ok });
}

export function getNotesList(tag) {
  const res = authGet(`${baseURL}/notes`, {
    tags: { name: tag || 'notes_list' },
    redirects: 0,
  });
  if (res.status === 303 || res.status === 302) {
    clearVuSession();
  }
  return res;
}

function encodeParam(k, v) {
  return `${encodeURIComponent(k)}=${encodeURIComponent(v)}`;
}

export function defaultUser() {
  return {
    email: __ENV.LOADTEST_EMAIL || 'loadtest@local.dev',
    password: __ENV.LOADTEST_PASSWORD || 'loadtest-password-12',
  };
}

export function postNoteCreate(pageBody, title, bodyText, tag) {
  const csrf = getCSRFFromHTML(pageBody);
  if (!csrf) {
    fail('missing csrf on notes page');
  }
  const body = `${encodeParam('csrf_token', csrf)}&${encodeParam('title', title)}&${encodeParam('body', bodyText)}`;
  return authPost(`${baseURL}/notes`, body, {
    headers: {
      'Content-Type': 'application/x-www-form-urlencoded',
      Origin: baseURL,
    },
    redirects: 0,
    tags: { name: tag || 'create_note' },
  });
}

export function isWriteSuccess(res) {
  return res.status === 303 || res.status === 302 || res.status === 200;
}