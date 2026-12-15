// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	mfxsdk "github.com/MainfluxLabs/mainflux/pkg/sdk/go"
	"github.com/fatih/color"
	prettyjson "github.com/hokaccha/go-prettyjson"
)

var (
	// Limit query parameter
	Limit uint = 10
	// Offset query parameter
	Offset uint = 0
	// Name query parameter
	Name string = ""
	// Email query parameter
	Email string = ""
	// Metadata query parameter
	Metadata string = ""
	// Format query parameter
	Format string = ""
	// Subtopic query parameter
	Subtopic string = ""
	// RawOutput raw output mode
	RawOutput bool = false
	// HTTPAdapterURL HTTP adapter base URL
	HTTPAdapterURL string = ""
	// TLSVerification TLS certificate verification mode
	TLSVerification bool = false
	// ThingID query parameter
	ThingID string = ""
	// Protocol query parameter
	Protocol string = ""
	// From timestamp query parameter (milliseconds)
	From int64 = 0
	// To timestamp query parameter (milliseconds)
	To int64 = 0
	// Dir sort direction query parameter (asc/desc)
	Dir string = ""
	// KeyVal JSON payload key-value pairs in the key:value, key or :value form, where the first colon separates the key from the value
	KeyVal []string
	// AggInterval aggregation interval (microsecond, millisecond, second, minute, hour, day, week, month, year)
	AggInterval string = ""
	// AggValue aggregation value
	AggValue uint = 1
	// AggType aggregation type (min, max, avg, count)
	AggType string = ""
	// AggField aggregation fields (comma-separated)
	AggField string = ""
	// SenMLName SenML name filter
	SenMLName string = ""
	// SenMLValue SenML numeric value filter
	SenMLValue float64 = 0
	// Comparator comparison operator (SenML: eq, lt, le, gt, ge; JSON: eq, starts_with, contains)
	Comparator string = ""
	// BoolValue SenML boolean value filter
	BoolValue bool = false
	// StringValue SenML string value filter
	StringValue string = ""
	// DataValue SenML data value filter
	DataValue string = ""
	// ConvertFormat export format (json/csv)
	ConvertFormat string = "json"
	// TimeFormat export time format
	TimeFormat string = ""
	// Area area filter points written as lat,lon pairs
	Area AreaFlag
)

// AreaFlag is a repeatable area point flag written as a lat,lon pair.
type AreaFlag struct {
	Value domain.Area
}

func (f *AreaFlag) Set(s string) error {
	point, err := domain.ParsePoint(s)
	if err != nil {
		return err
	}

	f.Value = append(f.Value, point)
	return nil
}

func (f *AreaFlag) String() string {
	points := make([]string, 0, len(f.Value))
	for _, point := range f.Value {
		points = append(points, point.String())
	}

	return strings.Join(points, " ")
}

func (f *AreaFlag) Type() string {
	return "lat,lon"
}

func logJSON(iList ...any) {
	for _, i := range iList {
		m, err := json.Marshal(i)
		if err != nil {
			logError(err)
			return
		}

		pj, err := prettyjson.Format(m)
		if err != nil {
			logError(err)
			return
		}

		fmt.Printf("\n%s\n\n", string(pj))
	}
}

func logUsage(u string) {
	fmt.Printf(color.YellowString("\nusage: %s\n\n"), u)
}

func logError(err error) {
	boldRed := color.New(color.FgRed, color.Bold)
	boldRed.Print("\nerror: ")

	fmt.Printf("%s\n\n", color.RedString(err.Error()))
}

func logOK() {
	fmt.Printf("\n%s\n\n", color.BlueString("ok"))
}

func logCreated(e string) {
	if RawOutput {
		fmt.Println(e)
	} else {
		fmt.Printf(color.BlueString("\ncreated: %s\n\n"), e)
	}
}

func convertMetadata(m string) (map[string]any, error) {
	var metadata map[string]any
	if m == "" {
		return nil, nil
	}
	if err := json.Unmarshal([]byte(m), &metadata); err != nil {
		return nil, err
	}
	return metadata, nil
}

func buildJSONPageMetadata() mfxsdk.JSONPageMetadata {
	var aggFields []string
	if AggField != "" {
		aggFields = strings.Split(AggField, ",")
	}

	var keyValues []domain.KeyValue
	for _, entry := range KeyVal {
		key, value, _ := strings.Cut(entry, domain.KeyValueSeparator)
		keyValues = append(keyValues, domain.KeyValue{Key: key, Value: value})
	}

	return mfxsdk.JSONPageMetadata{
		Offset:      uint64(Offset),
		Limit:       uint64(Limit),
		Subtopic:    Subtopic,
		ThingID:     ThingID,
		Protocol:    Protocol,
		From:        From,
		To:          To,
		KeyValues:   keyValues,
		Comparator:  Comparator,
		AggInterval: AggInterval,
		AggValue:    uint64(AggValue),
		AggType:     AggType,
		AggFields:   aggFields,
		Dir:         Dir,
		Area:        Area.Value,
	}
}

func buildSenMLPageMetadata() mfxsdk.SenMLPageMetadata {
	var aggFields []string
	if AggField != "" {
		aggFields = strings.Split(AggField, ",")
	}

	return mfxsdk.SenMLPageMetadata{
		Offset:      uint64(Offset),
		Limit:       uint64(Limit),
		Subtopic:    Subtopic,
		ThingID:     ThingID,
		Protocol:    Protocol,
		Name:        SenMLName,
		Value:       SenMLValue,
		Comparator:  Comparator,
		BoolValue:   BoolValue,
		StringValue: StringValue,
		DataValue:   DataValue,
		From:        From,
		To:          To,
		AggInterval: AggInterval,
		AggValue:    uint64(AggValue),
		AggType:     AggType,
		AggFields:   aggFields,
		Dir:         Dir,
		Area:        Area.Value,
	}
}
