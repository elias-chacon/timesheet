package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// Feriados e férias são do app (RN27, RN32): valem para todos os clientes,
// por isso estes métodos não filtram pelo cliente do store.

const colunasFeriado = `id, data, motivo, abrangencia, repete, origem, facultativo, coalesce(uf, ''),
	coalesce(ibge, 0), excluido, coalesce(id_api, '')`

// colunasFeriadoF são as colunasFeriado com o alias f (consultas com JOIN).
const colunasFeriadoF = `f.id, f.data, f.motivo, f.abrangencia, f.repete, f.origem, f.facultativo, coalesce(f.uf, ''),
	coalesce(f.ibge, 0), f.excluido, coalesce(f.id_api, '')`

// escopoNacional marca em feriado_carga o ano cujos nacionais calculados já foram gravados.
const escopoNacional = "nacional"

// FeriadosNacionais lista os feriados nacionais (calculados e manuais,
// inclusive os excluídos) em ordem de data.
func (s *Store) FeriadosNacionais(ctx context.Context) ([]domain.Feriado, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT `+colunasFeriado+` FROM feriado
		WHERE abrangencia = 'nacional' ORDER BY data, id`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	var lista []domain.Feriado
	for linhas.Next() {
		f, err := lerFeriado(linhas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, f)
	}
	return lista, linhas.Err()
}

// Feriado busca um feriado pelo ID.
func (s *Store) Feriado(ctx context.Context, id int64) (domain.Feriado, error) {
	f, err := lerFeriado(s.db.QueryRowContext(ctx, `SELECT `+colunasFeriado+` FROM feriado WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Feriado{}, ErrNaoEncontrado
	}
	return f, err
}

func lerFeriado(r linhaSQL) (domain.Feriado, error) {
	var f domain.Feriado
	var data, abrangencia, origem string
	if err := r.Scan(&f.ID, &data, &f.Motivo, &abrangencia, &f.Repete, &origem, &f.Facultativo, &f.UF, &f.IBGE,
		&f.Excluido, &f.IDAPI); err != nil {
		return domain.Feriado{}, err
	}
	f.Abrangencia, f.Origem = domain.AbrangenciaFeriado(abrangencia), domain.OrigemFeriado(origem)
	var err error
	f.Data, err = lerData(data)
	return f, err
}

// GarantirNacionais grava, uma vez por ano, os nacionais calculados (RN39):
// depois disso o ano não é recalculado, e o excluído ou editado pelo usuário
// fica como ele deixou (RN32). Devolve se gravou.
func (s *Store) GarantirNacionais(ctx context.Context, ano int, calculados []domain.Feriado, agora time.Time) (bool, error) {
	gravou := false
	err := s.emTransacao(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO feriado_carga (ano, escopo, origem, em) VALUES (?, ?, 'app', ?)`,
			ano, escopoNacional, agora.UTC().Format(time.RFC3339))
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		gravou = true
		for _, f := range calculados {
			if _, err := inserirFeriado(ctx, tx, f); err != nil {
				return err
			}
		}
		return nil
	})
	return gravou, err
}

func inserirFeriado(ctx context.Context, ex executor, f domain.Feriado) (int64, error) {
	res, err := ex.ExecContext(ctx, `INSERT INTO feriado (data, motivo, abrangencia, repete, origem, facultativo, uf, ibge)
		VALUES (?, ?, ?, ?, ?, ?, nullif(?, ''), nullif(?, 0))`,
		formatarData(f.Data), f.Motivo, string(f.Abrangencia), f.Repete, string(f.Origem), f.Facultativo, f.UF, f.IBGE)
	if err != nil {
		return 0, traduzir(err)
	}
	return res.LastInsertId()
}

// SalvarFeriado insere (ID 0) ou atualiza o feriado e devolve o ID.
func (s *Store) SalvarFeriado(ctx context.Context, f domain.Feriado) (int64, error) {
	if f.ID == 0 {
		return inserirFeriado(ctx, s.db, f)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE feriado SET data = ?, motivo = ?, repete = ?, origem = ?, facultativo = ?
		WHERE id = ?`, formatarData(f.Data), f.Motivo, f.Repete, string(f.Origem), f.Facultativo, f.ID)
	if err != nil {
		return 0, traduzir(err)
	}
	return f.ID, exigirAlteracao(res)
}

