package domain

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/microcosm-cc/bluemonday"
)

// Limites do modelo de e-mail (RF35, RN47).
const (
	MaxNomeModeloEmail = 60
	MaxAssuntoEmail    = 200
	MaxImagemEmail     = 2 << 20  // 2 MB por imagem
	MaxCorpoEmail      = 10 << 20 // 10 MB no corpo, com as imagens
)

// ErrModeloEmail recusa o modelo de e-mail, com o motivo (RN45, RN47).
var ErrModeloEmail = errors.New("modelo de e-mail inválido")

// CamposDoEmail são os campos do Assunto e do Corpo, na ordem dos botões
// (RN45; {cliente} e {nome-destinatario} pela P41).
var CamposDoEmail = []string{"nome-colaborador", "nome-arquivo", "inicio", "fim", "cliente", "nome-destinatario"}

// ImagemEmail é uma imagem do corpo, citada no HTML por "cid:<Cid>" (RN47).
type ImagemEmail struct {
	Cid      string
	Conteudo []byte
	Mime     string
}

// ModeloEmail é um modelo de e-mail com os clientes amarrados (RF35, RN46).
// O corpo guarda as imagens como "cid:"; a tela recebe e manda "data:".
type ModeloEmail struct {
	ID       int64
	Nome     string
	Assunto  string
	Corpo    string
	Imagens  []ImagemEmail
	Clientes []int64
}

// DadosDoEmail são os valores dos campos (RN45).
type DadosDoEmail struct {
	Colaborador  string
	Arquivo      string // nome do xlsx com .xlsx (RN30)
	Cliente      string
	Destinatario string // nome de quem recebe (P41)
	Inicio, Fim  time.Time
}

// politicaHTML é o HTML que o editor produz (RF35): texto, listas, links,
// cores, alinhamento do Quill e imagens embutidas; nada de script, estilo
// solto, formulário nem imagem externa.
var politicaHTML = func() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	p.AllowDataURIImages()
	p.AllowStyles("color", "background-color").Globally()
	p.AllowAttrs("class").Matching(regexp.MustCompile(`^ql-[a-z0-9-]+( ql-[a-z0-9-]+)*$`)).Globally()
	p.AllowURLSchemes("mailto", "https", "http")
	p.RequireNoFollowOnLinks(false)
	return p
}()

var (
	reImgDataURL  = regexp.MustCompile(`src="data:(image/[a-z+.-]+);base64,([A-Za-z0-9+/=\s]+)"`)
	reImgCid      = regexp.MustCompile(`src="cid:(img[0-9]+)"`)
	reImgQualquer = regexp.MustCompile(`<img\b[^>]*>`)
)

// PrepararModeloEmail limpa e valida o modelo antes de gravar (RF35, RN45,
// RN47): nome e assunto obrigatórios, campos conhecidos, HTML só do editor e
// imagens PNG ou JPEG até 2 MB, que saem do HTML para Imagens ("cid:").
func PrepararModeloEmail(m ModeloEmail) (ModeloEmail, error) {
	m.Nome = strings.TrimSpace(m.Nome)
	if m.Nome == "" {
		return ModeloEmail{}, fmt.Errorf("%w: nome do modelo", ErrCampoObrigatorio)
	}
	if n := utf8.RuneCountInString(m.Nome); n > MaxNomeModeloEmail {
		return ModeloEmail{}, fmt.Errorf("%w: nome do modelo com %d caracteres (máximo %d)", ErrTextoLongo, n, MaxNomeModeloEmail)
	}
	m.Assunto = strings.Join(strings.Fields(m.Assunto), " ")
	if m.Assunto == "" {
		return ModeloEmail{}, fmt.Errorf("%w: assunto", ErrCampoObrigatorio)
	}
	if n := utf8.RuneCountInString(m.Assunto); n > MaxAssuntoEmail {
		return ModeloEmail{}, fmt.Errorf("%w: assunto com %d caracteres (máximo %d)", ErrTextoLongo, n, MaxAssuntoEmail)
	}
	if err := ConferirCamposEmail(m.Assunto); err != nil {
		return ModeloEmail{}, fmt.Errorf("assunto: %w", err)
	}
	if len(m.Corpo) > MaxCorpoEmail*2 { // base64 ocupa mais: corta antes de analisar
		return ModeloEmail{}, fmt.Errorf("%w: corpo acima de 10 MB", ErrModeloEmail)
	}
	// O sanitizador tira em silêncio a imagem embutida que não conhece (SVG):
	// recusa antes, para o usuário não perder a imagem sem saber (RN47).
	if err := conferirTiposDeImagem(m.Corpo); err != nil {
		return ModeloEmail{}, err
	}
	corpo, imagens, err := separarImagens(politicaHTML.Sanitize(m.Corpo))
	if err != nil {
		return ModeloEmail{}, err
	}
	if textoDoHTML(corpo) == "" && len(imagens) == 0 {
		return ModeloEmail{}, fmt.Errorf("%w: corpo", ErrCampoObrigatorio)
	}
	if err := ConferirCamposEmail(corpo); err != nil {
		return ModeloEmail{}, fmt.Errorf("corpo: %w", err)
	}
	total := len(corpo)
	for _, img := range imagens {
		total += len(img.Conteudo)
	}
	if total > MaxCorpoEmail {
		return ModeloEmail{}, fmt.Errorf("%w: corpo com %.1f MB (máximo 10 MB)", ErrModeloEmail, float64(total)/(1<<20))
	}
	m.Corpo, m.Imagens, m.Clientes = corpo, imagens, vinculosUnicosDe(m.Clientes)
	return m, nil
}

