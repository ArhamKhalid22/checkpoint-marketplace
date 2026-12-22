ALTER TABLE tickets ADD COLUMN escalated bigint;
CREATE TABLE case_events(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 ticket text NOT NULL REFERENCES tickets(id), state text NOT NULL, created bigint NOT NULL
);
CREATE INDEX case_timeline ON case_events(ticket,id);
INSERT INTO case_events(ticket,state,created) SELECT id,status,updated FROM tickets;
CREATE FUNCTION record_case_event() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' OR OLD.status IS DISTINCT FROM NEW.status THEN
  INSERT INTO case_events(ticket,state,created) VALUES(NEW.id,NEW.status,NEW.updated);
 END IF;
 IF NEW.escalated IS NOT NULL AND OLD.escalated IS NULL THEN
  INSERT INTO case_events(ticket,state,created) VALUES(NEW.id,'admin review requested',NEW.escalated);
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER case_status AFTER INSERT OR UPDATE OF status,escalated ON tickets FOR EACH ROW EXECUTE FUNCTION record_case_event();

CREATE TABLE case_images(
 id text PRIMARY KEY, ticket text NOT NULL REFERENCES tickets(id), data bytea NOT NULL, created bigint NOT NULL
);
CREATE INDEX images_by_case ON case_images(ticket);
CREATE TABLE seller_messages(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, ticket text NOT NULL REFERENCES tickets(id),
 seller_id text NOT NULL REFERENCES sellers(id), body text NOT NULL, from_seller boolean NOT NULL, created bigint NOT NULL
);
CREATE INDEX messages_by_seller ON seller_messages(seller_id,ticket,id);
CREATE INDEX messages_by_case ON seller_messages(ticket,id);
