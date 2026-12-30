// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package webhooks

import (
	"context"
	stderrors "errors"
	"fmt"

	"github.com/MainfluxLabs/mainflux/consumers"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"golang.org/x/sync/errgroup"
)

const forwardWorkers = 10

// ErrForwardWebhooks indicates that forwarding to one or more webhooks failed.
var ErrForwardWebhooks = errors.New("failed to forward webhooks")

// PageMetadata contains page metadata that helps navigation.
type PageMetadata struct {
	Total    uint64         `json:"total,omitempty"`
	Offset   uint64         `json:"offset,omitempty"`
	Limit    uint64         `json:"limit,omitempty"`
	Order    string         `json:"order,omitempty"`
	Dir      string         `json:"dir,omitempty"`
	Name     string         `json:"name,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
	URL      string         `json:"url,omitempty"`
}

// Service specifies an API that must be fullfiled by the domain service
// implementation, and all of its decorators (e.g. logging & metrics).
// All methods that accept a token parameter use it to identify and authorize
// the user performing the operation.
type Service interface {
	// CreateWebhooks creates webhooks for certain thing identified by the provided ID.
	CreateWebhooks(ctx context.Context, token, thingID string, webhooks ...Webhook) ([]Webhook, error)

	// ListWebhooksByGroup retrieves data about a subset of webhooks
	// related to a certain group identified by the provided ID.
	ListWebhooksByGroup(ctx context.Context, token, groupID string, pm PageMetadata) (WebhooksPage, error)

	// ListWebhooksByThing retrieves data about a subset of webhooks
	// related to a certain thing identified by the provided ID.
	ListWebhooksByThing(ctx context.Context, token, thingID string, pm PageMetadata) (WebhooksPage, error)

	// ViewWebhook retrieves data about the webhook identified with the provided ID.
	ViewWebhook(ctx context.Context, token, id string) (Webhook, error)

	// UpdateWebhook updates the webhook identified by the provided ID.
	UpdateWebhook(ctx context.Context, token string, webhook Webhook) error

	// UpdateWebhooksGroup updates the group ID of webhooks related to the given thing ID.
	UpdateWebhooksGroup(ctx context.Context, thingID, groupID string) error

	// RemoveWebhooks removes the webhooks identified with the provided IDs and returns the removed webhooks.
	RemoveWebhooks(ctx context.Context, token string, id ...string) ([]Webhook, error)

	// RemoveWebhooksByThing removes webhooks related to the given thing ID.
	RemoveWebhooksByThing(ctx context.Context, thingID string) error

	// RemoveWebhooksByGroup removes webhooks related to the given group ID.
	RemoveWebhooksByGroup(ctx context.Context, groupID string) error

	consumers.WebhookConsumer
}

type webhooksService struct {
	things     domain.ThingsClient
	webhooks   WebhookRepository
	forwarder  Forwarder
	idProvider uuid.IDProvider
}

var _ Service = (*webhooksService)(nil)

// New instantiates the webhooks service implementation.
func New(things domain.ThingsClient, webhooks WebhookRepository, forwarder Forwarder, idp uuid.IDProvider) Service {
	return &webhooksService{
		things:     things,
		webhooks:   webhooks,
		forwarder:  forwarder,
		idProvider: idp,
	}
}

func (ws *webhooksService) CreateWebhooks(ctx context.Context, token, thingID string, webhooks ...Webhook) ([]Webhook, error) {
	err := ws.things.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: thingID, Action: domain.GroupEditor})
	if err != nil {
		return []Webhook{}, err
	}

	grID, err := ws.things.GetGroupIDByThing(ctx, thingID)
	if err != nil {
		return []Webhook{}, err
	}

	whs := []Webhook{}
	for _, wh := range webhooks {
		wh.GroupID = grID
		wh.ThingID = thingID

		id, err := ws.idProvider.ID()
		if err != nil {
			return []Webhook{}, err
		}
		wh.ID = id

		whs = append(whs, wh)
	}

	whs, err = ws.webhooks.Save(ctx, whs...)
	if err != nil {
		return []Webhook{}, err
	}

	return whs, nil
}

func (ws *webhooksService) ListWebhooksByGroup(ctx context.Context, token, groupID string, pm PageMetadata) (WebhooksPage, error) {
	err := ws.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: groupID, Action: domain.GroupViewer})
	if err != nil {
		return WebhooksPage{}, err
	}

	webhooks, err := ws.webhooks.RetrieveByGroup(ctx, groupID, pm)
	if err != nil {
		return WebhooksPage{}, err
	}

	return webhooks, nil
}

func (ws *webhooksService) ListWebhooksByThing(ctx context.Context, token, thingID string, pm PageMetadata) (WebhooksPage, error) {
	err := ws.things.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: thingID, Action: domain.GroupViewer})
	if err != nil {
		return WebhooksPage{}, err
	}

	webhooks, err := ws.webhooks.RetrieveByThing(ctx, thingID, pm)
	if err != nil {
		return WebhooksPage{}, err
	}

	return webhooks, nil
}

func (ws *webhooksService) ViewWebhook(ctx context.Context, token, id string) (Webhook, error) {
	webhook, err := ws.webhooks.RetrieveByID(ctx, id)
	if err != nil {
		return Webhook{}, err
	}

	if err := ws.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: webhook.GroupID, Action: domain.GroupViewer}); err != nil {
		return Webhook{}, err
	}

	return webhook, nil
}

func (ws *webhooksService) UpdateWebhook(ctx context.Context, token string, webhook Webhook) error {
	wh, err := ws.webhooks.RetrieveByID(ctx, webhook.ID)
	if err != nil {
		return err
	}

	if err := ws.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: wh.GroupID, Action: domain.GroupEditor}); err != nil {
		return err
	}

	return ws.webhooks.Update(ctx, webhook)
}

func (ws *webhooksService) UpdateWebhooksGroup(ctx context.Context, thingID, groupID string) error {
	return ws.webhooks.UpdateGroup(ctx, thingID, groupID)
}

func (ws *webhooksService) RemoveWebhooks(ctx context.Context, token string, ids ...string) ([]Webhook, error) {
	for _, id := range ids {
		webhook, err := ws.webhooks.RetrieveByID(ctx, id)
		if err != nil {
			return nil, err
		}
		if err := ws.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: webhook.GroupID, Action: domain.GroupEditor}); err != nil {
			return nil, errors.Wrap(errors.ErrAuthorization, err)
		}
	}

	return ws.webhooks.Remove(ctx, ids...)
}

func (ws *webhooksService) RemoveWebhooksByThing(ctx context.Context, thingID string) error {
	return ws.webhooks.RemoveByThing(ctx, thingID)
}

func (ws *webhooksService) RemoveWebhooksByGroup(ctx context.Context, groupID string) error {
	return ws.webhooks.RemoveByGroup(ctx, groupID)
}

func (ws *webhooksService) ConsumeWebhook(_ string, webhook protomfx.Webhook) error {
	ctx := context.Background()

	whs, err := ws.webhooks.RetrieveByThing(ctx, webhook.ThingId, PageMetadata{})
	if err != nil {
		return err
	}

	errs := make([]error, len(whs.Webhooks))

	var g errgroup.Group
	g.SetLimit(forwardWorkers)

	for i, wh := range whs.Webhooks {
		g.Go(func() error {
			if err := ws.forwarder.Forward(ctx, webhook, wh); err != nil {
				errs[i] = fmt.Errorf("webhook %s: %w", wh.ID, err)
			}

			return nil
		})
	}

	g.Wait()

	if err := stderrors.Join(errs...); err != nil {
		return errors.Wrap(ErrForwardWebhooks, err)
	}

	return nil
}
