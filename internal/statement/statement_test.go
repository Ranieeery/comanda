package statement

import (
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"uuid"

	"golang.org/x/text/encoding/charmap"

	"github.com/Ranieeery/comanda/internal/date"
)

func load(t testing.TB, name string) []byte {
	t.Helper()
	file, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func parse(t *testing.T, file []byte) Statement {
	t.Helper()
	s, err := Parse(file)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func day(s string) date.Date {
	d, err := date.Parse(s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestCard(t *testing.T) {
	s := parse(t, load(t, "card.ofx"))
	if s.AccountKind != CreditCard || s.From != day("2026-11-24") || s.To != day("2026-12-25") {
		t.Errorf("read %+v", s)
	}
	if opening := s.Opening(); opening == nil || *opening != 250000 { // which is what was paid of the invoice before
		t.Errorf("the invoice opened with %v", opening)
	}
	if s := parse(t, []byte(strings.Replace(string(load(t, "card.ofx")), "<BALAMT>-637.64</BALAMT>", "<BALAMT></BALAMT>", 1))); s.Opening() != nil || len(s.Items) == 0 {
		t.Error("without a balance the file still imports, and says nothing of the invoice before")
	}
	for i, want := range []Item{
		{Date: day("2026-12-22"), AmountCents: 12000, Kind: Refund, Description: `Estorno de "LOJA EXEMPLO" (Loja Exemplo)`},
		{Date: day("2026-12-20"), AmountCents: -8990, Kind: Expense, Description: "Padaria Exemplo"},
		{Date: day("2026-12-18"), AmountCents: -25000, Kind: Expense, Description: "Software *Exemplo"},
		{Date: day("2026-12-18"), AmountCents: -875, Kind: Expense, Description: "IOF de compra internacional"},
		{Date: day("2026-12-15"), AmountCents: -3500, Kind: Expense, Description: "Café & Prosa"},
		{Date: day("2026-12-15"), AmountCents: -3500, Kind: Expense, Description: "Café & Prosa"},
		{Date: day("2026-12-01"), AmountCents: 250000, Kind: Transfer, Description: "Pagamento recebido"},
		{Date: day("2026-12-05"), AmountCents: -9999, Kind: Expense, Description: "Loja Exemplo", Installment: &Installment{1, 3}},
		{Date: day("2026-11-25"), AmountCents: -18900, Kind: Expense, Description: "Eletro Exemplo", Installment: &Installment{10, 12}},
		{Date: day("2026-11-24"), AmountCents: -5000, Kind: Expense, Description: "99"},
	} {
		check(t, s.Items[i], want)
	}
	keys := map[string]bool{}
	for _, item := range s.Items {
		keys[item.Key] = true
	}
	if len(s.Items) != 10 || len(keys) != 10 {
		t.Errorf("%d items with %d keys", len(s.Items), len(keys))
	}
}

func TestCheckingKeepsOnlyTheNameOfOtherPeople(t *testing.T) {
	s := parse(t, load(t, "checking.ofx"))
	if s.AccountKind != Checking || len(s.Items) != 9 {
		t.Fatalf("read %+v", s)
	}
	for i, want := range []Item{
		{Date: day("2026-12-01"), AmountCents: 480000, Kind: Income, Description: "Pix de Empresa Ficticia de Testes Ltda"},
		{Date: day("2026-12-03"), AmountCents: -15000, Kind: Expense, Description: "Pix para Ana Exemplo de Souza"},
		{Date: day("2026-12-04"), AmountCents: -6000, Kind: Expense, Description: "Pix para Fulano de Tal"},
		{Date: day("2026-12-06"), AmountCents: 7000, Kind: Income, Description: "Transferência de Beltrano"},
		{Date: day("2026-12-07"), AmountCents: -2250, Kind: Expense, Description: "Mercado Exemplo"},
		{Date: day("2026-12-08"), AmountCents: -1500, Kind: Expense, Description: "99"},
		{Date: day("2026-12-09"), AmountCents: 1500, Kind: Refund, Description: "Estorno de 99"},
		{Date: day("2026-12-10"), AmountCents: -250000, Kind: Transfer, Description: "Pagamento de fatura"},
		{Date: day("2026-12-11"), AmountCents: -50000, Kind: Transfer, Description: "Aplicação RDB"},
	} {
		check(t, s.Items[i], want)
	}
}

func check(t *testing.T, got, want Item) {
	t.Helper()
	installment := func(i *Installment) Installment {
		if i == nil {
			return Installment{}
		}
		return *i
	}
	if got.Date != want.Date || got.AmountCents != want.AmountCents || got.Kind != want.Kind || got.Description != want.Description ||
		installment(got.Installment) != installment(want.Installment) || len(got.Key) != 64 || got.Store != Store(want.Description) {
		t.Errorf("got  %+v %v\nwant %+v %v", got, got.Installment, want, want.Installment)
	}
}

func TestRefundOfAnInstalmentIsNotAnInstalment(t *testing.T) {
	if got := clean("Estorno - Loja - Parcela 1/3", 100, CreditCard); got.Installment != nil || got.Kind != Refund {
		t.Errorf("%+v", got)
	}
}

// Whatever the bank writes around it, no document, branch or account number gets through.
func TestThirdPartyDataNeverStays(t *testing.T) {
	leaks := regexp.MustCompile(`[•*]|\d{4,}|(?i)ag[êe]ncia|conta:|banco`)
	for _, memo := range []string{
		"Transferência enviada pelo Pix - ANA - •••.123.456-•• - BANCO X (0999) Agência: 1 Conta: 7654321-0",
		"Transferência enviada pelo Pix - ANA - 123.456.789-09 - BANCO X (0999) Agência: 1 Conta: 7654321-0",
		"Transferência enviada pelo Pix - ANA 123.456.789-09 - BANCO X (0999) Agência: 1 Conta: 7654321-0",
		"Transferência enviada pelo Pix - ANA 12345678909 Agência: 1 Conta: 7654321-0",
		"Transferência enviada pelo Pix - ANA Agência: 1 Conta: 7654321-0",
		"Transferência recebida pelo Pix - A/B LTDA - 12.345.678/0001-95 - X (0999) Agência: 1 Conta: 7654321-0",
		"Transferência Recebida - Ana - •••.123.456-•• - BANCO X (0999) Agência: 1 Conta: 1-1",
		"Pix enviado - ANA - ***.123.456-** - BANCO X",
		"Reembolso recebido pelo Pix - ANA - 12345678000195 - BANCO X",
		"Pagamento de fatura Agência: 1 Conta: 7654321-0",
		"Compra no débito - FULANO 12345678909",
		"FULANO DE TAL 12.345.678/0001-95",
	} {
		for _, cents := range []int64{-100, 100} {
			if got := clean(memo, cents, Checking).Description; leaks.MatchString(got) {
				t.Errorf("%q became %q", memo, got)
			}
		}
	}
}

func TestReadsOtherWaysOfWriting(t *testing.T) {
	want := parse(t, load(t, "card.ofx"))
	text := string(load(t, "card.ofx"))
	windows, err := charmap.Windows1252.NewEncoder().String(text)
	if err != nil {
		t.Fatal(err)
	}
	closing := regexp.MustCompile(`</(MEMO|FITID|TRNAMT|DTPOSTED|TRNTYPE|CURDEF|DTSTART|DTEND)>`)
	for name, file := range map[string]string{
		"Windows line endings":         strings.ReplaceAll(text, "\n", "\r\n"),
		"Windows-1252":                 windows,
		"byte order mark":              "\xef\xbb\xbf" + text,
		"fields without a closing tag": closing.ReplaceAllString(text, ""),
		"comma in the amounts":         regexp.MustCompile(`(<TRNAMT>-?\d+)\.`).ReplaceAllString(text, "$1,"),
	} {
		got := parse(t, []byte(file))
		for i := range want.Items {
			if got.Items[i].Key != want.Items[i].Key || got.Items[i].Description != want.Items[i].Description {
				t.Errorf("%s: item %d became %+v", name, i, got.Items[i])
			}
		}
	}
}

func TestRefusesOtherFiles(t *testing.T) {
	text := string(load(t, "card.ofx"))
	for name, file := range map[string]string{
		"empty": "", "spreadsheet": "date,title,amount\n2026-12-01,Loja,10.00", "page": "<html><body>x</body></html>",
		"dollars":         strings.Replace(text, "BRL", "USD", 1),
		"cut in the end":  text[:len(text)/2],
		"cut in an entry": text[:strings.LastIndex(text, "<MEMO>")],
		"two accounts":    strings.Replace(text, "</CCSTMTRS>", "</CCSTMTRS><CCSTMTRS><CURDEF>BRL</CCSTMTRS>", 1),
		"impossible date": strings.Replace(text, "20261220", "20261340", 1),
		"huge amount":     strings.Replace(text, "-89.90", "-9999999999.00", 1),
		"broken amount":   strings.Replace(text, "-89.90", "-8x9.90", 1),
		"no identifier":   strings.Replace(text, "<FITID>c-2", "<FITID>", 1),
	} {
		if s, err := Parse([]byte(file)); !errors.Is(err, ErrUnreadable) {
			t.Errorf("%s: read %d items, %v", name, len(s.Items), err)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add(load(f, "card.ofx"))
	f.Add(load(f, "checking.ofx"))
	f.Fuzz(func(t *testing.T, file []byte) {
		s, _ := Parse(file)
		for _, item := range s.Items {
			if item.AmountCents == 0 || item.Description == "" || len([]rune(item.Description)) > maxDescription {
				t.Errorf("%+v", item)
			}
		}
	})
}

func TestStore(t *testing.T) {
	for _, same := range [][2]string{
		{"Uber *TRIP", "UBER* TRIP"}, {"Açaí do Zé", "ACAI DO ZE"}, {"Café & Prosa", "cafe e prosa"}, {"Posto Avenida 123", "Posto Avenida 456"}, {"99", "99"},
	} {
		if Store(same[0]) != Store(same[1]) {
			t.Errorf("%q and %q are different stores", same[0], same[1])
		}
	}
	if Store("99") == Store("88") || Store("Padaria") == Store("Farmácia") || Store("99") == "" {
		t.Error("different stores are the same")
	}
}

func TestReconcile(t *testing.T) {
	record := func(when string, cents int64, description string, installment ...int) Recorded {
		r := Recorded{ID: uuid.New(), Date: day(when), AmountCents: cents, Description: description, Store: Store(description)}
		if len(installment) == 2 {
			r.Installment, r.Expected = &Installment{installment[0], installment[1]}, true
		}
		return r
	}
	item := func(when string, cents int64, description string, installment ...int) Item {
		r := record(when, cents, description, installment...)
		return Item{Key: r.ID.String(), Date: r.Date, AmountCents: cents, Description: description, Store: r.Store, Installment: r.Installment}
	}
	const none, sure, maybe = "none", "sure", "maybe"

	for name, c := range map[string]struct {
		item     Item
		recorded []Recorded
		want     string
		which    int
	}{
		"same amount and day":                       {item("2026-12-10", -5000, "PAG*Loja"), []Recorded{record("2026-12-10", -5000, "Presente")}, sure, 0},
		"same amount, three days":                   {item("2026-12-10", -5000, "Loja"), []Recorded{record("2026-12-07", -5000, "Loja")}, sure, 0},
		"same amount, a week":                       {item("2026-12-10", -5000, "Loja"), []Recorded{record("2026-12-03", -5000, "x")}, maybe, 0},
		"same amount, too long ago":                 {item("2026-12-10", -5000, "Loja"), []Recorded{record("2026-12-02", -5000, "Loja")}, none, 0},
		"the closest day wins":                      {item("2026-12-10", -5000, "Loja"), []Recorded{record("2026-12-08", -5000, "x"), record("2026-12-11", -5000, "y")}, sure, 1},
		"the same store wins":                       {item("2026-12-10", -5000, "Loja"), []Recorded{record("2026-12-10", -5000, "x"), record("2026-12-12", -5000, "loja")}, sure, 1},
		"a tip was added":                           {item("2026-12-10", -11000, "BAR DO ZE LTDA"), []Recorded{record("2026-12-10", -10000, "Bar do Zé")}, maybe, 0},
		"another store, another amount":             {item("2026-12-10", -11000, "Bar"), []Recorded{record("2026-12-10", -10000, "Padaria")}, none, 0},
		"same store, far amount":                    {item("2026-12-10", -11000, "Bar do Zé"), []Recorded{record("2026-12-10", -5000, "Bar do Zé")}, none, 0},
		"a refund is not the purchase":              {item("2026-12-10", 5000, "Loja"), []Recorded{record("2026-12-10", -5000, "Loja")}, none, 0},
		"expected instalment, any date":             {item("2026-11-25", -3333, "Loja", 2, 3), []Recorded{record("2027-01-05", -3334, "loja", 2, 3)}, sure, 0},
		"another instalment":                        {item("2026-11-25", -3333, "Loja", 3, 3), []Recorded{record("2026-11-25", -3333, "Loja", 2, 3)}, none, 0},
		"instalment with another name":              {item("2026-11-25", -3333, "MKTPLACE", 2, 3), []Recorded{record("2026-12-05", -3333, "Tênis", 2, 3)}, maybe, 0},
		"instalment of the price of something else": {item("2026-12-05", -10000, "Loja", 1, 3), []Recorded{record("2026-12-05", -10000, "Farmácia"), record("2026-12-05", -10000, "Tênis", 1, 3)}, maybe, 1},
		"equal purchase of long ago":                {item("2026-12-05", -3333, "Loja", 2, 3), []Recorded{record("2026-09-05", -3333, "Loja", 2, 3)}, none, 0},
		"later instalment of a whole purchase":      {item("2026-12-05", -10000, "Loja", 3, 10), []Recorded{record("2026-12-05", -100000, "Tênis")}, none, 0},
		"purchase written down at once":             {item("2026-12-05", -3333, "Loja", 1, 3), []Recorded{record("2026-12-05", -10000, "Tênis")}, maybe, 0},
		"an instalment is not a coincidence":        {item("2026-12-05", -3333, "Bar"), []Recorded{record("2026-12-05", -3333, "Loja", 1, 3)}, none, 0},
	} {
		got, found := Reconcile([]Item{c.item}, c.recorded)[c.item.Key]
		state := none
		if found && got.Sure {
			state = sure
		} else if found {
			state = maybe
		}
		if state != c.want || (found && got.Recorded.ID != c.recorded[c.which].ID) {
			t.Errorf("%s: %s with %q, want %s", name, state, got.Recorded.Description, c.want)
		}
	}

	// Two purchases do not take the same record, and the sure pair goes first.
	first, second := item("2026-12-12", -5000, "Loja"), item("2026-12-10", -5000, "Loja")
	first.Date = day("2026-12-16")
	only := record("2026-12-10", -5000, "Loja")
	got := Reconcile([]Item{first, second}, []Recorded{only})
	if _, taken := got[first.Key]; taken || got[second.Key].Recorded.ID != only.ID {
		t.Errorf("matched %+v", got)
	}
}
