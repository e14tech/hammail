package mailstore

import (
	"fmt"
	"strings"

	"github.com/la5nta/wl2k-go/fbb"
)

// Compose is a new outbound message before it is posted to the Outbox.
type Compose struct {
	From    string
	To      string
	Cc      string
	Subject string
	Body    string
}

// Post builds a Winlink message and writes it to the Outbox.
func (s *Store) Post(c Compose) (string, error) {
	msg, err := BuildMessage(c)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.handler.AddOut(msg); err != nil {
		return "", fmt.Errorf("post to outbox: %w", err)
	}
	return msg.MID(), nil
}

// BuildMessage constructs a validated fbb.Message from compose fields.
func BuildMessage(c Compose) (*fbb.Message, error) {
	from := strings.TrimSpace(c.From)
	if from == "" {
		return nil, fmt.Errorf("from address is required")
	}
	to := splitAddresses(c.To)
	cc := splitAddresses(c.Cc)
	if len(to) == 0 && len(cc) == 0 {
		return nil, fmt.Errorf("at least one recipient is required")
	}
	subject := strings.TrimSpace(c.Subject)
	if subject == "" {
		return nil, fmt.Errorf("subject is required")
	}

	msg := fbb.NewMessage(fbb.Private, from)
	msg.SetFrom(from)
	if len(to) > 0 {
		msg.AddTo(to...)
	}
	if len(cc) > 0 {
		msg.AddCc(cc...)
	}
	msg.SetSubject(subject)
	body := c.Body
	if strings.TrimSpace(body) == "" {
		body = "\n"
	}
	if err := msg.SetBody(body); err != nil {
		return nil, fmt.Errorf("set body: %w", err)
	}
	if err := msg.Validate(); err != nil {
		return nil, err
	}
	return msg, nil
}

// Reply returns compose fields for a reply to msg from mycall.
func Reply(msg Detail, mycall string) Compose {
	subject := msg.Subject
	if !strings.HasPrefix(strings.ToLower(subject), "re:") {
		subject = "Re: " + subject
	}
	return Compose{
		From:    mycall,
		To:      msg.From,
		Subject: subject,
		Body:    quoteBody(msg),
	}
}

// Forward returns compose fields for forwarding msg from mycall.
func Forward(msg Detail, mycall string) Compose {
	subject := msg.Subject
	lower := strings.ToLower(subject)
	if !strings.HasPrefix(lower, "fw:") && !strings.HasPrefix(lower, "fwd:") {
		subject = "Fw: " + subject
	}
	var b strings.Builder
	b.WriteString("\n----- Forwarded message -----\n")
	b.WriteString("From: " + msg.From + "\n")
	b.WriteString("To: " + msg.To + "\n")
	if msg.Cc != "" {
		b.WriteString("Cc: " + msg.Cc + "\n")
	}
	b.WriteString("Date: " + msg.Date.UTC().Format("2006/01/02 15:04") + "\n")
	b.WriteString("Subject: " + msg.Subject + "\n\n")
	b.WriteString(msg.Body)
	if len(msg.Attachments) > 0 {
		b.WriteString("\n\nAttachments: " + strings.Join(msg.Attachments, ", "))
	}
	return Compose{
		From:    mycall,
		Subject: subject,
		Body:    b.String(),
	}
}

func quoteBody(msg Detail) string {
	var b strings.Builder
	b.WriteString("\n\nOn ")
	b.WriteString(msg.Date.UTC().Format("2006/01/02 15:04"))
	b.WriteString(", ")
	b.WriteString(msg.From)
	b.WriteString(" wrote:\n")
	for _, line := range strings.Split(strings.ReplaceAll(msg.Body, "\r\n", "\n"), "\n") {
		b.WriteString("> ")
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

func splitAddresses(s string) []string {
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n'
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}
