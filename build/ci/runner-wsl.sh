#!/usr/bin/env bash
# Runner do GitLab CI para um GitLab CE 8.13 sem runners compartilhados, rodando
# no WSL/Linux do próprio desenvolvedor, sem sudo. O 8.13 só fala com o runner 1.x
# (gitlab-ci-multi-runner); a série 9.0+ usa a API v4, que o servidor não tem.
#
# Uso (no WSL; do Windows: wsl.exe -d Debian -- bash build/ci/runner-wsl.sh configurar):
#   configurar        tudo de uma vez: instala (se faltar), registra pedindo o token,
#                     inicia e liga o início automático no logon do Windows
#   instalar          baixa e confere runner 1.11.5, Go e Node em ~/.local/timesheet-ci
#   registrar         registra o runner; pede o token de registro do projeto
#                     (projeto > Settings > Runners) ou lê GITLAB_RUNNER_TOKEN do ambiente
#
# Servidor: GITLAB_URL (ex.: https://gitlab.exemplo.com) ou o host do remote "origin".
#   iniciar | parar | status
#   inicio-automatico | remover-inicio-automatico   atalho na pasta Inicializar do Windows
set -euo pipefail

RUNNER_VERSAO=1.11.5
GO_VERSAO=1.26.5
NODE_VERSAO=22.23.5

BASE="$HOME/.local/timesheet-ci"
RUNNER="$BASE/runner/usr/bin/gitlab-ci-multi-runner"
CONFIG="$HOME/.gitlab-runner/config.toml"
BUILDS="$BASE/builds"
LOG="$BASE/runner.log"
PIDFILE="$BASE/runner.pid"
CA="$BASE/gitlab-ca.pem"
CI_PATH="$BASE/go/bin:$BASE/node/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

baixar() { # url destino
  curl --fail --location --silent --show-error --output "$2" "$1"
}

instalar() {
  mkdir -p "$BASE" "$BUILDS"
  local tmp
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' RETURN

  echo "Runner $RUNNER_VERSAO (pacote oficial .deb, extraído sem instalar)"
  baixar "https://packages.gitlab.com/runner/gitlab-ci-multi-runner/packages/debian/jessie/gitlab-ci-multi-runner_${RUNNER_VERSAO}_amd64.deb/download.deb" "$tmp/runner.deb"
  rm -rf "$BASE/runner" && dpkg-deb -x "$tmp/runner.deb" "$BASE/runner"
  "$RUNNER" --version | head -2

  echo "Go $GO_VERSAO"
  baixar "https://go.dev/dl/go${GO_VERSAO}.linux-amd64.tar.gz" "$tmp/go.tgz"
  local esperado
  esperado="$(curl --fail --silent --show-error 'https://go.dev/dl/?mode=json&include=all' \
    | tr -d ' \n' | grep -o "\"filename\":\"go${GO_VERSAO}.linux-amd64.tar.gz\",\"os\":\"linux\",\"arch\":\"amd64\",\"version\":\"go${GO_VERSAO}\",\"sha256\":\"[0-9a-f]*\"" \
    | grep -o '[0-9a-f]\{64\}')"
  echo "$esperado  $tmp/go.tgz" | sha256sum -c -
  rm -rf "$BASE/go" && tar -xzf "$tmp/go.tgz" -C "$BASE"

  echo "Node $NODE_VERSAO"
  local arquivo="node-v${NODE_VERSAO}-linux-x64.tar.xz"
  baixar "https://nodejs.org/dist/v${NODE_VERSAO}/${arquivo}" "$tmp/$arquivo"
  baixar "https://nodejs.org/dist/v${NODE_VERSAO}/SHASUMS256.txt" "$tmp/SHASUMS256.txt"
  (cd "$tmp" && grep " ${arquivo}\$" SHASUMS256.txt | sha256sum -c -)
  rm -rf "$BASE/node" "$BASE/node-v${NODE_VERSAO}-linux-x64"
  tar -xJf "$tmp/$arquivo" -C "$BASE" && mv "$BASE/node-v${NODE_VERSAO}-linux-x64" "$BASE/node"

  PATH="$CI_PATH" go version
  PATH="$CI_PATH" node --version

  cadeia_tls
}

# Servidor do GitLab: GITLAB_URL ou o host do remote "origin" (HTTPS ou SSH).
servidor() {
  if [[ -n "${GITLAB_URL:-}" ]]; then
    echo "${GITLAB_URL%/}"
    return
  fi
  local remote host
  remote="$(git -C "$(dirname "$0")/../.." remote get-url origin)"
  host="$(sed -E 's#^[a-z]+://##; s#^[^@/]*@##; s#[:/].*$##' <<<"$remote")"
  echo "https://$host"
}

