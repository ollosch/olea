package playerview

import (
	"sort"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

type StoreChoice struct {
	ID        string `json:"id"`
	Game      string `json:"game"`
	Kind      string `json:"kind"`
	Character string `json:"character"`
	Name      string `json:"name"`
	Location  string `json:"location"`
	Visible   bool   `json:"visible"`
}

type TransferPair struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type TransferChoices struct {
	Role              string         `json:"role"`
	SelectedCharacter *CharacterView `json:"selectedCharacter"`
	Inventory         *StoreChoice   `json:"inventory"`
	Stores            []StoreChoice  `json:"stores"`
	Pairs             []TransferPair `json:"pairs"`
}

func TransferChoicesFor(app core.App, gameID, profileID, role string) (*TransferChoices, error) {
	a, err := authorize(app, gameID, profileID, role)
	if err != nil {
		return nil, err
	}
	choices := &TransferChoices{Role: a.role, Stores: []StoreChoice{}, Pairs: []TransferPair{}}

	if !a.gm && a.selection != "" {
		character, err := app.FindRecordById("characters", a.selection)
		if err == nil {
			selected := characterView(character)
			choices.SelectedCharacter = &selected
		}
	}

	stores, err := app.FindRecordsByFilter("stores", "game = {:game}", "", 0, 0, dbx.Params{"game": a.game})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(stores, func(i, j int) bool { return storeLess(stores[i], stores[j]) })

	if a.gm {
		for _, store := range stores {
			choices.Stores = append(choices.Stores, storeChoice(store))
		}
		for _, source := range stores {
			for _, destination := range stores {
				if source.Id == destination.Id {
					continue
				}
				choices.Pairs = append(choices.Pairs, TransferPair{From: source.Id, To: destination.Id})
			}
		}
		return choices, nil
	}

	var inventory *core.Record
	if a.selection != "" {
		for _, store := range stores {
			if store.GetString("kind") == "inventory" && store.GetString("character") == a.selection {
				inventory = store
				break
			}
		}
	}
	if inventory == nil {
		return choices, nil
	}
	invChoice := storeChoice(inventory)
	choices.Inventory = &invChoice
	for _, store := range stores {
		if store.Id == inventory.Id || !isPlayerAccessibleStore(store, a.selection) {
			continue
		}
		if !canTransferRecords(inventory, store, a) {
			continue
		}
		choices.Stores = append(choices.Stores, storeChoice(store))
		choices.Pairs = append(choices.Pairs,
			TransferPair{From: inventory.Id, To: store.Id},
			TransferPair{From: store.Id, To: inventory.Id},
		)
	}
	return choices, nil
}

func storeChoice(record *core.Record) StoreChoice {
	return StoreChoice{
		ID:        record.Id,
		Game:      record.GetString("game"),
		Kind:      record.GetString("kind"),
		Character: record.GetString("character"),
		Name:      record.GetString("name"),
		Location:  record.GetString("location"),
		Visible:   record.GetBool("visible"),
	}
}

func canTransferRecords(source, destination *core.Record, a *access) bool {
	if source.Id == destination.Id {
		return false
	}
	if source.GetString("game") != a.game || destination.GetString("game") != a.game {
		return false
	}
	if a.gm {
		return true
	}
	if a.selection == "" {
		return false
	}
	sourceInventory := source.GetString("kind") == "inventory" && source.GetString("character") == a.selection
	destinationInventory := destination.GetString("kind") == "inventory" && destination.GetString("character") == a.selection
	if sourceInventory == destinationInventory {
		return false
	}
	other := destination
	if sourceInventory {
		other = destination
	} else {
		other = source
	}
	return isPlayerAccessibleStore(other, a.selection)
}
