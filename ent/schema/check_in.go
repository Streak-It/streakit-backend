package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// CheckIn records that an attendee was at an event (at most once per event).
type CheckIn struct {
	ent.Schema
}

func (CheckIn) Mixin() []ent.Mixin {
	return []ent.Mixin{BaseMixin{}}
}

func (CheckIn) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("user_id", uuid.UUID{}).
			Immutable(),
		field.UUID("event_id", uuid.UUID{}).
			Immutable(),
		field.Time("checked_in_at").
			Default(nowUTC).
			Immutable().
			SchemaType(timestamptz),
	}
}

func (CheckIn) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("check_ins").
			Field("user_id").
			Unique().
			Required().
			Immutable(),
		edge.From("event", Event.Type).
			Ref("check_ins").
			Field("event_id").
			Unique().
			Required().
			Immutable(),
	}
}

func (CheckIn) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "event_id").Unique(),
		index.Fields("user_id"),
		index.Fields("event_id"),
	}
}
