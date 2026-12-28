package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// Feedback is an attendee's rating of an event (at most one per event).
type Feedback struct {
	ent.Schema
}

func (Feedback) Mixin() []ent.Mixin {
	return []ent.Mixin{BaseMixin{}}
}

func (Feedback) Annotations() []schema.Annotation {
	// Without this Ent would pluralise the table to "feedbacks".
	return []schema.Annotation{entsql.Annotation{Table: "feedback"}}
}

func (Feedback) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("user_id", uuid.UUID{}).
			Immutable(),
		field.UUID("event_id", uuid.UUID{}).
			Immutable(),
		field.Int("rating").
			Range(1, 5).
			Immutable(),
		// MaxRuneLen, not MaxLen: the limit is in characters, not bytes.
		field.String("comment").
			Optional().
			MaxRuneLen(1000).
			Immutable(),
	}
}

func (Feedback) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("feedback").
			Field("user_id").
			Unique().
			Required().
			Immutable(),
		edge.From("event", Event.Type).
			Ref("feedback").
			Field("event_id").
			Unique().
			Required().
			Immutable(),
	}
}

func (Feedback) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "event_id").Unique(),
		index.Fields("event_id"),
	}
}
