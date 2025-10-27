package tracer

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"time"
)

type Tracer struct {
	traceId      string
	sessionCount int

	ctx       context.Context
	ctxCancel context.CancelFunc
	logStream chan string
}

func NewTracer(traceId string) *Tracer {
	ctx, cancel := context.WithCancel(context.Background())

	return &Tracer{
		traceId:      traceId,
		sessionCount: 0,
		logStream:    make(chan string),
		ctx:          ctx,
		ctxCancel:    cancel,
	}
}

func (t *Tracer) NewSession() {
	t.sessionCount += 1
}

func (t *Tracer) ResetSession() {
	t.sessionCount = 0
}

func (t *Tracer) CloseTracer() {
	t.ctxCancel()
}

func (t *Tracer) LogTo(out io.Writer) {
	go func() {
	outer:
		for {
			select {
			case <-t.ctx.Done():
				break outer
			case msg := <-t.logStream:
				io.WriteString(out, msg)
				io.WriteString(out, "\r\n")
			}
		}
		close(t.logStream)
	}()
}

type trace struct {
	traceId   string
	sessionId int
	attrs     map[string]string
	startTime time.Time
	endTime   time.Time
	out       chan<- string
}

func (t *Tracer) StartTrace(attrs map[string]string) *trace {
	return &trace{
		traceId:   t.traceId,
		sessionId: t.sessionCount,
		attrs:     attrs,
		startTime: time.Now(),
		out:       t.logStream,
	}
}

func (t *trace) ResetTrace() {
	t.startTime = time.Now()
}

func (t *trace) StopTrace() {
	t.endTime = time.Now()
}

func (t *trace) Duration() time.Duration {
	return t.endTime.Sub(t.startTime)
}

func (t *trace) EndTrace(success bool) {
	dur := t.Duration()

	out := struct {
		TraceId   string            `json:"trace_id,omitempty"`
		SessionId int               `json:"session_id,omitempty"`
		Attr      map[string]string `json:"attr,omitempty"`
		Duration  string            `json:"duration,omitempty"`
		Success   bool              `json:"success"`
	}{
		TraceId:   t.traceId,
		SessionId: t.sessionId,
		Attr:      t.attrs,
		Success:   success,
		Duration:  dur.String(),
	}
	b, err := json.Marshal(out)
	if err != nil {
		log.Printf("[error] failed to marshal trace json: %v", err)
	}

	t.out <- string(b)

}
