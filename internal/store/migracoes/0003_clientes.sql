-- timesheet:sem-chaves-estrangeiras
-- Clientes (RF21, RN27, RN29). Padrão, planilhas, Projetos/Sistemas,
-- destinatários e Jira passam a ser de um cliente; os dados de antes viram o
-- cliente 1. O SQLite não troca UNIQUE nem chave primária sem recriar a
-- tabela, então as tabelas são recriadas e copiadas com os mesmos IDs.
--
-- A marca da primeira linha faz o executor desligar as chaves estrangeiras
-- fora da transação: com elas ligadas, DROP TABLE planilha apagaria todos os
-- lançamentos (ON DELETE CASCADE). O executor confere foreign_key_check e
-- desfaz tudo se planilhas ou lançamentos diminuírem.

CREATE TABLE cliente (
    id   INTEGER PRIMARY KEY,
    nome TEXT    NOT NULL UNIQUE COLLATE NOCASE CHECK (trim(nome) <> '' AND length(nome) <= 60)
);
INSERT INTO cliente (id, nome)
SELECT 1, CASE WHEN trim(projeto) <> '' THEN substr(trim(projeto), 1, 60) ELSE 'Cliente 1' END
FROM padrao WHERE id = 1;
INSERT OR IGNORE INTO cliente (id, nome) VALUES (1, 'Cliente 1');

-- Padrão: uma linha por cliente, com o dia de início do período (RN28).
CREATE TABLE padrao_nova (
    cliente_id     INTEGER PRIMARY KEY REFERENCES cliente (id) ON DELETE CASCADE,
    logo_id        INTEGER REFERENCES logo (id),
    titulo         TEXT    NOT NULL,
    colaborador    TEXT    NOT NULL DEFAULT '',
    projeto        TEXT    NOT NULL DEFAULT '',
    perfil         TEXT    NOT NULL DEFAULT '',
    coluna_inicial TEXT    NOT NULL DEFAULT 'B' CHECK (length(coluna_inicial) = 1 AND coluna_inicial BETWEEN 'A' AND 'Z'),
    rotulos        TEXT    NOT NULL DEFAULT '{}',
    jornada_min    INTEGER NOT NULL DEFAULT 480 CHECK (jornada_min > 0),
    dir_exportacao TEXT    NOT NULL DEFAULT '',
    logo_fundo     TEXT    NOT NULL DEFAULT '',
    dia_inicio     INTEGER NOT NULL DEFAULT 16 CHECK (dia_inicio BETWEEN 1 AND 28)
);
INSERT INTO padrao_nova (cliente_id, logo_id, titulo, colaborador, projeto, perfil, coluna_inicial, rotulos,
    jornada_min, dir_exportacao, logo_fundo)
SELECT 1, logo_id, titulo, colaborador, projeto, perfil, coluna_inicial, rotulos, jornada_min, dir_exportacao, logo_fundo
FROM padrao WHERE id = 1;
INSERT OR IGNORE INTO padrao_nova (cliente_id, titulo) VALUES (1, 'Timesheet');
DROP TABLE padrao;
ALTER TABLE padrao_nova RENAME TO padrao;

-- Planilhas: o mesmo período pode existir em clientes diferentes.
CREATE TABLE planilha_nova (
    id              INTEGER PRIMARY KEY,
    cliente_id      INTEGER NOT NULL REFERENCES cliente (id) ON DELETE CASCADE,
    inicio          TEXT    NOT NULL,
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
    logo_fundo      TEXT    NOT NULL DEFAULT '',
    UNIQUE (cliente_id, inicio),
    CHECK (fim > inicio)
);
INSERT INTO planilha_nova (id, cliente_id, inicio, fim, titulo, cab_titulo, cab_colaborador, cab_projeto,
    cab_perfil, coluna_inicial, logo_id, origem, criada_em, logo_fundo)
SELECT id, 1, inicio, fim, titulo, cab_titulo, cab_colaborador, cab_projeto, cab_perfil, coluna_inicial,
    logo_id, origem, criada_em, logo_fundo
