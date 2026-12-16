package core

import "testing"

// A cancelled invoice keeps its number for good. The next document must get the next free number
// instead of colliding with it (this used to fail with a 500 on the UNIQUE constraint).
func TestNumbersOfCancelledDocumentsAreNeverReused(t *testing.T) {
	s := newTestService(t)
	c := mustClient(t, s)

	first, err := s.IssueDocument(draft(t, s, "invoice", c.ID, 1000).ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetStatus(first.ID, "cancelled"); err != nil {
		t.Fatal(err)
	}
	second, err := s.IssueDocument(draft(t, s, "invoice", c.ID, 1000).ID, "2026-11-09")
	if err != nil {
		t.Fatalf("issuing after a cancelled invoice must work: %v", err)
	}
	if *first.Number != "INV-2026-001" || *second.Number != "INV-2026-002" {
		t.Fatalf("numbers %s then %s", *first.Number, *second.Number)
	}
}
