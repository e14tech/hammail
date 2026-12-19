// Package mailstore provides a Pat-compatible Winlink mailbox on disk.
package mailstore

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/la5nta/wl2k-go/fbb"
	"github.com/la5nta/wl2k-go/mailbox"
)

// Folder is one of the standard Winlink mailbox directories.
type Folder string

const (
	Inbox   Folder = "Inbox"
	Outbox  Folder = "Outbox"
	Sent    Folder = "Sent"
	Archive Folder = "Archive"
)

// Folders is the mailbox folder list in UI order.
var Folders = []Folder{Inbox, Outbox, Sent, Archive}

// Summary is the metadata shown in a folder listing.
type Summary struct {
	MID             string
	From            string
	To              string
	Cc              string
	Subject         string
	Date            time.Time
	Size            int
	Unread          bool
	AttachmentCount int
}

// Detail is a fully loaded message.
type Detail struct {
	Summary
	Folder      Folder
	Body        string
	Attachments []string
	Headers     map[string]string
}

// FolderCount is a folder listing count used by the sidebar.
type FolderCount struct {
	Folder Folder
	Count  int
	Unread int
}

// Store is a directory mailbox compatible with Pat and Winlink Express layouts.
type Store struct {
	mu      sync.Mutex
	path    string
	handler *mailbox.DirHandler
}

// Open prepares the mailbox directory structure at path.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("mailbox path is empty")
	}
	h := mailbox.NewDirHandler(path, false)
	if err := h.Prepare(); err != nil {
		return nil, fmt.Errorf("prepare mailbox: %w", err)
	}
	return &Store{path: path, handler: h}, nil
}

// Path returns the mailbox root directory.
func (s *Store) Path() string { return s.path }

// List returns messages in folder, newest first.
func (s *Store) List(folder Folder) ([]Summary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	msgs, err := s.load(folder)
	if err != nil {
		return nil, err
	}
	out := make([]Summary, 0, len(msgs))
	for _, msg := range msgs {
		out = append(out, summarize(msg))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date.Equal(out[j].Date) {
			return out[i].MID > out[j].MID
		}
		return out[i].Date.After(out[j].Date)
	})
	return out, nil
}

// Counts returns message and unread counts for every folder.
func (s *Store) Counts() ([]FolderCount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]FolderCount, 0, len(Folders))
	for _, folder := range Folders {
		msgs, err := s.load(folder)
		if err != nil {
			return nil, err
		}
		fc := FolderCount{Folder: folder, Count: len(msgs)}
		for _, msg := range msgs {
			if mailbox.IsUnread(msg) {
				fc.Unread++
			}
		}
		out = append(out, fc)
	}
	return out, nil
}

// UnreadCount returns the number of unread messages in folder.
func (s *Store) UnreadCount(folder Folder) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	msgs, err := s.load(folder)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, msg := range msgs {
		if mailbox.IsUnread(msg) {
			n++
		}
	}
	return n, nil
}

// Read loads a message by MID from folder.
func (s *Store) Read(folder Folder, mid string) (Detail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	msg, err := s.find(folder, mid)
	if err != nil {
		return Detail{}, err
	}
	return detailOf(folder, msg)
}

// MarkRead clears the unread flag on a message.
func (s *Store) MarkRead(folder Folder, mid string) error {
	return s.SetUnread(folder, mid, false)
}

// MarkUnread sets the unread flag on a message.
func (s *Store) MarkUnread(folder Folder, mid string) error {
	return s.SetUnread(folder, mid, true)
}

// SetUnread persists the read/unread flag for a message.
func (s *Store) SetUnread(folder Folder, mid string, unread bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	msg, err := s.find(folder, mid)
	if err != nil {
		return err
	}
	if err := mailbox.SetUnread(msg, unread); err != nil {
		return fmt.Errorf("set unread: %w", err)
	}
	return nil
}

