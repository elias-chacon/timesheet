package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// ErrUltimoCliente indica tentativa de excluir o único cliente (RN27).
var ErrUltimoCliente = errors.New("o Timesheet precisa de ao menos um cliente")

// DoCliente devolve o acesso ao que é do cliente id: padrão, planilhas e
// lançamentos, Projetos/Sistemas, destinatários e Jira (RN27). Divide o mesmo
// banco com s.
func (s *Store) DoCliente(id int64) *Store {
	return &Store{db: s.db, cliente: id}
}

// Cliente devolve o ID do cliente deste acesso (0 = nenhum).
func (s *Store) Cliente() int64 { return s.cliente }

// Clientes lista os clientes por nome (RF21).
func (s *Store) Clientes(ctx context.Context) ([]domain.Cliente, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT id, nome FROM cliente ORDER BY nome COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	var lista []domain.Cliente
	for linhas.Next() {
		var c domain.Cliente
		if err := linhas.Scan(&c.ID, &c.Nome); err != nil {
			return nil, err
		}
		lista = append(lista, c)
	}
	return lista, linhas.Err()
}

// CriarCliente grava o cliente com o padrão copiado de copiarDe (0 = padrão em
// branco) e o Jira desligado; Projetos/Sistemas e destinatários começam vazios
// (RN27); o modelo de e-mail é o do cliente copiado ou do selecionado (RN46). Nome repetido devolve ErrDuplicado.
func (s *Store) CriarCliente(ctx context.Context, nome string, copiarDe int64) (int64, error) {
	var id int64
	err := s.emTransacao(ctx, func(tx *sql.Tx) error {
		if err := nomeLivre(ctx, tx, nome, 0); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO cliente (nome) VALUES (?)`, nome)
		if err != nil {
			return traduzir(err)
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		if copiarDe != 0 {
			res, err = tx.ExecContext(ctx, `INSERT INTO padrao (cliente_id, logo_id, titulo, projeto,
				perfil, coluna_inicial, rotulos, jornada_min, dir_exportacao, logo_fundo, dia_inicio, modelo_arquivo, exportar_ano,
				feriados_locais, ibge_cliente, incluir_facultativos)
				SELECT ?, logo_id, titulo, projeto, perfil, coluna_inicial, rotulos, jornada_min,
				dir_exportacao, logo_fundo, dia_inicio, modelo_arquivo, exportar_ano, feriados_locais, ibge_cliente,
				incluir_facultativos FROM padrao WHERE cliente_id = ?`, id, copiarDe)
			if err != nil {
				return traduzir(err)
			}
			if err := exigirAlteracao(res); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(ctx, `INSERT INTO padrao (cliente_id, titulo) VALUES (?, 'Timesheet')`, id); err != nil {
			return traduzir(err)
		}
		// Modelo de e-mail do cliente copiado, ou do selecionado (RN46).
		origem := copiarDe
		if origem == 0 {
			origem = s.cliente
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO cliente_modelo (cliente_id, modelo_id)
			SELECT ?, modelo_id FROM cliente_modelo WHERE cliente_id = ?`, id, origem); err != nil {
			return traduzir(err)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO jira_config (cliente_id) VALUES (?)`, id)
		return traduzir(err)
	})
	return id, err
}

// RenomearCliente troca o nome; nome de outro cliente devolve ErrDuplicado.
func (s *Store) RenomearCliente(ctx context.Context, id int64, nome string) error {
	return s.emTransacao(ctx, func(tx *sql.Tx) error {
		if err := nomeLivre(ctx, tx, nome, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE cliente SET nome = ? WHERE id = ?`, nome, id)
		if err != nil {
			return traduzir(err)
		}
		return exigirAlteracao(res)
	})
}

// nomeLivre recusa nome de outro cliente ignorando maiúsculas também fora do
// ASCII ("CÓPIA" = "Cópia"), que o COLLATE NOCASE do SQLite não cobre (RN27).
func nomeLivre(ctx context.Context, tx *sql.Tx, nome string, exceto int64) error {
	linhas, err := tx.QueryContext(ctx, `SELECT id, nome FROM cliente WHERE id <> ?`, exceto)
	if err != nil {
		return err
	}
	defer linhas.Close()
	for linhas.Next() {
		var id int64
		var outro string
		if err := linhas.Scan(&id, &outro); err != nil {
			return err
		}
		if strings.EqualFold(outro, nome) {
			return fmt.Errorf("%w: já existe o cliente %q", ErrDuplicado, outro)
		}
	}
	return linhas.Err()
}

// PlanilhasDoCliente conta as planilhas do cliente, para a confirmação de excluir.
func (s *Store) PlanilhasDoCliente(ctx context.Context, id int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM planilha WHERE cliente_id = ?`, id).Scan(&n)
	return n, err
}

// ExcluirCliente apaga o cliente e, em cascata, padrão, planilhas, lançamentos,
// listas e Jira dele (RN27). O único cliente não sai (ErrUltimoCliente).
func (s *Store) ExcluirCliente(ctx context.Context, id int64) error {
	return s.emTransacao(ctx, func(tx *sql.Tx) error {
		var total int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM cliente`).Scan(&total); err != nil {
			return err
		}
		if total <= 1 {
			return ErrUltimoCliente
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM cliente WHERE id = ?`, id)
		if err != nil {
			return err
		}
		return exigirAlteracao(res)
	})
}
