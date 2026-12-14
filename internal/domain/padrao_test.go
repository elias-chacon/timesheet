package domain

import (
	"errors"
	"strings"
	"testing"
)

func padraoValido() Padrao {
	return Padrao{
		Cabecalho:     Cabecalho{Titulo: " Timesheet ", Colaborador: "Fulano", Projeto: "ABC", Perfil: "Dev"},
		ColunaInicial: " b ",
		JornadaMin:    480,
	}
}

var png = []byte("\x89PNG\r\n\x1a\n resto")

func TestPrepararPadrao(t *testing.T) {
	p := padraoValido()
	p.Rotulos = map[string]string{"colaborador": " Nome ", "data": "Data", "ajuste": "  "}
	p.Logo = &Logo{Conteudo: png, Mime: "qualquer"}
	p.LogoFundo = " #f58220 "

	ok, err := PrepararPadrao(p)
	if err != nil {
		t.Fatal(err)
	}
	if ok.Titulo != "Timesheet" || ok.ColunaInicial != "B" || ok.Logo.Mime != "image/png" || ok.LogoFundo != "#F58220" ||
		ok.DiaInicio != DiaInicioPadrao {
		t.Fatalf("normalizado = %+v", ok)
	}
	if len(ok.Rotulos) != 1 || ok.Rotulos["colaborador"] != "Nome" {
		t.Fatalf("rótulos = %v (só os trocados ficam)", ok.Rotulos)
	}
	if ok.Rotulo("colaborador") != "Nome" || ok.Rotulo("projetoSistema") != "Projeto/Sistema" || ok.Rotulo("x") != "" {
		t.Fatal("Rotulo não usa o trocado ou o original")
	}
}

func TestPrepararPadraoDiaInicio(t *testing.T) {
	p := padraoValido()
	p.DiaInicio = 1
	if ok, err := PrepararPadrao(p); err != nil || ok.DiaInicio != 1 {
		t.Fatalf("dia 1: %d, %v", ok.DiaInicio, err)
	}
	p.DiaInicio = DiaInicioMaximo
	if ok, err := PrepararPadrao(p); err != nil || ok.DiaInicio != DiaInicioMaximo {
		t.Fatalf("dia 28: %d, %v", ok.DiaInicio, err)
	}
}

func TestPrepararPadraoRecusa(t *testing.T) {
	casos := []struct {
		nome   string
		mudar  func(*Padrao)
		erro   error
		trecho string
	}{
		{"título vazio", func(p *Padrao) { p.Titulo = "  " }, ErrCampoObrigatorio, "título"},
		{"perfil vazio", func(p *Padrao) { p.Perfil = "" }, ErrCampoObrigatorio, "perfil"},
		{"colaborador longo", func(p *Padrao) { p.Colaborador = strings.Repeat("a", 101) }, ErrTextoLongo, "colaborador"},
		{"coluna dupla", func(p *Padrao) { p.ColunaInicial = "AA" }, ErrColunaInvalida, ""},
		{"coluna número", func(p *Padrao) { p.ColunaInicial = "1" }, ErrColunaInvalida, ""},
		{"jornada zero", func(p *Padrao) { p.JornadaMin = 0 }, ErrJornadaInvalida, ""},
		{"jornada acima de 24h", func(p *Padrao) { p.JornadaMin = 24*60 + 1 }, ErrJornadaInvalida, ""},
		{"dia de início 29", func(p *Padrao) { p.DiaInicio = 29 }, ErrDiaInicioInvalido, ""},
		{"dia de início negativo", func(p *Padrao) { p.DiaInicio = -1 }, ErrDiaInicioInvalido, ""},
		{"rótulo longo", func(p *Padrao) { p.Rotulos = map[string]string{"tarefa": strings.Repeat("x", 41)} }, ErrTextoLongo, "Tarefa"},
		{"logo gif", func(p *Padrao) { p.Logo = &Logo{Conteudo: []byte("GIF89a")} }, ErrLogoInvalida, ""},
		{"cor sem #", func(p *Padrao) { p.LogoFundo = "F58220" }, ErrCorInvalida, ""},
		{"cor curta", func(p *Padrao) { p.LogoFundo = "#FFF" }, ErrCorInvalida, ""},
		{"cor com letra inválida", func(p *Padrao) { p.LogoFundo = "#F5822G" }, ErrCorInvalida, ""},
		{"logo grande", func(p *Padrao) { p.Logo = &Logo{Conteudo: append(png, make([]byte, MaxLogoBytes)...)} }, ErrLogoInvalida, ""},
	}
	for _, c := range casos {
		p := padraoValido()
		c.mudar(&p)
		_, err := PrepararPadrao(p)
		if !errors.Is(err, c.erro) || !strings.Contains(err.Error(), c.trecho) {
			t.Errorf("%s: erro = %v", c.nome, err)
		}
	}
	p := padraoValido()
	p.Rotulos = map[string]string{"inexistente": "x"}
	if _, err := PrepararPadrao(p); err == nil {
		t.Error("rótulo desconhecido deveria falhar")
	}
}

