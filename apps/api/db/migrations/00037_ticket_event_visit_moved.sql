-- PROVISÓRIO (docs/adr/0044): o histórico do chamado diz quando a visita mudou de data ou período, para o portal avisar
-- o cliente. Trocar o técnico ou o serviço também é "work_order_updated", mas é assunto da equipe: sem a marca, o aviso
-- revelaria ao cliente uma mudança interna.

-- +goose Up
ALTER TABLE ticket_events ADD COLUMN visit_moved boolean NOT NULL DEFAULT false;
ALTER TABLE ticket_events ADD CONSTRAINT ticket_events_visit_moved_ck CHECK (NOT visit_moved
  OR kind IN ('work_order_updated', 'work_order_status_changed'));

-- +goose Down
ALTER TABLE ticket_events DROP CONSTRAINT ticket_events_visit_moved_ck;
ALTER TABLE ticket_events DROP COLUMN visit_moved;
