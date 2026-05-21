# 1. Server automation
dev:
	air

# 2. Migrations Configuration (Load variables if running a migration command)
ifneq ($(filter migrate-up migrate-down migrate-create,$(MAKECMDGOALS)),)
    include .env.development
endif

# 3. Migration Shortcuts
migrate-up:
	migrate -path ./cmd/migrate/migrations -database "$(DB_ADDR)" up

migrate-down:
	migrate -path ./cmd/migrate/migrations -database "$(DB_ADDR)" down

# Shortcut to create new migration files dynamically
migrate-create:
	@read -p "Enter migration name: " name; \
	migrate create -ext sql -dir ./cmd/migrate/migrations -seq $$name

# 4. Declare ALL targets as PHONY so they never conflict with folders
.PHONY: dev migrate-up migrate-down migrate-create