func TestNormalizarCor(t *testing.T) {
	if cor, err := NormalizarCor("  "); err != nil || cor != "" {
		t.Fatalf("vazio = %q, %v", cor, err)
	}
	if cor, err := NormalizarCor("#0b1641"); err != nil || cor != "#0B1641" {
		t.Fatalf("minúsculas = %q, %v", cor, err)
	}
}

func TestTipoDaLogo(t *testing.T) {
	if m, err := TipoDaLogo([]byte{0xFF, 0xD8, 0xFF, 0xE0}); err != nil || m != "image/jpeg" {
		t.Fatalf("jpeg = %q, %v", m, err)
	}
	if _, err := TipoDaLogo(nil); !errors.Is(err, ErrLogoInvalida) {
		t.Fatalf("vazio = %v", err)
	}
}

func TestParseJornada(t *testing.T) {
	validos := map[string]int{"08:00": 480, "7:30": 450, " 24:00 ": 1440, "00:01": 1}
	for texto, esperado := range validos {
		if min, err := ParseJornada(texto); err != nil || min != esperado {
			t.Errorf("ParseJornada(%q) = %d, %v", texto, min, err)
		}
	}
	for _, texto := range []string{"", "8", "8h", "08:0", "08:60", "-1:00", "00:00", "24:01", "a:00"} {
		if _, err := ParseJornada(texto); !errors.Is(err, ErrJornadaInvalida) {
			t.Errorf("ParseJornada(%q) deveria falhar: %v", texto, err)
		}
	}
}

func TestPrepararProjetosSistemas(t *testing.T) {
	lista, err := PrepararProjetosSistemas([]string{" ABC ", "", "Gestão", "XYZ/ABC"})
	if err != nil || strings.Join(lista, ",") != "ABC,Gestão,XYZ/ABC" {
		t.Fatalf("lista = %v, %v", lista, err)
	}
	if _, err := PrepararProjetosSistemas([]string{"Gestão", "gestao"}); !errors.Is(err, ErrProjetoRepetido) {
		t.Fatalf("repetido = %v", err)
	}
	if _, err := PrepararProjetosSistemas([]string{strings.Repeat("a", 51)}); !errors.Is(err, ErrTextoLongo) {
		t.Fatalf("longo = %v", err)
	}
	muitos := make([]string, 201)
	for i := range muitos {
		muitos[i] = "P" + strings.Repeat("x", i%40) + string(rune('A'+i/40))
	}
	if _, err := PrepararProjetosSistemas(muitos); err == nil || !strings.Contains(err.Error(), "máximo 200") {
		t.Fatalf("201 nomes = %v", err)
	}
	if vazia, err := PrepararProjetosSistemas(nil); err != nil || len(vazia) != 0 {
		t.Fatalf("nil = %v, %v", vazia, err)
	}
}
