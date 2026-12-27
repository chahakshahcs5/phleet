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

func TestParseArtifactFields(t *testing.T) {
	const url = "https://github.com/acme/app/releases/download/v1.0.0/app-linux-arm64.tar.gz"
	const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

	mj, err := Parse("json", `{"name":"svc","artifactUrl":"`+url+`","artifactSha256":"`+sha+`","startCmd":"./server","services":[{"name":"api","artifactUrl":"`+url+`","artifactSha256":"`+sha+`"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if mj.ArtifactURL != url || mj.ArtifactSHA256 != sha {
		t.Fatalf("json manifest artifact fields: %+v", mj)
	}
	if len(mj.Services) != 1 || mj.Services[0].ArtifactURL != url || mj.Services[0].ArtifactSHA256 != sha {
		t.Fatalf("json service artifact fields: %+v", mj.Services)
	}

	my, err := Parse("yaml", "name: svc\nartifact_url: "+url+"\nartifact_sha256: "+sha+"\nstart: ./server\n")
	if err != nil {
		t.Fatal(err)
	}
	if my.ArtifactURL != url || my.ArtifactSHA256 != sha {
		t.Fatalf("yaml snake_case artifact fields: %+v", my)
	}

	myCamel, err := Parse("yaml", "name: svc\nartifactUrl: "+url+"\nartifactSha256: "+sha+"\nstart: ./server\n")
	if err != nil {
		t.Fatal(err)
	}
	if myCamel.ArtifactURL != url || myCamel.ArtifactSHA256 != sha {
		t.Fatalf("yaml camelCase artifact fields: %+v", myCamel)
	}

	mt, err := Parse("toml", "name = \"svc\"\nartifact_url = \""+url+"\"\nartifact_sha256 = \""+sha+"\"\nstart = \"./server\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if mt.ArtifactURL != url || mt.ArtifactSHA256 != sha {
		t.Fatalf("toml snake_case artifact fields: %+v", mt)
	}

	mtCamel, err := Parse("toml", "name = \"svc\"\nartifactUrl = \""+url+"\"\nartifactSha256 = \""+sha+"\"\nstart = \"./server\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if mtCamel.ArtifactURL != url || mtCamel.ArtifactSHA256 != sha {
		t.Fatalf("toml camelCase artifact fields: %+v", mtCamel)
	}
}
