-- Colaborador da pessoa, um por app (RF33, RN43, RN44): nome e e-mail
-- (remetente do envio). O nome sai do padrão de cada cliente; fica o do
-- cliente selecionado ou, vazio, o primeiro preenchido. Planilhas já criadas
-- guardam o nome no próprio cabeçalho e não mudam.

CREATE TABLE colaborador (
    id    INTEGER PRIMARY KEY CHECK (id = 1),
    nome  TEXT    NOT NULL DEFAULT '',
    email TEXT    NOT NULL DEFAULT ''
);
INSERT INTO colaborador (id, nome) VALUES (1, coalesce(
    (SELECT trim(p.colaborador) FROM padrao p JOIN preferencia pr ON pr.cliente_ativo = p.cliente_id
     WHERE trim(p.colaborador) <> ''),
    (SELECT trim(colaborador) FROM padrao WHERE trim(colaborador) <> '' ORDER BY cliente_id LIMIT 1),
    ''));

ALTER TABLE padrao DROP COLUMN colaborador;
