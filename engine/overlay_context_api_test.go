package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/d2lang/d2/d2graph"
	"github.com/d2lang/d2/d2layouts/d2dagrelayout"
	"github.com/d2lang/d2/d2lib"
	"github.com/d2lang/d2/d2renderers/d2svg"
	"github.com/d2lang/d2/lib/textmeasure"
	"github.com/d2lang/dagro"
	"github.com/d2lang/elk-go"
)

type nthErrContext struct {
	context.Context
	cancelAt int32
	calls    atomic.Int32
}

func (ctx *nthErrContext) Err() error {
	if ctx.calls.Add(1) >= ctx.cancelAt {
		return context.Canceled
	}
	return nil
}

func (ctx *nthErrContext) Done() <-chan struct{} { return nil }

func TestDagroLayoutContextCancelsInsidePipeline(t *testing.T) {
	g := dagro.NewGraph(dagro.GraphOptions{Multigraph: true}).SetGraph(dagro.Attrs{})
	for i := 0; i < 40; i++ {
		id := fmt.Sprintf("n%d", i)
		g.SetNode(id, dagro.Attrs{"width": float64(40), "height": float64(30)})
		if i > 0 {
			g.SetEdge(fmt.Sprintf("n%d", i-1), id, dagro.Attrs{}, fmt.Sprintf("e%d", i))
		}
	}
	ctx := &nthErrContext{Context: context.Background(), cancelAt: 3}
	err := dagro.LayoutContext(ctx, g)
	if !errors.Is(err, context.Canceled) || ctx.calls.Load() < 3 {
		t.Fatalf("LayoutContext error=%v Err calls=%d, want internal cancellation at call 3", err, ctx.calls.Load())
	}
}

func TestELKLayoutJSONContextCancelsInsideEngine(t *testing.T) {
	input := []byte(`{"id":"root","children":[{"id":"a"},{"id":"b"},{"id":"c"},{"id":"d"}],"edges":[{"id":"e1","sources":["a"],"targets":["b"]},{"id":"e2","sources":["b"],"targets":["c"]}]}`)
	ctx := &nthErrContext{Context: context.Background(), cancelAt: 4}
	_, err := elk.LayoutJSONContext(ctx, input)
	if !errors.Is(err, context.Canceled) || ctx.calls.Load() < 4 {
		t.Fatalf("LayoutJSONContext error=%v Err calls=%d, want internal cancellation at call 4", err, ctx.calls.Load())
	}
}

func TestSVGRenderContextCancelsInsideObjectLoop(t *testing.T) {
	var source strings.Builder
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&source, "n%d -> n%d\n", i, i+1)
	}
	ruler, err := textmeasure.NewRuler()
	if err != nil {
		t.Fatal(err)
	}
	diagram, _, err := d2lib.Compile(testContext(), source.String(), &d2lib.CompileOptions{
		Ruler: ruler,
		LayoutResolver: func(string) (d2graph.LayoutGraph, error) {
			return d2dagrelayout.DefaultLayout, nil
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := &nthErrContext{Context: context.Background(), cancelAt: 3}
	started := time.Now()
	_, err = d2svg.RenderContext(ctx, diagram, nil)
	if !errors.Is(err, context.Canceled) || ctx.calls.Load() < 3 {
		t.Fatalf("RenderContext error=%v Err calls=%d, want internal cancellation at call 3", err, ctx.calls.Load())
	}
	if time.Since(started) > time.Second {
		t.Fatal("internal SVG cancellation did not return promptly")
	}
}
