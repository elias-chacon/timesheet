package store

import (
	"context"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// TarefasJira devolve a última consulta guardada (RN21) na ordem da RN17 e
// quando foi feita (zero = nunca).
func (s *Store) TarefasJira(ctx context.Context) ([]domain.TarefaJira, time.Time, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT chave, resumo, situacao, categoria, tipo, atualizado_em, consultado_em
		FROM jira_tarefa_cache`)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer linhas.Close()
	var tarefas []domain.TarefaJira
	var consultado time.Time
	for linhas.Next() {
		var t domain.TarefaJira
		var atualizado, quando string
		if err := linhas.Scan(&t.Chave, &t.Resumo, &t.Situacao, &t.Categoria, &t.Tipo, &atualizado, &quando); err != nil {
			return nil, time.Time{}, err
		}
		t.AtualizadoEm, _ = time.Parse(time.RFC3339, atualizado)
		consultado, _ = time.Parse(time.RFC3339, quando)
		tarefas = append(tarefas, t)
	}
	if err := linhas.Err(); err != nil {
		return nil, time.Time{}, err
	}
	domain.OrdenarTarefas(tarefas)
	return tarefas, consultado, nil
}

// SubstituirTarefasJira troca o cache pela consulta bem-sucedida (RN21).
func (s *Store) SubstituirTarefasJira(ctx context.Context, tarefas []domain.TarefaJira, consultado time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM jira_tarefa_cache`); err != nil {
		return err
	}
	quando := consultado.UTC().Format(time.RFC3339)
	for _, t := range tarefas {
		if _, err := tx.ExecContext(ctx, `INSERT INTO jira_tarefa_cache
			(chave, resumo, situacao, categoria, tipo, atualizado_em, consultado_em) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (chave) DO NOTHING`,
			t.Chave, t.Resumo, t.Situacao, domain.CategoriaConhecida(t.Categoria), t.Tipo,
			t.AtualizadoEm.UTC().Format(time.RFC3339), quando); err != nil {
			return traduzir(err)
		}
	}
	return tx.Commit()
}

// TicketRecente é um ticket já lançado, com o último Projeto/Sistema e atividade usados.
type TicketRecente struct {
	Ticket         string
	ProjetoSistema string
	Atividade      string
}

// TicketsRecentes devolve os tickets dos últimos lançamentos, do mais recente
// ao mais antigo, sem repetir (grupo Recentes, RF19; RN18).
func (s *Store) TicketsRecentes(ctx context.Context, limite int) ([]TicketRecente, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT l.ticket, l.projeto_sistema, l.atividade FROM lancamento l
		JOIN (SELECT ticket, MAX(data || printf('%06d', ordem) || printf('%012d', id)) AS chave
		      FROM lancamento WHERE trim(ticket) <> '' GROUP BY ticket) u
		  ON u.ticket = l.ticket AND u.chave = l.data || printf('%06d', l.ordem) || printf('%012d', l.id)
		ORDER BY u.chave DESC LIMIT ?`, limite)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	var lista []TicketRecente
	for linhas.Next() {
		var r TicketRecente
		if err := linhas.Scan(&r.Ticket, &r.ProjetoSistema, &r.Atividade); err != nil {
			return nil, err
		}
		lista = append(lista, r)
	}
	return lista, linhas.Err()
}
