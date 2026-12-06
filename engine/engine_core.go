package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/d2lang/d2/d2graph"
	"github.com/d2lang/d2/d2layouts/d2dagrelayout"
	"github.com/d2lang/d2/d2layouts/d2elklayout"
	"github.com/d2lang/d2/d2layouts/d2talalayout"
	"github.com/d2lang/d2/d2lib"
	"github.com/d2lang/d2/d2renderers/d2svg"
	"github.com/d2lang/d2/lib/memfs"
	"github.com/d2lang/d2/lib/textmeasure"
)

const (
	renderOK = iota
	invalidSource
	compileFailure
	renderFailure
	invalidOutput
	internalFailure
	renderCanceled
	renderTimeout
)

var renderSlot = make(chan struct{}, 1)

func contextForCancelFlag(parent context.Context, flag *uint32) (context.Context, func()) {
	ctx, cancel := context.WithCancel(parent)
	if flag == nil {
		return ctx, cancel
	}
	if atomic.LoadUint32(flag) != 0 {
		cancel()
		return ctx, cancel
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	var once sync.Once
	go func() {
		defer close(done)
		ticker := time.NewTicker(250 * time.Microsecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if atomic.LoadUint32(flag) != 0 {
					cancel()
					return
				}
			case <-ctx.Done():
				return
			case <-stop:
				return
			}
		}
	}()
	return ctx, func() {
		once.Do(func() { close(stop) })
		<-done
		cancel()
	}
}

func statusForContext(ctx context.Context) int {
	if errors.Is(ctx.Err(), context.Canceled) {
		return renderCanceled
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return renderTimeout
	}
	return renderFailure
}

func layout(engine string) (d2graph.LayoutGraph, error) {
	switch engine {
	case "dagre":
		return d2dagrelayout.DefaultLayout, nil
	case "elk":
		return d2elklayout.DefaultLayout, nil
	case "tala":
		return d2talalayout.DefaultLayout, nil
	default:
		return nil, errors.New("unknown layout")
	}
}

func router(engine string) (d2graph.RouteEdges, error) {
	if engine == "tala" {
		return d2talalayout.RouteEdges, nil
	}
	return nil, nil
}

func render(ctx context.Context, source string, dark bool) ([]byte, int) {
	if ctx.Err() != nil {
		return nil, statusForContext(ctx)
	}
	lines := strings.ReplaceAll(source, "\r\n", "\n")
	if !utf8.ValidString(source) || strings.Count(lines, "\n")+strings.Count(lines, "\r") >= 64 {
		return nil, invalidSource
	}
	files, err := memfs.New(map[string]string{"index": source})
	if err != nil {
		return nil, internalFailure
	}
	ruler, err := textmeasure.NewRuler()
	if err != nil {
		return nil, internalFailure
	}
	opts := &d2lib.CompileOptions{FS: files, InputPath: "index", UTF16Pos: true, LayoutReuse: true,
		Ruler: ruler, LayoutResolver: layout, RouterResolver: router}
	var themeID int64
	if dark {
		themeID = 200
	}
	noXML := true
	svgOpts := &d2svg.RenderOpts{ThemeID: &themeID, NoXMLTag: &noXML}
	diagram, _, err := d2lib.Compile(ctx, source, opts, svgOpts)
	if err != nil {
		if ctx.Err() != nil {
			return nil, statusForContext(ctx)
		}
		return nil, compileFailure
	}
	if ctx.Err() != nil {
		return nil, statusForContext(ctx)
	}
	diagram.Layers, diagram.Scenarios, diagram.Steps = nil, nil, nil
	svg, err := d2svg.RenderContext(ctx, diagram, svgOpts)
	if ctx.Err() != nil {
		return nil, statusForContext(ctx)
	}
	if err != nil {
		return nil, renderFailure
	}
	if !bytes.HasPrefix(svg, []byte("<svg")) || len(svg) > 512*1024 {
		return nil, invalidOutput
	}
	return svg, renderOK
}
