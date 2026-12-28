package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/dto"
	"github.com/niteshs1/streakit-api/internal/middleware"
	"github.com/niteshs1/streakit-api/internal/response"
	"github.com/niteshs1/streakit-api/internal/service"
)

// AttendeeHandler serves the attendee app.
type AttendeeHandler struct {
	events     service.EventService
	engagement service.EngagementService
}

func NewAttendeeHandler(events service.EventService, engagement service.EngagementService) *AttendeeHandler {
	return &AttendeeHandler{events: events, engagement: engagement}
}

// ListEvents
//
//	@Summary		List published events
//	@Description	Drafts are never returned. Cancelled events stay visible with status `cancelled`.
//	@Tags			Attendee - Events
//	@Produce		json
//	@Security		CookieAuth
//	@Param			query	query		dto.PublicEventListQuery	false	"Filters"
//	@Success		200		{object}	response.Success{data=response.Page[dto.PublicEventResponse]}
//	@Failure		403		{object}	response.Failure	"not an attendee"
//	@Router			/attendee/events [get]
func (h *AttendeeHandler) ListEvents(c *gin.Context) {
	var q dto.PublicEventListQuery
	if !bindQuery(c, &q) {
		return
	}
	page, err := h.events.List(c.Request.Context(), middleware.CurrentActor(c), q.ToFilter())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, "OK", dto.ToPublicEventPage(page))
}

// GetEvent
//
//	@Summary	Get a published event with its lineup
//	@Tags		Attendee - Events
//	@Produce	json
//	@Security	CookieAuth
//	@Param		id	path		string	true	"Event ID"	format(uuid)
//	@Success	200	{object}	response.Success{data=dto.PublicEventDetailResponse}
//	@Failure	404	{object}	response.Failure	"missing or not published"
//	@Router		/attendee/events/{id} [get]
func (h *AttendeeHandler) GetEvent(c *gin.Context) {
	runAction(c, h.events.Get, "OK", dto.ToPublicEventDetail)
}

// CheckIn
//
//	@Summary		Check in to an event
//	@Description	Awards 10 points and updates streak and badges. Open from doors (or 2h before start) until the expected end (or 8h after start).
//	@Tags			Attendee - Events
//	@Accept			json
//	@Produce		json
//	@Security		CookieAuth
//	@Param			id	path		string	true	"Event ID"	format(uuid)
//	@Success		201	{object}	response.Success{data=dto.CheckInResponse}
//	@Failure		404	{object}	response.Failure	"missing or not published"
//	@Failure		409	{object}	response.Failure	"already checked in, cancelled, or outside the check-in window"
//	@Router			/attendee/events/{id}/check-in [post]
func (h *AttendeeHandler) CheckIn(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	res, err := h.engagement.CheckIn(c.Request.Context(), middleware.CurrentActor(c), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, "Checked in", dto.ToCheckIn(res))
}

// SubmitFeedback
//
//	@Summary		Rate an event
//	@Description	Requires a prior check-in. One rating per event.
//	@Tags			Attendee - Events
//	@Accept			json
//	@Produce		json
//	@Security		CookieAuth
//	@Param			id		path		string						true	"Event ID"	format(uuid)
//	@Param			body	body		dto.SubmitFeedbackRequest	true	"Rating"
//	@Success		201		{object}	response.Success{data=dto.OwnFeedbackResponse}
//	@Failure		404		{object}	response.Failure
//	@Failure		409		{object}	response.Failure	"not checked in, or already rated"
//	@Failure		422		{object}	response.Failure
//	@Router			/attendee/events/{id}/feedback [post]
func (h *AttendeeHandler) SubmitFeedback(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req dto.SubmitFeedbackRequest
	if !bindJSON(c, &req) {
		return
	}
	f, err := h.engagement.SubmitFeedback(c.Request.Context(), middleware.CurrentActor(c), id, req.ToInput())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, "Feedback submitted", dto.ToOwnFeedback(f))
}

// History
//
//	@Summary		My attendance history
//	@Description	Newest check-in first.
//	@Tags			Attendee - My progress
//	@Produce		json
//	@Security		CookieAuth
//	@Param			query	query		dto.PageQuery	false	"Paging"
//	@Success		200		{object}	response.Success{data=response.Page[dto.HistoryItemResponse]}
//	@Router			/attendee/history [get]
func (h *AttendeeHandler) History(c *gin.Context) {
	var q dto.PageQuery
	if !bindQuery(c, &q) {
		return
	}
	page, err := h.engagement.History(c.Request.Context(), middleware.CurrentActor(c), q.ToDomain())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, "OK", dto.ToHistoryPage(page))
}

// Progress
//
//	@Summary	My points, streaks and badges
//	@Tags		Attendee - My progress
//	@Produce	json
//	@Security	CookieAuth
//	@Success	200	{object}	response.Success{data=dto.ProgressResponse}
//	@Router		/attendee/me/progress [get]
func (h *AttendeeHandler) Progress(c *gin.Context) {
	p, err := h.engagement.Progress(c.Request.Context(), middleware.CurrentActor(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, "OK", dto.ToProgress(p))
}

// ShareBadge
//
//	@Summary	Share text for a badge I earned
//	@Tags		Attendee - My progress
//	@Produce	json
//	@Security	CookieAuth
//	@Param		code	path		string	true	"Badge code"	Enums(first_checkin, streak_3, streak_7, events_10, first_feedback)
//	@Success	200		{object}	response.Success{data=dto.BadgeShareResponse}
//	@Failure	404		{object}	response.Failure	"badge not earned"
//	@Failure	422		{object}	response.Failure	"unknown badge code"
//	@Router		/attendee/badges/{code}/share [get]
func (h *AttendeeHandler) ShareBadge(c *gin.Context) {
	share, err := h.engagement.ShareBadge(c.Request.Context(), middleware.CurrentActor(c), domain.BadgeCode(c.Param("code")))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, "OK", dto.ToBadgeShare(share))
}
