package email

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	netmail "net/mail"
	"strings"
	"testing"
	"time"
)

// pngMinimo tem a assinatura PNG; o conteúdo não é decodificado no e-mail.
var pngMinimo = []byte("\x89PNG\r\n\x1a\nresto")

func mensagemDeTeste() Mensagem {
	return Mensagem{
		De:      Pessoa{Nome: "Fulano de Tal", Email: "fulano@exemplo.test"},
		Para:    Pessoa{Nome: "Ana Souza", Email: "ana@exemplo.test"},
		Assunto: "Timesheet 16-11-2026 a 15-12-2026",
		HTML:    `<p>Olá, Ana &amp; time,</p><p>Segue <strong>ts.xlsx</strong>.<br>Até</p><p><img src="cid:img1"></p>`,
		Imagens: []Inline{{Cid: "img1", Mime: "image/png", Conteudo: pngMinimo}},
		Anexo:   Anexo{Nome: "ts.xlsx", Conteudo: []byte("PK-planilha")},
		Data:    time.Date(2026, 12, 16, 9, 10, 0, 0, time.UTC),
	}
}

// partes lê o .eml e devolve cada parte folha: tipo → (cabeçalho, corpo).
func partes(t *testing.T, eml []byte) (netmail.Header, map[string][]parte) {
	t.Helper()
	msg, err := netmail.ReadMessage(bytes.NewReader(eml))
	if err != nil {
		t.Fatal(err)
	}
	achadas := map[string][]parte{}
	var ler func(tipo string, r io.Reader)
	ler = func(tipo string, r io.Reader) {
		mt, params, err := mime.ParseMediaType(tipo)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(mt, "multipart/") {
			return
		}
		mr := multipart.NewReader(r, params["boundary"])
		for {
			p, err := mr.NextPart()
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			ct := p.Header.Get("Content-Type")
			sub, _, _ := mime.ParseMediaType(ct)
			if strings.HasPrefix(sub, "multipart/") {
				ler(ct, p)
				continue
			}
			corpo, _ := io.ReadAll(p) // multipart decodifica quoted-printable sozinho
			if p.Header.Get("Content-Transfer-Encoding") == "base64" {
				corpo = decodificar64(t, corpo)
			}
			achadas[sub] = append(achadas[sub], parte{p.Header, corpo})
		}
	}
	ler(msg.Header.Get("Content-Type"), msg.Body)
	return msg.Header, achadas
}

type parte struct {
	cab   map[string][]string
	corpo []byte
}

func (p parte) get(k string) string {
	if v := p.cab[k]; len(v) > 0 {
		return v[0]
	}
	return ""
}

func TestGravarRascunho(t *testing.T) {
	var eml bytes.Buffer
	if err := GravarRascunho(&eml, mensagemDeTeste()); err != nil {
		t.Fatal(err)
	}
	cab, achadas := partes(t, eml.Bytes())
	if cab.Get("X-Unsent") != "1" {
		t.Errorf("X-Unsent = %q, quer 1 (RN50)", cab.Get("X-Unsent"))
	}
	if de := cab.Get("From"); !strings.Contains(de, "fulano@exemplo.test") || !strings.Contains(de, "Fulano de Tal") {
		t.Errorf("From = %q", de)
	}
	if para := cab.Get("To"); !strings.Contains(para, "<ana@exemplo.test>") {
		t.Errorf("To = %q", para)
	}
	if a, _ := new(mime.WordDecoder).DecodeHeader(cab.Get("Subject")); a != "Timesheet 16-11-2026 a 15-12-2026" {
		t.Errorf("Subject = %q", a)
	}
	if cab.Get("User-Agent") != "" || cab.Get("X-Mailer") != "" {
		t.Error("não deve anunciar a biblioteca")
	}
	html := achadas["text/html"]
	if len(html) != 1 || !strings.Contains(string(html[0].corpo), `src="cid:img1"`) {
		t.Fatalf("HTML = %v", html)
	}
	texto := achadas["text/plain"]
	if len(texto) != 1 || !strings.Contains(strings.ReplaceAll(string(texto[0].corpo), "\r\n", "\n"), "Olá, Ana & time,\nSegue ts.xlsx.\nAté") {
		t.Errorf("texto = %q", texto[0].corpo)
	}
	img := achadas["image/png"]
	if len(img) != 1 || img[0].get("Content-Id") != "<img1>" || !bytes.Equal(img[0].corpo, pngMinimo) {
		t.Fatalf("imagem embutida = %+v", img)
	}
	if !strings.HasPrefix(img[0].get("Content-Disposition"), "inline") {
		t.Errorf("imagem deve ser inline: %q", img[0].get("Content-Disposition"))
	}
	xlsx := achadas[MimeXLSX]
	if len(xlsx) != 1 || string(xlsx[0].corpo) != "PK-planilha" ||
		!strings.Contains(xlsx[0].get("Content-Disposition"), `attachment; filename="ts.xlsx"`) {
		t.Fatalf("anexo = %+v", xlsx)
	}
}

