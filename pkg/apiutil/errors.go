// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package apiutil

import "github.com/MainfluxLabs/mainflux/pkg/errors"

// Errors defined in this file are used by the LoggingErrorEncoder decorator
// to distinguish and log API request validation errors and avoid that service
// errors are logged twice.
var (
	// ErrBearerToken indicates missing or invalid bearer user token.
	ErrBearerToken = errors.New("missing or invalid bearer user token")

	// ErrBearerKey indicates missing or invalid bearer entity key.
	ErrBearerKey = errors.New("missing or invalid bearer entity key")

	// ErrMissingThingKey indicates missing thing key.
	ErrMissingThingKey = errors.New("missing thing key")

	// ErrMissingGroupID indicates missing group ID.
	ErrMissingGroupID = errors.New("missing group id")

	// ErrMissingOrgID indicates missing org ID.
	ErrMissingOrgID = errors.New("missing org id")

	// ErrMissingThingID indicates missing thing ID.
	ErrMissingThingID = errors.New("missing thing id")

	// ErrMissingProfileID indicates missing profile ID.
	ErrMissingProfileID = errors.New("missing profile id")

	// ErrMissingMemberID indicates missing member ID.
	ErrMissingMemberID = errors.New("missing member id")

	// ErrMissingNotifierID indicates missing notifier ID.
	ErrMissingNotifierID = errors.New("missing notifier id")

	// ErrMissingAlarmID indicates missing alarm ID.
	ErrMissingAlarmID = errors.New("missing alarm id")

	// ErrMissingRuleID indicates missing rule ID.
	ErrMissingRuleID = errors.New("missing rule id")

	// ErrMissingScriptID indicates missing script ID.
	ErrMissingScriptID = errors.New("missing script id")

	// ErrMissingScriptRunID indicates missing script run ID.
	ErrMissingScriptRunID = errors.New("missing script run id")

	// ErrMissingRuleRunID indicates missing rule run ID.
	ErrMissingRuleRunID = errors.New("missing rule run id")

	// ErrMissingUserID indicates missing user ID.
	ErrMissingUserID = errors.New("missing user id")

	// ErrMissingRole indicates missing role.
	ErrMissingRole = errors.New("missing role")

	// ErrMissingObject indicates missing object.
	ErrMissingObject = errors.New("missing object")

	// ErrMissingKeyID indicates missing ID of key.
	ErrMissingKeyID = errors.New("missing key ID")

	// ErrMissingExternalThingKey indicates missing external thing key
	ErrMissingExternalThingKey = errors.New("missing external thing key")

	// ErrMissingInviteID incidates missing ID of Invite.
	ErrMissingInviteID = errors.New("missing invite ID")

	// ErrInvalidSubject indicates invalid subject.
	ErrInvalidSubject = errors.New("invalid subject")

	// ErrInvalidAction indicates invalid action.
	ErrInvalidAction = errors.New("invalid action")

	// ErrInvalidAuthKey indicates invalid auth key.
	ErrInvalidAuthKey = errors.New("invalid auth key")

	// ErrInvalidIDFormat indicates an invalid ID format.
	ErrInvalidIDFormat = errors.New("invalid id format provided")

	// ErrThingIDsSize indicates that the number of thing IDs is outside the allowed range.
	ErrThingIDsSize = errors.New("invalid thing ids size")

	// ErrNameSize indicates that name size exceeds the max.
	ErrNameSize = errors.New("invalid name size")

	// ErrExternalKeySize indicates that the external thing key size is out of the allowed range.
	ErrExternalKeySize = errors.New("invalid external key size")

	// ErrEmailSize indicates that email size exceeds the max.
	ErrEmailSize = errors.New("invalid email size")

	// ErrInvalidStatus indicates an invalid user account status.
	ErrInvalidStatus = errors.New("invalid user account status")

	// ErrLimitSize indicates that an invalid limit.
	ErrLimitSize = errors.New("invalid limit size")

	// ErrOffsetSize indicates an invalid offset.
	ErrOffsetSize = errors.New("invalid offset size")

	// ErrInvalidOrder indicates an invalid list order.
	ErrInvalidOrder = errors.New("invalid list order provided")

	// ErrInvalidDirection indicates an invalid list direction.
	ErrInvalidDirection = errors.New("invalid list direction provided")

	// ErrEmptyList indicates that entity data is empty.
	ErrEmptyList = errors.New("empty list provided")

	// ErrEmptyState indicates that the provided state object is empty.
	ErrEmptyState = errors.New("empty state provided")

	// ErrMissingRecipientID indicates missing recipient ID.
	ErrMissingRecipientID = errors.New("missing recipient ID")

	// ErrMissingSerial indicates missing serial.
	ErrMissingSerial = errors.New("missing serial")

	// ErrMissingCertData indicates missing cert data (ttl, key_type or key_bits).
	ErrMissingCertData = errors.New("missing certificate data")

	// ErrInvalidContact indicates an invalid contact.
	ErrInvalidContact = errors.New("invalid contact")

	// ErrMissingEmail indicates missing email.
	ErrMissingEmail = errors.New("missing email")

	// ErrMissingEmailToken indicates a missing e-mail verification token.
	ErrMissingEmailToken = errors.New("missing e-mail verification token")

	// ErrMissingRedirectPath indicates missing endpoint path from the frontend.
	ErrMissingRedirectPath = errors.New("missing redirect path")

	// ErrMissingPass indicates missing password.
	ErrMissingPass = errors.New("missing password")

	// ErrMissingConfPass indicates missing conf password.
	ErrMissingConfPass = errors.New("missing conf password")

	// ErrInvalidResetPass indicates an invalid reset password.
	ErrInvalidResetPass = errors.New("invalid reset password")

	// ErrInvalidComparator indicates an invalid comparator.
	ErrInvalidComparator = errors.New("invalid comparator")

	// ErrInvalidAPIKey indicates an invalid API key type.
	ErrInvalidAPIKey = errors.New("invalid api key type")

	// ErrMissingKeyDuration indicates a missing API key duration.
	ErrMissingKeyDuration = errors.New("missing api key duration")

	// ErrUnsupportedContentType indicates unacceptable or lack of Content-Type
	ErrUnsupportedContentType = errors.New("unsupported content type")

	// ErrInvalidQueryParams indicates invalid query parameters
	ErrInvalidQueryParams = errors.New("invalid query parameters")

	// ErrInvalidAggType indicates invalid aggregation type
	ErrInvalidAggType = errors.New("invalid aggregation type")

	// ErrInvalidAggInterval indicates invalid aggregation interval
	ErrInvalidAggInterval = errors.New("invalid aggregation interval")

	// ErrNotFoundParam indicates that the parameter was not found in the query
	ErrNotFoundParam = errors.New("parameter not found in the query")

	// ErrInvalidRole indicates an invalid role.
	ErrInvalidRole = errors.New("invalid role")

	// ErrMissingConditionField indicates a missing condition field
	ErrMissingConditionField = errors.New("missing condition field")

	// ErrInvalidConditionComparator indicates an invalid condition comparator
	ErrInvalidConditionComparator = errors.New("invalid condition comparator")

	// ErrMissingConditionThreshold indicates a missing condition threshold
	ErrMissingConditionThreshold = errors.New("missing condition threshold")

	// ErrInvalidActionType indicates an invalid action type
	ErrInvalidActionType = errors.New("missing or invalid action type")

	// ErrMissingActionID indicates a missing action id
	ErrMissingActionID = errors.New("missing action id")

	// ErrInvalidAlarmLevel indicates an invalid alarm level value
	ErrInvalidAlarmLevel = errors.New("invalid alarm level")

	// ErrInvalidAlarmStatus indicates an invalid alarm status value
	ErrInvalidAlarmStatus = errors.New("invalid alarm status")

	// ErrInvalidOperator indicates an invalid logical operator
	ErrInvalidOperator = errors.New("missing or invalid logical operator")

	// ErrInvalidInputType indicates an invalid rule input type
	ErrInvalidInputType = errors.New("missing or invalid input type")

	// ErrInvalidConditionType indicates an invalid condition type
	ErrInvalidConditionType = errors.New("missing or invalid condition type")

	// ErrInvalidConditionMode indicates an invalid geofence condition mode
	ErrInvalidConditionMode = errors.New("missing or invalid condition mode")

	// ErrInvalidConditionArea indicates an invalid geofence condition area
	ErrInvalidConditionArea = errors.New("missing or invalid condition area")

	// ErrInviteExpired indicates that an invite has expired
	ErrInviteExpired = errors.New("invite expired")

	// ErrInviteExpired indicates that an invite is in an invalid state for a certain action to be performed on it
	ErrInvalidInviteState = errors.New("invalid invite state")

	// ErrUserAlreadyInvited indicates that the invitee already has a pending invitation to join the same Org
	ErrUserAlreadyInvited = errors.New("user already has pending invite to org")

	// ErrInvalidThingKeyType indicates an invalid or missing type of thing authentication key
	ErrInvalidThingKeyType = errors.New("invalid thing key type")

	// ErrInvalidThingType indicates an invalid or missing thing type
	ErrInvalidThingType = errors.New("missing or invalid thing type")

	// ErrInvalidDefaultLocation indicates an incomplete or out-of-range default location
	ErrInvalidDefaultLocation = errors.New("invalid default location")

	// ErrInvalidSenderType indicates an invalid command sender type.
	ErrInvalidSenderType = errors.New("invalid sender type")

	// ErrInvalidContentType indicates an invalid profile configuration content type.
	ErrInvalidContentType = errors.New("invalid profile content type")

	// ErrInvalidCoordinateFields indicates an invalid profile coordinate fields combination.
	ErrInvalidCoordinateFields = errors.New("invalid profile coordinate fields")

	// ErrMissingAuth indicates that neither a thing key nor a user token was provided.
	ErrMissingAuth = errors.New("missing thing key or bearer token")

	// ErrInvalidProvider indicates an invalid or missing provider
	ErrInvalidProvider = errors.New("missing or invalid provider")

	// ErrMissingProviderCode indicates a missing provider code
	ErrMissingProviderCode = errors.New("missing provider code")

	// ErrInvalidState indicates an invalid or missing state
	ErrInvalidState = errors.New("missing or invalid state")
)
