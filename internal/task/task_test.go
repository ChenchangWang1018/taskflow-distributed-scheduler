package task

import (
	"encoding/json"
	"testing"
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
	for _, value := range []string{"PENDING", "RUNNING", "SUCCEEDED", "FAILED"} {
		if _, err := ParseStatus(value); err != nil {
			t.Errorf("ParseStatus(%q): %v", value, err)
		}
	}
	if _, err := ParseStatus("RETRYING"); err == nil {
		t.Fatal("ParseStatus(RETRYING) expected an error")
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
