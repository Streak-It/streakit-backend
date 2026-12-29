package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/niteshs1/streakit-api/internal/dto"
	"github.com/niteshs1/streakit-api/internal/middleware"
	"github.com/niteshs1/streakit-api/internal/response"
	"github.com/niteshs1/streakit-api/internal/service"
)

// PartnerPortalHandler serves a partner's own, read-only view of the events
// assigned to them. The services scope every call to the caller.
type PartnerPortalHandler struct {
	events     service.EventService
	engagement service.EngagementService
}

func NewPartnerPortalHandler(events service.EventService, engagement service.EngagementService) *PartnerPortalHandler {
	return &PartnerPortalHandler{events: events, engagement: engagement}
}

// ListEvents
//
//	@Summary	List my assigned events
//	@Tags		Partner - My events
//	@Produce	json
//	@Security	CookieAuth
//	@Param		query	query		dto.PartnerEventListQuery	false	"Filters"
//	@Success	200		{object}	response.Success{data=response.Page[dto.PartnerEventResponse]}
//	@Failure	403		{object}	response.Failure	"not a partner"
//	@Router		/partner/events [get]
func (h *PartnerPortalHandler) ListEvents(c *gin.Context) {
	var q dto.PartnerEventListQuery
	if !bindQuery(c, &q) {
		return
	}
	page, err := h.events.List(c.Request.Context(), middleware.CurrentActor(c), q.ToFilter())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, "OK", dto.ToPartnerEventPage(page))
}

// GetEvent
//
//	@Summary	Get one of my assigned events
//	@Tags		Partner - My events
//	@Produce	json
//	@Security	CookieAuth
//	@Param		id	path		string	true	"Event ID"	format(uuid)
//	@Success	200	{object}	response.Success{data=dto.PartnerEventDetailResponse}
//	@Failure	404	{object}	response.Failure	"not assigned to you"
//	@Router		/partner/events/{id} [get]
func (h *PartnerPortalHandler) GetEvent(c *gin.Context) {
	runAction(c, h.events.Get, "OK", dto.ToPartnerEventDetail)
}

// EventStats
//
//	@Summary	Attendance and rating stats for my event
//	@Tags		Partner - Stats and feedback
//	@Produce	json
//	@Security	CookieAuth
//	@Param		id	path		string	true	"Event ID"	format(uuid)
//	@Success	200	{object}	response.Success{data=dto.EventStatsResponse}
//	@Failure	404	{object}	response.Failure	"not assigned to you"
//	@Router		/partner/events/{id}/stats [get]
func (h *PartnerPortalHandler) EventStats(c *gin.Context) {
	runAction(c, h.engagement.EventStats, "OK", dto.ToEventStats)
}

// EventFeedback
//
//	@Summary		Feedback for my event
//	@Description	Attendee name, rating and comment only: no email, no attendee ID.
//	@Tags			Partner - Stats and feedback
//	@Produce		json
//	@Security		CookieAuth
//	@Param			id		path		string			true	"Event ID"	format(uuid)
//	@Param			query	query		dto.PageQuery	false	"Paging"
//	@Success		200		{object}	response.Success{data=response.Page[dto.FeedbackResponse]}
//	@Failure		404		{object}	response.Failure	"not assigned to you"
//	@Router			/partner/events/{id}/feedback [get]
func (h *PartnerPortalHandler) EventFeedback(c *gin.Context) {
	listFeedback(c, h.engagement)
}