# Há servidores que enviam só o próprio certificado, sem a intermediária: o
# Windows completa sozinho, o Linux não. Baixa a intermediária pela URL do
# próprio certificado (AIA) e junta às CAs do sistema.
cadeia_tls() {
  local host tmp url
  host="$(servidor)"
  host="${host#https://}"
  host="${host%%/*}"
  tmp="$(mktemp -d)"
  echo | openssl s_client -connect "$host:443" -servername "$host" 2>/dev/null | openssl x509 >"$tmp/servidor.pem"
  url="$(openssl x509 -in "$tmp/servidor.pem" -noout -ext authorityInfoAccess | grep -o 'CA Issuers - URI:[^ ]*' | cut -d: -f2-)"
  echo "Intermediária: $url"
  baixar "$url" "$tmp/intermediaria.crt"
  openssl x509 -inform DER -in "$tmp/intermediaria.crt" -out "$tmp/intermediaria.pem" 2>/dev/null \
    || cp "$tmp/intermediaria.crt" "$tmp/intermediaria.pem"
  cat "$tmp/intermediaria.pem" /etc/ssl/certs/ca-certificates.crt >"$CA"
  rm -rf "$tmp"
  curl --silent --output /dev/null --cacert "$CA" --write-out "TLS $host: verificação %{ssl_verify_result} (0 = ok)\n" "https://$host/ci"
}

registrar() {
  if [[ -f "$CONFIG" ]] && grep -q 'executor = "shell"' "$CONFIG"; then
    echo "Runner já registrado ($CONFIG)."
    return
  fi
  # GITLAB_RUNNER_TOKEN pode vir de uma variável do Windows repassada ao WSL
  # por WSLENV (ver README, seção Runner).
  local token="${GITLAB_RUNNER_TOKEN:-}"
  if [[ -z "$token" ]]; then
    # O token é do dono do projeto: digitado por ele, sem eco nem histórico.
    read -rsp "Token de registro (projeto > Settings > Runners): " token </dev/tty
    echo
  fi
  [[ -n "$token" ]] || { echo "Token vazio." >&2; exit 1; }
  # Token pelo ambiente (REGISTRATION_TOKEN), não na linha de comando (ps).
  # O runner imprime "runner=<8 primeiros caracteres do token>": mascarado.
  REGISTRATION_TOKEN="$token" "$RUNNER" register --non-interactive \
    --url "$(servidor)/ci" \
    --name "timesheet-wsl-$(hostname)" \
    --executor shell \
    --tls-ca-file "$CA" \
    --env "PATH=$CI_PATH" 2>&1 | sed -E 's/\x1b\[[0-9;]*m//g; s/(runner=)[^ ]+/\1********/g'
}

# Pasta Inicializar do usuário no Windows, vista pelo WSL.
pasta_inicializar() {
  local appdata
  appdata="$(cmd.exe /c 'echo %APPDATA%' 2>/dev/null | tr -d '\r')"
  wslpath -u "$appdata\Microsoft\Windows\Start Menu\Programs\Startup"
}

inicio_automatico() {
  cp "$0" "$BASE/runner-wsl.sh"
  local destino
  destino="$(pasta_inicializar)/timesheet-runner.vbs"
  printf '%s\r\n' \
    "' Inicia o runner do GitLab do Timesheet no WSL ao entrar no Windows (build/ci/runner-wsl.sh)." \
    "CreateObject(\"WScript.Shell\").Run \"wsl.exe -d ${WSL_DISTRO_NAME:-Debian} -- bash $BASE/runner-wsl.sh iniciar\", 0, False" \
    >"$destino"
  echo "Início automático: $destino"
}

remover_inicio_automatico() {
  rm -f "$(pasta_inicializar)/timesheet-runner.vbs" && echo "Início automático removido."
}

configurar() {
  [[ -x "$RUNNER" && -x "$BASE/go/bin/go" && -x "$BASE/node/bin/node" && -f "$CA" ]] || instalar
  registrar
  iniciar
  inicio_automatico
}

rodando() {
  [[ -f "$PIDFILE" ]] && kill -0 "$(cat "$PIDFILE")" 2>/dev/null
}

iniciar() {
  if rodando; then
    echo "Runner já está rodando (PID $(cat "$PIDFILE"))."
    return
  fi
  [[ -f "$CONFIG" ]] || { echo "Sem $CONFIG: registre primeiro (build/ci/runner-wsl.sh configurar)." >&2; exit 1; }
  mkdir -p "$BUILDS"
  nohup setsid "$RUNNER" run --working-directory "$BUILDS" --config "$CONFIG" >>"$LOG" 2>&1 &
  echo $! >"$PIDFILE"
  sleep 2
  rodando && echo "Runner iniciado (PID $(cat "$PIDFILE")); log em $LOG." || { echo "Runner não subiu:"; tail -20 "$LOG"; exit 1; }
}

parar() {
  if rodando; then
    kill "$(cat "$PIDFILE")" && rm -f "$PIDFILE" && echo "Runner encerrado."
  else
    echo "Runner não está rodando."
  fi
}

status() {
  if rodando; then echo "Rodando (PID $(cat "$PIDFILE"))."; else echo "Parado."; fi
  [[ -f "$LOG" ]] && tail -20 "$LOG" || true
}

case "${1:-}" in
  configurar) configurar ;;
  instalar) instalar ;;
  registrar) registrar ;;
  inicio-automatico) inicio_automatico ;;
  remover-inicio-automatico) remover_inicio_automatico ;;
  iniciar) iniciar ;;
  parar) parar ;;
  status) status ;;
  *) sed -n '2,15p' "$0"; exit 1 ;;
esac
