// Package store guarda o Timesheet em SQLite (DT-02): abre o banco, aplica as
// migrações embutidas e oferece os repositórios. Único pacote que fala SQL.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/elias-chacon/timesheet/internal/domain"
)

//go:embed migracoes/*.sql
var migracoes embed.FS

// Migrações de dados (RN38): só tabelas de referência (estados, municípios,
// feriados de referência), registradas como "dados/<nome>", depois das de
// esquema. Não fazem cópia do banco nem bloqueiam banco "mais novo".
//
//go:embed migracoes-dados/*.sql
var migracoesDados embed.FS

const prefixoDados = "dados/"

var (
	// ErrNaoEncontrado indica registro inexistente.
	ErrNaoEncontrado = errors.New("registro não encontrado")
	// ErrDuplicado indica violação de unicidade (ex.: período ou e-mail repetido).
	ErrDuplicado = errors.New("registro duplicado")
	// ErrInvalido indica dado recusado pelas regras do banco (CHECK, chave estrangeira).
	ErrInvalido = errors.New("dado inválido")
	// ErrBancoMaisNovo indica banco já migrado por uma versão mais nova do app (RN29).
	ErrBancoMaisNovo = errors.New("o banco é de uma versão mais nova do Timesheet; instale essa versão ou uma mais recente")
	// ErrMigracaoPerderiaDados indica migração desfeita por apagar planilhas ou lançamentos (RN29).
	ErrMigracaoPerderiaDados = errors.New("migração desfeita: apagaria dados")
)

// Store é o acesso ao banco do Timesheet. Aberto por Abrir, vale para o que é
// do app (preferências, clientes, logos); DoCliente devolve o acesso ao que é
// de um cliente (RN27).
type Store struct {
	db      *sql.DB
	cliente int64 // 0 = sem cliente
}

// CaminhoPadrao devolve o banco na pasta de configuração do usuário:
// Windows %APPDATA%\Timesheet, Linux ~/.config/Timesheet, macOS
// ~/Library/Application Support/Timesheet (Especificação §5, RNF11).
func CaminhoPadrao() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Timesheet", "timesheet.db"), nil
}

// Abrir abre (ou cria) o banco em caminho e aplica as migrações pendentes.
// Banco já usado ganha antes uma cópia ao lado (RN29); banco com migração que
// este binário não conhece devolve ErrBancoMaisNovo, sem mexer nele.
func Abrir(ctx context.Context, caminho string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(caminho), 0o755); err != nil {
		return nil, err
	}
	dsn := caminho + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// Uma conexão: SQLite serializa escritas e o app tem um só usuário.
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrar(ctx, filepath.Dir(caminho)); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Fechar encerra o banco.
func (s *Store) Fechar() error {
	return s.db.Close()
}

// marcaSemChaves, na primeira linha de uma migração, faz migrar desligar as
// chaves estrangeiras durante ela: recriar uma tabela pai (DROP TABLE) com
// elas ligadas apagaria as filhas em cascata (RN29).
const marcaSemChaves = "-- timesheet:sem-chaves-estrangeiras"

// tabelasQueNaoEncolhem: nenhuma migração pode perder planilhas nem lançamentos (RN29).
var tabelasQueNaoEncolhem = []string{"planilha", "lancamento"}

// migrar aplica, em ordem e cada uma em transação, as migrações ainda não
// registradas. dir recebe a cópia de segurança.
func (s *Store) migrar(ctx context.Context, dir string) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migracao (
		versao TEXT PRIMARY KEY, aplicada_em TEXT NOT NULL)`); err != nil {
		return err
	}
	nomes, err := fs.Glob(migracoes, "migracoes/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(nomes)
	conhecidas := map[string]bool{}
	for _, nome := range nomes {
		conhecidas[versaoDe(nome)] = true
	}
	aplicadas, err := s.migracoesAplicadas(ctx)
	if err != nil {
		return err
	}
	for v := range aplicadas {
		if !conhecidas[v] && !strings.HasPrefix(v, prefixoDados) {
			return fmt.Errorf("%w (migração %s)", ErrBancoMaisNovo, v)
		}
	}
	copiado := len(aplicadas) == 0 // banco novo: nada a guardar
	for _, nome := range nomes {
		versao := versaoDe(nome)
		if aplicadas[versao] {
			continue
		}
		if !copiado {
			if err := s.copiarAntes(ctx, dir, versao); err != nil {
				return fmt.Errorf("cópia de segurança antes da migração %s: %w", versao, err)
			}
			copiado = true
		}
		script, err := migracoes.ReadFile(nome)
		if err != nil {
			return err
		}
		if err := s.aplicar(ctx, versao, string(script)); err != nil {
			return fmt.Errorf("migração %s: %w", versao, err)
		}
	}
	return s.migrarDados(ctx, aplicadas)
}

// migrarDados aplica as migrações de dados que faltam, em ordem de nome (RN38).
func (s *Store) migrarDados(ctx context.Context, aplicadas map[string]bool) error {
	nomes, err := fs.Glob(migracoesDados, "migracoes-dados/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(nomes)
	for _, nome := range nomes {
		versao := prefixoDados + versaoDe(nome)
		if aplicadas[versao] {
			continue
		}
		script, err := migracoesDados.ReadFile(nome)
		if err != nil {
			return err
		}
		if err := s.aplicar(ctx, versao, string(script)); err != nil {
			return fmt.Errorf("migração de dados %s: %w", versao, err)
		}
	}
	return nil
}

func versaoDe(nome string) string { return strings.TrimSuffix(filepath.Base(nome), ".sql") }

func (s *Store) migracoesAplicadas(ctx context.Context) (map[string]bool, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT versao FROM schema_migracao`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	aplicadas := map[string]bool{}
	for linhas.Next() {
		var v string
		if err := linhas.Scan(&v); err != nil {
			return nil, err
		}
		aplicadas[v] = true
	}
	return aplicadas, linhas.Err()
}

