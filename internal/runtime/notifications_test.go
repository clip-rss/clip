package runtime

import (
	"context"
	"testing"

	"github.com/clip-rss/clip/internal/notify"
	"github.com/clip-rss/clip/internal/scheduler"
	"github.com/clip-rss/clip/internal/store"
)

type recordingSender struct{ messages []notify.Message }

func (s *recordingSender) Send(msg notify.Message) error {
	s.messages = append(s.messages, msg)
	return nil
}

func TestServicesNotificationSenderPreservesArticleID(t *testing.T) {
	root := t.TempDir()
	p := Paths{Root: root, Database: root + "/clip.db", Fonts: root + "/fonts", Logs: root + "/logs"}
	sender := &recordingSender{}
	s, err := OpenServicesWithOptions(p, ServiceOptions{NotificationSender: sender})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	settings, err := s.Store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.NotificationMode = "each"
	if err := s.Store.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	s.Notifier.Notify(context.Background(), store.Feed{Title: "Fixture"}, []scheduler.NewItem{{ID: 42, Title: "Entry"}})
	if len(sender.messages) != 1 || sender.messages[0].ID != "article:42" {
		t.Fatalf("article activation identity lost: %+v", sender.messages)
	}
}
