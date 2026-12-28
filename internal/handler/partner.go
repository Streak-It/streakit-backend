package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/niteshs1/streakit-api/internal/dto"
	"github.com/niteshs1/streakit-api/internal/middleware"
	"github.com/niteshs1/streakit-api/internal/response"
	"github.com/niteshs1/streakit-api/internal/service"
)

// PartnerHandler is the staff API for partner accounts.
type PartnerHandler struct {
	svc service.PartnerService
}

func NewPartnerHandler(svc service.PartnerService) *PartnerHandler {
	return &PartnerHandler{svc: svc}
}

// Create
//
//	@Summary	Create a partner account
//	@Tags		Super Admin - Partners,Admin (Sub-admin) - Partners
//	@Accept		json
//	@Produce	json
//	@Security	CookieAuth
//	@Param		body	body		dto.CreatePartnerRequest	true	"New partner"
//	@Success	201		{object}	response.Success{data=dto.PartnerResponse}
//	@Failure	409		{object}	response.Failure	"email already in use"
//	@Failure	422		{object}	response.Failure
//	@Router		/partners [post]
func (h *PartnerHandler) Create(c *gin.Context) {
	var req dto.CreatePartnerRequest
	if !bindJSON(c, &req) {
		return
	}
	u, err := h.svc.Create(c.Request.Context(), middleware.CurrentActor(c), req.ToInput())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, "Partner created", dto.ToPartner(u))
}

// List
//
//	@Summary		List partners
//	@Description	Super admins see every partner; admins only partners they created. `q` matches name or email.
//	@Tags			Super Admin - Partners,Admin (Sub-admin) - Partners
//	@Produce		json
//	@Security		CookieAuth
//	@Param			query	query		dto.AccountListQuery	false	"Filters"
//	@Success		200		{object}	response.Success{data=response.Page[dto.PartnerResponse]}
//	@Failure		422		{object}	response.Failure
//	@Router			/partners [get]
func (h *PartnerHandler) List(c *gin.Context) {
	var q dto.AccountListQuery
	if !bindQuery(c, &q) {
		return
	}
	page, err := h.svc.List(c.Request.Context(), middleware.CurrentActor(c), q.ToFilter())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, "OK", dto.ToPartnerPage(page))
}

// Get
//
//	@Summary	Get a partner
//	@Tags		Super Admin - Partners,Admin (Sub-admin) - Partners
//	@Produce	json
//	@Security	CookieAuth
//	@Param		id	path		string	true	"Partner ID"	format(uuid)
//	@Success	200	{object}	response.Success{data=dto.PartnerResponse}
//	@Failure	404	{object}	response.Failure	"missing or created by another admin"
//	@Router		/partners/{id} [get]
func (h *PartnerHandler) Get(c *gin.Context) {
	runAction(c, h.svc.Get, "OK", dto.ToPartner)
}

// Update
//
//	@Summary	Update a partner's name / email
//	@Tags		Super Admin - Partners,Admin (Sub-admin) - Partners
//	@Accept		json
//	@Produce	json
//	@Security	CookieAuth
//	@Param		id		path		string					true	"Partner ID"	format(uuid)
//	@Param		body	body		dto.UpdateUserRequest	true	"Fields to change"
//	@Success	200		{object}	response.Success{data=dto.PartnerResponse}
//	@Failure	404		{object}	response.Failure
//	@Failure	409		{object}	response.Failure	"email already in use"
//	@Failure	422		{object}	response.Failure
//	@Router		/partners/{id} [patch]
func (h *PartnerHandler) Update(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req dto.UpdateUserRequest
	if !bindJSON(c, &req) {
		return
	}
	u, err := h.svc.Update(c.Request.Context(), middleware.CurrentActor(c), id, req.ToInput())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, "Partner updated", dto.ToPartner(u))
}

// Block
//
//	@Summary		Block a partner
//	@Description	Revokes all of the partner's sessions.
//	@Tags			Super Admin - Partners,Admin (Sub-admin) - Partners
//	@Accept			json
//	@Produce		json
//	@Security		CookieAuth
//	@Param			id	path		string	true	"Partner ID"	format(uuid)
//	@Success		200	{object}	response.Success{data=dto.PartnerResponse}
//	@Failure		404	{object}	response.Failure
//	@Failure		409	{object}	response.Failure	"already blocked"
//	@Router			/partners/{id}/block [post]
func (h *PartnerHandler) Block(c *gin.Context) {
	runAction(c, h.svc.Block, "Partner blocked", dto.ToPartner)
}

// Unblock
//
//	@Summary	Unblock a partner
//	@Tags		Super Admin - Partners,Admin (Sub-admin) - Partners
//	@Accept		json
//	@Produce	json
//	@Security	CookieAuth
//	@Param		id	path		string	true	"Partner ID"	format(uuid)
//	@Success	200	{object}	response.Success{data=dto.PartnerResponse}
//	@Failure	404	{object}	response.Failure
//	@Failure	409	{object}	response.Failure	"not blocked"
//	@Router		/partners/{id}/unblock [post]
func (h *PartnerHandler) Unblock(c *gin.Context) {
	runAction(c, h.svc.Unblock, "Partner unblocked", dto.ToPartner)
}
