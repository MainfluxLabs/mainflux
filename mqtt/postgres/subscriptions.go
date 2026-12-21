package postgres

import (
	"context"
	"fmt"

	"github.com/MainfluxLabs/mainflux/mqtt"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
)

var _ mqtt.Repository = (*mqttRepository)(nil)

type mqttRepository struct {
	db dbutil.Database
}

// NewRepository instantiates a PostgreSQL implementation of mqt repository.
func NewRepository(db dbutil.Database) mqtt.Repository {
	return &mqttRepository{db: db}
}

func (mr *mqttRepository) Save(ctx context.Context, sub mqtt.Subscription) error {
	// Subscriptions are defined per (thing, group, topic), not per MQTT client.
	// A single thing may connect multiple times or from multiple clients and
	// subscribe to the same topic repeatedly.
	// Attempting to create an already existing subscription is therefore
	// an expected and valid scenario and should be treated as a no-op,
	// not as an error. The primary key still guarantees uniqueness.
	q := `INSERT INTO subscriptions (topic, thing_id, group_id, created_at)
		  VALUES (:topic, :thing_id, :group_id, :created_at)
		  ON CONFLICT (topic, group_id, thing_id)
		  DO NOTHING;`

	dbSub := dbSubscription{
		Topic:     sub.Topic,
		ThingID:   sub.ThingID,
		GroupID:   sub.GroupID,
		CreatedAt: sub.CreatedAt,
	}

	if _, err := mr.db.NamedExecContext(ctx, q, dbSub); err != nil {
		return errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	return nil
}

func (mr *mqttRepository) RetrieveByGroup(ctx context.Context, pm mqtt.PageMetadata, groupID string) (mqtt.Page, error) {
	olq := dbutil.GetOffsetLimitQuery(pm.Limit)
	tq, topic := dbutil.GetLikeQuery("topic", pm.Topic)
	whereClause := dbutil.BuildWhereClause("group_id = :group_id", tq)

	q := fmt.Sprintf(`SELECT topic, group_id, thing_id, created_at FROM subscriptions %s ORDER BY created_at, topic, thing_id %s;`, whereClause, olq)
	params := map[string]any{
		"group_id": groupID,
		"topic":    topic,
		"limit":    pm.Limit,
		"offset":   pm.Offset,
	}

	rows, err := mr.db.NamedQueryContext(ctx, q, params)
	if err != nil {
		return mqtt.Page{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}
	defer rows.Close()

	items := []mqtt.Subscription{}
	for rows.Next() {
		item := dbSubscription{}
		if err := rows.StructScan(&item); err != nil {
			return mqtt.Page{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}
		items = append(items, fromDBSub(item))
	}

	cq := fmt.Sprintf(`SELECT COUNT(*) FROM subscriptions %s`, whereClause)
	total, err := dbutil.Total(ctx, mr.db, cq, params)
	if err != nil {
		return mqtt.Page{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return mqtt.Page{
		Total:         total,
		Subscriptions: items,
	}, nil

}

func (mr *mqttRepository) Remove(ctx context.Context, sub mqtt.Subscription) error {
	q := `DELETE FROM subscriptions 
          WHERE topic = :topic AND thing_id = :thing_id AND group_id = :group_id;`
	dbSub := dbSubscription{
		Topic:   sub.Topic,
		ThingID: sub.ThingID,
		GroupID: sub.GroupID,
	}
	return mr.executeDelete(ctx, q, dbSub)
}

func (mr *mqttRepository) RemoveByThing(ctx context.Context, thingID string) error {
	q := `DELETE FROM subscriptions WHERE thing_id = :thing_id;`
	return mr.executeDelete(ctx, q, dbSubscription{ThingID: thingID})
}

func (mr *mqttRepository) RemoveByGroup(ctx context.Context, groupID string) error {
	q := `DELETE FROM subscriptions WHERE group_id = :group_id;`
	return mr.executeDelete(ctx, q, dbSubscription{GroupID: groupID})
}

func (mr *mqttRepository) executeDelete(ctx context.Context, query string, dbSub dbSubscription) error {
	if _, err := mr.db.NamedExecContext(ctx, query, dbSub); err != nil {
		return errors.Wrap(dbutil.ErrRemoveEntity, err)
	}
	return nil
}

type dbSubscription struct {
	Topic     string  `db:"topic"`
	ThingID   string  `db:"thing_id"`
	GroupID   string  `db:"group_id"`
	CreatedAt float64 `db:"created_at"`
}

func fromDBSub(sub dbSubscription) mqtt.Subscription {
	return mqtt.Subscription{
		Topic:     sub.Topic,
		ThingID:   sub.ThingID,
		GroupID:   sub.GroupID,
		CreatedAt: sub.CreatedAt,
	}
}
