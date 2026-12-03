// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	mathrand "math/rand"
	"mime/multipart"
	"net/http"
	"path"
	"strings"

	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
)

// benchFile holds the name and the content builder of a small file that a device uploads.
type benchFile struct {
	name    string
	content func() []byte
}

// The file store verifies the leading bytes of each file against its extension.
var benchFiles = []benchFile{
	{name: "readings.csv", content: benchCSV},
	{name: "device.log.txt", content: func() []byte {
		return []byte("boot ok\nsensor calibration ok\nuplink connected\n")
	}},
	{name: "report.pdf", content: func() []byte {
		return []byte("%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\n" +
			"trailer << /Root 1 0 R >>\n%%EOF\n")
	}},
	{name: "snapshot.png", content: benchPNG},
	{name: "icon.svg", content: func() []byte {
		return []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16">` +
			`<circle cx="8" cy="8" r="6" fill="#2a9d8f"/></svg>`)
	}},
	{name: "firmware.bin", content: func() []byte {
		b := make([]byte, 256)
		_, _ = rand.Read(b)
		return b
	}},
	// An Intel HEX data record of four bytes followed by the end-of-file record.
	{name: "firmware.hex", content: func() []byte {
		return []byte(":0400000001020304F2\n:00000001FF\n")
	}},
	{name: "logs.zip", content: benchZIP},
	{name: "building.ifc", content: func() []byte {
		return []byte("ISO-10303-21;\nHEADER;\nFILE_SCHEMA(('IFC4'));\nENDSEC;\nDATA;\nENDSEC;\n" +
			"END-ISO-10303-21;\n")
	}},
	{name: "scan.e57", content: func() []byte {
		return append([]byte("ASTM-E57"), make([]byte, 40)...)
	}},
}

// benchUploadFiles uploads the files of each publisher and returns the number of uploaded files.
func benchUploadFiles(publishers []benchPublisher) (int, error) {
	if benchFilesPerThing == 0 {
		return 0, nil
	}

	_, host, secure := benchAdapterURL()
	scheme := "http"
	if secure {
		scheme = "https"
	}
	filesURL := scheme + "://" + host + "/files"

	uploaded := 0
	for _, p := range publishers {
		client := benchClient(p)
		formats := mathrand.Perm(len(benchFiles))
		for k := 0; k < benchFilesPerThing; k++ {
			f := benchFiles[formats[k%len(benchFiles)]]
			name := benchFileName(f.name, k/len(benchFiles))
			if err := benchUploadFile(client, filesURL, p, name, f.content()); err != nil {
				return uploaded, fmt.Errorf("upload %s: %w", name, err)
			}
			uploaded++
		}
		client.CloseIdleConnections()
	}

	return uploaded, nil
}

// benchFileName returns the file name with the round number before its extension from the second
// round on, because a thing holds one file per name.
func benchFileName(name string, round int) string {
	if round == 0 {
		return name
	}
	ext := path.Ext(name)
	return fmt.Sprintf("%s-%d%s", strings.TrimSuffix(name, ext), round+1, ext)
}

// benchUploadFile uploads the file as a multipart form.
func benchUploadFile(client *http.Client, filesURL string, p benchPublisher, name string,
	content []byte) error {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		return err
	}
	if _, err := part.Write(content); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodPost, filesURL, &body)
	if err != nil {
		return err
	}
	// The file store identifies the thing by its internal key only.
	req.Header.Set("Authorization", apiutil.ThingKeyPrefixInternal+p.thingKey)
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %s", resp.Status)
	}

	return nil
}

func benchCSV() []byte {
	return []byte("time,temperature,humidity\n" +
		"2026-01-01T00:00:00Z,21.4,48\n" +
		"2026-01-01T00:10:00Z,21.7,47\n" +
		"2026-01-01T00:20:00Z,22.1,46\n")
}

func benchPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for x := 0; x < 16; x++ {
		for y := 0; y < 16; y++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 16), G: uint8(y * 16), B: 160, A: 255})
		}
	}

	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func benchZIP() []byte {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	if f, err := w.Create("readings.csv"); err == nil {
		_, _ = f.Write(benchCSV())
	}
	_ = w.Close()
	return b.Bytes()
}
