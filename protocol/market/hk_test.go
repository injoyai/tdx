package market

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
)

func TestHongKongProbeCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lookup := InstrumentLookup{Prefix: "hk", Code: "98991", Exchanges: []Exchange{ExchangeHK, ExchangeHKFund}, owner: &hk{}}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			_, err := lookup.Probe(ctx, func(Instrument) (bool, error) {
				<-ctx.Done()
				return false, ctx.Err()
			})
			if !errors.Is(err, context.Canceled) {
				t.Error(err)
			}
		}()
		synctest.Wait()
		calls := 0
		go func() {
			got, err := lookup.Probe(t.Context(), func(i Instrument) (bool, error) {
				calls++
				return i.Exchange == ExchangeHKFund, nil
			})
			if err != nil || got.Exchange != ExchangeHKFund {
				t.Error(got, err)
			}
		}()
		synctest.Wait()
		if calls != 0 {
			t.Fatal("duplicate probe while the first connection is active")
		}
		cancel()
		synctest.Wait()
		if calls != 2 {
			t.Fatal("waiting connection must check both candidates", calls)
		}
	})
}

func TestHongKongReloadDuringProbe(t *testing.T) {
	m := &hk{}
	l := InstrumentLookup{Prefix: "hk", Code: "98991", Exchanges: []Exchange{ExchangeHK, ExchangeHKFund}, owner: m}
	dir := t.TempDir()
	_, err := l.Probe(t.Context(), func(i Instrument) (bool, error) {
		if i.Exchange == ExchangeHK {
			return true, m.configureStore(newFileStore(dir))
		}
		return false, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := l.Probe(t.Context(), func(i Instrument) (bool, error) { return i.Exchange == ExchangeHKFund, nil })
	if err != nil || got.Exchange != ExchangeHKFund {
		t.Fatal("probe started before reload populated new cache", got, err)
	}
}

func TestHongKongProbePersistence(t *testing.T) {
	dir := t.TempDir()
	m := &hk{}
	if err := m.configureStore(newFileStore(dir)); err != nil {
		t.Fatal(err)
	}
	lookup := func(m *hk, code string) InstrumentLookup {
		return InstrumentLookup{Prefix: "hk", Code: code, Exchanges: []Exchange{ExchangeHK, ExchangeHKFund}, owner: m}
	}
	var wg sync.WaitGroup
	want := map[string]Exchange{"98991": ExchangeHK, "98992": ExchangeHKFund, "98993": ExchangeHK}
	for code, exchange := range want {
		wg.Go(func() {
			i, err := lookup(m, code).Probe(t.Context(), func(i Instrument) (bool, error) {
				return i.Exchange == exchange, nil
			})
			if err != nil || i.Exchange != exchange {
				t.Error(i, err)
			}
		})
	}
	wg.Wait()
	restarted := &hk{}
	if err := restarted.configureStore(newFileStore(dir)); err != nil {
		t.Fatal(err)
	}
	noQuery := func(Instrument) (bool, error) { return false, errors.New("unexpected probe") }
	for code, ex := range want {
		i, err := lookup(restarted, code).Probe(t.Context(), noQuery)
		known, ok := restarted.knownExchange(code)
		if err != nil || i.Exchange != ex || !ok || known != ex {
			t.Fatal("lost a shared assignment", i, err)
		}
	}

	badDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(badDir, "hk.json"), []byte(`{"98991":27}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := restarted.configureStore(newFileStore(badDir)); err == nil {
		t.Fatal("accepted invalid cache")
	}
	if i, err := lookup(restarted, "98991").Probe(t.Context(), noQuery); err != nil || i.Exchange != ExchangeHK {
		t.Fatal("failed reload changed active cache", i, err)
	}
}

func TestHongKongProbeWriteFailure(t *testing.T) {
	dir := t.TempDir()
	m := &hk{}
	if err := m.configureStore(newFileStore(dir)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "hk.json"), 0700); err != nil {
		t.Fatal(err)
	}
	l := InstrumentLookup{Prefix: "hk", Code: "98991", Exchanges: []Exchange{ExchangeHK, ExchangeHKFund}, owner: m}
	calls := 0
	for range 2 {
		i, err := l.Probe(t.Context(), func(i Instrument) (bool, error) {
			calls++
			return i.Exchange == ExchangeHK, nil
		})
		if err != nil || i.Exchange != ExchangeHK {
			t.Fatal(i, err)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || !entries[0].IsDir() || calls != 2 {
		t.Fatal("failed write should retain memory only and remove temp files", entries, calls, err)
	}
}

func TestHongKongAssignmentMigration(t *testing.T) {
	dir := t.TempDir()
	legacy := map[string]string{
		"hk-probes.json":      `{"98991":31,"98992":49}`,
		"hk-instruments.json": `{"98991":49,"98993":31}`,
	}
	for file, content := range legacy {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	m := &hk{}
	if err := m.configureStore(newFileStore(dir)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "hk.json")); !os.IsNotExist(err) {
		t.Fatal("loading old files must be read-only", err)
	}
	if ex, ok := m.knownExchange("98991"); !ok || ex != ExchangeHKFund {
		t.Fatal("legacy import must override legacy probe", ex, ok)
	}
	if err := m.importAssignments([]Instrument{{Exchange: ExchangeHKFund, Code: "98991"}}); err != nil {
		t.Fatal(err)
	}
	for file, content := range legacy {
		if b, err := os.ReadFile(filepath.Join(dir, file)); err != nil || string(b) != content {
			t.Fatal("legacy file changed", file, err)
		}
	}
	if err := m.importAssignments([]Instrument{{Exchange: ExchangeHK, Code: "98991"}}); err != nil {
		t.Fatal(err)
	}
	restarted := &hk{}
	if err := restarted.configureStore(newFileStore(dir)); err != nil {
		t.Fatal(err)
	}
	for code, want := range map[string]Exchange{"98991": ExchangeHK, "98992": ExchangeHKFund, "98993": ExchangeHK} {
		if ex, ok := restarted.knownExchange(code); !ok || ex != want {
			t.Fatal("unexpected migrated route", code, ex, ok)
		}
	}
}

func TestHongKongInMemoryAssignments(t *testing.T) {
	m := &hk{}
	l := InstrumentLookup{Prefix: "hk", Code: "98991", Exchanges: []Exchange{ExchangeHK, ExchangeHKFund}, owner: m}
	if _, err := l.Probe(t.Context(), func(i Instrument) (bool, error) { return i.Exchange == ExchangeHK, nil }); err != nil {
		t.Fatal(err)
	}
	if ex, ok := m.knownExchange(l.Code); !ok || ex != ExchangeHK {
		t.Fatal(ex, ok)
	}
	if err := m.importAssignments([]Instrument{{Exchange: ExchangeHKFund, Code: l.Code}}); err != nil {
		t.Fatal(err)
	}
	if ex, ok := m.knownExchange(l.Code); !ok || ex != ExchangeHKFund {
		t.Fatal(ex, ok)
	}
}
