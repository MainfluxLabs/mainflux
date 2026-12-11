// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package http_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/filestore"
	httpapi "github.com/MainfluxLabs/mainflux/filestore/api/http"
	fsmocks "github.com/MainfluxLabs/mainflux/filestore/mocks"
	"github.com/MainfluxLabs/mainflux/filestore/store"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	token         = "tok"
	groupID       = "group-1"
	thingID       = "thing-1"
	thingKey      = "thingkey-1"
	fileName      = "fw.bin"
	fileContent   = "hello mainflux"
	largeFileName = "large.bin"
	largeFileSize = 64 << 10
	binariesClass = "binaries"
	binFormat     = "bin"
)

func newServer(t *testing.T) *httptest.Server {
	t.Helper()

	return newServerWithLimit(t, httpapi.MaxUploadSizeMB<<20)
}

func newServerWithLimit(t *testing.T, limit int64) *httptest.Server {
	t.Helper()

	return newServerWithStore(t, limit, store.NewLocal(t.TempDir()))
}

type urlErrStore struct {
	store.FileStore
}

func (s urlErrStore) Put(ctx context.Context, key string, r io.Reader) (string, int64, error) {
	checksum, size, err := s.FileStore.Put(ctx, key, r)
	if err != nil {
		err = &url.Error{Op: "Put", URL: key, Err: err}
	}

	return checksum, size, err
}

func newServerWithStore(t *testing.T, limit int64, fs store.FileStore) *httptest.Server {
	t.Helper()

	things := map[string]domain.Thing{
		thingKey: {ID: thingID, GroupID: groupID, Key: thingKey},
		thingID:  {ID: thingID, GroupID: groupID, Key: thingKey},
	}
	groups := map[string]domain.Group{
		token: {ID: groupID},
	}
	tc := mocks.NewThingsServiceClient(nil, things, groups)

	svc := filestore.New(tc, fsmocks.NewThingsRepository(), fsmocks.NewGroupsRepository(), fs, logger.NewMock())

	fi := filestore.FileInfo{Name: fileName, Class: binariesClass, Format: binFormat}
	require.Nil(t, svc.SaveGroupFile(context.Background(), strings.NewReader(fileContent), token, groupID, fi))
	// The server sets Content-Length itself for bodies that fit its write buffer.
	large := filestore.FileInfo{Name: largeFileName, Class: binariesClass, Format: binFormat}
	require.Nil(t, svc.SaveGroupFile(context.Background(), bytes.NewReader(make([]byte, largeFileSize)), token, groupID, large))

	h := httpapi.MakeHandler(mocktracer.New(), svc, mocks.NewAuthService("", nil, nil), logger.NewMock(), limit)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	return srv
}

