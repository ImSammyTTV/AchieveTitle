package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSteamNetworkErrorHidesKey(t *testing.T) {
	old := steamAPI
	steamAPI = "http://127.0.0.1:1"
	defer func() { steamAPI = old }()
	_, _, err := newSteam().CurrentGame(context.Background(), "SECRETKEY", "7")
	if err == nil || strings.Contains(err.Error(), "SECRETKEY") || strings.Contains(err.Error(), "key=") {
		t.Fatalf("error: %v", err)
	}
}

func TestChatRepliesWithNothingToShow(t *testing.T) {
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]string
		json.NewDecoder(r.Body).Decode(&b)
		sent = b["message"]
		w.Write([]byte(`{"data":[{"is_sent":true}]}`))
	}))
	defer srv.Close()
	old := twitchAPI
	twitchAPI = srv.URL
	defer func() { twitchAPI = old }()

	cfg := defaultConfig()
	cfg.TwitchLogin = "streamer"
	w := newWorker(&Store{cfg: cfg})
	c := newChat(w.store, w)
	reply := func(p *Progress, text string) string {
		w.game, w.prog, sent = "G", p, ""
		var ev chatEvent
		ev.Message.Text = text
		clear(c.lastUsed)
		c.handle(context.Background(), cfg, chatAccount{userID: "200"}, ev)
		return sent
	}
	done := &Progress{Total: 2, Unlocked: 2, Achievements: []Achievement{{Name: "A", Achieved: true}}}
	none := &Progress{Total: 1, Achievements: []Achievement{{Name: "B"}}}
	noRarity := &Progress{Total: 2, Unlocked: 1, Achievements: []Achievement{{Name: "A", Achieved: true}, {Name: "B"}}}
	for _, tc := range []struct {
		p         *Progress
		cmd, want string
	}{
		{done, "!next", "🏆 streamer has unlocked every achievement in G!"},
		{none, "!next", "Steam has no rarity data for G, so there's no next hunt to suggest."},
		{none, "!last", "streamer hasn't unlocked any achievements in G yet."},
		{none, "!rarest", "streamer hasn't unlocked any achievements in G yet."},
		{noRarity, "!rarest", "Steam has no rarity data for G."},
		{none, "!remaining", "🎯 1 achievement left in G. Easiest one left: B"},
	} {
		if got := reply(tc.p, tc.cmd); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.cmd, got, tc.want)
		}
	}
}

func TestStoreUpdateLeavesEarlierCopiesAlone(t *testing.T) {
	s := &Store{path: filepath.Join(t.TempDir(), "config.json"), cfg: defaultConfig()}
	s.cfg.Chasing = map[string]string{"1": "a"}
	before := s.Get()
	if err := s.Update(func(c *Config) { delete(c.Chasing, "1") }); err != nil {
		t.Fatal(err)
	}
	if before.Chasing["1"] != "a" || len(s.Get().Chasing) != 0 {
		t.Fatalf("before %v, after %v", before.Chasing, s.Get().Chasing)
	}
}

func TestStoreSaveReplacesFileCleanly(t *testing.T) {
	dir := t.TempDir()
	s := &Store{path: filepath.Join(dir, "config.json"), cfg: defaultConfig()}
	for _, title := range []string{"first", "second"} {
		if err := s.Update(func(c *Config) { c.CustomTitle = title }); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(s.path)
	var got Config
	if err != nil || json.Unmarshal(b, &got) != nil || got.CustomTitle != "second" {
		t.Fatalf("saved config: %v %q", err, got.CustomTitle)
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Fatalf("temporary files left behind: %v", files)
	}
}
