package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// User is any account: staff (super admin, admin), partner or attendee.
type User struct {
	ent.Schema
}

func (User) Mixin() []ent.Mixin {
	return []ent.Mixin{BaseMixin{}}
}

func (User) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").
			NotEmpty().
			MaxLen(100),
		// Stored trimmed + lower-cased by the service layer.
		field.String("email").
			NotEmpty().
			MaxLen(255).
			Unique(),
		field.String("password_hash").
			NotEmpty().
			Sensitive(),
		field.Enum("role").
			Values("super_admin", "admin", "partner", "attendee").
			Default("admin"),
		field.Enum("status").
			Values("active", "blocked").
			Default("active"),
		field.Time("last_login_at").
			Optional().
			Nillable().
			SchemaType(timestamptz),
		// Staff member who created this partner; nil for every other account.
		field.UUID("created_by", uuid.UUID{}).
			Optional().
			Nillable().
			Immutable(),
		// Engagement counters; only attendees ever move these off zero.
		field.Int("points").
			Default(0).
			NonNegative(),
		field.Int("current_streak").
			Default(0).
			NonNegative(),
		field.Int("longest_streak").
			Default(0).
			NonNegative(),
		field.Time("last_check_in_at").
			Optional().
			Nillable().
			SchemaType(timestamptz),
	}
}

func (User) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("refresh_tokens", RefreshToken.Type),
		// Events this user is assigned to as a partner.
		edge.To("partner_events", Event.Type),
		edge.To("check_ins", CheckIn.Type),
		edge.To("feedback", Feedback.Type),
		edge.To("badges", UserBadge.Type),
	}
}

func (User) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("role", "status"),
		index.Fields("created_by"),
		index.Fields("role", "created_by"),
	}
}
