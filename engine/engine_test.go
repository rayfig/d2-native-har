package main

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/d2lang/d2/lib/log"
)

func testContext() context.Context {
	return log.With(context.Background(), slog.New(slog.DiscardHandler))
}

func heavyTalaSource() string {
	return heavySource("tala")
}

func heavySource(engine string) string {
	var source strings.Builder
	fmt.Fprintf(&source, "vars: { d2-config: { layout-engine: %s } }\n", engine)
	for i := 0; i < 58; i++ {
		fmt.Fprintf(&source, "n%d -> n%d\n", i, (i+17)%59)
	}
	return source.String()
}

func TestDagreAndELKRemainNaturallyBoundedAtInputLimit(t *testing.T) {
	for _, engine := range []string{"dagre", "elk"} {
		t.Run(engine, func(t *testing.T) {
			started := time.Now()
			svg, status := render(testContext(), heavySource(engine), false)
			duration := time.Since(started)
			t.Logf("%s full compile/layout/SVG duration: %v", engine, duration)
			if status != renderOK || len(svg) == 0 {
				t.Fatalf("render = (%d bytes, status %d), want SVG/status 0", len(svg), status)
			}
			if duration > 500*time.Millisecond {
				t.Fatalf("bounded input took %v (>500ms); internal cancellation overlay required", duration)
			}
		})
	}
}

func TestCancelFlagAlreadySetCancelsBeforeRender(t *testing.T) {
	var flag uint32 = 1
	ctx, stop := contextForCancelFlag(testContext(), &flag)
	defer stop()

	if err := ctx.Err(); err != context.Canceled {
		t.Fatalf("ctx.Err() = %v, want context.Canceled", err)
	}
}

func TestCancelFlagStopsActiveTalaRender(t *testing.T) {
	source := heavyTalaSource()
	var flag uint32
	ctx, stop := contextForCancelFlag(testContext(), &flag)
	done := make(chan int, 1)
	go func() {
		_, status := render(ctx, source, false)
		done <- status
	}()

	time.Sleep(100 * time.Millisecond)
	canceledAt := time.Now()
	atomic.StoreUint32(&flag, 1)
	select {
	case status := <-done:
		stop()
		if status != renderCanceled {
			t.Fatalf("render status = %d, want renderCanceled (%d)", status, renderCanceled)
		}
		if latency := time.Since(canceledAt); latency > 500*time.Millisecond {
			t.Fatalf("active render cancellation latency = %v, want <=500ms", latency)
		}
	case <-time.After(2 * time.Second):
		stop()
		t.Fatal("active render did not stop within 2s after cancellation")
	}

	svg, status := render(testContext(), "a -> b", false)
	if status != renderOK || len(svg) == 0 {
		t.Fatalf("render after cancellation = (%d bytes, status %d), want SVG/status 0", len(svg), status)
	}
}

func TestOrdinaryGraphsRenderWithAllEngines(t *testing.T) {
	for _, engine := range []string{"dagre", "elk", "tala"} {
		t.Run(engine, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(testContext(), 10*time.Second)
			defer cancel()
			svg, status := render(ctx, fmt.Sprintf("vars: { d2-config: { layout-engine: %s } }\na -> b -> c", engine), false)
			if status != renderOK || len(svg) == 0 {
				t.Fatalf("render = (%d bytes, status %d), want SVG/status 0", len(svg), status)
			}
		})
	}
}

func TestLabelsPreserveAtSigns(t *testing.T) {
	svg, status := render(testContext(), "quoted: \"联系 @support\"\nbare: 反馈 @help\nleading: \"@team\"", false)
	if status != renderOK {
		t.Fatalf("labels failed to render: status %d", status)
	}
	for _, label := range []string{"联系 @support", "反馈 @help", "@team"} {
		if !strings.Contains(string(svg), label) {
			t.Errorf("SVG is missing label %q", label)
		}
	}
}

func TestDocumentImportsCannotReadOutsideTheDiagram(t *testing.T) {
	for _, source := range []string{"...@missing-qa", "notify: @missing-qa", "box: { item;...@missing-qa }"} {
		if svg, status := render(testContext(), source, false); status != compileFailure || len(svg) != 0 {
			t.Errorf("import %q returned %d bytes and status %d", source, len(svg), status)
		}
	}
}

func TestDeadlineHasDistinctTimeoutStatus(t *testing.T) {
	ctx, cancel := context.WithCancelCause(testContext())
	cancel(context.DeadlineExceeded)
	// WithCancelCause reports Canceled through Err, so use a real expired deadline.
	ctx, deadlineCancel := context.WithDeadline(testContext(), time.Now().Add(-time.Second))
	defer deadlineCancel()
	if got := statusForContext(ctx); got != renderTimeout {
		t.Fatalf("statusForContext(expired) = %d, want renderTimeout (%d)", got, renderTimeout)
	}
}

func TestCancelWatcherStopsBeforeReturning(t *testing.T) {
	var flag uint32
	ctx, stop := contextForCancelFlag(testContext(), &flag)
	stop()
	if err := ctx.Err(); err != context.Canceled {
		t.Fatalf("stop did not release context chain: %v", err)
	}
}
