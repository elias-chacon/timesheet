package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// AbrangenciaFeriado diz onde o feriado vale (RN32).
type AbrangenciaFeriado string

// Abrangências: nacional vale para todos os clientes; estadual e municipal
// pertencem a uma localização (RN41).
const (
	AbrangenciaNacional  AbrangenciaFeriado = "nacional"
	AbrangenciaEstadual  AbrangenciaFeriado = "estadual"
	AbrangenciaMunicipal AbrangenciaFeriado = "municipal"
)

// OrigemFeriado diz de onde o feriado veio (RN32).
type OrigemFeriado string

// Origens: cadastrado pelo usuário, calculado pelo app (RN39) ou da referência (API, RN34/RN35).
const (
	OrigemManual     OrigemFeriado = "manual"
	OrigemCalculado  OrigemFeriado = "calculado"
	OrigemReferencia OrigemFeriado = "referencia"
)

// formatoDataBR é a data nas mensagens (dd/mm/aaaa).
const formatoDataBR = "02/01/2006"

// MaxMotivoFeriado é o tamanho máximo do motivo do feriado e da observação das férias.
const MaxMotivoFeriado = 100

var (
	// ErrFeriadoRepetido indica outro feriado na mesma data (RN32).
	ErrFeriadoRepetido = errors.New("já existe feriado nesta data")
	// ErrFeriadoInvalido indica feriado que não dá para gravar (ex.: 29/02 repetindo).
	ErrFeriadoInvalido = errors.New("feriado inválido")
	// ErrFeriasInvalidas indica período de férias que não dá para gravar.
	ErrFeriasInvalidas = errors.New("férias inválidas")
)

// Feriado é um dia sem trabalho do calendário (RN32).
type Feriado struct {
	ID          int64
	Data        time.Time
	Motivo      string
	Abrangencia AbrangenciaFeriado
	Repete      bool // mesmo dia e mês todo ano, a partir do ano da data
	Origem      OrigemFeriado
	Facultativo bool // ponto facultativo: fora do preenchimento por padrão (P30)
	UF          string
	IBGE        int
	Excluido    bool   // nacional calculado que o usuário tirou daquele ano
	IDAPI       string // de referência (feriadosapi), mesmo depois de editado (RN38)
}

// Ferias são um período de férias da pessoa (RF25, RN27).
type Ferias struct {
	ID         int64
	Inicio     time.Time
	Fim        time.Time
	Observacao string
}

// CaiEm diz se o feriado vale no dia: a data, ou o mesmo dia e mês de um
// ano igual ou posterior quando repete.
func (f Feriado) CaiEm(d time.Time) bool {
	d, data := Dia(d), Dia(f.Data)
	if f.Repete {
		return d.Month() == data.Month() && d.Day() == data.Day() && d.Year() >= data.Year()
	}
	return d.Equal(data)
}

// Contem diz se o dia está nas férias.
func (f Ferias) Contem(d time.Time) bool {
	d = Dia(d)
	return !d.Before(Dia(f.Inicio)) && !d.After(Dia(f.Fim))
}

// mesmoLugar diz se dois feriados disputam a mesma data: mesma abrangência e localização.
func (f Feriado) mesmoLugar(o Feriado) bool {
	return f.Abrangencia == o.Abrangencia && f.UF == o.UF && f.IBGE == o.IBGE
}

// colide diz se os dois caem num mesmo dia (ignorando o ano quando um repete).
func (f Feriado) colide(o Feriado) bool {
	a, b := Dia(f.Data), Dia(o.Data)
	if f.Repete || o.Repete {
		return a.Month() == b.Month() && a.Day() == b.Day()
	}
	return a.Equal(b)
}

