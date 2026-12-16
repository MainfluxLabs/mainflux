// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package timescale

import (
	"context"

	"github.com/MainfluxLabs/mainflux/consumers"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	mfjson "github.com/MainfluxLabs/mainflux/pkg/transformers/json"
	"github.com/MainfluxLabs/mainflux/pkg/transformers/senml"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx" // required for DB access
)

var (
	errInvalidMessage = errors.New("invalid message representation")
	errTransRollback  = errors.New("failed to rollback transaction")
)

var _ consumers.MessageConsumer = (*timescaleRepo)(nil)

type timescaleRepo struct {
	db *sqlx.DB
}

// New returns new TimescaleSQL writer.
func New(db *sqlx.DB) consumers.MessageConsumer {
	return &timescaleRepo{db: db}
}

func (tr timescaleRepo) ConsumeMessage(_ string, msg protomfx.Message) error {
	switch msg.ContentType {
	case messaging.JSONContentType:
		return tr.saveJSON(messaging.ToJSONMessages(msg))
	default:
		msgs, err := messaging.ToSenMLMessages(msg)
		if err != nil {
			return errors.Wrap(errors.ErrSaveMessages, err)
		}

		return tr.saveSenML(msgs)
	}
}

func (tr timescaleRepo) saveSenML(msgs []senml.Message) (err error) {
	q := `INSERT INTO senml (subtopic, thing_id, protocol,
          name, unit, value, string_value, bool_value, data_value, sum,
          time, update_time, lat, lon)
          VALUES (:subtopic, :thing_id, :protocol, :name, :unit,
          :value, :string_value, :bool_value, :data_value, :sum,
          :time, :update_time, :lat, :lon);`

	tx, err := tr.db.BeginTxx(context.Background(), nil)
	if err != nil {
		return errors.Wrap(errors.ErrSaveMessages, err)
	}
	defer func() {
		if err != nil {
			if txErr := tx.Rollback(); txErr != nil {
				err = errors.Wrap(err, errors.Wrap(errTransRollback, txErr))
			}
			return
		}

		if err = tx.Commit(); err != nil {
			err = errors.Wrap(errors.ErrSaveMessages, err)
		}
	}()

	if err := dbutil.NamedExecBatch(context.Background(), tx, q, msgs); err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if ok {
			switch pgErr.Code {
			case pgerrcode.InvalidTextRepresentation:
				return errors.Wrap(errors.ErrSaveMessages, errInvalidMessage)
			}
		}

		return errors.Wrap(errors.ErrSaveMessages, err)
	}

	return err
}

type jsonRow struct {
	mfjson.Message
	PayloadHash int32 `db:"payload_hash"`
}

func (tr timescaleRepo) saveJSON(msgs []mfjson.Message) error {
	q := `INSERT INTO json (created, subtopic, thing_id, protocol, payload, payload_hash, lat, lon)
          VALUES (:created, :subtopic, :thing_id, :protocol, :payload, :payload_hash, :lat, :lon)
          ON CONFLICT (created, thing_id, subtopic, payload_hash) DO NOTHING;`

	tx, err := tr.db.BeginTxx(context.Background(), nil)
	if err != nil {
		return errors.Wrap(errors.ErrSaveMessages, err)
	}
	defer func() {
		if err != nil {
			if txErr := tx.Rollback(); txErr != nil {
				err = errors.Wrap(err, errors.Wrap(errTransRollback, txErr))
			}
			return
		}

		if err = tx.Commit(); err != nil {
			err = errors.Wrap(errors.ErrSaveMessages, err)
		}
	}()

	rows := make([]jsonRow, 0, len(msgs))
	for _, dbmsg := range msgs {
		row := jsonRow{Message: dbmsg, PayloadHash: messaging.PayloadHash(dbmsg.Payload)}

		rows = append(rows, row)
	}

	if err := dbutil.NamedExecBatch(context.Background(), tx, q, rows); err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if ok {
			switch pgErr.Code {
			case pgerrcode.InvalidTextRepresentation:
				return errors.Wrap(errors.ErrSaveMessages, errInvalidMessage)
			}
		}

		return errors.Wrap(errors.ErrSaveMessages, err)
	}

	return err
}
