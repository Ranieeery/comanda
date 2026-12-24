package store

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Ranieeery/comanda/internal/budget"
	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/statement"
)

var (
	ErrLinked        = errors.New("it is already linked")
	ErrOwnInvitation = errors.New("the invitation is your own")
	ErrStaleClaim    = errors.New("the payment is no longer waiting for an answer")
)

const (
	invitationLifetime = 7 * 24 * time.Hour
	codeLength         = 8
	codeLetters        = "0123456789ABCDEFGHJKMNPQRSTVWXYZ" // 32, without the ones that look like others
)

// Link is what the owner of a tab knows about who also sees it.
type Link struct {
	Name  *string    `json:"name"` // of the account that accepted, null while it is only an invitation
	Code  *string    `json:"code"` // null after that
	Until *time.Time `json:"until"`
	Claim *Claim     `json:"claim"`
	// The friend chose to see some amount that is in the tab only when the invoice closes.
	Hides   bool       `json:"hides"`
	ShowsOn *date.Date `json:"shows_on"` // the first of them
}

// Claim is a payment that the friend says was made. It only enters the tab when the owner confirms.
type Claim struct {
	ClaimInput
	Refused bool   `json:"refused"`
	Match   *Match `json:"match"`
}

type ClaimInput struct {
	ID          uuid.UUID `json:"id"`
	AmountCents int64     `json:"amount_cents"`
	Date        date.Date `json:"date"`
}

// Match is the transaction of the owner that seems to be the payment.
type Match struct {
	TransactionID uuid.UUID `json:"transaction_id"`
	Date          date.Date `json:"date"`
	Description   string    `json:"description"`
}

// Owed is the tab that someone else has for the user. It is all that crosses from one person to
// the other: no account, category, whole amount, or who else took part. What the user prefers not
// to know yet does not leave from here either, so that no screen or device can show it.
type Owed struct {
	ID             uuid.UUID   `json:"id"`
	Name           string      `json:"name"` // of the owner
	Color          int         `json:"color"`
	Closed         bool        `json:"closed"`
	budget.Balance             // of what shows
	Next           []OwedNext  `json:"next"`
	Counts         bool        `json:"counts"` // in what the user can still spend
	News           bool        `json:"news"`   // something entered since the user last looked
	Claim          *OwedClaim  `json:"claim"`
	Hides          *bool       `json:"hides"`    // the amounts until the invoice closes, nil when never asked
	Hidden         bool        `json:"hidden"`   // some amount, now
	ShowsOn        *date.Date  `json:"shows_on"` // the first of them
	Closings       []date.Date `json:"-"`        // that showed some amount
	items          []OwedItem
}

type OwedNext struct {
	Cycle       date.Month `json:"cycle"`
	AmountCents *int64     `json:"amount_cents"` // nil when hidden
}

type OwedClaim struct {
	ClaimInput
	Refused bool `json:"refused"`
}

type OwedTab struct {
	Tab   Owed       `json:"tab"`
	Items []OwedItem `json:"items"`
}

type OwedItem struct {
	Date        date.Date `json:"date"`
	Description string    `json:"description"`
	Installment *OwedPart `json:"installment"`
	AmountCents *int64    `json:"amount_cents"` // nil when hidden
	Payment     bool      `json:"payment"`
	New         bool      `json:"new"`
}

type OwedPart struct {
	Number int `json:"number"`
	Count  int `json:"count"`
}

// Invite gives a new code, which takes the place of the one before.
func (s *Store) Invite(ctx context.Context, userID, personID uuid.UUID) (link Link, err error) {
	code, until := newCode(), time.Now().Add(invitationLifetime).Truncate(time.Second)
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			INSERT INTO links (user_id, person_id, owner_name, code, code_until)
			SELECT p.user_id, p.id, u.name, $3, $4 FROM people p JOIN users u ON u.id = p.user_id WHERE p.user_id = $1 AND p.id = $2
			ON CONFLICT (user_id, person_id) DO UPDATE SET code = $3, code_until = $4 WHERE links.friend_id IS NULL`, userID, personID, code, until)
		if err != nil || tag.RowsAffected() == 1 {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM people WHERE user_id = $1 AND id = $2)`, userID, personID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrLinked
		}
		return ErrNotFound
	})
	return Link{Code: &code, Until: &until}, err
}

