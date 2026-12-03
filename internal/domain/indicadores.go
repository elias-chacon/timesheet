package domain

import "time"

// SituacaoDia classifica o dia na faixa de dias e na tabela (Design do Dashboard).
type SituacaoDia string

const (
	// DiaComTicket tem ao menos uma linha com ticket (vale também no fim de semana).
	DiaComTicket SituacaoDia = "ticket"
	// DiaAusencia tem ausência lançada (RN04) e nenhum ticket.
	DiaAusencia SituacaoDia = "ausencia"
	// DiaFimDeSemana é sábado ou domingo sem ticket nem ausência.
	DiaFimDeSemana SituacaoDia = "fimDeSemana"
	// DiaPendente é dia útil sem ticket nem ausência.
	DiaPendente SituacaoDia = "pendente"
)

// DiaDoPeriodo é um bloco da faixa de dias.
type DiaDoPeriodo struct {
	Data     time.Time
	Situacao SituacaoDia
	Hoje     bool
}

// Indicadores são os números do cabeçalho do dashboard (DT-05).
type Indicadores struct {
	MinutosLancados   int // soma das horas (RN02) de todas as linhas
	MinutosPrevistos  int // (dias úteis − ausências) × jornada
	DiasUteis         int // seg–sex do período
	DiasComTicket     int // dias úteis com ticket
	Ausencias         int // dias úteis com ausência e sem ticket
	Pendencias        int // dias úteis sem ticket nem ausência
	DiasEsperados     int // dias úteis − ausências
	Dias              []DiaDoPeriodo
	MinutosPorLinhaID map[int64]int
}

// CalcularIndicadores resume o período: horas lançadas e previstas, dias úteis
// com lançamento, ausências, pendências e a situação de cada dia. hoje marca o
// dia corrente na faixa.
func CalcularIndicadores(periodo Periodo, lancamentos []Lancamento, jornadaMin int, hoje time.Time) (Indicadores, error) {
	minutos, err := HorasCalculadas(lancamentos, jornadaMin)
	if err != nil {
		return Indicadores{}, err
	}
	comTicket := map[time.Time]bool{}
	comAusencia := map[time.Time]bool{}
	for _, l := range lancamentos {
		d := Dia(l.Data)
		if l.Ticket != "" {
			comTicket[d] = true
		}
		if EhAusencia(l.Atividade) {
			comAusencia[d] = true
		}
	}
	ind := Indicadores{MinutosPorLinhaID: minutos}
	for _, m := range minutos {
		ind.MinutosLancados += m
	}
	hoje = Dia(hoje)
	for _, d := range periodo.Dias() {
		situacao := situacaoDoDia(d, comTicket[d], comAusencia[d])
		ind.Dias = append(ind.Dias, DiaDoPeriodo{Data: d, Situacao: situacao, Hoje: d.Equal(hoje)})
		if FimDeSemana(d) {
			continue
		}
		ind.DiasUteis++
		switch situacao {
		case DiaComTicket:
			ind.DiasComTicket++
		case DiaAusencia:
			ind.Ausencias++
		default:
			ind.Pendencias++
		}
	}
	ind.DiasEsperados = ind.DiasUteis - ind.Ausencias
	ind.MinutosPrevistos = ind.DiasEsperados * jornadaMin
	return ind, nil
}

func situacaoDoDia(d time.Time, ticket, ausencia bool) SituacaoDia {
	switch {
	case ticket:
		return DiaComTicket
	case ausencia:
		return DiaAusencia
	case FimDeSemana(d):
		return DiaFimDeSemana
	default:
		return DiaPendente
	}
}
