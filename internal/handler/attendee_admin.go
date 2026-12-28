package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/niteshs1/streakit-api/internal/dto"
	"github.com/niteshs1/streakit-api/internal/middleware"
	"github.com/niteshs1/streakit-api/internal/response"
	"github.com/niteshs1/streakit-api/internal/service"
)

// AttendeeAdminHandler is the staff API for attendee accounts.
type AttendeeAdminHandler struct {
	svc service.AttendeeAdminService
}

func NewAttendeeAdminHandler(svc service.AttendeeAdminService) *AttendeeAdminHandler {
	return &AttendeeAdminHandler{svc: svc}
}

// List
//
//	@Summary		List attendees
//	@Description	Super admins see every attendee; admins only attendees who checked in to at least one of their events.
//	@Tags			Super Admin - Attendees,Admin (Sub-admin) - Attendees
//	@Produce		json
//	@Security		CookieAuth
//	@Param			query	query		dto.AccountListQuery	false	"Filters"
//	@Success		200		{object}	response.Success{data=response.Page[dto.AttendeeResponse]}
//	@Failure		422		{object}	response.Failure
//	@Router			/attendees [get]
func (h *AttendeeAdminHandler) List(c *gin.Context) {
	var q dto.AccountListQuery
	if !bindQuery(c, &q) {
		return
	}
	page, err := h.svc.List(c.Request.Context(), middleware.CurrentActor(c), q.ToFilter())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, "OK", dto.ToAttendeePage(page))
}

// Get
//
//	@Summary	Get an attendee
//	@Tags		Super Admin - Attendees,Admin (Sub-admin) - Attendees
//	@Produce	json
//	@Security	CookieAuth
//	@Param		id	path		string	true	"Attendee ID"	format(uuid)
//	@Success	200	{object}	response.Success{data=dto.AttendeeResponse}
//	@Failure	404	{object}	response.Failure	"missing or out of scope"
//	@Router		/attendees/{id} [get]
func (h *AttendeeAdminHandler) Get(c *gin.Context) {
	runAction(c, h.svc.Get, "OK", dto.ToAttendee)
}

// Block
//
//	@Summary		Block an attendee (super admin)
//	@Description	Revokes all of the attendee's sessions.
//	@Tags			Super Admin - Attendees
//	@Accept			json
//	@Produce		json
//	@Security		CookieAuth
//	@Param			id	path		string	true	"Attendee ID"	format(uuid)
//	@Success		200	{object}	response.Success{data=dto.AttendeeResponse}
//	@Failure		403	{object}	response.Failure
//	@Failure		404	{object}	response.Failure
//	@Failure		409	{object}	response.Failure	"already blocked"
//	@Router			/attendees/{id}/block [post]
func (h *AttendeeAdminHandler) Block(c *gin.Context) {
	runAction(c, h.svc.Block, "Attendee blocked", dto.ToAttendee)
}

// Unblock
//
//	@Summary	Unblock an attendee (super admin)
//	@Tags		Super Admin - Attendees
//	@Accept		json
//	@Produce	json
//	@Security	CookieAuth
//	@Param		id	path		string	true	"Attendee ID"	format(uuid)
//	@Success	200	{object}	response.Success{data=dto.AttendeeResponse}
//	@Failure	403	{object}	response.Failure
//	@Failure	404	{object}	response.Failure
//	@Failure	409	{object}	response.Failure	"not blocked"
//	@Router		/attendees/{id}/unblock [post]
func (h *AttendeeAdminHandler) Unblock(c *gin.Context) {
	runAction(c, h.svc.Unblock, "Attendee unblocked", dto.ToAttendee)
}
