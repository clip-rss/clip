package opmlbackup

import (
	"context"
	"testing"
)

func TestRestoreRejectsUnsafeBackupIDBeforeDownload(t *testing.T) {
	for _, id := range []string{"../private.opml", "nested/backup.opml", "backup.opml?version=1", "backup.xml"} {
		if _, err := (&Manager{}).Restore(context.Background(), &deleteRemote{}, id); err == nil {
			t.Errorf("accepted restore ID %s", id)
		}
	}
}
