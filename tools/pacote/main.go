// Command pacote gera os arquivos compactados da release (RNF10, RNF11) e o
// .sha256 de cada um, igual no Windows e no runner Linux do GitLab.
//
// Uso:
//
//	go run ./tools/pacote zip   [-exec nome,...] SAIDA.zip    ORIGEM...
//	go run ./tools/pacote targz [-exec nome,...] SAIDA.tar.gz ORIGEM...
//	go run ./tools/pacote sha256 ARQUIVO...
//
// Cada ORIGEM (arquivo ou pasta) entra pelo próprio nome, sem o caminho até ela;
// "arquivo=caminho/no/pacote" grava um arquivo com outro nome (evita copiar
// arquivos antes de empacotar).
// -exec marca com permissão 0755 os arquivos com esses nomes (ex.: o binário
// Linux/macOS), já que o Windows não guarda o bit de execução.
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

var errUso = errors.New("uso: pacote zip|targz [-exec nome,...] SAIDA ORIGEM[=DESTINO]... | sha256 ARQUIVO...")

// dataFixa deixa os pacotes reproduzíveis (mesmo conteúdo → mesmo sha256).
var dataFixa = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// entrada é um arquivo ou pasta a gravar no pacote.
type entrada struct {
	caminho string // no disco
	nome    string // dentro do pacote, com "/"
	pasta   bool
	modo    fs.FileMode
}

func main() {
	if err := executar(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "pacote:", err)
		os.Exit(1)
	}
}

func executar(args []string) error {
	if len(args) == 0 {
		return errUso
	}
	formato := args[0]
	if formato == "sha256" {
		if len(args) < 2 {
			return errUso
		}
		for _, arquivo := range args[1:] {
			if err := gravarSha256(arquivo); err != nil {
				return err
			}
		}
		return nil
	}
	flags := flag.NewFlagSet(formato, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	exec := flags.String("exec", "", "nomes de arquivo executáveis, separados por vírgula")
	if err := flags.Parse(args[1:]); err != nil {
		return fmt.Errorf("%w: %v", errUso, err)
	}
	resto := flags.Args()
	if len(resto) < 2 {
		return errUso
	}
	saida, origens := resto[0], resto[1:]
	executaveis := strings.Split(*exec, ",")

	entradas, err := listar(origens, executaveis)
	if err != nil {
		return err
	}
	switch formato {
	case "zip":
		err = gravar(saida, func(w io.Writer) error { return gravarZip(w, entradas) })
	case "targz":
		err = gravar(saida, func(w io.Writer) error { return gravarTarGz(w, entradas) })
	default:
		return fmt.Errorf("formato desconhecido %q; %w", formato, errUso)
	}
	if err != nil {
		return err
	}
	return gravarSha256(saida)
}

func listar(origens, executaveis []string) ([]entrada, error) {
	var entradas []entrada
	for _, origem := range origens {
		if caminho, destino, ok := strings.Cut(origem, "="); ok {
			e := entrada{caminho: caminho, nome: path.Clean(filepath.ToSlash(destino)), modo: 0o644}
			if slices.Contains(executaveis, path.Base(e.nome)) {
				e.modo = 0o755
			}
			if _, err := os.Stat(caminho); err != nil {
				return nil, err
			}
			entradas = append(entradas, e)
			continue
		}
		base := filepath.Dir(filepath.Clean(origem))
		err := filepath.WalkDir(origem, func(caminho string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			relativo, err := filepath.Rel(base, caminho)
			if err != nil {
				return err
			}
			e := entrada{caminho: caminho, nome: filepath.ToSlash(relativo), pasta: d.IsDir(), modo: 0o644}
			if e.pasta {
				e.modo = 0o755
			} else if slices.Contains(executaveis, d.Name()) {
				e.modo = 0o755
			}
			entradas = append(entradas, e)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return entradas, nil
}

func gravar(saida string, escrever func(io.Writer) error) error {
	if err := os.MkdirAll(filepath.Dir(saida), 0o755); err != nil {
		return err
	}
	arquivo, err := os.Create(saida)
	if err != nil {
		return err
	}
	if err := escrever(arquivo); err != nil {
		arquivo.Close()
		return err
	}
	return arquivo.Close()
}

func gravarZip(w io.Writer, entradas []entrada) error {
	z := zip.NewWriter(w)
	for _, e := range entradas {
		cabecalho := &zip.FileHeader{Name: e.nome, Method: zip.Deflate, Modified: dataFixa}
		if e.pasta {
			cabecalho.Name += "/"
			cabecalho.Method = zip.Store
			cabecalho.SetMode(fs.ModeDir | e.modo)
		} else {
			cabecalho.SetMode(e.modo)
		}
		destino, err := z.CreateHeader(cabecalho)
		if err != nil {
			return err
		}
		if !e.pasta {
			if err := copiar(destino, e.caminho); err != nil {
				return err
			}
		}
	}
	return z.Close()
}

func gravarTarGz(w io.Writer, entradas []entrada) error {
	gz := gzip.NewWriter(w)
	t := tar.NewWriter(gz)
	for _, e := range entradas {
		cabecalho := &tar.Header{Name: e.nome, Mode: int64(e.modo), ModTime: dataFixa, Format: tar.FormatPAX}
		if e.pasta {
			cabecalho.Typeflag = tar.TypeDir
			cabecalho.Name = path.Clean(e.nome) + "/"
		} else {
			info, err := os.Stat(e.caminho)
			if err != nil {
				return err
			}
			cabecalho.Typeflag = tar.TypeReg
			cabecalho.Size = info.Size()
		}
		if err := t.WriteHeader(cabecalho); err != nil {
			return err
		}
		if !e.pasta {
			if err := copiar(t, e.caminho); err != nil {
				return err
			}
		}
	}
	if err := t.Close(); err != nil {
		return err
	}
	return gz.Close()
}

func copiar(destino io.Writer, caminho string) error {
	origem, err := os.Open(caminho)
	if err != nil {
		return err
	}
	defer origem.Close()
	_, err = io.Copy(destino, origem)
	return err
}

// gravarSha256 escreve "HASH  NOME" (formato do sha256sum) em SAIDA.sha256.
func gravarSha256(saida string) error {
	arquivo, err := os.Open(saida)
	if err != nil {
		return err
	}
	defer arquivo.Close()
	h := sha256.New()
	if _, err := io.Copy(h, arquivo); err != nil {
		return err
	}
	linha := hex.EncodeToString(h.Sum(nil)) + "  " + filepath.Base(saida) + "\n"
	return os.WriteFile(saida+".sha256", []byte(linha), 0o644)
}
