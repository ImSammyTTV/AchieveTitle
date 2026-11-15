package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// Config copies from Store.Get must not share the Chasing map with the store,
// or a concurrent Update that edits it is a data race (and can crash the app).
func TestStoreGetDoesNotShareChasingMap(t *testing.T) {
	cfg := defaultConfig()
	cfg.Chasing = map[string]string{"1": "a", "2": "b"}
	s := &Store{path: t.TempDir() + "/c.json", cfg: cfg}
	got := s.Get()
	s.Update(func(c *Config) { delete(c.Chasing, "1") })
	if got.Chasing["1"] != "a" {
		t.Fatalf("earlier Get copy changed by Update: %v", got.Chasing)
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 200 {
			_ = s.Get().Chasing["2"]
		}
	}()
	go func() {
		defer wg.Done()
		for range 200 {
			s.Update(func(c *Config) { c.Chasing["2"] = "b" })
		}
	}()
	wg.Wait()
}

// A Twitch validate error other than 401 must not be treated as a valid login
// with an empty user ID.
func TestValidateRejectsNonOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte(`{"status":503,"message":"unavailable"}`))
	}))
	defer srv.Close()
	old := twitchValidateURL
	twitchValidateURL = srv.URL
	defer func() { twitchValidateURL = old }()
	uid, _, _, err := newTwitch().Validate(context.Background(), "tok")
	if err == nil {
		t.Fatalf("want an error, got user %q", uid)
	}
}

// Steam answers HTTP 400 "Requested app has no stats" for games without
// achievements; that means "no achievements" (fallback title), not an error.
func TestAchievementsNoStatsIsNotAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"playerstats":{"error":"Requested app has no stats","success":false}}`))
	}))
	defer srv.Close()
	old := steamAPI
	steamAPI = srv.URL
	defer func() { steamAPI = old }()
	p, err := newSteam().Achievements(context.Background(), "k", "76561198035066303", "480")
	if err != nil || p != nil {
		t.Fatalf("want (nil, nil), got (%v, %v)", p, err)
	}
}
