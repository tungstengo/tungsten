package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"
	"go.laravel.com/web"
)

// A backup the disk refuses leaves no goroutine behind: one a day would
// pile up for as long as the disk is full or misconfigured.
func TestARefusedBackupLeavesNothingRunning(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{}, laraveltest.FakeDisk("local"))
	from := filepath.Join(t.TempDir(), "dump")
	if err := os.WriteFile(from, make([]byte, 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	// A file where the directory should be: the disk cannot write below it.
	if err := storage.Use("local").Put(client.Context(), "backups", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := gzipOnto(client.Context(), "local", from, "backups/a.gz"); err == nil {
		t.Fatal("the disk took the backup")
	}
	running := func() bool {
		buf := make([]byte, 1<<20)
		return strings.Contains(string(buf[:runtime.Stack(buf, true)]), "gzipOnto.func")
	}
	for deadline := time.Now().Add(5 * time.Second); running(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the goroutine that packs the backup still runs")
		}
	}
}

// Neither database's password is on the command line, where every user of
// the server could read it, nor in the environment, which some systems show
// to other users too: each goes in a file only its owner reads.
func TestPasswordsStayOffTheCommandLine(t *testing.T) {
	for raw, want := range map[string]string{
		"postgres://app:s3cr%40t@db:5432/shop?sslmode=require":     "postgres://app@db:5432/shop?sslmode=require",
		"postgres://app@db/shop?password=s3cr%40t&sslmode=disable": "postgres://app@db/shop?sslmode=disable",
	} {
		got, pass, _, err := postgresURL(raw)
		if err != nil || got != want || pass != "s3cr@t" {
			t.Errorf("postgresURL(%q) = %q, %q, %v", raw, got, pass, err)
		}
	}
	if got, pass, _, err := postgresURL("postgres://postgres@127.0.0.1/laravel"); err != nil || got != "postgres://postgres@127.0.0.1/laravel" || pass != "" {
		t.Errorf("without a password: %q, %q, %v", got, pass, err)
	}
	if _, _, _, err := postgresURL("postgres://app:s3cret@db:port/shop"); err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("a broken address: %v", err)
	}

	args, pass, err := mysqlArgs("mysql://root:s3cr%40t@db:3307/shop")
	if err != nil || !slices.Equal(args, []string{"--host=db", "--port=3307", "--protocol=TCP", "--user=root", "shop"}) || pass != "s3cr@t" {
		t.Errorf("mysqlArgs = %q, %q, %v", args, pass, err)
	}
	// "localhost" alone would be a Unix socket, another server's perhaps; the
	// app itself always goes over TCP, to 3306 if the address names no port.
	if args, _, err := mysqlArgs("mysql://root@localhost/shop"); err != nil || !slices.Equal(args, []string{"--host=localhost", "--port=3306", "--protocol=TCP", "--user=root", "shop"}) {
		t.Errorf("mysqlArgs for localhost = %q, %v", args, err)
	}
	if _, _, err := mysqlArgs("nonsense"); err == nil {
		t.Error("an address without a host was taken")
	}
}

