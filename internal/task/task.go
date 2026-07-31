package task

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type Status string
type AttemptStatus string

const (
	DefaultTimeoutSeconds = 60
	MinTimeoutSeconds     = 1
	MaxTimeoutSeconds     = 3600

	StatusPending   Status = "PENDING"
	StatusRunning   Status = "RUNNING"
	StatusRetrying  Status = "RETRYING"
	StatusSucceeded Status = "SUCCEEDED"
	StatusFailed    Status = "FAILED"
	StatusCancelled Status = "CANCELLED"

	AttemptRunning   AttemptStatus = "RUNNING"
	AttemptSucceeded AttemptStatus = "SUCCEEDED"
	AttemptFailed    AttemptStatus = "FAILED"
	AttemptTimedOut  AttemptStatus = "TIMED_OUT"
	AttemptAbandoned AttemptStatus = "ABANDONED"
	AttemptCancelled AttemptStatus = "CANCELLED"
)

func ParseAttemptStatus(value string) (AttemptStatus, error) {
	status := AttemptStatus(value)
	switch status {
	case AttemptRunning, AttemptSucceeded, AttemptFailed, AttemptTimedOut, AttemptAbandoned, AttemptCancelled:
		return status, nil
	default:
		return "", fmt.Errorf("invalid attempt status %q", value)
	}
}

func ParseStatus(value string) (Status, error) {
	status := Status(value)
	switch status {
	case StatusPending, StatusRunning, StatusRetrying, StatusSucceeded, StatusFailed, StatusCancelled:
		return status, nil
	default:
		return "", fmt.Errorf("invalid task status %q", value)
	}
}

type Task struct {
	ID                      string          `json:"id"`
	Type                    string          `json:"type"`
	Payload                 json.RawMessage `json:"payload"`
	Status                  Status          `json:"status"`
	ErrorMessage            *string         `json:"error_message"`
	CreatedAt               time.Time       `json:"created_at"`
	UpdatedAt               time.Time       `json:"updated_at"`
	StartedAt               *time.Time      `json:"started_at"`
	CompletedAt             *time.Time      `json:"completed_at"`
	AttemptCount            int             `json:"attempt_count"`
	MaxRetries              int             `json:"max_retries"`
	NextAttemptAt           *time.Time      `json:"next_attempt_at"`
	WorkerID                *string         `json:"worker_id"`
	TimeoutSeconds          int             `json:"timeout_seconds"`
	CancellationRequestedAt *time.Time      `json:"cancellation_requested_at"`
}

type Attempt struct {
	ID             string        `json:"id"`
	TaskID         string        `json:"task_id"`
	AttemptNumber  int           `json:"attempt_number"`
	WorkerID       *string       `json:"worker_id"`
	WorkerHostname *string       `json:"worker_hostname"`
	TimeoutSeconds int           `json:"timeout_seconds"`
	Status         AttemptStatus `json:"status"`
	StartedAt      time.Time     `json:"started_at"`
	CompletedAt    *time.Time    `json:"completed_at"`
	DurationMS     *int64        `json:"duration_ms"`
	ErrorMessage   *string       `json:"error_message"`
	CreatedAt      time.Time     `json:"created_at"`
	UpdatedAt      time.Time     `json:"updated_at"`
}

func (a Attempt) Validate() error {
	if a.AttemptNumber < 1 {
		return errors.New("attempt_number must be positive")
	}
	if _, err := ParseAttemptStatus(string(a.Status)); err != nil {
		return err
	}
	if a.DurationMS != nil && *a.DurationMS < 0 {
		return errors.New("duration_ms must not be negative")
	}
	return nil
}

type CreateRequest struct {
	Type           string          `json:"type"`
	Payload        json.RawMessage `json:"payload"`
	MaxRetries     int             `json:"max_retries"`
	TimeoutSeconds *int            `json:"timeout_seconds"`
}

type SleepPayload struct {
	DurationSeconds int `json:"duration_seconds"`
}

type FlakyPayload struct {
	FailUntilAttempt int `json:"fail_until_attempt"`
	DurationSeconds  int `json:"duration_seconds"`
}

type AlwaysFailPayload struct {
	DurationSeconds int `json:"duration_seconds"`
}

