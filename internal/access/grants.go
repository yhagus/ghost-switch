// Package access binds public aliases to reviewed SSH destinations.
package access

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/yhagus/ghost-switch/internal/ssh"
	"github.com/yhagus/ghost-switch/internal/store"
)

var Denied = errors.New("access denied")

type Grants struct {
	db     *sql.DB
	mu     sync.Mutex
	active map[int64]*watch
}

func New(db *sql.DB) *Grants {
	return &Grants{db: db, active: make(map[int64]*watch)}
}

// Resolve without holding a SQLite write lock. Generations are never reused,
// including when the same alias is approved again during resolution.
func (g *Grants) resolve(public string) (ssh.Destination, int64, error) {
	var local, expected string
	var generation int64
	err := g.db.QueryRow("SELECT local,fingerprint,generation FROM grants WHERE public=?", public).Scan(&local, &expected, &generation)
	if err != nil {
		return ssh.Destination{}, 0, Denied
	}
	path, err := store.SSHConfig(g.db)
	if err != nil {
		return ssh.Destination{}, 0, Denied
	}
	d, err := ssh.Resolve(path, local)
	if err != nil || store.Fingerprint(d) != expected {
		if _, err := g.db.Exec("DELETE FROM grants WHERE generation=?", generation); err != nil {
			return ssh.Destination{}, 0, Denied
		}
		return ssh.Destination{}, 0, Denied
	}
	var current int64
	if err := g.db.QueryRow("SELECT generation FROM grants WHERE public=?", public).Scan(&current); err != nil || current != generation {
		return ssh.Destination{}, 0, Denied
	}
	return d, generation, nil
}

type Grant struct {
	Public string
	Local  string
}

func (g *Grants) List(ctx context.Context) ([]string, error) {
	active, err := g.Active(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(active))
	for i, grant := range active {
		names[i] = grant.Public
	}
	return names, nil
}

// Active includes private host aliases for local review only.
func (g *Grants) Active(ctx context.Context) ([]Grant, error) {
	rows, err := g.db.QueryContext(ctx, "SELECT public FROM grants ORDER BY public")
	if err != nil {
		return nil, Denied
	}
	defer rows.Close()
	aliases := []string{}
	for rows.Next() {
		var alias string
		if rows.Scan(&alias) != nil {
			return nil, Denied
		}
		aliases = append(aliases, alias)
	}
	if rows.Err() != nil {
		return nil, Denied
	}
	valid := make([]Grant, 0, len(aliases))
	for _, alias := range aliases {
		if d, _, err := g.resolve(alias); err == nil {
			valid = append(valid, Grant{Public: alias, Local: d.Alias})
		}
	}
	return valid, nil
}

// Permit stays usable for checking retained results after a connection closes.
// It holds neither SSH configuration nor the connection context.
type Permit struct {
	grants     *Grants
	public     string
	generation int64
}

func (p Permit) Valid() bool {
	_, generation, err := p.grants.resolve(p.public)
	return err == nil && generation == p.generation
}

func (g *Grants) Acquire(public string) (ssh.Destination, Permit, error) {
	d, generation, err := g.resolve(public)
	return d, Permit{g, public, generation}, err
}

type watch struct {
	ctx   context.Context
	stop  context.CancelFunc
	users int
}

// Watch shares polling only while connections use this generation.
// Call the returned function to detach on every exit path.
func (p Permit) Watch(cancel context.CancelFunc) func() {
	g := p.grants
	g.mu.Lock()
	w := g.active[p.generation]
	if w == nil {
		ctx, stop := context.WithCancel(context.Background())
		w = &watch{ctx: ctx, stop: stop}
		g.active[p.generation] = w
		go p.monitor(w)
	}
	w.users++
	g.mu.Unlock()
	detach := context.AfterFunc(w.ctx, cancel)
	return func() {
		detach()
		g.mu.Lock()
		defer g.mu.Unlock()
		w.users--
		if w.users == 0 {
			delete(g.active, p.generation)
			w.stop()
		}
	}
}

func (p Permit) monitor(w *watch) {
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-w.ctx.Done():
			return
		case <-tick.C:
			if !p.Valid() {
				w.stop()
				return
			}
		}
	}
}
