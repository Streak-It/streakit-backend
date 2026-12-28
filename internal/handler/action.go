package handler

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/dto"
	"github.com/niteshs1/streakit-api/internal/middleware"
	"github.com/niteshs1/streakit-api/internal/response"
	"github.com/niteshs1/streakit-api/internal/service"
)

// actionFunc is the shape of every service call that needs only the actor
// and the :id path parameter (single reads and "POST /:id/<action>").
type actionFunc[T any] func(ctx context.Context, actor domain.Actor, id uuid.UUID) (*T, error)

func runAction[T, R any](c *gin.Context, fn actionFunc[T], msg string, toDTO func(*T) R) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	out, err := fn(c.Request.Context(), middleware.CurrentActor(c), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, msg, toDTO(out))
}

// listFeedback serves an event's feedback page for staff and partners; the
// service decides whether the actor may see the event.
func listFeedback(c *gin.Context, svc service.EngagementService) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var q dto.PageQuery
	if !bindQuery(c, &q) {
		return
	}
	page, err := svc.ListEventFeedback(c.Request.Context(), middleware.CurrentActor(c), id, q.ToDomain())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, "OK", dto.ToFeedbackPage(page))
}
