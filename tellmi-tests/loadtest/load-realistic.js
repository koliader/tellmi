import http from "k6/http";
import { check, sleep } from "k6";

const BASE_URL = __ENV.BASE_URL || "http://192.168.0.106";
const DURATION = __ENV.DURATION || "3m";
const AUTH_RATE = Number(__ENV.AUTH_RATE || 20);
const READ_RATE = Number(__ENV.READ_RATE || 200);
const WRITE_RATE = Number(__ENV.WRITE_RATE || 40);
const POOL_SIZE = Number(__ENV.POOL_SIZE || 30);
const SEED_POSTS = Number(__ENV.SEED_POSTS || 12);

const jsonHeaders = { "Content-Type": "application/json" };
const poolPassword = "realistic-pass-123";

function randomString(length) {
  const chars = "abcdefghijklmnopqrstuvwxyz0123456789";
  let out = "";
  for (let i = 0; i < length; i++) {
    out += chars[Math.floor(Math.random() * chars.length)];
  }
  return out;
}

function randInt(min, max) {
  return Math.floor(Math.random() * (max - min + 1)) + min;
}

function randItem(arr) {
  return arr[Math.floor(Math.random() * arr.length)];
}

function paginatedPosts(limit, offset) {
  return http.get(`${BASE_URL}/posts?limit=${limit}&offset=${offset}`, {
    tags: { name: "listPosts" },
  });
}

// Realistic pagination mix: users mostly hit the first pages at common sizes.
function randLimit() {
  return randWeighted([
    [0.5, () => 10],
    [0.25, () => 20],
    [0.15, () => 30],
    [0.1, () => randInt(5, 50)],
  ]);
}

function randOffset(limit) {
  const page = randWeighted([
    [0.6, () => 0],
    [0.25, () => 1],
    [0.1, () => 2],
    [0.05, () => randInt(0, 5)],
  ]);
  return page * limit;
}

function randWeighted(weighted) {
  const total = weighted.reduce((sum, [w]) => sum + w, 0);
  let r = Math.random() * total;
  for (const [w, fn] of weighted) {
    r -= w;
    if (r <= 0) {
      return fn();
    }
  }
  return weighted[weighted.length - 1][1]();
}

export const options = {
  scenarios: {
    auth: {
      executor: "constant-arrival-rate",
      rate: AUTH_RATE,
      timeUnit: "1s",
      duration: DURATION,
      preAllocatedVUs: 30,
      maxVUs: Math.max(60, Math.ceil(AUTH_RATE * 3)),
      exec: "authFlow",
    },
    reads: {
      executor: "constant-arrival-rate",
      rate: READ_RATE,
      timeUnit: "1s",
      duration: DURATION,
      preAllocatedVUs: 300,
      maxVUs: Math.max(400, Math.ceil(READ_RATE * 3)),
      exec: "readFlow",
    },
    writes: {
      executor: "constant-arrival-rate",
      rate: WRITE_RATE,
      timeUnit: "1s",
      duration: DURATION,
      preAllocatedVUs: 120,
      maxVUs: Math.max(160, Math.ceil(WRITE_RATE * 5)),
      exec: "writeFlow",
    },
  },
  thresholds: {
    checks: ["rate>0.99"],
    http_req_failed: ["rate<0.01"],
    http_req_duration: ["p(95)<300", "p(99)<1000"],
    "http_req_duration{name:listPosts}": ["p(95)<300", "p(99)<1000"],
    "http_req_duration{name:login}": ["p(95)<250", "p(99)<500"],
    "http_req_duration{name:register}": ["p(95)<300", "p(99)<700"],
  },
};

