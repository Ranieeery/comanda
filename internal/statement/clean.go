package statement

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	Expense   = "expense"
	Income    = "income"
	Refund    = "refund"
	Transfer  = "transfer"  // between accounts of the user, such as paying the card
	Repayment = "repayment" // from someone who owed the user
)

const maxDescription = 200

var (
	parcel = regexp.MustCompile(`^(.*?)\s*-\s*Parcela (\d{1,2})/(\d{1,2})$`)

	// CPF and CNPJ, whole or masked, and any long number. The legal name of a sole trader in
	// Brazil often ends with their CPF.
	document = regexp.MustCompile(`[•*\d][•*\d.]{4,}[/-]?[•*\d]*-?[•*\d]{2,}`)
	bankData = regexp.MustCompile(`(?i)\s*(Agência|Agencia|Conta):.*$`)

	person = regexp.MustCompile(`^(Estorno - )?(Transferência|Transferencia|Reembolso|Pix) (enviada|enviado|recebida|recebido|Recebida|Recebido|devolvida|devolvido)( pelo Pix| via Pix)? - (.*)$`)
	debit  = regexp.MustCompile(`^(Estorno - )?Compra no débito( via NuPay)? - (.*)$`)
	own    = regexp.MustCompile(`(?i)^(pagamento recebido|pagamento de fatura|pagamento da fatura|aplicação rdb|resgate rdb|dinheiro guardado|dinheiro resgatado|valor adicionado)\b`)
)

// clean turns the text of the bank into a description without data of third parties: from
// other people only the name stays.
func clean(memo string, cents int64, accountKind string) Item {
	item := Item{Kind: Expense}
	if cents > 0 {
		item.Kind = Income
		if accountKind == CreditCard {
			item.Kind = Refund // money only comes into a card as a refund or a payment
		}
	}
	text := norm.NFC.String(memo)
	if strings.HasPrefix(text, "Estorno") && cents > 0 {
		item.Kind = Refund
	}

	if m := parcel.FindStringSubmatch(text); m != nil && cents < 0 { // the refund of an instalment is not one
		number, _ := strconv.Atoi(m[2])
		count, _ := strconv.Atoi(m[3])
		if number >= 1 && number <= count && count >= 2 {
			text, item.Installment = m[1], &Installment{Number: number, Count: count}
		}
	}

	switch {
	case own.MatchString(text):
		item.Kind = Transfer
		text = bankData.ReplaceAllString(text, "")
	case person.MatchString(text):
		m := person.FindStringSubmatch(text)
		name, _, _ := strings.Cut(m[5], " - ") // what follows is the document and the bank
		name = title(bankData.ReplaceAllString(document.ReplaceAllString(name, ""), ""))
		direction := "Pix para "
		if !strings.Contains(m[4], "Pix") {
			direction = "Transferência para "
		}
		if cents > 0 {
			direction = strings.Replace(direction, "para", "de", 1)
		}
		if text = strings.TrimSpace(direction + name); name == "" {
			text = strings.Fields(direction)[0]
		}
		if m[1] != "" {
			text = "Estorno de " + text
		}
	case debit.MatchString(text):
		m := debit.FindStringSubmatch(text)
		if text = m[3]; m[1] != "" {
			text = "Estorno de " + text
		}
	}

	text = strings.Trim(strings.Join(strings.Fields(document.ReplaceAllString(text, "")), " "), " -,/")
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
	if utf8.RuneCountInString(text) > maxDescription {
		text = string([]rune(text)[:maxDescription])
	}
	if text == "" {
		text = "Sem descrição"
	}
	item.Description, item.Store = text, Store(text)
	return item
}

// title writes "MARIA DA SILVA" as "Maria da Silva", and leaves mixed case alone.
func title(name string) string {
	words := strings.Fields(strings.Trim(name, " -/"))
	if name != strings.ToUpper(name) {
		return strings.Join(words, " ")
	}
	for i, word := range words {
		word = strings.ToLower(word)
		switch {
		case i > 0 && (word == "de" || word == "da" || word == "do" || word == "das" || word == "dos" || word == "e"):
		default:
			first, size := utf8.DecodeRuneInString(word)
			word = string(unicode.ToUpper(first)) + word[size:]
		}
		words[i] = word
	}
	return strings.Join(words, " ")
}

// Store identifies where a purchase was made, ignoring case, accents, punctuation, "&" in
// place of "e", and the numbers that some stores add to each purchase.
func Store(description string) string {
	var letters, all strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(strings.ReplaceAll(description, "&", "e"))) {
		switch {
		case unicode.IsLetter(r):
			letters.WriteRune(r)
			all.WriteRune(r)
		case unicode.IsDigit(r):
			all.WriteRune(r)
		}
	}
	if letters.Len() < 3 {
		return all.String() // a name such as "99" is only made of digits
	}
	return letters.String()
}
