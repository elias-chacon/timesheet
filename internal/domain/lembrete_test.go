package domain

import (
	"errors"
	"testing"
	"time"
)

func TestParseHorario(t *testing.T) {
	validos := map[string]int{"00:00": 0, "9:30": 570, "09:30": 570, " 23:59 ": 1439}
	for texto, esperado := range validos {
		if m, err := ParseHorario(texto); err != nil || m != esperado {
			t.Errorf("%q = %d, %v", texto, m, err)
		}
	}
	for _, texto := range []string{"", "24:00", "12:60", "1230", "12:3", "123:00", "-1:00", "aa:bb", "12:30:00"} {
		if _, err := ParseHorario(texto); !errors.Is(err, ErrHorarioInvalido) {
			t.Errorf("%q deveria ser inválido: %v", texto, err)
		}
	}
}

func TestPrepararLembrete(t *testing.T) {
	p, err := PrepararLembrete(Preferencias{LembreteModo: LembreteHorario, LembreteHorario: "9:05"})
	if err != nil || p.LembreteHorario != "09:05" || p.LembreteAdiarMin != AdiarPadraoMin || p.IniciarComSistema {
		t.Fatalf("horário = %+v, %v", p, err)
	}
	// RN11: logon liga Iniciar com o sistema.
	if p, err = PrepararLembrete(Preferencias{LembreteModo: LembreteLogon, LembreteAdiarMin: 15}); err != nil || !p.IniciarComSistema || p.LembreteAdiarMin != 15 {
		t.Fatalf("logon = %+v, %v", p, err)
	}
	if _, err = PrepararLembrete(Preferencias{LembreteModo: LembreteHorario}); !errors.Is(err, ErrHorarioInvalido) {
		t.Fatalf("horário vazio = %v", err)
	}
	if _, err = PrepararLembrete(Preferencias{LembreteModo: LembreteDesligado, LembreteHorario: "25:00"}); !errors.Is(err, ErrHorarioInvalido) {
		t.Fatalf("horário inválido fora do modo = %v", err)
	}
	if p, err = PrepararLembrete(Preferencias{LembreteModo: LembreteDesligado}); err != nil || p.LembreteHorario != "" {
		t.Fatalf("desligado = %+v, %v", p, err)
	}
	if _, err = PrepararLembrete(Preferencias{LembreteModo: "sempre"}); !errors.Is(err, ErrModoLembrete) {
		t.Fatalf("modo = %v", err)
	}
	// Toast do app (RNF17): 0 vira o padrão; de 1 a 30 s.
	if p, err = PrepararLembrete(Preferencias{LembreteModo: LembreteDesligado}); err != nil || p.ToastSegundos != ToastPadraoSeg {
		t.Fatalf("toast padrão = %+v, %v", p, err)
	}
	if p, err = PrepararLembrete(Preferencias{LembreteModo: LembreteDesligado, ToastSegundos: 30}); err != nil || p.ToastSegundos != 30 {
		t.Fatalf("toast 30 = %+v, %v", p, err)
	}
	for _, seg := range []int{-1, 31} {
		if _, err = PrepararLembrete(Preferencias{LembreteModo: LembreteDesligado, ToastSegundos: seg}); !errors.Is(err, ErrTempoToast) {
			t.Fatalf("toast %d = %v", seg, err)
		}
	}
}

func TestDeveLembrar(t *testing.T) {
	// 17/11/2026 é terça; 21/11 é sábado.
	em := func(texto string) time.Time {
		h, err := time.ParseInLocation("2006-01-02 15:04", texto, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	horario := Preferencias{LembreteModo: LembreteHorario, LembreteHorario: "09:30"}
	logon := Preferencias{LembreteModo: LembreteLogon}
	casos := []struct {
		nome  string
		p     Preferencias
		agora string
		doDia []Lancamento
		quer  bool
	}{
		{"antes do horário", horario, "2026-11-17 09:29", nil, false},
		{"no horário", horario, "2026-11-17 09:30", nil, true},
		{"perdido: abre às 11h do mesmo dia (RN12)", horario, "2026-11-17 11:00", nil, true},
		{"dia já lançado também lembra", horario, "2026-11-17 10:00", []Lancamento{{Ticket: "PROJ-1", Atividade: "Desenvolvimento"}}, true},
		{"sábado", horario, "2026-11-21 10:00", nil, false},
		{"domingo", logon, "2026-11-22 08:00", nil, false},
		{"feriado lançado", horario, "2026-11-17 10:00", []Lancamento{{Atividade: "Feriado"}}, false},
		{"sem atuação", logon, "2026-11-17 08:00", []Lancamento{{Atividade: "Sem Atuação"}}, false},
		{"logon na primeira verificação", logon, "2026-11-17 08:00", nil, true},
		{"desligado", Preferencias{LembreteModo: LembreteDesligado}, "2026-11-17 10:00", nil, false},
		{"horário corrompido", Preferencias{LembreteModo: LembreteHorario, LembreteHorario: "x"}, "2026-11-17 10:00", nil, false},
	}
	for _, c := range casos {
		if got := DeveLembrar(c.p, em(c.agora), c.doDia); got != c.quer {
			t.Errorf("%s: %v, esperado %v", c.nome, got, c.quer)
		}
	}
	// No máximo um por dia (RN10).
	horario.UltimoLembreteEm = "2026-11-17"
	if DeveLembrar(horario, em("2026-11-17 10:00"), nil) {
		t.Error("já lembrou hoje")
	}
	if !DeveLembrar(horario, em("2026-11-18 10:00"), nil) {
		t.Error("dia seguinte deveria lembrar")
	}
}

func TestLinhaDoLembrete(t *testing.T) {
	if _, _, ok := LinhaDoLembrete(nil); ok {
		t.Fatal("sem linhas")
	}
	l, n, ok := LinhaDoLembrete([]Lancamento{{ID: 1}, {ID: 2}})
	if !ok || l.ID != 1 || n != 0 {
		t.Fatalf("sem ticket = %d, %d", l.ID, n)
	}
	l, n, _ = LinhaDoLembrete([]Lancamento{{ID: 1, Ticket: "A"}, {ID: 2}, {ID: 3, Ticket: "B"}})
	if l.ID != 3 || n != 2 {
		t.Fatalf("com ticket = %d, %d", l.ID, n)
	}
}