export function setup() {
  const categoriesRes = http.get(`${BASE_URL}/categories`);
  check(categoriesRes, { "categories list 200": (r) => r.status === 200 });
  const categories = categoriesRes.json();
  if (!categories || categories.length === 0) {
    throw new Error("no categories in DB; seed one first");
  }
  const categoryId = categories[0].id;

  const pool = [];
  for (let i = 0; i < POOL_SIZE; i++) {
    const username = `real_${i}_${randomString(6)}`;
    const reg = http.post(
      `${BASE_URL}/auth/register`,
      JSON.stringify({ username, password: poolPassword }),
      { headers: jsonHeaders, tags: { name: "register" } },
    );
    if (reg.status === 200) {
      pool.push({
        username,
        password: poolPassword,
        token: reg.json("accessToken"),
      });
    }
  }
  if (pool.length < Math.max(1, POOL_SIZE / 2)) {
    throw new Error("too few sessions created in setup");
  }

  const authHeaders = {
    ...jsonHeaders,
    Authorization: `bearer ${pool[0].token}`,
  };
  for (let i = 0; i < SEED_POSTS; i++) {
    const post = http.post(
      `${BASE_URL}/posts`,
      JSON.stringify({
        title: `seed post ${i} ${randomString(6)}`,
        description: "seed post for realistic load test",
        categoryId,
      }),
      { headers: authHeaders, tags: { name: "createPost" } },
    );
    check(post, { "seed post created": (r) => r.status === 200 });
  }

  const postIds = [];
  for (let page = 0; page < 4; page++) {
    const res = paginatedPosts(50, page * 50);
    if (res.status !== 200 || !Array.isArray(res.json())) break;
    const pagePosts = res.json();
    for (const p of pagePosts) {
      postIds.push(p.id);
    }
    if (pagePosts.length < 50) break;
  }

  return { categoryId, pool, postIds };
}

export function authFlow(data) {
  randWeighted([
    [
      70,
      () => {
        const user = randItem(data.pool);
        const res = http.post(
          `${BASE_URL}/auth/login`,
          JSON.stringify({ username: user.username, password: user.password }),
          { headers: jsonHeaders, tags: { name: "login" } },
        );
        check(res, { "login 200": (r) => r.status === 200 });
      },
    ],
    [
      30,
      () => {
        const res = http.post(
          `${BASE_URL}/auth/register`,
          JSON.stringify({
            username: `new_${randomString(8)}`,
            password: poolPassword,
          }),
          { headers: jsonHeaders, tags: { name: "register" } },
        );
        check(res, { "register 200": (r) => r.status === 200 });
      },
    ],
  ]);
  sleep(randInt(20, 150) / 100);
}

export function readFlow(data) {
  randWeighted([
    [
      40,
      () => {
        const limit = randLimit();
        const res = paginatedPosts(limit, randOffset(limit));
        check(res, {
          "list posts 200": (r) => r.status === 200,
          "list posts paginated": (r) => {
            if (r.status !== 200 || !Array.isArray(r.json())) return true;
            return r.json().length <= limit;
          },
        });
      },
    ],
    [
      25,
      () => {
        const res = http.get(`${BASE_URL}/categories`);
        check(res, { "list categories 200": (r) => r.status === 200 });
      },
    ],
    [
      25,
      () => {
        if (data.postIds.length === 0) return;
        const res = http.get(`${BASE_URL}/posts/${randItem(data.postIds)}`);
        check(res, { "get post 200": (r) => r.status === 200 });
      },
    ],
    [
      10,
      () => {
        if (data.postIds.length === 0) return;
        const res = http.get(
          `${BASE_URL}/comments/post/${randItem(data.postIds)}`,
        );
        check(res, { "list comments 200": (r) => r.status === 200 });
      },
    ],
  ]);
  sleep(randInt(30, 400) / 100);
}

export function writeFlow(data) {
  const session = randItem(data.pool);
  const authHeaders = {
    ...jsonHeaders,
    Authorization: `bearer ${session.token}`,
  };
  randWeighted([
    [
      60,
      () => {
        const res = http.post(
          `${BASE_URL}/posts`,
          JSON.stringify({
            title: `realistic post ${randomString(8)}`,
            description: "realistic load test post",
            categoryId: data.categoryId,
          }),
          { headers: authHeaders, tags: { name: "createPost" } },
        );
        check(res, { "create post 200": (r) => r.status === 200 });
      },
    ],
    [
      40,
      () => {
        if (data.postIds.length === 0) return;
        const res = http.post(
          `${BASE_URL}/comments`,
          JSON.stringify({
            comment: `realistic comment ${randomString(8)}`,
            postId: randItem(data.postIds),
          }),
          { headers: authHeaders, tags: { name: "createComment" } },
        );
        check(res, { "create comment 200": (r) => r.status === 200 });
      },
    ],
  ]);
  sleep(randInt(50, 500) / 100);
}
