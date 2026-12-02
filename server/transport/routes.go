// Package transport adapts domain operations to HTTP routes. Domain packages
// return errors; this package owns request binding and response translation.
package transport

import (
	"errors"

	"github.com/pocketbase/pocketbase/core"

	"olise/characterdeletion"
	"olise/participation"
	"olise/playerview"
	"olise/recordupdate"
	"olise/transfers"
)

type JoinRequest struct {
	Game    string `json:"game"`
	Profile string `json:"profile"`
}

type SelectRequest struct {
	Game      string `json:"game"`
	Profile   string `json:"profile"`
	Character string `json:"character"`
}

type DeathRequest struct {
	Game      string `json:"game"`
	GM        string `json:"gm"`
	Character string `json:"character"`
}

type ViewRequest struct {
	Game    string `json:"game"`
	Profile string `json:"profile"`
	Role    string `json:"role"`
}

func RegisterRoutes(e *core.ServeEvent) {
	registerParticipationRoutes(e)
	registerPlayerViewRoutes(e)
	registerCharacterDeletionRoutes(e)
	registerTransferRoutes(e)
	registerRecordUpdateRoutes(e)
}

func registerParticipationRoutes(e *core.ServeEvent) {
	e.Router.POST("/api/olise/participation/join", func(re *core.RequestEvent) error {
		var request JoinRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid participation request.", err)
		}
		membership, err := participation.Join(re.App, request.Game, request.Profile)
		if err != nil {
			return participationError(re, err)
		}
		return re.JSON(200, membership)
	})
	e.Router.POST("/api/olise/participation/select", func(re *core.RequestEvent) error {
		var request SelectRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid participation request.", err)
		}
		if err := participation.SelectCharacter(re.App, request.Game, request.Profile, request.Character); err != nil {
			return participationError(re, err)
		}
		return re.NoContent(204)
	})
	e.Router.POST("/api/olise/participation/assign", func(re *core.RequestEvent) error {
		var request participation.AssignRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid participation request.", err)
		}
		if err := participation.AssignCharacter(re.App, request); err != nil {
			return participationError(re, err)
		}
		return re.NoContent(204)
	})
	e.Router.POST("/api/olise/participation/mark-dead", func(re *core.RequestEvent) error {
		var request DeathRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid participation request.", err)
		}
		if err := participation.MarkDead(re.App, request.Game, request.GM, request.Character); err != nil {
			return participationError(re, err)
		}
		return re.NoContent(204)
	})
}

func registerPlayerViewRoutes(e *core.ServeEvent) {
	e.Router.POST("/api/olise/playerview/view", func(re *core.RequestEvent) error {
		var request ViewRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid player view request.", err)
		}
		view, err := playerview.ViewFor(re.App, request.Game, request.Profile, request.Role)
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
		choices, err := playerview.TransferChoicesFor(re.App, request.Game, request.Profile, request.Role)
		if err != nil {
			return playerviewError(re, err)
		}
		return re.JSON(200, choices)
	})
	e.Router.POST("/api/olise/playerview/transfers/item", func(re *core.RequestEvent) error {
		var request playerview.ItemTransferRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid transfer request.", err)
		}
		if err := playerview.TransferItem(re.App, request); err != nil {
			return playerviewError(re, err)
		}
		return re.NoContent(204)
	})
	e.Router.POST("/api/olise/playerview/transfers/coins", func(re *core.RequestEvent) error {
		var request playerview.CoinTransferRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid transfer request.", err)
		}
		if err := playerview.TransferCoins(re.App, request); err != nil {
			return playerviewError(re, err)
		}
		return re.NoContent(204)
	})
	e.Router.POST("/api/olise/playerview/loot", func(re *core.RequestEvent) error {
		var request playerview.LootRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid loot request.", err)
		}
		loot, err := playerview.PrepareLoot(re.App, request)
		if err != nil {
			return playerviewError(re, err)
		}
		return re.JSON(200, loot)
	})
	e.Router.POST("/api/olise/playerview/loot/reveal", func(re *core.RequestEvent) error {
		var request playerview.RevealRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid loot request.", err)
		}
		loot, err := playerview.RevealLoot(re.App, request)
		if err != nil {
			return playerviewError(re, err)
		}
		return re.JSON(200, loot)
	})
}

func registerCharacterDeletionRoutes(e *core.ServeEvent) {
	e.Router.POST("/api/olise/character-deletion/preview", func(re *core.RequestEvent) error {
		var request characterdeletion.PreviewRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid character deletion request.", err)
		}
		preview, err := characterdeletion.Preview(re.App, request)
		if err != nil {
			return characterDeletionError(re, err)
		}
		return re.JSON(200, preview)
	})
	e.Router.POST("/api/olise/character-deletion/delete", func(re *core.RequestEvent) error {
		var request characterdeletion.DeleteRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid character deletion request.", err)
		}
		result, err := characterdeletion.Delete(re.App, request)
		if err != nil {
			return characterDeletionError(re, err)
		}
		return re.JSON(200, result)
	})
}

func registerTransferRoutes(e *core.ServeEvent) {
	e.Router.POST("/api/olise/transfers/item", func(re *core.RequestEvent) error {
		var request transfers.ItemRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid transfer request.", err)
		}
		if err := transfers.Item(re.App, request); err != nil {
			return re.BadRequestError(err.Error(), nil)
		}
		return re.NoContent(204)
	})
	e.Router.POST("/api/olise/transfers/coins", func(re *core.RequestEvent) error {
		var request transfers.CoinRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid transfer request.", err)
		}
		if err := transfers.Coins(re.App, request); err != nil {
			return re.BadRequestError(err.Error(), nil)
		}
		return re.NoContent(204)
	})
}

func registerRecordUpdateRoutes(e *core.ServeEvent) {
	e.Router.POST("/api/olise/records/{collection}/{id}/update", func(re *core.RequestEvent) error {
		var request struct {
			Expected map[string]any `json:"expected"`
			Fields   map[string]any `json:"fields"`
		}
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid update request.", err)
		}
		if err := recordupdate.Update(re.App, re.Request.PathValue("collection"), re.Request.PathValue("id"), request.Expected, request.Fields); err != nil {
			if errors.Is(err, recordupdate.ErrConflict) {
				return re.JSON(409, map[string]string{"message": err.Error()})
			}
			return re.BadRequestError(err.Error(), nil)
		}
		return re.NoContent(204)
	})
}

func participationError(re *core.RequestEvent, err error) error {
	if errors.Is(err, participation.ErrNotGM) {
		return re.ForbiddenError(err.Error(), nil)
	}
	return re.BadRequestError(err.Error(), nil)
}

func playerviewError(re *core.RequestEvent, err error) error {
	if errors.Is(err, playerview.ErrNotGM) {
		return re.ForbiddenError(err.Error(), nil)
	}
	return re.BadRequestError(err.Error(), nil)
}

func characterDeletionError(re *core.RequestEvent, err error) error {
	if errors.Is(err, characterdeletion.ErrNotGM) {
		return re.ForbiddenError(err.Error(), nil)
	}
	return re.BadRequestError(err.Error(), nil)
}
