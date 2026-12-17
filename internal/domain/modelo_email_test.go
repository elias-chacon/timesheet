package domain

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

var pngMin = []byte("\x89PNG\r\n\x1a\nresto")

func dataURL(mime string, b []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b)
}

func TestPrepararModeloEmail(t *testing.T) {
	jpg := append([]byte{0xFF, 0xD8, 0xFF}, []byte("jpeg")...)
	m, err := PrepararModeloEmail(ModeloEmail{
		Nome:    "  Padrão ",
		Assunto: " Timesheet\n {inicio:mm/aaaa} ",
		Corpo: `<p class="ql-align-center">Olá <strong>{nome-colaborador}</strong>` +
			`<span style="color: rgb(230, 0, 0);">!</span></p>` +
			`<script>alert(1)</script><p onclick="x()">segue {nome-arquivo}</p>` +
			`<img src="` + dataURL("image/png", pngMin) + `"><img src="` + dataURL("image/jpeg", jpg) + `">` +
			`<img src="https://exemplo.test/rastreio.png"><a href="javascript:x()">link</a>`,
		Clientes: []int64{2, 0, 2, 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if m.Nome != "Padrão" || m.Assunto != "Timesheet {inicio:mm/aaaa}" {
		t.Fatalf("nome/assunto = %q %q", m.Nome, m.Assunto)
	}
	for _, fora := range []string{"script", "onclick", "rastreio", "javascript", "data:"} {
		if strings.Contains(m.Corpo, fora) {
			t.Errorf("corpo ficou com %q: %s", fora, m.Corpo)
		}
	}
	for _, fica := range []string{`class="ql-align-center"`, `style="color: rgb(230, 0, 0)"`, `src="cid:img1"`, `src="cid:img2"`, "<strong>"} {
		if !strings.Contains(m.Corpo, fica) {
			t.Errorf("corpo perdeu %q: %s", fica, m.Corpo)
		}
	}
	if len(m.Imagens) != 2 || m.Imagens[0].Mime != "image/png" || m.Imagens[1].Mime != "image/jpeg" || m.Imagens[1].Cid != "img2" {
		t.Fatalf("imagens = %+v", m.Imagens)
	}
	if len(m.Clientes) != 2 || m.Clientes[0] != 2 || m.Clientes[1] != 1 {
		t.Fatalf("clientes = %v", m.Clientes)
	}
	// Volta para o editor com as imagens em data:.
	volta := CorpoComDataURLs(m.Corpo, m.Imagens)
	if !strings.Contains(volta, dataURL("image/png", pngMin)) || strings.Contains(volta, "cid:") {
		t.Fatalf("volta = %s", volta)
	}
	if got := CorpoComDataURLs(`<img src="cid:img9">`, nil); got != `<img src="">` {
		t.Fatalf("cid sem imagem = %s", got)
	}
}

func TestPrepararModeloEmailRecusa(t *testing.T) {
	ok := ModeloEmail{Nome: "M", Assunto: "A", Corpo: "<p>c</p>"}
	casos := []struct {
		nome   string
		mudar  func(*ModeloEmail)
		erro   error
		trecho string
	}{
		{"nome vazio", func(m *ModeloEmail) { m.Nome = " " }, ErrCampoObrigatorio, "nome"},
		{"nome longo", func(m *ModeloEmail) { m.Nome = strings.Repeat("n", 61) }, ErrTextoLongo, "nome"},
		{"assunto vazio", func(m *ModeloEmail) { m.Assunto = "" }, ErrCampoObrigatorio, "assunto"},
		{"assunto longo", func(m *ModeloEmail) { m.Assunto = strings.Repeat("a", 201) }, ErrTextoLongo, "assunto"},
		{"campo desconhecido no assunto", func(m *ModeloEmail) { m.Assunto = "{colaborador}" }, ErrModeloEmail, "assunto: "},
		{"corpo vazio", func(m *ModeloEmail) { m.Corpo = "<p><br></p><script>x</script>" }, ErrCampoObrigatorio, "corpo"},
		{"campo desconhecido no corpo", func(m *ModeloEmail) { m.Corpo = "<p>{nada}</p>" }, ErrModeloEmail, "campo desconhecido"},
		{"chave sem fechar", func(m *ModeloEmail) { m.Corpo = "<p>{inicio</p>" }, ErrModeloEmail, "sem"},
		{"fecha sem abrir", func(m *ModeloEmail) { m.Corpo = "<p>x}</p>" }, ErrModeloEmail, "sem"},
		{"formato no nome", func(m *ModeloEmail) { m.Corpo = "<p>{nome-arquivo:slug}</p>" }, ErrModeloEmail, "não aceita formato"},
		{"formato de data", func(m *ModeloEmail) { m.Corpo = "<p>{fim:xx}</p>" }, ErrModeloEmail, "formato de data"},
		{"gif", func(m *ModeloEmail) { m.Corpo = `<img src="` + dataURL("image/gif", []byte("GIF89a")) + `">` }, ErrModeloEmail, "PNG ou JPEG"},
		{"svg some no sanitizador: recusado antes", func(m *ModeloEmail) {
			m.Corpo = `<p>Assinatura</p><img src="` + dataURL("image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)) + `">`
		}, ErrModeloEmail, "image/svg+xml"},
		{"svg em texto", func(m *ModeloEmail) {
			m.Corpo = `<p>Oi</p><img width="300" src="data:image/svg+xml;utf8,&lt;svg/&gt;">`
		}, ErrModeloEmail, "PNG ou JPEG"},
		{"base64 ruim", func(m *ModeloEmail) { m.Corpo = `<img src="data:image/png;base64,%%%">` }, ErrCampoObrigatorio, "corpo"},
		{"imagem grande", func(m *ModeloEmail) {
			m.Corpo = `<img src="` + dataURL("image/png", append(pngMin, make([]byte, MaxImagemEmail)...)) + `">`
		}, ErrModeloEmail, "máximo 2 MB"},
		{"corpo gigante", func(m *ModeloEmail) { m.Corpo = strings.Repeat("x", MaxCorpoEmail*2+1) }, ErrModeloEmail, "10 MB"},
	}
	for _, c := range casos {
		m := ok
		c.mudar(&m)
		_, err := PrepararModeloEmail(m)
		if !errors.Is(err, c.erro) || !strings.Contains(err.Error(), c.trecho) {
			t.Errorf("%s: erro = %v", c.nome, err)
		}
	}
	// Seis imagens de quase 2 MB passam do total de 10 MB.
	grande := `<img src="` + dataURL("image/png", append(pngMin, make([]byte, MaxImagemEmail-100)...)) + `">`
	if _, err := PrepararModeloEmail(ModeloEmail{Nome: "M", Assunto: "A", Corpo: strings.Repeat(grande, 6)}); err == nil {
		t.Error("total acima de 10 MB deveria falhar")
	}
	if _, err := PrepararModeloEmail(ModeloEmail{Nome: "M", Assunto: "A", Corpo: grande}); err != nil {
		t.Errorf("só imagem vale como corpo: %v", err)
	}
}

func TestPreencherEmail(t *testing.T) {
	d := DadosDoEmail{Colaborador: "Ana & Bia", Arquivo: "ts<1>.xlsx",
		Inicio: time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC), Fim: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)}
	texto := "{nome-colaborador} {NOME-ARQUIVO} {inicio:dd/mm/aaaa} a {fim}"
	if got, _ := PreencherEmail(texto, d, false); got != "Ana & Bia ts<1>.xlsx 16/11/2026 a 2026-12-15" {
		t.Errorf("texto = %q", got)
	}
	if got, _ := PreencherEmail(texto, d, true); got != "Ana &amp; Bia ts&lt;1&gt;.xlsx 16/11/2026 a 2026-12-15" {
		t.Errorf("html = %q", got)
	}
	if _, err := PreencherEmail("{x}", d, true); !errors.Is(err, ErrModeloEmail) {
		t.Errorf("campo ruim = %v", err)
	}
	if len(CamposDoEmail) != 6 {
		t.Fatal("campos")
	}
	d.Cliente, d.Destinatario = "ABC", "Ana"
	if got, err := PreencherEmail("Olá, {nome-destinatario} ({cliente})", d, true); err != nil || got != "Olá, Ana (ABC)" {
		t.Errorf("P41 = %q, %v", got, err)
	}
	if err := ConferirCamposEmail("{cliente:x}"); err == nil || !strings.Contains(err.Error(), "não aceita formato") {
		t.Errorf("cliente com formato = %v", err)
	}
}
