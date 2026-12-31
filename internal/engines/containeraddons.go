package engines

import (
	"fmt"
	"net/url"
	"strconv"

	"phleet/internal/engines/svccatalog"
)

// containerAddon wires an OCI image as a standalone addon (database, cache,
// queue or search engine) rather than a catalogue web service.
func containerAddon(e *Engine, spec *svccatalog.ContainerSpec) *Engine {
	e.Runtime = "container"
	e.Service = false
	e.ContainerImage = spec.Image
	e.ContainerPort = spec.ContainerPort
	e.Binaries = nil
	e.CustomInstall = true
	e.Install = func(Params) string { return ContainerRuntimeInstallScript() }
	e.Init = func(p Params) string { return containerPullScript(spec, p) }
	e.Run = func(p Params) string { return containerRunScript(spec, p) }
	if e.Health == nil {
		e.Health = func(Params) string { return "" }
	}
	if e.PostStart == nil {
		e.PostStart = func(Params) string { return "" }
	}
	if e.Backup == nil {
		e.Backup = tarBackup
	}
	if e.Restore == nil {
		e.Restore = tarRestore
	}
	if e.StopSignal == "" {
		e.StopSignal = "TERM"
	}
	if e.StopTimeout == 0 {
		e.StopTimeout = 30
	}
	if e.Replication == "" {
		e.Replication = "none"
	}
	e.RestoreStop = true
	return e
}

