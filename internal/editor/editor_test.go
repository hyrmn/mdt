package editor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func newTestEditor(t *testing.T, text string) *Editor {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatalf("initialize simulation screen: %v", err)
	}
	screen.SetSize(100, 30)
	t.Cleanup(screen.Fini)
	return &Editor{screen: screen, path: "test.md", buffer: NewBuffer(text)}
}

func TestFormatTableAtCursor(t *testing.T) {
	editor := newTestEditor(t, "before\nName|Value\n---|---:\nA|42\nafter")
	editor.buffer.SetCursor(Position{Line: 2})
	editor.formatTable()

	want := "before\n| Name | Value |\n| ---- | ----: |\n| A    | 42    |\nafter"
	if got := editor.buffer.Text(); got != want {
		t.Fatalf("formatted buffer =\n%s\nwant:\n%s", got, want)
	}
	if !editor.buffer.Dirty() {
		t.Fatal("formatting did not mark the buffer dirty")
	}
}

func TestFormatSelectedTable(t *testing.T) {
	editor := newTestEditor(t, "before\n| a | b |\n| --- | --- |\n| longer | c |\nafter")
	editor.buffer.SetCursor(Position{Line: 1})
	editor.buffer.ToggleMark()
	editor.buffer.SetCursor(Position{Line: 3})
	editor.handleKey(tcell.NewEventKey(tcell.KeyF6, 0, tcell.ModNone))

	want := "before\n| a      | b   |\n| ------ | --- |\n| longer | c   |\nafter"
	if got := editor.buffer.Text(); got != want {
		t.Fatalf("formatted buffer =\n%s\nwant:\n%s", got, want)
	}
	if _, ok := editor.buffer.Mark(); ok {
		t.Fatal("selection mark was not cleared")
	}
}

func TestFormatRejectsNonTable(t *testing.T) {
	editor := newTestEditor(t, "plain text")
	editor.formatTable()
	if got := editor.buffer.Text(); got != "plain text" {
		t.Fatalf("buffer changed to %q", got)
	}
	if editor.buffer.Dirty() {
		t.Fatal("failed formatting marked the buffer dirty")
	}
}

func altKey(r rune) *tcell.EventKey {
	return tcell.NewEventKey(tcell.KeyRune, r, tcell.ModAlt)
}

func TestAltNumberSetsAndTogglesHeading(t *testing.T) {
	editor := newTestEditor(t, "title\n## existing\nplain")

	editor.buffer.SetCursor(Position{Line: 0, Column: 2})
	editor.handleKey(altKey('1'))
	editor.buffer.SetCursor(Position{Line: 1})
	editor.handleKey(altKey('3'))
	editor.buffer.SetCursor(Position{Line: 2})
	editor.handleKey(altKey('2'))
	editor.handleKey(altKey('2'))

	want := "# title\n### existing\nplain"
	if got := editor.buffer.Text(); got != want {
		t.Fatalf("buffer =\n%s\nwant:\n%s", got, want)
	}
	if !editor.buffer.Dirty() {
		t.Fatal("heading change did not mark the buffer dirty")
	}
}

func TestAltBSurroundsSelection(t *testing.T) {
	editor := newTestEditor(t, "one two three")
	editor.buffer.SetCursor(Position{Column: 4})
	editor.buffer.ToggleMark()
	editor.buffer.SetCursor(Position{Column: 7})
	editor.handleKey(altKey('b'))

	if got, want := editor.buffer.Text(), "one **two** three"; got != want {
		t.Fatalf("buffer = %q, want %q", got, want)
	}
	start, end, ok := editor.buffer.Selection()
	if !ok || start.Column != 6 || end.Column != 9 {
		t.Fatalf("selection after wrap = %v, %v, %v; want columns 6..9", start, end, ok)
	}
}

func TestAltBSurroundsMultilineSelection(t *testing.T) {
	editor := newTestEditor(t, "first line\nsecond line")
	editor.buffer.SetCursor(Position{Line: 0, Column: 6})
	editor.buffer.ToggleMark()
	editor.buffer.SetCursor(Position{Line: 1, Column: 6})
	editor.handleKey(altKey('`'))

	want := "first `line\nsecond` line"
	if got := editor.buffer.Text(); got != want {
		t.Fatalf("buffer =\n%s\nwant:\n%s", got, want)
	}
}

func TestAltSurroundWithoutSelectionInsertsMarker(t *testing.T) {
	for _, test := range []struct {
		key  rune
		want string
	}{
		{'b', "ab**"},
		{'i', "ab_"},
		{'`', "ab`"},
	} {
		editor := newTestEditor(t, "ab")
		editor.buffer.SetCursor(Position{Column: 2})
		editor.handleKey(altKey(test.key))
		if got := editor.buffer.Text(); got != test.want {
			t.Errorf("Alt+%c buffer = %q, want %q", test.key, got, test.want)
		}
	}
}

func TestF7WrapsSelectionLikeAltBacktick(t *testing.T) {
	editor := newTestEditor(t, "use code here")
	editor.buffer.SetCursor(Position{Column: 4})
	editor.buffer.ToggleMark()
	editor.buffer.SetCursor(Position{Column: 8})
	editor.handleKey(tcell.NewEventKey(tcell.KeyF7, 0, tcell.ModNone))

	if got, want := editor.buffer.Text(), "use `code` here"; got != want {
		t.Fatalf("buffer = %q, want %q", got, want)
	}
}

func TestSaveAndUnsavedExit(t *testing.T) {
	editor := newTestEditor(t, "before")
	editor.path = filepath.Join(t.TempDir(), "note.md")
	editor.buffer.InsertRune('!')

	editor.handleKey(tcell.NewEventKey(tcell.KeyCtrlX, 0, tcell.ModNone))
	if !editor.confirmQuit || editor.quit {
		t.Fatal("unsaved exit did not request confirmation")
	}
	editor.handleKey(tcell.NewEventKey(tcell.KeyCtrlS, 0, tcell.ModNone))
	if !editor.quit || editor.confirmQuit {
		t.Fatal("save-and-exit did not exit cleanly")
	}
	contents, err := os.ReadFile(editor.path)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if got, want := string(contents), "!before"; got != want {
		t.Fatalf("saved contents = %q, want %q", got, want)
	}
}

func TestDrawShowsBoldHintAndKeepsMarkers(t *testing.T) {
	editor := newTestEditor(t, "**bold**")
	editor.draw()

	for x, want := range []rune("**bold**") {
		cell, _, _, _ := editor.screen.GetContent(x, 1)
		if cell != want {
			t.Errorf("cell %d = %q, want %q", x, cell, want)
		}
	}
	_, _, attributes := mustCellStyle(t, editor.screen, 2, 1)
	if attributes&tcell.AttrBold == 0 {
		t.Fatal("text inside ** markers is not bold")
	}
}

func mustCellStyle(t *testing.T, screen tcell.Screen, x, y int) (tcell.Color, tcell.Color, tcell.AttrMask) {
	t.Helper()
	_, style, _ := screen.Get(x, y)
	foreground, background, attributes := style.Decompose()
	return foreground, background, attributes
}
