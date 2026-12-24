// Package statement reads the OFX files exported by Nubank and compares them with what is
// already recorded. It keeps nothing: the original file and the data of third parties in it are
// gone when it returns.
package statement

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"github.com/Ranieeery/comanda/internal/date"
)

// ErrUnreadable covers everything that is not a statement in reais of one account.
var ErrUnreadable = errors.New("not an OFX statement of one account, in reais")

const maxEntries = 2000

const (
	Checking   = "checking"
	CreditCard = "credit_card"
)

// Statement is a file after the cleaning.
type Statement struct {
	AccountKind string
	From, To    date.Date
	Items       []Item
	Balance     *int64 // at the end, negative when the user owes. nil when the file does not say it.
}

// Opening is what was owed before the first entry: the balance of the bank already has all of them.
func (s Statement) Opening() *int64 {
	if s.Balance == nil {
		return nil
	}
	owed := -*s.Balance
	for _, item := range s.Items {
		owed += item.AmountCents
	}
	return &owed
}

// Item is one entry of a statement.
type Item struct {
	// Key recognizes the entry when the file, or another one with the same period, is imported
	// again. It is a hash, because the original text has data of third parties.
	Key         string
	Date        date.Date
	AmountCents int64
	Kind        string
	Description string
	Store       string
	Installment *Installment
}

type Installment struct {
	Number int `json:"number"`
	Count  int `json:"count"`
}

func Parse(file []byte) (Statement, error) {
	var s Statement
	text := decode(file)
	start := strings.Index(text, "<OFX>")
	if start < 0 {
		return s, ErrUnreadable
	}
	accounts, seen := 0, map[string]int{}
	entry, ledger := map[string]string(nil), false
	var problem error
	fail := func(what string) { problem = errors.Join(problem, fmt.Errorf("%w: %s", ErrUnreadable, what)) }

	for rest := text[start:]; problem == nil; {
		open := strings.IndexByte(rest, '<')
		if open < 0 {
			break
		}
		end := strings.IndexByte(rest[open:], '>')
		if end < 0 {
			break
		}
		tag := strings.ToUpper(rest[open+1 : open+end])
		rest = rest[open+end+1:]
		value := rest
		if next := strings.IndexByte(rest, '<'); next >= 0 {
			value = rest[:next]
		}
		value = strings.TrimSpace(html.UnescapeString(value))

		switch tag {
		case "CCSTMTRS", "STMTRS":
			accounts++
			s.AccountKind = map[string]string{"CCSTMTRS": CreditCard, "STMTRS": Checking}[tag]
		case "CURDEF":
			if value != "BRL" {
				fail("currency")
			}
		case "DTSTART", "DTEND":
			day, err := parseDay(value)
			if err != nil {
				fail(tag)
			}
			if tag == "DTSTART" {
				s.From = day
			} else {
				s.To = day
			}
		case "LEDGERBAL", "/LEDGERBAL":
			ledger = tag == "LEDGERBAL"
		case "BALAMT":
			if cents, err := parseCents(value); err == nil && ledger {
				s.Balance = &cents // the import works without it
			}
		case "STMTTRN":
			entry = map[string]string{}
		case "/STMTTRN":
			if entry == nil {
				fail(tag)
				break
			}
			item, err := read(entry, s.AccountKind)
			entry = nil
			if err != nil {
				fail(err.Error())
				break
			}
			if item.AmountCents == 0 {
				break // says something about the account, and moves no money
			}
			// Two equal entries of a file are two purchases, in the same order in every export.
			seen[item.Key]++
			if n := seen[item.Key]; n > 1 {
				item.Key = hash(item.Key, strconv.Itoa(n))
			}
			if s.Items = append(s.Items, item); len(s.Items) > maxEntries {
				fail("too many entries")
			}
		default:
			if entry != nil && !strings.HasPrefix(tag, "/") {
				entry[tag] = value
			}
		}
	}
	if problem == nil && (accounts != 1 || s.From.Year() < 2000 || s.To.Year() < 2000 || entry != nil) {
		fail("incomplete")
	}
	if problem != nil {
		return Statement{}, problem
	}
	return s, nil
}

func read(entry map[string]string, accountKind string) (Item, error) {
	day, err := parseDay(entry["DTPOSTED"])
	if err != nil || day.Year() < 2000 || day.Year() > 2099 {
		return Item{}, errors.New("DTPOSTED")
	}
	cents, err := parseCents(entry["TRNAMT"])
	if err != nil {
		return Item{}, errors.New("TRNAMT")
	}
	memo := strings.Join(strings.Fields(entry["MEMO"]), " ")
	if memo == "" {
		memo = strings.Join(strings.Fields(entry["NAME"]), " ")
	}
	if entry["FITID"] == "" || memo == "" {
		return Item{}, errors.New("FITID or MEMO")
	}
	item := clean(memo, cents, accountKind)
	item.Date, item.AmountCents = day, cents
	// The FITID alone repeats: a purchase shares it with its tax and its refund.
	item.Key = hash(entry["FITID"], strconv.FormatInt(cents, 10), memo)
	return item, nil
}

// decode ignores the encoding that the file declares, which is wrong for the card.
func decode(file []byte) string {
	file = bytes.TrimPrefix(file, []byte("\xef\xbb\xbf"))
	if utf8.Valid(file) {
		return string(file)
	}
	text, _ := charmap.Windows1252.NewDecoder().Bytes(file) // never fails
	return string(text)
}

// parseDay reads "20261201000000[-3:BRT]". The day is already the one of the bank.
func parseDay(s string) (date.Date, error) {
	if len(s) < 8 {
		return date.Date{}, ErrUnreadable
	}
	return date.Parse(s[:4] + "-" + s[4:6] + "-" + s[6:8])
}

// parseCents reads "-45.9" without going through a floating point number.
func parseCents(s string) (int64, error) {
	digits, negative := strings.CutPrefix(s, "-")
	digits = strings.TrimPrefix(digits, "+")
	whole, fraction, _ := strings.Cut(strings.Replace(digits, ",", ".", 1), ".")
	if len(fraction) > 2 && strings.Trim(fraction[2:], "0") == "" {
		fraction = fraction[:2]
	}
	if whole == "" || len(whole) > 9 || len(fraction) > 2 {
		return 0, ErrUnreadable
	}
	cents, err := strconv.ParseUint(whole+fraction+"00"[len(fraction):], 10, 63)
	if err != nil {
		return 0, ErrUnreadable
	}
	if negative {
		return -int64(cents), nil
	}
	return int64(cents), nil
}

func hash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}
