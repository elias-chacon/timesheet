package domain

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// JornadaPadraoMin é a jornada diária padrão (8h), configurável no padrão (RN02).
const JornadaPadraoMin = 480

// maxAjusteMin limita o ajuste a um dia (24h), para pegar digitação absurda.
const maxAjusteMin = 24 * 60

var (
	// ErrAjusteInvalido indica ajuste fora do formato sinal + número + h|m (RN03).
	ErrAjusteInvalido = errors.New(`ajuste inválido: use sinal, número e "h" ou "m" (ex.: +1h, -30m)`)
	// ErrHorasNegativas indica linha cujo ajuste deixa as horas abaixo de zero.
	ErrHorasNegativas = errors.New("ajuste deixa a linha com horas negativas")
)

// ParseAjuste converte o ajuste da coluna E em minutos (RN03). Vazio = 0.
// Sem regex: percorre o texto uma vez (Diretriz 1.6).
func ParseAjuste(ajuste string) (int, error) {
	texto := strings.TrimSpace(ajuste)
	if texto == "" {
		return 0, nil
	}
	if len(texto) < 3 {
		return 0, fmt.Errorf("%w: %q", ErrAjusteInvalido, ajuste)
	}
	sinal := 0
	switch texto[0] {
	case '+':
		sinal = 1
	case '-':
		sinal = -1
	default:
		return 0, fmt.Errorf("%w: %q", ErrAjusteInvalido, ajuste)
	}
	unidade := texto[len(texto)-1]
	fator := 0
	switch unidade {
	case 'h', 'H':
		fator = 60
	case 'm', 'M':
		fator = 1
	default:
		return 0, fmt.Errorf("%w: %q", ErrAjusteInvalido, ajuste)
	}
	numero := texto[1 : len(texto)-1]
	for _, r := range numero {
		if !unicode.IsDigit(r) || r > unicode.MaxASCII {
			return 0, fmt.Errorf("%w: %q", ErrAjusteInvalido, ajuste)
		}
	}
	if len(numero) > 4 {
		return 0, fmt.Errorf("%w: %q (máximo 24h)", ErrAjusteInvalido, ajuste)
	}
	n, err := strconv.Atoi(numero)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrAjusteInvalido, ajuste)
	}
	minutos := n * fator
	if minutos > maxAjusteMin {
		return 0, fmt.Errorf("%w: %q (máximo 24h)", ErrAjusteInvalido, ajuste)
	}
	return sinal * minutos, nil
}

// MinutosDaLinha aplica a RN02: sem ticket não há horas (ok = false); com ticket,
// jornada ÷ linhas do mesmo dia (arredondado ao minuto) + ajuste.
func MinutosDaLinha(l Lancamento, linhasNoDia, jornadaMin int) (minutos int, ok bool, err error) {
	if strings.TrimSpace(l.Ticket) == "" {
		return 0, false, nil
	}
	if linhasNoDia < 1 {
		linhasNoDia = 1
	}
	ajuste, err := ParseAjuste(l.Ajuste)
	if err != nil {
		return 0, true, err
	}
	minutos = int(math.Round(float64(jornadaMin)/float64(linhasNoDia))) + ajuste
	if minutos < 0 {
		return 0, true, ErrHorasNegativas
	}
	return minutos, true, nil
}

// HorasCalculadas devolve os minutos de cada linha com ticket, por ID (RN02).
// Todas as linhas da data contam na divisão, com ou sem ticket, como a fórmula
// original (COUNTIF da coluna Data).
func HorasCalculadas(lancamentos []Lancamento, jornadaMin int) (map[int64]int, error) {
	porDia := map[string]int{}
	for _, l := range lancamentos {
		porDia[l.Data.Format(FormatoData)]++
	}
	horas := map[int64]int{}
	for _, l := range lancamentos {
		m, ok, err := MinutosDaLinha(l, porDia[l.Data.Format(FormatoData)], jornadaMin)
		if err != nil {
			return nil, fmt.Errorf("linha de %s: %w", l.Data.Format("02/01/2006"), err)
		}
		if ok {
			horas[l.ID] = m
		}
	}
	return horas, nil
}

// FormatarHoras mostra minutos como HH:MM (ex.: 270 → "04:30"; 9000 → "150:00").
func FormatarHoras(minutos int) string {
	return fmt.Sprintf("%02d:%02d", minutos/60, minutos%60)
}

// ExplicacaoHoras é o quadro "Horas calculadas" da tela detalhada.
type ExplicacaoHoras struct {
	Minutos  int
	ComHoras bool   // false: linha sem ticket não soma horas
	Motivo   string // ex.: "8h ÷ 2 linhas no dia + 1h"
}

// ExplicarHoras calcula a linha como MinutosDaLinha e descreve a conta.
func ExplicarHoras(l Lancamento, linhasNoDia, jornadaMin int) (ExplicacaoHoras, error) {
	minutos, ok, err := MinutosDaLinha(l, linhasNoDia, jornadaMin)
	if err != nil {
		return ExplicacaoHoras{}, err
	}
	if !ok {
		return ExplicacaoHoras{Motivo: "sem ticket: linha não soma horas"}, nil
	}
	linhasNoDia = max(linhasNoDia, 1)
	plural := "linha"
	if linhasNoDia > 1 {
		plural = "linhas"
	}
	motivo := fmt.Sprintf("%s ÷ %d %s no dia", duracao(jornadaMin), linhasNoDia, plural)
	ajuste, _ := ParseAjuste(l.Ajuste) // já validado por MinutosDaLinha
	switch {
	case ajuste > 0:
		motivo += " + " + duracao(ajuste)
	case ajuste < 0:
		motivo += " − " + duracao(-ajuste)
	default:
		motivo += ", sem ajuste"
	}
	return ExplicacaoHoras{Minutos: minutos, ComHoras: true, Motivo: motivo}, nil
}

// duracao escreve minutos como na fala: 480 → "8h", 30 → "30m", 450 → "7h30".
func duracao(minutos int) string {
	h, m := minutos/60, minutos%60
	switch {
	case h == 0:
		return fmt.Sprintf("%dm", m)
	case m == 0:
		return fmt.Sprintf("%dh", h)
	default:
		return fmt.Sprintf("%dh%02d", h, m)
	}
}
