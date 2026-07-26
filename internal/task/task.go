package task

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type Status string

const (
	StatusPending   Status = "PENDING"
	StatusRunning   Status = "RUNNING"
	StatusSucceeded Status = "SUCCEEDED"
	StatusFailed    Status = "FAILED"
)

func ParseStatus(value string) (Status, error) {
	status := Status(value)
	switch status {
	case StatusPending, StatusRunning, StatusSucceeded, StatusFailed:
		return status, nil
	default:
		return "", fmt.Errorf("invalid task status %q", value)
	}
}

type Task struct {
	ID           string          `json:"id"`
	Type         string          `json:"type"`
	Payload      json.RawMessage `json:"payload"`
	Status       Status          `json:"status"`
	ErrorMessage *string         `json:"error_message"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
	StartedAt    *time.Time      `json:"started_at"`
	CompletedAt  *time.Time      `json:"completed_at"`
}

type CreateRequest struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type SleepPayload struct {
	DurationSeconds int `json:"duration_seconds"`
}

func (r CreateRequest) Validate() error {
	if r.Type != "sleep" {
		return errors.New(`type must be "sleep"`)
	}
	_, err := ParseSleepPayload(r.Payload)
	return err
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
