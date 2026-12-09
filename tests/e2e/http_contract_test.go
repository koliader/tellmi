package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

/*
 * TestHTTPContract pins the gateway's HTTP behaviour: status codes, response
 * bodies and error messages for a fixed scenario of successful and failing
 * requests.
 *
 * It is a characterization test written before the stage 3 restructuring. The
 * golden file records what the gateway answered at the time, values that differ
 * between runs (ids, names, tokens, timestamps) replaced by placeholders. A
 * refactor that changes any status or message fails here.
 *
 * Needs GATEWAY_URL (e.g. http://gateway:8080) plus the usual e2e settings, as
 * it creates an admin directly in the database. UPDATE_GOLDEN=1 rewrites the
 * golden file instead of comparing.
 */

const (
	goldenPath = "testdata/http_contract.golden.json"
	unknownID  = "999999999"
)

type contractStep struct {
	Name    string            `json:"name"`
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    any               `json:"body"`
}

type contractRun struct {
	t       *testing.T
	baseURL string
	subs    map[string]string
	steps   []contractStep
}

type response struct {
	status  int
	headers http.Header
	raw     []byte
	json    any
}

func TestHTTPContract(t *testing.T) {
	baseURL := os.Getenv("GATEWAY_URL")
	if baseURL == "" {
		t.Skip("GATEWAY_URL not set")
	}
	r := &contractRun{t: t, baseURL: strings.TrimRight(baseURL, "/"), subs: map[string]string{}}

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	alice := "alice" + suffix
	bob := "bob" + suffix
	alicePassword := "secret-" + suffix
	bobPassword := "secret2-" + suffix
	aliceEmail := alice + "@example.com"
	category := "c" + suffix
	r.sub(aliceEmail, "<alice-email>")
	r.sub(alice, "<alice>")
	r.sub(bob, "<bob>")
	r.sub(category, "<category>")

	admin := createTestAdmin(t)
	r.sub(admin.Username, "<admin>")

	// auth
	r.record("register: empty object", "POST", "/auth/register", "", "{}", fullBody)
	r.record("register: short username", "POST", "/auth/register", "", jsonBody(map[string]any{"username": "ab", "password": "x"}), fullBody)
	r.record("register: bad email", "POST", "/auth/register", "", jsonBody(map[string]any{"username": alice, "password": alicePassword, "email": "nope"}), fullBody)
	res := r.record("register: alice", "POST", "/auth/register", "", jsonBody(map[string]any{"username": alice, "password": alicePassword, "email": aliceEmail}), fullBody)
	aliceRefresh := r.str(res, "refreshToken")
	r.record("register: duplicate username", "POST", "/auth/register", "", jsonBody(map[string]any{"username": alice, "password": alicePassword}), fullBody)
	r.record("register: duplicate email", "POST", "/auth/register", "", jsonBody(map[string]any{"username": alice + "x", "password": alicePassword, "email": aliceEmail}), fullBody)
	r.record("register: bob", "POST", "/auth/register", "", jsonBody(map[string]any{"username": bob, "password": bobPassword}), fullBody)

	r.record("login: wrong password", "POST", "/auth/login", "", jsonBody(map[string]any{"username": alice, "password": "wrong"}), fullBody)
	r.record("login: unknown user", "POST", "/auth/login", "", jsonBody(map[string]any{"username": "nobody" + suffix, "password": "wrong"}), fullBody)
	res = r.record("login: alice", "POST", "/auth/login", "", jsonBody(map[string]any{"username": alice, "password": alicePassword}), fullBody)
	aliceToken := r.str(res, "accessToken")
	res = r.record("login: bob", "POST", "/auth/login", "", jsonBody(map[string]any{"username": bob, "password": bobPassword}), fullBody)
	bobToken := r.str(res, "accessToken")
	// Never sent through the auth middleware before bob is blocked, so the
	// gateway's blocked-state cache holds nothing for it.
	res = r.record("login: bob again", "POST", "/auth/login", "", jsonBody(map[string]any{"username": bob, "password": bobPassword}), fullBody)
	bobSpareToken := r.str(res, "accessToken")
	res = r.record("login: admin", "POST", "/auth/login", "", jsonBody(map[string]any{"username": admin.Username, "password": admin.Password}), fullBody)
	adminToken := r.str(res, "accessToken")

	r.record("refresh: invalid token", "POST", "/auth/refresh", "", jsonBody(map[string]any{"refreshToken": "garbage"}), fullBody)
	r.record("refresh: alice", "POST", "/auth/refresh", "", jsonBody(map[string]any{"refreshToken": aliceRefresh}), fullBody)

	// users
	r.record("me: no token", "GET", "/me", "", "", fullBody)
	r.record("me: bad token", "GET", "/me", "garbage", "", fullBody)
	res = r.record("me: alice", "GET", "/me", aliceToken, "", fullBody)
	aliceID := r.str(res, "id")
	r.sub(aliceID, "<alice-id>")
	res = r.record("me: bob", "GET", "/me", bobToken, "", fullBody)
	bobID := r.str(res, "id")
	r.sub(bobID, "<bob-id>")

	r.record("profile: alice", "GET", "/profiles/"+aliceID, "", "", fullBody)
	r.record("profile: not a uuid", "GET", "/profiles/zzz", "", "", fullBody)
	r.record("profile: unknown", "GET", "/profiles/00000000-0000-0000-0000-000000000001", "", "", fullBody)
	r.record("user by id: anonymous", "GET", "/users/"+aliceID, "", "", fullBody)
	r.record("users: non-admin", "GET", "/users", aliceToken, "", fullBody)
	r.record("users: admin", "GET", "/users", adminToken, "", shapeOnly)

	r.record("update user: invalid", "PUT", "/users", aliceToken, jsonBody(map[string]any{"username": "a"}), fullBody)
	r.record("update user: bio too long", "PUT", "/users", aliceToken, jsonBody(map[string]any{"username": alice, "bio": strings.Repeat("x", 501)}), fullBody)
	r.record("update user: taken username", "PUT", "/users", aliceToken, jsonBody(map[string]any{"username": bob}), fullBody)
	r.record("update user: ok", "PUT", "/users", aliceToken, jsonBody(map[string]any{"username": alice, "bio": "hello", "email": aliceEmail}), fullBody)

	// categories
	r.record("category: non-admin", "POST", "/categories", aliceToken, jsonBody(map[string]any{"name": category}), fullBody)
	r.record("category: bad color", "POST", "/categories", adminToken, jsonBody(map[string]any{"name": category, "color": "red"}), fullBody)
	res = r.record("category: create", "POST", "/categories", adminToken, jsonBody(map[string]any{"name": category, "color": "#123456"}), fullBody)
	categoryID := r.num(res, "id")
	r.record("category: duplicate", "POST", "/categories", adminToken, jsonBody(map[string]any{"name": category}), fullBody)
	r.record("category: edit", "PUT", "/categories", adminToken, jsonBody(map[string]any{"id": json.Number(categoryID), "name": category, "color": "#654321"}), fullBody)
	r.record("category: edit unknown", "PUT", "/categories", adminToken, jsonBody(map[string]any{"id": 999999999, "name": "zz" + suffix, "color": "#654321"}), fullBody)
	r.record("categories: list", "GET", "/categories", "", "", shapeOnly)

	// posts
	r.record("post: no token", "POST", "/posts", "", jsonBody(map[string]any{"title": "t", "description": "d", "categoryId": json.Number(categoryID)}), fullBody)
	r.record("post: missing fields", "POST", "/posts", aliceToken, jsonBody(map[string]any{"title": "t"}), fullBody)
	r.record("post: unknown category", "POST", "/posts", aliceToken, jsonBody(map[string]any{"title": "t", "description": "d", "categoryId": 999999999}), fullBody)
	res = r.record("post: create", "POST", "/posts", aliceToken, jsonBody(map[string]any{"title": "title " + suffix, "description": "body " + suffix, "categoryId": json.Number(categoryID)}), fullBody)
	postID := r.num(res, "id")
	r.record("post: get", "GET", "/posts/"+postID, "", "", fullBody)
	r.record("post: get unknown", "GET", "/posts/999999999", "", "", fullBody)
	r.record("post: get not a number", "GET", "/posts/abc", "", "", fullBody)
	r.record("posts: feed", "GET", "/posts?limit=2&offset=0", "", "", shapeOnly)
	r.record("posts: by alice", "GET", "/posts?limit=10&offset=0&userId="+aliceID, "", "", fullBody)
	r.record("posts: by category", "GET", "/posts?limit=10&offset=0&categoryId="+categoryID, "", "", fullBody)
	r.record("posts: bad sort", "GET", "/posts?limit=10&offset=0&sort=sideways", "", "", shapeOnly)
	r.record("post: edit by bob", "PUT", "/posts", bobToken, jsonBody(map[string]any{"id": json.Number(postID), "title": "x", "description": "y", "categoryId": json.Number(categoryID)}), fullBody)
	r.record("post: edit", "PUT", "/posts", aliceToken, jsonBody(map[string]any{"id": json.Number(postID), "title": "edited " + suffix, "description": "body2 " + suffix, "categoryId": json.Number(categoryID)}), fullBody)

	// comments
	r.record("comment: no token", "POST", "/comments", "", jsonBody(map[string]any{"comment": "hi", "postId": json.Number(postID)}), fullBody)
	r.record("comment: unknown post", "POST", "/comments", bobToken, jsonBody(map[string]any{"comment": "hi", "postId": 999999999}), fullBody)
	res = r.record("comment: create", "POST", "/comments", bobToken, jsonBody(map[string]any{"comment": "nice " + suffix, "postId": json.Number(postID)}), fullBody)
	commentID := r.num(res, "id")
	r.record("comments: by post", "GET", "/comments/post/"+postID, "", "", fullBody)
	r.record("comments: by bob", "GET", "/comments/user/"+bobID, "", "", fullBody)
	r.record("comment: edit by alice", "PUT", "/comments", aliceToken, jsonBody(map[string]any{"id": json.Number(commentID), "comment": "x"}), fullBody)
	r.record("comment: edit", "PUT", "/comments", bobToken, jsonBody(map[string]any{"id": json.Number(commentID), "comment": "edited " + suffix}), fullBody)
	r.record("comment: delete by alice", "DELETE", "/comments/"+commentID, aliceToken, "", fullBody)
	r.record("comment: delete", "DELETE", "/comments/"+commentID, bobToken, "", fullBody)
	r.record("comment: delete again", "DELETE", "/comments/"+commentID, bobToken, "", fullBody)

	// post deletion and restore
	r.record("post: delete by bob", "DELETE", "/posts/"+postID, bobToken, "", fullBody)
	r.record("post: delete", "DELETE", "/posts/"+postID, aliceToken, "", fullBody)
	r.record("post: get deleted", "GET", "/posts/"+postID, "", "", fullBody)
	r.record("post: restore", "POST", "/posts/"+postID+"/restore", aliceToken, "", fullBody)

	// blocking
	r.record("block: non-admin", "PATCH", "/users/"+bobID+"/block", aliceToken, "", fullBody)
	r.record("block: bad action", "PATCH", "/users/"+bobID+"/smash", adminToken, "", fullBody)
	r.record("block: bob", "PATCH", "/users/"+bobID+"/block", adminToken, "", fullBody)
	r.record("blocked: me", "GET", "/me", bobSpareToken, "", fullBody)
	r.record("blocked: login", "POST", "/auth/login", "", jsonBody(map[string]any{"username": bob, "password": bobPassword}), fullBody)
	r.record("unblock: bob", "PATCH", "/users/"+bobID+"/unblock", adminToken, "", fullBody)

	// category deletion
	r.record("category: delete non-admin", "DELETE", "/categories/"+categoryID, aliceToken, "", fullBody)
	r.record("category: delete", "DELETE", "/categories/"+categoryID, adminToken, "", fullBody)
	r.record("category: delete again", "DELETE", "/categories/"+categoryID, adminToken, "", fullBody)

	// avatars, after every post and comment read: the posts service learns of an
	// avatar change asynchronously, so a read racing that event would flake
	r.record("avatar: empty", "PUT", "/users/avatar", aliceToken, "", fullBody)
	r.record("avatar: not an image", "PUT", "/users/avatar", aliceToken, strings.Repeat("x", 200), fullBody)
	r.record("avatar: none yet", "GET", "/avatars/"+aliceID, "", "", fullBody)
	r.record("avatar: set", "PUT", "/users/avatar", aliceToken, string(testPNG(t)), fullBody)
	r.record("avatar: get", "GET", "/avatars/"+aliceID, "", "", headersOnly("Content-Type", "Cache-Control"))
	r.record("avatar: remove", "DELETE", "/users/avatar", aliceToken, "", fullBody)

	// Last, so that every value it appears in is already masked by name.
	r.sub(suffix, "<suffix>")
	r.compare()
}

