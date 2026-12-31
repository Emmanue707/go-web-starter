import { check, sleep } from 'k6';
import {
  baseURL,
  authGet,
  attemptLoginWithRetry,
  defaultUser,
  getNotesList,
  hasSession,
  isAuthenticatedNotesList,
  isWriteSuccess,
  postNoteCreate,
} from './lib.js';

export const options = {
  stages: [
    { duration: '1m', target: 20 },
    { duration: '2m', target: 50 },
    { duration: '2m', target: 100 },
    { duration: '1m', target: 0 },
  ],
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<1500'],
    checks: ['rate>0.99'],
  },
};

const user = defaultUser();

export default function () {
  attemptLoginWithRetry(user.email, user.password, { loginRetrySec: 5, loginGapSec: 0.4 });
  if (!hasSession()) {
    sleep(0.5);
    return;
  }

  if (__VU % 3 === 0) {
    const notes = getNotesList('read_notes');
    check(notes, {
      'notes 200': (r) => r.status === 200,
      'notes authenticated': (r) => isAuthenticatedNotesList(r),
    });
  } else if (__VU % 3 === 1) {
    const page = getNotesList('notes_form');
    if (page.status !== 200) {
      check(page, { 'notes form 200': () => false });
      sleep(0.5);
      return;
    }
    check(page, { 'notes form 200': (r) => isAuthenticatedNotesList(r) });
    const res = postNoteCreate(page.body, `load-${__VU}-${__ITER}`, 'from-k6', 'create_note');
    check(res, { 'create ok': (r) => isWriteSuccess(r) });
  } else {
    const home = authGet(`${baseURL}/`, { tags: { name: 'home' } });
    check(home, { 'home 200': (r) => r.status === 200 });
  }
  sleep(0.5);
}