// The tool's environment has the app's, but for what holds the password: a
// process's environment can be read by others on some systems.
func TestPasswordsStayOutOfTheEnvironment(t *testing.T) {
	keep := []string{"PATH=/usr/bin:/home/s3cr@t/bin", "HOME=/home/app", "PGSSLROOTCERT=/etc/ca.pem", "READ_URL=postgres://app:other@db/shop", "EMPTY="}
	drop := []string{
		"DATABASE_URL=postgres://app:s3cr%40t@db:5432/shop?sslmode=require",
		"OLD_URL=postgres://app@db/shop?password=s3cr%40t",
		"DB_PASSWORD=s3cr@t", "DSN=app:s3cr@t@tcp(db:3306)/shop", "PGCONN=host=db user=app password=s3cr@t",
		// Several addresses in one, another way to escape, and a password of
		// the tool's own, which it would try instead of the file's.
		"DB_READ_HOSTS=replica-1,postgres://reader:other@replica-2/shop", "REPLICAS=replica-1,postgres://app:s3cr%40t@replica-2/shop",
		"LOWER=postgres://app:%733cr%40t@db/shop", "PGPASSWORD=another", "MYSQL_PWD=another",
	}
	if got := withoutPassword(slices.Concat(drop, keep), "s3cr@t"); !slices.Equal(got, keep) {
		t.Errorf("the tool's environment is %q, want %q", got, keep)
	}
	// A password that looks escaped itself, written as it is and escaped.
	drop = []string{"DSN=app:50%25off@tcp(db:3306)/shop", "PGCONN=host=db user=app password=50%25off", "OLD_URL=postgres://app:50%2525off@db/shop"}
	if got := withoutPassword(slices.Concat(drop, keep), "50%25off"); !slices.Equal(got, keep) {
		t.Errorf("with a password like an escaped one, the tool's environment is %q, want %q", got, keep)
	}
	// A server that signs the tools in by itself goes on doing so.
	if got := withoutPassword([]string{"DATABASE_URL=postgres://app@db/shop", "PGPASSWORD=own", "EMPTY="}, ""); !slices.Equal(got, []string{"PGPASSWORD=own", "EMPTY="}) {
		t.Errorf("without a password, the environment is %q", got)
	}

	t.Setenv("DATABASE_URL", "postgres://app:s3cr%40t@db/shop")
	t.Setenv("BACKUP_TEST_PRINTS", "1")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	err = run(t.Context(), withoutPassword(os.Environ(), "s3cr@t"), self, "-test.run=^TestPrintsItsEnvironment$")
	if err == nil || !strings.Contains(err.Error(), "BACKUP_TEST_PRINTS=1") || strings.Contains(err.Error(), "s3cr") {
		t.Errorf("the tool ran with %v", err)
	}
}

// A password the app asks for at each connection, as a short-lived token is,
// is asked for the backup too, for the same server and user.
func TestTheAppsPasswordCallbackSignsTheBackupIn(t *testing.T) {
	var asked []config.PasswordRequest
	conn := func(url string) config.Connection {
		return config.Connection{URL: url, Password: func(_ context.Context, req config.PasswordRequest) (string, error) {
			asked = append(asked, req)
			return "t0ken", nil
		}}
	}
	env := []string{"HOME=/home/app", "DATABASE_URL=postgres://app:old@db/shop", "PGPASSWORD=old"}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	dir := t.TempDir()
	source, got, err := postgresLogin(t.Context(), conn("postgres://app:old@db:5433/shop?sslmode=require"), env, dir)
	if err != nil || source != "postgres://app@db:5433/shop?sslmode=require" || !slices.Equal(got, []string{"HOME=/home/app", "PGPASSFILE=" + filepath.Join(dir, "pgpass")}) {
		t.Errorf("postgresLogin = %q, %q, %v", source, got, err)
	}
	if file := read(filepath.Join(dir, "pgpass")); file != "*:*:*:*:t0ken\n" {
		t.Errorf("the password file is %q", file)
	}
	// Nothing tells mysqldump to send the password as it is: without TLS, which
	// it does not insist on by itself, anybody on the way could read it.
	args, got, err := mysqlLogin(t.Context(), conn("mysql://app@db/shop?tls=true&allowCleartextPasswords=true"), env, dir)
	if err != nil || !slices.Equal(args, []string{"--defaults-extra-file=" + filepath.Join(dir, "my.cnf"), "--host=db", "--port=3306", "--protocol=TCP", "--user=app", "shop"}) ||
		!slices.Equal(got, []string{"HOME=/home/app"}) {
		t.Errorf("mysqlLogin = %q, %q, %v", args, got, err)
	}
	if file := read(filepath.Join(dir, "my.cnf")); !strings.Contains(file, `password="t0ken"`) {
		t.Errorf("the option file is %q", file)
	}
	if want := []config.PasswordRequest{{Host: "db", Port: 5433, Username: "app"}, {Host: "db", Port: 3306, Username: "app"}}; !slices.Equal(asked, want) {
		t.Errorf("the app was asked %+v, want %+v", asked, want)
	}

	failing := config.Connection{URL: "postgres://app@db/shop", Password: func(context.Context, config.PasswordRequest) (string, error) { return "", errors.New("no token") }}
	if _, _, err := postgresLogin(t.Context(), failing, env, dir); !errors.Is(err, db.ErrPassword) || !strings.Contains(err.Error(), "no token") {
		t.Errorf("a callback that fails: %v", err)
	}
}

