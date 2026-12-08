// Load test for the tellmi gateway. Run from the k6 machine:
//   k6 run loadtest.js
// Requires one-time /etc/hosts entry on the k6 machine:
//   192.168.0.106  tellmi.local
import http from 'k6/http';
import { check } from 'k6';

export const options = {
  stages: [
    { duration: '30s', target: 20 },  // ramp up
    { duration: '60s', target: 50 },  // steady
    { duration: '30s', target: 0 },   // ramp down
  ],
  thresholds: {
    http_req_failed: ['rate<0.05'],
    http_req_duration: ['p(95)<500'],
  },
};

const BASE = 'http://tellmi.local';
const JSON_HEADERS = { 'Content-Type': 'application/json' };

export default function () {
  // unauthenticated reads
  check(http.get(`${BASE}/categories`), { 'categories 200': (r) => r.status === 200 });
  check(http.get(`${BASE}/posts`), { 'posts 200': (r) => r.status === 200 });

  // occasional user lookup (no auth required)
  if (__VU % 3 === 0) {
    check(http.get(`${BASE}/users/00000000-0000-0000-0000-000000000001`), { 'user lookup <500': (r) => r.status < 500 });
  }

  // auth flows on a subset of VUs
  if (__VU % 5 === 0) {
    const username = `k6_${__VU}_${__ITER}_${Date.now()}`;
    const reg = http.post(`${BASE}/auth/register`, JSON.stringify({ username, password: 'password123' }), { headers: JSON_HEADERS });
    check(reg, { 'register 200': (r) => r.status === 200 });

    const login = http.post(`${BASE}/auth/login`, JSON.stringify({ username, password: 'password123' }), { headers: JSON_HEADERS });
    check(login, { 'login 200': (r) => r.status === 200 });
  }
}
