package ui

import (
	"sort"
	"strings"

	"github.com/e14tech/hammail/internal/mailstore"
)

const (
	mailColUnread = 0
	mailColPeer   = 1
	mailColSubj   = 2
	mailColDate   = 3
	mailColSize   = 4
)

func sortMailboxRows(msgs []mailstore.Summary, col int, desc bool, showTo bool) {
	sort.SliceStable(msgs, func(i, j int) bool {
		return mailboxLess(msgs[i], msgs[j], col, desc, showTo)
	})
}

func mailboxLess(a, b mailstore.Summary, col int, desc bool, showTo bool) bool {
	cmp := compareMailboxColumn(a, b, col, showTo)
	if desc {
		cmp = -cmp
	}
	if cmp != 0 {
		return cmp < 0
	}
	return a.MID < b.MID
}

func compareMailboxColumn(a, b mailstore.Summary, col int, showTo bool) int {
	switch col {
	case mailColUnread:
		return compareInt(unreadRank(a.Unread), unreadRank(b.Unread))
	case mailColPeer:
		return strings.Compare(mailboxPeer(a, showTo), mailboxPeer(b, showTo))
	case mailColSubj:
		return strings.Compare(a.Subject, b.Subject)
	case mailColDate:
		switch {
		case a.Date.Before(b.Date):
			return -1
		case a.Date.After(b.Date):
			return 1
		default:
			return 0
		}
	case mailColSize:
		return compareInt(a.Size, b.Size)
	default:
		return 0
	}
}

func mailboxPeer(msg mailstore.Summary, showTo bool) string {
	if showTo {
		return msg.To
	}
	return msg.From
}

func unreadRank(unread bool) int {
	if unread {
		return 0
	}
	return 1
}
