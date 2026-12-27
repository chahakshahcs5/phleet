package manifest

import "testing"

func TestParseJSON(t *testing.T) {
	m, err := Parse("json", `{"name":"web","buildCmd":"npm run build","migrateCmd":"npm run migrate","startCmd":"node server.js","env":{"PORT":"3000"},"addons":["postgres"]}`)
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "web" || m.MigrateCmd != "npm run migrate" || len(m.Addons) != 1 || m.Env["PORT"] != "3000" {
		t.Fatalf("unexpected manifest: %+v", m)
	}
}

func TestParseYAMLSubset(t *testing.T) {
	raw := `
name: api
kind: app
build: go build -o server .
migrate: ./server migrate
start: ./server
healthPath: /healthz
addons:
  - postgres
  - redis
env:
  LOG_LEVEL: info
`
	m, err := Parse("yaml", raw)
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "api" || m.BuildCmd != "go build -o server ." || m.MigrateCmd != "./server migrate" || len(m.Addons) != 2 || m.Env["LOG_LEVEL"] != "info" {
		t.Fatalf("unexpected yaml manifest: %+v", m)
	}
}

func TestParseTOMLSubset(t *testing.T) {
	raw := `
name = "app"
build_cmd = "npm run build"
migrate_cmd = "npx prisma migrate deploy"
start_cmd = "node dist/index.js"
addons = ["postgres", "rclone"]

[env]
NODE_ENV = "production"
`
	m, err := Parse("toml", raw)
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "app" || m.MigrateCmd != "npx prisma migrate deploy" || len(m.Addons) != 2 || m.Env["NODE_ENV"] != "production" {
		t.Fatalf("unexpected toml manifest: %+v", m)
	}
}
