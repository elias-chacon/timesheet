# Changelog

Versão `1.MINOR.BUILD` (arquivo `.version`): MINOR sobe uma vez por regra de negócio (`RN##`) concluída; BUILD sobe a cada build e não zera. A seção da versão marcada em tag vira a descrição da Release no GitHub e no GitLab.

## Não publicado

- Correção: Configurações mostra uma barra de rolagem só, a do conteúdo (a aba aberta tinha uma segunda barra em janela baixa).
- Configurações → Notificações em duas seções: "Notificações do sistema" (lembrete diário) e "Notificações internas", com o tempo do aviso do app (1 a 30 segundos, padrão 2) e o botão "Testar aviso".
- Correção: imagem SVG (ou colada de uma assinatura em HTML) no corpo do modelo de e-mail vira PNG e não some mais ao salvar; imagem de endereço externo sai do corpo com aviso.
- Avisos de salvar, incluir, excluir e remover aparecem num toast no canto superior direito por 2 s (verde sucesso, azul informação, âmbar alerta, vermelho erro). Salvar o modelo de e-mail fecha o modal e confirma no toast.
- Correção: a chave da feriadosapi que passa no "Testar conexão" já fica salva e libera o "Buscar na API" (antes só valia depois do Salvar de Configurações).
- Correção: o Ano da aba Feriados virou um seletor compacto logo depois do título Nacionais, na mesma linha.
- Planilha enviada: ✅ depois do título da planilha e no combo de períodos, com a dica "enviado para <e-mail> em <data e hora>". Na seção "Enviar por e-mail" do modal Exportar, o botão "Só marcar como enviada" marca a planilha para o destinatário escolhido sem exportar (para quando o e-mail saiu por fora).
- Enviar ao exportar: no modal Exportar xlsx de um período encerrado, a seção "Enviar por e-mail" com o checkbox "Enviar para" (SMTP) ou "Abrir e-mail para" (programa de e-mail do computador) e o destinatário do cliente, o principal já escolhido. O e-mail vai do colaborador, com o xlsx anexo e o assunto e o corpo do modelo do cliente, imagens embutidas. Pelo programa de e-mail, o app abre um `.eml` pronto (apagado ao fechar o app) e o aviso traz "Marcar como enviada"; por SMTP, a planilha fica marcada como enviada. Falha no envio mantém o xlsx exportado e diz o motivo. Faltando algo (e-mail do colaborador, SMTP, destinatário ou modelo), o checkbox fica desabilitado com o motivo. Novos campos no modelo de e-mail: `{cliente}` e `{nome-destinatario}`.
- Modelos de e-mail, na aba Colaborador: lista com os clientes em chips e "Novo modelo", com nome, Assunto e Corpo num editor HTML (negrito, itálico, sublinhado, listas, cores, alinhamento, link e imagem por arquivo, Ctrl+V ou arrastar; PNG/JPG até 2 MB, outros formatos viram PNG), botões que inserem `{nome-colaborador}`, `{nome-arquivo}`, `{inicio}` e `{fim}` (com o formato de data do Modelo do nome, ex.: `{inicio:dd/mm/aaaa}`) no assunto ou no corpo, e prévia com os dados do cliente selecionado. Um modelo por cliente: amarrar um cliente de outro modelo o muda de modelo (o chip avisa de onde sai); excluir avisa quem fica sem modelo. Banco novo e atualização criam o modelo "Padrão" amarrado a todos os clientes; cliente novo entra no modelo do cliente copiado ou do selecionado. O HTML é limpo ao salvar (sem script, eventos, links ou imagens externas) e as imagens ficam guardadas à parte, para irem embutidas no e-mail.
- Como enviar, na aba Colaborador: "Cliente de e-mail do computador" (padrão, sem configurar nada) ou "Servidor SMTP" com servidor, porta, segurança (STARTTLS ou SSL/TLS, sem opção em texto puro), usuário (vazio = e-mail do colaborador) e senha guardada só no cofre de senhas do sistema, com Testar conexão (faz login sem enviar), Remover senha e ajuda sobre senha de app. O envio em si chega nos próximos cartões.
- Aba Colaborador em Configurações (a primeira): nome e e-mail de quem aponta as horas, valem para todos os clientes. O nome sai do Padrão da planilha (a prévia do cabeçalho continua mostrando-o) e, ao salvar, vai ao cabeçalho das planilhas em aberto de todos os clientes; as encerradas ficam como estão. O e-mail é opcional por enquanto: será o remetente do envio do timesheet. Na atualização do banco, o nome vem do padrão do cliente selecionado (ou do primeiro preenchido).
- Destinatários viraram aba de Configurações (sai o botão Destinatários do dashboard). Cada pessoa é cadastrada uma vez e amarrada a um ou mais clientes: o combo "Amarrar a um cliente" inclui, e cada cliente aparece como chip, com ★ para principal naquele cliente e ✕ para desamarrar. Quem fica sem cliente continua no cadastro. O aviso de principal passa a ser por cliente ("Sem destinatário principal: XYZ"). Na atualização do banco, o mesmo e-mail em clientes diferentes vira uma pessoa só, com o nome do cadastro mais antigo.
- Clientes (RF21): um timesheet por cliente. Combobox do cliente na barra da tabela e no estado sem planilha, com "Gerenciar clientes…" para incluir (copiando o padrão da planilha do cliente atual ou em branco), selecionar, renomear e excluir com confirmação que diz quantas planilhas vão junto. Padrão da planilha, período, planilhas, Projetos/Sistemas, destinatários, Jira (com o token no cofre) e tickets recentes são de cada cliente; Notificações e Sistema valem para todos. O cliente escolhido é lembrado ao reabrir.
- Configurações > Padrão da planilha: início do período (dia 1 a 28; 16 por padrão), com o período que ele gera. Trocar o dia faz uma planilha de transição mais curta, sem sobrepor as que existem.
- Atualização do banco sem perder dados: antes de migrar, cópia em `timesheet-antes-<migração>.db` ao lado do banco (ex.: `timesheet-antes-0003_clientes.db`); a migração confere as chaves estrangeiras e é desfeita se sumir alguma planilha ou lançamento. Os dados de quem já usa o app ficam no "Cliente 1", que pode ser renomeado em Gerenciar clientes.
- Banco de uma versão mais nova do Timesheet não abre (nada é alterado) e o app avisa numa janela, em vez de fechar sem dizer nada.
- Nome do xlsx exportado leva o cliente depois de `timesheet-` quando há mais de um cliente (RN08).
- Nome do arquivo por projeto: em Configurações > Padrão da planilha, cada cliente/projeto pode ter o próprio modelo do nome do xlsx, com campos (`{cliente}`, `{titulo}`, `{projeto}`, `{colaborador}`, `{perfil}`, `{computador}`, `{inicio}`, `{fim}`), formato de data (`{inicio:aaaamm}`) e de texto (`:slug`, `:maiusculas`, `:minusculas`, `:_`). Botões inserem os campos e a tela mostra o nome de exemplo ou o motivo de o modelo não valer. Vazio continua com o nome padrão.
- Excluir a única linha do dia limpa os campos e salva (o dia continua na planilha, sem lançamento), em vez de recusar com "limpe os campos em vez de excluir"; a confirmação diz "Limpar linha" e explica antes (RN25).
- Exportar xlsx abre um modal com "Exportar também as abas anteriores do ano": marcado, o arquivo leva as planilhas do cliente que terminam no mesmo ano, da mais recente para a mais antiga (a do período aberto primeiro, cada aba com o seu cabeçalho e logo), e o modal lista as abas que irão. A escolha fica gravada por cliente; o Exportar xlsx da bandeja usa a última escolha.
- Feriados e férias (aba Feriados em Configurações): feriados nacionais do ano calculados pelo app, sem internet (fixos, Sexta-feira Santa e os pontos facultativos Carnaval, Cinzas e Corpus Christi, marcados e sem preencher), com inclusão, edição e exclusão à mão (repete todo ano ou não); seção Férias com início, fim, observação e dias úteis (confirmação acima de 30 dias). Valem para todos os clientes.
- Preenchimento automático: os dias úteis livres das planilhas atuais e futuras de todos os clientes recebem Atividade "Feriado" ou "Férias" e a Tarefa com o motivo ou a observação, ao criar a planilha, ao importar, ao mudar feriados ou férias e pelo botão "Aplicar feriados e férias" (só em período atual ou futuro). Dia com lançamento seu não muda e aparece no aviso; linha preenchida pelo app e não editada é limpa quando o feriado ou as férias saem. Períodos passados ficam como estão.
- Lembrete não avisa em feriado cadastrado nem em férias, mesmo sem planilha (RN10).
- Localização do colaborador na aba Feriados: estado e município da lista do IBGE (5.571 municípios, embarcada no app, busca sem acento), sempre editáveis; "Detectar localização" tenta a localização do sistema (Windows e Linux) e, desligada ou negada, o IP, e só pré-preenche com a origem ("pelo sistema" ou "pelo IP, aproximado"). Coordenadas e IP não são gravados nem registrados.
- Feriados estaduais e municipais por cliente: seção "Estaduais e municipais · <cliente>" com a origem (localização do colaborador ou do cliente, com estado e município próprios) e "Incluir pontos facultativos". Feriado local pertence à cidade ou ao estado e vale nos clientes associados; ao incluir ou editar com mais de um cliente, a janela "Deseja replicar em:" marca os outros clientes (cliente com outro feriado local na data fica travado). Excluir tira só do cliente e diz em quais continua.
- Trocar a localização (do colaborador ou do cliente) mostra antes o que sai, o que entra e o que fica no ano escolhido, quais clientes mudam e quantos dias serão limpos e preenchidos; feriado manual que sai pode ser mantido. Cancelar não muda nada.
- Migrações de dados: a lista de estados e municípios vem numa migração versionada (`0000_municipios`), aplicada depois das do banco e sem cópia; migração de dados desconhecida não impede abrir. O build só consulta o IBGE se o arquivo faltar; `wails3 task feriados:municipios` gera uma atualização por pedido explícito.
- Feriados da feriadosapi com a chave do usuário: no topo da aba Feriados, URL fixa, Chave da API (guardada no cofre do sistema ao Salvar, nunca na tela nem no banco) com ajuda para obter a chave grátis, Testar conexão, Remover chave e a situação (Conectado, Chave inválida, Limite atingido, API sem resposta, Não configurado). O app busca sozinho, em segundo plano, só o ano e a cidade que faltam (ao abrir, criar planilha, salvar a chave ou trocar a cidade) e preenche os dias livres; "Buscar na API" na seção do cliente força a busca e diz quantos entraram e o que falhou (município do interior exige plano pago: cadastre à mão). Sem chave, o aviso diz o que falta.
- O app já vem com os feriados estaduais e das capitais do ano (migração de dados gerada no build só quando falta o ano, com a chave do build, que nunca vai para o binário).
- RN27: Clientes: padrão da planilha, período, planilhas, Projetos/Sistemas, destinatários e Jira por cliente; Notificações e Sistema para todos; lembrete, Inserir task e Exportar agem no cliente selecionado
- RN28: Período por cliente: dia de início de 1 a 28 (16 por padrão); a troca gera um período de transição sem sobrepor planilhas
- RN29: Migração do banco sem perder dados: cópia antes de migrar, chaves conferidas e desfeita se sumir planilha ou lançamento; banco mais novo não abre
- RN30: Modelo do nome do arquivo exportado por cliente (um cliente por projeto, cada um com a sua nomenclatura); vazio = RN08
- RN36: Exportação do ano: modal com a opção gravada por cliente; abas do cliente com fim no mesmo ano, da mais recente para a mais antiga; bandeja usa a opção gravada
- RN39: Feriados nacionais calculados no app para qualquer ano, offline: fixos, Sexta-feira Santa pela Páscoa e pontos facultativos (Carnaval, Cinzas, Corpus Christi) que não preenchem; 20/11 desde 2024; excluído num ano não volta naquele ano
- RN31: Localização do colaborador (UF e município do IBGE), uma por app, sempre editável; sem ela, clientes do colaborador ficam só com nacionais e locais manuais
- RN40: Detectar localização: sistema (Windows e Linux) e, se falhar, IP gratuito com HTTPS; só pré-preenche, com a origem; coordenadas e IP não gravados nem registrados
- RN41: Feriados locais por cliente: feriado da UF ou do município associado aos clientes; origem do colaborador ou do cliente; excluir tira só do cliente; facultativos por cliente
- RN33: Preenchimento automático completo: feriados nacionais, locais de referência e manuais e férias nos dias livres das planilhas atuais e futuras, reaplicado a cada mudança e quando a API traz feriados
- RN34: Build gera a migração de dados do ano (27 UFs e 27 capitais) só quando falta, continua o que o limite deixou de fora e nunca falha; a chave do build não vai para binário, pacotes nem migrações
- RN35: Busca na feriadosapi sob demanda e em segundo plano: só ano e escopo não carregados, de períodos atuais e futuros, uma tentativa por dia e escopo, limite de 5 s
- RN37: Chave da feriadosapi do app no cofre do sistema, com situação (Conectado, Chave inválida, Limite atingido, API sem resposta, Não configurado), Testar conexão e Remover
- RN38: Migrações de dados separadas das de esquema, aplicadas depois delas sem cópia, só em tabelas de referência; desconhecida não impede abrir
- RN42: Feriados só para o presente e o futuro: período passado não é preenchido, limpo nem buscado na API
- RN07: Destinatários N:N com clientes; principal por cliente
- RN43: Colaborador único do app na aba Colaborador (nome e e-mail); o nome vai às planilhas em aberto de todos os clientes; migração leva o nome do padrão do cliente selecionado (RN44)
- RN45: Campos do modelo de e-mail no assunto e no corpo, com os formatos de data do RN30; campo desconhecido recusado; valores escapados no corpo
- RN46: Um modelo de e-mail por cliente, o mesmo modelo para vários; Padrão criado na migração e cliente novo no modelo do copiado ou do selecionado
- RN47: Imagens do corpo PNG ou JPEG até 2 MB (outras convertidas), corpo até 10 MB, guardadas à parte para irem embutidas (cid:)
- RN48: Envio só de período encerrado, pelo modal do Exportar com o checkbox; a bandeja só exporta; um destinatário por envio
- RN50: Programa de e-mail do computador: .eml não enviado (X-Unsent) com HTML, imagens e o xlsx, aberto pelo programa padrão; marca só pelo Marcar como enviada
- RN49: Planilha enviada guarda quando e para quem; ✅ no título e no combobox; reenviar atualiza; editar mantém

