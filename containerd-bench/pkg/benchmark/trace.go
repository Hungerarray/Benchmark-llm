package benchmark

import (
	"fmt"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/google/uuid"
)

// TraceContext represents a traced benchmark run where all operations share the same trace ID
type TraceContext struct {
	ID        string
	logger    *Logger
	client    *client.Client
	namespace string
}

// generateTraceID creates a unique trace identifier
func generateTraceID() string {
	return uuid.New().String()
}

// timeOperation executes a function and measures its duration
func timeOperation(fn func() error) (time.Duration, error) {
	start := time.Now()
	err := fn()
	duration := time.Since(start)
	return duration, err
}

// logResult logs a timing result with the trace context
func (tc *TraceContext) logResult(operation string, duration time.Duration, metadata map[string]interface{}, err error) {
	result := TimingResult{
		TraceID:    tc.ID,
		Operation:  operation,
		DurationMS: duration.Milliseconds(),
		Timestamp:  time.Now(),
		Metadata:   metadata,
		Status:     "success",
	}

	if err != nil {
		result.Status = "error"
		result.Error = err.Error()
	}

	// Log the result, but don't fail the operation if logging fails
	if logErr := tc.logger.Log(result); logErr != nil {
		fmt.Printf("Warning: failed to log timing result: %v\n", logErr)
	}
}
