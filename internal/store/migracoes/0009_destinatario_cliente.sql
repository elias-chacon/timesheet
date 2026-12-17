-- Destinatários N:N com clientes (RF07, RF08, RN07; DT-24). A pessoa é uma só
-- no app (e-mail único) e se amarra a um ou mais clientes; Principal passa a
-- ser do vínculo: a mesma pessoa pode ser principal num cliente e cópia em
-- outro. Quem fica sem cliente continua cadastrado.
--
-- E-mails repetidos entre clientes viram uma pessoa só, com o id e o nome do
-- registro mais antigo (menor id); cada linha de antes vira um vínculo com o
-- seu principal.

CREATE TABLE destinatario_vinculo_tmp AS
SELECT (SELECT min(o.id) FROM destinatario o WHERE o.email = d.email) AS destinatario_id,
       d.cliente_id, d.principal
FROM destinatario d;

CREATE TABLE destinatario_nova (
    id    INTEGER PRIMARY KEY,
    nome  TEXT    NOT NULL CHECK (trim(nome) <> ''),
    email TEXT    NOT NULL UNIQUE COLLATE NOCASE CHECK (trim(email) <> '')
);
INSERT INTO destinatario_nova (id, nome, email)
SELECT id, nome, email FROM destinatario d
WHERE id = (SELECT min(o.id) FROM destinatario o WHERE o.email = d.email);
DROP TABLE destinatario;
ALTER TABLE destinatario_nova RENAME TO destinatario;

CREATE TABLE destinatario_cliente (
    destinatario_id INTEGER NOT NULL REFERENCES destinatario (id) ON DELETE CASCADE,
    cliente_id      INTEGER NOT NULL REFERENCES cliente (id) ON DELETE CASCADE,
    principal       INTEGER NOT NULL DEFAULT 0 CHECK (principal IN (0, 1)),
    PRIMARY KEY (destinatario_id, cliente_id)
);
CREATE INDEX destinatario_cliente_cliente ON destinatario_cliente (cliente_id);
INSERT INTO destinatario_cliente (destinatario_id, cliente_id, principal)
SELECT destinatario_id, cliente_id, max(principal) FROM destinatario_vinculo_tmp
GROUP BY destinatario_id, cliente_id;
DROP TABLE destinatario_vinculo_tmp;