## 1.23.24

- Configurações > Padrão da planilha (RF11): cabeçalho com pré-visualização e posição pela coluna inicial (RN06), logo PNG/JPG, jornada diária, rótulos do cabeçalho e das colunas, lista de Projetos/Sistemas; tudo validado no Go e gravado numa transação.
- Projetos/Sistemas também pela tela de edição do dia ("Editar lista"): incluir, renomear, ordenar e remover; lançamentos gravados mantêm o nome antigo.
- Logo do padrão: colar com Ctrl+V imagem copiada de qualquer origem (formatos fora de PNG/JPG viram PNG), cor de fundo da célula (amostras, campo `#RRGGBB` ou cor do canto da logo; o seletor nativo não abria no WebView2) e célula da pré-visualização no tamanho da logo.
- Ícone do app conforme o layout (quadrado navy com "T").
- Correção: combobox de períodos não sobrepõe mais o botão Nova planilha.
- e2e roda com o Timesheet do usuário aberto (ID de instância único próprio no teste).
- Destinatários (RF07, RF08): lista paginada, inserir, editar e excluir com confirmação; e-mail validado no Go (formato e repetido) com o erro no campo; aviso quando não há principal (RN07).
- Exportar xlsx (RF09): botão na barra da tabela grava o período selecionado no diálogo "Salvar como" do sistema (última pasta lembrada; Documentos na primeira vez), com aviso e "Mostrar na pasta". Uma aba, cabeçalho mesclado com logo e cor de fundo, fórmulas de Dia e Horas com o valor calculado no Go já em cache, formatação condicional, lista de Projetos/Sistemas e comentário como no padrão; arquivo aberto no Excel dá erro claro.
- Barra da tabela quebra linha em janela estreita (as ações não sobrepõem o título).
- Correção: xlsx exportado ganha a linha Total da planilha original (soma das Horas em `[h]:mm:ss`, fundo amarelo).
- Correção: Padrão salvo vale também para as planilhas em aberto (cabeçalho, logo, fundo e coluna inicial); antes, a planilha criada antes de configurar ficava sem cabeçalho na tela e no xlsx. Períodos encerrados mantêm o cabeçalho (RN05).
- Lembrete diário (RF13–RF15): Configurações > Notificações com modo Desligado, Ao entrar no Windows ou Horário e "Testar notificação"; toast "No que estamos trabalhando hoje?" com "Adiar 30 min"; clicar abre a tela de edição de hoje (cria a planilha do período se faltar). Iniciar com o Windows pelo autostart do Wails (`--segundo-plano`, janela minimizada até existir a bandeja).
- Bandeja e Configurações > Sistema (RF16, RF17): ícone na bandeja com Configurações de notificação, Inserir task, Exportar xlsx (último período fechado), Desativar bandeja e Sair; clique no ícone mostra a janela. Aba Sistema com Iniciar com o Windows (travado no modo "Ao entrar no Windows"), Mostrar ícone na bandeja e Minimizar para a bandeja, aplicados ao salvar. Pedidos da bandeja e do toast ficam guardados até a tela abrir.
- Sugestões do Jira (RF18–RF20): Configurações > Jira com Usar Jira, URL (só https, reduzida ao site), e-mail, token de API guardado no cofre de senhas do sistema (Gerenciador de Credenciais, Secret Service, Chaveiro), filtro JQL com Restaurar filtro padrão, Testar conexão e Remover token; situação do Jira (Conectado, Token inválido ou expirado, Sem acesso, Jira sem resposta, Não configurado); ajuda "Como criar o token do Jira" com link para a página da Atlassian. Campo Ticket da tela de edição sugere as tasks do Jira (em andamento primeiro) e os tickets recentes; escolher preenche Atividade e Projeto/Sistema. Só leitura (GET), consulta em segundo plano com limite de 5 s e última consulta guardada.
- Importar xlsx (RF12): botão no estado sem planilha e na barra da tabela abre um `.xlsx` de timesheet já usado (layout novo, com coluna de ajuste, e antigo, sem ela) e mostra, antes de gravar, as abas que entram, as que ficam de fora e por quê, e as linhas descartadas ou ajustadas; períodos já existentes só são substituídos se marcados. Dias do período sem linha entram vazios, a lista de Projetos/Sistemas ganha os nomes da validação da aba e o padrão vazio recebe cabeçalho e logo da aba mais recente. Tudo numa transação.
- Importar xlsx em período que já existe faz merge por dia: dias iguais não mudam, dia vazio no app recebe o xlsx, dia vazio no xlsx fica como está e só os dias preenchidos e diferentes nos dois lados aparecem para escolher App ou xlsx (padrão: App; "Usar xlsx em todos" e "Manter app em todos"). Sai a opção de substituir o período inteiro.
- Validação no Linux (WSL, Debian 13): bandeja (StatusNotifierItem e menu dbusmenu), toast com "Adiar 30 min" e clique, Iniciar com o sistema (`~/.config/autostart`, `--segundo-plano`) e token no Secret Service. Correções: textos de Configurações citam o sistema em que o app roda (Windows, macOS ou Linux) em vez de sempre "Windows"; bandeja do Linux publica o nome Timesheet (era "Wails"); `.desktop` dos pacotes sem a linha só com espaço que o `desktop-file-validate` recusava.
- Qualidade: ESLint (angular-eslint, com regras de acessibilidade dos templates) e Prettier no frontend e no e2e, `gofmt` no Go; os dois pipelines passam a falhar com lint ou formatação fora do padrão. Código do frontend e do e2e formatado pelo `.prettierrc`.
- Instalador do Windows (`timesheet-VERSAO-windows-amd64-setup.exe`, NSIS) na release: por usuário e sem administrador, em português, atalhos no menu Iniciar e na área de trabalho, desinstalação em Configurações > Aplicativos. Instalar ou desinstalar com o Timesheet daquela pasta aberto pede para fechar; desinstalar mantém os dados, tira o "Iniciar com o Windows" só se ele apontar para a pasta instalada e não apaga outros arquivos da pasta.
- RN08: Nome do arquivo exportado: timesheet-<aaaa>-<mm-dd>-ate-<mm-dd>-<colaborador>-<computador>.xlsx
- RN10: Lembrete diário: no máximo um por dia (fora adiamentos), não aparece em sábado, domingo nem em dia com ausência; aparece mesmo com o dia lançado
- RN11: Modo Ao entrar no Windows: liga e trava Iniciar com o Windows; lembrete na primeira verificação do dia após o logon
- RN12: Modo Horário: lembrete no horário com o app aberto; perdido aparece na próxima abertura do mesmo dia; tela avisa que depende do app aberto
- RN14: Clique no lembrete: cria a planilha do período se faltar e abre a tela de hoje; dia com ticket abre a última linha com aviso para usar Dividir dia
- RN13: Janela: com Minimizar para a bandeja, minimizar e o X só escondem a janela e deixam o ícone; desligado, o X encerra; Sair da bandeja sempre encerra
- RN15: Iniciar com o Windows na aba Sistema (registro do usuário pelo Wails, --segundo-plano): abre só no ícone com bandeja, ou minimizado sem ela; desligar remove o registro
- RN16: Desativar bandeja mostra a janela antes de tirar o ícone e desliga Minimizar para a bandeja; religar só em Configurações > Sistema
- RN17: Tasks sugeridas pelo JQL editável (30 dias), em andamento primeiro
- RN18: Projeto/Sistema sugerido pelo termo do resumo ou último usado com o ticket
- RN19: Atividade sugerida = resumo do Jira, editável
- RN20: Jira só leitura; token no cofre de senhas do sistema, nunca na tela ou no log
- RN21: Jira nunca trava o app: consulta em segundo plano, limite 5 s, última consulta guardada
- RN22: Situação do Jira/token, clicável quando token inválido ou não configurado
- RN23: URL do Jira só https, normalizada para o site
- RN24: Ajuda para criar o token com link direto para a página da Atlassian
- RN09: Importação: linha com data fora do período da aba (ou sem data) fica de fora e é listada; período já existente só é substituído se o usuário marcar; aba repetida no arquivo fica de fora
- RN26: Importação em período existente: merge por dia, com escolha só nos dias preenchidos e diferentes nos dois lados