func TestRangeRequest(t *testing.T) {
	srv := newServer(t)
	size := len(fileContent)
	largeContent := string(make([]byte, largeFileSize))

	cases := []struct {
		desc         string
		file         string
		rangeHeader  string
		status       int
		body         string
		contentRange string
	}{
		{
			desc:        "view file without range",
			file:        fileName,
			rangeHeader: "",
			status:      http.StatusOK,
			body:        fileContent,
		},
		{
			desc:   "view large file without range",
			file:   largeFileName,
			status: http.StatusOK,
			body:   largeContent,
		},
		{
			desc:         "view large file with open-ended range",
			file:         largeFileName,
			rangeHeader:  "bytes=1024-",
			status:       http.StatusPartialContent,
			body:         largeContent[1024:],
			contentRange: fmt.Sprintf("bytes 1024-%d/%d", largeFileSize-1, largeFileSize),
		},
		{
			desc:         "view file with bounded range",
			file:         fileName,
			rangeHeader:  "bytes=6-9",
			status:       http.StatusPartialContent,
			body:         "main",
			contentRange: fmt.Sprintf("bytes 6-9/%d", size),
		},
		{
			desc:         "view file with open-ended range",
			file:         fileName,
			rangeHeader:  "bytes=6-",
			status:       http.StatusPartialContent,
			body:         "mainflux",
			contentRange: fmt.Sprintf("bytes 6-13/%d", size),
		},
		{
			desc:         "view file with suffix range",
			file:         fileName,
			rangeHeader:  "bytes=-3",
			status:       http.StatusPartialContent,
			body:         "lux",
			contentRange: fmt.Sprintf("bytes 11-13/%d", size),
		},
		{
			desc:        "view file with multiple ranges",
			file:        fileName,
			rangeHeader: "bytes=0-1,4-5",
			status:      http.StatusOK,
			body:        fileContent,
		},
		{
			desc:        "view file with unsupported range unit",
			file:        fileName,
			rangeHeader: "items=0-1",
			status:      http.StatusOK,
			body:        fileContent,
		},
		{
			desc:        "view file with malformed range",
			file:        fileName,
			rangeHeader: "bytes=5-2",
			status:      http.StatusOK,
			body:        fileContent,
		},
		{
			desc:        "view file with range starting past file size",
			file:        fileName,
			rangeHeader: fmt.Sprintf("bytes=%d-", size),
			status:      http.StatusRequestedRangeNotSatisfiable,
		},
		{
			desc:        "view file with empty suffix range",
			file:        fileName,
			rangeHeader: "bytes=-0",
			status:      http.StatusRequestedRangeNotSatisfiable,
		},
	}

	for _, tc := range cases {
		req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/groupfiles/%s", srv.URL, tc.file), nil)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		req.Header.Set("Authorization", apiutil.ThingKeyPrefixInternal+thingKey)
		if tc.rangeHeader != "" {
			req.Header.Set("Range", tc.rangeHeader)
		}

		res, err := srv.Client().Do(req)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		require.Nil(t, err, fmt.Sprintf("%s: read failed: %s", tc.desc, err))

		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d", tc.desc, tc.status, res.StatusCode))
		if tc.status == http.StatusRequestedRangeNotSatisfiable {
			continue
		}

		assert.Equal(t, tc.body, string(body), fmt.Sprintf("%s: body mismatch", tc.desc))
		assert.Equal(t, "bytes", res.Header.Get("Accept-Ranges"), fmt.Sprintf("%s: Accept-Ranges mismatch", tc.desc))
		assert.Equal(t, tc.contentRange, res.Header.Get("Content-Range"), fmt.Sprintf("%s: Content-Range mismatch", tc.desc))
		assert.Equal(t, int64(len(tc.body)), res.ContentLength, fmt.Sprintf("%s: Content-Length mismatch", tc.desc))
		assert.Empty(t, res.TransferEncoding, fmt.Sprintf("%s: unexpected transfer encoding", tc.desc))
	}
}

func TestSaveFileFormats(t *testing.T) {
	srv := newServer(t)

	cases := []struct {
		desc    string
		name    string
		content []byte
		status  int
	}{
		{
			desc:    "upload bin firmware",
			name:    "app.bin",
			content: []byte{0x00, 0xff, 0x10, 0x20},
			status:  http.StatusCreated,
		},
		{
			desc:    "upload hex firmware",
			name:    "app.hex",
			content: []byte(":10010000214601360121470136007EFE09D2190140\n:00000001FF\n"),
			status:  http.StatusCreated,
		},
		{
			desc:    "upload hex with binary content",
			name:    "bad.hex",
			content: []byte{0x00, 0xff, 0x10, 0x20},
			status:  http.StatusUnsupportedMediaType,
		},
		{
			desc:    "upload zip archive",
			name:    "app.zip",
			content: zipArchive(t),
			status:  http.StatusCreated,
		},
		{
			desc:    "upload zip with non-zip content",
			name:    "bad.zip",
			content: []byte(fileContent),
			status:  http.StatusUnsupportedMediaType,
		},
		{
			desc:    "upload unsupported format",
			name:    "app.elf",
			content: []byte(fileContent),
			status:  http.StatusUnsupportedMediaType,
		},
	}

	for _, tc := range cases {
		body := &bytes.Buffer{}
		mw := multipart.NewWriter(body)
		fw, err := mw.CreateFormFile("file", tc.name)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		_, err = fw.Write(tc.content)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		require.Nil(t, mw.Close(), fmt.Sprintf("%s: closing multipart writer failed", tc.desc))

		req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/files", srv.URL), body)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		req.Header.Set("Authorization", apiutil.ThingKeyPrefixInternal+thingKey)
		req.Header.Set("Content-Type", mw.FormDataContentType())

		res, err := srv.Client().Do(req)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		res.Body.Close()

		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d", tc.desc, tc.status, res.StatusCode))
	}
}

func zipArchive(t *testing.T) []byte {
	t.Helper()

	buf := &bytes.Buffer{}
	zw := zip.NewWriter(buf)
	w, err := zw.Create("app.bin")
	require.Nil(t, err, fmt.Sprintf("creating zip entry failed: %s", err))
	_, err = w.Write([]byte(fileContent))
	require.Nil(t, err, fmt.Sprintf("writing zip entry failed: %s", err))
	require.Nil(t, zw.Close(), "closing zip writer failed")

	return buf.Bytes()
}

