package playerview

import (
	"testing"

	"github.com/pocketbase/pocketbase/core"

	"olise/currency"
	"olise/participation"
	"olise/transfers"
)

// boundaryApp mutates state exactly when the application opens the transaction
// that will execute the write. A check performed outside that transaction sees
// the old state; a check inside sees the mutation.
type boundaryApp struct {
	core.App
	mutate func()
	fired  bool
}

func (a *boundaryApp) RunInTransaction(fn func(core.App) error) error {
	if !a.fired {
		a.fired = true
		a.mutate()
	}
	return a.App.RunInTransaction(fn)
}

func TestItemTransferRechecksSelectionInsideTheTransaction(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	selectCharacter(t, f, f.selected.Id)

	racing := &boundaryApp{App: app, mutate: func() {
		if err := participation.SelectCharacter(app, f.game.Id, f.player.Id, ""); err != nil {
			t.Errorf("clear selection: %v", err)
		}
	}}
	err := TransferItem(racing, ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RolePlayer,
		ItemID: f.sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: f.party.Id},
	})
	if err != ErrNoSelection {
		t.Fatalf("transfer with cleared selection error = %v", err)
	}
	if got := itemStoreID(t, app, f.sword.Id); got != f.inventory.Id {
		t.Fatalf("rejected transfer moved the item to %s", got)
	}
}

func TestItemTransferRechecksLootVisibilityInsideTheTransaction(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	selectCharacter(t, f, f.selected.Id)

	racing := &boundaryApp{App: app, mutate: func() {
		f.shownLoot.Set("visible", false)
		if err := app.Save(f.shownLoot); err != nil {
			t.Errorf("hide loot: %v", err)
		}
	}}
	err := TransferItem(racing, ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RolePlayer,
		ItemID: f.sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: f.shownLoot.Id},
	})
	if err != ErrInaccessibleStore {
		t.Fatalf("transfer into newly hidden loot error = %v", err)
	}
	if got := itemStoreID(t, app, f.sword.Id); got != f.inventory.Id {
		t.Fatalf("rejected transfer moved the item to %s", got)
	}
}

func TestCoinTransferRechecksSelectionInsideTheTransaction(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	selectCharacter(t, f, f.selected.Id)
	f.inventory.Set("balances", map[string]int{"gp": 3})
	if err := app.Save(f.inventory); err != nil {
		t.Fatal(err)
	}

	racing := &boundaryApp{App: app, mutate: func() {
		if err := participation.SelectCharacter(app, f.game.Id, f.player.Id, ""); err != nil {
			t.Errorf("clear selection: %v", err)
		}
	}}
	err := TransferCoins(racing, CoinTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RolePlayer,
		Denomination: "gp", Amount: 1,
		Source: transfers.Endpoint{Store: f.inventory.Id}, Destination: transfers.Endpoint{Store: f.party.Id},
	})
	if err != ErrNoSelection {
		t.Fatalf("coin transfer with cleared selection error = %v", err)
	}
	balances, err := currencyBalances(app, f.inventory.Id)
	if err != nil {
		t.Fatal(err)
	}
	if balances["gp"] != 3 {
		t.Fatalf("rejected coin transfer changed the balance: %v", balances)
	}
}

func TestRevealRechecksGMInsideTheTransaction(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	loot, err := PrepareLoot(app, LootRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM, Name: "Racing cache",
	})
	if err != nil {
		t.Fatal(err)
	}

	racing := &boundaryApp{App: app, mutate: func() {
		game, err := app.FindRecordById("games", f.game.Id)
		if err != nil {
			t.Errorf("find game: %v", err)
			return
		}
		game.Set("gm_profile", f.other.Id)
		if err := app.Save(game); err != nil {
			t.Errorf("replace GM: %v", err)
		}
	}}
	if _, err := RevealLoot(racing, RevealRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM, Loot: loot.Id,
	}); err != ErrNotGM {
		t.Fatalf("reveal after GM change error = %v", err)
	}
	persisted, err := app.FindRecordById("stores", loot.Id)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.GetBool("visible") {
		t.Fatal("rejected reveal made loot visible")
	}
}

func currencyBalances(app core.App, storeID string) (map[string]int64, error) {
	record, err := app.FindRecordById("stores", storeID)
	if err != nil {
		return nil, err
	}
	return currency.Decode(record.Get("balances"))
}

func TestItemTransferRechecksTheCurrentSourceInsideTheTransaction(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)
	selectCharacter(t, f, f.selected.Id)

	racing := &boundaryApp{App: app, mutate: func() {
		item, err := app.FindRecordById("inventory_items", f.sword.Id)
		if err != nil {
			t.Errorf("find item: %v", err)
			return
		}
		item.Set("store", f.otherInv.Id)
		if err := app.Save(item); err != nil {
			t.Errorf("move item to another inventory: %v", err)
		}
	}}
	if err := TransferItem(racing, ItemTransferRequest{
		Game: f.game.Id, Profile: f.player.Id, Role: RolePlayer,
		ItemID: f.sword.Id, Quantity: 1, Destination: transfers.Endpoint{Store: f.party.Id},
	}); err == nil {
		t.Fatal("transfer should re-check the current source store")
	}
	if got := itemStoreID(t, app, f.sword.Id); got != f.otherInv.Id {
		t.Fatalf("rejected transfer moved the item out of its new store to %s", got)
	}
}

func TestGMItemTransferRechecksGMInsideTheTransaction(t *testing.T) {
	app := testApp(t)
	f := newFixture(t, app)

	racing := &boundaryApp{App: app, mutate: func() {
		game, err := app.FindRecordById("games", f.game.Id)
		if err != nil {
			t.Errorf("find game: %v", err)
			return
		}
		game.Set("gm_profile", f.other.Id)
		if err := app.Save(game); err != nil {
			t.Errorf("replace GM: %v", err)
		}
	}}
	if err := TransferItem(racing, ItemTransferRequest{
		Game: f.game.Id, Profile: f.gm.Id, Role: RoleGM,
		ItemID: f.torch.Id, Quantity: 1, Destination: transfers.Endpoint{Store: f.shownLoot.Id},
	}); err != ErrNotGM {
		t.Fatalf("GM transfer after GM change error = %v", err)
	}
	if got := itemStoreID(t, app, f.torch.Id); got != f.party.Id {
		t.Fatalf("rejected GM transfer moved the item to %s", got)
	}
}
