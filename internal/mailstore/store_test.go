package mailstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/la5nta/wl2k-go/fbb"
	"github.com/la5nta/wl2k-go/mailbox"
)

func TestOpenCreatesStandardFolders(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if store.Path() != dir {
		t.Fatalf("Path = %q", store.Path())
	}
	for _, name := range []string{"in", "out", "sent", "archive"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
		if !info.IsDir() {
			t.Fatalf("%s is not a directory", name)
		}
	}
}

func TestPostListReadMarkReadArchiveDelete(t *testing.T) {
	store := openStore(t)

	mid, err := store.Post(Compose{
		From:    "N0CALL",
		To:      "W1AW, user@example.com",
		Cc:      "K1ABC",
		Subject: "Field day",
		Body:    "See you on 20m.\n",
	})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if mid == "" {
		t.Fatal("empty MID")
	}

	outbox, err := store.List(Outbox)
	if err != nil {
		t.Fatalf("List outbox: %v", err)
	}
	if len(outbox) != 1 {
		t.Fatalf("outbox len = %d", len(outbox))
	}
	got := outbox[0]
	if got.MID != mid {
		t.Errorf("MID = %q, want %q", got.MID, mid)
	}
	if got.From != "N0CALL" {
		t.Errorf("From = %q", got.From)
	}
	if !strings.Contains(got.To, "W1AW") || !strings.Contains(got.To, "user@example.com") {
		t.Errorf("To = %q", got.To)
	}
	if got.Cc != "K1ABC" {
		t.Errorf("Cc = %q", got.Cc)
	}
	if got.Subject != "Field day" {
		t.Errorf("Subject = %q", got.Subject)
	}
	if got.Size == 0 {
		t.Error("expected non-zero size")
	}

	detail, err := store.Read(Outbox, mid)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !strings.Contains(detail.Body, "See you on 20m.") {
		t.Errorf("Body = %q", detail.Body)
	}

	if err := store.Archive(Outbox, mid); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	outbox, _ = store.List(Outbox)
	if len(outbox) != 0 {
		t.Fatalf("outbox still has %d messages", len(outbox))
	}
	archived, err := store.List(Archive)
	if err != nil {
		t.Fatalf("List archive: %v", err)
	}
	if len(archived) != 1 || archived[0].MID != mid {
		t.Fatalf("archive = %+v", archived)
	}

	if err := store.Delete(Archive, mid); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	archived, _ = store.List(Archive)
	if len(archived) != 0 {
		t.Fatalf("archive still has %d messages", len(archived))
	}
}

func TestInboxUnreadAndMarkRead(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	msg := fbb.NewMessage(fbb.Private, "W1AW")
	msg.AddTo("N0CALL")
	msg.SetSubject("Inbound")
	if err := msg.SetBody("hello inbox"); err != nil {
		t.Fatal(err)
	}
	if err := store.ProcessInbound(msg); err != nil {
		t.Fatalf("ProcessInbound: %v", err)
	}

	unread, err := store.UnreadCount(Inbox)
	if err != nil {
		t.Fatalf("UnreadCount: %v", err)
	}
	if unread != 1 {
		t.Fatalf("unread = %d, want 1", unread)
	}

	list, err := store.List(Inbox)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || !list[0].Unread {
		t.Fatalf("inbox listing = %+v", list)
	}

	if err := store.MarkRead(Inbox, msg.MID()); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	unread, _ = store.UnreadCount(Inbox)
	if unread != 0 {
		t.Fatalf("unread after mark = %d", unread)
	}

	reopened, err := mailbox.OpenMessage(filepath.Join(dir, "in", msg.MID()+mailbox.Ext))
	if err != nil {
		t.Fatalf("OpenMessage: %v", err)
	}
	if mailbox.IsUnread(reopened) {
		t.Fatal("message still marked unread on disk")
	}

	if err := store.MarkUnread(Inbox, msg.MID()); err != nil {
		t.Fatalf("MarkUnread: %v", err)
	}
	unread, _ = store.UnreadCount(Inbox)
	if unread != 1 {
		t.Fatalf("unread after mark unread = %d, want 1", unread)
	}
	list, err = store.List(Inbox)
	if err != nil {
		t.Fatalf("List after MarkUnread: %v", err)
	}
	if len(list) != 1 || !list[0].Unread {
		t.Fatalf("inbox listing after MarkUnread = %+v", list)
	}

	reopened, err = mailbox.OpenMessage(filepath.Join(dir, "in", msg.MID()+mailbox.Ext))
	if err != nil {
		t.Fatalf("OpenMessage after MarkUnread: %v", err)
	}
	if !mailbox.IsUnread(reopened) {
		t.Fatal("message not marked unread on disk after MarkUnread")
	}

	if err := store.SetUnread(Inbox, msg.MID(), false); err != nil {
		t.Fatalf("SetUnread read: %v", err)
	}
	reopened, err = mailbox.OpenMessage(filepath.Join(dir, "in", msg.MID()+mailbox.Ext))
	if err != nil {
		t.Fatalf("OpenMessage after SetUnread: %v", err)
	}
	if mailbox.IsUnread(reopened) {
		t.Fatal("message still unread after SetUnread(false)")
	}
}