// PrepararFeriado valida e normaliza o feriado antes de gravar (RN32): motivo
// obrigatório até 100 caracteres, 29/02 não repete e, no mesmo lugar, um
// feriado por data (ignorando o ano quando "repete"); excluídos não contam.
func PrepararFeriado(f Feriado, existentes []Feriado) (Feriado, error) {
	f.Motivo = strings.Join(strings.Fields(f.Motivo), " ")
	if f.Data.IsZero() {
		return Feriado{}, fmt.Errorf("%w: data", ErrCampoObrigatorio)
	}
	f.Data = Dia(f.Data)
	if f.Motivo == "" {
		return Feriado{}, fmt.Errorf("%w: motivo", ErrCampoObrigatorio)
	}
	if n := utf8.RuneCountInString(f.Motivo); n > MaxMotivoFeriado {
		return Feriado{}, fmt.Errorf("%w: motivo com %d caracteres (máximo %d)", ErrTextoLongo, n, MaxMotivoFeriado)
	}
	if f.Repete && f.Data.Month() == time.February && f.Data.Day() == 29 {
		return Feriado{}, fmt.Errorf("%w: 29/02 não pode repetir todo ano", ErrFeriadoInvalido)
	}
	for _, e := range existentes {
		if e.ID != f.ID && !e.Excluido && f.mesmoLugar(e) && f.colide(e) {
			return Feriado{}, fmt.Errorf("%w: %s (%s)", ErrFeriadoRepetido, e.Motivo, e.Data.Format(formatoDataBR))
		}
	}
	return f, nil
}

// PrepararFerias valida as férias (RF25): início até o fim, observação até
// 100 caracteres e sem sobrepor outras férias.
func PrepararFerias(f Ferias, existentes []Ferias) (Ferias, error) {
	f.Observacao = strings.Join(strings.Fields(f.Observacao), " ")
	if f.Inicio.IsZero() || f.Fim.IsZero() {
		return Ferias{}, fmt.Errorf("%w: início e fim das férias", ErrCampoObrigatorio)
	}
	f.Inicio, f.Fim = Dia(f.Inicio), Dia(f.Fim)
	if f.Fim.Before(f.Inicio) {
		return Ferias{}, fmt.Errorf("%w: o fim vem antes do início", ErrFeriasInvalidas)
	}
	if n := utf8.RuneCountInString(f.Observacao); n > MaxMotivoFeriado {
		return Ferias{}, fmt.Errorf("%w: observação com %d caracteres (máximo %d)", ErrTextoLongo, n, MaxMotivoFeriado)
	}
	for _, e := range existentes {
		if e.ID != f.ID && !f.Fim.Before(Dia(e.Inicio)) && !f.Inicio.After(Dia(e.Fim)) {
			return Ferias{}, fmt.Errorf("%w: sobrepõe as férias de %s a %s", ErrFeriasInvalidas,
				e.Inicio.Format(formatoDataBR), e.Fim.Format(formatoDataBR))
		}
	}
	return f, nil
}

// DiasUteis conta os dias de segunda a sexta do intervalo (sem descontar feriados).
func DiasUteis(inicio, fim time.Time) int {
	n := 0
	for d := Dia(inicio); !d.After(Dia(fim)); d = d.AddDate(0, 0, 1) {
		if !FimDeSemana(d) {
			n++
		}
	}
	return n
}

// Ausência que o preenchimento grava no dia (RN33).
type alvoDoDia struct {
	atividade, tarefa string
	feriadoID         int64
	feriasID          int64
}

// alvoDe devolve o que o dia recebe: feriado (que ganha das férias), férias
// ou nada; fim de semana nunca recebe (P31). Feriados excluídos e pontos
// facultativos já vêm de fora da lista quando não valem.
func alvoDe(d time.Time, feriados []Feriado, ferias []Ferias) (alvoDoDia, bool) {
	if FimDeSemana(d) {
		return alvoDoDia{}, false
	}
	for _, f := range feriados {
		if !f.Excluido && f.CaiEm(d) {
			return alvoDoDia{atividade: "Feriado", tarefa: f.Motivo, feriadoID: f.ID}, true
		}
	}
	for _, f := range ferias {
		if f.Contem(d) {
			return alvoDoDia{atividade: "Férias", tarefa: f.Observacao, feriasID: f.ID}, true
		}
	}
	return alvoDoDia{}, false
}

