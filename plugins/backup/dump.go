package backup

import (
	"cmp"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/storage"
)

// dump copies the database into a temporary file, gzips it onto the disk
// and returns its path there.
func (p *Plugin) dump(ctx context.Context, manual bool) (string, error) {
	tmp, err := os.MkdirTemp("", "tungsten-backup-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	conn := db.From(ctx)
	raw := filepath.Join(tmp, "dump")
	var ext string
	switch conn.Dialect() {
	case db.SQLite:
		ext = "sqlite"
		// VACUUM INTO writes a consistent copy, the whole database in one
		// file, while the app keeps writing.
		if _, err := db.Exec(ctx, "VACUUM INTO ?", raw); err != nil {
			return "", fmt.Errorf("backup: VACUUM INTO: %w", err)
		}
	case db.Postgres:
		ext = "pgdump"
		source, env, err := postgresLogin(ctx, connection(ctx), os.Environ(), tmp)
		if err != nil {
			return "", err
		}
		// Without --no-password a wrong one is asked for in the terminal, and
		// the backup waits there for as long as nobody types.
		if err := run(ctx, env, "pg_dump", "--no-password", "--format=custom", "--no-owner", "--file="+raw, source); err != nil {
			return "", err
		}
	case db.MySQL, db.MariaDB:
		ext = "sql"
		args, env, err := mysqlLogin(ctx, connection(ctx), os.Environ(), tmp)
		if err != nil {
			return "", err
		}
		if err := run(ctx, env, "mysqldump", append(args, "--single-transaction", "--routines", "--result-file="+raw)...); err != nil {
			return "", err
		}
	default:
		return "", fmt.Errorf("backup: no way to back up a %s database", conn.Dialect())
	}

	name := stamp(date.Now(ctx))
	if manual {
		name += byHand
	}
	path, err := p.freeName(ctx, name, ext)
	if err != nil {
		return "", err
	}
	if err := gzipOnto(ctx, p.disk, raw, path); err != nil {
		return "", err
	}
	return path, nil
}

// connection is how the app reaches its database: the connection it names as
// the default one, or its own.
func connection(ctx context.Context) config.Connection {
	cfg := config.From(ctx).Database
	if c, ok := cfg.Connections[cfg.Default]; ok && c.URL != "" {
		return c
	}
	return cfg.Connection
}

// passwordFor is what a new connection of the app's would sign in with: the
// answer of the app's own Password callback, else the address's password.
func passwordFor(ctx context.Context, conn config.Connection, inURL string, req config.PasswordRequest) (string, error) {
	if conn.Password == nil {
		return inURL, nil
	}
	return db.Config{Password: conn.Password}.ResolvePassword(ctx, req)
}

// postgresLogin is the address and the environment for pg_dump. What signs in
// goes in files of dir: every user of the server can read a command line, and
// on some systems another process's environment.
func postgresLogin(ctx context.Context, conn config.Connection, env []string, dir string) (string, []string, error) {
	source, pass, keyPass, err := postgresURL(conn.URL)
	if err != nil {
		return "", nil, err
	}
	pass, err = passwordFor(ctx, conn, pass, postgresServer(source))
	if err != nil {
		return "", nil, err
	}
	env = withoutPassword(env, pass, keyPass)
	if pass != "" {
		file := filepath.Join(dir, "pgpass")
		if err := os.WriteFile(file, []byte(pgpass(pass)), 0o600); err != nil {
			return "", nil, err
		}
		env = append(env, "PGPASSFILE="+file)
	}
	if keyPass != "" {
		// The password of the client's key has no file of its own: only a
		// service file holds it, and that takes the place of the app's own.
		if slices.ContainsFunc(env, func(entry string) bool { return strings.HasPrefix(entry, "PGSERVICE=") && entry != "PGSERVICE=" }) {
			return "", nil, errTwoServices
		}
		if source, err = withService(source); err != nil {
			return "", nil, err
		}
		file := filepath.Join(dir, "pgservice")
		if err := os.WriteFile(file, []byte("["+service+"]\nsslpassword="+keyPass+"\n"), 0o600); err != nil {
			return "", nil, err
		}
		env = append(env, "PGSERVICEFILE="+file)
	}
	return source, env, nil
}

// postgresURL is the address for pg_dump without its passwords, and those:
// the user's, and the one of the client's key.
func postgresURL(raw string) (source, pass, keyPass string, err error) {
	u, err := url.Parse(raw)
	if err != nil {
		// The error would quote the address, password included.
		return "", "", "", errors.New("backup: the PostgreSQL URL cannot be read")
	}
	pass, _ = u.User.Password()
	if pass != "" {
		u.User = url.User(u.User.Username())
	}
	q := u.Query()
	pass, keyPass = cmp.Or(q.Get("password"), pass), q.Get("sslpassword")
	if q.Has("password") || q.Has("sslpassword") {
		q.Del("password")
		q.Del("sslpassword")
		u.RawQuery = libpqQuery(q)
	}
	return u.String(), pass, keyPass, nil
}

// service names the entry of the service file a dump writes.
const service = "tungsten_backup"

var errTwoServices = errors.New("backup: a PostgreSQL service (service= in the address, or PGSERVICE) and an sslpassword in the address do not go together: put the sslpassword in the service's file")

// withService has the address take what the service file holds.
func withService(source string) (string, error) {
	u, err := url.Parse(source)
	if err != nil {
		return "", errors.New("backup: the PostgreSQL URL cannot be read")
	}
	q := u.Query()
	if q.Has("service") {
		return "", errTwoServices
	}
	q.Set("service", service)
	u.RawQuery = libpqQuery(q)
	return u.String(), nil
}

// libpqQuery writes an address's parameters as the PostgreSQL tools read
// them: to them a "+" is a plus, not a space.
func libpqQuery(q url.Values) string { return strings.ReplaceAll(q.Encode(), "+", "%20") }

// postgresServer is whom the address signs in where, as Laravel for Go tells
// a Password callback.
func postgresServer(source string) config.PasswordRequest {
	u, err := url.Parse(source)
	if err != nil {
		return config.PasswordRequest{}
	}
	q := u.Query()
	return config.PasswordRequest{
		Host:     cmp.Or(u.Hostname(), q.Get("host"), "localhost"),
		Port:     portOf(cmp.Or(u.Port(), q.Get("port")), 5432),
		Username: cmp.Or(u.User.Username(), q.Get("user")),
	}
}

func portOf(raw string, fallback int) int {
	if port, err := strconv.Atoi(raw); err == nil && port > 0 {
		return port
	}
	return fallback
}

// pgpass is a password file (PGPASSFILE) that gives pass to any server,
// database and user: the address on the command line names them.
func pgpass(pass string) string {
	return "*:*:*:*:" + strings.NewReplacer(`\`, `\\`, ":", `\:`).Replace(pass) + "\n"
}

// mysqlLogin is mysqldump's options and environment, with the password in a
// file of dir. TLS, and with it the leave to send a password as it is
// (allowCleartextPasswords), stays with the server's option files: by itself
// MySQL's client goes on without TLS where the server offers none, and an
// --ssl-mode here would win over a stricter one there.
func mysqlLogin(ctx context.Context, conn config.Connection, env []string, dir string) ([]string, []string, error) {
	args, pass, err := mysqlArgs(conn.URL)
	if err != nil {
		return nil, nil, err
	}
	// mysqlArgs has read the address: it is one.
	u, _ := url.Parse(conn.URL)
	pass, err = passwordFor(ctx, conn, pass, config.PasswordRequest{Host: u.Hostname(), Port: portOf(u.Port(), 3306), Username: u.User.Username()})
	if err != nil {
		return nil, nil, err
	}
	env = withoutPassword(env, pass)
	if pass != "" {
		// mysqldump reads an option file only when it comes first.
		file := filepath.Join(dir, "my.cnf")
		if err := os.WriteFile(file, []byte(mysqlOptions(pass)), 0o600); err != nil {
			return nil, nil, err
		}
		args = append([]string{"--defaults-extra-file=" + file}, args...)
	}
	return args, env, nil
}

// mysqlArgs turns mysql://user:pass@host:port/db into mysqldump's options
// and the password, which the dump hands over in an option file.
func mysqlArgs(raw string) ([]string, string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, "", errors.New("backup: the MySQL URL cannot be read")
	}
	port := u.Port()
	if port == "" {
		port = "3306"
	}
	// As the app connects: always over TCP. Told only "localhost", the
	// client takes a Unix socket and ignores the port: that may be another
	// server on the machine, with another database of this name.
	args := []string{"--host=" + u.Hostname(), "--port=" + port, "--protocol=TCP"}
	if user := u.User.Username(); user != "" {
		args = append(args, "--user="+user)
	}
	pass, _ := u.User.Password()
	return append(args, strings.TrimPrefix(u.Path, "/")), pass, nil
}

// mysqlOptions is an option file (--defaults-extra-file) with the password,
// quoted so that any character in it reads back as itself.
func mysqlOptions(pass string) string {
	return "[client]\npassword=\"" + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(pass) + "\"\n"
}

// freeName is the backup's path: its time, and a number after it in the
// rare case that a backup of that same moment is there already.
func (p *Plugin) freeName(ctx context.Context, at, ext string) (string, error) {
	disk := storage.Use(p.disk)
	for n := 1; ; n++ {
		name := at
		if n > 1 {
			// "_" sorts after ".", so the later one still sorts as newer.
			name += fmt.Sprintf("_%d", n)
		}
		file := p.dir + "/" + name + "." + ext + ".gz"
		taken, err := disk.Exists(ctx, file)
		if err != nil || !taken {
			return file, err
		}
	}
}

// appAddresses are the app's own settings that hold an address of its
// database: a tool has no use for them.
var appAddresses = []string{"DATABASE_URL", "DB_WRITE_URL", "DB_READ_HOSTS"}

// toolPasswords are where the tools look for a password by themselves. With
// another one in PGPASSWORD, pg_dump would never try the file's.
var toolPasswords = []string{"PGPASSWORD", "MYSQL_PWD"}

// withoutPassword leaves out of env the app's addresses and what holds the
// database's password, by itself or in another address. The tool gets it in a
// file. With no password known, those of the tools' own stay: the server may
// be set up with one. others are more that a value may not hold.
func withoutPassword(env []string, pass string, others ...string) []string {
	secrets := append([]string{pass}, others...)
	return slices.DeleteFunc(slices.Clone(env), func(entry string) bool {
		name, value, _ := strings.Cut(entry, "=")
		if slices.Contains(appAddresses, name) {
			return true
		}
		if pass != "" && slices.Contains(toolPasswords, name) {
			return true
		}
		return slices.ContainsFunc(secrets, func(secret string) bool { return secret != "" && holds(value, secret) })
	})
}

// holds reports whether a value is the password, or one or more addresses
// with it, written as it is or escaped.
func holds(value, pass string) bool {
	if value == pass || strings.Contains(value, ":"+pass+"@") || strings.Contains(value, "password="+pass) {
		return true
	}
	for _, unescape := range []func(string) (string, error){url.PathUnescape, url.QueryUnescape} {
		for _, part := range append(strings.Split(value, ","), value) {
			plain, err := unescape(part)
			if err != nil {
				plain = part
			}
			if strings.Contains(plain, ":"+pass+"@") || strings.Contains(plain, "password="+pass) {
				return true
			}
		}
	}
	return false
}

// run runs a database's tool with env as its whole environment.
func run(ctx context.Context, env []string, name string, args ...string) error {
	if _, err := exec.LookPath(name); err != nil {
		return fmt.Errorf("backup: %s is not on this server's PATH: install it (the database's client tools)", name)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("backup: %s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func gzipOnto(ctx context.Context, disk, from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	r, w := io.Pipe()
	// A disk that gives up before the end leaves the goroutine writing to
	// nobody: closing the reader ends it.
	defer func() { _ = r.Close() }()
	go func() {
		gz := gzip.NewWriter(w)
		_, err := io.Copy(gz, in)
		if err == nil {
			err = gz.Close()
		}
		w.CloseWithError(err)
	}()
	return storage.Use(disk).WriteStream(ctx, to, r)
}

// ours is the name of a backup, as dump and freeName make it. The first
// releases wrote the time without its milliseconds.
var ours = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-\d{6}(\.\d{3})?(` + byHand + `)?(_\d+)?\.(sqlite|pgdump|sql)\.gz$`)

// backups are the plugin's own files in the directory, newest first. What
// else is kept there is not the plugin's to count, offer or delete.
func (p *Plugin) backups(ctx context.Context) ([]string, error) {
	var out []string
	for f, err := range storage.Use(p.disk).Files(ctx, p.dir) {
		if err != nil {
			return nil, err
		}
		if ours.MatchString(path.Base(f)) {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	slices.Reverse(out)
	return out, nil
}

// prune deletes the backups past Keep, of those the button made or of the
// others.
func (p *Plugin) prune(ctx context.Context, manual bool) error {
	all, err := p.backups(ctx)
	if err != nil {
		return err
	}
	all = slices.DeleteFunc(all, func(f string) bool { return strings.Contains(path.Base(f), byHand) != manual })
	if len(all) <= p.keep {
		return nil
	}
	for _, f := range all[p.keep:] {
		if err := storage.Use(p.disk).Delete(ctx, f); err != nil {
			return err
		}
	}
	return nil
}
