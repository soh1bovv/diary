package app

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"diary/internal/db"

	"golang.org/x/crypto/bcrypt"
)

// testApp — приложение на временной базе с HTTP-сервером.
type testApp struct {
	*App
	srv *httptest.Server
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	loc, _ := time.LoadLocation("Asia/Dushanbe")
	a, err := New(db.OpenTest(t), loc, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.Auth.Cost = bcrypt.MinCost
	srv := httptest.NewServer(a.Server.Handler())
	t.Cleanup(srv.Close)
	return &testApp{App: a, srv: srv}
}

// client — браузер одного пользователя с cookie.
type client struct {
	t    *testing.T
	base string
	hc   *http.Client
	csrf string
}

func (ta *testApp) newClient(t *testing.T) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: ta.srv.URL, hc: &http.Client{Jar: jar}}
}

var csrfRe = regexp.MustCompile(`name="csrf" (?:content|value)="([0-9a-f]{64})"`)

func (c *client) get(path string) (int, string) {
	c.t.Helper()
	res, err := c.hc.Get(c.base + path)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if m := csrfRe.FindStringSubmatch(string(b)); m != nil {
		c.csrf = m[1]
	}
	return res.StatusCode, string(b)
}

// post отправляет форму как fetch из JS (ответ JSON).
func (c *client) post(path string, form url.Values) (int, string) {
	c.t.Helper()
	if c.csrf == "" {
		c.get("/login")
	}
	req, _ := http.NewRequest("POST", c.base+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Requested-With", "fetch")
	req.Header.Set("X-CSRF-Token", c.csrf)
	res, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// postMultipart отправляет форму как multipart/form-data (FormData из JS).
func (c *client) postMultipart(path string, fields map[string][]string) (int, string) {
	c.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, vs := range fields {
		for _, v := range vs {
			w.WriteField(k, v)
		}
	}
	w.Close()
	req, _ := http.NewRequest("POST", c.base+path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-Requested-With", "fetch")
	req.Header.Set("X-CSRF-Token", c.csrf)
	res, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// postForm отправляет обычную HTML-форму (с полем csrf).
func (c *client) postForm(path string, form url.Values) (int, string) {
	c.t.Helper()
	if c.csrf == "" {
		c.get("/login")
	}
	form.Set("csrf", c.csrf)
	res, err := c.hc.PostForm(c.base+path, form)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if m := csrfRe.FindStringSubmatch(string(b)); m != nil {
		c.csrf = m[1]
	}
	return res.StatusCode, string(b)
}

// signup создаёт пользователя напрямую и входит под ним.
func (ta *testApp) signup(t *testing.T, name string) (*client, int64) {
	t.Helper()
	u, err := ta.Auth.CreateUser(t.Context(), name, "password123")
	if err != nil {
		t.Fatal(err)
	}
	c := ta.newClient(t)
	c.get("/login")
	if code, _ := c.postForm("/login", url.Values{"name": {name}, "password": {"password123"}}); code != 200 {
		t.Fatalf("вход %s: код %d", name, code)
	}
	return c, u.ID
}
