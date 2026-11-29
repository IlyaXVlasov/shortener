package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shortener/internal/auth"
	"shortener/internal/storage"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	New(storage.New(), "http://localhost:8080").RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// клиент, который не идёт по редиректам сам
func noRedirectClient() *http.Client {
	return &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func shorten(t *testing.T, srv *httptest.Server, url string, cookie *http.Cookie) (string, int, *http.Response) {
	t.Helper()
	body := bytes.NewBufferString(`{"url":"` + url + `"}`)
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/shorten", body)
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var out struct {
		Result string `json:"result"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	return out.Result, resp.StatusCode, resp
}

func TestShortenReturnsResultAndSetsCookie(t *testing.T) {
	srv := newTestServer(t)

	result, code, resp := shorten(t, srv, "https://example.com/some/long/path", nil)

	if code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", code)
	}
	if !strings.HasPrefix(result, "http://localhost:8080/") {
		t.Errorf("result = %q, want short url", result)
	}

	var c *http.Cookie
	for _, ck := range resp.Cookies() {
		if ck.Name == auth.CookieName {
			c = ck
		}
	}
	if c == nil {
		t.Fatal("expected user_id cookie for new user")
	}

	// подпись в выданной cookie должна проходить проверку
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/", nil)
	req.AddCookie(c)
	if _, err := auth.ParseCookie(req); err != nil {
		t.Errorf("issued cookie is not valid: %v", err)
	}
}

func TestRedirectToOriginal(t *testing.T) {
	srv := newTestServer(t)

	result, _, _ := shorten(t, srv, "https://example.com/some/long/path", nil)
	id := result[strings.LastIndex(result, "/")+1:]

	resp, err := noRedirectClient().Get(srv.URL + "/" + id)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusTemporaryRedirect {
		t.Errorf("status = %d, want 307", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != "https://example.com/some/long/path" {
		t.Errorf("Location = %q", loc)
	}
}

func TestRedirectUnknownID(t *testing.T) {
	srv := newTestServer(t)

	resp, err := noRedirectClient().Get(srv.URL + "/zzzzzz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", resp.StatusCode)
	}
}

func TestUserURLsEmptyReturns204(t *testing.T) {
	srv := newTestServer(t)

	resp, err := http.Get(srv.URL + "/api/user/urls")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("status = %d, want 204", resp.StatusCode)
	}
}

func TestUserURLsList(t *testing.T) {
	srv := newTestServer(t)

	ck := auth.MakeCookie("user-1")
	shorten(t, srv, "https://example.com/a", ck)
	shorten(t, srv, "https://example.com/b", ck)

	// чужой пользователь не должен видеть наши ссылки
	other := auth.MakeCookie("user-2")
	shorten(t, srv, "https://example.com/private", other)

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/user/urls", nil)
	req.AddCookie(ck)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var urls []struct {
		ShortURL    string `json:"short_url"`
		OriginalURL string `json:"original_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&urls); err != nil {
		t.Fatal(err)
	}
	if len(urls) != 2 {
		t.Fatalf("got %d urls, want 2", len(urls))
	}
	for _, u := range urls {
		if u.ShortURL == "" || u.OriginalURL == "" {
			t.Errorf("bad item in list: %+v", u)
		}
	}
}

func TestTamperedCookieGetsNewOne(t *testing.T) {
	srv := newTestServer(t)

	ck := auth.MakeCookie("user-1")
	parts := strings.SplitN(ck.Value, ":", 2)
	ck.Value = parts[0] + ":0000000000000000000000000000000000000000000000000000000000000000"

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/user/urls", nil)
	req.AddCookie(ck)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("status = %d, want 204", resp.StatusCode)
	}

	var fresh *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == auth.CookieName {
			fresh = c
		}
	}
	if fresh == nil || fresh.Value == ck.Value {
		t.Error("expected a new valid cookie after tampered one")
	}
}

func TestBadCookieFormatReturns401(t *testing.T) {
	srv := newTestServer(t)

	cases := []string{"", "no-colon-here", ":only-signature"}
	for _, v := range cases {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/user/urls", nil)
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: v})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()

		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("cookie %q: status = %d, want 401", v, resp.StatusCode)
		}
	}
}

func TestShortenBadRequests(t *testing.T) {
	srv := newTestServer(t)

	// невалидный json
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/shorten", strings.NewReader("not json"))
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("bad json: status = %d, want 400", resp.StatusCode)
	}

	// пустое поле url
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/api/shorten", strings.NewReader(`{"url":""}`))
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("empty url: status = %d, want 400", resp.StatusCode)
	}

	// не тот метод
	req, _ = http.NewRequest(http.MethodGet, srv.URL+"/api/shorten", nil)
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("wrong method: status = %d, want 405", resp.StatusCode)
	}
}