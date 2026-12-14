package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// ConfigJira lê a aba Jira do cliente (RF18, RN27); cliente sem linha devolve
// o Jira desligado com o JQL padrão.
func (s *Store) ConfigJira(ctx context.Context) (domain.ConfigJira, error) {
	c := domain.ConfigJira{JQL: domain.JQLPadrao}
	err := s.db.QueryRowContext(ctx, `SELECT ativo, url, email, jql FROM jira_config WHERE cliente_id = ?`, s.cliente).
		Scan(&c.Ativo, &c.URL, &c.Email, &c.JQL)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	return c, err
}

// SalvarConfigJira grava a aba Jira do cliente.
func (s *Store) SalvarConfigJira(ctx context.Context, c domain.ConfigJira) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO jira_config (cliente_id, ativo, url, email, jql) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (cliente_id) DO UPDATE SET ativo = excluded.ativo, url = excluded.url, email = excluded.email,
		jql = excluded.jql`, s.cliente, bool01(c.Ativo), c.URL, c.Email, c.JQL)
	return traduzir(err)
}

// TarefasJira devolve a última consulta guardada do cliente (RN21) na ordem da
// RN17 e quando foi feita (zero = nunca).
func (s *Store) TarefasJira(ctx context.Context) ([]domain.TarefaJira, time.Time, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT chave, resumo, situacao, categoria, tipo, atualizado_em, consultado_em
		FROM jira_tarefa_cache WHERE cliente_id = ?`, s.cliente)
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
	if _, err := tx.ExecContext(ctx, `DELETE FROM jira_tarefa_cache WHERE cliente_id = ?`, s.cliente); err != nil {
		return err
	}
	quando := consultado.UTC().Format(time.RFC3339)
	for _, t := range tarefas {
		if _, err := tx.ExecContext(ctx, `INSERT INTO jira_tarefa_cache
			(cliente_id, chave, resumo, situacao, categoria, tipo, atualizado_em, consultado_em) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (cliente_id, chave) DO NOTHING`,
			s.cliente, t.Chave, t.Resumo, t.Situacao, domain.CategoriaConhecida(t.Categoria), t.Tipo,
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

// TicketsRecentes devolve os tickets dos últimos lançamentos do cliente, do
// mais recente ao mais antigo, sem repetir (grupo Recentes, RF19; RN18, RN27).
func (s *Store) TicketsRecentes(ctx context.Context, limite int) ([]TicketRecente, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT l.ticket, l.projeto_sistema, l.atividade FROM lancamento l
		JOIN (SELECT ticket, MAX(data || printf('%06d', ordem) || printf('%012d', id)) AS chave
		      FROM lancamento WHERE trim(ticket) <> '' AND `+doCliente+` GROUP BY ticket) u
		  ON u.ticket = l.ticket AND u.chave = l.data || printf('%06d', l.ordem) || printf('%012d', l.id)
		ORDER BY u.chave DESC LIMIT ?`, s.cliente, limite)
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
