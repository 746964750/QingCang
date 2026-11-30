package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"jijin/internal/store"
)

func TestScheduledTickGeneratesWeeklyOnSunday(t *testing.T) {
	ctx := context.Background()
	st, err := store.OpenAt(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	a := &API{store: st, client: &http.Client{}}
	// 2026-11-29 is a Sunday. The weekly job must run before the weekend
	// early-return, otherwise it would never fire.
	a.scheduledTick(time.Date(2026, 11, 29, 20, 0, 0, 0, time.Local))
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok, _ := st.GetSetting(ctx, "weekly.last"); ok {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("weekly.last was not written on Sunday 20:00")
}
