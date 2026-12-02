package playerview

import (
	"fmt"

	"github.com/pocketbase/pocketbase/core"

	"olise/transfers"
)

type ItemTransferRequest struct {
	Game        string             `json:"game"`
	Profile     string             `json:"profile"`
	Role        string             `json:"role"`
	ItemID      string             `json:"itemId"`
	Quantity    int                `json:"quantity"`
	Destination transfers.Endpoint `json:"destination"`
	ContainerID string             `json:"containerId"`
}

type CoinTransferRequest struct {
	Game         string             `json:"game"`
	Profile      string             `json:"profile"`
	Role         string             `json:"role"`
	Denomination string             `json:"denomination"`
	Amount       int                `json:"amount"`
	Source       transfers.Endpoint `json:"source"`
	Destination  transfers.Endpoint `json:"destination"`
}

func TransferItem(app core.App, request ItemTransferRequest) error {
	return app.RunInTransaction(func(tx core.App) error {
		a, err := authorize(tx, request.Game, request.Profile, request.Role)
		if err != nil {
			return err
		}
		item, err := tx.FindRecordById("inventory_items", request.ItemID)
		if err != nil {
			return fmt.Errorf("%w: item not found", ErrInvalid)
		}
		source, err := findStore(tx, item.GetString("store"))
		if err != nil {
			return err
		}
		destination, err := findStore(tx, request.Destination.Store)
		if err != nil {
			return err
		}
		if err := transferBlockReason(source, destination, a); err != nil {
			return err
		}
		return transfers.Item(tx, transfers.ItemRequest{
			ItemID:      request.ItemID,
			Quantity:    request.Quantity,
			Destination: request.Destination,
			ContainerID: request.ContainerID,
		})
	})
}

func TransferCoins(app core.App, request CoinTransferRequest) error {
	return app.RunInTransaction(func(tx core.App) error {
		a, err := authorize(tx, request.Game, request.Profile, request.Role)
		if err != nil {
			return err
		}
		source, err := findStore(tx, request.Source.Store)
		if err != nil {
			return err
		}
		destination, err := findStore(tx, request.Destination.Store)
		if err != nil {
			return err
		}
		if err := transferBlockReason(source, destination, a); err != nil {
			return err
		}
		return transfers.Coins(tx, transfers.CoinRequest{
			Denomination: request.Denomination,
			Amount:       request.Amount,
			Source:       request.Source,
			Destination:  request.Destination,
		})
	})
}

func findStore(app core.App, storeID string) (*core.Record, error) {
	if storeID == "" {
		return nil, fmt.Errorf("%w: specify a store", ErrInvalid)
	}
	store, err := app.FindRecordById("stores", storeID)
	if err != nil {
		return nil, fmt.Errorf("%w: store not found", ErrInvalid)
	}
	return store, nil
}

func transferBlockReason(source, destination *core.Record, a *access) error {
	if source.Id == destination.Id {
		return fmt.Errorf("%w: choose two different stores", ErrInvalid)
	}
	if source.GetString("game") != a.game || destination.GetString("game") != a.game {
		return fmt.Errorf("%w: stores must belong to this game", ErrInvalid)
	}
	if a.gm {
		return nil
	}
	if a.selection == "" {
		return ErrNoSelection
	}
	sourceInventory := source.GetString("kind") == "inventory" && source.GetString("character") == a.selection
	destinationInventory := destination.GetString("kind") == "inventory" && destination.GetString("character") == a.selection
	if sourceInventory == destinationInventory {
		return fmt.Errorf("%w: player transfers must involve the selected character's inventory", ErrInvalid)
	}
	other := source
	if sourceInventory {
		other = destination
	}
	if !isPlayerAccessibleStore(other, a.selection) {
		return ErrInaccessibleStore
	}
	return nil
}
