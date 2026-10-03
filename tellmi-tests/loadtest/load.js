import http from "k6/http";
import { check, sleep } from "k6";

const BASE_URL = __ENV.BASE_URL || "http://192.168.0.106:8080";

export const options = {
  scenarios: {
    load: {
      executor: "ramping-vus",
      exec: "default",
      startVUs: 0,
      stages: [
        { duration: "1m", target: 25 },
        { duration: "3m", target: 25 },
        { duration: "30s", target: 0 },
      ],
      gracefulRampDown: "30s",
    },
  },
  thresholds: {
    checks: ["rate>0.99"],
    http_req_failed: ["rate<0.05"],
    http_req_duration: ["p(95)<300", "p(99)<1000"],
  },
};

function randomString(length) {
  const chars = "abcdefghijklmnopqrstuvwxyz0123456789";
  let out = "";
  for (let i = 0; i < length; i++) {
    out += chars[Math.floor(Math.random() * chars.length)];
  }
  return out;
}

let username = "";
let password = "";

export function setup() {
  const res = http.get(`${BASE_URL}/categories`);
  check(res, { "categories list 200": (r) => r.status === 200 });
  const categories = res.json();
  if (!categories || categories.length === 0) {
    throw new Error("no categories in DB; seed one first");
  }
  return { categoryId: categories[0].id };
}

export default function (data) {
  const headers = { "Content-Type": "application/json" };

  if (__ITER === 0) {
    username = `vu${__VU}_${randomString(8)}`;
    password = "loadtest-pass-123";

    const register = http.post(
      `${BASE_URL}/auth/register`,
      JSON.stringify({ username, password }),
      { headers },
    );
    check(register, { "register 200": (r) => r.status === 200 });
    check(register, {
      "register returns token": (r) => !!r.json("accessToken"),
    });

    sleep(1.5);
  }

  const login = http.post(
    `${BASE_URL}/auth/login`,
    JSON.stringify({ username, password }),
    { headers },
  );
  check(login, { "login 200": (r) => r.status === 200 });
  const token = login.json("accessToken");
  check(login, { "login returns token": () => !!token });

  const authHeaders = { ...headers, Authorization: `bearer ${token}` };

  const createPost = http.post(
    `${BASE_URL}/posts`,
    JSON.stringify({
      title: `loadtest post ${username} ${__ITER}`,
      description: "k6 load test post",
      categoryId: data.categoryId,
    }),
    { headers: authHeaders },
  );
  check(createPost, { "create post 200": (r) => r.status === 200 });
  const postId = createPost.json("id");

  const getPost = http.get(`${BASE_URL}/posts/${postId}`);
  check(getPost, { "get post by id 200": (r) => r.status === 200 });

  const createComment = http.post(
    `${BASE_URL}/comments`,
    JSON.stringify({ comment: `k6 comment ${__ITER}`, postId }),
    { headers: authHeaders },
  );
  check(createComment, { "create comment 200": (r) => r.status === 200 });

  const listCategories = http.get(`${BASE_URL}/categories`);
  check(listCategories, { "list categories 200": (r) => r.status === 200 });

  sleep(0.5);
}