// The password of the client's key goes in a file as the user's does.
func TestTheKeysPasswordStaysOffTheCommandLine(t *testing.T) {
	dir := t.TempDir()
	// PGPASSWORD is the user's here: the address has none.
	env := []string{"HOME=/home/app", "KEY_PASS=k3y", "PGPASSWORD=own"}
	source, got, err := postgresLogin(t.Context(), config.Connection{URL: "postgres://app@db/shop?sslkey=app.key&sslpassword=k3y"}, env, dir)
	if err != nil || source != "postgres://app@db/shop?service=tungsten_backup&sslkey=app.key" || !slices.Equal(got, []string{"HOME=/home/app", "PGPASSWORD=own", "PGSERVICEFILE=" + filepath.Join(dir, "pgservice")}) {
		t.Errorf("postgresLogin = %q, %q, %v", source, got, err)
	}
	if file, err := os.ReadFile(filepath.Join(dir, "pgservice")); err != nil || string(file) != "[tungsten_backup]\nsslpassword=k3y\n" {
		t.Errorf("the service file is %q, %v", file, err)
	}
	// To pg_dump a "+" is a plus: a space has to stay "%20".
	spaced := "postgres://app@db/shop?options=-c%20search_path%3Dshop&sslkey=my%20keys%2Fa%2Bb.key&sslpassword=k3y"
	if source, _, err := postgresLogin(t.Context(), config.Connection{URL: spaced}, env, dir); err != nil || source != "postgres://app@db/shop?options=-c%20search_path%3Dshop&service=tungsten_backup&sslkey=my%20keys%2Fa%2Bb.key" {
		t.Errorf("with spaces in the address: %q, %v", source, err)
	}
	if _, _, err := postgresLogin(t.Context(), config.Connection{URL: "postgres://app@db/shop?service=own&sslpassword=k3y"}, env, dir); err == nil || strings.Contains(err.Error(), "k3y") {
		t.Errorf("beside a service of the app's own: %v", err)
	}
	if _, _, err := postgresLogin(t.Context(), config.Connection{URL: "postgres:///shop?sslpassword=k3y"}, append(env, "PGSERVICE=own"), dir); err == nil || strings.Contains(err.Error(), "k3y") {
		t.Errorf("beside a service the environment names: %v", err)
	}
}

// The connection named as the default one brings its own password callback.
func TestTheBackupIsOfTheDefaultConnection(t *testing.T) {
	token := func(context.Context, config.PasswordRequest) (string, error) { return "t0ken", nil }
	ctx := laraveltest.New(t, laravel.Options{}).Context()
	for _, c := range []struct {
		database config.Database
		want     string
		callback bool
	}{
		{config.Database{Connection: config.Connection{URL: "postgres://db/shop", Password: token}}, "postgres://db/shop", true},
		{config.Database{Default: "main", Connection: config.Connection{URL: "postgres://db/shop"}, Connections: map[string]config.Connection{"main": {URL: "postgres://main/shop", Password: token}}}, "postgres://main/shop", true},
		{config.Database{Default: "main", Connection: config.Connection{URL: "postgres://db/shop"}, Connections: map[string]config.Connection{"main": {}}}, "postgres://db/shop", false},
	} {
		config.From(ctx).Database = c.database
		if got := connection(ctx); got.URL != c.want || (got.Password != nil) != c.callback {
			t.Errorf("connection = %q with a callback %v, want %q and %v", got.URL, got.Password != nil, c.want, c.callback)
		}
	}
}

