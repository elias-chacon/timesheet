package app

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/elias-chacon/timesheet/internal/domain"
)

var pngMinimo = "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nresto"))

func TestPadraoFechado(t *testing.T) {
	s := NewPadraoService(NewBanco(nil), agoraTeste)
	ctx := context.Background()
	if _, err := s.Padrao(ctx); !errors.Is(err, errBancoFechado) {
		t.Fatalf("Padrao = %v", err)
	}
	if _, err := s.SalvarPadrao(ctx, ConfigPadrao{}); !errors.Is(err, errBancoFechado) {
		t.Fatalf("SalvarPadrao = %v", err)
	}
	if _, err := s.SalvarProjetosSistemas(ctx, nil); !errors.Is(err, errBancoFechado) {
		t.Fatalf("SalvarProjetosSistemas = %v", err)
	}
}

func TestPadraoNovo(t *testing.T) {
	_, banco := novoServico(t)
	c, err := NewPadraoService(banco, agoraTeste).Padrao(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if c.Titulo != "Timesheet" || c.ColunaInicial != "B" || c.Jornada != "08:00" || c.Logo != "" ||
		c.ProjetosSistemas == nil || len(c.ProjetosSistemas) != 0 || len(c.Rotulos) != len(domain.Rotulos) {
		t.Fatalf("padrão novo = %+v", c)
	}
	if r := c.Rotulos[0]; r.Chave != "colaborador" || r.Grupo != "cabecalho" || r.Valor != "Colaborador" {
		t.Fatalf("rótulo = %+v", r)
	}
}

func TestSalvarPadrao(t *testing.T) {
	planilhas, banco := novoServico(t)
	s := NewPadraoService(banco, agoraTeste)
	ctx := context.Background()
	c, _ := s.Padrao(ctx)
	c.Colaborador, c.Projeto, c.Perfil, c.ColunaInicial, c.Jornada = "Fulano", "ABC", "Dev", "c", "07:30"
	c.Logo, c.LogoFundo = pngMinimo, "#f58220"
	c.Rotulos[0].Valor = "Nome"
	c.ProjetosSistemas = []string{" ABC ", "XYZ"}

	salvo, err := s.SalvarPadrao(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if salvo.ColunaInicial != "C" || salvo.Jornada != "07:30" || salvo.Logo != pngMinimo || salvo.LogoFundo != "#F58220" ||
		salvo.Rotulos[0].Valor != "Nome" ||
		strings.Join(salvo.ProjetosSistemas, ",") != "ABC,XYZ" {
		t.Fatalf("salvo = %+v", salvo)
	}
	// Nova planilha copia o padrão (RN05) e a lista aparece no dashboard.
	nova, err := planilhas.NovaPlanilha(ctx)
	if err != nil {
		t.Fatal(err)
	}
	painel := painelDe(t, planilhas, nova.ID)
	if painel.Cabecalho.Colaborador != "Fulano" || painel.Logo != pngMinimo || painel.LogoFundo != "#F58220" {
		t.Fatalf("painel = %+v", painel.Cabecalho)
	}
	if nomes, _ := planilhas.ProjetosSistemas(ctx); strings.Join(nomes, ",") != "ABC,XYZ" {
		t.Fatalf("lista = %v", nomes)
	}

	if salvo.PlanilhasAtualizadas != 0 {
		t.Fatalf("sem planilha, nada a atualizar: %d", salvo.PlanilhasAtualizadas)
	}

	// Planilha em aberto recebe o cabeçalho salvo depois de criada (RN05).
	salvo.Colaborador = "Beltrano"
	salvo.Logo = ""
	semLogo, err := s.SalvarPadrao(ctx, salvo)
	if err != nil || semLogo.Logo != "" || semLogo.PlanilhasAtualizadas != 1 {
		t.Fatalf("sem logo = %q, %d, %v", semLogo.Logo, semLogo.PlanilhasAtualizadas, err)
	}
	if painel := painelDe(t, planilhas, nova.ID); painel.Cabecalho.Colaborador != "Beltrano" || painel.Logo != "" {
		t.Fatalf("planilha em aberto não atualizou: %+v", painel.Cabecalho)
	}
	if lido, _ := s.Padrao(ctx); lido.PlanilhasAtualizadas != 0 {
		t.Fatal("PlanilhasAtualizadas só vem na resposta do salvar")
	}
}

func TestSalvarPadraoRecusa(t *testing.T) {
	_, banco := novoServico(t)
	s := NewPadraoService(banco, agoraTeste)
	ctx := context.Background()
	base, _ := s.Padrao(ctx)
	base.Colaborador, base.Projeto, base.Perfil = "Fulano", "ABC", "Dev"

	casos := []struct {
		nome  string
		mudar func(*ConfigPadrao)
		erro  error
	}{
		{"jornada", func(c *ConfigPadrao) { c.Jornada = "8h" }, domain.ErrJornadaInvalida},
		{"logo sem data URL", func(c *ConfigPadrao) { c.Logo = "abc" }, domain.ErrLogoInvalida},
		{"logo base64 ruim", func(c *ConfigPadrao) { c.Logo = "data:image/png;base64,%%%" }, domain.ErrLogoInvalida},
		{"logo gif", func(c *ConfigPadrao) {
			c.Logo = "data:image/gif;base64," + base64.StdEncoding.EncodeToString([]byte("GIF89a"))
		}, domain.ErrLogoInvalida},
		{"perfil vazio", func(c *ConfigPadrao) { c.Perfil = " " }, domain.ErrCampoObrigatorio},
		{"cor de fundo", func(c *ConfigPadrao) { c.LogoFundo = "laranja" }, domain.ErrCorInvalida},
		{"projeto repetido", func(c *ConfigPadrao) { c.ProjetosSistemas = []string{"ABC", "abc"} }, domain.ErrProjetoRepetido},
	}
	for _, caso := range casos {
		c := base
		c.Rotulos = append([]RotuloPadrao{}, base.Rotulos...)
		caso.mudar(&c)
		if _, err := s.SalvarPadrao(ctx, c); !errors.Is(err, caso.erro) {
			t.Errorf("%s: erro = %v", caso.nome, err)
		}
	}
	if atual, _ := s.Padrao(ctx); atual.Colaborador != "" {
		t.Fatalf("recusas não podem gravar: %+v", atual)
	}
}

func TestSalvarProjetosSistemas(t *testing.T) {
	planilhas, banco := novoServico(t)
	s := NewPadraoService(banco, agoraTeste)
	ctx := context.Background()
	lista, err := s.SalvarProjetosSistemas(ctx, []string{" XYZ", "", "ABC"})
	if err != nil || strings.Join(lista, ",") != "XYZ,ABC" {
		t.Fatalf("lista = %v, %v", lista, err)
	}
	if nomes, _ := planilhas.ProjetosSistemas(ctx); strings.Join(nomes, ",") != "XYZ,ABC" {
		t.Fatalf("gravado = %v", nomes)
	}
	if _, err := s.SalvarProjetosSistemas(ctx, []string{"A", "a"}); !errors.Is(err, domain.ErrProjetoRepetido) {
		t.Fatalf("repetido = %v", err)
	}
}
