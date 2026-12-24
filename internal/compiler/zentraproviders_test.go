package compiler

import (
	"testing"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// TestZentraProviderListsRule types the lists of providers that a Zentra
// module writes, and leaves other arrays as they are.
func TestZentraProviderListsRule(t *testing.T) {
	src := `
const handlers = [CreateTaskCommandHandler, ListTaskQueryHandler] as const
export const tasksProviders = [TaskRepositoryAdapter, ...handlers, ...clockProviders] as const
export const objectProviders = [{ provide: "a", useValue: 1 }]
const shapes = [Circle, Square]
export const mixedProviders = [TaskRepositoryAdapter, ...helpers()]
const config = { providers: moduleList }
const moduleList = [Adapter]
const plain = [{ provide: "a", label: "x" }]
export const sharedHandlers = [CreateNoteCommandHandler, ClearNotesCommandHandler] as const
export const notesProviders = [NoteRepositoryAdapter, ...sharedHandlers] as const
const readHandlers = [GetNoteQueryHandler, ListNoteQueryHandler] as const
export const readProviders = [...readHandlers] as const
const handlerNames = readHandlers.map((h) => h.name)
`
	typedIn := func(zentra bool) map[string]bool {
		f, d := syntax.Parse("p.ts", []byte(src))
		if d.HasErrors() {
			t.Fatal(d.String())
		}
		zentraProviderLists(f, zentra)
		out := map[string]bool{}
		for _, s := range f.Stmts {
			if v, ok := s.(*syntax.VarStmt); ok && v.Type != nil {
				out[v.Name] = true
			}
		}
		return out
	}
	for _, c := range []struct {
		zentra bool
		want   []string
	}{
		// A list of handlers exported, or read other than as spread, keeps
		// its own type: commandHandlers spreads it too.
		{true, []string{"handlers", "tasksProviders", "objectProviders", "moduleList", "notesProviders", "readProviders"}},
		// Not of a Zentra package: only what holds a provider object, or
		// is set as providers, and what such a list spreads.
		{false, []string{"objectProviders", "moduleList"}},
	} {
		got := typedIn(c.zentra)
		if len(got) != len(c.want) {
			t.Errorf("zentra=%v: typed %v, want %v", c.zentra, got, c.want)
		}
		for _, n := range c.want {
			if !got[n] {
				t.Errorf("zentra=%v: %s not typed (typed %v)", c.zentra, n, got)
			}
		}
	}
}
