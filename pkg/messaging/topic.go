// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package messaging

import (
	"errors"
	"net/url"
	"strings"
)

const (
	TopicPrefixThings   = "things"
	TopicPrefixGroups   = "groups"
	TopicSuffixCommands = "commands"
	TopicSuffixMessages = "messages"
	TopicSuffixOTA      = "ota"
)

var (
	// ErrMalformedTopic indicates that the topic matches a things/groups pattern but has no ID.
	ErrMalformedTopic = errors.New("malformed topic")

	// ErrMalformedSubtopic indicates that the subtopic is malformed.
	ErrMalformedSubtopic = errors.New("malformed subtopic")
)

// TopicType identifies which things/groups pattern a client topic or path matched.
type TopicType int

const (
	// DefaultTopic is a topic that matches no things/groups pattern; the whole topic is the subtopic.
	DefaultTopic TopicType = iota
	ThingMessagesTopic
	ThingCommandsTopic
	GroupCommandsTopic
	ThingOTATopic
)

// Topic is a client topic or path parsed against the things/groups patterns.
type Topic struct {
	Type     TopicType
	ID       string
	Subtopic string
}

// TopicTypeOf returns the topic type matching prefix and suffix, or DefaultTopic if none.
func TopicTypeOf(prefix, suffix string) TopicType {
	switch {
	case prefix == TopicPrefixThings && suffix == TopicSuffixMessages:
		return ThingMessagesTopic
	case prefix == TopicPrefixThings && suffix == TopicSuffixCommands:
		return ThingCommandsTopic
	case prefix == TopicPrefixGroups && suffix == TopicSuffixCommands:
		return GroupCommandsTopic
	case prefix == TopicPrefixThings && suffix == TopicSuffixOTA:
		return ThingOTATopic
	default:
		return DefaultTopic
	}
}

// ParseTopic parses a slash-separated topic or path of the form
// "<things|groups>/<id>/<suffix>[/<subtopic>]" and normalizes its subtopic.
func ParseTopic(topic string) (Topic, error) {
	parts := strings.SplitN(topic, "/", 4)
	if len(parts) < 3 {
		return parseDefaultTopic(topic)
	}

	prefix, id, suffix := parts[0], parts[1], parts[2]

	topicType := TopicTypeOf(prefix, suffix)
	if topicType == DefaultTopic {
		return parseDefaultTopic(topic)
	}

	if id == "" {
		return Topic{}, ErrMalformedTopic
	}

	var subtopic string
	if len(parts) > 3 {
		var err error
		if subtopic, err = NormalizeSubtopic(parts[3]); err != nil {
			return Topic{}, err
		}
	}

	return Topic{Type: topicType, ID: id, Subtopic: subtopic}, nil
}

func parseDefaultTopic(topic string) (Topic, error) {
	subtopic, err := NormalizeSubtopic(topic)
	if err != nil {
		return Topic{}, err
	}
	return Topic{Type: DefaultTopic, Subtopic: subtopic}, nil
}

// NormalizeSubtopic decodes a client-supplied subtopic and converts it into
// the dot-separated form used in subjects, rejecting any element containing
// a NATS wildcard token (* or >) so a subtopic can't smuggle one in.
func NormalizeSubtopic(topic string) (string, error) {
	if topic == "" {
		return topic, nil
	}

	// URL decode if needed
	decoded, err := url.QueryUnescape(topic)
	if err != nil {
		return "", ErrMalformedSubtopic
	}

	// Replace slashes with dots
	normalized := strings.Replace(decoded, "/", ".", -1)

	// Split and filter empty elements
	elems := strings.Split(normalized, ".")
	filteredElems := []string{}

	for _, elem := range elems {
		if elem == "" {
			continue
		}

		if len(elem) > 1 && (strings.Contains(elem, "*") || strings.Contains(elem, ">")) {
			return "", ErrMalformedSubtopic
		}

		filteredElems = append(filteredElems, elem)
	}

	return strings.Join(filteredElems, "."), nil
}
