#!/bin/sh
# Imprime o caminho de um makensis (NSIS 3) para gerar o instalador do Windows
# no Linux. Usa o do PATH; senão baixa os pacotes nsis e nsis-common do
# repositório do Debian/Ubuntu com `apt-get download` (sem root) e extrai em
# $NSIS_CACHE (padrão ~/.cache/timesheet-nsis), como no runner do WSL sem sudo.
set -eu
if command -v makensis >/dev/null 2>&1; then
  command -v makensis
  exit 0
fi
DIR=${NSIS_CACHE:-$HOME/.cache/timesheet-nsis}
if [ ! -x "$DIR/makensis" ]; then
  TMP=$(mktemp -d)
  (cd "$TMP" && apt-get download nsis nsis-common >&2)
  mkdir -p "$DIR"
  for f in "$TMP"/*.deb; do dpkg-deb -x "$f" "$DIR"; done
  rm -rf "$TMP"
  # O makensis do pacote procura os arquivos em /usr/share/nsis; NSISDIR aponta a cópia extraída.
  printf '#!/bin/sh\nNSISDIR="%s/usr/share/nsis" exec "%s/usr/bin/makensis" "$@"\n' "$DIR" "$DIR" > "$DIR/makensis"
  chmod +x "$DIR/makensis"
fi
echo "$DIR/makensis"
