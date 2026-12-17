-- Notificações internas (RNF17): quanto tempo o toast do app fica na tela.
ALTER TABLE preferencia ADD COLUMN toast_segundos INTEGER NOT NULL DEFAULT 2 CHECK (toast_segundos BETWEEN 1 AND 30);
