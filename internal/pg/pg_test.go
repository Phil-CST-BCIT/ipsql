package pg

import (
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestConnStringRoundTrip(t *testing.T) {
	tests := []struct {
		name, host, db, user string
		port                 int
	}{
		{"plain", "localhost", "app", "bob", 5432},
		{"space in dbname", "localhost", "my db", "bob", 5433},
		{"keyword injection", "localhost", "app host=evil.example", "bob sslmode=disable", 5432},
		{"quotes and backslashes", "db.internal", `it's`, `dom\user`, 6543},
		{"unicode", "localhost", "données", "José", 5432},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg, err := pgx.ParseConfig(connString(test.host, test.db, test.user, test.port))
			if err != nil {
				t.Fatalf("ParseConfig: %v", err)
			}
			if cfg.Host != test.host || cfg.Database != test.db || cfg.User != test.user || int(cfg.Port) != test.port {
				t.Fatalf("got host=%q db=%q user=%q port=%d; want %q %q %q %d",
					cfg.Host, cfg.Database, cfg.User, cfg.Port, test.host, test.db, test.user, test.port)
			}
		})
	}
}

func TestConnStringKeepsPreferSSL(t *testing.T) {
	cfg, err := pgx.ParseConfig(connString("localhost", "app", "bob", 5432))
	if err != nil {
		t.Fatal(err)
	}
	// sslmode=prefer tries TLS first, then falls back to plaintext.
	if cfg.TLSConfig == nil || len(cfg.Fallbacks) == 0 || cfg.Fallbacks[0].TLSConfig != nil {
		t.Fatalf("expected TLS with a plaintext fallback, got TLS=%v fallbacks=%d", cfg.TLSConfig != nil, len(cfg.Fallbacks))
	}
}