func newCode() string {
	random := make([]byte, codeLength)
	rand.Read(random) // never fails
	for i, b := range random {
		random[i] = codeLetters[int(b)%len(codeLetters)]
	}
	return string(random)
}

var sameLetters = strings.NewReplacer("O", "0", "I", "1", "L", "1", "-", "", " ", "")

// readCode accepts what a person may type.
func readCode(typed string) string { return sameLetters.Replace(strings.ToUpper(typed)) }

// Unlink ends the invitation or the link. The tab stays as it is.
func (s *Store) Unlink(ctx context.Context, userID, personID uuid.UUID) error {
	return s.endLink(ctx, userID, `user_id = $1 AND person_id = $2`, personID)
}

// LeaveOwed is the same, from the side of the friend.
func (s *Store) LeaveOwed(ctx context.Context, userID, id uuid.UUID) error {
	return s.endLink(ctx, userID, `friend_id = $1 AND id = $2`, id)
}

// keepAll leaves with the friends what they counted, before the tabs of the user go away.
const keepAll = `SELECT keep_debts(id) FROM links WHERE user_id = $1 AND friend_id IS NOT NULL`

func (s *Store) endLink(ctx context.Context, userID uuid.UUID, which string, id uuid.UUID) error {
	return s.as(ctx, userID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT keep_debts(id) FROM links WHERE friend_id IS NOT NULL AND `+which, userID, id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM links WHERE `+which, userID, id)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}

// Invitation tells who invites, before accepting.
func (s *Store) Invitation(ctx context.Context, userID uuid.UUID, code string) (name string, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		var own bool
		err := tx.QueryRow(ctx, `SELECT owner_name, own FROM invitation($1)`, readCode(code)).Scan(&name, &own)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if own {
			return ErrOwnInvitation
		}
		return err
	})
	return name, err
}

// AcceptInvitation links the tab to the user. Without hides, the app asks it later.
func (s *Store) AcceptInvitation(ctx context.Context, userID uuid.UUID, code string, counts bool, hides *bool, today date.Date) (id uuid.UUID, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		var found *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT accept_invitation($1)`, readCode(code)).Scan(&found); err != nil {
			return err
		}
		if found == nil {
			return ErrNotFound
		}
		id = *found
		if _, err := tx.Exec(ctx, `UPDATE links SET hides = coalesce($3, hides) WHERE friend_id = $1 AND id = $2`, userID, id, hides); err != nil {
			return err
		}
		return setCounting(ctx, tx, userID, id, counts, today)
	})
	return id, known(err)
}

// SetCounting decides, from the current cycle on, if the tab counts in what the user can spend.
func (s *Store) SetCounting(ctx context.Context, userID, id uuid.UUID, counts bool, today date.Date) error {
	return s.as(ctx, userID, func(tx pgx.Tx) error {
		return setCounting(ctx, tx, userID, id, counts, today)
	})
}

func setCounting(ctx context.Context, tx pgx.Tx, userID, id uuid.UUID, counts bool, today date.Date) error {
	var owner uuid.UUID
	err := tx.QueryRow(ctx, `SELECT user_id FROM links WHERE friend_id = $1 AND id = $2 FOR UPDATE`, userID, id).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	n, err := calendars(ctx, tx, userID)
	if err != nil {
		return err
	}
	from := n.main.From(n.main.Of(today))
	if _, err := tx.Exec(ctx, `DELETE FROM link_counting WHERE user_id = $1 AND link_id = $2 AND from_day >= $3`, userID, id, from); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO link_counting (user_id, link_id, from_day, counts) VALUES ($1, $2, $3, $4)`, userID, id, from, counts); err != nil {
		return err
	}
	// From here on, the tab itself says what counts, and not what an earlier link of it left.
	_, err = tx.Exec(ctx, `DELETE FROM kept_debts WHERE user_id = $1 AND owner_id = $2 AND date >= $3`, userID, owner, from)
	return err
}

// friendLink is a row that Row-Level Security already gave to the friend.
type friendLink struct {
	ID, OwnerID, PersonID uuid.UUID
	Name                  string
	SeenAt                time.Time
	Counts                bool
	Hides                 *bool
	ClaimID               *uuid.UUID
	ClaimCents            *int64
	ClaimDate             *date.Date
	Refused               bool
}

// OwedTabs are the tabs that others have for the user.
func (s *Store) OwedTabs(ctx context.Context, userID uuid.UUID, today date.Date) ([]Owed, error) {
	return s.owed(ctx, userID, nil, today)
}

