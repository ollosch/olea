package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase"
)

func newImportTestApp(t *testing.T) *pocketbase.PocketBase {
	t.Helper()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir(), HideStartBanner: true})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })
	return app
}

func runADND2EImport(t *testing.T, app *pocketbase.PocketBase, args ...string) (string, error) {
	t.Helper()
	command := newADND2EImportCommand(app)
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetErr(&output)
	command.SetArgs(args)
	err := command.Execute()
	return output.String(), err
}

func writeImportFile(t *testing.T, name, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func catalogRecordCount(t *testing.T, app *pocketbase.PocketBase) int {
	t.Helper()
	records, err := app.FindRecordsByFilter("catalog", "id != ''", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return len(records)
}

func TestADND2EImportReportsSpellParserErrors(t *testing.T) {
	validIndex := `[{"pageid":12,"title":"Invented Spark (Wizard Spell)"}]`
	validPages := `[{"pageid":12,"title":"Invented Spark (Wizard Spell)","wikitext":"{{Infobox Spells\n| name = Invented Spark\n| source = Invented Book\n| level = 2\n}}\nA spark appears."}]`

	tests := []struct {
		name        string
		index       string
		pages       string
		wantMessage string
	}{
		{
			name:        "invalid spell index",
			index:       `not valid json`,
			pages:       validPages,
			wantMessage: "decode spell index",
		},
		{
			name:        "invalid spell pages",
			index:       validIndex,
			pages:       `not valid json`,
			wantMessage: "decode spell pages",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app := newImportTestApp(t)
			indexPath := writeImportFile(t, "spell-index.json", test.index)
			pagesPath := writeImportFile(t, "spell-pages.json", test.pages)

			output, err := runADND2EImport(t, app, "spells", indexPath, pagesPath)

			if err == nil {
				t.Fatalf("expected import to fail, output: %s", output)
			}
			if !strings.Contains(err.Error(), test.wantMessage) {
				t.Fatalf("expected error containing %q, got %q", test.wantMessage, err)
			}
			if count := catalogRecordCount(t, app); count != 0 {
				t.Fatalf("parse failure imported %d catalog records", count)
			}
		})
	}
}

func TestADND2EImportValidSpellsAndBestiary(t *testing.T) {
	t.Run("valid spell import", func(t *testing.T) {
		app := newImportTestApp(t)
		indexPath := writeImportFile(t, "spell-index.json", `[{"pageid":12,"title":"Invented Spark (Wizard Spell)"}]`)
		pagesPath := writeImportFile(t, "spell-pages.json", `[{"pageid":12,"title":"Invented Spark (Wizard Spell)","wikitext":"{{Infobox Spells\n| name = Invented Spark\n| source = Invented Book\n| school = Illusion\n| level = 2\n}}\nA spark appears."}]`)

		output, err := runADND2EImport(t, app, "spells", indexPath, pagesPath)
		if err != nil {
			t.Fatalf("spell import failed: %v, output: %s", err, output)
		}
		if !strings.Contains(output, `"created":1`) {
			t.Fatalf("unexpected spell import output: %s", output)
		}
		record, err := app.FindFirstRecordByData("catalog", "source_id", "12")
		if err != nil {
			t.Fatal(err)
		}
		if record.GetString("type") != "spell" || record.GetString("name") != "Invented Spark" {
			t.Fatalf("unexpected spell record: %+v", record)
		}
	})

	t.Run("valid bestiary import", func(t *testing.T) {
		app := newImportTestApp(t)
		root := t.TempDir()
		creatureDir := filepath.Join(root, "appendix", "invented-ooze")
		if err := os.MkdirAll(creatureDir, 0o755); err != nil {
			t.Fatal(err)
		}
		page := `<html><div class="monsterpage-module--top-header--abc"><h1>Invented Ooze</h1></div><span class="interweave"><table><tr><th>Hit Dice:</th><td>4+2</td></tr></table></span><div class="monsterpage-module--tsr--abc"><a>Invented Book</a></div></html>`
		if err := os.WriteFile(filepath.Join(creatureDir, "index.html"), []byte(page), 0o600); err != nil {
			t.Fatal(err)
		}

		output, err := runADND2EImport(t, app, "bestiary", root)
		if err != nil {
			t.Fatalf("bestiary import failed: %v, output: %s", err, output)
		}
		if !strings.Contains(output, `"created":1`) {
			t.Fatalf("unexpected bestiary import output: %s", output)
		}
		record, err := app.FindFirstRecordByData("catalog", "source_id", "invented-ooze")
		if err != nil {
			t.Fatal(err)
		}
		if record.GetString("type") != "creature" || record.GetString("name") != "Invented Ooze" {
			t.Fatalf("unexpected creature record: %+v", record)
		}
	})
}
