package domain

import (
	"errors"
	"testing"
	"time"
)

func TestPrepararSistema(t *testing.T) {
	casos := []struct {
		nome      string
		entrada   Preferencias
		minimizar bool
		erro      error
	}{
		{"bandeja e minimizar", Preferencias{LembreteModo: LembreteDesligado, MostrarBandeja: true, MinimizarParaBandeja: true}, true, nil},
		{"sem bandeja não minimiza (RN16)", Preferencias{LembreteModo: LembreteHorario, MinimizarParaBandeja: true}, false, nil},
		{"logon exige início (RN11)", Preferencias{LembreteModo: LembreteLogon, MostrarBandeja: true}, false, ErrInicioExigido},
		{"logon com início", Preferencias{LembreteModo: LembreteLogon, IniciarComSistema: true}, false, nil},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			p, err := PrepararSistema(c.entrada)
			if !errors.Is(err, c.erro) {
				t.Fatalf("erro = %v, quero %v", err, c.erro)
			}
			if err == nil && p.MinimizarParaBandeja != c.minimizar {
				t.Errorf("minimizar = %v, quero %v", p.MinimizarParaBandeja, c.minimizar)
			}
		})
	}
}

func TestDesativarBandejaEEsconde(t *testing.T) {
	p := Preferencias{MostrarBandeja: true, MinimizarParaBandeja: true, IniciarComSistema: true}
	if !EscondeNaBandeja(p) {
		t.Fatal("bandeja e minimizar ligados devem esconder")
	}
	p = DesativarBandeja(p)
	if p.MostrarBandeja || p.MinimizarParaBandeja || !p.IniciarComSistema {
		t.Fatalf("DesativarBandeja = %+v", p)
	}
	if EscondeNaBandeja(p) || EscondeNaBandeja(Preferencias{MinimizarParaBandeja: true}) {
		t.Error("sem bandeja não esconde")
	}
}

func TestUltimoPeriodoFechado(t *testing.T) {
	d := func(a int, m time.Month, dia int) time.Time { return time.Date(a, m, dia, 0, 0, 0, 0, time.UTC) }
	planilhas := []Planilha{
		{ID: 3, Inicio: d(2026, 11, 16), Fim: d(2026, 12, 15)},
		{ID: 1, Inicio: d(2026, 9, 16), Fim: d(2026, 10, 15)},
		{ID: 2, Inicio: d(2026, 10, 16), Fim: d(2026, 11, 15)},
	}
	agora := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	p, err := UltimoPeriodoFechado(planilhas, agora)
	if err != nil || p.ID != 2 {
		t.Fatalf("UltimoPeriodoFechado = %d, %v; quero 2", p.ID, err)
	}
	// No último dia o período ainda está aberto.
	if p, _ := UltimoPeriodoFechado(planilhas, d(2026, 11, 15).Add(20*time.Hour)); p.ID != 1 {
		t.Errorf("no dia 15/11 = %d, quero 1", p.ID)
	}
	if _, err := UltimoPeriodoFechado(planilhas[:1], agora); !errors.Is(err, ErrSemPeriodoFechado) {
		t.Errorf("sem fechado: erro = %v", err)
	}
}