// separarImagens troca cada "data:" por "cid:imgN" e devolve as imagens; tira
// <img> que sobrar sem imagem embutida (link externo não vai no e-mail).
func separarImagens(corpo string) (string, []ImagemEmail, error) {
	var imagens []ImagemEmail
	var falha error
	corpo = reImgDataURL.ReplaceAllStringFunc(corpo, func(trecho string) string {
		partes := reImgDataURL.FindStringSubmatch(trecho)
		conteudo, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(partes[2]), ""))
		if err != nil {
			falha = fmt.Errorf("%w: imagem ilegível", ErrModeloEmail)
			return trecho
		}
		mime, ok := mimeDaImagem(conteudo)
		if !ok {
			falha = fmt.Errorf("%w: imagem precisa ser PNG ou JPEG", ErrModeloEmail)
			return trecho
		}
		if len(conteudo) > MaxImagemEmail {
			falha = fmt.Errorf("%w: imagem com %.1f MB (máximo 2 MB)", ErrModeloEmail, float64(len(conteudo))/(1<<20))
			return trecho
		}
		cid := "img" + strconv.Itoa(len(imagens)+1)
		imagens = append(imagens, ImagemEmail{Cid: cid, Conteudo: conteudo, Mime: mime})
		return `src="cid:` + cid + `"`
	})
	if falha != nil {
		return "", nil, falha
	}
	corpo = reImgQualquer.ReplaceAllStringFunc(corpo, func(tag string) string {
		if reImgCid.MatchString(tag) {
			return tag
		}
		return ""
	})
	return corpo, imagens, nil
}

var reImgDataTipo = regexp.MustCompile(`(?i)<img\b[^>]*\ssrc="data:(image/[a-z0-9+.-]+)`)

// conferirTiposDeImagem recusa imagem embutida que não seja PNG ou JPEG pelo
// tipo declarado (o conteúdo é conferido depois, em separarImagens).
func conferirTiposDeImagem(corpo string) error {
	for _, m := range reImgDataTipo.FindAllStringSubmatch(corpo, -1) {
		if tipo := strings.ToLower(m[1]); tipo != "image/png" && tipo != "image/jpeg" {
			return fmt.Errorf("%w: imagem precisa ser PNG ou JPEG (veio %s); insira de novo pelo botão de imagem, que converte", ErrModeloEmail, tipo)
		}
	}
	return nil
}

func mimeDaImagem(b []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", true
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg", true
	}
	return "", false
}

// LimparHTMLEmail tira do HTML o que o editor não produz (script, eventos,
// links e imagens externas), para a prévia e o envio (RF35).
func LimparHTMLEmail(h string) string {
	return politicaHTML.Sanitize(h)
}