FROM planilha;
DROP TABLE planilha;
ALTER TABLE planilha_nova RENAME TO planilha;

CREATE TABLE destinatario_nova (
    id         INTEGER PRIMARY KEY,
    cliente_id INTEGER NOT NULL REFERENCES cliente (id) ON DELETE CASCADE,
    nome       TEXT    NOT NULL CHECK (trim(nome) <> ''),
    email      TEXT    NOT NULL COLLATE NOCASE CHECK (trim(email) <> ''),
    principal  INTEGER NOT NULL DEFAULT 0 CHECK (principal IN (0, 1)),
    UNIQUE (cliente_id, email)
);
INSERT INTO destinatario_nova (id, cliente_id, nome, email, principal)
SELECT id, 1, nome, email, principal FROM destinatario;
DROP TABLE destinatario;
ALTER TABLE destinatario_nova RENAME TO destinatario;

CREATE TABLE projeto_sistema_nova (
    id         INTEGER PRIMARY KEY,
    cliente_id INTEGER NOT NULL REFERENCES cliente (id) ON DELETE CASCADE,
    nome       TEXT    NOT NULL CHECK (trim(nome) <> ''),
    ordem      INTEGER NOT NULL,
    UNIQUE (cliente_id, nome)
);
INSERT INTO projeto_sistema_nova (id, cliente_id, nome, ordem)
SELECT id, 1, nome, ordem FROM projeto_sistema;
DROP TABLE projeto_sistema;
ALTER TABLE projeto_sistema_nova RENAME TO projeto_sistema;

-- Jira por cliente; o token continua no mesmo lugar do cofre para o cliente 1.
CREATE TABLE jira_config (
    cliente_id INTEGER PRIMARY KEY REFERENCES cliente (id) ON DELETE CASCADE,
    ativo      INTEGER NOT NULL DEFAULT 0 CHECK (ativo IN (0, 1)),
    url        TEXT    NOT NULL DEFAULT '',
    email      TEXT    NOT NULL DEFAULT '',
    jql        TEXT    NOT NULL DEFAULT 'assignee = currentUser() AND updated >= -30d ORDER BY updated DESC'
);
INSERT INTO jira_config (cliente_id, ativo, url, email, jql)
SELECT 1, jira_ativo, jira_url, jira_email, jira_jql FROM preferencia WHERE id = 1;
INSERT OR IGNORE INTO jira_config (cliente_id) VALUES (1);

CREATE TABLE jira_tarefa_cache_nova (
    cliente_id    INTEGER NOT NULL REFERENCES cliente (id) ON DELETE CASCADE,
    chave         TEXT NOT NULL,
    resumo        TEXT NOT NULL,
    situacao      TEXT NOT NULL,
    categoria     TEXT NOT NULL CHECK (categoria IN ('indeterminate', 'new', 'done')),
    tipo          TEXT NOT NULL,
    atualizado_em TEXT NOT NULL,
    consultado_em TEXT NOT NULL,
    PRIMARY KEY (cliente_id, chave)
);
INSERT INTO jira_tarefa_cache_nova (cliente_id, chave, resumo, situacao, categoria, tipo, atualizado_em, consultado_em)
SELECT 1, chave, resumo, situacao, categoria, tipo, atualizado_em, consultado_em FROM jira_tarefa_cache;
DROP TABLE jira_tarefa_cache;
ALTER TABLE jira_tarefa_cache_nova RENAME TO jira_tarefa_cache;

-- Preferências ficam do app (lembrete, sistema) e lembram o último cliente.
ALTER TABLE preferencia DROP COLUMN jira_ativo;
ALTER TABLE preferencia DROP COLUMN jira_url;
ALTER TABLE preferencia DROP COLUMN jira_email;
ALTER TABLE preferencia DROP COLUMN jira_jql;
ALTER TABLE preferencia ADD COLUMN cliente_ativo INTEGER NOT NULL DEFAULT 1;
