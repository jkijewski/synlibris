package lending

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// prettyDate writes "15 January", with the year when it is not this year's.
func prettyDate(d, today time.Time) string {
	if d.Year() != today.Year() {
		return d.Format("2 January 2006")
	}
	return d.Format("2 January")
}

func days(n int) string {
	if n == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", n)
}

// when words a number of days left: "today", "tomorrow", "in 3 days".
func when(n int) string {
	switch n {
	case 0:
		return "today"
	case 1:
		return "tomorrow"
	}
	return "in " + days(n)
}

// noticeText words one line of the "due soon / overdue" card (LEND-080):
// "Anna should return Solaris tomorrow", "Dune from Piotr is 5 days overdue".
// A loan someone else in the family made says who: "lent by Anna".
func noticeText(l Loan, today time.Time) string {
	if l.DaysLeft == nil {
		return ""
	}
	n := *l.DaysLeft
	var t string
	switch {
	case l.Direction == Out && n >= 0:
		t = fmt.Sprintf("%s should return %s %s", l.FriendName, l.Title, when(n))
	case l.Direction == Out:
		t = fmt.Sprintf("%s (lent to %s) is %s overdue", l.Title, l.FriendName, days(-n))
	case n >= 0:
		t = fmt.Sprintf("Give %s back to %s %s", l.Title, l.FriendName, when(n))
	default:
		t = fmt.Sprintf("%s from %s is %s overdue", l.Title, l.FriendName, days(-n))
	}
	if !l.CreatedByMe && l.CreatedBy != "" {
		if l.Direction == Out {
			t += " · lent by " + l.CreatedBy
		} else {
			t += " · borrowed by " + l.CreatedBy
		}
	}
	return t
}

// Message is a prepared text for the person to copy and send themselves
// (LEND-090). SynLibris sends nothing.
type Message struct {
	Text    string `json:"text"`
	Friend  string `json:"friend"`
	Phone   string `json:"phone,omitempty"`
	Email   string `json:"email,omitempty"`
	Channel string `json:"channel,omitempty"`
	Mailto  string `json:"mailto,omitempty"` // for the owner's web UI only
}

// Text prepares the reminder ("remind") or the message sent when lending
// ("lend") in English, signed with the person's name. A reminder records
// when it was last prepared.
func (s *Service) Text(ctx context.Context, a identity.Actor, id, kind string) (*Message, error) {
	l, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if kind != "remind" && kind != "lend" {
		return nil, platform.Invalid("bad_kind", "The text is a reminder (remind) or the message when lending (lend).")
	}
	if l.State == StateReturned {
		return nil, platform.Invalid("returned", "This loan is already closed.")
	}
	f, err := s.friend(ctx, s.DB.R, l.FriendID)
	if err != nil {
		return nil, err
	}
	first := firstName(f.Name)
	today := s.today()
	due := ""
	if d, ok := parseDate(l.DueOn); ok {
		due = prettyDate(d, today)
	}
	sign := ""
	if a.Name != "" {
		sign = " – " + a.Name
	}
	var t string
	switch {
	case kind == "lend" && l.Direction == Out && due != "":
		t = fmt.Sprintf("Hi %s, enjoy %s! Please bring it back by %s.%s", first, l.Title, due, sign)
	case kind == "lend" && l.Direction == Out:
		t = fmt.Sprintf("Hi %s, enjoy %s! Bring it back whenever you're done with it.%s", first, l.Title, sign)
	case kind == "lend" && due != "":
		t = fmt.Sprintf("Hi %s, thanks for lending me %s! I'll bring it back by %s.%s", first, l.Title, due, sign)
	case kind == "lend":
		t = fmt.Sprintf("Hi %s, thanks for lending me %s!%s", first, l.Title, sign)
	case l.Direction == Out && l.State == StateOverdue:
		t = fmt.Sprintf("Hi %s, could you bring back %s when you have a moment? It was due on %s. Thanks!%s", first, l.Title, due, sign)
	case l.Direction == Out && due != "":
		t = fmt.Sprintf("Hi %s, just a friendly reminder: %s is due back on %s. Thanks!%s", first, l.Title, due, sign)
	case l.Direction == Out:
		t = fmt.Sprintf("Hi %s, could you bring back %s when you have a moment? Thanks!%s", first, l.Title, sign)
	case l.State == StateOverdue:
		t = fmt.Sprintf("Hi %s, sorry, I still have your %s. I'll bring it back very soon. Thanks for your patience!%s", first, l.Title, sign)
	default:
		t = fmt.Sprintf("Hi %s, I still have your %s. When would suit you for me to bring it back?%s", first, l.Title, sign)
	}
	m := &Message{Text: t, Friend: f.Name, Phone: f.Phone, Email: f.Email, Channel: f.Channel}
	if f.Email != "" && a.DeviceID == "" {
		subj := l.Title
		m.Mailto = "mailto:" + url.PathEscape(f.Email) + "?subject=" + url.QueryEscape(subj) + "&body=" + url.QueryEscape(t)
		m.Mailto = strings.ReplaceAll(m.Mailto, "+", "%20")
	}
	if kind == "remind" {
		now := s.Clock.Now()
		if _, err := s.DB.W.ExecContext(ctx, `UPDATE lend_loan SET last_reminded_at=? WHERE id=?`, storage.Now(now), id); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// firstName greets "Anna K." as "Anna"; "Tomek from work" stays whole.
func firstName(n string) string {
	parts := strings.Fields(n)
	if len(parts) == 2 && strings.HasSuffix(parts[1], ".") && len([]rune(parts[1])) <= 3 {
		return parts[0]
	}
	return n
}
