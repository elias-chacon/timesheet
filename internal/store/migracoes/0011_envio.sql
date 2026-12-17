-- Como enviar (RF34, RN50): cliente de e-mail do computador por padrão, que
-- não precisa configurar nada; SMTP sempre cifrado (RNF15). A senha fica no
-- cofre do sistema, nunca aqui.
ALTER TABLE colaborador ADD COLUMN envio_modo TEXT NOT NULL DEFAULT 'cliente'
    CHECK (envio_modo IN ('cliente', 'smtp'));
ALTER TABLE colaborador ADD COLUMN smtp_servidor TEXT NOT NULL DEFAULT '';
ALTER TABLE colaborador ADD COLUMN smtp_porta INTEGER NOT NULL DEFAULT 587
    CHECK (smtp_porta BETWEEN 1 AND 65535);
ALTER TABLE colaborador ADD COLUMN smtp_seguranca TEXT NOT NULL DEFAULT 'starttls'
    CHECK (smtp_seguranca IN ('starttls', 'tls'));
ALTER TABLE colaborador ADD COLUMN smtp_usuario TEXT NOT NULL DEFAULT '';
