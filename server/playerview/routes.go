package playerview

import (
	"errors"

	"github.com/pocketbase/pocketbase/core"
)

type ViewRequest struct {
	Game    string `json:"game"`
	Profile string `json:"profile"`
	Role    string `json:"role"`
}

func RegisterRoutes(e *core.ServeEvent) {
	e.Router.POST("/api/olise/playerview/view", func(re *core.RequestEvent) error {
		var request ViewRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid player view request.", err)
		}
		view, err := ViewFor(re.App, request.Game, request.Profile, request.Role)
		if err != nil {
			return playerviewError(re, err)
		}
		return re.JSON(200, view)
	})
	e.Router.POST("/api/olise/playerview/choices", func(re *core.RequestEvent) error {
		var request ViewRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid player view request.", err)
		}
		choices, err := TransferChoicesFor(re.App, request.Game, request.Profile, request.Role)
		if err != nil {
			return playerviewError(re, err)
		}
		return re.JSON(200, choices)
	})
	e.Router.POST("/api/olise/playerview/transfers/item", func(re *core.RequestEvent) error {
		var request ItemTransferRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid transfer request.", err)
		}
		if err := TransferItem(re.App, request); err != nil {
			return playerviewError(re, err)
		}
		return re.NoContent(204)
	})
	e.Router.POST("/api/olise/playerview/transfers/coins", func(re *core.RequestEvent) error {
		var request CoinTransferRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid transfer request.", err)
		}
		if err := TransferCoins(re.App, request); err != nil {
			return playerviewError(re, err)
		}
		return re.NoContent(204)
	})
	e.Router.POST("/api/olise/playerview/loot", func(re *core.RequestEvent) error {
		var request LootRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid loot request.", err)
		}
		loot, err := PrepareLoot(re.App, request)
		if err != nil {
			return playerviewError(re, err)
		}
		return re.JSON(200, loot)
	})
	e.Router.POST("/api/olise/playerview/loot/reveal", func(re *core.RequestEvent) error {
		var request RevealRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid loot request.", err)
		}
		loot, err := RevealLoot(re.App, request)
		if err != nil {
			return playerviewError(re, err)
		}
		return re.JSON(200, loot)
	})
}

func playerviewError(re *core.RequestEvent, err error) error {
	if errors.Is(err, ErrNotGM) {
		return re.ForbiddenError(err.Error(), nil)
	}
	return re.BadRequestError(err.Error(), nil)
}