func (s *Store) OwedTab(ctx context.Context, userID, id uuid.UUID, today date.Date) (OwedTab, error) {
	all, err := s.owed(ctx, userID, &id, today)
	if err == nil && len(all) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return OwedTab{}, err
	}
	return OwedTab{all[0], all[0].items}, nil
}

// owed is the only place where the app reads as somebody else. The owner and the person come from
// a link that the database gave to the user, and only what is in Owed leaves from here.
func (s *Store) owed(ctx context.Context, userID uuid.UUID, id *uuid.UUID, today date.Date) ([]Owed, error) {
	links, err := list[friendLink](ctx, s, userID, `
		SELECT l.id, l.user_id, l.person_id, l.owner_name, l.seen_at,
			coalesce((SELECT c.counts FROM link_counting c WHERE c.user_id = $1 AND c.link_id = l.id ORDER BY c.from_day DESC LIMIT 1), false),
			l.hides, l.claim_id, l.claim_cents, l.claim_date, l.claim_refused
		FROM links l WHERE l.friend_id = $1 AND ($2::uuid IS NULL OR l.id = $2) ORDER BY l.id`, id)
	if err != nil {
		return nil, err
	}
	all := []Owed{}
	for _, l := range links {
		tab, err := s.Tab(ctx, l.OwnerID, l.PersonID, today)
		if errors.Is(err, ErrNotFound) { // it ended in the meantime
			continue
		}
		if err != nil {
			return nil, err
		}
		o := Owed{ID: l.ID, Name: l.Name, Color: tab.Person.Color, Closed: tab.Person.Closed, Balance: tab.seen.Balance, Next: []OwedNext{}, Counts: l.Counts,
			Hides: l.Hides, Hidden: tab.seen.showsOn != nil, ShowsOn: tab.seen.showsOn, Closings: tab.seen.closings, items: []OwedItem{}}
		for _, next := range tab.Person.Next {
			cents := &next.AmountCents
			if hiding(l.Hides) {
				cents = nil
			}
			o.Next = append(o.Next, OwedNext{next.Cycle, cents})
		}
		if l.ClaimID != nil {
			o.Claim = &OwedClaim{ClaimInput{*l.ClaimID, *l.ClaimCents, *l.ClaimDate}, l.Refused}
		}
		for _, i := range tab.Items {
			item := OwedItem{Date: i.Date, Description: i.Description, Payment: i.Payment, New: !i.Payment && i.added.After(l.SeenAt)}
			if !i.hidden {
				item.AmountCents = &i.AmountCents
			}
			if i.Installment != nil {
				item.Installment = &OwedPart{i.Installment.Number, i.Installment.Count}
			}
			o.News = o.News || item.New
			o.items = append(o.items, item)
		}
		all = append(all, o)
	}
	return all, nil
}

// SetHiding decides if the amounts only show when the invoice closes.
func (s *Store) SetHiding(ctx context.Context, userID, id uuid.UUID, hides bool) error {
	return s.delete(ctx, userID, `UPDATE links SET hides = $3 WHERE friend_id = $1 AND id = $2`, id, hides)
}

// hiding is also true for who was not asked yet: an amount that was seen cannot be unseen.
func hiding(hides *bool) bool { return hides == nil || *hides }

// seenTab is what the friend knows of the amounts.
type seenTab struct {
	budget.Balance
	showsOn  *date.Date  // the first hidden amount
	closings []date.Date // that showed some amount
}

// hide takes from the friend the amounts of the invoices that are still open, except the ones that
// the owner already told. The instalments that were still to come then are not among these.
func (t *Tab) hide(shownAt *time.Time, shownOn *date.Date, main budget.Calendar, today date.Date) {
	var seen []budget.Debt
	for i := range t.Items {
		item := &t.Items[i]
		told := shownAt != nil && !item.added.After(*shownAt) && !main.Of(*shownOn).Before(item.debt.Cycle)
		if item.hidden = !item.Payment && !told && today.Before(item.closes); item.hidden {
			if t.seen.showsOn == nil || item.closes.Before(*t.seen.showsOn) {
				t.seen.showsOn = &item.closes
			}
			continue
		}
		seen = append(seen, item.debt)
		if !item.Payment && !told {
			t.seen.closings = append(t.seen.closings, item.closes)
		}
	}
	t.seen.Balance = budget.Owe(seen, main.Of(today), today)
}

