package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// ModelosEmail lista os modelos de e-mail por nome, com imagens e clientes
// (RF35): cadastro do app, não depende do cliente selecionado.
func (s *Store) ModelosEmail(ctx context.Context) ([]domain.ModeloEmail, error) {
	linhas, err := s.db.QueryContext(ctx, `SELECT id, nome, assunto, corpo FROM modelo_email ORDER BY nome COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	var lista []domain.ModeloEmail
	indice := map[int64]int{}
	for linhas.Next() {
		var m domain.ModeloEmail
		if err := linhas.Scan(&m.ID, &m.Nome, &m.Assunto, &m.Corpo); err != nil {
			return nil, err
		}
		m.Clientes = []int64{}
		indice[m.ID] = len(lista)
		lista = append(lista, m)
	}
	if err := linhas.Err(); err != nil {
		return nil, err
	}
	vinculos, err := s.db.QueryContext(ctx, `SELECT modelo_id, cliente_id FROM cliente_modelo ORDER BY cliente_id`)
	if err != nil {
		return nil, err
	}
	defer vinculos.Close()
	for vinculos.Next() {
		var modelo, cliente int64
		if err := vinculos.Scan(&modelo, &cliente); err != nil {
			return nil, err
		}
		lista[indice[modelo]].Clientes = append(lista[indice[modelo]].Clientes, cliente)
	}
	if err := vinculos.Err(); err != nil {
		return nil, err
	}
	imagens, err := s.db.QueryContext(ctx, `SELECT modelo_id, cid, conteudo, mime FROM modelo_imagem ORDER BY modelo_id, cid`)
	if err != nil {
		return nil, err
	}
	defer imagens.Close()
	for imagens.Next() {
		var modelo int64
		var img domain.ImagemEmail
		if err := imagens.Scan(&modelo, &img.Cid, &img.Conteudo, &img.Mime); err != nil {
			return nil, err
		}
		lista[indice[modelo]].Imagens = append(lista[indice[modelo]].Imagens, img)
	}
	return lista, imagens.Err()
}

// ModeloDoCliente devolve o modelo amarrado ao cliente; sem modelo, ok = false (RN46).
func (s *Store) ModeloDoCliente(ctx context.Context, cliente int64) (domain.ModeloEmail, bool, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT modelo_id FROM cliente_modelo WHERE cliente_id = ?`, cliente).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ModeloEmail{}, false, nil
	}
	if err != nil {
		return domain.ModeloEmail{}, false, err
	}
	lista, err := s.ModelosEmail(ctx)
	if err != nil {
		return domain.ModeloEmail{}, false, err
	}
	for _, m := range lista {
		if m.ID == id {
			return m, true, nil
		}
	}
	return domain.ModeloEmail{}, false, nil
}

// SalvarModeloEmail insere (ID 0) ou atualiza o modelo já preparado
// (domain.PrepararModeloEmail), troca as imagens e os clientes numa transação.
// Cliente amarrado a outro modelo muda para este (um por cliente, RN46).
func (s *Store) SalvarModeloEmail(ctx context.Context, m domain.ModeloEmail) (int64, error) {
	id := m.ID
	err := s.emTransacao(ctx, func(tx *sql.Tx) error {
		if id == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO modelo_email (nome, assunto, corpo) VALUES (?, ?, ?)`, m.Nome, m.Assunto, m.Corpo)
			if err != nil {
				return traduzir(err)
			}
			if id, err = res.LastInsertId(); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE modelo_email SET nome = ?, assunto = ?, corpo = ? WHERE id = ?`,
				m.Nome, m.Assunto, m.Corpo, id)
			if err != nil {
				return traduzir(err)
			}
			if err := exigirAlteracao(res); err != nil {
				return err
			}
			for _, tabela := range []string{"modelo_imagem", "cliente_modelo"} {
				if _, err := tx.ExecContext(ctx, `DELETE FROM `+tabela+` WHERE modelo_id = ?`, id); err != nil {
					return err
				}
			}
		}
		for _, img := range m.Imagens {
			if _, err := tx.ExecContext(ctx, `INSERT INTO modelo_imagem (modelo_id, cid, conteudo, mime) VALUES (?, ?, ?, ?)`,
				id, img.Cid, img.Conteudo, img.Mime); err != nil {
				return traduzir(err)
			}
		}
		for _, cliente := range m.Clientes {
			if _, err := tx.ExecContext(ctx, `INSERT INTO cliente_modelo (cliente_id, modelo_id) VALUES (?, ?)
				ON CONFLICT (cliente_id) DO UPDATE SET modelo_id = excluded.modelo_id`, cliente, id); err != nil {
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

// ExcluirModeloEmail apaga o modelo; os clientes dele ficam sem modelo (RN46).
func (s *Store) ExcluirModeloEmail(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM modelo_email WHERE id = ?`, id)
	if err != nil {
		return err
	}
	return exigirAlteracao(res)
}
