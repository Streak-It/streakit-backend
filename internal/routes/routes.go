// Package routes maps URLs to handlers and attaches per-route middleware.
package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/handler"
	"github.com/niteshs1/streakit-api/internal/middleware"
)

type Handlers struct {
	Health        *handler.HealthHandler
	Auth          *handler.AuthHandler
	Team          *handler.TeamHandler
	Partner       *handler.PartnerHandler
	AttendeeAdmin *handler.AttendeeAdminHandler
	Venue         *handler.VenueHandler
	Artist        *handler.ArtistHandler
	Event         *handler.EventHandler
	Audit         *handler.AuditHandler
	PartnerPortal *handler.PartnerPortalHandler
	Attendee      *handler.AttendeeHandler
}

type Options struct {
	// Authenticator backs the access-cookie middleware.
	Authenticator middleware.Authenticator
	// EnableSwagger mounts /swagger (SWAGGER_ENABLED, default on).
	EnableSwagger bool
}

func Register(router *gin.Engine, h Handlers, opts Options) {
	// Probes at the root for orchestrators (k8s / docker healthcheck).
	router.GET("/health", h.Health.Live)
	router.GET("/ready", h.Health.Ready)

	if opts.EnableSwagger {
		router.GET("/swagger", func(c *gin.Context) { c.Redirect(302, "/swagger/index.html") })
		router.GET("/swagger/index.html", handler.SwaggerUI)
		router.GET("/swagger/doc.json", handler.SwaggerDoc)
	}

	api := router.Group("/api/v1", middleware.RequireJSON())
	api.GET("/health", h.Health.Live)
	api.GET("/ready", h.Health.Ready)

	authed := middleware.RequireAuth(opts.Authenticator)
	superAdmin := middleware.RequireRole(domain.RoleSuperAdmin)
	staff := middleware.RequireRole(domain.RoleSuperAdmin, domain.RoleAdmin)
	partner := middleware.RequireRole(domain.RolePartner)
	attendee := middleware.RequireRole(domain.RoleAttendee)

	// ---- Auth (register/login/refresh/logout are public) ----
	a := api.Group("/auth")
	a.POST("/register", h.Auth.Register)
	a.POST("/login", h.Auth.Login)
	a.POST("/refresh", h.Auth.Refresh)
	a.POST("/logout", h.Auth.Logout)
	a.GET("/me", authed, h.Auth.Me)
	a.POST("/password", authed, h.Auth.ChangePassword)

	// ---- Partner portal: a partner's own assigned events, read-only ----
	p := api.Group("/partner", authed, partner)
	p.GET("/events", h.PartnerPortal.ListEvents)
	p.GET("/events/:id", h.PartnerPortal.GetEvent)
	p.GET("/events/:id/stats", h.PartnerPortal.EventStats)
	p.GET("/events/:id/feedback", h.PartnerPortal.EventFeedback)

	// ---- Attendee app ----
	f := api.Group("/attendee", authed, attendee)
	f.GET("/events", h.Attendee.ListEvents)
	f.GET("/events/:id", h.Attendee.GetEvent)
	f.POST("/events/:id/check-in", h.Attendee.CheckIn)
	f.POST("/events/:id/feedback", h.Attendee.SubmitFeedback)
	f.GET("/history", h.Attendee.History)
	f.GET("/me/progress", h.Attendee.Progress)
	f.GET("/badges/:code/share", h.Attendee.ShareBadge)

	// Everything below requires an authenticated staff member.
	s := api.Group("", authed, staff)

	// ---- Team: read for all staff, write for super admins ----
	team := s.Group("/team/users")
	team.GET("", h.Team.List)
	team.GET("/:id", h.Team.Get)
	team.POST("", superAdmin, h.Team.Create)
	team.PATCH("/:id", superAdmin, h.Team.Update)
	team.POST("/:id/block", superAdmin, h.Team.Block)
	team.POST("/:id/unblock", superAdmin, h.Team.Unblock)
	team.POST("/:id/role", superAdmin, h.Team.ChangeRole)

	// ---- Partner accounts: admins are scoped to the ones they created ----
	pt := s.Group("/partners")
	pt.POST("", h.Partner.Create)
	pt.GET("", h.Partner.List)
	pt.GET("/:id", h.Partner.Get)
	pt.PATCH("/:id", h.Partner.Update)
	pt.POST("/:id/block", h.Partner.Block)
	pt.POST("/:id/unblock", h.Partner.Unblock)

	// ---- Attendee accounts: admins see attendees of their own events ----
	at := s.Group("/attendees")
	at.GET("", h.AttendeeAdmin.List)
	at.GET("/:id", h.AttendeeAdmin.Get)
	at.POST("/:id/block", superAdmin, h.AttendeeAdmin.Block)
	at.POST("/:id/unblock", superAdmin, h.AttendeeAdmin.Unblock)

	// ---- Venues ----
	v := s.Group("/venues")
	v.POST("", h.Venue.Create)
	v.GET("", h.Venue.List)
	v.GET("/:id", h.Venue.Get)
	v.PATCH("/:id", h.Venue.Update)
	v.POST("/:id/retire", h.Venue.Retire)
	v.POST("/:id/restore", h.Venue.Restore)

	// ---- Artists ----
	ar := s.Group("/artists")
	ar.POST("", h.Artist.Create)
	ar.GET("", h.Artist.List)
	ar.GET("/:id", h.Artist.Get)
	ar.PATCH("/:id", h.Artist.Update)
	ar.POST("/:id/hide", h.Artist.Hide)
	ar.POST("/:id/unhide", h.Artist.Unhide)

	// ---- Events: admins are scoped to the ones they created ----
	e := s.Group("/events")
	e.POST("", h.Event.Create)
	e.GET("", h.Event.List)
	e.GET("/:id", h.Event.Get)
	e.PATCH("/:id", h.Event.Update)
	e.PUT("/:id/lineup", h.Event.ReplaceLineup)
	e.POST("/:id/publish", h.Event.Publish)
	e.POST("/:id/unpublish", h.Event.Unpublish)
	e.POST("/:id/cancel", h.Event.Cancel)
	e.POST("/:id/postpone", h.Event.Postpone)
	e.POST("/:id/restore", h.Event.Restore)
	e.PUT("/:id/partner", h.Event.AssignPartner)
	e.GET("/:id/stats", h.Event.Stats)
	e.GET("/:id/feedback", h.Event.Feedback)

	// ---- Audit ----
	s.GET("/audit", h.Audit.List)
}
