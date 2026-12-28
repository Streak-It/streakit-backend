-- Modify "users" table
ALTER TABLE "users" ADD COLUMN "created_by" uuid NULL, ADD COLUMN "points" bigint NOT NULL DEFAULT 0, ADD COLUMN "current_streak" bigint NOT NULL DEFAULT 0, ADD COLUMN "longest_streak" bigint NOT NULL DEFAULT 0, ADD COLUMN "last_check_in_at" timestamptz NULL;
-- Create index "user_created_by" to table: "users"
CREATE INDEX "user_created_by" ON "users" ("created_by");
-- Create index "user_role_created_by" to table: "users"
CREATE INDEX "user_role_created_by" ON "users" ("role", "created_by");
-- Modify "events" table
ALTER TABLE "events" ADD COLUMN "partner_id" uuid NULL, ADD CONSTRAINT "events_users_partner_events" FOREIGN KEY ("partner_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE SET NULL;
-- Create index "event_created_by" to table: "events"
CREATE INDEX "event_created_by" ON "events" ("created_by");
-- Create index "event_partner_id" to table: "events"
CREATE INDEX "event_partner_id" ON "events" ("partner_id");
-- Create "check_ins" table
CREATE TABLE "check_ins" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "checked_in_at" timestamptz NOT NULL, "event_id" uuid NOT NULL, "user_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "check_ins_events_check_ins" FOREIGN KEY ("event_id") REFERENCES "events" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "check_ins_users_check_ins" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "checkin_event_id" to table: "check_ins"
CREATE INDEX "checkin_event_id" ON "check_ins" ("event_id");
-- Create index "checkin_user_id" to table: "check_ins"
CREATE INDEX "checkin_user_id" ON "check_ins" ("user_id");
-- Create index "checkin_user_id_event_id" to table: "check_ins"
CREATE UNIQUE INDEX "checkin_user_id_event_id" ON "check_ins" ("user_id", "event_id");
-- Create "feedback" table
CREATE TABLE "feedback" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "rating" bigint NOT NULL, "comment" character varying NULL, "event_id" uuid NOT NULL, "user_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "feedback_events_feedback" FOREIGN KEY ("event_id") REFERENCES "events" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "feedback_users_feedback" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "feedback_event_id" to table: "feedback"
CREATE INDEX "feedback_event_id" ON "feedback" ("event_id");
-- Create index "feedback_user_id_event_id" to table: "feedback"
CREATE UNIQUE INDEX "feedback_user_id_event_id" ON "feedback" ("user_id", "event_id");
-- Create "user_badges" table
CREATE TABLE "user_badges" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "badge_code" character varying NOT NULL, "awarded_at" timestamptz NOT NULL, "user_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "user_badges_users_badges" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "userbadge_user_id_badge_code" to table: "user_badges"
CREATE UNIQUE INDEX "userbadge_user_id_badge_code" ON "user_badges" ("user_id", "badge_code");
