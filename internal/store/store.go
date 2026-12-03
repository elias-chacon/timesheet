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

var (
	// ErrNaoEncontrado indica registro inexistente.
	ErrNaoEncontrado = errors.New("registro não encontrado")
	// ErrDuplicado indica violação de unicidade (ex.: período ou e-mail repetido).
	ErrDuplicado = errors.New("registro duplicado")
	// ErrInvalido indica dado recusado pelas regras do banco (CHECK, chave estrangeira).
	ErrInvalido = errors.New("dado inválido")
)

// Store é o acesso ao banco do Timesheet.
type Store struct {
	db *sql.DB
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
	if err := s.migrar(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Fechar encerra o banco.
func (s *Store) Fechar() error {
	return s.db.Close()
}

// migrar aplica, em ordem e cada uma em transação, as migrações ainda não registradas.
func (s *Store) migrar(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migracao (
		versao TEXT PRIMARY KEY, aplicada_em TEXT NOT NULL)`); err != nil {
		return err
	}
	nomes, err := fs.Glob(migracoes, "migracoes/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(nomes)
	for _, nome := range nomes {
		versao := strings.TrimSuffix(filepath.Base(nome), ".sql")
		var existe int
		if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM schema_migracao WHERE versao = ?`, versao).Scan(&existe); err != nil {
			return err
		}
		if existe > 0 {
			continue
		}
		script, err := migracoes.ReadFile(nome)
		if err != nil {
			return err
		}
		err = s.emTransacao(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, string(script)); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO schema_migracao (versao, aplicada_em) VALUES (?, ?)`,
				versao, time.Now().UTC().Format(time.RFC3339))
			return err
		})
		if err != nil {
			return fmt.Errorf("migração %s: %w", versao, err)
		}
	}
	return nil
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
