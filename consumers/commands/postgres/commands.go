// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/MainfluxLabs/mainflux/consumers/commands"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
)

var _ commands.CommandRepository = (*commandRepository)(nil)

type commandRepository struct {
	db dbutil.Database
}

// NewCommandRepository instantiates a PostgreSQL implementation of command repository.
func NewCommandRepository(db dbutil.Database) commands.CommandRepository {
	return &commandRepository{
		db: db,
	}
}

func (cr commandRepository) Save(ctx context.Context, cmd commands.Command) error {
	// A redelivered command is stored once.
	q := `INSERT INTO commands (id, recipient_type, recipient_id, sender_type, sender_id, subtopic, protocol,
		payload, payload_hash, created, status)
		VALUES (:id, :recipient_type, :recipient_id, :sender_type, :sender_id, :subtopic, :protocol,
		:payload, :payload_hash, :created, :status)
		ON CONFLICT (recipient_type, recipient_id, created, subtopic, payload_hash) DO NOTHING;`

	if _, err := cr.db.NamedExecContext(ctx, q, toDBCommand(cmd)); err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if ok && (pgErr.Code == pgerrcode.InvalidTextRepresentation ||
			pgErr.Code == pgerrcode.StringDataRightTruncationDataException) {
			return errors.Wrap(dbutil.ErrMalformedEntity, err)
		}
		return errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	return nil
}

func (cr commandRepository) RetrieveByRecipient(ctx context.Context, recipientType, recipientID string, pm commands.PageMetadata) (commands.CommandsPage, error) {
	dq := dbutil.GetDirQuery(pm.Dir)
	olq := dbutil.GetOffsetLimitQuery(pm.Limit)
	whereClause := dbutil.BuildWhereClause(conditions(pm)...)

	q := fmt.Sprintf(`SELECT id, recipient_type, recipient_id, sender_type, sender_id, subtopic, protocol,
		payload, created, status
		FROM commands
		%s
		ORDER BY created %s, id %s %s;`, whereClause, dq, dq, olq)
	qc := fmt.Sprintf(`SELECT COUNT(*) FROM commands %s;`, whereClause)

	params := queryParams(recipientType, recipientID, pm)

	rows, err := cr.db.NamedQueryContext(ctx, q, params)
	if err != nil {
		return commands.CommandsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}
	defer rows.Close()

	var items []commands.Command
	for rows.Next() {
		var dbc dbCommand
		if err := rows.StructScan(&dbc); err != nil {
			return commands.CommandsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}
		items = append(items, toCommand(dbc))
	}

	total, err := dbutil.Total(ctx, cr.db, qc, params)
	if err != nil {
		return commands.CommandsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return commands.CommandsPage{
		Total:    total,
		Commands: items,
	}, nil
}

func (cr commandRepository) Remove(ctx context.Context, recipientType, recipientID string, pm commands.PageMetadata) error {
	q := fmt.Sprintf(`DELETE FROM commands %s;`, dbutil.BuildWhereClause(conditions(pm)...))

	if _, err := cr.db.NamedExecContext(ctx, q, queryParams(recipientType, recipientID, pm)); err != nil {
		return errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return nil
}

func (cr commandRepository) RemoveByGroup(ctx context.Context, groupID string, thingIDs []string) error {
	q := `DELETE FROM commands
		WHERE (recipient_type = :group_type AND recipient_id = :group_id)
		OR (recipient_type = :thing_type AND recipient_id = ANY(CAST(:thing_ids AS uuid[])));`

	params := map[string]any{
		"group_type": commands.RecipientGroup,
		"group_id":   groupID,
		"thing_type": commands.RecipientThing,
		"thing_ids":  thingIDs,
	}

	if _, err := cr.db.NamedExecContext(ctx, q, params); err != nil {
		return errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return nil
}

func queryParams(recipientType, recipientID string, pm commands.PageMetadata) map[string]any {
	return map[string]any{
		"recipient_type": recipientType,
		"recipient_id":   recipientID,
		"protocol":       pm.Protocol,
		"subtopic":       pm.Subtopic,
		"sender_type":    pm.SenderType,
		"sender_id":      pm.SenderID,
		"from":           pm.From,
		"to":             pm.To,
		"limit":          pm.Limit,
		"offset":         pm.Offset,
	}
}

func conditions(pm commands.PageMetadata) []string {
	conds := []string{"recipient_type = :recipient_type", "recipient_id = :recipient_id"}
	if pm.Protocol != "" {
		conds = append(conds, "protocol = :protocol")
	}
	if pm.Subtopic != "" {
		conds = append(conds, "subtopic = :subtopic")
	}
	if pm.SenderType != "" {
		conds = append(conds, "sender_type = :sender_type")
	}
	if pm.SenderID != "" {
		conds = append(conds, "sender_id = :sender_id")
	}
	if pm.From != 0 {
		conds = append(conds, "created >= :from")
	}
	if pm.To != 0 {
		conds = append(conds, "created < :to")
	}

	return conds
}

type dbCommand struct {
	ID            string         `db:"id"`
	RecipientType string         `db:"recipient_type"`
	RecipientID   string         `db:"recipient_id"`
	SenderType    string         `db:"sender_type"`
	SenderID      sql.NullString `db:"sender_id"`
	Subtopic      string         `db:"subtopic"`
	Protocol      string         `db:"protocol"`
	Payload       []byte         `db:"payload"`
	PayloadHash   int32          `db:"payload_hash"`
	Created       int64          `db:"created"`
	Status        string         `db:"status"`
}

func toDBCommand(cmd commands.Command) dbCommand {
	return dbCommand{
		ID:            cmd.ID,
		RecipientType: cmd.RecipientType,
		RecipientID:   cmd.RecipientID,
		SenderType:    cmd.SenderType,
		SenderID:      sql.NullString{String: cmd.SenderID, Valid: cmd.SenderID != ""},
		Subtopic:      cmd.Subtopic,
		Protocol:      cmd.Protocol,
		Payload:       cmd.Payload,
		PayloadHash:   messaging.PayloadHash(cmd.Payload),
		Created:       cmd.Created,
		Status:        cmd.Status,
	}
}

func toCommand(dbc dbCommand) commands.Command {
	return commands.Command{
		ID:            dbc.ID,
		RecipientType: dbc.RecipientType,
		RecipientID:   dbc.RecipientID,
		SenderType:    dbc.SenderType,
		SenderID:      dbc.SenderID.String,
		Subtopic:      dbc.Subtopic,
		Protocol:      dbc.Protocol,
		Payload:       dbc.Payload,
		Created:       dbc.Created,
		Status:        dbc.Status,
	}
}
