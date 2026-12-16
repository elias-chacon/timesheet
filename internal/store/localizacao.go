package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// Estados lista as UFs da lista do IBGE por nome (RF22).
func (s *Store) Estados(ctx context.Context) ([]domain.Estado, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT uf, nome FROM estado ORDER BY nome`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	var lista []domain.Estado
	for linhas.Next() {
		var e domain.Estado
		if err := linhas.Scan(&e.UF, &e.Nome); err != nil {
			return nil, err
		}
		lista = append(lista, e)
	}
	return lista, linhas.Err()
}

// Municipios busca na UF os municípios cujo nome contém o texto (sem acento e
// sem diferenciar maiúsculas, RF22): os que começam com ele primeiro, até limite.
func (s *Store) Municipios(ctx context.Context, uf, busca string, limite int) ([]domain.Municipio, error) {
	termo := domain.NomeBusca(busca)
	padrao := "%" + escaparLike(termo) + "%"
	linhas, err := s.db.QueryContext(ctx, `SELECT ibge, nome, uf FROM municipio
		WHERE uf = ? AND nome_busca LIKE ? ESCAPE '\'
		ORDER BY nome_busca NOT LIKE ? ESCAPE '\', nome_busca LIMIT ?`,
		uf, padrao, escaparLike(termo)+"%", limite)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	var lista []domain.Municipio
	for linhas.Next() {
		var m domain.Municipio
		if err := linhas.Scan(&m.IBGE, &m.Nome, &m.UF); err != nil {
			return nil, err
		}
		lista = append(lista, m)
	}
	return lista, linhas.Err()
}

func escaparLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// Municipio busca pelo código IBGE.
func (s *Store) Municipio(ctx context.Context, ibge int) (domain.Municipio, error) {
	var m domain.Municipio
	err := s.db.QueryRowContext(ctx, `SELECT ibge, nome, uf FROM municipio WHERE ibge = ?`, ibge).
		Scan(&m.IBGE, &m.Nome, &m.UF)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Municipio{}, ErrNaoEncontrado
	}
	return m, err
}

// MunicipioPorNome casa cidade e UF detectadas com a lista (RN40): nome sem
// acento e sem maiúsculas, mesma UF.
func (s *Store) MunicipioPorNome(ctx context.Context, uf, nome string) (domain.Municipio, error) {
	var m domain.Municipio
	err := s.db.QueryRowContext(ctx, `SELECT ibge, nome, uf FROM municipio WHERE uf = ? AND nome_busca = ?`,
		strings.ToUpper(uf), domain.NomeBusca(nome)).Scan(&m.IBGE, &m.Nome, &m.UF)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Municipio{}, ErrNaoEncontrado
	}
	return m, err
}

// EstadoPorNome casa o nome do estado (ex.: "Paraná") com a UF; aceita a sigla.
func (s *Store) EstadoPorNome(ctx context.Context, nome string) (domain.Estado, error) {
	estados, err := s.Estados(ctx)
	if err != nil {
		return domain.Estado{}, err
	}
	alvo := domain.NomeBusca(nome)
	for _, e := range estados {
		if domain.NomeBusca(e.Nome) == alvo || strings.EqualFold(e.UF, strings.TrimSpace(nome)) {
			return e, nil
		}
	}
	return domain.Estado{}, ErrNaoEncontrado
}

// LocalizacaoColaborador devolve o município do colaborador (zero = não informada, RN31).
func (s *Store) LocalizacaoColaborador(ctx context.Context) (domain.Municipio, error) {
	var m domain.Municipio
	err := s.db.QueryRowContext(ctx, `SELECT m.ibge, m.nome, m.uf FROM localizacao l
		JOIN municipio m ON m.ibge = l.ibge WHERE l.id = 1`).Scan(&m.IBGE, &m.Nome, &m.UF)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Municipio{}, nil
	}
	return m, err
}

