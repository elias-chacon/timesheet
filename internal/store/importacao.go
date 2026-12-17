package store

import (
	"context"
	"database/sql"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// PlanilhaImportada é uma planilha pronta para gravar na importação (RF12).
type PlanilhaImportada struct {
	Planilha    domain.Planilha
	Lancamentos []domain.Lancamento
	Logo        *domain.Logo // guardada uma vez por conteúdo; nil = sem logo
}

// DiaImportado troca as linhas de um dia de planilha que já existe (RN26).
type DiaImportado struct {
	PlanilhaID  int64
	Lancamentos []domain.Lancamento // todas do mesmo dia; ao menos uma (RN25)
}

// Importacao é tudo o que uma importação grava, numa transação só.
type Importacao struct {
	Planilhas []PlanilhaImportada
	Dias      []DiaImportado // dias de períodos existentes que recebem a aba (RN26)
	Projetos  []string       // lista completa de Projetos/Sistemas; nil = não muda
	Padrao    *domain.Padrao // padrão completo a gravar; nil = não muda
}

// Importar grava a importação inteira ou nada (RF12), no cliente. Planilhas
// são novas (a tela não manda período existente aqui); em período existente só
// os dias escolhidos têm as linhas trocadas pelas da aba (RN26).
func (s *Store) Importar(ctx context.Context, imp Importacao) error {
	return s.emTransacao(ctx, func(tx *sql.Tx) error {
		for _, item := range imp.Planilhas {
			p := item.Planilha
			if item.Logo != nil {
				id, err := salvarLogo(ctx, tx, *item.Logo)
				if err != nil {
					return err
				}
				p.LogoID = id
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM planilha WHERE inicio = ? AND cliente_id = ?`,
				formatarData(p.Inicio), s.cliente); err != nil {
				return err
			}
			id, err := inserirPlanilha(ctx, tx, s.cliente, p)
			if err != nil {
				return err
			}
			for _, l := range item.Lancamentos {
				l.PlanilhaID = id
				if _, err := inserirLancamento(ctx, tx, l); err != nil {
					return err
				}
			}
		}
		for _, dia := range imp.Dias {
			if err := trocarDia(ctx, tx, s.cliente, dia); err != nil {
				return err
			}
		}
		if imp.Projetos != nil {
			if err := salvarProjetos(ctx, tx, s.cliente, imp.Projetos); err != nil {
				return err
			}
		}
		if imp.Padrao != nil {
			// Banco novo: o nome do colaborador vem da aba importada (RN43).
			if _, err := tx.ExecContext(ctx, `UPDATE colaborador SET nome = ? WHERE id = 1 AND trim(nome) = ''`,
				imp.Padrao.Colaborador); err != nil {
				return traduzir(err)
			}
			return salvarPadrao(ctx, tx, s.cliente, *imp.Padrao)
		}
		return nil
	})
}

// trocarDia apaga as linhas do dia na planilha do cliente e grava as da aba.
func trocarDia(ctx context.Context, tx *sql.Tx, cliente int64, dia DiaImportado) error {
	if len(dia.Lancamentos) == 0 {
		return nil // nunca deixa o dia sem linha (RN25)
	}
	var dono int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM planilha WHERE id = ? AND cliente_id = ?`,
		dia.PlanilhaID, cliente).Scan(&dono); err != nil {
		return err
	}
	if dono == 0 {
		return ErrNaoEncontrado
	}
	data := formatarData(dia.Lancamentos[0].Data)
	if _, err := tx.ExecContext(ctx, `DELETE FROM lancamento WHERE planilha_id = ? AND data = ?`, dia.PlanilhaID, data); err != nil {
		return err
	}
	for _, l := range dia.Lancamentos {
		l.PlanilhaID = dia.PlanilhaID
		if _, err := inserirLancamento(ctx, tx, l); err != nil {
			return err
		}
	}
	return nil
}
