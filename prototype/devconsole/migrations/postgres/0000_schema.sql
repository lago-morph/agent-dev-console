CREATE TABLE "console_objects" (
	"id" text PRIMARY KEY NOT NULL,
	"kind" text NOT NULL,
	"name" text NOT NULL,
	"body" text NOT NULL,
	"created_at" bigint NOT NULL,
	"updated_at" bigint NOT NULL,
	CONSTRAINT "console_objects_kind_name_unique" UNIQUE("kind","name")
);
--> statement-breakpoint
CREATE TABLE "simulated_groups" (
	"id" text PRIMARY KEY NOT NULL,
	"user_id" text NOT NULL,
	"group_name" text NOT NULL,
	"updated_at" bigint NOT NULL,
	CONSTRAINT "simulated_groups_user_id_unique" UNIQUE("user_id")
);
--> statement-breakpoint
CREATE TABLE "credential_values" (
	"id" text PRIMARY KEY NOT NULL,
	"credential_id" text NOT NULL,
	"value" text NOT NULL,
	"updated_at" bigint NOT NULL,
	CONSTRAINT "credential_values_credential_id_unique" UNIQUE("credential_id")
);
--> statement-breakpoint
CREATE INDEX "console_objects_kind_name_idx" ON "console_objects" USING btree ("kind","name");
