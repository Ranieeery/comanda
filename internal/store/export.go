package store

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Ranieeery/comanda/internal/statement"
)

// exported are the tables that go in the file. A test checks that no other table is forgotten.
var exported = []string{
	"accounts", "categories", "people", "transactions", "shares", "plans", "closings", "budgets", "fixed_expenses", "fixed_amounts", "goals", "goal_moves", "imports", "kept_debts",
}

// Export is a JSON with everything that the user recorded.
func (s *Store) Export(ctx context.Context, userID uuid.UUID) (data []byte, err error) {
	parts := make([]string, len(exported))
	for i, table := range exported {
		parts[i] = fmt.Sprintf(`'%[1]s', (SELECT coalesce(jsonb_agg(to_jsonb(t) - 'user_id' ORDER BY to_jsonb(t)::text), '[]') FROM %[1]s t WHERE user_id = $1)`, table)
	}
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT jsonb_pretty(jsonb_build_object('user', (SELECT jsonb_build_object('name', name, 'timezone', timezone) FROM users WHERE id = $1),
				'exported_at', now(), `+strings.Join(parts, ", ")+`))`, userID).Scan(&data)
	})
	return data, err
}

var kindNames = map[string]string{
	statement.Expense: "Gasto", statement.Income: "Entrada", statement.Refund: "Estorno", statement.Transfer: "Entre contas",
	statement.Repayment: "Pagamento de comanda",
}

// ExportCSV has a line for each transaction, as spreadsheets in Brazil expect: separated by
// semicolons, with a comma in the numbers.
func (s *Store) ExportCSV(ctx context.Context, userID uuid.UUID) ([]byte, error) {
	var file bytes.Buffer
	file.WriteString("\ufeff") // tells Excel that it is UTF-8
	out := csv.NewWriter(&file)
	out.Comma = ';'
	out.UseCRLF = true
	out.Write([]string{"Data", "Descrição", "Valor", "Parte de outras pessoas", "Pessoas", "Tipo", "Conta", "Categoria", "Gasto fixo", "Parcela", "Prevista"})
	err := s.as(ctx, userID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT to_char(t.date, 'DD/MM/YYYY'), t.description, t.amount_cents,
				coalesce((SELECT sum(s.amount_cents) FROM shares s WHERE s.user_id = $1 AND s.transaction_id = t.id), 0)::bigint,
				coalesce(w.name, (SELECT string_agg(p.name, ', ' ORDER BY p.name) FROM shares s JOIN people p ON p.user_id = $1 AND p.id = s.person_id
					WHERE s.user_id = $1 AND s.transaction_id = t.id), ''),
				t.kind, a.name, coalesce(c.name, ''), coalesce(f.name, ''), coalesce(t.installment || ' de ' || p.count, ''), t.expected
			FROM transactions t
			JOIN accounts a ON a.user_id = $1 AND a.id = t.account_id
			LEFT JOIN categories c ON c.user_id = $1 AND c.id = t.category_id
			LEFT JOIN fixed_expenses f ON f.user_id = $1 AND f.id = t.fixed_id
			LEFT JOIN plans p ON p.user_id = $1 AND p.id = t.plan_id
			LEFT JOIN people w ON w.user_id = $1 AND w.id = t.person_id
			WHERE t.user_id = $1 ORDER BY t.date, t.created_at, t.id`, userID)
		if err != nil {
			return err
		}
		var day, description, people, kind, account, category, fixed, installment string
		var cents, shared int64
		var expected bool
		_, err = pgx.ForEachRow(rows, []any{&day, &description, &cents, &shared, &people, &kind, &account, &category, &fixed, &installment, &expected}, func() error {
			future := ""
			if expected {
				future = "Sim"
			}
			return out.Write([]string{day, plain(description), reais(cents), reais(shared), plain(people), kindNames[kind], plain(account), plain(category), plain(fixed), installment, future})
		})
		return err
	})
	out.Flush()
	return file.Bytes(), err
}

func reais(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return fmt.Sprintf("%s%d,%02d", sign, cents/100, cents%100)
}

// plain keeps a spreadsheet from running a text as a formula.
func plain(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}
	return text
}