// Archive moves a message into the Archive folder.
func (s *Store) Archive(folder Folder, mid string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if folder == Archive {
		return nil
	}
	msg, err := s.find(folder, mid)
	if err != nil {
		return err
	}
	src := msg.Header.Get("X-FilePath")
	if src == "" {
		return fmt.Errorf("message %s has no file path", mid)
	}
	dst := filepath.Join(s.path, "archive", mid+mailbox.Ext)
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("archive %s: %w", mid, err)
	}
	return nil
}

// Delete removes a message from folder.
func (s *Store) Delete(folder Folder, mid string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	msg, err := s.find(folder, mid)
	if err != nil {
		return err
	}
	path := msg.Header.Get("X-FilePath")
	if path == "" {
		return fmt.Errorf("message %s has no file path", mid)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("delete %s: %w", mid, err)
	}
	return nil
}

// Prepare implements fbb.MBoxHandler.
func (s *Store) Prepare() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.handler.Prepare()
}

// GetInboundAnswer implements fbb.MBoxHandler.
func (s *Store) GetInboundAnswer(p fbb.Proposal) fbb.ProposalAnswer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.handler.GetInboundAnswer(p)
}

// ProcessInbound implements fbb.MBoxHandler.
func (s *Store) ProcessInbound(msgs ...*fbb.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.handler.ProcessInbound(msgs...)
}

// GetOutbound implements fbb.MBoxHandler.
func (s *Store) GetOutbound(fw ...fbb.Address) []*fbb.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.handler.GetOutbound(fw...)
}

// SetSent implements fbb.MBoxHandler.
func (s *Store) SetSent(mid string, rejected bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handler.SetSent(mid, rejected)
}

// SetDeferred implements fbb.MBoxHandler.
func (s *Store) SetDeferred(mid string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handler.SetDeferred(mid)
}

func (s *Store) load(folder Folder) ([]*fbb.Message, error) {
	switch folder {
	case Inbox:
		return s.handler.Inbox()
	case Outbox:
		return s.handler.Outbox()
	case Sent:
		return s.handler.Sent()
	case Archive:
		return s.handler.Archive()
	default:
		return nil, fmt.Errorf("unknown folder %q", folder)
	}
}

func (s *Store) find(folder Folder, mid string) (*fbb.Message, error) {
	mid = strings.TrimSpace(mid)
	if mid == "" {
		return nil, fmt.Errorf("empty message id")
	}
	msgs, err := s.load(folder)
	if err != nil {
		return nil, err
	}
	for _, msg := range msgs {
		if msg.MID() == mid {
			return msg, nil
		}
	}
	return nil, fmt.Errorf("message %s not found in %s", mid, folder)
}

func summarize(msg *fbb.Message) Summary {
	size := msg.BodySize()
	for _, f := range msg.Files() {
		size += f.Size()
	}
	if raw, err := msg.Bytes(); err == nil {
		size = len(raw)
	}
	return Summary{
		MID:             msg.MID(),
		From:            formatAddress(msg.From()),
		To:              joinAddresses(msg.To()),
		Cc:              joinAddresses(msg.Cc()),
		Subject:         msg.Subject(),
		Date:            msg.Date(),
		Size:            size,
		Unread:          mailbox.IsUnread(msg),
		AttachmentCount: len(msg.Files()),
	}
}

func detailOf(folder Folder, msg *fbb.Message) (Detail, error) {
	body, err := msg.Body()
	if err != nil {
		return Detail{}, fmt.Errorf("read body: %w", err)
	}
	atts := make([]string, 0, len(msg.Files()))
	for _, f := range msg.Files() {
		atts = append(atts, f.Name())
	}
	headers := make(map[string]string, len(msg.Header))
	for k, vals := range msg.Header {
		if strings.HasPrefix(k, "X-") {
			continue
		}
		headers[k] = strings.Join(vals, ", ")
	}
	return Detail{
		Summary:     summarize(msg),
		Folder:      folder,
		Body:        body,
		Attachments: atts,
		Headers:     headers,
	}, nil
}

func joinAddresses(addrs []fbb.Address) string {
	parts := make([]string, 0, len(addrs))
	for _, a := range addrs {
		if s := formatAddress(a); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, ", ")
}

func formatAddress(a fbb.Address) string {
	if a.IsZero() {
		return ""
	}
	return a.Addr
}