// FeriadosDoCliente lê de onde vêm os feriados locais do cliente e os pontos facultativos (RF31).
func (s *Store) FeriadosDoCliente(ctx context.Context, cliente int64) (domain.FeriadosDoCliente, error) {
	var c domain.FeriadosDoCliente
	var fonte string
	var ibge sql.NullInt64
	var nome, uf sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT p.feriados_locais, p.incluir_facultativos, m.ibge, m.nome, m.uf
		FROM padrao p LEFT JOIN municipio m ON m.ibge = p.ibge_cliente WHERE p.cliente_id = ?`, cliente).
		Scan(&fonte, &c.IncluirFacultativos, &ibge, &nome, &uf)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.FeriadosDoCliente{}, ErrNaoEncontrado
	}
	if err != nil {
		return domain.FeriadosDoCliente{}, err
	}
	c.Fonte = domain.FonteFeriadosLocais(fonte)
	if c.Fonte == domain.FonteCliente && ibge.Valid {
		c.Municipio = domain.Municipio{IBGE: int(ibge.Int64), Nome: nome.String, UF: uf.String}
	}
	return c, nil
}

// FeriadosLocais lista os feriados estaduais e municipais (todas as localizações).
func (s *Store) FeriadosLocais(ctx context.Context) ([]domain.Feriado, error) {
	return s.listarFeriados(ctx, `SELECT `+colunasFeriado+` FROM feriado
		WHERE abrangencia <> 'nacional' ORDER BY data, id`)
}

// FeriadosLocaisDoCliente lista os feriados locais associados ao cliente e
// não excluídos nele (RN41).
func (s *Store) FeriadosLocaisDoCliente(ctx context.Context, cliente int64) ([]domain.Feriado, error) {
	return s.listarFeriados(ctx, `SELECT `+colunasFeriadoF+` FROM feriado f
		JOIN feriado_cliente fc ON fc.feriado_id = f.id AND fc.cliente_id = ? AND fc.excluido = 0
		ORDER BY f.data, f.id`, cliente)
}

// AssociacoesLocais devolve, por cliente, os IDs dos feriados locais
// associados e não excluídos (RN41).
func (s *Store) AssociacoesLocais(ctx context.Context) (map[int64][]int64, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT cliente_id, feriado_id FROM feriado_cliente WHERE excluido = 0
		ORDER BY cliente_id, feriado_id`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	assoc := map[int64][]int64{}
	for linhas.Next() {
		var c, f int64
		if err := linhas.Scan(&c, &f); err != nil {
			return nil, err
		}
		assoc[c] = append(assoc[c], f)
	}
	return assoc, linhas.Err()
}