func TestCounts(t *testing.T) {
	store := openStore(t)
	if _, err := store.Post(Compose{From: "N0CALL", To: "W1AW", Subject: "One", Body: "a"}); err != nil {
		t.Fatal(err)
	}
	counts, err := store.Counts()
	if err != nil {
		t.Fatalf("Counts: %v", err)
	}
	byFolder := map[Folder]FolderCount{}
	for _, c := range counts {
		byFolder[c.Folder] = c
	}
	if byFolder[Outbox].Count != 1 {
		t.Fatalf("outbox count = %d", byFolder[Outbox].Count)
	}
	if byFolder[Inbox].Count != 0 {
		t.Fatalf("inbox count = %d", byFolder[Inbox].Count)
	}
}

func TestReplyAndForward(t *testing.T) {
	orig := Detail{
		Summary: Summary{
			From:    "W1AW",
			To:      "N0CALL",
			Subject: "Hello",
		},
		Body: "original text",
	}
	reply := Reply(orig, "N0CALL")
	if reply.To != "W1AW" {
		t.Errorf("reply To = %q", reply.To)
	}
	if reply.Subject != "Re: Hello" {
		t.Errorf("reply Subject = %q", reply.Subject)
	}
	if !strings.Contains(reply.Body, "> original text") {
		t.Errorf("reply Body = %q", reply.Body)
	}

	fwd := Forward(orig, "N0CALL")
	if fwd.To != "" {
		t.Errorf("forward To = %q, want empty", fwd.To)
	}
	if fwd.Subject != "Fw: Hello" {
		t.Errorf("forward Subject = %q", fwd.Subject)
	}
	if !strings.Contains(fwd.Body, "Forwarded message") || !strings.Contains(fwd.Body, "original text") {
		t.Errorf("forward Body = %q", fwd.Body)
	}
}

func TestBuildMessageAcceptsCallsignAndEmail(t *testing.T) {
	msg, err := BuildMessage(Compose{
		From:    "N0CALL",
		To:      "W1AW; dest@example.com",
		Subject: "Mixed",
		Body:    "body",
	})
	if err != nil {
		t.Fatalf("BuildMessage: %v", err)
	}
	if len(msg.To()) != 2 {
		t.Fatalf("To count = %d", len(msg.To()))
	}
}

func TestPostRejectsMissingRecipient(t *testing.T) {
	store := openStore(t)
	_, err := store.Post(Compose{From: "N0CALL", Subject: "No dest", Body: "x"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestConcurrentListAndPost(t *testing.T) {
	store := openStore(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 20; i++ {
			_, _ = store.List(Outbox)
			_, _ = store.Counts()
		}
	}()
	for i := 0; i < 10; i++ {
		if _, err := store.Post(Compose{From: "N0CALL", To: "W1AW", Subject: "Race", Body: "x"}); err != nil {
			t.Fatalf("Post: %v", err)
		}
	}
	<-done
	list, err := store.List(Outbox)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 10 {
		t.Fatalf("outbox len = %d, want 10", len(list))
	}
}

func openStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return store
}
