package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Erros do lembrete (RF13).
var (
	ErrModoLembrete    = errors.New("modo de lembrete inválido")
	ErrHorarioInvalido = errors.New("horário inválido: use HH:MM entre 00:00 e 23:59")
	ErrTempoToast      = fmt.Errorf("tempo do aviso inválido: use de %d a %d segundos", ToastMinSeg, ToastMaxSeg)
)

// AdiarPadraoMin é o adiamento do toast quando a preferência não tem valor (RF15).
const AdiarPadraoMin = 30

// Tempo do toast do app (Notificações internas, RNF17), em segundos.
const (
	ToastPadraoSeg = 2
	ToastMinSeg    = 1
	ToastMaxSeg    = 30
)

// ParseHorario lê "HH:MM" (ou "H:MM") e devolve os minutos desde 00:00.
func ParseHorario(texto string) (int, error) {
	h, m, ok := strings.Cut(strings.TrimSpace(texto), ":")
	if !ok || len(h) < 1 || len(h) > 2 || len(m) != 2 {
		return 0, ErrHorarioInvalido
	}
	horas, errH := strconv.Atoi(h)
	minutos, errM := strconv.Atoi(m)
	if errH != nil || errM != nil || horas < 0 || horas > 23 || minutos < 0 || minutos > 59 {
		return 0, ErrHorarioInvalido
	}
	return horas*60 + minutos, nil
}

// PrepararLembrete valida o modo e o horário (RF13) e aplica a RN11: o modo
// "Ao entrar no Windows" liga Iniciar com o sistema. Horário vazio é aceito
// fora do modo Horário; preenchido, precisa ser válido e sai como HH:MM.
func PrepararLembrete(p Preferencias) (Preferencias, error) {
	switch p.LembreteModo {
	case LembreteDesligado, LembreteLogon, LembreteHorario:
	default:
		return p, ErrModoLembrete
	}
	p.LembreteHorario = strings.TrimSpace(p.LembreteHorario)
	if p.LembreteHorario != "" || p.LembreteModo == LembreteHorario {
		min, err := ParseHorario(p.LembreteHorario)
		if err != nil {
			return p, err
		}
		p.LembreteHorario = fmt.Sprintf("%02d:%02d", min/60, min%60)
	}
	if p.LembreteModo == LembreteLogon {
		p.IniciarComSistema = true
	}
	if p.LembreteAdiarMin <= 0 {
		p.LembreteAdiarMin = AdiarPadraoMin
	}
	if p.ToastSegundos == 0 {
		p.ToastSegundos = ToastPadraoSeg
	}
	if p.ToastSegundos < ToastMinSeg || p.ToastSegundos > ToastMaxSeg {
		return p, ErrTempoToast
	}
	return p, nil
}

// DeveLembrar diz se o lembrete diário dispara agora (RN10–RN12): no máximo
// um por dia; nunca em sábado, domingo ou dia com ausência lançada; mesmo com
// o dia já lançado. Modo Horário: a partir do horário, então o lembrete perdido
// (app fechado no horário) sai na próxima verificação do mesmo dia. Modo
// logon: na primeira verificação do dia, logo após o app subir com o sistema.
// doDia são os lançamentos da data de hoje.
func DeveLembrar(p Preferencias, agora time.Time, doDia []Lancamento) bool {
	if p.LembreteModo != LembreteLogon && p.LembreteModo != LembreteHorario {
		return false
	}
	hoje := Dia(agora)
	if p.UltimoLembreteEm == hoje.Format(FormatoData) || FimDeSemana(hoje) {
		return false
	}
	for _, l := range doDia {
		if EhAusencia(l.Atividade) {
			return false
		}
	}
	if p.LembreteModo == LembreteLogon {
		return true
	}
	horario, err := ParseHorario(p.LembreteHorario)
	return err == nil && agora.Hour()*60+agora.Minute() >= horario
}

// LinhaDoLembrete escolhe a linha que o clique no toast abre (RN14): dia sem
// ticket → a primeira linha do dia; dia com ticket → a última, e quantas linhas
// têm ticket (para o aviso de usar Dividir dia). doDia vem por ordem.
func LinhaDoLembrete(doDia []Lancamento) (Lancamento, int, bool) {
	if len(doDia) == 0 {
		return Lancamento{}, 0, false
	}
	comTicket := 0
	for _, l := range doDia {
		if strings.TrimSpace(l.Ticket) != "" {
			comTicket++
		}
	}
	if comTicket == 0 {
		return doDia[0], 0, true
	}
	return doDia[len(doDia)-1], comTicket, true
}
