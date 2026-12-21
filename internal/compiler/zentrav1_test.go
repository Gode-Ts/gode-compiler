package compiler

import "testing"

// Each edit for Zentra 1 finds its text in gode's file of
// @zentra-os/decorators: a change to the file must keep them.
func TestZentraV1Edits(t *testing.T) {
	for rel := range zentraV1Edits {
		src, ok := zentraProvided[rel]
		if !ok {
			t.Fatalf("%s is not a file gode provides", rel)
		}
		if _, err := zentraV1Source(rel, src); err != nil {
			t.Error(err)
		}
	}
}