// Notice is who has to know that something happened in a tab, and what to say about it.
type Notice struct {
	UserID uuid.UUID
	ID     uuid.UUID // how that user asks for the tab
	Name   string    // of the other one
}

// ShowAmounts is for the owner to tell how much it is before the invoice closes. There is nobody
// to tell when nothing is hidden.
func (s *Store) ShowAmounts(ctx context.Context, userID, personID uuid.UUID, today date.Date) (to *Notice, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		var n Notice
		err := tx.QueryRow(ctx, `
			SELECT friend_id, id, owner_name FROM links WHERE user_id = $1 AND person_id = $2 AND friend_id IS NOT NULL FOR UPDATE`, userID, personID).Scan(&n.UserID, &n.ID, &n.Name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		tab, err := oneTab(ctx, tx, userID, personID, today)
		if err != nil || !tab.Person.Link.Hides {
			return err
		}
		to = &n
		_, err = tx.Exec(ctx, `UPDATE links SET shown_at = clock_timestamp(), shown_on = $3 WHERE user_id = $1 AND person_id = $2`, userID, personID, today)
		return err
	})
	return to, err
}

// SeeOwed records that the user looked at the tab.
func (s *Store) SeeOwed(ctx context.Context, userID, id uuid.UUID) error {
	return s.delete(ctx, userID, `UPDATE links SET seen_at = now() WHERE friend_id = $1 AND id = $2`, id)
}

// ClaimPayment tells the owner of the tab about a payment. There is one at a time, and another one
// takes its place. The one that was already confirmed does not come back. The owner hears about
// each one once, even if it is sent again.
func (s *Store) ClaimPayment(ctx context.Context, userID, id uuid.UUID, claim ClaimInput) (to *Notice, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		var n Notice
		var before, settled *uuid.UUID
		err := tx.QueryRow(ctx, `
			SELECT user_id, person_id, friend_name, claim_id, settled_id FROM links WHERE friend_id = $1 AND id = $2 FOR UPDATE`, userID, id).Scan(&n.UserID, &n.ID, &n.Name, &before, &settled)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil || (settled != nil && *settled == claim.ID) {
			return err
		}
		if before == nil || *before != claim.ID {
			to = &n
		}
		_, err = tx.Exec(ctx, `
			UPDATE links SET claim_id = $3, claim_cents = $4, claim_date = $5, claim_refused = false WHERE friend_id = $1 AND id = $2`,
			userID, id, claim.ID, claim.AmountCents, claim.Date)
		return err
	})
	return to, err
}

const noClaim = `claim_id = NULL, claim_cents = NULL, claim_date = NULL, claim_refused = false`

// DropClaim is for the friend to give up. It does nothing when there is none.
func (s *Store) DropClaim(ctx context.Context, userID, id uuid.UUID) error {
	return s.delete(ctx, userID, `UPDATE links SET `+noClaim+` WHERE friend_id = $1 AND id = $2`, id)
}

// ClaimAnswer is what the owner says about a payment. A received one is a transaction that exists,
// or a new one in the account.
type ClaimAnswer struct {
	ID            uuid.UUID  `json:"id"`
	Received      bool       `json:"received"`
	TransactionID *uuid.UUID `json:"transaction_id"`
	AccountID     *uuid.UUID `json:"account_id"`
	Description   string     `json:"description"` // of the new one
}