func init() {
	registry["mysql"] = containerAddon(&Engine{
		ID:          "mysql",
		Name:        "MySQL",
		Kind:        KindDatabase,
		Summary:     "Oracle MySQL 8.4 LTS relational database with InnoDB, SQL compatibility and standard mysql:// clients.",
		Website:     "https://www.mysql.com",
		Source:      "https://github.com/mysql/mysql-server",
		Icon:        "database",
		Version:     "8.4",
		MinRAMMB:    256,
		DefaultPort: 3306,
		StopTimeout: 60,
	}, &svccatalog.ContainerSpec{
		Image:         "mysql:8.4",
		ContainerPort: 3306,
		DataMount:     "/var/lib/mysql",
		Env: func(p svccatalog.Params) map[string]string {
			return map[string]string{
				"MYSQL_ROOT_PASSWORD": p.SuperPassword,
				"MYSQL_DATABASE":      p.Database,
				"MYSQL_USER":          p.User,
				"MYSQL_PASSWORD":      p.Password,
			}
		},
	})
	registry["mysql"].Env = func(p Params) map[string]string {
		u := url.URL{
			Scheme: "mysql",
			User:   url.UserPassword(p.User, p.Password),
			Host:   fmt.Sprintf("127.0.0.1:%d", port(p)),
			Path:   "/" + p.Database,
		}
		return map[string]string{
			"MYSQL_HOST":     "127.0.0.1",
			"MYSQL_PORT":     strconv.Itoa(port(p)),
			"MYSQL_DATABASE": p.Database,
			"MYSQL_USER":     p.User,
			"MYSQL_PASSWORD": p.Password,
			"MYSQL_URL":      u.String(),
			"DATABASE_URL":   u.String(),
		}
	}

	registry["mongodb"] = containerAddon(&Engine{
		ID:          "mongodb",
		Name:        "MongoDB",
		Kind:        KindDatabase,
		Summary:     "Document database with flexible JSON/BSON documents, indexes and aggregation pipelines.",
		Website:     "https://www.mongodb.com",
		Source:      "https://github.com/mongodb/mongo",
		Icon:        "database",
		Version:     "8.0",
		MinRAMMB:    256,
		DefaultPort: 27017,
		StopTimeout: 45,
	}, &svccatalog.ContainerSpec{
		Image:         "mongo:8.0",
		ContainerPort: 27017,
		DataMount:     "/data/db",
		Env: func(p svccatalog.Params) map[string]string {
			return map[string]string{
				"MONGO_INITDB_ROOT_USERNAME": p.Superuser,
				"MONGO_INITDB_ROOT_PASSWORD": p.SuperPassword,
				"MONGO_INITDB_DATABASE":      p.Database,
			}
		},
	})
	registry["mongodb"].Env = func(p Params) map[string]string {
		u := url.URL{
			Scheme:   "mongodb",
			User:     url.UserPassword(p.Superuser, p.SuperPassword),
			Host:     fmt.Sprintf("127.0.0.1:%d", port(p)),
			Path:     "/" + p.Database,
			RawQuery: "authSource=admin",
		}
		return map[string]string{
			"MONGODB_URI":           u.String(),
			"MONGO_URL":             u.String(),
			"MONGODB_HOST":          "127.0.0.1",
			"MONGODB_PORT":          strconv.Itoa(port(p)),
			"MONGODB_DATABASE":      p.Database,
			"MONGODB_USER":          p.Superuser,
			"MONGODB_PASSWORD":      p.SuperPassword,
			"MONGODB_ROOT_USER":     p.Superuser,
			"MONGODB_ROOT_PASSWORD": p.SuperPassword,
		}
	}

	registry["ferretdb"] = containerAddon(&Engine{
		ID:          "ferretdb",
		Name:        "FerretDB",
		Kind:        KindDatabase,
		Summary:     "MongoDB wire-protocol compatible document database backed by SQLite; works on 39-bit phones/udocker where official mongod TCMalloc fails.",
		Website:     "https://www.ferretdb.com",
		Source:      "https://github.com/FerretDB/FerretDB",
		Icon:        "database",
		Version:     "1.24.2",
		MinRAMMB:    64,
		DefaultPort: 27017,
		StopTimeout: 30,
	}, &svccatalog.ContainerSpec{
		Image:         "ferretdb/ferretdb:1.24.2",
		ContainerPort: 27017,
		DataMount:     "/state",
		User:          "1000:1000",
		Env: func(p svccatalog.Params) map[string]string {
			return map[string]string{
				"FERRETDB_HANDLER":     "sqlite",
				"FERRETDB_SQLITE_URL":  "file:/state/",
				"FERRETDB_STATE_DIR":   "/state",
				"FERRETDB_LISTEN_ADDR": "127.0.0.1:27017",
				"FERRETDB_DEBUG_ADDR":  "-",
				"FERRETDB_TELEMETRY":   "disable",
			}
		},
	})
	registry["ferretdb"].Env = func(p Params) map[string]string {
		u := url.URL{
			Scheme:   "mongodb",
			Host:     fmt.Sprintf("127.0.0.1:%d", port(p)),
			Path:     "/" + p.Database,
			RawQuery: "directConnection=true",
		}
		return map[string]string{
			"MONGODB_URI":      u.String(),
			"MONGO_URL":        u.String(),
			"MONGODB_HOST":     "127.0.0.1",
			"MONGODB_PORT":     strconv.Itoa(port(p)),
			"MONGODB_DATABASE": p.Database,
		}
	}

	registry["clickhouse"] = containerAddon(&Engine{
		ID:          "clickhouse",
		Name:        "ClickHouse",
		Kind:        KindTimeseries,
		Summary:     "Column-oriented analytics database for fast OLAP queries over large event and metrics datasets.",
		Website:     "https://clickhouse.com",
		Source:      "https://github.com/ClickHouse/ClickHouse",
		Icon:        "activity",
		Version:     "26.3",
		MinRAMMB:    512,
		DefaultPort: 8123,
		StopTimeout: 45,
		Health:      httpHealth("/ping"),
	}, &svccatalog.ContainerSpec{
		Image:         "clickhouse/clickhouse-server:26.3",
		ContainerPort: 8123,
		DataMount:     "/var/lib/clickhouse",
		Env: func(p svccatalog.Params) map[string]string {
			return map[string]string{
				"CLICKHOUSE_USER":                      "default",
				"CLICKHOUSE_PASSWORD":                  p.Password,
				"CLICKHOUSE_DB":                        p.Database,
				"CLICKHOUSE_DEFAULT_ACCESS_MANAGEMENT": "1",
			}
		},
	})
	registry["clickhouse"].Env = func(p Params) map[string]string {
		return map[string]string{
			"CLICKHOUSE_URL":      fmt.Sprintf("http://127.0.0.1:%d", port(p)),
			"CLICKHOUSE_HOST":     "127.0.0.1",
			"CLICKHOUSE_PORT":     strconv.Itoa(port(p)),
			"CLICKHOUSE_USER":     "default",
			"CLICKHOUSE_PASSWORD": p.Password,
			"CLICKHOUSE_DATABASE": p.Database,
		}
	}

	registry["rabbitmq"] = containerAddon(&Engine{
		ID:          "rabbitmq",
		Name:        "RabbitMQ",
		Kind:        KindQueue,
		Summary:     "AMQP message broker with durable queues, exchanges, routing and acknowledgements.",
		Website:     "https://www.rabbitmq.com",
		Source:      "https://github.com/rabbitmq/rabbitmq-server",
		Icon:        "inbox",
		Version:     "4.4.2",
		MinRAMMB:    192,
		DefaultPort: 5672,
		StopTimeout: 45,
	}, &svccatalog.ContainerSpec{
		Image:         "rabbitmq:4.4.2-alpine",
		ContainerPort: 5672,
		DataMount:     "/var/lib/rabbitmq",
		Env: func(p svccatalog.Params) map[string]string {
			return map[string]string{
				"RABBITMQ_DEFAULT_USER": p.User,
				"RABBITMQ_DEFAULT_PASS": p.Password,
			}
		},
	})
	registry["rabbitmq"].Env = func(p Params) map[string]string {
		u := url.URL{
			Scheme: "amqp",
			User:   url.UserPassword(p.User, p.Password),
			Host:   fmt.Sprintf("127.0.0.1:%d", port(p)),
			Path:   "/",
		}
		return map[string]string{
			"AMQP_URL":          u.String(),
			"RABBITMQ_URL":      u.String(),
			"RABBITMQ_HOST":     "127.0.0.1",
			"RABBITMQ_PORT":     strconv.Itoa(port(p)),
			"RABBITMQ_USER":     p.User,
			"RABBITMQ_PASSWORD": p.Password,
		}
	}

	valkeyCmd := `exec valkey-server --dir /data --appendonly yes --requirepass "$VALKEY_PASSWORD"`
	registry["valkey"] = containerAddon(&Engine{
		ID:          "valkey",
		Name:        "Valkey",
		Kind:        KindCache,
		Summary:     "Open-source Redis-compatible in-memory cache and queue with AOF persistence.",
		Website:     "https://valkey.io",
		Source:      "https://github.com/valkey-io/valkey",
		Icon:        "zap",
		Version:     "9.2",
		MinRAMMB:    64,
		DefaultPort: 6379,
		StopTimeout: 30,
	}, &svccatalog.ContainerSpec{
		Image:            "valkey/valkey:9.2-alpine",
		ContainerPort:    6379,
		DataMount:        "/data",
		Cmd:              []string{"sh", "-c", valkeyCmd},
		DockerEntrypoint: []string{"sh"},
		DockerCmd:        []string{"-c", valkeyCmd},
		Env: func(p svccatalog.Params) map[string]string {
			return map[string]string{"VALKEY_PASSWORD": p.Password}
		},
	})
	registry["valkey"].Env = func(p Params) map[string]string {
		u := url.URL{
			Scheme: "redis",
			User:   url.UserPassword("", p.Password),
			Host:   fmt.Sprintf("127.0.0.1:%d", port(p)),
			Path:   "/0",
		}
		return map[string]string{
			"VALKEY_URL":      u.String(),
			"VALKEY_HOST":     "127.0.0.1",
			"VALKEY_PORT":     strconv.Itoa(port(p)),
			"VALKEY_PASSWORD": p.Password,
			"REDIS_URL":       u.String(),
			"REDIS_HOST":      "127.0.0.1",
			"REDIS_PORT":      strconv.Itoa(port(p)),
			"REDIS_PASSWORD":  p.Password,
		}
	}

	registry["qdrant"] = containerAddon(&Engine{
		ID:          "qdrant",
		Name:        "Qdrant",
		Kind:        KindSearch,
		Summary:     "Vector search engine with filtered similarity search, collections and persistent payload indexes.",
		Website:     "https://qdrant.tech",
		Source:      "https://github.com/qdrant/qdrant",
		Icon:        "search",
		Version:     "v1.21.0",
		MinRAMMB:    192,
		DefaultPort: 6333,
		StopTimeout: 30,
		Health:      httpHealth("/readyz"),
	}, &svccatalog.ContainerSpec{
		Image:         "qdrant/qdrant:v1.21.0",
		ContainerPort: 6333,
		DataMount:     "/qdrant/storage",
		Env: func(p svccatalog.Params) map[string]string {
			return map[string]string{"QDRANT__SERVICE__API_KEY": p.Password}
		},
	})
	registry["qdrant"].Env = func(p Params) map[string]string {
		return map[string]string{
			"QDRANT_URL":     fmt.Sprintf("http://127.0.0.1:%d", port(p)),
			"QDRANT_HOST":    "127.0.0.1",
			"QDRANT_PORT":    strconv.Itoa(port(p)),
			"QDRANT_API_KEY": p.Password,
		}
	}

	registry["couchdb"] = containerAddon(&Engine{
		ID:          "couchdb",
		Name:        "CouchDB",
		Kind:        KindDatabase,
		Summary:     "Document database with HTTP REST API, MVCC revisions and built-in replication.",
		Website:     "https://couchdb.apache.org",
		Source:      "https://github.com/apache/couchdb",
		Icon:        "database",
		Version:     "3.5.1",
		MinRAMMB:    192,
		DefaultPort: 5984,
		StopTimeout: 45,
		Health:      httpHealth("/_up"),
	}, &svccatalog.ContainerSpec{
		Image:         "couchdb:3.5.1",
		ContainerPort: 5984,
		DataMount:     "/opt/couchdb/data",
		Env: func(p svccatalog.Params) map[string]string {
			return map[string]string{
				"COUCHDB_USER":     p.Superuser,
				"COUCHDB_PASSWORD": p.SuperPassword,
			}
		},
	})
	registry["couchdb"].Env = func(p Params) map[string]string {
		u := url.URL{
			Scheme: "http",
			User:   url.UserPassword(p.Superuser, p.SuperPassword),
			Host:   fmt.Sprintf("127.0.0.1:%d", port(p)),
			Path:   "/",
		}
		return map[string]string{
			"COUCHDB_URL":      u.String(),
			"COUCHDB_HOST":     "127.0.0.1",
			"COUCHDB_PORT":     strconv.Itoa(port(p)),
			"COUCHDB_USER":     p.Superuser,
			"COUCHDB_PASSWORD": p.SuperPassword,
		}
	}

	registry["surrealdb"] = &Engine{
		ID:            "surrealdb",
		Name:          "SurrealDB",
		Kind:          KindDatabase,
		Summary:       "Multi-model database with document, graph, relational and vector queries in SurrealQL.",
		Website:       "https://surrealdb.com",
		Source:        "https://github.com/surrealdb/surrealdb",
		Icon:          "database",
		Version:       "v2.3.7",
		Binaries:      []string{"surreal"},
		MinRAMMB:      128,
		CustomInstall: true,
		DefaultPort:   8000,
		StopSignal:    "TERM",
		StopTimeout:   25,
		Replication:   "none",
		RestoreStop:   true,
		Init: func(p Params) string {
			return fmt.Sprintf("mkdir -p %s\n", shq(p.DataDir+"/data"))
		},
		Run: func(p Params) string {
			return fmt.Sprintf("exec surreal start --bind 127.0.0.1:%d --user %s --pass %s --log warn rocksdb:%s",
				port(p), shq(p.Superuser), shq(p.SuperPassword), shq(p.DataDir+"/data"))
		},
		Health:    httpHealth("/health"),
		PostStart: func(Params) string { return "" },
		Backup:    tarBackup,
		Restore:   tarRestore,
		Env: func(p Params) map[string]string {
			return map[string]string{
				"SURREAL_URL":  fmt.Sprintf("http://127.0.0.1:%d", port(p)),
				"SURREAL_HOST": "127.0.0.1",
				"SURREAL_PORT": strconv.Itoa(port(p)),
				"SURREAL_USER": p.Superuser,
				"SURREAL_PASS": p.SuperPassword,
			}
		},
		Install: staticInstall(staticBinary{
			name:    "surreal",
			arm64:   "https://github.com/surrealdb/surrealdb/releases/download/v2.3.7/surreal-v2.3.7.linux-arm64.tgz",
			amd64:   "https://github.com/surrealdb/surrealdb/releases/download/v2.3.7/surreal-v2.3.7.linux-amd64.tgz",
			pattern: "surreal",
		}),
	}
}
