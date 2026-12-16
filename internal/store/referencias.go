package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// Origens de uma carga em feriado_carga (RN34, RN35).
const (
	CargaBuild = "build"
	CargaApp   = "app"
)

// GravarReferencias guarda os feriados da API e marca os escopos como
// carregados no ano, numa transação (RN35). Repetidos são ignorados.
func (s *Store) GravarReferencias(ctx context.Context, ano int, escopos []domain.Escopo, itens []domain.FeriadoReferencia,
	origem string, agora time.Time) error {
	return s.emTransacao(ctx, func(tx *sql.Tx) error {
		for _, r := range itens {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO feriado_referencia
				(id_api, data, nome, abrangencia, facultativo, uf, ibge) VALUES (?, ?, ?, ?, ?, ?, nullif(?, 0))`,
				r.IDAPI, formatarData(r.Data), r.Nome, string(r.Abrangencia), r.Facultativo, r.UF, r.IBGE); err != nil {
				return traduzir(err)
			}
		}
		for _, e := range escopos {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO feriado_carga (ano, escopo, origem, em) VALUES (?, ?, ?, ?)`,
				ano, string(e), origem, agora.UTC().Format(time.RFC3339)); err != nil {
				return err
			}
		}
		return nil
	})
}

// EscoposCarregados diz quais escopos já têm o ano carregado (build ou app).
func (s *Store) EscoposCarregados(ctx context.Context, ano int) (map[domain.Escopo]bool, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT escopo FROM feriado_carga WHERE ano = ? AND escopo <> ?`, ano, escopoNacional)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	r := map[domain.Escopo]bool{}
	for linhas.Next() {
		var e string
		if err := linhas.Scan(&e); err != nil {
			return nil, err
		}
		r[domain.Escopo(e)] = true
	}
	return r, linhas.Err()
}

// UltimaBuscaNaAPI é quando o app buscou com sucesso pela última vez (RN37); zero se nunca.
func (s *Store) UltimaBuscaNaAPI(ctx context.Context) (time.Time, error) {
	var em sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT max(em) FROM feriado_carga WHERE origem = ? AND escopo <> ?`,
		CargaApp, escopoNacional).Scan(&em); err != nil || !em.Valid {
		return time.Time{}, err
	}
	return time.Parse(time.RFC3339, em.String)
}

// MaterializarReferencias copia para feriado os de referência da localização
// com data a partir de desde que faltam (um por feriado da API; não cria
// segundo feriado na mesma data e lugar de um que já existe) e associa os de
// origem referência aos clientes, sem religar associação excluída (RN38,
// RN41). Numa transação; devolve se mudou algo.
func (s *Store) MaterializarReferencias(ctx context.Context, m domain.Municipio, clientes []int64, desde time.Time) (bool, error) {
	if m.IBGE == 0 {
		return false, nil
	}
	mudou := false
	err := s.emTransacao(ctx, func(tx *sql.Tx) error {
		refs, err := referenciasDe(ctx, tx, m, desde)
		if err != nil {
			return err
		}
		for _, r := range refs {
			f := r.Feriado()
			res, err := tx.ExecContext(ctx, `INSERT INTO feriado (data, motivo, abrangencia, origem, facultativo, uf, ibge, id_api)
				SELECT ?, ?, ?, 'referencia', ?, ?, nullif(?, 0), ?
				WHERE NOT EXISTS (SELECT 1 FROM feriado WHERE id_api = ?)
				  AND NOT EXISTS (SELECT 1 FROM feriado WHERE data = ? AND abrangencia = ? AND uf = ? AND coalesce(ibge, 0) = ?)`,
				formatarData(f.Data), f.Motivo, string(f.Abrangencia), f.Facultativo, f.UF, f.IBGE, f.IDAPI,
				f.IDAPI, formatarData(f.Data), string(f.Abrangencia), f.UF, f.IBGE)
			if err != nil {
				return traduzir(err)
			}
			if n, _ := res.RowsAffected(); n > 0 {
				mudou = true
			}
		}
		for _, c := range clientes {
			res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO feriado_cliente (feriado_id, cliente_id)
				SELECT id, ? FROM feriado WHERE origem = 'referencia' AND data >= ?
				  AND ((abrangencia = 'estadual' AND uf = ?) OR (abrangencia = 'municipal' AND ibge = ?))`,
				c, formatarData(desde), m.UF, m.IBGE)
			if err != nil {
				return traduzir(err)
			}
			if n, _ := res.RowsAffected(); n > 0 {
				mudou = true
			}
		}
		return nil
	})
	return mudou, err
}

func referenciasDe(ctx context.Context, tx *sql.Tx, m domain.Municipio, desde time.Time) ([]domain.FeriadoReferencia, error) {
	linhas, err := tx.QueryContext(ctx, `SELECT id_api, data, nome, abrangencia, facultativo, uf, coalesce(ibge, 0)
		FROM feriado_referencia WHERE data >= ?
		  AND ((abrangencia = 'estadual' AND uf = ?) OR (abrangencia = 'municipal' AND ibge = ?))
		ORDER BY data, id_api`, formatarData(desde), m.UF, m.IBGE)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	var lista []domain.FeriadoReferencia
	for linhas.Next() {
		var r domain.FeriadoReferencia
		var data, abrangencia string
		if err := linhas.Scan(&r.IDAPI, &data, &r.Nome, &abrangencia, &r.Facultativo, &r.UF, &r.IBGE); err != nil {
			return nil, err
		}
		r.Abrangencia = domain.AbrangenciaFeriado(abrangencia)
		if r.Data, err = lerData(data); err != nil {
			return nil, err
		}
		lista = append(lista, r)
	}
	return lista, linhas.Err()
}
