CREATE TABLE `console_objects` (
	`id` text PRIMARY KEY NOT NULL,
	`kind` text NOT NULL,
	`name` text NOT NULL,
	`body` text NOT NULL,
	`created_at` integer NOT NULL,
	`updated_at` integer NOT NULL
);
--> statement-breakpoint
CREATE INDEX `console_objects_kind_name_idx` ON `console_objects` (`kind`,`name`);
--> statement-breakpoint
CREATE UNIQUE INDEX `console_objects_kind_name_unique` ON `console_objects` (`kind`,`name`);
--> statement-breakpoint
CREATE TABLE `simulated_groups` (
	`id` text PRIMARY KEY NOT NULL,
	`user_id` text NOT NULL,
	`group_name` text NOT NULL,
	`updated_at` integer NOT NULL
);
--> statement-breakpoint
CREATE UNIQUE INDEX `simulated_groups_user_id_unique` ON `simulated_groups` (`user_id`);
--> statement-breakpoint
CREATE TABLE `credential_values` (
	`id` text PRIMARY KEY NOT NULL,
	`credential_id` text NOT NULL,
	`value` text NOT NULL,
	`updated_at` integer NOT NULL
);
--> statement-breakpoint
CREATE UNIQUE INDEX `credential_values_credential_id_unique` ON `credential_values` (`credential_id`);