func (r CreateRequest) Validate() error {
	if r.MaxRetries < 0 || r.MaxRetries > 10 {
		return errors.New("max_retries must be an integer between 0 and 10")
	}
	if r.TimeoutSeconds != nil && (*r.TimeoutSeconds < MinTimeoutSeconds || *r.TimeoutSeconds > MaxTimeoutSeconds) {
		return errors.New("timeout_seconds must be an integer between 1 and 3600")
	}
	switch r.Type {
	case "sleep":
		_, err := ParseSleepPayload(r.Payload)
		return err
	case "flaky":
		_, err := ParseFlakyPayload(r.Payload)
		return err
	case "always_fail":
		_, err := ParseAlwaysFailPayload(r.Payload)
		return err
	default:
		return errors.New(`type must be "sleep", "flaky", or "always_fail"`)
	}
}

func ParseSleepPayload(payload json.RawMessage) (SleepPayload, error) {
	var value SleepPayload
	if len(payload) == 0 {
		return value, errors.New("payload is required")
	}
	if err := json.Unmarshal(payload, &value); err != nil {
		return value, errors.New("payload must be a JSON object")
	}
	if value.DurationSeconds < 1 || value.DurationSeconds > 30 {
		return value, errors.New("duration_seconds must be an integer between 1 and 30")
	}
	return value, nil
}

func ParseFlakyPayload(payload json.RawMessage) (FlakyPayload, error) {
	value := FlakyPayload{DurationSeconds: 1}
	if len(payload) == 0 {
		return value, errors.New("payload is required")
	}
	if err := json.Unmarshal(payload, &value); err != nil {
		return value, errors.New("payload must be a JSON object")
	}
	if value.FailUntilAttempt < 1 || value.FailUntilAttempt > 11 {
		return value, errors.New("fail_until_attempt must be an integer between 1 and 11")
	}
	if value.DurationSeconds < 0 || value.DurationSeconds > 30 {
		return value, errors.New("duration_seconds must be an integer between 0 and 30")
	}
	if value.DurationSeconds == 0 {
		value.DurationSeconds = 1
	}
	return value, nil
}

func ParseAlwaysFailPayload(payload json.RawMessage) (AlwaysFailPayload, error) {
	value := AlwaysFailPayload{DurationSeconds: 1}
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	if err := json.Unmarshal(payload, &value); err != nil {
		return value, errors.New("payload must be a JSON object")
	}
	if value.DurationSeconds < 0 || value.DurationSeconds > 30 {
		return value, errors.New("duration_seconds must be an integer between 0 and 30")
	}
	if value.DurationSeconds == 0 {
		value.DurationSeconds = 1
	}
	return value, nil
}

type SleepFunc func(context.Context, time.Duration) error

func Execute(ctx context.Context, value Task, sleep SleepFunc) error {
	switch value.Type {
	case "sleep":
		payload, err := ParseSleepPayload(value.Payload)
		if err != nil {
			return err
		}
		return sleep(ctx, time.Duration(payload.DurationSeconds)*time.Second)
	case "flaky":
		payload, err := ParseFlakyPayload(value.Payload)
		if err != nil {
			return err
		}
		if err := sleep(ctx, time.Duration(payload.DurationSeconds)*time.Second); err != nil {
			return err
		}
		if value.AttemptCount <= payload.FailUntilAttempt {
			return fmt.Errorf("simulated failure through attempt %d", payload.FailUntilAttempt)
		}
		return nil
	case "always_fail":
		payload, err := ParseAlwaysFailPayload(value.Payload)
		if err != nil {
			return err
		}
		if err := sleep(ctx, time.Duration(payload.DurationSeconds)*time.Second); err != nil {
			return err
		}
		return errors.New("simulated persistent failure")
	default:
		return fmt.Errorf("unsupported task type %q", value.Type)
	}
}

// Backoff uses the number of the attempt that just failed. Attempt 1 waits
// baseDelay, attempt 2 waits twice baseDelay, and so on, capped at maxDelay.
func Backoff(attemptCount int, baseDelay, maxDelay time.Duration) time.Duration {
	if attemptCount < 1 {
		attemptCount = 1
	}
	delay := baseDelay
	for attempt := 1; attempt < attemptCount && delay < maxDelay; attempt++ {
		if delay > maxDelay/2 {
			return maxDelay
		}
		delay *= 2
	}
	if delay > maxDelay {
		return maxDelay
	}
	return delay
}
