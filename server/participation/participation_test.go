package participation

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	_ "olise/migrations"
	"olise/stores"
)

func testApp(t *testing.T) core.App {
	t.Helper()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir(), HideStartBanner: true})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := app.RunAppMigrations(); err != nil {
		t.Fatal(err)
	}
	RegisterHooks(app)
	stores.RegisterHooks(app)
	t.Cleanup(func() {
		if err := app.ResetBootstrapState(); err != nil {
			t.Errorf("reset test app: %v", err)
		}
	})
	return app
}

type fixture struct {
	app       core.App
	system    *core.Record
	gm        *core.Record
	player    *core.Record
	other     *core.Record
	game      *core.Record
	otherGame *core.Record
}

func newFixture(t *testing.T, app core.App) fixture {
	t.Helper()
	system, err := app.FindFirstRecordByFilter("systems", "key = 'dnd5e'")
	if err != nil {
		t.Fatal(err)
	}
	gm := makeRecord(t, app, "profiles", map[string]any{"name": "GM"})
	player := makeRecord(t, app, "profiles", map[string]any{"name": "Player"})
	other := makeRecord(t, app, "profiles", map[string]any{"name": "Other"})
	game := makeRecord(t, app, "games", map[string]any{"name": "Game", "system": system.Id, "gm_profile": gm.Id})
	otherGame := makeRecord(t, app, "games", map[string]any{"name": "Other game", "system": system.Id, "gm_profile": gm.Id})
	return fixture{app: app, system: system, gm: gm, player: player, other: other, game: game, otherGame: otherGame}
}

func makeRecord(t *testing.T, app core.App, collection string, fields map[string]any) *core.Record {
	t.Helper()
	model, err := app.FindCollectionByNameOrId(collection)
	if err != nil {
		t.Fatal(err)
	}
	record := core.NewRecord(model)
	for key, value := range fields {
		record.Set(key, value)
	}
	if err := app.Save(record); err != nil {
		t.Fatalf("save %s: %v", collection, err)
	}
	return record
}

func membershipFor(t *testing.T, app core.App, gameID, profileID string) *core.Record {
	t.Helper()
	record, err := app.FindFirstRecordByFilter("game_memberships", "game = {:game} && profile = {:profile}", map[string]any{"game": gameID, "profile": profileID})
	if err != nil {
		t.Fatal(err)
	}
	return record
}

func TestJoinCreatesMembershipWithoutSelectionAndIsIdempotent(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)

	membership, err := Join(app, f.game.Id, f.player.Id)
	if err != nil {
		t.Fatal(err)
	}
	if membership.GetString("selected_character") != "" {
		t.Fatal("new membership should not have a selected character")
	}
	again, err := Join(app, f.game.Id, f.player.Id)
	if err != nil {
		t.Fatal(err)
	}
	if again.Id != membership.Id {
		t.Fatal("joining twice created a second membership")
	}
	if _, err := Join(app, f.otherGame.Id, f.player.Id); err != nil {
		t.Fatalf("same player should be able to join another game: %v", err)
	}
	if _, err := Join(app, f.game.Id, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected invalid join error, got %v", err)
	}
}

