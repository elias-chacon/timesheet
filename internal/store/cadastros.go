package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// DestinatariosDoCliente lista quem recebe o timesheet do cliente
// selecionado, o principal primeiro e depois por nome (RF36); cada um traz só
// o vínculo com esse cliente.
func (s *Store) DestinatariosDoCliente(ctx context.Context) ([]domain.Destinatario, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT d.id, d.nome, d.email, dc.principal
		FROM destinatario d JOIN destinatario_cliente dc ON dc.destinatario_id = d.id
		WHERE dc.cliente_id = ? ORDER BY dc.principal DESC, d.nome COLLATE NOCASE, d.id`, s.cliente)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	lista := []domain.Destinatario{}
	for linhas.Next() {
		d := domain.Destinatario{Clientes: []domain.VinculoDestinatario{{ClienteID: s.cliente}}}
		if err := linhas.Scan(&d.ID, &d.Nome, &d.Email, &d.Clientes[0].Principal); err != nil {
			return nil, err
		}
		lista = append(lista, d)
	}
	return lista, linhas.Err()
}

// Destinatarios lista todos os destinatários do app por nome, cada um com os
// clientes amarrados (por nome do cliente). Não depende do cliente
// selecionado (DT-24).
func (s *Store) Destinatarios(ctx context.Context) ([]domain.Destinatario, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT id, nome, email FROM destinatario ORDER BY nome COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	var lista []domain.Destinatario
	posicao := map[int64]int{}
	for linhas.Next() {
		d := domain.Destinatario{Clientes: []domain.VinculoDestinatario{}}
		if err := linhas.Scan(&d.ID, &d.Nome, &d.Email); err != nil {
			return nil, err
		}
		posicao[d.ID] = len(lista)
		lista = append(lista, d)
	}
	if err := linhas.Err(); err != nil {
		return nil, err
	}
	vinculos, err := s.db.QueryContext(ctx, `SELECT dc.destinatario_id, dc.cliente_id, dc.principal
		FROM destinatario_cliente dc JOIN cliente c ON c.id = dc.cliente_id ORDER BY c.nome COLLATE NOCASE, c.id`)
	if err != nil {
		return nil, err
	}
	defer vinculos.Close()
	for vinculos.Next() {
		var id int64
		var v domain.VinculoDestinatario
		if err := vinculos.Scan(&id, &v.ClienteID, &v.Principal); err != nil {
			return nil, err
		}
		if i, ok := posicao[id]; ok {
			lista[i].Clientes = append(lista[i].Clientes, v)
		}
	}
	return lista, vinculos.Err()
}

// SalvarDestinatario insere (ID 0) ou atualiza a pessoa e troca os clientes
// amarrados pelos de d, numa transação. E-mail repetido devolve ErrDuplicado
// (RF08); cliente inexistente, ErrInvalido.
func (s *Store) SalvarDestinatario(ctx context.Context, d domain.Destinatario) (int64, error) {
	id := d.ID
	err := s.emTransacao(ctx, func(tx *sql.Tx) error {
		if id == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO destinatario (nome, email) VALUES (?, ?)`, d.Nome, d.Email)
			if err != nil {
				return traduzir(err)
			}
			if id, err = res.LastInsertId(); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE destinatario SET nome = ?, email = ? WHERE id = ?`, d.Nome, d.Email, id)
			if err != nil {
				return traduzir(err)
			}
			if err := exigirAlteracao(res); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM destinatario_cliente WHERE destinatario_id = ?`, id); err != nil {
				return err
			}
		}
		for _, v := range d.Clientes {
			if _, err := tx.ExecContext(ctx, `INSERT INTO destinatario_cliente (destinatario_id, cliente_id, principal)
				VALUES (?, ?, ?)`, id, v.ClienteID, bool01(v.Principal)); err != nil {
				return traduzir(err)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// ExcluirDestinatario apaga a pessoa e os vínculos com todos os clientes.
func (s *Store) ExcluirDestinatario(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM destinatario WHERE id = ?`, id)
	if err != nil {
		return err
	}
	return exigirAlteracao(res)
}

// ProjetosSistemas lista os nomes para o campo Projeto/Sistema, na ordem cadastrada.
func (s *Store) ProjetosSistemas(ctx context.Context) ([]string, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT nome FROM projeto_sistema WHERE cliente_id = ? ORDER BY ordem, nome`, s.cliente)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	var nomes []string
	for linhas.Next() {
		var nome string
		if err := linhas.Scan(&nome); err != nil {
			return nil, err
		}
		nomes = append(nomes, nome)
	}
	return nomes, linhas.Err()
}

// SalvarProjetosSistemas substitui a lista inteira, na ordem recebida (RF11).
func (s *Store) SalvarProjetosSistemas(ctx context.Context, nomes []string) error {
	return s.emTransacao(ctx, func(tx *sql.Tx) error { return salvarProjetos(ctx, tx, s.cliente, nomes) })
}

func salvarProjetos(ctx context.Context, tx *sql.Tx, cliente int64, nomes []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM projeto_sistema WHERE cliente_id = ?`, cliente); err != nil {
		return err
	}
	for i, nome := range nomes {
		if _, err := tx.ExecContext(ctx, `INSERT INTO projeto_sistema (cliente_id, nome, ordem) VALUES (?, ?, ?)`,
			cliente, nome, i+1); err != nil {
			return traduzir(err)
		}
	}
	return nil
}

// Padrao lê o padrão da planilha, com a logo quando houver.
func (s *Store) Padrao(ctx context.Context) (domain.Padrao, error) {
	var p domain.Padrao
	var logoID sql.NullInt64
	var rotulos string
	// O colaborador é do app (RN43): o cabeçalho do padrão traz o nome da aba Colaborador.
	err := s.db.QueryRowContext(ctx, `SELECT logo_id, titulo, `+nomeDoColaborador+`, projeto, perfil, coluna_inicial,
		rotulos, jornada_min, dir_exportacao, logo_fundo, dia_inicio, modelo_arquivo, exportar_ano FROM padrao WHERE cliente_id = ?`,
		s.cliente).Scan(&logoID, &p.Titulo, &p.Colaborador, &p.Projeto, &p.Perfil, &p.ColunaInicial, &rotulos,
		&p.JornadaMin, &p.DirExportacao, &p.LogoFundo, &p.DiaInicio, &p.ModeloArquivo, &p.ExportarAno)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Padrao{}, ErrNaoEncontrado
	}
	if err != nil {
		return domain.Padrao{}, err
	}
	if err := json.Unmarshal([]byte(rotulos), &p.Rotulos); err != nil {
		return domain.Padrao{}, err
	}
	if logoID.Valid {
		logo, err := s.Logo(ctx, logoID.Int64)
		if err != nil {
			return domain.Padrao{}, err
		}
		p.Logo = &logo
	}
	return p, nil
}

// SalvarPadrao grava o padrão; a logo é guardada uma vez por conteúdo.
func (s *Store) SalvarPadrao(ctx context.Context, p domain.Padrao) error {
	return s.emTransacao(ctx, func(tx *sql.Tx) error { return salvarPadrao(ctx, tx, s.cliente, p) })
}

// SalvarPadraoEProjetos grava o padrão e a lista de Projetos/Sistemas juntos
// (RF11) e copia cabeçalho, coluna inicial, logo e fundo para as planilhas em
// aberto do cliente (fim em abertasDesde ou depois, RN05); devolve quantas mudaram.
func (s *Store) SalvarPadraoEProjetos(ctx context.Context, p domain.Padrao, nomes []string, abertasDesde time.Time) (int64, error) {
	var atualizadas int64
	err := s.emTransacao(ctx, func(tx *sql.Tx) error {
		if err := salvarPadrao(ctx, tx, s.cliente, p); err != nil {
			return err
		}
		if err := salvarProjetos(ctx, tx, s.cliente, nomes); err != nil {
			return err
		}
		var logoID sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT logo_id FROM padrao WHERE cliente_id = ?`, s.cliente).Scan(&logoID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE planilha SET cab_titulo = ?, cab_colaborador = `+nomeDoColaborador+`,
			cab_projeto = ?, cab_perfil = ?, coluna_inicial = ?, logo_id = ?, logo_fundo = ? WHERE fim >= ? AND cliente_id = ?`,
			p.Titulo, p.Projeto, p.Perfil, p.ColunaInicial, logoID, p.LogoFundo, formatarData(abertasDesde),
			s.cliente)
		if err != nil {
			return traduzir(err)
		}
		atualizadas, err = res.RowsAffected()
		return err
	})
	return atualizadas, err
}

func salvarPadrao(ctx context.Context, tx *sql.Tx, cliente int64, p domain.Padrao) error {
	rotulos, err := json.Marshal(p.Rotulos)
	if err != nil {
		return err
	}
	if p.Rotulos == nil {
		rotulos = []byte("{}")
	}
	var logoID any
	if p.Logo != nil {
		id, err := salvarLogo(ctx, tx, *p.Logo)
		if err != nil {
			return err
		}
		logoID = id
	}
	dia := p.DiaInicio
	if dia == 0 {
		dia = domain.DiaInicioPadrao
	}
	res, err := tx.ExecContext(ctx, `UPDATE padrao SET logo_id = ?, titulo = ?, projeto = ?,
		perfil = ?, coluna_inicial = ?, rotulos = ?, jornada_min = ?, dir_exportacao = ?, logo_fundo = ?, dia_inicio = ?,
		modelo_arquivo = ? WHERE cliente_id = ?`,
		logoID, p.Titulo, p.Projeto, p.Perfil, p.ColunaInicial, string(rotulos), p.JornadaMin,
		p.DirExportacao, p.LogoFundo, dia, p.ModeloArquivo, cliente)
	if err != nil {
		return traduzir(err)
	}
	return exigirAlteracao(res)
}

// Logo lê uma logo pelo ID.
func (s *Store) Logo(ctx context.Context, id int64) (domain.Logo, error) {
	l := domain.Logo{ID: id}
	err := s.db.QueryRowContext(ctx, `SELECT conteudo, mime FROM logo WHERE id = ?`, id).Scan(&l.Conteudo, &l.Mime)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Logo{}, ErrNaoEncontrado
	}
	return l, err
}

func salvarLogo(ctx context.Context, tx *sql.Tx, l domain.Logo) (int64, error) {
	soma := sha256.Sum256(l.Conteudo)
	hash := hex.EncodeToString(soma[:])
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM logo WHERE hash = ?`, hash).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO logo (conteudo, mime, hash) VALUES (?, ?, ?)`, l.Conteudo, l.Mime, hash)
	if err != nil {
		return 0, traduzir(err)
	}
	return res.LastInsertId()
}

// Preferencias lê as configurações do app: Notificações, Sistema e o último cliente (RN27).
func (s *Store) Preferencias(ctx context.Context) (domain.Preferencias, error) {
	var p domain.Preferencias
	var modo string
	err := s.db.QueryRowContext(ctx, `SELECT lembrete_modo, lembrete_horario, lembrete_adiar_min, ultimo_lembrete_em,
		iniciar_com_sistema, mostrar_bandeja, minimizar_para_bandeja, cliente_ativo, toast_segundos
		FROM preferencia WHERE id = 1`).Scan(&modo, &p.LembreteHorario, &p.LembreteAdiarMin, &p.UltimoLembreteEm,
		&p.IniciarComSistema, &p.MostrarBandeja, &p.MinimizarParaBandeja, &p.ClienteAtivo, &p.ToastSegundos)
	p.LembreteModo = domain.ModoLembrete(modo)
	return p, err
}

// SalvarPreferencias grava as configurações; valores fora do permitido devolvem ErrInvalido.
func (s *Store) SalvarPreferencias(ctx context.Context, p domain.Preferencias) error {
	_, err := s.db.ExecContext(ctx, `UPDATE preferencia SET lembrete_modo = ?, lembrete_horario = ?,
		lembrete_adiar_min = ?, ultimo_lembrete_em = ?, iniciar_com_sistema = ?, mostrar_bandeja = ?,
		minimizar_para_bandeja = ?, cliente_ativo = ?, toast_segundos = ? WHERE id = 1`,
		string(p.LembreteModo), p.LembreteHorario, p.LembreteAdiarMin, p.UltimoLembreteEm, bool01(p.IniciarComSistema),
		bool01(p.MostrarBandeja), bool01(p.MinimizarParaBandeja), p.ClienteAtivo, max(p.ToastSegundos, 1))
	return traduzir(err)
}

// SalvarExportarAno grava a escolha do modal de exportação do cliente (RN36).
func (s *Store) SalvarExportarAno(ctx context.Context, ano bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE padrao SET exportar_ano = ? WHERE cliente_id = ?`, ano, s.cliente)
	return err
}

// SalvarDirExportacao lembra o último diretório usado na exportação (RF09).
func (s *Store) SalvarDirExportacao(ctx context.Context, dir string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE padrao SET dir_exportacao = ? WHERE cliente_id = ?`, dir, s.cliente)
	return err
}