type filesList struct {
	FilesInfo []struct {
		Name     string         `json:"name"`
		Checksum string         `json:"checksum"`
		Size     int64          `json:"size"`
		Time     float64        `json:"time"`
		Metadata map[string]any `json:"metadata"`
	} `json:"files_info"`
}

func multipartBody(t *testing.T, name string, content []byte) ([]byte, string) {
	t.Helper()

	body := &bytes.Buffer{}
	mw := multipart.NewWriter(body)
	fw, err := mw.CreateFormFile("file", name)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	_, err = fw.Write(content)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	require.Nil(t, mw.Close(), "closing multipart writer failed")

	return body.Bytes(), mw.FormDataContentType()
}

func uploadURL(srv *httptest.Server, group bool) string {
	if group {
		return fmt.Sprintf("%s/groups/%s/files", srv.URL, groupID)
	}
	return fmt.Sprintf("%s/files", srv.URL)
}

func setUploadAuth(req *http.Request, group bool) {
	if group {
		req.Header.Set("Authorization", apiutil.BearerPrefix+token)
		return
	}
	req.Header.Set("Authorization", apiutil.ThingKeyPrefixInternal+thingKey)
}

func upload(t *testing.T, srv *httptest.Server, group, chunked bool, body []byte, contentType string) int {
	t.Helper()

	var reader io.Reader = bytes.NewReader(body)
	if chunked {
		// io.MultiReader hides the length from http.NewRequest, so the body is sent chunked.
		reader = io.MultiReader(reader)
	}

	req, err := http.NewRequest(http.MethodPost, uploadURL(srv, group), reader)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	setUploadAuth(req, group)
	req.Header.Set("Content-Type", contentType)
	require.Equal(t, !chunked, req.ContentLength > 0, "unexpected request content length")

	res, err := srv.Client().Do(req)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	res.Body.Close()

	return res.StatusCode
}

