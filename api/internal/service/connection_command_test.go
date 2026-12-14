package service

import (
	"strings"
	"testing"

	"github.com/liuyanqiang/toread/api/internal/domain"
)

func TestDatabaseCommand(t *testing.T) {
	for _, tc := range []struct {
		engine, db string
		want       []string
	}{
		{"mysql", "course", []string{"mysql --protocol=TCP", `--user="$db_user" -p`, "--database='course'"}},
		{"oceanbase", "tenant_db", []string{"mysql --protocol=TCP", `--user="$db_user" -p`, "--database='tenant_db'"}},
		{"starrocks", "dws", []string{"mysql --protocol=TCP", `--user="$db_user" -p`, "--database='dws'"}},
		{"postgresql", "orders", []string{"psql", `--username="$db_user" -W`, "--dbname='orders'"}},
		{"clickhouse", "stats", []string{"clickhouse-client", "--ask-password", "--database='stats'"}},
		{"mongodb", "inventory", []string{"mongosh 'mongodb://db.invalid:12345/inventory'", `--username "$db_user" --password`}},
		{"redis", "0", []string{"redis-cli", `[ -z "$db_user" ]`, `--user "$db_user"`, " -n 0 ", "--askpass"}},
		{"elasticsearch", "", []string{"https://db.invalid:12345/", `--user "$db_user"`, "read -rs", "ApiKey", "--header @-"}},
	} {
		t.Run(tc.engine, func(t *testing.T) {
			item := domain.Entry{Kind: "database", Engine: tc.engine, Host: "db.invalid", Port: 12345, DatabaseNames: tc.db,
				AccountAlias: "excluded-alias", CredentialRef: "excluded-reference", CredentialCiphertext: "excluded-ciphertext",
				ConnectionMethod: "excluded-notes", URL: "https://excluded-other.invalid/private?token=excluded-query"}
			cmd := databaseCommand(item)
			for _, want := range append(tc.want, "db.invalid", "12345", "read -r") {
				if !strings.Contains(cmd, want) {
					t.Fatalf("missing command part %q", want)
				}
			}
			if strings.ContainsAny(cmd, "\n\r") || strings.Contains(cmd, "excluded") || strings.Contains(cmd, "root") {
				t.Fatal("command must be single-line and omit private fields or fixed users")
			}
		})
	}
}

func TestDatabaseCommandBoundaries(t *testing.T) {
	item := domain.Entry{Kind: "database", Engine: "mysql", Host: "db.invalid", Port: 3306}
	for _, host := range []string{"", "-option", "user@db.invalid", "local;echo", "'", "$name", "db.invalid\nnext", "db\x1b[31m", "db.invalid/index", "host name"} {
		bad := item
		bad.Host = host
		if databaseCommand(bad) != "" {
			t.Fatal("unsafe host accepted")
		}
	}
	for _, invalid := range []domain.Entry{
		{Kind: "platform", Engine: "mysql", Host: "db.invalid", Port: 3306},
		{Kind: "database", Engine: "other", Host: "db.invalid", Port: 3306},
		{Kind: "database", Engine: "mysql", Host: "db.invalid"},
		{Kind: "database", Engine: "mysql", Host: "db.invalid", Port: 65536},
	} {
		if databaseCommand(invalid) != "" {
			t.Fatal("invalid endpoint accepted")
		}
	}
	for _, engine := range []string{"mysql", "postgresql", "clickhouse", "mongodb", "redis", "milvus"} {
		item.Engine = engine
		item.DatabaseNames = ""
		unspecified := databaseCommand(item)
		for _, name := range []string{"one, two", "one，two", "one two", "a\nb", "--option", "'quoted'", "db;other", "$(input)", "bad\x1b[31m"} {
			item.DatabaseNames = name
			if databaseCommand(item) != unspecified {
				t.Fatalf("ambiguous database name selected for %s", engine)
			}
		}
	}
	item.Engine = "redis"
	for _, name := range []string{"-1", "db0", "1.5", "1,2", "9999999999999"} {
		item.DatabaseNames = name
		if strings.Contains(databaseCommand(item), " -n ") {
			t.Fatal("invalid Redis index accepted")
		}
	}
	item.Engine = "elasticsearch"
	item.Host = "2001:db8::1"
	item.URL = "http://example.invalid:80/path?a=b"
	if cmd := databaseCommand(item); !strings.Contains(cmd, "https://[2001:db8::1]:3306/") || strings.Contains(cmd, "example.invalid") {
		t.Fatal("a portal must not downgrade the Elasticsearch connection to HTTP")
	}
	item.URL = "http://[2001:db8::1]:3306/"
	if !strings.Contains(databaseCommand(item), item.URL) {
		t.Fatal("explicit HTTP Elasticsearch endpoint ignored")
	}
}

