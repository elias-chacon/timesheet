package domain

import (
	"fmt"
	"time"
)

// Dia de início e de fim do período do timesheet (RN01).
const (
	diaInicio = 16
	diaFim    = 15
)

// Periodo é o intervalo de uma planilha: dia 16 do mês M até dia 15 do mês M+1 (RN01).
type Periodo struct {
	Inicio time.Time
	Fim    time.Time
}

// PeriodoDe devolve o período que contém a data.
func PeriodoDe(data time.Time) Periodo {
	d := Dia(data)
	inicio := time.Date(d.Year(), d.Month(), diaInicio, 0, 0, 0, 0, time.UTC)
	if d.Day() < diaInicio {
		inicio = inicio.AddDate(0, -1, 0)
	}
	return Periodo{Inicio: inicio, Fim: time.Date(inicio.Year(), inicio.Month()+1, diaFim, 0, 0, 0, 0, time.UTC)}
}

// Proximo devolve o período seguinte.
func (p Periodo) Proximo() Periodo {
	return PeriodoDe(p.Fim.AddDate(0, 0, 1))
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
	periodo := PeriodoDe(hoje)
	if ultimo != nil {
		periodo = ultimo.Proximo()
	}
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
