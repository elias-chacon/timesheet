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

// Importacao é tudo o que uma importação grava, numa transação só.
type Importacao struct {
	Planilhas []PlanilhaImportada
	Projetos  []string       // lista completa de Projetos/Sistemas; nil = não muda
	Padrao    *domain.Padrao // padrão completo a gravar; nil = não muda
}

// Importar grava a importação inteira ou nada (RF12). Planilha de período
// já existente é apagada com suas linhas e gravada de novo (RN09: a tela só
// manda as que o usuário escolheu substituir).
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