func TestDatabaseCommandClickHouseHTTP(t *testing.T) {
	item := domain.Entry{Kind: "database", Engine: "clickhouse", Host: "db.invalid", Port: 8123, DatabaseNames: "analytics-v2", URL: "http://db.invalid:8123/?query=ignored#ignored"}
	cmd := databaseCommand(item)
	for _, want := range []string{"read -r", "curl -q", `--user "$db_user"`, "--data-binary 'SELECT 1'", "'http://db.invalid:8123/?database=analytics-v2'"} {
		if !strings.Contains(cmd, want) {
			t.Fatalf("missing HTTP command part %q", want)
		}
	}
	if strings.Contains(cmd, "ignored") || strings.Contains(cmd, "clickhouse-client") || strings.ContainsAny(cmd, "\n\r") {
		t.Fatal("unexpected HTTP command content")
	}
	item.DatabaseNames = "multiple, other"
	item.URL = "https://db.invalid:8123/"
	if got := databaseCommand(item); !strings.Contains(got, "'https://db.invalid:8123/'") || strings.Contains(got, "database=") {
		t.Fatal("expected HTTPS with no implicit database selection")
	}
	for _, other := range []string{"", "http://other.invalid:8123", "https://db.invalid:9440", "http://ignored@db.invalid:8123", "file:///db.invalid:8123"} {
		item.URL = other
		if got := databaseCommand(item); !strings.Contains(got, "clickhouse-client") || strings.Contains(got, "curl") {
			t.Fatal("unrelated or unusable URL should retain the native client")
		}
	}
}

func TestDatabaseCommandMilvus(t *testing.T) {
	item := domain.Entry{Kind: "database", Engine: "milvus", Host: "2001:db8::1", Port: 19530, DatabaseNames: "vectors", URL: "https://[2001:db8::1]:19530/ignored?a=ignored", AccountAlias: "ignored-account", CredentialCiphertext: "ignored-ciphertext"}
	cmd := databaseCommand(item)
	for _, want := range []string{"python3 -c", "from pymilvus import MilvusClient", "getpass.getpass(", "getpass.GetPassWarning", "user=user, password=secret", "token=secret", "uri=sys.argv[1]", "db_name=sys.argv[2]", "list_collections(", "client.close()", "'https://[2001:db8::1]:19530' 'vectors'"} {
		if !strings.Contains(cmd, want) {
			t.Fatalf("missing Milvus command part %q", want)
		}
	}
	if strings.Contains(cmd, "ignored") || strings.ContainsAny(cmd, "\n\r") {
		t.Fatal("unexpected Milvus command content")
	}
	item.URL = "http://other.invalid:19530/"
	item.DatabaseNames = "unsafe'; other"
	if got := databaseCommand(item); !strings.HasSuffix(got, "'https://[2001:db8::1]:19530' ''") || strings.Contains(got, "unsafe") {
		t.Fatal("unexpected Milvus database or insecure scheme fallback")
	}
	item.URL = "http://[2001:db8::1]:19530/"
	if !strings.Contains(databaseCommand(item), "'http://[2001:db8::1]:19530'") {
		t.Fatal("expected explicit Milvus protocol")
	}
}
