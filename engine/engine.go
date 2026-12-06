package main

/*
#include <stdint.h>
#include <stdlib.h>
typedef const char wf_d2_const_char;
*/
import "C"

import (
	"context"
	"log/slog"
	"time"
	"unsafe"

	"github.com/d2lang/d2/lib/log"
)

//export WfD2Render
func WfD2Render(input *C.wf_d2_const_char, length C.int, dark C.int, out **C.char, outLen *C.int) (status C.int) {
	return WfD2RenderCancelable(0, input, length, dark, nil, out, outLen)
}

//export WfD2RenderCancelable
func WfD2RenderCancelable(request C.uint64_t, input *C.wf_d2_const_char, length C.int, dark C.int,
	cancelFlag *C.uint32_t, out **C.char, outLen *C.int) (status C.int) {
	_ = request
	if out == nil || outLen == nil {
		return invalidSource
	}
	*out = nil
	*outLen = 0
	if length < 0 || length > 2048 || (input == nil && length != 0) || (dark != 0 && dark != 1) {
		return invalidSource
	}
	defer func() {
		if recover() != nil {
			status = internalFailure
		}
	}()
	deadlineCtx, deadlineCancel := context.WithTimeout(
		log.With(context.Background(), slog.New(slog.DiscardHandler)), 10*time.Second)
	defer deadlineCancel()
	ctx, stopFlagWatcher := contextForCancelFlag(deadlineCtx, (*uint32)(unsafe.Pointer(cancelFlag)))
	defer stopFlagWatcher()
	select {
	case renderSlot <- struct{}{}:
		defer func() { <-renderSlot }()
	case <-ctx.Done():
		return C.int(statusForContext(ctx))
	}
	svg, code := render(ctx, C.GoStringN((*C.char)(unsafe.Pointer(input)), length), dark != 0)
	if code != renderOK {
		return C.int(code)
	}
	*out = (*C.char)(C.CBytes(svg))
	*outLen = C.int(len(svg))
	return renderOK
}

//export WfD2Free
func WfD2Free(data unsafe.Pointer) {
	C.free(data)
}

func main() {}