// bodyMode decides what of a response goes into the golden file.
type bodyMode func(res response) (any, map[string]string)

func fullBody(res response) (any, map[string]string) {
	return res.json, nil
}

// shapeOnly records the top-level keys of a response but not its values, for
// endpoints whose content depends on everything else in the database.
func shapeOnly(res response) (any, map[string]string) {
	return shapeOf(res.json, true), nil
}

func headersOnly(names ...string) bodyMode {
	return func(res response) (any, map[string]string) {
		headers := map[string]string{}
		for _, name := range names {
			headers[name] = res.headers.Get(name)
		}
		return fmt.Sprintf("<%d bytes>", len(res.raw)), headers
	}
}

func shapeOf(v any, top bool) any {
	switch val := v.(type) {
	case map[string]any:
		if !top {
			return "<object>"
		}
		out := map[string]any{}
		for k, item := range val {
			out[k] = shapeOf(item, false)
		}
		return out
	case []any:
		// Items differ in optional fields depending on who wrote them.
		return "<array>"
	case string:
		return "<string>"
	case json.Number:
		return "<number>"
	case bool:
		return "<bool>"
	case nil:
		return nil
	}
	return fmt.Sprintf("<%T>", v)
}

func jsonBody(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func (r *contractRun) sub(value, placeholder string) {
	if value != "" {
		r.subs[value] = placeholder
	}
}

func (r *contractRun) record(name, method, path, token, body string, mode bodyMode) response {
	r.t.Helper()
	req, err := http.NewRequest(method, r.baseURL+path, strings.NewReader(body))
	require.NoError(r.t, err)
	if strings.HasPrefix(body, "{") {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	httpRes, err := http.DefaultClient.Do(req)
	require.NoError(r.t, err, name)
	defer func() { _ = httpRes.Body.Close() }()
	raw, err := io.ReadAll(httpRes.Body)
	require.NoError(r.t, err)

	res := response{status: httpRes.StatusCode, headers: httpRes.Header, raw: raw}
	if strings.HasPrefix(httpRes.Header.Get("Content-Type"), "application/json") {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		require.NoError(r.t, dec.Decode(&res.json), "%s: %s", name, raw)
	} else if len(raw) > 0 {
		res.json = fmt.Sprintf("<%d bytes>", len(raw))
	}

	stored, headers := mode(res)
	r.steps = append(r.steps, contractStep{Name: name, Status: res.status, Headers: headers, Body: stored})
	return res
}

func (r *contractRun) str(res response, key string) string {
	r.t.Helper()
	m, ok := res.json.(map[string]any)
	require.True(r.t, ok, "expected an object, got %s", res.raw)
	s, ok := m[key].(string)
	require.True(r.t, ok, "expected string %q in %s", key, res.raw)
	return s
}

func (r *contractRun) num(res response, key string) string {
	r.t.Helper()
	m, ok := res.json.(map[string]any)
	require.True(r.t, ok, "expected an object, got %s", res.raw)
	n, ok := m[key].(json.Number)
	require.True(r.t, ok, "expected number %q in %s", key, res.raw)
	return n.String()
}

var tokenKeys = map[string]bool{"accessToken": true, "refreshToken": true}

// normalise replaces run-specific values with placeholders. It runs once at the
// end, so ids learned late in the scenario still mask earlier responses.
func (r *contractRun) normalise(key string, v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, item := range val {
			out[k] = r.normalise(k, item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = r.normalise(key, item)
		}
		return out
	case json.Number:
		// Ids come from sequences shared with every other run, and times are
		// epoch milliseconds; only their presence is stable. The id used for
		// "does not exist" stays as it is.
		if isIDKey(key) && val.String() != unknownID {
			return "<id>"
		}
		if strings.HasSuffix(key, "At") && val.String() != "0" {
			return "<time>"
		}
		return val
	case string:
		if tokenKeys[key] && val != "" {
			return "<token>"
		}
		if _, err := time.Parse(time.RFC3339Nano, val); err == nil {
			return "<time>"
		}
		if p, ok := r.subs[val]; ok {
			return p
		}
		return r.replaceAll(val)
	}
	return v
}

func isIDKey(key string) bool {
	return key == "id" || strings.HasSuffix(key, "Id") || strings.HasSuffix(key, "ID")
}

func (r *contractRun) replaceAll(s string) string {
	// Longest first, so a username never masks half of its email address.
	keys := make([]string, 0, len(r.subs))
	for k := range r.subs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	for _, k := range keys {
		if len(k) >= 6 { // short numeric ids would mask unrelated digits
			s = strings.ReplaceAll(s, k, r.subs[k])
		}
	}
	// Avatar URLs carry a version derived from the upload time.
	if i := strings.Index(s, "?v="); i >= 0 && strings.Contains(s, "/avatars/") {
		s = s[:i] + "?v=<version>"
	}
	return s
}

func (r *contractRun) compare() {
	r.t.Helper()
	for i := range r.steps {
		r.steps[i].Body = r.normalise("", r.steps[i].Body)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // keep the placeholders readable
	enc.SetIndent("", "  ")
	require.NoError(r.t, enc.Encode(r.steps))
	got := buf.Bytes()

	if os.Getenv("UPDATE_GOLDEN") == "1" {
		require.NoError(r.t, os.MkdirAll(filepath.Dir(goldenPath), 0o755))
		require.NoError(r.t, os.WriteFile(goldenPath, got, 0o644))
		return
	}
	want, err := os.ReadFile(goldenPath)
	require.NoError(r.t, err, "golden file missing; run with UPDATE_GOLDEN=1")
	require.Equal(r.t, string(want), string(got))
}

// testPNG is a small valid image, above the users service's minimum size.
func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for x := range 16 {
		for y := range 16 {
			img.Set(x, y, color.RGBA{uint8(x * 16), uint8(y * 16), 128, 255})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}
