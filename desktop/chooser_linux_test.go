package desktop

import (
	"errors"
	"testing"
)

func TestMissingBus(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+t.TempDir()+"/missing")
	if _, err := SaveFileWithOptions(t.Context(), FileDialog{Filters: []FileFilter{{"PNG", []string{"png"}}}}, "file.png"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}
