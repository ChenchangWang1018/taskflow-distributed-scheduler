package store

import (
	"testing"
)

func TestSortSQLUsesAllowlistAndDeterministicSecondaryKey(t *testing.T) {
	got, err := sortSQL(taskSortColumns, "status", "desc", "id")
	if err != nil {
		t.Fatal(err)
	}
	if got != "status desc, id desc" {
		t.Fatalf("ORDER BY = %q", got)
	}
	got, err = sortSQL(workerSortColumns, "last_seen", "asc", "worker.id")
	if err != nil {
		t.Fatal(err)
	}
	if got != "worker.last_seen asc, worker.id asc" {
		t.Fatalf("worker ORDER BY = %q", got)
	}
	for _, test := range []struct {
		field string
		order string
	}{
		{"created_at; DROP TABLE tasks", "desc"},
		{"created_at", "sideways"},
	} {
		if _, err := sortSQL(taskSortColumns, test.field, test.order, "id"); err == nil {
			t.Fatalf("unsafe sort accepted: %#v", test)
		}
	}
}