// ExcluidosNoCliente devolve os IDs dos feriados cuja associação ao cliente
// foi excluída pelo usuário: a carga de referência não os religa (RN41).
func (s *Store) ExcluidosNoCliente(ctx context.Context, cliente int64) (map[int64]bool, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT feriado_id FROM feriado_cliente WHERE cliente_id = ? AND excluido = 1`, cliente)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	ids := map[int64]bool{}
	for linhas.Next() {
		var id int64
		if err := linhas.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = true
	}
	return ids, linhas.Err()
}

func (s *Store) listarFeriados(ctx context.Context, consulta string, args ...any) ([]domain.Feriado, error) {
	linhas, err := s.db.QueryContext(ctx, consulta, args...)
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

// SalvarFeriadoLocal grava o feriado local (ID 0 insere) e deixa associado e
// ativo nos clientes de ativos; os de retirar perdem a associação (marcada
// excluída, RN41, RF32). Numa transação; devolve o ID.
func (s *Store) SalvarFeriadoLocal(ctx context.Context, f domain.Feriado, ativos, retirar []int64) (int64, error) {
	id := f.ID
	err := s.emTransacao(ctx, func(tx *sql.Tx) error {
		if id == 0 {
			var err error
			if id, err = inserirFeriado(ctx, tx, f); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE feriado SET data = ?, motivo = ?, repete = ?, origem = ?,
				abrangencia = ?, uf = ?, ibge = nullif(?, 0) WHERE id = ? AND abrangencia <> 'nacional'`,
				formatarData(f.Data), f.Motivo, f.Repete, string(f.Origem), string(f.Abrangencia), f.UF, f.IBGE, f.ID)
			if err != nil {
				return traduzir(err)
			}
			if err := exigirAlteracao(res); err != nil {
				return err
			}
		}
		if err := associar(ctx, tx, id, ativos); err != nil {
			return err
		}
		for _, c := range retirar {
			if _, err := tx.ExecContext(ctx, `UPDATE feriado_cliente SET excluido = 1 WHERE feriado_id = ? AND cliente_id = ?`,
				id, c); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

func associar(ctx context.Context, tx *sql.Tx, feriado int64, clientes []int64) error {
	for _, c := range clientes {
		if _, err := tx.ExecContext(ctx, `INSERT INTO feriado_cliente (feriado_id, cliente_id) VALUES (?, ?)
			ON CONFLICT (feriado_id, cliente_id) DO UPDATE SET excluido = 0`, feriado, c); err != nil {
			return traduzir(err)
		}
	}
	return nil
}

// ExcluirFeriadoLocalDoCliente limpa as linhas automáticas (mudancas, RN33) e
// tira o feriado só do cliente (associação marcada excluída, RN41), numa
// transação. Manual sem nenhum cliente ativo é apagado.
func (s *Store) ExcluirFeriadoLocalDoCliente(ctx context.Context, id, cliente int64, mudancas []domain.Lancamento) error {
	return s.emTransacao(ctx, func(tx *sql.Tx) error {
		if err := gravarPreenchimento(ctx, tx, mudancas); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE feriado_cliente SET excluido = 1
			WHERE feriado_id = ? AND cliente_id = ? AND excluido = 0`, id, cliente)
		if err != nil {
			return err
		}
		if err := exigirAlteracao(res); err != nil {
			return err
		}
		// O editado da API (manual com id_api) fica: apagado, a carga o traria de volta (RN32).
		_, err = tx.ExecContext(ctx, `DELETE FROM feriado WHERE id = ? AND origem = 'manual' AND id_api IS NULL
			AND NOT EXISTS (SELECT 1 FROM feriado_cliente WHERE feriado_id = ? AND excluido = 0)`, id, id)
		return err
	})
}

// TrocaLocalizacao é o que a janela de diferenças confirma (RF30), gravado
// numa transação: a localização nova, as associações que saem e entram e o
// preenchimento resultante.
type TrocaLocalizacao struct {
	Colaborador int                      // ibge novo do colaborador; 0 = não muda
	Cliente     int64                    // cliente cuja configuração muda; 0 = nenhum
	Config      domain.FeriadosDoCliente // configuração nova do Cliente
	Remover     map[int64][]int64        // cliente → feriados cuja associação sai
	Associar    map[int64][]int64        // cliente → feriados que entram
	Mudancas    []domain.Lancamento      // preenchimento com a troca (RN33)
}

// TrocarLocalizacao grava a troca (RF30, RN41) numa transação.
func (s *Store) TrocarLocalizacao(ctx context.Context, t TrocaLocalizacao) error {
	return s.emTransacao(ctx, func(tx *sql.Tx) error {
		if t.Colaborador != 0 {
			if _, err := tx.ExecContext(ctx, `INSERT INTO localizacao (id, ibge) VALUES (1, ?)
				ON CONFLICT (id) DO UPDATE SET ibge = excluded.ibge`, t.Colaborador); err != nil {
				return traduzir(err)
			}
		}
		if t.Cliente != 0 {
			res, err := tx.ExecContext(ctx, `UPDATE padrao SET feriados_locais = ?, ibge_cliente = nullif(?, 0),
				incluir_facultativos = ? WHERE cliente_id = ?`, string(t.Config.Fonte), t.Config.Municipio.IBGE,
				t.Config.IncluirFacultativos, t.Cliente)
			if err != nil {
				return traduzir(err)
			}
			if err := exigirAlteracao(res); err != nil {
				return err
			}
		}
		for c, ids := range t.Remover {
			for _, id := range ids {
				if _, err := tx.ExecContext(ctx, `DELETE FROM feriado_cliente WHERE feriado_id = ? AND cliente_id = ?`, id, c); err != nil {
					return err
				}
			}
		}
		for c, ids := range t.Associar {
			for _, id := range ids {
				if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO feriado_cliente (feriado_id, cliente_id) VALUES (?, ?)`,
					id, c); err != nil {
					return traduzir(err)
				}
			}
		}
		return gravarPreenchimento(ctx, tx, t.Mudancas)
	})
}

// PlanilhasEmAberto devolve, das planilhas com fim em desde ou depois, o
// cliente de cada uma (RN42): o preenchimento usa os feriados do cliente (RN41).
func (s *Store) PlanilhasEmAberto(ctx context.Context, desde time.Time) (map[int64]int64, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT id, cliente_id FROM planilha WHERE fim >= ?`, formatarData(desde))
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	clientes := map[int64]int64{}
	for linhas.Next() {
		var p, c int64
		if err := linhas.Scan(&p, &c); err != nil {
			return nil, err
		}
		clientes[p] = c
	}
	return clientes, linhas.Err()
}