// AnswerClaim gives who has to know that the payment was not found.
func (s *Store) AnswerClaim(ctx context.Context, userID, personID uuid.UUID, answer ClaimAnswer) (to *Notice, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		var claim, settled *uuid.UUID
		var cents *int64
		var day *date.Date
		err := tx.QueryRow(ctx, `
			SELECT claim_id, claim_cents, claim_date, settled_id FROM links WHERE user_id = $1 AND person_id = $2 FOR UPDATE`, userID, personID).Scan(&claim, &cents, &day, &settled)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if answer.Received && settled != nil && *settled == answer.ID { // the first answer was lost
			return nil
		}
		if claim == nil || *claim != answer.ID {
			return ErrStaleClaim
		}
		if !answer.Received {
			var n Notice
			err := tx.QueryRow(ctx, `
				UPDATE links SET claim_refused = true WHERE user_id = $1 AND person_id = $2 AND NOT claim_refused RETURNING friend_id, id, owner_name`, userID, personID).Scan(&n.UserID, &n.ID, &n.Name)
			if errors.Is(err, pgx.ErrNoRows) { // already refused
				return nil
			}
			to = &n
			return err
		}
		if answer.TransactionID != nil {
			tag, err := tx.Exec(ctx, `
				UPDATE transactions SET kind = 'repayment', person_id = $3, category_id = NULL, fixed_id = NULL, goal_id = NULL, updated_at = now()
				WHERE user_id = $1 AND id = $2 AND amount_cents = $4 AND (kind = 'income' OR (kind = 'repayment' AND person_id = $3))`,
				userID, *answer.TransactionID, personID, *cents)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return ErrStaleClaim
			}
		} else if _, err := tx.Exec(ctx, `
			INSERT INTO transactions (user_id, id, account_id, date, amount_cents, kind, description, store, person_id)
			VALUES ($1, $2, $3, $4, $5, 'repayment', $6, $7, $8)`,
			userID, uuid.New(), answer.AccountID, *day, *cents, answer.Description, statement.Store(answer.Description), personID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, reopen, userID, personID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE links SET `+noClaim+`, settled_id = $3, settled_at = now() WHERE user_id = $1 AND person_id = $2`, userID, personID, answer.ID)
		return err
	})
	return to, known(err)
}

// links adds to each tab who else sees it, how much of it they know, and what they say that they paid.
func links(ctx context.Context, tx pgx.Tx, userID uuid.UUID, tabs []Tab, main budget.Calendar, today date.Date) error {
	rows, err := tx.Query(ctx, `
		SELECT l.person_id, l.friend_name, CASE WHEN l.friend_id IS NULL THEN l.code END, CASE WHEN l.friend_id IS NULL THEN l.code_until END,
			l.claim_id, l.claim_cents, l.claim_date, l.claim_refused, l.hides, l.shown_at, l.shown_on, m.id, m.date, m.description
		FROM links l LEFT JOIN LATERAL (
			-- The payment may already be there, from the statement or written by hand. The bank may take
			-- some days, and one that settled the claim before this one is not it.
			SELECT t.id, t.date, t.description FROM transactions t
			WHERE t.user_id = $1 AND t.amount_cents = l.claim_cents AND t.date BETWEEN l.claim_date - 3 AND l.claim_date + 7
				AND (t.kind = 'income' OR (t.kind = 'repayment' AND t.person_id = l.person_id AND (l.settled_at IS NULL OR t.updated_at > l.settled_at)))
			ORDER BY t.kind = 'repayment' DESC, abs(t.date - l.claim_date), t.id LIMIT 1
		) m ON true
		WHERE l.user_id = $1 AND (l.friend_id IS NOT NULL OR l.code_until > now())`, userID)
	if err != nil {
		return err
	}
	var person uuid.UUID
	var l Link
	var claim, match *uuid.UUID
	var cents *int64
	var day, matchDay *date.Date
	var refused bool
	var description *string
	type sees struct {
		Link
		hides   *bool
		shownAt *time.Time
		shownOn *date.Date
	}
	var f sees
	found := map[uuid.UUID]sees{}
	if _, err := pgx.ForEachRow(rows, []any{&person, &l.Name, &l.Code, &l.Until, &claim, &cents, &day, &refused, &f.hides, &f.shownAt, &f.shownOn, &match, &matchDay, &description}, func() error {
		l.Claim = nil
		if claim != nil {
			l.Claim = &Claim{ClaimInput: ClaimInput{*claim, *cents, *day}, Refused: refused}
			if match != nil {
				l.Claim.Match = &Match{*match, *matchDay, *description}
			}
		}
		f.Link = l
		found[person] = f
		return nil
	}); err != nil {
		return err
	}
	for i := range tabs {
		t := &tabs[i]
		f, ok := found[t.Person.ID]
		if !ok {
			continue
		}
		t.Person.Link = &f.Link
		if t.seen.Balance = t.Person.Balance; f.Name == nil || !hiding(f.hides) {
			continue
		}
		t.hide(f.shownAt, f.shownOn, main, today)
		if f.hides == nil {
			t.seen.closings = nil // nobody waits for them
			continue
		}
		f.Link.Hides, f.Link.ShowsOn = t.seen.showsOn != nil, t.seen.showsOn
	}
	return nil
}
