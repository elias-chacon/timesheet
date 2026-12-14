package domain

import (
	"fmt"
	"time"
)

// DiaInicioPadrao é o dia de início do período (RN01); cada cliente pode
// trocar no padrão da planilha, de 1 a DiaInicioMaximo (RN28).
const (
	DiaInicioPadrao = 16
	DiaInicioMaximo = 28 // todo mês tem o dia
)

// Periodo é o intervalo de uma planilha: do dia de início do mês M até a
// véspera dele no mês M+1 (16 → 15, RN01; dia 1 → mês cheio, RN28).
type Periodo struct {
	Inicio time.Time
	Fim    time.Time
}

// PeriodoDe devolve o período 16 → 15 que contém a data (RN01).
func PeriodoDe(data time.Time) Periodo {
	return PeriodoNoDia(data, DiaInicioPadrao)
}

// PeriodoNoDia devolve o período que começa no dia diaInicio e contém a data
// (RN28). Dia fora de 1–28 vale como o padrão.
func PeriodoNoDia(data time.Time, diaInicio int) Periodo {
	if diaInicio < 1 || diaInicio > DiaInicioMaximo {
		diaInicio = DiaInicioPadrao
	}
	d := Dia(data)
	inicio := time.Date(d.Year(), d.Month(), diaInicio, 0, 0, 0, 0, time.UTC)
	if d.Day() < diaInicio {
		inicio = inicio.AddDate(0, -1, 0)
	}
	return Periodo{Inicio: inicio, Fim: inicio.AddDate(0, 1, -1)}
}

// Proximo devolve o período 16 → 15 seguinte.
func (p Periodo) Proximo() Periodo {
	return p.ProximoNoDia(DiaInicioPadrao)
}

// ProximoNoDia devolve o período seguinte pela regra do dia diaInicio: começa
// no dia depois do fim e vai até o fim do período da regra que contém esse dia.
// Com o dia trocado, o primeiro período sai mais curto, sem sobrepor (RN28).
func (p Periodo) ProximoNoDia(diaInicio int) Periodo {
	inicio := p.Fim.AddDate(0, 0, 1)
	return Periodo{Inicio: inicio, Fim: PeriodoNoDia(inicio, diaInicio).Fim}
}

// Titulo é o nome da aba e do período: "16-10-2026 a 15-11-2026" (RN01).
func (p Periodo) Titulo() string {
	return fmt.Sprintf("%s a %s", p.Inicio.Format("02-01-2006"), p.Fim.Format("02-01-2006"))
}

// Dias lista todos os dias do período, fins de semana incluídos (RF02).
func (p Periodo) Dias() []time.Time {
	var dias []time.Time
	for d := p.Inicio; !d.After(p.Fim); d = d.AddDate(0, 0, 1) {
		dias = append(dias, d)
	}
	return dias
}

// Contem informa se a data está no período.
func (p Periodo) Contem(data time.Time) bool {
	d := Dia(data)
	return !d.Before(p.Inicio) && !d.After(p.Fim)
}

// Dia descarta hora e fuso: a data do calendário em UTC à meia-noite.
func Dia(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// NovaPlanilha monta a planilha do período seguinte ao último existente ou, sem
// planilhas, do período de hoje, com uma linha por dia e o cabeçalho copiado do
// padrão (RF02, RN05). ultimo nil = nenhuma planilha.
func NovaPlanilha(ultimo *Periodo, hoje, agora time.Time, padrao Padrao) (Planilha, []Lancamento) {
	periodo := PeriodoNoDia(hoje, padrao.DiaInicio)
	if ultimo != nil {
		periodo = ultimo.ProximoNoDia(padrao.DiaInicio)
	}
	return NovaPlanilhaNoPeriodo(periodo, agora, padrao)
}

// PeriodoDeHoje devolve o período de hoje pela regra do dia diaInicio, cortado
// para não sobrepor planilhas que já existem (RN14, RN28): uma que termina
// depois do início da regra e antes de hoje empurra o início; uma que começa
// depois de hoje puxa o fim. Quem chama já viu que nenhuma contém hoje.
func PeriodoDeHoje(hoje time.Time, diaInicio int, existentes []Periodo) Periodo {
	hoje = Dia(hoje)
	p := PeriodoNoDia(hoje, diaInicio)
	for _, e := range existentes {
		if !e.Fim.Before(p.Inicio) && e.Fim.Before(hoje) {
			p.Inicio = e.Fim.AddDate(0, 0, 1)
		}
		if e.Inicio.After(hoje) && !e.Inicio.After(p.Fim) {
			p.Fim = e.Inicio.AddDate(0, 0, -1)
		}
	}
	return p
}

// NovaPlanilhaNoPeriodo monta a planilha do período, com uma linha por dia e o
// cabeçalho copiado do padrão (RF02, RN05).
func NovaPlanilhaNoPeriodo(periodo Periodo, agora time.Time, padrao Padrao) (Planilha, []Lancamento) {
	p := Planilha{
		Inicio:        periodo.Inicio,
		Fim:           periodo.Fim,
		Titulo:        periodo.Titulo(),
		Cabecalho:     padrao.Cabecalho,
		ColunaInicial: padrao.ColunaInicial,
		LogoFundo:     padrao.LogoFundo,
		Origem:        OrigemApp,
		CriadaEm:      agora.UTC(),
	}
	if padrao.Logo != nil {
		p.LogoID = padrao.Logo.ID
	}
	var linhas []Lancamento
	for _, d := range periodo.Dias() {
		linhas = append(linhas, Lancamento{Data: d, Ordem: 1})
	}
	return p, linhas
}
