import http from "k6/http";
import { check, sleep } from "k6";

const BASE_URL = __ENV.BASE_URL || "http://192.168.0.106:8080";

function randomString(length) {
  const chars = "abcdefghijklmnopqrstuvwxyz0123456789";
  let out = "";
  for (let i = 0; i < length; i++) {
    out += chars[Math.floor(Math.random() * chars.length)];
  }
  return out;
}

export const options = {
  vus: 1,
  iterations: 5,
  thresholds: {
    checks: ["rate>0.99"],
    http_req_duration: ["p(95)<500"],
  },
};

export function setup() {
  const res = http.get(`${BASE_URL}/categories`);
  check(res, { "categories list 200": (r) => r.status === 200 });
  const categories = res.json();
  if (!categories || categories.length === 0) {
    throw new Error("no categories in DB; seed one first");
  }
  return { categoryId: categories[0].id };
}

function retry(fn, attempts = 10, delayMs = 250) {
  let last;
  for (let i = 0; i < attempts; i++) {
    last = fn();
    if (last.status === 200) {
      return last;
    }
    sleep(delayMs / 1000);
  }
  return last;
}

export default function (data) {
  const username = `k6_${__VU}_${__ITER}_${randomString(6)}`;
  const password = "loadtest-pass-123";

  const register = http.post(
    `${BASE_URL}/auth/register`,
    JSON.stringify({ username, password }),
    { headers: { "Content-Type": "application/json" } },
  );
  check(register, { "register 200": (r) => r.status === 200 });
  const registerToken = register.json("accessToken");
  check(register, { "register returns token": () => !!registerToken });

  const login = http.post(
    `${BASE_URL}/auth/login`,
    JSON.stringify({ username, password }),
    { headers: { "Content-Type": "application/json" } },
  );
  check(login, { "login 200": (r) => r.status === 200 });
  const loginToken = login.json("accessToken");
  check(login, { "login returns token": () => !!loginToken });

  const authHeaders = {
    "Content-Type": "application/json",
    Authorization: `bearer ${loginToken}`,
  };

  const createPost = retry(() =>
    http.post(
      `${BASE_URL}/posts`,
      JSON.stringify({
        title: `loadtest post ${username}`,
        description: "k6 smoke test post",
        categoryId: data.categoryId,
      }),
      { headers: authHeaders },
    ),
  );
  check(createPost, { "create post 200": (r) => r.status === 200 });
  const postId = createPost.json("id");

  const listPosts = http.get(`${BASE_URL}/posts`);
  check(listPosts, { "list posts 200": (r) => r.status === 200 });

  const createComment = retry(() =>
    http.post(
      `${BASE_URL}/comments`,
      JSON.stringify({ comment: "k6 smoke comment", postId }),
      { headers: authHeaders },
    ),
  );
  check(createComment, { "create comment 200": (r) => r.status === 200 });

  sleep(0.5);
}