// AusenteNoDia diz se o dia útil é feriado ou de férias (RN10: o lembrete não aparece).
func AusenteNoDia(d time.Time, feriados []Feriado, ferias []Ferias) bool {
	_, ok := alvoDe(d, feriados, ferias)
	return ok
}

// Automatica diz se a linha foi preenchida pelo app e não foi editada (RN33).
func (l Lancamento) Automatica() bool {
	return l.PreenchidoFeriadoID != 0 || l.PreenchidoFeriasID != 0
}

// livre: sem nada digitado (RN33); ajuste e Elemento PEP também vazios, para
// não pôr "Feriado" numa linha com horas ajustadas.
func (l Lancamento) livre() bool {
	return l.Ticket == "" && l.ProjetoSistema == "" && l.Atividade == "" && l.Tarefa == "" &&
		l.Ajuste == "" && l.ElementoPEP == ""
}

// ResultadoPreenchimento resume o preenchimento automático (RF26).
type ResultadoPreenchimento struct {
	Preenchidos  int
	Limpos       int
	NaoAlterados []time.Time // dias com feriado ou férias e lançamento do usuário
}

// Somar junta o resultado de outro período.
func (r *ResultadoPreenchimento) Somar(o ResultadoPreenchimento) {
	r.Preenchidos += o.Preenchidos
	r.Limpos += o.Limpos
	r.NaoAlterados = append(r.NaoAlterados, o.NaoAlterados...)
}

// Preencher calcula as mudanças do preenchimento automático nas linhas de um
// período (RN33): dia com feriado ou férias e uma linha livre ou automática
// recebe Atividade "Feriado"/"Férias" e Tarefa = motivo/observação; dia sem
// nada perde só as linhas automáticas (as editadas pelo usuário ficam). Dia
// com lançamento do usuário entra em NaoAlterados, salvo se ele já lançou a
// mesma ausência. Devolve só as linhas que mudam.
func Preencher(linhas []Lancamento, feriados []Feriado, ferias []Ferias) ([]Lancamento, ResultadoPreenchimento) {
	var mudancas []Lancamento
	var r ResultadoPreenchimento
	for i := 0; i < len(linhas); {
		j := i
		for j < len(linhas) && Dia(linhas[j].Data).Equal(Dia(linhas[i].Data)) {
			j++
		}
		dia := linhas[i:j]
		i = j
		alvo, ok := alvoDe(dia[0].Data, feriados, ferias)
		if !ok {
			for _, l := range dia {
				if l.Automatica() {
					l.Atividade, l.Tarefa, l.PreenchidoFeriadoID, l.PreenchidoFeriasID = "", "", 0, 0
					mudancas = append(mudancas, l)
					r.Limpos++
				}
			}
			continue
		}
		if len(dia) == 1 && (dia[0].livre() || dia[0].Automatica()) {
			l := dia[0]
			if l.Atividade == alvo.atividade && l.Tarefa == alvo.tarefa &&
				l.PreenchidoFeriadoID == alvo.feriadoID && l.PreenchidoFeriasID == alvo.feriasID {
				continue
			}
			l.Atividade, l.Tarefa, l.PreenchidoFeriadoID, l.PreenchidoFeriasID = alvo.atividade, alvo.tarefa, alvo.feriadoID, alvo.feriasID
			mudancas = append(mudancas, l)
			r.Preenchidos++
			continue
		}
		jaLancado := false
		for _, l := range dia {
			if AtividadeCanonica(l.Atividade) == alvo.atividade {
				jaLancado = true
			}
		}
		if !jaLancado {
			r.NaoAlterados = append(r.NaoAlterados, Dia(dia[0].Data))
		}
	}
	return mudancas, r
}