func TestMensagemIncompleta(t *testing.T) {
	for nome, mudar := range map[string]func(*Mensagem){
		"sem remetente":    func(m *Mensagem) { m.De.Email = "" },
		"sem destinatário": func(m *Mensagem) { m.Para.Email = "" },
		"sem assunto":      func(m *Mensagem) { m.Assunto = "  " },
	} {
		m := mensagemDeTeste()
		mudar(&m)
		if err := GravarRascunho(io.Discard, m); !errors.Is(err, ErrMensagem) {
			t.Errorf("%s: erro = %v", nome, err)
		}
		if err := Enviar(context.Background(), Servidor{Host: "x", Porta: 1}, m); !errors.Is(err, ErrMensagem) {
			t.Errorf("%s (Enviar): erro = %v", nome, err)
		}
	}
	m := mensagemDeTeste()
	m.De.Email = "não é e-mail"
	if err := GravarRascunho(io.Discard, m); err == nil || !strings.Contains(err.Error(), "remetente") {
		t.Errorf("remetente inválido: %v", err)
	}
	m = mensagemDeTeste()
	m.Para.Email = "ruim"
	if err := GravarRascunho(io.Discard, m); err == nil || !strings.Contains(err.Error(), "destinatário") {
		t.Errorf("destinatário inválido: %v", err)
	}
	m = mensagemDeTeste()
	m.Data, m.Imagens = time.Time{}, []Inline{{Cid: "img2", Mime: "image/jpeg", Conteudo: []byte{0xff, 0xd8, 0xff}}}
	var eml bytes.Buffer
	if err := GravarRascunho(&eml, m); err != nil {
		t.Fatal(err)
	}
	if _, achadas := partes(t, eml.Bytes()); len(achadas["image/jpeg"]) != 1 {
		t.Error("JPEG embutido")
	}
}

func TestEnviar(t *testing.T) {
	for _, implicito := range []bool{false, true} {
		f, s := novoSMTP(t, implicito)
		if err := Enviar(context.Background(), s, mensagemDeTeste()); err != nil {
			t.Fatalf("implícito=%v: %v", implicito, err)
		}
		f.mu.Lock()
		if len(f.mensagens) != 1 || !strings.Contains(f.mensagens[0], "ts.xlsx") ||
			strings.Contains(f.mensagens[0], "X-Unsent") || len(f.para) != 1 || !strings.Contains(f.para[0], "ana@exemplo.test") {
			t.Errorf("implícito=%v: recebido %d mensagens para %v", implicito, len(f.mensagens), f.para)
		}
		f.mu.Unlock()
	}

	f, s := novoSMTP(t, false)
	s.Senha = "errada"
	if err := Enviar(context.Background(), s, mensagemDeTeste()); !errors.Is(err, ErrAutenticacao) {
		t.Errorf("senha errada: %v", err)
	}
	f.recusar = true
	s.Senha = f.senha
	if err := Enviar(context.Background(), s, mensagemDeTeste()); err == nil || !strings.Contains(err.Error(), "falha no SMTP") {
		t.Errorf("destinatário recusado: %v", err)
	}
}

func TestTextoSimples(t *testing.T) {
	got := textoSimples("<ul><li>um</li><li>dois &lt;3&gt;</li></ul><p></p><p></p><p></p><p>fim&nbsp;!</p>")
	if got != "um\ndois <3>\n\nfim !" {
		t.Errorf("texto = %q", got)
	}
}

func decodificar64(t *testing.T, b []byte) []byte {
	t.Helper()
	limpo := strings.Join(strings.Fields(string(b)), "")
	out, err := base64.StdEncoding.DecodeString(limpo)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
