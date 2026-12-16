-- timesheet:sem-chaves-estrangeiras
-- Localização e feriados locais por cliente (RN31, RN38, RN41).

-- Referência do IBGE; preenchida pela migração de dados 0000_municipios.
CREATE TABLE estado (
    uf   TEXT PRIMARY KEY CHECK (length(uf) = 2),
    nome TEXT NOT NULL
);
CREATE TABLE municipio (
    ibge       INTEGER PRIMARY KEY,
    nome       TEXT NOT NULL,
    nome_busca TEXT NOT NULL,
    uf         TEXT NOT NULL REFERENCES estado (uf)
);
CREATE INDEX municipio_uf_busca ON municipio (uf, nome_busca);

-- Localização do colaborador: da pessoa, uma por app (RN31).
CREATE TABLE localizacao (
    id   INTEGER PRIMARY KEY CHECK (id = 1),
    ibge INTEGER NOT NULL REFERENCES municipio (ibge)
);

-- De onde vêm os feriados locais de cada cliente e os pontos facultativos (RN41, P30).
ALTER TABLE padrao ADD COLUMN feriados_locais TEXT NOT NULL DEFAULT 'colaborador'
    CHECK (feriados_locais IN ('colaborador', 'cliente'));
ALTER TABLE padrao ADD COLUMN ibge_cliente INTEGER REFERENCES municipio (ibge);
ALTER TABLE padrao ADD COLUMN incluir_facultativos INTEGER NOT NULL DEFAULT 0
    CHECK (incluir_facultativos IN (0, 1));

-- feriado ganha as chaves para estado e município (recriada; as linhas e as
-- marcas dos lançamentos ficam: o ID não muda e a FK de lancamento segue o nome).
CREATE TABLE feriado_novo (
    id          INTEGER PRIMARY KEY,
    data        TEXT    NOT NULL,
    motivo      TEXT    NOT NULL CHECK (length(motivo) BETWEEN 1 AND 100),
    abrangencia TEXT    NOT NULL CHECK (abrangencia IN ('nacional', 'estadual', 'municipal')),
    repete      INTEGER NOT NULL DEFAULT 0 CHECK (repete IN (0, 1)),
    origem      TEXT    NOT NULL CHECK (origem IN ('manual', 'calculado', 'referencia')),
    facultativo INTEGER NOT NULL DEFAULT 0 CHECK (facultativo IN (0, 1)),
    uf          TEXT REFERENCES estado (uf),
    ibge        INTEGER REFERENCES municipio (ibge),
    excluido    INTEGER NOT NULL DEFAULT 0 CHECK (excluido IN (0, 1)),
    id_api      TEXT,
    CHECK ((abrangencia = 'nacional') = (uf IS NULL)),
    CHECK ((abrangencia = 'municipal') = (ibge IS NOT NULL))
);
INSERT INTO feriado_novo SELECT id, data, motivo, abrangencia, repete, origem, facultativo, uf, ibge, excluido, id_api
    FROM feriado;
DROP TABLE feriado;
ALTER TABLE feriado_novo RENAME TO feriado;
CREATE INDEX feriado_data ON feriado (data);

-- Cliente tem os feriados locais por associação (RN41); excluído no cliente
-- fica marcado para a carga de referência não religar.
CREATE TABLE feriado_cliente (
    feriado_id INTEGER NOT NULL REFERENCES feriado (id) ON DELETE CASCADE,
    cliente_id INTEGER NOT NULL REFERENCES cliente (id) ON DELETE CASCADE,
    excluido   INTEGER NOT NULL DEFAULT 0 CHECK (excluido IN (0, 1)),
    PRIMARY KEY (feriado_id, cliente_id)
);
CREATE INDEX feriado_cliente_cliente ON feriado_cliente (cliente_id);
