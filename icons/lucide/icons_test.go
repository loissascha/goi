package lucide

import "testing"

func TestCollection(t *testing.T) {
	if Home == nil || Save == nil || Folder == nil {
		t.Fatal("missing embedded icon")
	}
}
