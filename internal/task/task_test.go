package task

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCreateRequestValidate(t *testing.T) {
	tests := []struct {
		name    string
		request CreateRequest
		wantErr bool
	}{
		{"valid", CreateRequest{Type: "sleep", Payload: json.RawMessage(`{"duration_seconds":5}`)}, false},
		{"unsupported type", CreateRequest{Type: "email", Payload: json.RawMessage(`{"duration_seconds":5}`)}, true},
		{"too short", CreateRequest{Type: "sleep", Payload: json.RawMessage(`{"duration_seconds":0}`)}, true},
		{"too long", CreateRequest{Type: "sleep", Payload: json.RawMessage(`{"duration_seconds":31}`)}, true},
		{"fractional", CreateRequest{Type: "sleep", Payload: json.RawMessage(`{"duration_seconds":1.5}`)}, true},
		{"missing payload", CreateRequest{Type: "sleep"}, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.request.Validate(); (got != nil) != test.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", got, test.wantErr)
			}
		})
	}
}

func TestParseStatus(t *testing.T) {
	for _, value := range []string{"PENDING", "RUNNING", "RETRYING", "SUCCEEDED", "FAILED", "CANCELLED"} {
		if _, err := ParseStatus(value); err != nil {
			t.Errorf("ParseStatus(%q): %v", value, err)
		}
	}
	if _, err := ParseStatus("PAUSED"); err == nil {
		t.Fatal("ParseStatus(PAUSED) expected an error")
	}
}

func TestParseAttemptStatus(t *testing.T) {
	for _, value := range []string{"RUNNING", "SUCCEEDED", "FAILED", "TIMED_OUT", "ABANDONED", "CANCELLED"} {
		if _, err := ParseAttemptStatus(value); err != nil {
			t.Errorf("ParseAttemptStatus(%q): %v", value, err)
		}
	}
	if _, err := ParseAttemptStatus("RETRYING"); err == nil {
		t.Fatal("task-level RETRYING was accepted as an attempt outcome")
	}
}

func TestAttemptNullableFieldsSerializeAsNull(t *testing.T) {
	encoded, err := json.Marshal(Attempt{Status: AttemptRunning})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"worker_id":null`, `"completed_at":null`, `"duration_ms":null`, `"error_message":null`} {
		if !strings.Contains(string(encoded), field) {
			t.Fatalf("attempt JSON %s does not contain %s", encoded, field)
		}
	}
}

func TestAttemptValidation(t *testing.T) {
	negative := int64(-1)
	for _, value := range []Attempt{
		{AttemptNumber: 0, Status: AttemptRunning},
		{AttemptNumber: 1, Status: "UNKNOWN"},
		{AttemptNumber: 1, Status: AttemptSucceeded, DurationMS: &negative},
	} {
		if err := value.Validate(); err == nil {
			t.Fatalf("invalid attempt accepted: %#v", value)
		}
	}
	zero := int64(0)
	if err := (Attempt{AttemptNumber: 1, Status: AttemptSucceeded, DurationMS: &zero}).Validate(); err != nil {
		t.Fatalf("valid attempt rejected: %v", err)
	}
}

func TestMaxRetriesValidation(t *testing.T) {
	payload := json.RawMessage(`{"duration_seconds":1}`)
	for _, retries := range []int{0, 1, 10} {
		if err := (CreateRequest{Type: "sleep", Payload: payload, MaxRetries: retries}).Validate(); err != nil {
			t.Errorf("max_retries %d rejected: %v", retries, err)
		}
	}
	for _, retries := range []int{-1, 11} {
		if err := (CreateRequest{Type: "sleep", Payload: payload, MaxRetries: retries}).Validate(); err == nil {
			t.Errorf("max_retries %d was accepted", retries)
		}
	}
}

func TestFlakyPayloadValidation(t *testing.T) {
	value, err := ParseFlakyPayload(json.RawMessage(`{"fail_until_attempt":2}`))
	if err != nil {
		t.Fatal(err)
	}
	if value.FailUntilAttempt != 2 || value.DurationSeconds != 1 {
		t.Fatalf("unexpected payload: %#v", value)
	}
	for _, payload := range []string{
		`{"fail_until_attempt":0}`,
		`{"fail_until_attempt":12}`,
		`{"fail_until_attempt":2,"duration_seconds":31}`,
	} {
		if _, err := ParseFlakyPayload(json.RawMessage(payload)); err == nil {
			t.Errorf("invalid payload accepted: %s", payload)
		}
	}
}

func TestFlakyTaskFailsUntilConfiguredAttempt(t *testing.T) {
	value := Task{
		Type:    "flaky",
		Payload: json.RawMessage(`{"fail_until_attempt":2,"duration_seconds":0}`),
	}
	noSleep := func(context.Context, time.Duration) error { return nil }
	for attempt := 1; attempt <= 3; attempt++ {
		value.AttemptCount = attempt
		err := Execute(context.Background(), value, noSleep)
		if attempt <= 2 && err == nil {
			t.Errorf("attempt %d succeeded, want failure", attempt)
		}
		if attempt == 3 && err != nil {
			t.Errorf("attempt 3 failed: %v", err)
		}
	}
}

func TestAlwaysFailTask(t *testing.T) {
	value := Task{Type: "always_fail", Payload: json.RawMessage(`{"duration_seconds":0}`), AttemptCount: 1}
	err := Execute(context.Background(), value, func(context.Context, time.Duration) error { return nil })
	if err == nil {
		t.Fatal("always_fail task succeeded")
	}
}

func TestBackoff(t *testing.T) {
	base, maximum := 2*time.Second, 10*time.Second
	tests := []struct {
		attempt int
		want    time.Duration
	}{
		{1, 2 * time.Second},
		{2, 4 * time.Second},
		{3, 8 * time.Second},
		{4, 10 * time.Second},
		{10, 10 * time.Second},
	}
	for _, test := range tests {
		if got := Backoff(test.attempt, base, maximum); got != test.want {
			t.Errorf("Backoff(%d) = %s, want %s", test.attempt, got, test.want)
		}
	}
}

func TestParseSleepPayload(t *testing.T) {
	value, err := ParseSleepPayload(json.RawMessage(`{"duration_seconds":12}`))
	if err != nil {
		t.Fatal(err)
	}
	if value.DurationSeconds != 12 {
		t.Fatalf("duration = %d, want 12", value.DurationSeconds)
	}
}

func TestBuiltInTaskDelaysRespectCancellation(t *testing.T) {
	values := []Task{
		{Type: "sleep", Payload: json.RawMessage(`{"duration_seconds":1}`)},
		{Type: "flaky", Payload: json.RawMessage(`{"fail_until_attempt":1,"duration_seconds":1}`), AttemptCount: 1},
		{Type: "always_fail", Payload: json.RawMessage(`{"duration_seconds":1}`), AttemptCount: 1},
	}
	for _, value := range values {
		t.Run(value.Type, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			sleep := func(ctx context.Context, _ time.Duration) error {
				<-ctx.Done()
				return ctx.Err()
			}
			if err := Execute(ctx, value, sleep); !errors.Is(err, context.Canceled) {
				t.Fatalf("Execute() error = %v, want context canceled", err)
			}
		})
	}
}
