package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

const colunasPlanilha = `id, inicio, fim, titulo, cab_titulo, cab_colaborador, cab_projeto, cab_perfil,
	coluna_inicial, logo_id, logo_fundo, origem, criada_em, enviada_em, enviada_para`

const colunasLancamento = `id, planilha_id, data, ordem, ajuste, projeto_sistema, ticket, elemento_pep, atividade, tarefa,
	preenchido_feriado_id, preenchido_ferias_id`

// doCliente restringe lançamentos às planilhas do cliente (um ID de outro
// cliente vira ErrNaoEncontrado, RN27); o parâmetro é o cliente.
const doCliente = `planilha_id IN (SELECT id FROM planilha WHERE cliente_id = ?)`

// CriarPlanilha grava a planilha do cliente e suas linhas numa transação.
// Período já existente no cliente devolve ErrDuplicado (RF03).
func (s *Store) CriarPlanilha(ctx context.Context, p domain.Planilha, linhas []domain.Lancamento) (int64, error) {
	var id int64
	err := s.emTransacao(ctx, func(tx *sql.Tx) error {
		var err error
		if id, err = inserirPlanilha(ctx, tx, s.cliente, p); err != nil {
			return err
		}
		for _, l := range linhas {
			l.PlanilhaID = id
			if _, err := inserirLancamento(ctx, tx, l); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

func inserirPlanilha(ctx context.Context, ex executor, cliente int64, p domain.Planilha) (int64, error) {
	res, err := ex.ExecContext(ctx, `INSERT INTO planilha (cliente_id, inicio, fim, titulo, cab_titulo, cab_colaborador,
		cab_projeto, cab_perfil, coluna_inicial, logo_id, logo_fundo, origem, criada_em)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cliente, formatarData(p.Inicio), formatarData(p.Fim), p.Titulo, p.Cabecalho.Titulo, p.Cabecalho.Colaborador,
		p.Cabecalho.Projeto, p.Cabecalho.Perfil, p.ColunaInicial, idOuNulo(p.LogoID), p.LogoFundo, string(p.Origem),
		p.CriadaEm.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, traduzir(err)
	}
	return res.LastInsertId()
}

// Planilhas lista as do cliente, da mais recente para a mais antiga (RF05).
func (s *Store) Planilhas(ctx context.Context) ([]domain.Planilha, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT `+colunasPlanilha+` FROM planilha WHERE cliente_id = ?
		ORDER BY inicio DESC`, s.cliente)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	var lista []domain.Planilha
	for linhas.Next() {
		p, err := lerPlanilha(linhas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, p)
	}
	return lista, linhas.Err()
}

// Planilha busca uma planilha do cliente pelo ID.
func (s *Store) Planilha(ctx context.Context, id int64) (domain.Planilha, error) {
	p, err := lerPlanilha(s.db.QueryRowContext(ctx, `SELECT `+colunasPlanilha+` FROM planilha
		WHERE id = ? AND cliente_id = ?`, id, s.cliente))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Planilha{}, ErrNaoEncontrado
	}
	return p, err
}

// Lancamentos lista as linhas da planilha por data e ordem.
func (s *Store) Lancamentos(ctx context.Context, planilhaID int64) ([]domain.Lancamento, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT `+colunasLancamento+` FROM lancamento
		WHERE planilha_id = ? AND `+doCliente+` ORDER BY data, ordem`, planilhaID, s.cliente)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	var lista []domain.Lancamento
	for linhas.Next() {
		l, err := lerLancamento(linhas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, l)
	}
	return lista, linhas.Err()
}

// LancamentosDaData lista as linhas de uma data, de qualquer planilha de
// qualquer cliente, por ordem (lembrete: RN10 olha as ausências do dia, e
// quem está de férias é a pessoa, RN27).
func (s *Store) LancamentosDaData(ctx context.Context, data time.Time) ([]domain.Lancamento, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT `+colunasLancamento+` FROM lancamento
		WHERE data = ? ORDER BY planilha_id, ordem`, formatarData(data))
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	var lista []domain.Lancamento
	for linhas.Next() {
		l, err := lerLancamento(linhas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, l)
	}
	return lista, linhas.Err()
}

// Lancamento busca uma linha pelo ID.
func (s *Store) Lancamento(ctx context.Context, id int64) (domain.Lancamento, error) {
	l, err := lerLancamento(s.db.QueryRowContext(ctx, `SELECT `+colunasLancamento+` FROM lancamento
		WHERE id = ? AND `+doCliente, id, s.cliente))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Lancamento{}, ErrNaoEncontrado
	}
	return l, err
}

// lerLancamento lê uma linha de colunasLancamento.
func lerLancamento(r linhaSQL) (domain.Lancamento, error) {
	var l domain.Lancamento
	var data string
	var feriado, ferias sql.NullInt64
	if err := r.Scan(&l.ID, &l.PlanilhaID, &data, &l.Ordem, &l.Ajuste, &l.ProjetoSistema, &l.Ticket, &l.ElementoPEP,
		&l.Atividade, &l.Tarefa, &feriado, &ferias); err != nil {
		return domain.Lancamento{}, err
	}
	l.PreenchidoFeriadoID, l.PreenchidoFeriasID = feriado.Int64, ferias.Int64
	var err error
	l.Data, err = lerData(data)
	return l, err
}

// SalvarLancamento insere (ID 0) ou atualiza a linha e devolve o ID; planilha
// ou linha de outro cliente devolve ErrNaoEncontrado. Linha editada pelo
// usuário deixa de ser automática (RN33): as marcas de preenchimento zeram.
func (s *Store) SalvarLancamento(ctx context.Context, l domain.Lancamento) (int64, error) {
	if l.ID == 0 {
		if _, err := s.Planilha(ctx, l.PlanilhaID); err != nil {
			return 0, err
		}
		return inserirLancamento(ctx, s.db, l)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE lancamento SET data = ?, ordem = ?, ajuste = ?, projeto_sistema = ?,
		ticket = ?, elemento_pep = ?, atividade = ?, tarefa = ?, preenchido_feriado_id = NULL, preenchido_ferias_id = NULL
		WHERE id = ? AND `+doCliente,
		formatarData(l.Data), l.Ordem, l.Ajuste, l.ProjetoSistema, l.Ticket, l.ElementoPEP, l.Atividade, l.Tarefa, l.ID,
		s.cliente)
	if err != nil {
		return 0, traduzir(err)
	}
	return l.ID, exigirAlteracao(res)
}

// ExcluirLancamento remove a linha.
func (s *Store) ExcluirLancamento(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM lancamento WHERE id = ? AND `+doCliente, id, s.cliente)
	if err != nil {
		return err
	}
	return exigirAlteracao(res)
}

type executor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func inserirLancamento(ctx context.Context, ex executor, l domain.Lancamento) (int64, error) {
	res, err := ex.ExecContext(ctx, `INSERT INTO lancamento (planilha_id, data, ordem, ajuste, projeto_sistema,
		ticket, elemento_pep, atividade, tarefa) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.PlanilhaID, formatarData(l.Data), l.Ordem, l.Ajuste, l.ProjetoSistema, l.Ticket, l.ElementoPEP,
		l.Atividade, l.Tarefa)
	if err != nil {
		return 0, traduzir(err)
	}
	return res.LastInsertId()
}

type linhaSQL interface {
	Scan(dest ...any) error
}

func lerPlanilha(r linhaSQL) (domain.Planilha, error) {
	var p domain.Planilha
	var inicio, fim, origem, criada string
	var logo sql.NullInt64
	var enviada sql.NullString
	if err := r.Scan(&p.ID, &inicio, &fim, &p.Titulo, &p.Cabecalho.Titulo, &p.Cabecalho.Colaborador,
		&p.Cabecalho.Projeto, &p.Cabecalho.Perfil, &p.ColunaInicial, &logo, &p.LogoFundo, &origem, &criada,
		&enviada, &p.EnviadaPara); err != nil {
		return domain.Planilha{}, err
	}
	var err error
	if p.Inicio, err = lerData(inicio); err != nil {
		return domain.Planilha{}, err
	}
	if p.Fim, err = lerData(fim); err != nil {
		return domain.Planilha{}, err
	}
	if p.CriadaEm, err = time.Parse(time.RFC3339, criada); err != nil {
		return domain.Planilha{}, err
	}
	if enviada.Valid {
		if p.EnviadaEm, err = time.Parse(time.RFC3339, enviada.String); err != nil {
			return domain.Planilha{}, err
		}
	}
	p.LogoID = logo.Int64
	p.Origem = domain.Origem(origem)
	return p, nil
}

// MarcarEnviada grava o último envio da planilha do cliente (RN49): pelo
// SMTP ou pelo "Marcar como enviada" do cliente de e-mail (P45).
func (s *Store) MarcarEnviada(ctx context.Context, id int64, para string, em time.Time) error {
	res, err := s.db.ExecContext(ctx, `UPDATE planilha SET enviada_em = ?, enviada_para = ?
		WHERE id = ? AND cliente_id = ?`, em.UTC().Format(time.RFC3339), para, id, s.cliente)
	if err != nil {
		return traduzir(err)
	}
	return exigirAlteracao(res)
}

func idOuNulo(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func exigirAlteracao(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNaoEncontrado
	}
	return nil
}