// copiarAntes grava timesheet-antes-<versão>.db em dir com VACUUM INTO (cópia
// consistente mesmo em WAL). Cópia que já existe fica: é de antes de uma
// tentativa que falhou e foi desfeita, igual ao banco de agora.
func (s *Store) copiarAntes(ctx context.Context, dir, versao string) error {
	destino := filepath.Join(dir, "timesheet-antes-"+versao+".db")
	if _, err := os.Stat(destino); err == nil {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, destino)
	return err
}

// aplicar roda uma migração numa conexão só, em transação. Com marcaSemChaves,
// desliga as chaves estrangeiras antes (fora da transação, onde o PRAGMA vale)
// e confere foreign_key_check no fim. Desfaz se alguma tabela de
// tabelasQueNaoEncolhem perder linhas.
func (s *Store) aplicar(ctx context.Context, versao, script string) (erro error) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	semChaves := strings.HasPrefix(script, marcaSemChaves)
	if semChaves {
		if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
			return err
		}
		defer func() {
			if _, err := conn.ExecContext(context.WithoutCancel(ctx), `PRAGMA foreign_keys = ON`); err != nil && erro == nil {
				erro = err
			}
		}()
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	antes, err := contarLinhas(ctx, tx)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, script); err != nil {
		return err
	}
	if semChaves {
		if err := conferirChaves(ctx, tx); err != nil {
			return err
		}
	}
	depois, err := contarLinhas(ctx, tx)
	if err != nil {
		return err
	}
	for tabela, n := range antes {
		if depois[tabela] < n {
			return fmt.Errorf("%w: %s tinha %d linhas e ficaria com %d", ErrMigracaoPerderiaDados, tabela, n, depois[tabela])
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migracao (versao, aplicada_em) VALUES (?, ?)`,
		versao, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return tx.Commit()
}

// contarLinhas conta as tabelas de tabelasQueNaoEncolhem que existem.
func contarLinhas(ctx context.Context, tx *sql.Tx) (map[string]int64, error) {
	contagem := map[string]int64{}
	for _, tabela := range tabelasQueNaoEncolhem {
		var existe int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`,
			tabela).Scan(&existe); err != nil {
			return nil, err
		}
		if existe == 0 {
			continue
		}
		var n int64
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM `+tabela).Scan(&n); err != nil {
			return nil, err
		}
		contagem[tabela] = n
	}
	return contagem, nil
}

// conferirChaves falha se alguma linha aponta para registro inexistente.
func conferirChaves(ctx context.Context, tx *sql.Tx) error {
	linhas, err := tx.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	defer linhas.Close()
	if linhas.Next() {
		var tabela string
		var rowid sql.NullInt64
		var pai string
		var fk int64
		if err := linhas.Scan(&tabela, &rowid, &pai, &fk); err != nil {
			return err
		}
		return fmt.Errorf("%w: %s (linha %d) aponta para %s inexistente", ErrInvalido, tabela, rowid.Int64, pai)
	}
	return linhas.Err()
}

func (s *Store) emTransacao(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// traduzir converte erros de restrição do SQLite nos erros do pacote.
func traduzir(err error) error {
	var e *sqlite.Error
	if !errors.As(err, &e) {
		return err
	}
	switch e.Code() {
	case sqlite3.SQLITE_CONSTRAINT_UNIQUE, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY:
		return fmt.Errorf("%w: %v", ErrDuplicado, err)
	case sqlite3.SQLITE_CONSTRAINT_CHECK, sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY, sqlite3.SQLITE_CONSTRAINT_NOTNULL:
		return fmt.Errorf("%w: %v", ErrInvalido, err)
	}
	return err
}

func formatarData(t time.Time) string { return t.Format(domain.FormatoData) }

func lerData(texto string) (time.Time, error) { return time.Parse(domain.FormatoData, texto) }

func bool01(b bool) int {
	if b {
		return 1
	}
	return 0
}
