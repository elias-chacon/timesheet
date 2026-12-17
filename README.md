# Timesheet

[![CI](https://github.com/elias-chacon/timesheet/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/elias-chacon/timesheet/actions/workflows/ci.yml)
[![Versão](https://img.shields.io/github/v/release/elias-chacon/timesheet?label=vers%C3%A3o&sort=semver)](https://github.com/elias-chacon/timesheet/releases)
[![Cobertura Go](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Felias-chacon%2Ftimesheet%2Fbadges%2Fgo.json)](https://github.com/elias-chacon/timesheet/actions/workflows/ci.yml)
[![Cobertura Angular](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Felias-chacon%2Ftimesheet%2Fbadges%2Fangular.json)](https://github.com/elias-chacon/timesheet/actions/workflows/ci.yml)
[![Release](https://github.com/elias-chacon/timesheet/actions/workflows/release.yml/badge.svg)](https://github.com/elias-chacon/timesheet/actions/workflows/release.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/elias-chacon/timesheet)](go.mod)
[![Plataformas](https://img.shields.io/badge/plataformas-Windows%20%7C%20Linux%20%7C%20macOS-0068cc)](https://github.com/elias-chacon/timesheet/releases)
[![Licença](https://img.shields.io/github/license/elias-chacon/timesheet?label=licen%C3%A7a)](LICENSE)

Aplicativo desktop (Windows, Linux e macOS) que preenche o timesheet mensal (período do dia 16 ao dia 15, ou outro dia de início), importa as abas de um `.xlsx` de timesheet já usado e exporta a planilha `.xlsx` do período (ou o ano inteiro, uma aba por período). Preenche sozinho os feriados nacionais (calculados, sem internet), os estaduais e municipais de cada cliente (pela cidade do colaborador ou do cliente, da lista do IBGE; os que faltam vêm da [feriadosapi](https://feriadosapi.com) com a chave grátis do usuário) e as férias nos dias livres das planilhas atuais e futuras. Trabalha com vários clientes ou projetos: cada um com o próprio padrão da planilha, período, planilhas, Projetos/Sistemas, Jira e modelo do nome do arquivo exportado (ex.: `TS_{colaborador:_}_{inicio:aaaamm}` → `TS_Fulano_de_Tal_202612.xlsx`). O colaborador (nome e e-mail) é um só para o app, e os destinatários são um cadastro só, cada um amarrado a um ou mais clientes. Na aba Colaborador ficam também como enviar o e-mail (cliente de e-mail do computador ou SMTP, com a senha no cofre do sistema) e os modelos de e-mail (editor HTML com imagens e os campos `{nome-colaborador}`, `{nome-arquivo}`, `{inicio}`, `{fim}`, `{cliente}` e `{nome-destinatario}`), um por cliente. Ao exportar um período encerrado, o app pode enviar o xlsx por e-mail ao destinatário do cliente, pelo SMTP ou abrindo o e-mail pronto no programa de e-mail do computador.

Autor: **Elias Alves Chacon**. Código aberto sob a [GPL-3.0](LICENSE).

## Tecnologia

| Parte | Tecnologia |
|---|---|
| Aplicativo | [Wails v3.1.0](https://github.com/wailsapp/wails) (Go 1.26) |
| Interface | Angular 22 (`frontend/`), testes com Vitest |
| Banco | SQLite (`modernc.org/sqlite`, sem CGO) |

## Requisitos de desenvolvimento

- Go 1.26
- Node 22.22.3+ (exigido pelo Angular 22)
- Wails CLI: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- Windows: WebView2 Runtime (já vem no Windows 11)

Conferir o ambiente com `wails3 doctor`.

## Comandos

```powershell
wails3 dev                 # desenvolvimento com recarga automática
wails3 task build          # build do sistema atual em bin/
go test ./...              # testes Go
cd frontend; npm test      # testes Angular (Vitest, sem navegador)
cd frontend; npm run lint; npm run format:check  # ESLint (angular-eslint) e Prettier; npm run format corrige
cd e2e; npm run format:check   # Prettier dos testes e2e
wails3 task e2e            # e2e no executável real (Windows; Playwright por CDP, ver e2e/README.md)
go run ./tools/amostra-xlsx amostra.xlsx  # xlsx de exemplo para testar o "Importar xlsx" (dados fictícios)
wails3 task feriados:municipios  # nova migração com a lista do IBGE (o build só gera se faltar a 0000)
# O build gera internal/store/migracoes-dados/AAAA.sql (feriados estaduais e das capitais do ano)
# se faltar, com FERIADOSAPI_TOKEN do ambiente ou do .env; versione o arquivo gerado.
```

Linux e macOS compilam a partir de qualquer sistema, sem CGO, com o backend `purego` do Wails:

```powershell
$env:CGO_ENABLED='0'; $env:GOOS='linux'; $env:GOARCH='amd64'
go build -tags production,purego -o bin/timesheet-linux-amd64
```

## Estrutura

| Caminho | Conteúdo |
|---|---|
| `main.go` | inicialização do Wails: janela, instância única, serviços |
| `internal/app` | serviços expostos ao frontend (bindings) |
| `internal/domain` | entidades e regras de negócio, sem E/S |
| `internal/xlsx` | exportação e leitura (importação) do `.xlsx` com excelize; `amostra/` gera o xlsx fictício dos testes |
| `internal/store` | SQLite (`modernc.org/sqlite`, sem CGO): migrações embutidas em `internal/store/migracoes/`, repositórios; banco em `%APPDATA%\Timesheet` (Windows), `~/.config/Timesheet` (Linux), `~/Library/Application Support/Timesheet` (macOS) |

### Banco e migrações

- Cada migração (`internal/store/migracoes/NNNN_nome.sql`) roda uma vez, numa transação, e fica registrada em `schema_migracao`.
- Antes de migrar um banco que já tem dados, o app grava uma cópia ao lado dele: `timesheet-antes-<migração>.db`, por exemplo `timesheet-antes-0003_clientes.db`. Para voltar, feche o app e troque `timesheet.db` pela cópia.
- Uma migração que recria tabelas começa com `-- timesheet:sem-chaves-estrangeiras`. Ela roda com as chaves estrangeiras desligadas (o `DROP TABLE` não apaga os lançamentos em cascata) e confere as chaves com `PRAGMA foreign_key_check` antes do commit.
- Qualquer migração é desfeita se a tabela `planilha` ou `lancamento` perder linhas.
- Um banco com migração desconhecida, criado por uma versão mais nova do app, não é aberto nem alterado. O app avisa numa janela.
| `frontend/` | Angular; `src/app/core/timesheet-api.ts` é o único ponto que chama os bindings |
| `build/` | configuração e tarefas de build/empacotamento por sistema (Taskfile do Wails) |
| `.version` | versão atual `1.MINOR.BUILD` |

`frontend/bindings` é gerado pelo build (`wails3 generate bindings`) e não é versionado.

## Versão e release

- Formato `1.MINOR.BUILD` em `.version`: MAJOR fixo `1`; MINOR +1 por regra de negócio concluída; BUILD +1 a cada build, sem zerar.
- `wails3 task build` calcula a próxima versão, grava-a em `build/config.yml` e `build/windows/info.json` (propriedades do `.exe`), compila com `-X main.version=...` e só então grava `.version`. Build com erro não consome número; `wails3 dev` (DEV=true) não incrementa.
- Ferramenta `tools/version` (único ponto que altera `.version`):

```powershell
go run ./tools/version show                        # versão atual
go run ./tools/version next-build                  # próxima, sem gravar
go run ./tools/version bump-minor RN02 "descrição" # regra concluída: MINOR +1 e linha no CHANGELOG
```
- Push no `main` só gera bindings e testa (Go, Angular e, no GitHub, e2e no Windows); **pacotes só saem de tag**.
- Uma tag igual ao conteúdo de `.version` (ex.: `1.5.12`) dispara a release nos dois pipelines, que conferem a tag, testam e geram os mesmos pacotes:
  - **GitHub Actions** (`.github/workflows/release.yml`): publica a [Release](https://github.com/elias-chacon/timesheet/releases) com as notas da versão no `CHANGELOG.md` e os pacotes anexados.
  - **GitLab CE 8.13+** (`.gitlab-ci.yml`): pacotes como artefatos do job `pacotes-release` (*Pipelines* → job → *Download*, ou `/builds/artifacts/TAG/download?job=pacotes-release`); notas na mensagem da tag. Com a variável secreta `GITLAB_RELEASE_TOKEN` (token pessoal cadastrado em *Settings → Variables*), o job `release` também grava notas e link na release da tag.
- `wails3 task tag` envia branch e tag para todos os remotes configurados.

```powershell
wails3 task tag      # fecha "Não publicado" no CHANGELOG como a versão atual, commit, tag e push
wails3 task ci:all   # gera localmente os pacotes em dist/ (depois de um wails3 task build)
```

| Pacote | Conteúdo |
|---|---|
| `timesheet-VERSAO-windows-amd64-setup.exe` | instalador por usuário, sem administrador: `%LOCALAPPDATA%\Programs\Timesheet`, atalhos no menu Iniciar e na área de trabalho, desinstalação em Configurações > Aplicativos (mantém os dados em `%APPDATA%\Timesheet`) |
| `timesheet-VERSAO-windows-amd64.zip` | `timesheet.exe` + LEIA-ME |
| `timesheet_VERSAO_amd64.deb`, `timesheet-VERSAO.x86_64.rpm` | instalação com dependências GTK 4/WebKitGTK 6.0 |
| `timesheet-VERSAO-linux-amd64.tar.gz` | binário, `.desktop`, ícone, LEIA-ME |
| `timesheet-VERSAO-macos-arm64.zip`, `-amd64.zip` | `Timesheet.app` sem assinatura da Apple |

Cada pacote tem um `.sha256`. O instalador sai do `makensis` (NSIS 3, `build/windows/nsis/project.nsi`) só nos hosts Linux da release: `build/ci/nsis.sh` usa o do PATH ou baixa os pacotes do Debian/Ubuntu sem root; num Windows, `wails3 task ci:windows` gera só o `.zip`. Sem assinatura de código, o Windows SmartScreen pede "Mais informações > Executar assim mesmo" na primeira vez. Linux e macOS compilam sem CGO (`-tags purego`); macOS ainda precisa ser testado num Mac real. O Linux foi validado no WSL (Debian 13, GTK 4.18, WebKitGTK 2.54): pacotes, bandeja, toast, iniciar com o sistema e cofre; falta instalar o `.deb` num Ubuntu e o `.rpm` num Fedora.

O cofre de senhas real tem um teste à parte, que grava e apaga a entrada `Timesheet`/`jira-cliente-999999` (conta que nenhum cliente real usa) e por isso só roda numa sessão descartável (no Linux, `dbus-run-session` com um `gnome-keyring-daemon` próprio):

```sh
TIMESHEET_TESTE_COFRE=sessao-isolada go test ./internal/app -run TestCofreDoSistemaReal -v
```

## Pipelines

| Onde | Arquivo | Em `main` | Em tag |
|---|---|---|---|
| GitHub Actions | `.github/workflows/ci.yml`, `release.yml` | Go, Angular, e2e (Windows), badges de cobertura | Release com pacotes |
| GitLab CE 8.13+ | `.gitlab-ci.yml` | bindings, Go, Angular | pacotes como artefatos |

Os badges de cobertura são JSON do [shields.io](https://shields.io/badges/endpoint-badge) gravados pelo CI no branch `badges` (`go.json`, `angular.json`), sem serviço externo.

### Conferir o pipeline do GitLab

```powershell
go run ./tools/pipeline              # espera o pipeline do HEAD e mostra cada job
go run ./tools/pipeline -sha 1.0.1   # SHA curto, ref ou tag
```

Servidor e projeto vêm da URL do remote `origin` (`-remote`, `-url` e `-projeto` mudam isso). Só leitura na API v3, com o token pessoal em `GITLAB_TOKEN` (nunca impresso). Em job com falha mostra o fim do log; o veredito vem do status dos pipelines do commit (job opcional com falha não reprova). Sai com código 1 se algum pipeline falhar.

### Runner do GitLab

Para um GitLab sem runners compartilhados, `build/ci/runner-wsl.sh` mantém um runner próprio no WSL/Linux do desenvolvedor (`gitlab-ci-multi-runner` 1.11.5, executor `shell`, sem sudo). O servidor vem de `GITLAB_URL` ou do host do remote `origin`:

```powershell
# Tudo de uma vez (pede o token de registro do projeto, digitado sem eco):
wsl.exe -d Debian --cd /mnt/c/caminho/do/timesheet -- bash build/ci/runner-wsl.sh configurar
```

`configurar` instala runner, Go e Node em `~/.local/timesheet-ci` (sha256 conferido) e a cadeia TLS do servidor, registra o runner, inicia-o e cria `timesheet-runner.vbs` na pasta Inicializar do Windows (sobe sozinho no logon). Outros comandos: `instalar`, `registrar`, `iniciar`, `parar`, `status`, `inicio-automatico`, `remover-inicio-automatico`. Jobs só rodam com o computador ligado.

Se o servidor não enviar o certificado intermediário, o script o baixa pela URL do próprio certificado e entrega a cadeia ao runner (`--tls-ca-file`). Com executor `shell` a chave `image:` do pipeline é ignorada.

## Licença

Copyright (C) 2026 Elias Alves Chacon.

Este programa é software livre: você pode redistribuí-lo e/ou modificá-lo sob os termos da [GNU General Public License v3](LICENSE).
