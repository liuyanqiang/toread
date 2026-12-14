package service

import (
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/liuyanqiang/toread/api/internal/domain"
)

// Commands are display-only. Allow a DNS name or IP address and a single
// unambiguous database identifier. Never interpolate notes, aliases or secrets.
var (
	commandHost     = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,252}$`)
	commandDatabase = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$`)
	redisIndex      = regexp.MustCompile(`^[0-9]+$`)
)

// A resource link may be a separate admin portal. Only a matching endpoint
// can select HTTP, and its path, query and fragment never enter the command.
func databaseHTTPScheme(item domain.Entry, port string) string {
	u, err := url.Parse(item.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil ||
		!strings.EqualFold(u.Hostname(), item.Host) {
		return ""
	}
	p := u.Port()
	if p == "" {
		p = "80"
		if u.Scheme == "https" {
			p = "443"
		}
	}
	if p != port {
		return ""
	}
	return u.Scheme
}

func databaseCommand(item domain.Entry) string {
	if item.Kind != "database" || item.Port < 1 || item.Port > 65535 {
		return ""
	}
	if net.ParseIP(item.Host) == nil && !commandHost.MatchString(item.Host) {
		return ""
	}
	port := strconv.Itoa(item.Port)
	host := "'" + item.Host + "'"
	db := strings.TrimSpace(item.DatabaseNames)
	if !commandDatabase.MatchString(db) {
		db = ""
	}
	database := func(flag string) string {
		if db == "" {
			return ""
		}
		return " --" + flag + "='" + db + "'"
	}
	// A subshell keeps the username local. Clients prompt for the password
	// themselves, so it never becomes part of the command line.
	prompt := `(printf '数据库账号: ' && IFS= read -r db_user && [ -n "$db_user" ] && `
	switch item.Engine {
	case "mysql", "oceanbase", "starrocks":
		return prompt + "mysql --protocol=TCP --host=" + host + " --port=" + port + ` --user="$db_user" -p` + database("database") + ")"
	case "postgresql":
		return prompt + "psql --host=" + host + " --port=" + port + ` --username="$db_user" -W` + database("dbname") + ")"
	case "clickhouse":
		if scheme := databaseHTTPScheme(item, port); scheme != "" {
			endpoint := url.URL{Scheme: scheme, Host: net.JoinHostPort(item.Host, port), Path: "/"}
			if db != "" {
				endpoint.RawQuery = url.Values{"database": {db}}.Encode()
			}
			return prompt + `[ "$db_user" = "${db_user%%:*}" ] && curl -q -g -fsS --user "$db_user" --data-binary 'SELECT 1' '` + endpoint.String() + "')"
		}
		return prompt + "clickhouse-client --host=" + host + " --port=" + port + ` --user="$db_user" --ask-password` + database("database") + ")"
	case "milvus":
		scheme := databaseHTTPScheme(item, port)
		if scheme == "" {
			scheme = "https"
		}
		endpoint := scheme + "://" + net.JoinHostPort(item.Host, port)
		return `python3 -c 'import sys, getpass, warnings, importlib.util; ` +
			`importlib.util.find_spec("pymilvus") or sys.exit("请先安装 pymilvus"); from pymilvus import MilvusClient; ` +
			`warnings.simplefilter("error", getpass.GetPassWarning); user = input("Milvus 账号（使用 Token 请回车）: "); ` +
			`secret = getpass.getpass("密码或 Token: ") or sys.exit("请输入密码或 Token"); ` +
			`auth = dict(user=user, password=secret) if user else dict(token=secret); ` +
			`client = MilvusClient(uri=sys.argv[1], db_name=sys.argv[2], timeout=10, **auth); ` +
			`print(client.list_collections(timeout=10)); client.close()' '` + endpoint + "' '" + db + "'"
	case "mongodb":
		return prompt + "mongosh 'mongodb://" + net.JoinHostPort(item.Host, port) + "/" + db + `' --username "$db_user" --password)`
	case "redis":
		index := ""
		if redisIndex.MatchString(db) {
			if _, err := strconv.ParseUint(db, 10, 31); err == nil {
				index = " -n " + db
			}
		}
		return `(printf 'Redis 账号（仅密码请回车）: ' && IFS= read -r db_user && set -- && ` +
			`{ [ -z "$db_user" ] || set -- --user "$db_user"; } && ` +
			`redis-cli -h ` + host + " -p " + port + index + ` --askpass "$@")`
	case "elasticsearch":
		scheme := databaseHTTPScheme(item, port)
		if scheme == "" {
			scheme = "https"
		}
		// Use a hidden prompt for an API key and pass it via stdin. Only the
		// protocol comes from the URL, never its userinfo, query or path.
		endpoint := scheme + "://" + net.JoinHostPort(item.Host, port) + "/"
		return `bash -c 'IFS= read -r -p "ES 账号（API Key 请回车）: " db_user || exit 1; ` +
			`if [ -n "$db_user" ]; then curl -q -g --user "$db_user" "$1"; ` +
			`else IFS= read -rs -p "API Key: " db_key && printf "\n" >&2 && ` +
			`[[ "$db_key" =~ ^[A-Za-z0-9_+/=-]+$ ]] && ` +
			`printf "Authorization: ApiKey %s\n" "$db_key" | curl -q -g --header @- "$1"; fi' _ '` + endpoint + "'"
	default:
		return ""
	}
}