## 1.5.6

- Código aberto sob GPL-3.0 no GitHub (`github.com/elias-chacon/timesheet`), mantido também no GitLab: módulo Go e identificador do app neutros, banco novo sem listas de cliente (Projetos/Sistemas vazio, URL do Jira em branco), branch `main`.
- GitHub Actions: CI (Go, Angular, e2e no Windows, badges de cobertura) e Release por tag com os mesmos pacotes do GitLab; `tools/pipeline` e o runner do GitLab descobrem o servidor pelo remote (`GITLAB_TOKEN`, `GITLAB_URL`).
- `tools/pipeline`: confere o pipeline de um commit pela API v3 do GitLab e mostra o fim do log dos jobs com falha.
- Domínio: período 16→15 e nova planilha (RN01, RF02), horas da linha com divisão do dia e ajuste (RN02, RN03), ausências com grafia canônica (RN04).
- Persistência SQLite: esquema inicial (planilhas, lançamentos, destinatários, projetos/sistemas, padrão com logo, preferências, cache do Jira) e repositórios.
- Dashboard: cabeçalho com indicadores (horas lançadas, dias úteis com lançamento, pendências) e faixa de dias; tabela paginada com edição inline de Projeto/Sistema, Ticket e Atividade; combobox de períodos; Nova planilha (RF01, RF02, RF04, RF05).
- Build exige Node 22 (o npm do Node 14 rebaixava o `package-lock.json`).
- Testes e2e: Playwright conectado por CDP ao executável real, banco temporário por teste, cenários do dashboard e da tela detalhada (`wails3 task e2e`, só Windows).
- Tela detalhada da linha por duplo clique ou Enter (RF06): todos os campos, horas calculadas com o motivo, Dividir dia e Excluir linha com confirmação.
- RN02: Horas da linha (divisão do dia e ajuste) exibidas no dashboard e recalculadas ao salvar
- RN04: Ausências gravadas com grafia canônica e mostradas como chip no dashboard
- RN05: Cabeçalho e logo do padrão copiados na Nova planilha e mostrados no dashboard
- RN03: Ajuste de horas validado na tela detalhada, com o cálculo e o motivo vindos do Go
- RN25: Exclusão de linha recusada quando é a única do dia, com o motivo na tela detalhada

## 1.0.1

- Versão automática no build: `tools/version` incrementa BUILD em `.version` e sincroniza as propriedades do executável.
- Pipeline do GitLab (CE 8.13): testes e pacotes Windows, Linux (.deb, .rpm, .tar.gz) e macOS como artefatos; notas na tag.

## 1.0.0

- Esqueleto do projeto: Wails v3.1.0 (Go 1.26) + Angular 22, janela única, instância única e versão exibida na tela.
