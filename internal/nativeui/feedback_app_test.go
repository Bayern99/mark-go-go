package nativeui

import (
	"context"
	"testing"
	"time"
)

const (
	feedbackAppData = "MGG_TEST_FEEDBACK_APP_DATA"
	feedbackGuard   = 2 * time.Minute
)

type feedbackAppBudget struct {
	remaining time.Duration
	reserve   time.Duration
	margin    time.Duration
	child     time.Duration
	parent    time.Duration
}

func feedbackAppBudgetAt(now, deadline time.Time) feedbackAppBudget {
	remaining := feedbackGuard
	if !deadline.IsZero() {
		remaining = deadline.Sub(now)
	}
	reserve := min(15*time.Second, remaining/4)
	margin := min(10*time.Second, remaining/4)
	return feedbackAppBudget{
		remaining: remaining,
		reserve:   reserve,
		margin:    margin,
		child:     remaining - reserve - margin,
		parent:    remaining - reserve,
	}
}

func TestFeedbackAppBudget(t *testing.T) {
	now := time.Now()
	for _, test := range []struct {
		name      string
		deadline  time.Time
		remaining time.Duration
		reserve   time.Duration
		margin    time.Duration
		child     time.Duration
		parent    time.Duration
	}{
		{name: "no deadline", remaining: 2 * time.Minute, reserve: 15 * time.Second, margin: 10 * time.Second, child: 95 * time.Second, parent: 105 * time.Second},
		{name: "2 minutes", deadline: now.Add(2 * time.Minute), remaining: 2 * time.Minute, reserve: 15 * time.Second, margin: 10 * time.Second, child: 95 * time.Second, parent: 105 * time.Second},
		{name: "31 seconds", deadline: now.Add(31 * time.Second), remaining: 31 * time.Second, reserve: 7750 * time.Millisecond, margin: 7750 * time.Millisecond, child: 15500 * time.Millisecond, parent: 23250 * time.Millisecond},
		{name: "23 seconds", deadline: now.Add(23 * time.Second), remaining: 23 * time.Second, reserve: 5750 * time.Millisecond, margin: 5750 * time.Millisecond, child: 11500 * time.Millisecond, parent: 17250 * time.Millisecond},
		{name: "15 seconds", deadline: now.Add(15 * time.Second), remaining: 15 * time.Second, reserve: 3750 * time.Millisecond, margin: 3750 * time.Millisecond, child: 7500 * time.Millisecond, parent: 11250 * time.Millisecond},
		{name: "2 seconds", deadline: now.Add(2 * time.Second), remaining: 2 * time.Second, reserve: 500 * time.Millisecond, margin: 500 * time.Millisecond, child: time.Second, parent: 1500 * time.Millisecond},
		{name: "0", deadline: now, reserve: 0, margin: 0, child: 0, parent: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := feedbackAppBudgetAt(now, test.deadline)
			want := feedbackAppBudget{remaining: test.remaining, reserve: test.reserve, margin: test.margin, child: test.child, parent: test.parent}
			if got != want {
				t.Fatalf("feedback app budget = %+v, want %+v", got, want)
			}
		})
	}
}

func feedbackTimeout(t *testing.T) time.Duration {
	t.Helper()
	if deadline, ok := t.Deadline(); ok {
		return time.Until(deadline)
	}
	return feedbackGuard
}

func feedbackContext(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithTimeout(t.Context(), feedbackTimeout(t))
}

func waitForFeedbackEvent(t *testing.T, event <-chan struct{}, failure string) {
	t.Helper()
	ctx, cancel := feedbackContext(t)
	defer cancel()
	select {
	case <-event:
	case <-ctx.Done():
		t.Fatal(failure)
	}
}