// CorpoComDataURLs devolve o corpo com as imagens em "data:", para o editor e
// para a prévia.
func CorpoComDataURLs(corpo string, imagens []ImagemEmail) string {
	porCid := make(map[string]ImagemEmail, len(imagens))
	for _, img := range imagens {
		porCid[img.Cid] = img
	}
	return reImgCid.ReplaceAllStringFunc(corpo, func(trecho string) string {
		img, ok := porCid[reImgCid.FindStringSubmatch(trecho)[1]]
		if !ok {
			return `src=""`
		}
		return `src="data:` + img.Mime + `;base64,` + base64.StdEncoding.EncodeToString(img.Conteudo) + `"`
	})
}

var reTag = regexp.MustCompile(`<[^>]*>`)

func textoDoHTML(h string) string {
	return strings.TrimSpace(html.UnescapeString(reTag.ReplaceAllString(h, " ")))
}

// ConferirCamposEmail recusa campo desconhecido, formato inválido ou chave
// sem par (RN45), como o Modelo do nome (RN30).
func ConferirCamposEmail(texto string) error {
	_, err := partesDoEmail(texto)
	return err
}

// PreencherEmail troca os campos pelos valores; noHTML escapa os valores
// (Corpo), senão vão como texto (Assunto) (RN45).
func PreencherEmail(texto string, d DadosDoEmail, noHTML bool) (string, error) {
	partes, err := partesDoEmail(texto)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, p := range partes {
		if !p.campo {
			b.WriteString(p.texto)
			continue
		}
		var v string
		switch p.texto {
		case "nome-colaborador":
			v = d.Colaborador
		case "nome-arquivo":
			v = d.Arquivo
		case "cliente":
			v = d.Cliente
		case "nome-destinatario":
			v = d.Destinatario
		case "inicio":
			v, _ = aplicarFormatoDataCom(d.Inicio, p.formato, "")
		case "fim":
			v, _ = aplicarFormatoDataCom(d.Fim, p.formato, "")
		}
		if noHTML {
			v = html.EscapeString(v)
		}
		b.WriteString(v)
	}
	return b.String(), nil
}

func partesDoEmail(texto string) ([]parteDoModelo, error) {
	var partes []parteDoModelo
	resto := texto
	for resto != "" {
		abre := strings.IndexAny(resto, "{}")
		if abre < 0 {
			abre = len(resto)
		}
		if abre > 0 {
			partes = append(partes, parteDoModelo{texto: resto[:abre]})
			resto = resto[abre:]
			continue
		}
		if resto[0] == '}' {
			return nil, fmt.Errorf("%w: \"}\" sem \"{\"", ErrModeloEmail)
		}
		fecha := strings.IndexAny(resto[1:], "{}")
		if fecha < 0 || resto[1+fecha] == '{' {
			return nil, fmt.Errorf("%w: \"{\" sem \"}\"", ErrModeloEmail)
		}
		conteudo := resto[1 : 1+fecha]
		nome, formato, temFormato := strings.Cut(conteudo, ":")
		nome = strings.ToLower(strings.TrimSpace(nome))
		switch nome {
		case "inicio", "fim":
			if _, err := aplicarFormatoDataCom(time.Time{}, formato, ""); err != nil {
				return nil, fmt.Errorf("%w: {%s}: %v", ErrModeloEmail, conteudo, err)
			}
		case "nome-colaborador", "nome-arquivo", "cliente", "nome-destinatario":
			if temFormato {
				return nil, fmt.Errorf("%w: {%s} não aceita formato", ErrModeloEmail, conteudo)
			}
		default:
			return nil, fmt.Errorf("%w: campo desconhecido {%s} (use %s)", ErrModeloEmail, conteudo,
				"{"+strings.Join(CamposDoEmail, "}, {")+"}")
		}
		partes = append(partes, parteDoModelo{texto: nome, campo: true, formato: formato})
		resto = resto[2+fecha:]
	}
	return partes, nil
}

// vinculosUnicosDe tira cliente zerado e repetido, mantendo a ordem.
func vinculosUnicosDe(ids []int64) []int64 {
	vistos := map[int64]bool{}
	out := []int64{}
	for _, id := range ids {
		if id > 0 && !vistos[id] {
			vistos[id] = true
			out = append(out, id)
		}
	}
	return out
}
