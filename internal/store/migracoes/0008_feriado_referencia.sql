-- Feriados de referência da feriadosapi (RN34, RN35, RN38): estaduais e
-- municipais (com os pontos facultativos) por ano, vindos das migrações de
-- dados do build ou da busca no app. O usuário nunca vê esta tabela: o app
-- copia para feriado (origem referencia) o que uma localização em uso precisa.
CREATE TABLE feriado_referencia (
    id_api      TEXT    PRIMARY KEY,
    data        TEXT    NOT NULL,
    nome        TEXT    NOT NULL CHECK (length(nome) >= 1),
    abrangencia TEXT    NOT NULL CHECK (abrangencia IN ('estadual', 'municipal')),
    facultativo INTEGER NOT NULL DEFAULT 0 CHECK (facultativo IN (0, 1)),
    uf          TEXT    NOT NULL REFERENCES estado (uf),
    ibge        INTEGER REFERENCES municipio (ibge),
    CHECK ((abrangencia = 'municipal') = (ibge IS NOT NULL))
);
CREATE INDEX feriado_referencia_lugar ON feriado_referencia (uf, ibge, data);

-- Uma cópia por feriado da API, mesmo editada (vira manual e guarda o id_api):
-- a carga seguinte não duplica nem traz de volta o que o usuário mudou (RN32).
CREATE UNIQUE INDEX feriado_id_api ON feriado (id_api) WHERE id_api IS NOT NULL;