// TestPrintsItsEnvironment is the tool of the test above: it says what it was
// given, and fails, as run tells only what a failed tool wrote.
func TestPrintsItsEnvironment(t *testing.T) {
	if os.Getenv("BACKUP_TEST_PRINTS") == "" {
		t.Skip("run by TestPasswordsStayOutOfTheEnvironment")
	}
	t.Fatal(strings.Join(os.Environ(), "\n"))
}

// A password with the files' own special characters reads back as itself.
func TestPasswordFilesQuoteEveryCharacter(t *testing.T) {
	pass := `a:b\c"d e#f;g` + "\th"
	if got, want := pgpass(pass), `*:*:*:*:a\:b\\c"d e#f;g`+"\th\n"; got != want {
		t.Errorf("pgpass = %q, want %q", got, want)
	}
	if got, want := mysqlOptions(pass), "[client]\npassword=\"a:b\\\\c\\\"d e#f;g\\th\"\n"; got != want {
		t.Errorf("mysqlOptions = %q, want %q", got, want)
	}
}

// Two backups of the same moment keep apart, and the later sorts as newer.
func TestBackupsOfOneMomentKeepApart(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{}, laraveltest.FakeDisk("local"))
	p := New()
	first, err := p.freeName(client.Context(), "2026-12-20-101010.123", "sql")
	if err != nil || first != "backups/2026-12-20-101010.123.sql.gz" {
		t.Fatalf("first = %q, %v", first, err)
	}
	if err := storage.Use("local").Put(client.Context(), first, []byte("x")); err != nil {
		t.Fatal(err)
	}
	second, err := p.freeName(client.Context(), "2026-12-20-101010.123", "sql")
	if err != nil || second != "backups/2026-12-20-101010.123_2.sql.gz" {
		t.Fatalf("second = %q, %v", second, err)
	}
	if err := storage.Use("local").Put(client.Context(), second, []byte("y")); err != nil {
		t.Fatal(err)
	}
	all, err := p.backups(client.Context())
	if err != nil || !slices.Equal(all, []string{second, first}) {
		t.Errorf("newest first = %q, %v", all, err)
	}
	if got := stamp(time.Date(2026, 12, 20, 10, 10, 10, 123_456_789, time.UTC)); got != "2026-12-20-101010.123" {
		t.Errorf("stamp = %q", got)
	}
}

func TestAMissingToolIsNamed(t *testing.T) {
	if err := run(t.Context(), nil, "no-such-dump-tool"); err == nil || !strings.Contains(err.Error(), "no-such-dump-tool is not on this server's PATH") {
		t.Errorf("run = %v", err)
	}
}

func TestOptions(t *testing.T) {
	asked := false
	p := New().Disk("s3").At("03:30").Can(func(*web.Request) error { asked = true; return nil })
	if p.disk != "s3" || p.at != "03:30" || p.can(nil) != nil || !asked {
		t.Errorf("the options were not kept: %+v", p)
	}
}

func TestSizesAndAges(t *testing.T) {
	for n, want := range map[int64]string{512: "512 B", 72 << 10: "72 KB", 5 << 20: "5.0 MB", 3 << 30: "3.0 GB"} {
		if got := size(n); got != want {
			t.Errorf("size(%d) = %q, want %q", n, got, want)
		}
	}
	ctx := laraveltest.New(t, laravel.Options{}).Context()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	for d, want := range map[time.Duration]string{time.Second: "just now", 5 * time.Minute: "5 min ago", 30 * time.Hour: "30 h ago", 72 * time.Hour: "3 d ago"} {
		if got := ago(ctx, now, now.Add(-d)); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}
