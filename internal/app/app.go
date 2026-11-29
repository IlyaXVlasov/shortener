package app

import (
	"encoding/json"
	"net/http"
	"strings"

	"shortener/internal/auth"
	"shortener/internal/storage"
)

type App struct {
	store *storage.Memory
	base  string
}

func New(store *storage.Memory, base string) *App {
	return &App{store: store, base: base}
}

func (a *App) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/shorten", a.Shorten)
	mux.HandleFunc("/api/user/urls", a.UserURLs)
	mux.HandleFunc("/", a.Redirect)
}

type shortenReq struct {
	URL string `json:"url"`
}

type shortenResp struct {
	Result string `json:"result"`
}

func (a *App) Shorten(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req shortenReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad json body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.URL) == "" {
		http.Error(w, "url is required", http.StatusBadRequest)
		return
	}

	userID, err := auth.ParseCookie(r)
	switch {
	case err == auth.ErrBadFormat:
		// cookie есть, но id в ней нет — не пустим
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	case err == auth.ErrNoCookie || err == auth.ErrBadSign:
		userID = auth.NewUserID()
		http.SetCookie(w, auth.MakeCookie(userID))
	}

	short := a.store.Add(req.URL, userID, a.base)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(shortenResp{Result: short})
}

func (a *App) Redirect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	id := strings.TrimPrefix(r.URL.Path, "/")
	if id == "" || strings.HasPrefix(id, "api/") {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	original, ok := a.store.Lookup(id)
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	http.Redirect(w, r, original, http.StatusTemporaryRedirect)
}

func (a *App) UserURLs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	userID, err := auth.ParseCookie(r)
	switch {
	case err == auth.ErrBadFormat:
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	case err == auth.ErrNoCookie || err == auth.ErrBadSign:
		// новый пользователь — выдаём cookie, ссылок у него ещё нет
		userID = auth.NewUserID()
		http.SetCookie(w, auth.MakeCookie(userID))
		w.WriteHeader(http.StatusNoContent)
		return
	}

	urls := a.store.ListForUser(userID)
	if len(urls) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(urls)
}