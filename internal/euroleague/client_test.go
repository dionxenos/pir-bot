package euroleague

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func serve(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Client{baseURL: srv.URL, http: srv.Client()}
}

func side(prefix string, players int) string {
	rows := []string{`{"player":{"person":{"code":"` + prefix + `-dnp","name":"DNP"},"positionName":"Guard"},"stats":{"timePlayed":0,"valuation":0}}`}
	for i := range players {
		rows = append(rows, fmt.Sprintf(`{"player":{"person":{"code":"%s%d","name":"X"},"positionName":"Center"},"stats":{"timePlayed":397.0,"valuation":-1.0}}`, prefix, i))
	}
	return `{"players":[` + strings.Join(rows, ",") + `]}`
}

func TestAppearances(t *testing.T) {
	calls := 0
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		if calls++; calls == 1 { // a temporary failure is retried
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		fmt.Fprintf(w, `{"local":%s,"road":%s}`, side("h", 5), side("r", 6))
	})
	apps, err := c.Appearances(context.Background(), "E2026", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 11 {
		t.Fatalf("got %d appearances, want 11", len(apps))
	}
	if want := (Appearance{"h0", "X", "Center", true, 397, -1}); apps[0] != want {
		t.Errorf("got %+v, want %+v", apps[0], want)
	}
	if apps[10].Home {
		t.Error("road player marked as home")
	}
}

func TestAppearancesRejectsUnfinishedBoxScore(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"local":%s,"road":{"players":[]}}`, side("h", 5))
	})
	if _, err := c.Appearances(context.Background(), "E2026", 1); err == nil {
		t.Fatal("expected an error")
	}
}

func TestPermanentErrorIsNotRetried(t *testing.T) {
	calls := 0
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) { calls++; w.WriteHeader(http.StatusNotFound) })
	if _, err := c.Games(context.Background(), "E2026"); err == nil || calls != 1 {
		t.Fatalf("err = %v after %d calls, want an error after 1", err, calls)
	}
}

func TestRateLimitWaitIsHonoured(t *testing.T) {
	calls := 0
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		if calls++; calls == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, `{"data":[],"total":0}`)
	})
	start := time.Now()
	if _, err := c.Games(context.Background(), "E2026"); err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(start); waited < time.Second {
		t.Errorf("retried after %s, want at least 1s", waited)
	}
}
