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

// Importar grava a importação inteira ou nada (RF12). Planilhas são novas
// (a tela não manda período existente aqui); em período existente só os dias
// escolhidos têm as linhas trocadas pelas da aba (RN26).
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
			if _, err := tx.ExecContext(ctx, `DELETE FROM planilha WHERE inicio = ?`, formatarData(p.Inicio)); err != nil {
				return err
			}
			id, err := inserirPlanilha(ctx, tx, p)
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
			if err := trocarDia(ctx, tx, dia); err != nil {
				return err
			}
		}
		if imp.Projetos != nil {
			if err := salvarProjetos(ctx, tx, imp.Projetos); err != nil {
				return err
			}
		}
		if imp.Padrao != nil {
			return salvarPadrao(ctx, tx, *imp.Padrao)
		}
		return nil
	})
}

// trocarDia apaga as linhas do dia na planilha e grava as da aba.
func trocarDia(ctx context.Context, tx *sql.Tx, dia DiaImportado) error {
	if len(dia.Lancamentos) == 0 {
		return nil // nunca deixa o dia sem linha (RN25)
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
