package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/Ranieeery/comanda/internal/budget"
	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/push"
	"github.com/Ranieeery/comanda/internal/store"
)

// Notify tells each person what falls due tomorrow and who is late. It runs once a day, and
// running it again only reaches the devices where it failed.
func Notify(ctx context.Context, db *store.Store, opts Options, now time.Time) error {
	users, err := db.PushUsers(ctx)
	if err != nil {
		return err
	}
	s := &server{db: db, google: opts.Google != nil, local: opts.LocalLogin, push: opts.Push}
	if opts.Google != nil {
		s.access = opts.Google.access()
	}
	var errs []error
	sent := 0
	for _, id := range users {
		n, err := s.notify(ctx, id, now)
		sent += n
		if err != nil { // the others still have to know
			errs = append(errs, err)
		}
	}
	slog.InfoContext(ctx, "notified", "users", len(users), "sent", sent, "failed", len(errs))
	return errors.Join(errs...)
}

func (s *server) notify(ctx context.Context, userID uuid.UUID, now time.Time) (sent int, err error) {
	devices, err := s.db.PushDevices(ctx, userID)
	if err != nil {
		return 0, err
	}
	user, err := s.db.User(ctx, userID)
	if err != nil {
		return 0, err
	}
	zone, err := time.LoadLocation(user.Timezone)
	if err != nil {
		return 0, err
	}
	today, err := date.Parse(now.In(zone).Format(time.DateOnly))
	if err != nil {
		return 0, err
	}
	key, err := s.db.PushKey(ctx, userID)
	if err != nil {
		return 0, err
	}
	cycle, err := s.db.Cycle(ctx, userID, today, nil)
	if err != nil {
		return 0, err
	}
	people, err := s.db.People(ctx, userID, today)
	if err != nil {
		return 0, err
	}

	owed, err := s.db.OwedTabs(ctx, userID, today)
	if err != nil {
		return 0, err
	}
	accounts, err := s.db.Accounts(ctx, userID)
	if err != nil {
		return 0, err
	}
	outflows := slices.DeleteFunc(cycle.Outflows, func(o budget.Outflow) bool { return o.Kind == "invoice" && !dueDayKnown(accounts, o.Name) })

	var errs []error
	for _, d := range devices {
		if !s.mayEnter(d.Access) || (d.NotifiedOn != nil && !d.NotifiedOn.Before(today)) {
			continue
		}
		n, err := s.deliver(ctx, userID, key, d, notices(today, d.NotifiedOn, outflows, people, owed)...)
		sent += n
		if err == nil {
			err = s.db.Notified(ctx, userID, d.SessionID, today)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return sent, errors.Join(errs...)
}

// deliver forgets a device that is gone, which is not an error.
func (s *server) deliver(ctx context.Context, userID uuid.UUID, key []byte, d store.PushDevice, messages ...push.Message) (sent int, err error) {
	for _, message := range messages {
		if err = s.push.Send(ctx, key, d.Device, message); errors.Is(err, push.ErrGone) {
			return sent, s.db.DeletePushDevice(ctx, userID, d.SessionID)
		}
		if err != nil {
			return sent, err
		}
		sent++
	}
	return sent, nil
}

// tell shows something now in the devices of someone else. What happened is already recorded, and
// shows in the app of that person, so a failure is only for the log. It ends before the answer,
// because after that Cloud Run stops giving the processor.
func (s *server) tell(ctx context.Context, userID uuid.UUID, message push.Message) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	devices, err := s.db.PushDevices(ctx, userID)
	var key []byte
	if err == nil && len(devices) > 0 {
		key, err = s.db.PushKey(ctx, userID)
	}
	if err != nil {
		slog.ErrorContext(ctx, "telling someone", "error", err)
		return
	}
	var all sync.WaitGroup
	for _, d := range devices {
		if !s.mayEnter(d.Access) {
			continue
		}
		all.Go(func() {
			if _, err := s.deliver(ctx, userID, key, d, message); err != nil {
				slog.ErrorContext(ctx, "telling someone", "error", err)
			}
		})
	}
	all.Wait()
}

// dueDayKnown is false for a card whose invoice only has a date to be in some cycle.
func dueDayKnown(accounts []store.Account, card string) bool {
	return slices.ContainsFunc(accounts, func(a store.Account) bool { return a.Name == card && a.DueDay != nil })
}

// notices are the news since the last day on which a device heard from the app, nil if never.
// They say what and who, but not how much, because the lock screen shows them.
func notices(today date.Date, last *date.Date, outflows []budget.Outflow, people []store.Person, owed []store.Owed) []push.Message {
	since := today.AddDays(-2)
	if last != nil && since.Before(*last) {
		since = *last
	}
	var out []push.Message
	due := func(day date.Date, title string) {
		var names []string
		for _, o := range outflows {
			switch {
			case o.Date != day:
			case o.Kind == "invoice":
				names = append(names, "Fatura "+o.Name)
			default:
				names = append(names, o.Name)
			}
		}
		if len(names) > 0 {
			out = append(out, push.Message{Title: title, Body: join(names), Tag: "due-" + day.String(), URL: "/#saidas"})
		}
		// The debts to other people, which may not leave the account by themselves.
		names = nil
		url := "/#comandas"
		for _, t := range owed {
			if t.Due != nil && *t.Due == day && (t.Claim == nil || t.Claim.Refused) {
				names = append(names, "Comanda com "+t.Name)
				url = "/#devo/" + t.ID.String()
			}
		}
		if len(names) > 1 {
			url = "/#comandas"
		}
		if len(names) > 0 {
			out = append(out, push.Message{Title: title, Body: join(names), Tag: "owed-" + day.String(), URL: url})
		}
	}
	if since.Before(today.AddDays(-1)) { // yesterday nobody told that it was tomorrow
		due(today, "Vence hoje")
	}
	due(today.AddDays(1), "Vence amanhã")

	for _, t := range owed {
		closed := slices.ContainsFunc(t.Closings, func(day date.Date) bool { return since.Before(day) && !today.Before(day) })
		if closed && t.OwedCents > 0 {
			out = append(out, push.Message{Title: "Já dá para ver o valor", Body: "A fatura da comanda com " + t.Name + " fechou.", Tag: "tab-" + t.ID.String(), URL: "/#devo/" + t.ID.String()})
		}
	}

	var late []string
	for _, p := range people {
		if p.LateSince != nil && becameLate(*p.LateSince, since, today) {
			late = append(late, p.Name)
		}
	}
	if len(late) > 0 {
		title := "Comanda em atraso"
		if len(late) > 1 {
			title = "Comandas em atraso"
		}
		out = append(out, push.Message{Title: title, Body: join(late), Tag: "late", URL: "/#comandas"})
	}
	return out
}

// becameLate is true on the day after the debt fell due, and again every month while it is not
// paid. The day it fell due has to be from since until yesterday.
func becameLate(due, since, today date.Date) bool {
	for months := 0; ; months++ {
		day := due.AddMonths(months)
		if !day.Before(today) {
			return false
		}
		if !day.Before(since) {
			return true
		}
	}
}

const maxNames = 5

// join writes "a, b e c".
func join(names []string) string {
	if extra := len(names) - maxNames; extra > 0 {
		return fmt.Sprintf("%s e mais %d", strings.Join(names[:maxNames], ", "), extra)
	}
	last := len(names) - 1
	if last == 0 {
		return names[0]
	}
	return strings.Join(names[:last], ", ") + " e " + names[last]
}
