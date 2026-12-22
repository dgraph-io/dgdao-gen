package movies_test

import (
	"errors"
	"testing"
	"time"

	"github.com/dgraph-io/dgdao"
	"github.com/dgraph-io/dgdao-gen/cmd/dgdao-gen/internal/parser/testdata/movies"
	"github.com/dgraph-io/dgdao-gen/cmd/dgdao-gen/internal/parser/testdata/movies/schema"
	"github.com/dgraph-io/dgo/v250"
)

type unavailableClient struct {
	dgdao.Client
	err error
}

func (c unavailableClient) DgraphClient() (*dgo.Dgraph, func(), error) {
	return nil, nil, c.err
}

func TestPatchClientError(t *testing.T) {
	want := errors.New("connection unavailable")
	client := schema.NewClient(unavailableClient{err: want})
	if err := client.PatchFilm("0x1").SetName("after").Apply(t.Context()); !errors.Is(err, want) {
		t.Fatalf("expected client error, got %v", err)
	}
}

func TestAtomicPatch(t *testing.T) {
	ctx := t.Context()
	conn := newConn(t)
	client := movies.NewClient(conn)
	keep, remove := &schema.Director{Name: "one"}, &schema.Director{Name: "two"}
	date := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	film := &schema.Film{Name: "before", Tagline: "old", InitialReleaseDate: date, Directors: []*schema.Director{keep, remove}}
	if err := client.Film.Insert(ctx, movies.NewFilmWithRecord(film)); err != nil {
		t.Fatal(err)
	}
	if err := client.PatchFilm(film.UID).SetName("invalid").RemoveDirectors(keep.UID, "").Apply(ctx); err == nil {
		t.Fatal("accepted an empty target UID")
	}
	if err := schema.NewClient(conn).PatchFilm(film.UID).SetName("conflict").ClearName().Apply(ctx); err == nil {
		t.Fatal("accepted a conflicting set and clear")
	}
	before, err := client.Film.Get(ctx, film.UID)
	if err != nil || before == nil || before.Name() != "before" || before.Tagline() != "old" || len(before.Record().Directors) != 2 {
		t.Fatalf("invalid patch changed the film: %+v, %v", before, err)
	}
	if err := client.PatchFilm(film.UID).SetName("after").ClearTagline().RemoveDirectors(remove.UID).Apply(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := client.Film.Get(ctx, film.UID)
	if err != nil {
		t.Fatal(err)
	}
	r := got.Record()
	if r.Name != "after" || r.Tagline != "" || !r.InitialReleaseDate.Equal(date) || len(r.Directors) != 1 || r.Directors[0].UID != keep.UID {
		t.Fatalf("unexpected film after patch: %+v", r)
	}
	assertTagline := func(present bool) {
		t.Helper()
		films, err := client.Film.Query(ctx).Filter("has(tagline)").Nodes()
		if err != nil || (len(films) > 0) != present {
			t.Fatalf("want has(tagline) = %t, got %d films, %v", present, len(films), err)
		}
	}
	assertTagline(false)
	if err := client.PatchFilm(film.UID).SetTagline("").Apply(ctx); err != nil {
		t.Fatal(err)
	}
	assertTagline(true)
}
