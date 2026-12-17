package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// nomeDoColaborador é o nome da aba Colaborador em SQL, para o cabeçalho do
// padrão e das planilhas em aberto (RN43).
const nomeDoColaborador = `coalesce((SELECT nome FROM colaborador WHERE id = 1), '')`

// Colaborador lê o colaborador do app (RF33).
func (s *Store) Colaborador(ctx context.Context) (domain.Colaborador, error) {
	var c domain.Colaborador
	err := s.db.QueryRowContext(ctx, `SELECT nome, email FROM colaborador WHERE id = 1`).Scan(&c.Nome, &c.Email)
	return c, err
}

// SalvarColaborador grava nome e e-mail e leva o nome ao cabeçalho das
// planilhas em aberto de todos os clientes (fim em abertasDesde ou depois,
// como o RN05); devolve quantas mudaram.
func (s *Store) SalvarColaborador(ctx context.Context, c domain.Colaborador, abertasDesde time.Time) (int64, error) {
	var atualizadas int64
	err := s.emTransacao(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE colaborador SET nome = ?, email = ? WHERE id = 1`, c.Nome, c.Email)
		if err != nil {
			return traduzir(err)
		}
		if err := exigirAlteracao(res); err != nil {
			return err
		}
		res, err = tx.ExecContext(ctx, `UPDATE planilha SET cab_colaborador = ? WHERE fim >= ? AND cab_colaborador <> ?`,
			c.Nome, formatarData(abertasDesde), c.Nome)
		if err != nil {
			return traduzir(err)
		}
		atualizadas, err = res.RowsAffected()
		return err
	})
	return atualizadas, err
}

// Envio lê o "Como enviar" do colaborador (RF34).
func (s *Store) Envio(ctx context.Context) (domain.ConfigEnvio, error) {
	var c domain.ConfigEnvio
	err := s.db.QueryRowContext(ctx, `SELECT envio_modo, smtp_servidor, smtp_porta, smtp_seguranca, smtp_usuario
		FROM colaborador WHERE id = 1`).Scan(&c.Modo, &c.Servidor, &c.Porta, &c.Seguranca, &c.Usuario)
	return c, err
}

// SalvarEnvio grava o "Como enviar" já validado (domain.PrepararEnvio).
func (s *Store) SalvarEnvio(ctx context.Context, c domain.ConfigEnvio) error {
	res, err := s.db.ExecContext(ctx, `UPDATE colaborador SET envio_modo = ?, smtp_servidor = ?, smtp_porta = ?,
		smtp_seguranca = ?, smtp_usuario = ? WHERE id = 1`, c.Modo, c.Servidor, c.Porta, c.Seguranca, c.Usuario)
	if err != nil {
		return traduzir(err)
	}
	return exigirAlteracao(res)
}
