package domain

import (
	"errors"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// ErrLocalizacaoInvalida indica UF ou município fora da lista do IBGE (RF22).
var ErrLocalizacaoInvalida = errors.New("escolha a UF e o município na lista")

// Estado é uma UF da lista do IBGE (RN38).
type Estado struct {
	UF   string
	Nome string
}

// Municipio é um município da lista do IBGE (RN38), pelo código de 7 dígitos.
type Municipio struct {
	IBGE int
	Nome string
	UF   string
}

// Rotulo devolve "Curitiba/PR".
func (m Municipio) Rotulo() string {
	if m.IBGE == 0 {
		return ""
	}
	return m.Nome + "/" + m.UF
}

// NomeBusca normaliza o nome para a busca do autocompletar e para casar a
// cidade detectada (RN40): sem acento, minúsculas e espaços simples.
func NomeBusca(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	sem, _, err := transform.String(t, s)
	if err != nil {
		sem = s
	}
	return strings.Join(strings.Fields(strings.ToLower(sem)), " ")
}

// FonteFeriadosLocais diz de onde vêm os feriados estaduais e municipais de
// um cliente (RN41): da localização do colaborador (padrão) ou da do cliente.
type FonteFeriadosLocais string

const (
	FonteColaborador FonteFeriadosLocais = "colaborador"
	FonteCliente     FonteFeriadosLocais = "cliente"
)

// FeriadosDoCliente é a configuração de feriados de um cliente (RF31, RN41, P30).
type FeriadosDoCliente struct {
	Fonte               FonteFeriadosLocais
	Municipio           Municipio // com FonteCliente; zero com FonteColaborador
	IncluirFacultativos bool
}

// Efetiva devolve a localização cujos feriados locais valem para o cliente:
// a dele ou a do colaborador (zero = sem localização, RN31).
func (c FeriadosDoCliente) Efetiva(colaborador Municipio) Municipio {
	if c.Fonte == FonteCliente {
		return c.Municipio
	}
	return colaborador
}

// Validar confere a fonte e, com FonteCliente, exige o município.
func (c FeriadosDoCliente) Validar() error {
	switch c.Fonte {
	case FonteColaborador:
		return nil
	case FonteCliente:
		if c.Municipio.IBGE == 0 {
			return ErrLocalizacaoInvalida
		}
		return nil
	}
	return ErrLocalizacaoInvalida
}

// Local diz se o feriado é estadual ou municipal (RN41).
func (f Feriado) Local() bool {
	return f.Abrangencia == AbrangenciaEstadual || f.Abrangencia == AbrangenciaMunicipal
}

// Da diz se o feriado local pertence à localização: o estadual à UF, o
// municipal ao município (RN41).
func (f Feriado) Da(m Municipio) bool {
	switch f.Abrangencia {
	case AbrangenciaEstadual:
		return m.UF != "" && f.UF == m.UF
	case AbrangenciaMunicipal:
		return m.IBGE != 0 && f.IBGE == m.IBGE
	}
	return false
}

// NaLocalizacao prende o feriado local à localização (UF; município se municipal).
func (f Feriado) NaLocalizacao(m Municipio) Feriado {
	f.UF = m.UF
	f.IBGE = 0
	if f.Abrangencia == AbrangenciaMunicipal {
		f.IBGE = m.IBGE
	}
	return f
}

// ConflitoNoCliente devolve o feriado local do cliente que cai no mesmo dia
// que f (um local por data num cliente, RF32); outro ID e não excluído.
func ConflitoNoCliente(f Feriado, doCliente []Feriado) (Feriado, bool) {
	for _, o := range doCliente {
		if o.ID != f.ID && !o.Excluido && o.Local() && f.colide(o) {
			return o, true
		}
	}
	return Feriado{}, false
}