func get(t *testing.T, srv *httptest.Server, group bool, path string) (int, []byte) {
	t.Helper()

	url := fmt.Sprintf("%s/files%s", srv.URL, path)
	if group {
		url = fmt.Sprintf("%s/groups/%s/files%s", srv.URL, groupID, path)
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	setUploadAuth(req, group)

	res, err := srv.Client().Do(req)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return res.StatusCode, data
}

func TestSaveFileChunked(t *testing.T) {
	const limit = 64 << 10
	srv := newServerWithLimit(t, limit)

	content := make([]byte, 32<<10)
	for i := range content {
		content[i] = byte(i * 7)
	}
	sum := sha256.Sum256(content)
	checksum := hex.EncodeToString(sum[:])

	over := bytes.Repeat([]byte{0x01}, limit+8<<10)
	hexBody := bytes.Repeat([]byte{0x00, 0xff}, 1024)

	cases := []struct {
		desc    string
		group   bool
		name    string
		content []byte
		chunked bool
		status  int
		verify  bool
	}{
		{desc: "upload thing file with chunked body", name: "thing.bin", content: content, chunked: true, status: http.StatusCreated, verify: true},
		{desc: "upload group file with chunked body", group: true, name: "group.bin", content: content, chunked: true, status: http.StatusCreated, verify: true},
		{desc: "upload file with content length over limit", name: "big.bin", content: over, status: http.StatusBadRequest},
		{desc: "upload chunked file over limit", name: "chunked-big.bin", content: over, chunked: true, status: http.StatusBadRequest},
		{desc: "re-upload same name after oversized upload", name: "chunked-big.bin", content: content, chunked: true, status: http.StatusCreated},
		{desc: "upload chunked hex file with binary content", name: "bad.hex", content: hexBody, chunked: true, status: http.StatusUnsupportedMediaType},
	}

	for _, tc := range cases {
		body, contentType := multipartBody(t, tc.name, tc.content)

		status := upload(t, srv, tc.group, tc.chunked, body, contentType)
		assert.Equal(t, tc.status, status, fmt.Sprintf("%s: expected status %d got %d", tc.desc, tc.status, status))

		if !tc.verify {
			continue
		}

		code, data := get(t, srv, tc.group, "/"+tc.name)
		assert.Equal(t, http.StatusOK, code, fmt.Sprintf("%s: expected status %d got %d", tc.desc, http.StatusOK, code))
		assert.Equal(t, tc.content, data, fmt.Sprintf("%s: stored bytes differ from uploaded bytes", tc.desc))

		code, data = get(t, srv, tc.group, "?name="+tc.name)
		require.Equal(t, http.StatusOK, code, fmt.Sprintf("%s: list failed: %s", tc.desc, data))
		var list filesList
		require.Nil(t, json.Unmarshal(data, &list), fmt.Sprintf("%s: decoding list failed", tc.desc))
		require.Len(t, list.FilesInfo, 1, fmt.Sprintf("%s: expected one listed file", tc.desc))
		assert.Equal(t, checksum, list.FilesInfo[0].Checksum, fmt.Sprintf("%s: checksum mismatch", tc.desc))
		assert.Equal(t, int64(len(tc.content)), list.FilesInfo[0].Size, fmt.Sprintf("%s: size mismatch", tc.desc))
	}
}

type formPart struct {
	field    string
	fileName string
	content  []byte
}

func orderedMultipartBody(t *testing.T, parts []formPart) ([]byte, string) {
	t.Helper()

	body := &bytes.Buffer{}
	mw := multipart.NewWriter(body)
	for _, p := range parts {
		var w io.Writer
		var err error
		if p.fileName != "" {
			w, err = mw.CreateFormFile(p.field, p.fileName)
		} else {
			w, err = mw.CreateFormField(p.field)
		}
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		_, err = w.Write(p.content)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	}
	require.Nil(t, mw.Close(), "closing multipart writer failed")

	return body.Bytes(), mw.FormDataContentType()
}

func TestSaveFileFieldOrder(t *testing.T) {
	srv := newServer(t)

	content := []byte(fileContent)
	file := func(name string) formPart { return formPart{field: "file", fileName: name, content: content} }
	meta := formPart{field: "metadata", content: []byte(`{"k":"v"}`)}
	ts := formPart{field: "time", content: []byte("1700000000.5")}

	cases := []struct {
		desc   string
		name   string
		parts  []formPart
		status int
		listed bool
	}{
		{desc: "upload with metadata and time before file", name: "ordered.bin", parts: []formPart{meta, ts, file("ordered.bin")}, status: http.StatusCreated, listed: true},
		{desc: "upload with unknown field before file", name: "unknown.bin", parts: []formPart{{field: "extra", content: []byte("x")}, file("unknown.bin")}, status: http.StatusCreated},
		{desc: "upload with metadata after file", name: "late-meta.bin", parts: []formPart{file("late-meta.bin"), meta}, status: http.StatusBadRequest},
		{desc: "upload with time after file", name: "late-time.bin", parts: []formPart{file("late-time.bin"), ts}, status: http.StatusBadRequest},
		{desc: "re-upload same name after rejected field order", name: "late-meta.bin", parts: []formPart{meta, file("late-meta.bin")}, status: http.StatusCreated},
	}

	for _, tc := range cases {
		body, contentType := orderedMultipartBody(t, tc.parts)

		status := upload(t, srv, true, true, body, contentType)
		assert.Equal(t, tc.status, status, fmt.Sprintf("%s: expected status %d got %d", tc.desc, tc.status, status))

		if !tc.listed {
			continue
		}

		code, data := get(t, srv, true, "?name="+tc.name)
		require.Equal(t, http.StatusOK, code, fmt.Sprintf("%s: list failed: %s", tc.desc, data))
		var list filesList
		require.Nil(t, json.Unmarshal(data, &list), fmt.Sprintf("%s: decoding list failed", tc.desc))
		require.Len(t, list.FilesInfo, 1, fmt.Sprintf("%s: expected one listed file", tc.desc))
		assert.Equal(t, "v", list.FilesInfo[0].Metadata["k"], fmt.Sprintf("%s: metadata mismatch", tc.desc))
		assert.Equal(t, 1700000000.5, list.FilesInfo[0].Time, fmt.Sprintf("%s: time mismatch", tc.desc))
	}
}

func TestSaveFileStreaming(t *testing.T) {
	srv := newServer(t)

	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)

	content := bytes.Repeat([]byte{0x01, 0x02, 0x03, 0x04}, (33<<20)/4)
	body, contentType := multipartBody(t, "huge.bin", content)

	// The server removes its multipart temp files when the handler returns, so
	// the directory is watched while the upload is in flight.
	seen := make(chan int)
	stop := make(chan struct{})
	go func() {
		most := 0
		for {
			select {
			case <-stop:
				seen <- most
				return
			default:
				if entries, err := os.ReadDir(dir); err == nil && len(entries) > most {
					most = len(entries)
				}
				time.Sleep(time.Millisecond)
			}
		}
	}()

	status := upload(t, srv, false, true, body, contentType)
	close(stop)
	created := <-seen

	assert.Equal(t, http.StatusCreated, status, fmt.Sprintf("upload file larger than memory threshold without temp file: expected status %d got %d", http.StatusCreated, status))
	assert.Zero(t, created, "upload file larger than memory threshold without temp file: temp files were created")
}

