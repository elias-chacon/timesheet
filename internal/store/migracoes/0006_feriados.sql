-- Feriados, férias e preenchimento automático (RN32, RN33, RN39).
-- Feriado nacional vale para todos os clientes; estadual e municipal pertencem
-- a uma localização (uf; ibge se municipal) e chegam ao cliente por associação
-- (cartão seguinte). Repetição na mesma data é validada no domínio (RN32).
CREATE TABLE feriado (
    id          INTEGER PRIMARY KEY,
    data        TEXT    NOT NULL,
    motivo      TEXT    NOT NULL CHECK (length(motivo) BETWEEN 1 AND 100),
    abrangencia TEXT    NOT NULL CHECK (abrangencia IN ('nacional', 'estadual', 'municipal')),
    repete      INTEGER NOT NULL DEFAULT 0 CHECK (repete IN (0, 1)),
    origem      TEXT    NOT NULL CHECK (origem IN ('manual', 'calculado', 'referencia')),
    facultativo INTEGER NOT NULL DEFAULT 0 CHECK (facultativo IN (0, 1)),
    uf          TEXT,
    ibge        INTEGER,
    excluido    INTEGER NOT NULL DEFAULT 0 CHECK (excluido IN (0, 1)),
    id_api      TEXT
);
CREATE INDEX feriado_data ON feriado (data);

-- Férias da pessoa (RN27): valem para todos os clientes.
CREATE TABLE ferias (
    id         INTEGER PRIMARY KEY,
    inicio     TEXT NOT NULL,
    fim        TEXT NOT NULL CHECK (fim >= inicio),
    observacao TEXT NOT NULL DEFAULT ''
);

-- Anos e escopos já carregados (nacional calculado pelo app; uf:XX e ibge:N da
-- API no cartão da feriadosapi): carregar de novo não traz de volta o excluído.
CREATE TABLE feriado_carga (
    ano    INTEGER NOT NULL,
    escopo TEXT    NOT NULL,
    origem TEXT    NOT NULL,
    em     TEXT    NOT NULL,
    PRIMARY KEY (ano, escopo)
);

-- Linha preenchida automaticamente (RN33); zera quando o usuário edita.
ALTER TABLE lancamento ADD COLUMN preenchido_feriado_id INTEGER REFERENCES feriado (id) ON DELETE SET NULL;
ALTER TABLE lancamento ADD COLUMN preenchido_ferias_id INTEGER REFERENCES ferias (id) ON DELETE SET NULL;
