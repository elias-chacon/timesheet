package domain

import (
	"slices"
)

// AbasDoAno devolve as planilhas que vão na exportação do ano (RN36): as do
// cliente com fim no mesmo ano do fim da aberta e início até o dela, da mais
// recente para a mais antiga (a aberta primeiro). Períodos que não existem
// são pulados; a aberta sempre vai, mesmo fora da lista.
func AbasDoAno(planilhas []Planilha, aberta Planilha) []Planilha {
	abas := []Planilha{aberta}
	for _, p := range planilhas {
		if p.ID != aberta.ID && p.Fim.Year() == aberta.Fim.Year() && !p.Inicio.After(aberta.Inicio) {
			abas = append(abas, p)
		}
	}
	slices.SortStableFunc(abas[1:], func(a, b Planilha) int { return b.Inicio.Compare(a.Inicio) })
	return abas
}