func TestSaveFileWrappedReadError(t *testing.T) {
	const limit = 64 << 10
	srv := newServerWithStore(t, limit, urlErrStore{store.NewLocal(t.TempDir())})

	content := []byte(fileContent)
	over := bytes.Repeat([]byte{0x01}, limit+8<<10)
	meta := formPart{field: "metadata", content: []byte(`{"k":"v"}`)}
	ts := formPart{field: "time", content: []byte("1700000000.5")}

	cases := []struct {
		desc  string
		group bool
		parts []formPart
	}{
		{desc: "upload thing file over limit with wrapped store error", parts: []formPart{{field: "file", fileName: "wrap-big.bin", content: over}}},
		{desc: "upload group file over limit with wrapped store error", group: true, parts: []formPart{{field: "file", fileName: "wrap-big.bin", content: over}}},
		{desc: "upload thing file with metadata after file with wrapped store error", parts: []formPart{{field: "file", fileName: "wrap-meta.bin", content: content}, meta}},
		{desc: "upload group file with metadata after file with wrapped store error", group: true, parts: []formPart{{field: "file", fileName: "wrap-meta.bin", content: content}, meta}},
		{desc: "upload thing file with time after file with wrapped store error", parts: []formPart{{field: "file", fileName: "wrap-time.bin", content: content}, ts}},
		{desc: "upload group file with time after file with wrapped store error", group: true, parts: []formPart{{field: "file", fileName: "wrap-time.bin", content: content}, ts}},
	}

	for _, tc := range cases {
		body, contentType := orderedMultipartBody(t, tc.parts)

		status := upload(t, srv, tc.group, true, body, contentType)
		assert.Equal(t, http.StatusBadRequest, status, fmt.Sprintf("%s: expected status %d got %d", tc.desc, http.StatusBadRequest, status))
	}
}

func TestSaveFileMissingAndDuplicateFields(t *testing.T) {
	srv := newServer(t)

	content := []byte(fileContent)
	file := func(name string) formPart { return formPart{field: "file", fileName: name, content: content} }
	meta := func(v string) formPart { return formPart{field: "metadata", content: []byte(v)} }
	ts := func(v string) formPart { return formPart{field: "time", content: []byte(v)} }

	cases := []struct {
		desc     string
		group    bool
		name     string
		parts    []formPart
		status   int
		metadata map[string]any
		time     float64
	}{
		{desc: "upload thing file without file part", parts: []formPart{meta(`{"a":1}`)}, status: http.StatusBadRequest},
		{desc: "upload group file without file part", group: true, parts: []formPart{meta(`{"a":1}`)}, status: http.StatusBadRequest},
		{desc: "upload thing file with file part without filename", parts: []formPart{{field: "file", content: content}}, status: http.StatusBadRequest},
		{desc: "upload group file with file part without filename", group: true, parts: []formPart{{field: "file", content: content}}, status: http.StatusBadRequest},
		{desc: "upload thing file with repeated metadata and time", name: "dup-thing.bin", parts: []formPart{meta(`{"a":1}`), meta(`{"b":2}`), ts("1700000000.5"), ts("1800000000.5"), file("dup-thing.bin")}, status: http.StatusCreated, metadata: map[string]any{"a": float64(1)}, time: 1700000000.5},
		{desc: "upload group file with repeated metadata and time", group: true, name: "dup-group.bin", parts: []formPart{meta(`{"a":1}`), meta(`{"b":2}`), ts("1700000000.5"), ts("1800000000.5"), file("dup-group.bin")}, status: http.StatusCreated, metadata: map[string]any{"a": float64(1)}, time: 1700000000.5},
	}

	for _, tc := range cases {
		body, contentType := orderedMultipartBody(t, tc.parts)

		status := upload(t, srv, tc.group, true, body, contentType)
		assert.Equal(t, tc.status, status, fmt.Sprintf("%s: expected status %d got %d", tc.desc, tc.status, status))

		if tc.metadata == nil {
			continue
		}

		code, data := get(t, srv, tc.group, "?name="+tc.name)
		require.Equal(t, http.StatusOK, code, fmt.Sprintf("%s: list failed: %s", tc.desc, data))
		var list filesList
		require.Nil(t, json.Unmarshal(data, &list), fmt.Sprintf("%s: decoding list failed", tc.desc))
		require.Len(t, list.FilesInfo, 1, fmt.Sprintf("%s: expected one listed file", tc.desc))
		assert.Equal(t, tc.metadata, list.FilesInfo[0].Metadata, fmt.Sprintf("%s: metadata mismatch", tc.desc))
		assert.Equal(t, tc.time, list.FilesInfo[0].Time, fmt.Sprintf("%s: time mismatch", tc.desc))
	}
}
