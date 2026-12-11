# Testes e2e do Timesheet

Playwright conectado por CDP ao WebView2 do executável real (`bin/timesheet.exe`): frontend, bindings, Go e SQLite juntos. Cada teste abre o app com banco vazio numa pasta temporária (`APPDATA`) e fecha ao final.

```powershell
$env:Path = "C:\Dev\Tools\node\node-v22.23.5-win-x64;$env:Path"   # Node 22
wails3 task build    # se o código mudou
wails3 task e2e      # todos os cenários
cd e2e; npx playwright test --grep "ticket inline"   # um cenário
npx playwright show-report                           # relatório HTML (falhas trazem captura e trace)
```

- Só Windows: no Linux o app usa WebKitGTK, sem CDP.
- O app tem instância única: feche o Timesheet aberto antes de rodar.
- A porta de depuração só abre com `TIMESHEET_E2E_CDP_PORT` (fixture `tests/app.ts`), nunca no uso normal.
- Diálogos "Salvar como" e "Abrir" do Windows não são dirigíveis por CDP: a fixture passa `TIMESHEET_E2E_EXPORT_DIR` (o "Exportar xlsx" grava nessa pasta) e `TIMESHEET_E2E_IMPORT_FILE` (o "Importar xlsx" lê esse arquivo, gerado por `go run ./tools/amostra-xlsx`).
- Fora do alcance do e2e (testar no desktop): toast do Windows, bandeja, menu nativo, iniciar com o Windows.