func TestSelectionSwitchClearAndEligibility(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	if _, err := Join(app, f.game.Id, f.player.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := Join(app, f.game.Id, f.other.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := Join(app, f.otherGame.Id, f.player.Id); err != nil {
		t.Fatal(err)
	}
	first := makeRecord(t, app, "characters", map[string]any{"name": "First", "game": f.game.Id, "owner": f.player.Id})
	second := makeRecord(t, app, "characters", map[string]any{"name": "Second", "game": f.game.Id, "owner": f.player.Id})
	otherCharacter := makeRecord(t, app, "characters", map[string]any{"name": "Other", "game": f.game.Id, "owner": f.other.Id})
	foreignCharacter := makeRecord(t, app, "characters", map[string]any{"name": "Foreign", "game": f.otherGame.Id, "owner": f.player.Id})
	unowned := makeRecord(t, app, "characters", map[string]any{"name": "Unowned", "game": f.game.Id})

	if err := SelectCharacter(app, f.game.Id, f.player.Id, first.Id); err != nil {
		t.Fatal(err)
	}
	if got := membershipFor(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != first.Id {
		t.Fatalf("expected first character selected, got %q", got)
	}
	if err := SelectCharacter(app, f.game.Id, f.player.Id, second.Id); err != nil {
		t.Fatal(err)
	}
	if got := membershipFor(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != second.Id {
		t.Fatalf("expected switch to second character, got %q", got)
	}
	for name, characterID := range map[string]string{
		"another player's": otherCharacter.Id,
		"another game's":   foreignCharacter.Id,
		"unowned":          unowned.Id,
		"missing":          "missing",
	} {
		if err := SelectCharacter(app, f.game.Id, f.player.Id, characterID); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s character should be rejected, got %v", name, err)
		}
	}
	if err := SelectCharacter(app, f.game.Id, f.player.Id, ""); err != nil {
		t.Fatal(err)
	}
	if got := membershipFor(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != "" {
		t.Fatalf("expected selection cleared, got %q", got)
	}
	nonMember := makeRecord(t, app, "profiles", map[string]any{"name": "Not joined"})
	if err := SelectCharacter(app, f.game.Id, nonMember.Id, first.Id); !errors.Is(err, ErrInvalid) {
		t.Fatalf("non-member selection should fail, got %v", err)
	}
}

func TestAssignmentReassignmentAndUnassignment(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	if _, err := Join(app, f.game.Id, f.player.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := Join(app, f.game.Id, f.other.Id); err != nil {
		t.Fatal(err)
	}
	character := makeRecord(t, app, "characters", map[string]any{"name": "Assignable", "game": f.game.Id})

	if err := AssignCharacter(app, AssignRequest{Game: f.game.Id, GM: f.other.Id, Character: character.Id, Profile: f.player.Id}); !errors.Is(err, ErrNotGM) {
		t.Fatalf("non-GM should not assign characters, got %v", err)
	}
	if err := AssignCharacter(app, AssignRequest{Game: f.game.Id, GM: f.gm.Id, Character: character.Id, Profile: f.player.Id}); err != nil {
		t.Fatal(err)
	}
	updated, err := app.FindRecordById("characters", character.Id)
	if err != nil {
		t.Fatal(err)
	}
	if updated.GetString("owner") != f.player.Id {
		t.Fatalf("expected owner %s, got %q", f.player.Id, updated.GetString("owner"))
	}
	if err := SelectCharacter(app, f.game.Id, f.player.Id, character.Id); err != nil {
		t.Fatal(err)
	}
	if err := AssignCharacter(app, AssignRequest{Game: f.game.Id, GM: f.gm.Id, Character: character.Id, Profile: f.other.Id}); err != nil {
		t.Fatal(err)
	}
	if got := membershipFor(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != "" {
		t.Fatalf("old owner's selection survived reassignment: %q", got)
	}
	if err := SelectCharacter(app, f.game.Id, f.other.Id, character.Id); err != nil {
		t.Fatalf("new owner should be able to select reassigned character: %v", err)
	}
	if err := AssignCharacter(app, AssignRequest{Game: f.game.Id, GM: f.gm.Id, Character: character.Id}); err != nil {
		t.Fatal(err)
	}
	if got := membershipFor(t, app, f.game.Id, f.other.Id).GetString("selected_character"); got != "" {
		t.Fatalf("selection survived unassignment: %q", got)
	}
	updated, err = app.FindRecordById("characters", character.Id)
	if err != nil {
		t.Fatal(err)
	}
	if updated.GetString("owner") != "" {
		t.Fatalf("expected unassigned character, got %q", updated.GetString("owner"))
	}
	nonMember := makeRecord(t, app, "profiles", map[string]any{"name": "Not joined"})
	if err := AssignCharacter(app, AssignRequest{Game: f.game.Id, GM: f.gm.Id, Character: character.Id, Profile: nonMember.Id}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("should not assign to a non-member, got %v", err)
	}
	foreign := makeRecord(t, app, "characters", map[string]any{"name": "Foreign", "game": f.otherGame.Id})
	if err := AssignCharacter(app, AssignRequest{Game: f.game.Id, GM: f.gm.Id, Character: foreign.Id, Profile: f.player.Id}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("should not assign a character from another game, got %v", err)
	}
}

func TestPersistenceHooksKeepSelectionsValid(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	if _, err := Join(app, f.game.Id, f.player.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := Join(app, f.game.Id, f.other.Id); err != nil {
		t.Fatal(err)
	}
	character := makeRecord(t, app, "characters", map[string]any{"name": "Hooked", "game": f.game.Id, "owner": f.player.Id})
	if err := SelectCharacter(app, f.game.Id, f.player.Id, character.Id); err != nil {
		t.Fatal(err)
	}
	character.Set("owner", f.other.Id)
	if err := app.Save(character); err != nil {
		t.Fatal(err)
	}
	if got := membershipFor(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != "" {
		t.Fatalf("direct reassignment left a stale selection: %q", got)
	}
	if err := SelectCharacter(app, f.game.Id, f.other.Id, character.Id); err != nil {
		t.Fatal(err)
	}
	if err := app.Delete(character); err != nil {
		t.Fatal(err)
	}
	if got := membershipFor(t, app, f.game.Id, f.other.Id).GetString("selected_character"); got != "" {
		t.Fatalf("deleting a character left a stale selection: %q", got)
	}

	otherCharacter := makeRecord(t, app, "characters", map[string]any{"name": "Other", "game": f.game.Id, "owner": f.other.Id})
	membership := membershipFor(t, app, f.game.Id, f.player.Id)
	membership.Set("selected_character", otherCharacter.Id)
	if err := app.Save(membership); err == nil {
		t.Fatal("persistence hook allowed selecting another player's character")
	}
	withoutMembership := makeRecord(t, app, "profiles", map[string]any{"name": "Loose owner"})
	model, err := app.FindCollectionByNameOrId("characters")
	if err != nil {
		t.Fatal(err)
	}
	invalid := core.NewRecord(model)
	invalid.Set("name", "Invalid owner")
	invalid.Set("game", f.game.Id)
	invalid.Set("owner", withoutMembership.Id)
	if err := app.Save(invalid); err == nil {
		t.Fatal("persistence hook allowed a character owned by a non-member")
	}
}

func TestMarkDeadPreservesBelongingsAndSelection(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	if _, err := Join(app, f.game.Id, f.player.Id); err != nil {
		t.Fatal(err)
	}
	character := makeRecord(t, app, "characters", map[string]any{"name": "Doomed", "game": f.game.Id, "owner": f.player.Id})
	inventory, err := app.FindFirstRecordByFilter("stores", "kind = 'inventory' && character = {:character}", map[string]any{"character": character.Id})
	if err != nil {
		t.Fatalf("stores hooks did not create an inventory: %v", err)
	}
	inventory.Set("balances", map[string]int{"gp": 3})
	if err := app.Save(inventory); err != nil {
		t.Fatal(err)
	}
	personal, err := stores.CreateStash(app, f.game.Id, character.Id, "Chest", "Inn", "")
	if err != nil {
		t.Fatal(err)
	}
	party, err := stores.CreateStash(app, f.game.Id, "", "Party", "", "")
	if err != nil {
		t.Fatal(err)
	}
	loot, err := stores.CreateLoot(app, f.game.Id, "Hoard", "Cave", "")
	if err != nil {
		t.Fatal(err)
	}
	book := makeRecord(t, app, "spellbooks", map[string]any{"character": character.Id, "name": "Known"})
	item := makeRecord(t, app, "inventory_items", map[string]any{"store": inventory.Id, "name": "Sword", "quantity": 1})
	torch := makeRecord(t, app, "inventory_items", map[string]any{"store": personal.Id, "name": "Torch", "quantity": 2})
	if err := SelectCharacter(app, f.game.Id, f.player.Id, character.Id); err != nil {
		t.Fatal(err)
	}
	if err := MarkDead(app, f.game.Id, f.player.Id, character.Id); !errors.Is(err, ErrNotGM) {
		t.Fatalf("non-GM should not mark characters dead, got %v", err)
	}
	if err := MarkDead(app, f.game.Id, f.gm.Id, character.Id); err != nil {
		t.Fatal(err)
	}
	updated, err := app.FindRecordById("characters", character.Id)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.GetBool("dead") {
		t.Fatal("character was not marked dead")
	}
	for _, id := range []string{inventory.Id, personal.Id, party.Id, loot.Id} {
		if _, err := app.FindRecordById("stores", id); err != nil {
			t.Errorf("store %s did not survive death", id)
		}
	}
	for _, id := range []string{item.Id, torch.Id} {
		if _, err := app.FindRecordById("inventory_items", id); err != nil {
			t.Errorf("item %s did not survive death", id)
		}
	}
	if _, err := app.FindRecordById("spellbooks", book.Id); err != nil {
		t.Errorf("spellbook %s did not survive death", book.Id)
	}
	updatedInventory, err := app.FindRecordById("stores", inventory.Id)
	if err != nil {
		t.Fatal(err)
	}
	balances := map[string]int64{}
	if err := updatedInventory.UnmarshalJSONField("balances", &balances); err != nil {
		t.Fatal(err)
	}
	if balances["gp"] != 3 {
		t.Fatalf("death changed inventory Currency: %v", balances)
	}
	updatedLoot, err := app.FindRecordById("stores", loot.Id)
	if err != nil {
		t.Fatal(err)
	}
	if updatedLoot.GetBool("visible") {
		t.Fatal("death revealed Loot")
	}
	if got := membershipFor(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != character.Id {
		t.Fatalf("death changed the selection: %q", got)
	}
	if err := SelectCharacter(app, f.game.Id, f.player.Id, ""); err != nil {
		t.Fatal(err)
	}
	if err := SelectCharacter(app, f.game.Id, f.player.Id, character.Id); err != nil {
		t.Fatalf("dead character should remain selectable: %v", err)
	}
}

func TestPersistenceHookRejectsCharacterGameChange(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	if _, err := Join(app, f.game.Id, f.player.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := Join(app, f.otherGame.Id, f.player.Id); err != nil {
		t.Fatal(err)
	}
	character := makeRecord(t, app, "characters", map[string]any{"name": "Wanderer", "game": f.game.Id, "owner": f.player.Id})
	if err := SelectCharacter(app, f.game.Id, f.player.Id, character.Id); err != nil {
		t.Fatal(err)
	}
	character.Set("game", f.otherGame.Id)
	if err := app.Save(character); err == nil {
		t.Fatal("persistence hook allowed a character to change games")
	}
	if got := membershipFor(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != character.Id {
		t.Fatalf("rejected game change altered the selection: %q", got)
	}
	inventory, err := app.FindFirstRecordByFilter("stores", "kind = 'inventory' && character = {:character}", map[string]any{"character": character.Id})
	if err != nil {
		t.Fatalf("stores hooks did not create an inventory: %v", err)
	}
	if inventory.GetString("game") != f.game.Id {
		t.Fatalf("rejected game change moved the inventory to %q", inventory.GetString("game"))
	}
	if err := SelectCharacter(app, f.otherGame.Id, f.player.Id, character.Id); err == nil {
		t.Fatal("character from another game was selectable")
	}
}

func TestCharacterUpdateFailureKeepsSelection(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	if _, err := Join(app, f.game.Id, f.player.Id); err != nil {
		t.Fatal(err)
	}
	character := makeRecord(t, app, "characters", map[string]any{"name": "Original", "game": f.game.Id, "owner": f.player.Id})
	if err := SelectCharacter(app, f.game.Id, f.player.Id, character.Id); err != nil {
		t.Fatal(err)
	}
	app.OnRecordUpdateExecute("characters").BindFunc(func(e *core.RecordEvent) error {
		return errors.New("forced update failure")
	})
	character.Set("name", "Changed")
	if err := app.Save(character); err == nil {
		t.Fatal("expected the character update to fail")
	}
	if got := membershipFor(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != character.Id {
		t.Fatalf("failed update cleared the selection: %q", got)
	}
	persisted, err := app.FindRecordById("characters", character.Id)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.GetString("name") != "Original" {
		t.Fatalf("failed update persisted the name: %q", persisted.GetString("name"))
	}
}

func TestCharacterRequestUpdateFailureKeepsSelection(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	if _, err := Join(app, f.game.Id, f.player.Id); err != nil {
		t.Fatal(err)
	}
	character := makeRecord(t, app, "characters", map[string]any{"name": "Original", "game": f.game.Id, "owner": f.player.Id})
	if err := SelectCharacter(app, f.game.Id, f.player.Id, character.Id); err != nil {
		t.Fatal(err)
	}
	app.OnRecordUpdateExecute("characters").BindFunc(func(e *core.RecordEvent) error {
		return errors.New("forced request update failure")
	})
	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := router.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	request, err := http.NewRequest(
		http.MethodPatch,
		server.URL+"/api/collections/characters/records/"+character.Id,
		strings.NewReader(`{"name":"Changed"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode < http.StatusBadRequest {
		t.Fatalf("request update unexpectedly succeeded with status %d", response.StatusCode)
	}
	if got := membershipFor(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != character.Id {
		t.Fatalf("failed request update cleared the selection: %q", got)
	}
	persisted, err := app.FindRecordById("characters", character.Id)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.GetString("name") != "Original" {
		t.Fatalf("failed request update persisted the name: %q", persisted.GetString("name"))
	}
}

func TestNestedTransactionRollbackRestoresCharacterAndSelection(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	if _, err := Join(app, f.game.Id, f.player.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := Join(app, f.game.Id, f.other.Id); err != nil {
		t.Fatal(err)
	}
	character := makeRecord(t, app, "characters", map[string]any{"name": "Original", "game": f.game.Id, "owner": f.player.Id})
	if err := SelectCharacter(app, f.game.Id, f.player.Id, character.Id); err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("roll back outer transaction")
	err := app.RunInTransaction(func(tx core.App) error {
		updated, err := tx.FindRecordById("characters", character.Id)
		if err != nil {
			return err
		}
		updated.Set("owner", f.other.Id)
		if err := tx.Save(updated); err != nil {
			return err
		}
		membership, err := tx.FindFirstRecordByFilter("game_memberships", "game = {:game} && profile = {:profile}", map[string]any{"game": f.game.Id, "profile": f.player.Id})
		if err != nil {
			return err
		}
		if membership.GetString("selected_character") != "" {
			return errors.New("selection was not cleared inside the nested transaction")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("expected the outer transaction to roll back, got %v", err)
	}
	persisted, err := app.FindRecordById("characters", character.Id)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.GetString("owner") != f.player.Id {
		t.Fatalf("outer rollback did not restore the owner: %q", persisted.GetString("owner"))
	}
	if got := membershipFor(t, app, f.game.Id, f.player.Id).GetString("selected_character"); got != character.Id {
		t.Fatalf("outer rollback did not restore the selection: %q", got)
	}
}
