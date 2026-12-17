-- Modelos de e-mail (RF35, RN45–RN47): um modelo por cliente, o mesmo modelo
-- serve vários. Imagens do corpo à parte, citadas no HTML por "cid:imgN".
CREATE TABLE modelo_email (
    id      INTEGER PRIMARY KEY,
    nome    TEXT NOT NULL UNIQUE COLLATE NOCASE CHECK (trim(nome) <> ''),
    assunto TEXT NOT NULL CHECK (trim(assunto) <> ''),
    corpo   TEXT NOT NULL
);

CREATE TABLE cliente_modelo (
    cliente_id INTEGER PRIMARY KEY REFERENCES cliente (id) ON DELETE CASCADE,
    modelo_id  INTEGER NOT NULL REFERENCES modelo_email (id) ON DELETE CASCADE
);
CREATE INDEX cliente_modelo_modelo ON cliente_modelo (modelo_id);

CREATE TABLE modelo_imagem (
    modelo_id INTEGER NOT NULL REFERENCES modelo_email (id) ON DELETE CASCADE,
    cid       TEXT    NOT NULL,
    conteudo  BLOB    NOT NULL,
    mime      TEXT    NOT NULL CHECK (mime IN ('image/png', 'image/jpeg')),
    PRIMARY KEY (modelo_id, cid)
);

-- Modelo Padrão amarrado a todos os clientes (RN46).
INSERT INTO modelo_email (id, nome, assunto, corpo) VALUES (1, 'Padrão', 'Timesheet {inicio} a {fim}',
    '<p>Olá,</p><p>Segue o timesheet <strong>{nome-arquivo}</strong>, de {inicio} a {fim}.</p><p>Atenciosamente,<br>{nome-colaborador}</p>');
INSERT INTO cliente_modelo (cliente_id, modelo_id) SELECT id, 1 FROM cliente;
