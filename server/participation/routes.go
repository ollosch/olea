package participation

import (
	"errors"

	"github.com/pocketbase/pocketbase/core"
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

func RegisterRoutes(e *core.ServeEvent) {
	e.Router.POST("/api/olise/participation/join", func(re *core.RequestEvent) error {
		var request JoinRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid participation request.", err)
		}
		membership, err := Join(re.App, request.Game, request.Profile)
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
		if err := SelectCharacter(re.App, request.Game, request.Profile, request.Character); err != nil {
			return participationError(re, err)
		}
		return re.NoContent(204)
	})
	e.Router.POST("/api/olise/participation/assign", func(re *core.RequestEvent) error {
		var request AssignRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid participation request.", err)
		}
		if err := AssignCharacter(re.App, request); err != nil {
			return participationError(re, err)
		}
		return re.NoContent(204)
	})
	e.Router.POST("/api/olise/participation/mark-dead", func(re *core.RequestEvent) error {
		var request DeathRequest
		if err := re.BindBody(&request); err != nil {
			return re.BadRequestError("Invalid participation request.", err)
		}
		if err := MarkDead(re.App, request.Game, request.GM, request.Character); err != nil {
			return participationError(re, err)
		}
		return re.NoContent(204)
	})
}

func participationError(re *core.RequestEvent, err error) error {
	if errors.Is(err, ErrNotGM) {
		return re.ForbiddenError(err.Error(), nil)
	}
	return re.BadRequestError(err.Error(), nil)
}
