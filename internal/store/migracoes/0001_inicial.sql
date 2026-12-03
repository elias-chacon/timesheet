-- Esquema inicial (Especificação §5). Datas como texto AAAA-MM-DD; horas não são
-- gravadas (calculadas no domínio, DT-05); token do Jira nunca fica aqui (RN20).

CREATE TABLE logo (
    id       INTEGER PRIMARY KEY,
    conteudo BLOB    NOT NULL,
    mime     TEXT    NOT NULL,
    hash     TEXT    NOT NULL UNIQUE
);

CREATE TABLE padrao (
    id             INTEGER PRIMARY KEY CHECK (id = 1),
    logo_id        INTEGER REFERENCES logo (id),
    titulo         TEXT    NOT NULL,
    colaborador    TEXT    NOT NULL DEFAULT '',
    projeto        TEXT    NOT NULL DEFAULT '',
    perfil         TEXT    NOT NULL DEFAULT '',
    coluna_inicial TEXT    NOT NULL DEFAULT 'B' CHECK (length(coluna_inicial) = 1 AND coluna_inicial BETWEEN 'A' AND 'Z'),
    rotulos        TEXT    NOT NULL DEFAULT '{}',
    jornada_min    INTEGER NOT NULL DEFAULT 480 CHECK (jornada_min > 0),
    dir_exportacao TEXT    NOT NULL DEFAULT ''
);
INSERT INTO padrao (id, titulo) VALUES (1, 'Timesheet');

CREATE TABLE planilha (
    id              INTEGER PRIMARY KEY,
    inicio          TEXT    NOT NULL UNIQUE,
    fim             TEXT    NOT NULL,
    titulo          TEXT    NOT NULL,
    cab_titulo      TEXT    NOT NULL,
    cab_colaborador TEXT    NOT NULL,
    cab_projeto     TEXT    NOT NULL,
    cab_perfil      TEXT    NOT NULL,
    coluna_inicial  TEXT    NOT NULL,
    logo_id         INTEGER REFERENCES logo (id),
    origem          TEXT    NOT NULL CHECK (origem IN ('app', 'importada')),
    criada_em       TEXT    NOT NULL,
    CHECK (fim > inicio)
);

CREATE TABLE lancamento (
    id              INTEGER PRIMARY KEY,
    planilha_id     INTEGER NOT NULL REFERENCES planilha (id) ON DELETE CASCADE,
    data            TEXT    NOT NULL,
    ordem           INTEGER NOT NULL CHECK (ordem >= 1),
    ajuste          TEXT    NOT NULL DEFAULT '',
    projeto_sistema TEXT    NOT NULL DEFAULT '',
    ticket          TEXT    NOT NULL DEFAULT '' CHECK (length(ticket) <= 50),
    elemento_pep    TEXT    NOT NULL DEFAULT '',
    atividade       TEXT    NOT NULL DEFAULT '',
    tarefa          TEXT    NOT NULL DEFAULT '' CHECK (length(tarefa) <= 2000),
    UNIQUE (planilha_id, data, ordem)
);

CREATE TABLE destinatario (
    id        INTEGER PRIMARY KEY,
    nome      TEXT    NOT NULL CHECK (trim(nome) <> ''),
    email     TEXT    NOT NULL UNIQUE COLLATE NOCASE CHECK (trim(email) <> ''),
    principal INTEGER NOT NULL DEFAULT 0 CHECK (principal IN (0, 1))
);

CREATE TABLE projeto_sistema (
    id    INTEGER PRIMARY KEY,
    nome  TEXT    NOT NULL UNIQUE CHECK (trim(nome) <> ''),
    ordem INTEGER NOT NULL
);
-- Sem semente: a lista vem do cadastro de Projetos/Sistemas ou da importação do padrão.

CREATE TABLE preferencia (
    id                     INTEGER PRIMARY KEY CHECK (id = 1),
    lembrete_modo          TEXT    NOT NULL DEFAULT 'desligado' CHECK (lembrete_modo IN ('desligado', 'logon', 'horario')),
    lembrete_horario       TEXT    NOT NULL DEFAULT '',
    lembrete_adiar_min     INTEGER NOT NULL DEFAULT 30 CHECK (lembrete_adiar_min > 0),
    ultimo_lembrete_em     TEXT    NOT NULL DEFAULT '',
    iniciar_com_sistema    INTEGER NOT NULL DEFAULT 0 CHECK (iniciar_com_sistema IN (0, 1)),
    mostrar_bandeja        INTEGER NOT NULL DEFAULT 1 CHECK (mostrar_bandeja IN (0, 1)),
    minimizar_para_bandeja INTEGER NOT NULL DEFAULT 1 CHECK (minimizar_para_bandeja IN (0, 1)),
    jira_ativo             INTEGER NOT NULL DEFAULT 0 CHECK (jira_ativo IN (0, 1)),
    jira_url               TEXT    NOT NULL DEFAULT '',
    jira_email             TEXT    NOT NULL DEFAULT '',
    jira_jql               TEXT    NOT NULL DEFAULT 'assignee = currentUser() AND updated >= -30d ORDER BY updated DESC'
);
INSERT INTO preferencia (id) VALUES (1);

CREATE TABLE jira_tarefa_cache (
    chave         TEXT PRIMARY KEY,
    resumo        TEXT NOT NULL,
    situacao      TEXT NOT NULL,
    categoria     TEXT NOT NULL CHECK (categoria IN ('indeterminate', 'new', 'done')),
    tipo          TEXT NOT NULL,
    atualizado_em TEXT NOT NULL,
    consultado_em TEXT NOT NULL
);
