package backup

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/storage"
)

// dump copies the database into a temporary file, gzips it onto the disk
// and returns its path there.
func (p *Plugin) dump(ctx context.Context) (string, error) {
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
		source, pass, err := postgresURL(databaseURL(ctx))
		if err != nil {
			return "", err
		}
		var env []string
		if pass != "" {
			file := filepath.Join(tmp, "pgpass")
			if err := os.WriteFile(file, []byte(pgpass(pass)), 0o600); err != nil {
				return "", err
			}
			env = []string{"PGPASSFILE=" + file}
		}
		if err := run(ctx, env, "pg_dump", "--format=custom", "--no-owner", "--file="+raw, source); err != nil {
			return "", err
		}
	case db.MySQL, db.MariaDB:
		ext = "sql"
		args, pass, err := mysqlArgs(databaseURL(ctx))
		if err != nil {
			return "", err
		}
		if pass != "" {
			// mysqldump reads an option file only when it comes first.
			file := filepath.Join(tmp, "my.cnf")
			if err := os.WriteFile(file, []byte(mysqlOptions(pass)), 0o600); err != nil {
				return "", err
			}
			args = append([]string{"--defaults-extra-file=" + file}, args...)
		}
		if err := run(ctx, nil, "mysqldump", append(args, "--single-transaction", "--routines", "--result-file="+raw)...); err != nil {
			return "", err
		}
	default:
		return "", fmt.Errorf("backup: no way to back up a %s database", conn.Dialect())
	}

	path, err := p.freeName(ctx, stamp(date.Now(ctx)), ext)
	if err != nil {
		return "", err
	}
	if err := gzipOnto(ctx, p.disk, raw, path); err != nil {
		return "", err
	}
	return path, nil
}

func databaseURL(ctx context.Context) string {
	cfg := config.From(ctx).Database
	if c, ok := cfg.Connections[cfg.Default]; ok && c.URL != "" {
		return c.URL
	}
	return cfg.URL
}

// postgresURL is the address for pg_dump without its password, which the
// dump hands over in a password file: every user of the server can read a
// command line, and on some systems another process's environment.
func postgresURL(raw string) (string, string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		// The error would quote the address, password included.
		return "", "", errors.New("backup: the PostgreSQL URL cannot be read")
	}
	pass, _ := u.User.Password()
	if pass != "" {
		u.User = url.User(u.User.Username())
	}
	q := u.Query()
	if p := q.Get("password"); p != "" {
		pass = p
		q.Del("password")
		u.RawQuery = q.Encode()
	}
	return u.String(), pass, nil
}

// pgpass is a password file (PGPASSFILE) that gives pass to any server,
// database and user: the address on the command line names them.
func pgpass(pass string) string {
	return "*:*:*:*:" + strings.NewReplacer(`\`, `\\`, ":", `\:`).Replace(pass) + "\n"
}

// mysqlArgs turns mysql://user:pass@host:port/db into mysqldump's options
// and the password, which the dump hands over in an option file.
func mysqlArgs(raw string) ([]string, string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, "", errors.New("backup: the MySQL URL cannot be read")
	}
	args := []string{"--host=" + u.Hostname()}
	if port := u.Port(); port != "" {
		args = append(args, "--port="+port)
	}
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
		path := p.dir + "/" + name + "." + ext + ".gz"
		taken, err := disk.Exists(ctx, path)
		if err != nil || !taken {
			return path, err
		}
	}
}

func run(ctx context.Context, env []string, name string, args ...string) error {
	if _, err := exec.LookPath(name); err != nil {
		return fmt.Errorf("backup: %s is not on this server's PATH: install it (the database's client tools)", name)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), env...)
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

// backups are the files in the directory, newest first.
func (p *Plugin) backups(ctx context.Context) ([]string, error) {
	var out []string
	for f, err := range storage.Use(p.disk).Files(ctx, p.dir) {
		if err != nil {
			return nil, err
		}
		if strings.HasSuffix(f, ".gz") {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	slices.Reverse(out)
	return out, nil
}

func (p *Plugin) prune(ctx context.Context) error {
	all, err := p.backups(ctx)
	if err != nil || len(all) <= p.keep {
		return err
	}
	for _, f := range all[p.keep:] {
		if err := storage.Use(p.disk).Delete(ctx, f); err != nil {
			return err
		}
	}
	return nil
}
