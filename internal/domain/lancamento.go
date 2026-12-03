package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Limites de texto do lançamento (Especificação §5).
const (
	maxTicket = 50
	maxTarefa = 2000
)

var (
	// ErrForaDoPeriodo indica data fora do período da planilha.
	ErrForaDoPeriodo = errors.New("data fora do período da planilha")
	// ErrTextoLongo indica campo acima do limite.
	ErrTextoLongo = errors.New("texto acima do limite")
	// ErrUnicaLinhaDoDia impede excluir a única linha de um dia (o dia sumiria da planilha).
	ErrUnicaLinhaDoDia = errors.New("o dia precisa de ao menos uma linha: limpe os campos em vez de excluir")
)

var diasDaSemana = [...]string{"dom", "seg", "ter", "qua", "qui", "sex", "sáb"}

// DiaDaSemana abrevia o dia como a coluna "Dia" da planilha (ex.: "seg").
func DiaDaSemana(t time.Time) string {
	return diasDaSemana[t.Weekday()]
}

// FimDeSemana informa se a data cai no sábado ou no domingo.
func FimDeSemana(t time.Time) bool {
	return t.Weekday() == time.Saturday || t.Weekday() == time.Sunday
}

// PrepararLancamento normaliza e valida a linha antes de gravar: textos sem
// espaços nas pontas, atividade na grafia canônica (RN04), data no período,
// limites de texto, ajuste válido (RN03) e horas não negativas com as outras
// linhas do dia (RN02). outrasDoDia não inclui a própria linha.
func PrepararLancamento(l Lancamento, periodo Periodo, outrasDoDia, jornadaMin int) (Lancamento, error) {
	l.Data = Dia(l.Data)
	l.Ajuste = strings.TrimSpace(l.Ajuste)
	l.ProjetoSistema = strings.TrimSpace(l.ProjetoSistema)
	l.Ticket = strings.TrimSpace(l.Ticket)
	l.ElementoPEP = strings.TrimSpace(l.ElementoPEP)
	l.Atividade = AtividadeCanonica(l.Atividade)
	l.Tarefa = strings.TrimSpace(l.Tarefa)

	if !periodo.Contem(l.Data) {
		return Lancamento{}, fmt.Errorf("%w: %s não está em %s", ErrForaDoPeriodo, l.Data.Format("02/01/2006"), periodo.Titulo())
	}
	if n := utf8.RuneCountInString(l.Ticket); n > maxTicket {
		return Lancamento{}, fmt.Errorf("%w: ticket com %d caracteres (máximo %d)", ErrTextoLongo, n, maxTicket)
	}
	if n := utf8.RuneCountInString(l.Tarefa); n > maxTarefa {
		return Lancamento{}, fmt.Errorf("%w: tarefa com %d caracteres (máximo %d)", ErrTextoLongo, n, maxTarefa)
	}
	if _, _, err := MinutosDaLinha(l, outrasDoDia+1, jornadaMin); err != nil {
		return Lancamento{}, err
	}
	if _, err := ParseAjuste(l.Ajuste); err != nil { // linha sem ticket também não guarda ajuste inválido
		return Lancamento{}, err
	}
	return l, nil
}
