package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// UserBadge is a badge earned by an attendee. The catalog of titles and
// descriptions lives in code (internal/domain/engagement.go).
type UserBadge struct {
	ent.Schema
}

func (UserBadge) Mixin() []ent.Mixin {
	return []ent.Mixin{BaseMixin{}}
}

func (UserBadge) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("user_id", uuid.UUID{}).
			Immutable(),
		field.Enum("badge_code").
			Values("first_checkin", "streak_3", "streak_7", "events_10", "first_feedback").
			Immutable(),
		field.Time("awarded_at").
			Default(nowUTC).
			Immutable().
			SchemaType(timestamptz),
	}
}

func (UserBadge) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("badges").
			Field("user_id").
			Unique().
			Required().
			Immutable(),
	}
}

func (UserBadge) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "badge_code").Unique(),
	}
}
