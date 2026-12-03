package versao

import (
	"errors"
	"testing"
)

func TestParseAceitaFormatoValido(t *testing.T) {
	v, err := Parse(" 1.3.58\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if v.Minor != 3 || v.Build != 58 || v.String() != "1.3.58" {
		t.Fatalf("Parse = %+v (%s)", v, v)
	}
}

func TestParseRecusaTextosInvalidos(t *testing.T) {
	casos := map[string]error{
		"":          ErrFormato,
		"1.3":       ErrFormato,
		"1.3.58.0":  ErrFormato,
		"1.a.2":     ErrFormato,
		"1.-1.2":    ErrFormato,
		"1.+1.2":    ErrFormato,
		"v1.3.58":   ErrFormato,
		"2.0.0":     ErrMajor,
		"1.0.65536": ErrLimite,
	}
	for texto, esperado := range casos {
		if _, err := Parse(texto); !errors.Is(err, esperado) {
			t.Errorf("Parse(%q) = %v, esperado %v", texto, err, esperado)
		}
	}
}

func TestProximoBuildNaoZeraAoSubirMinor(t *testing.T) {
	v := Versao{Minor: 2, Build: 57}

	minor, err := v.ProximoMinor()
	if err != nil {
		t.Fatal(err)
	}
	build, err := minor.ProximoBuild()
	if err != nil {
		t.Fatal(err)
	}

	if minor.String() != "1.3.57" || build.String() != "1.3.58" {
		t.Fatalf("minor=%s build=%s, esperado 1.3.57 e 1.3.58", minor, build)
	}
}

func TestProximoBuildRespeitaLimiteDoWindows(t *testing.T) {
	if _, err := (Versao{Build: 65535}).ProximoBuild(); !errors.Is(err, ErrLimite) {
		t.Fatalf("esperado ErrLimite, veio %v", err)
	}
	if _, err := (Versao{Minor: 65535}).ProximoMinor(); !errors.Is(err, ErrLimite) {
		t.Fatalf("esperado ErrLimite, veio %v", err)
	}
}

func TestPosterior(t *testing.T) {
	a, b := Versao{Minor: 1, Build: 9}, Versao{Minor: 2, Build: 3}
	if !b.Posterior(a) || a.Posterior(b) || a.Posterior(a) {
		t.Fatal("Posterior com resultado errado")
	}
	if !(Versao{Minor: 1, Build: 10}).Posterior(a) {
		t.Fatal("BUILD maior no mesmo MINOR deve ser posterior")
	}
}