// ExcluirFeriado limpa as linhas automáticas dele (mudancas, já calculadas sem
// ele, RN33) e o tira, numa transação: o calculado fica marcado como excluído
// para não voltar naquele ano (RN32); o manual é apagado.
func (s *Store) ExcluirFeriado(ctx context.Context, id int64, mudancas []domain.Lancamento) error {
	return s.emTransacao(ctx, func(tx *sql.Tx) error {
		if err := gravarPreenchimento(ctx, tx, mudancas); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE feriado SET excluido = 1 WHERE id = ? AND origem = 'calculado'`, id)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 1 {
			return err
		}
		res, err = tx.ExecContext(ctx, `DELETE FROM feriado WHERE id = ?`, id)
		if err != nil {
			return err
		}
		return exigirAlteracao(res)
	})
}

// Ferias lista as férias por início.
func (s *Store) Ferias(ctx context.Context) ([]domain.Ferias, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT id, inicio, fim, observacao FROM ferias ORDER BY inicio`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	var lista []domain.Ferias
	for linhas.Next() {
		var f domain.Ferias
		var inicio, fim string
		if err := linhas.Scan(&f.ID, &inicio, &fim, &f.Observacao); err != nil {
			return nil, err
		}
		if f.Inicio, err = lerData(inicio); err != nil {
			return nil, err
		}
		if f.Fim, err = lerData(fim); err != nil {
			return nil, err
		}
		lista = append(lista, f)
	}
	return lista, linhas.Err()
}

// SalvarFerias insere (ID 0) ou atualiza as férias e devolve o ID.
func (s *Store) SalvarFerias(ctx context.Context, f domain.Ferias) (int64, error) {
	if f.ID == 0 {
		res, err := s.db.ExecContext(ctx, `INSERT INTO ferias (inicio, fim, observacao) VALUES (?, ?, ?)`,
			formatarData(f.Inicio), formatarData(f.Fim), f.Observacao)
		if err != nil {
			return 0, traduzir(err)
		}
		return res.LastInsertId()
	}
	res, err := s.db.ExecContext(ctx, `UPDATE ferias SET inicio = ?, fim = ?, observacao = ? WHERE id = ?`,
		formatarData(f.Inicio), formatarData(f.Fim), f.Observacao, f.ID)
	if err != nil {
		return 0, traduzir(err)
	}
	return f.ID, exigirAlteracao(res)
}

// ExcluirFerias limpa as linhas automáticas delas (mudancas, RN33) e as apaga, numa transação.
func (s *Store) ExcluirFerias(ctx context.Context, id int64, mudancas []domain.Lancamento) error {
	return s.emTransacao(ctx, func(tx *sql.Tx) error {
		if err := gravarPreenchimento(ctx, tx, mudancas); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM ferias WHERE id = ?`, id)
		if err != nil {
			return err
		}
		return exigirAlteracao(res)
	})
}

// LinhasEmAberto lista as linhas das planilhas de todos os clientes com fim
// em desde ou depois (períodos atual e futuros, RN42), por planilha, data e
// ordem: o preenchimento automático vale para todos os clientes (RN33).
func (s *Store) LinhasEmAberto(ctx context.Context, desde time.Time) ([]domain.Lancamento, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT `+colunasLancamento+` FROM lancamento
		WHERE planilha_id IN (SELECT id FROM planilha WHERE fim >= ?) ORDER BY planilha_id, data, ordem`,
		formatarData(desde))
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

// GravarPreenchimento grava Atividade, Tarefa e as marcas das linhas
// preenchidas ou limpas pelo app (RN33), numa transação.
func (s *Store) GravarPreenchimento(ctx context.Context, mudancas []domain.Lancamento) error {
	if len(mudancas) == 0 {
		return nil
	}
	return s.emTransacao(ctx, func(tx *sql.Tx) error { return gravarPreenchimento(ctx, tx, mudancas) })
}

func gravarPreenchimento(ctx context.Context, tx *sql.Tx, mudancas []domain.Lancamento) error {
	for _, l := range mudancas {
		res, err := tx.ExecContext(ctx, `UPDATE lancamento SET atividade = ?, tarefa = ?, preenchido_feriado_id = ?,
			preenchido_ferias_id = ? WHERE id = ?`, l.Atividade, l.Tarefa, idOuNulo(l.PreenchidoFeriadoID),
			idOuNulo(l.PreenchidoFeriasID), l.ID)
		if err != nil {
			return traduzir(err)
		}
		if err := exigirAlteracao(res); err != nil {
			return err
		}
	}
	return nil
}
