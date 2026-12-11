// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package http

import (
	"bufio"
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/MainfluxLabs/mainflux"
	"github.com/MainfluxLabs/mainflux/filestore"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/authn"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/go-kit/kit/endpoint"
	kitot "github.com/go-kit/kit/tracing/opentracing"
	kithttp "github.com/go-kit/kit/transport/http"
	"github.com/go-zoo/bone"
	"github.com/opentracing/opentracing-go"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	maxMemory            = 32 << 20
	metadataKey          = "metadata"
	fileKey              = "file"
	nameKey              = "name"
	imagesClass          = "images"
	documentsClass       = "documents"
	bimClass             = "BIM"
	pointcloudsClass     = "pointclouds"
	binariesClass        = "binaries"
	archivesClass        = "archives"
	jpgFormat            = "jpg"  // JPG image
	jpegFormat           = "jpeg" // JPEG image
	svgFormat            = "svg"  // Scalable Vector Graphics
	pngFormat            = "png"  // Portable Network Graphics
	pdfFormat            = "pdf"  // Portable Document Format
	csvFormat            = "csv"  // Comma-separated values
	txtFormat            = "txt"  // Text
	docFormat            = "doc"  // Microsoft Word
	docxFormat           = "docx" // Microsoft Word
	xlsFormat            = "xls"  // Microsoft Excel
	xlsxFormat           = "xlsx" // Microsoft Excel
	pptFormat            = "ppt"  // Microsoft PowerPoint
	pptxFormat           = "pptx" // Microsoft PowerPoint
	odtFormat            = "odt"  // OpenDocument Text
	odfFormat            = "odf"  // OpenDocument Formula
	odpFormat            = "odp"  // OpenDocument Presentation
	odsFormat            = "ods"  // OpenDocument Spreadsheet
	xpsFormat            = "xps"  // XML Paper Specification
	ifcFormat            = "ifc"  // Building Information Modeling
	e57Format            = "e57"  // Point Clouds
	binFormat            = "bin"  // Binary
	hexFormat            = "hex"  // Intel HEX
	zipFormat            = "zip"  // ZIP archive
	limitKey             = "limit"
	formatKey            = "format"
	offsetKey            = "offset"
	classKey             = "class"
	orderKey             = "order"
	timeKey              = "time"
	directionKey         = "dir"
	idKey                = "id"
	defDirection         = "desc"
	defOrder             = "time"
	defOffset            = 0
	defLimit             = 10
	maxFileNameLen       = 255
	textPrefix           = "text/"
	imagePrefix          = "image/"
	applicationPrefix    = "application/"
	applicationPDFPrefix = "application/pdf"
	applicationZIP       = "application/zip"
	rangeHeader          = "Range"
	contentTypeHeader    = "Content-Type"
	MaxUploadSizeMB      = 1024
)

func MakeHandler(tracer opentracing.Tracer, svc filestore.Service, ac domain.AuthClient, logger logger.Logger, maxUploadBytes int64) http.Handler {
	opts := []kithttp.ServerOption{
		kithttp.ServerErrorEncoder(apiutil.LoggingErrorEncoder(logger, encodeError)),
		kithttp.ServerBefore(authn.HTTPTokenToContext),
	}

	r := bone.New()

	withIdentity := authn.IdentityMiddleware(ac, logger)

	r.Post("/files", kithttp.NewServer(
		kitot.TraceServer(tracer, "save_file")(saveFileEndpoint(svc)),
		decodeSaveFile(maxUploadBytes),
		encodeResponse,
		opts...,
	))
	r.Put("/files/:name", kithttp.NewServer(
		kitot.TraceServer(tracer, "update_file")(updateFileEndpoint(svc)),
		decodeUpdateFile,
		encodeResponse,
		opts...,
	))
	r.Get("/files", kithttp.NewServer(
		kitot.TraceServer(tracer, "list_files")(listFilesEndpoint(svc)),
		decodeListFiles,
		encodeResponse,
		opts...,
	))
	r.Get("/files/:name", kithttp.NewServer(
		kitot.TraceServer(tracer, "view_file")(viewFileEndpoint(svc)),
		decodeFile,
		encodeViewFileResponse(logger),
		opts...,
	))
	r.Delete("/files/:name", kithttp.NewServer(
		kitot.TraceServer(tracer, "remove_file")(removeFileEndpoint(svc)),
		decodeFile,
		encodeResponse,
		opts...,
	))
	r.Post("/groups/:id/files", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "save_group_file"),
			withIdentity,
		)(saveGroupFileEndpoint(svc)),
		decodeSaveGroupFile(maxUploadBytes),
		encodeResponse,
		opts...,
	))
	r.Put("/groups/:id/files/:name", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "update_group_file"),
			withIdentity,
		)(updateGroupFileEndpoint(svc)),
		decodeUpdateGroupFile,
		encodeResponse,
		opts...,
	))
	r.Get("/groups/:id/files", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "list_group_files"),
			withIdentity,
		)(listGroupFilesEndpoint(svc)),
		decodeListGroupFiles,
		encodeResponse,
		opts...,
	))
	r.Get("/groups/:id/files/:name", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "view_group_file"),
			withIdentity,
		)(viewGroupFileEndpoint(svc)),
		decodeGroupFile,
		encodeViewFileResponse(logger),
		opts...,
	))
	r.Get("/groupfiles/:name", kithttp.NewServer(
		kitot.TraceServer(tracer, "view_group_file_by_thing")(viewGroupFileByKeyEndpoint(svc)),
		decodeGroupFileByKey,
		encodeViewFileResponse(logger),
		opts...,
	))
	r.Delete("/groups/:id/files/:name", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "remove_group_file"),
			withIdentity,
		)(removeGroupFileEndpoint(svc)),
		decodeGroupFile,
		encodeResponse,
		opts...,
	))

	r.GetFunc("/health", mainflux.Health("filestore"))
	r.Handle("/metrics", promhttp.Handler())

	return r
}

func decodeSaveFile(limit int64) kithttp.DecodeRequestFunc {
	return func(_ context.Context, r *http.Request) (any, error) {
		if !strings.Contains(r.Header.Get(contentTypeHeader), apiutil.ContentTypeMultipart) {
			return nil, apiutil.ErrUnsupportedContentType
		}

		if r.ContentLength > limit {
			return nil, apiutil.ErrLimitSize
		}
		r.Body = http.MaxBytesReader(nil, r.Body, limit)

		fip, err := getFileInfoParams(r)
		if err != nil {
			return nil, err
		}

		req := saveFileReq{
			key:      apiutil.ExtractThingKey(r),
			fileInfo: fip.fileInfo,
			file:     fip.file,
		}

		return req, nil
	}
}

func decodeUpdateFile(_ context.Context, r *http.Request) (any, error) {
	if !strings.Contains(r.Header.Get(contentTypeHeader), apiutil.ContentTypeJSON) {
		return nil, apiutil.ErrUnsupportedContentType
	}

	name := bone.GetValue(r, nameKey)

	class, format, err := parseFileName(name)
	if err != nil {
		return nil, err
	}

	req := updateFileReq{
		key: apiutil.ExtractThingKey(r),
		fileInfo: filestore.FileInfo{
			Name:   name,
			Format: format,
			Class:  class,
		},
	}

	if err := json.NewDecoder(r.Body).Decode(&req.fileInfo); err != nil {
		return nil, errors.Wrap(dbutil.ErrMalformedEntity, err)
	}

	return req, nil
}

func decodeListFiles(_ context.Context, r *http.Request) (any, error) {
	lfp, err := getListFilesParams(r)
	if err != nil {
		return nil, err
	}

	req := listFilesReq{
		key: apiutil.ExtractThingKey(r),
		info: info{
			name:   lfp.name,
			format: lfp.format,
			class:  lfp.class,
		},
		pageMetadata: lfp.pageMetadata,
	}

	return req, nil
}

func decodeFile(_ context.Context, r *http.Request) (any, error) {
	name := bone.GetValue(r, nameKey)

	class, format, err := parseFileName(name)
	if err != nil {
		return nil, err
	}

	byteRange, err := parseByteRange(r.Header.Get(rangeHeader))
	if err != nil {
		return nil, err
	}

	req := fileReq{
		key:       apiutil.ExtractThingKey(r),
		byteRange: byteRange,
		info: info{
			name:   name,
			format: format,
			class:  class,
		},
	}

	return req, nil
}

func decodeSaveGroupFile(limit int64) kithttp.DecodeRequestFunc {
	return func(_ context.Context, r *http.Request) (any, error) {
		if !strings.Contains(r.Header.Get(contentTypeHeader), apiutil.ContentTypeMultipart) {
			return nil, apiutil.ErrUnsupportedContentType
		}

		if r.ContentLength > limit {
			return nil, apiutil.ErrLimitSize
		}
		r.Body = http.MaxBytesReader(nil, r.Body, limit)

		fip, err := getFileInfoParams(r)
		if err != nil {
			return nil, err
		}

		req := saveGroupFileReq{
			token:    apiutil.ExtractBearerToken(r),
			groupID:  bone.GetValue(r, idKey),
			fileInfo: fip.fileInfo,
			file:     fip.file,
		}

		return req, nil
	}
}

func decodeUpdateGroupFile(_ context.Context, r *http.Request) (any, error) {
	if !strings.Contains(r.Header.Get(contentTypeHeader), apiutil.ContentTypeJSON) {
		return nil, apiutil.ErrUnsupportedContentType
	}

	name := bone.GetValue(r, nameKey)

	class, format, err := parseFileName(name)
	if err != nil {
		return nil, err
	}

	req := updateGroupFileReq{
		token:   apiutil.ExtractBearerToken(r),
		groupID: bone.GetValue(r, idKey),
		fileInfo: filestore.FileInfo{
			Name:   name,
			Format: format,
			Class:  class,
		},
	}

	if err := json.NewDecoder(r.Body).Decode(&req.fileInfo); err != nil {
		return nil, errors.Wrap(dbutil.ErrMalformedEntity, err)
	}

	return req, nil
}

func decodeListGroupFiles(_ context.Context, r *http.Request) (any, error) {
	lfp, err := getListFilesParams(r)
	if err != nil {
		return nil, err
	}

	req := listGroupFilesReq{
		token:   apiutil.ExtractBearerToken(r),
		groupID: bone.GetValue(r, idKey),
		info: info{
			name:   lfp.name,
			format: lfp.format,
			class:  lfp.class,
		},
		pageMetadata: lfp.pageMetadata,
	}

	return req, nil
}

func decodeGroupFile(_ context.Context, r *http.Request) (any, error) {
	name := bone.GetValue(r, nameKey)

	class, format, err := parseFileName(name)
	if err != nil {
		return nil, err
	}

	byteRange, err := parseByteRange(r.Header.Get(rangeHeader))
	if err != nil {
		return nil, err
	}

	req := groupFileReq{
		token:     apiutil.ExtractBearerToken(r),
		groupID:   bone.GetValue(r, idKey),
		byteRange: byteRange,
		info: info{
			name:   name,
			format: format,
			class:  class,
		},
	}

	return req, nil
}

func decodeGroupFileByKey(_ context.Context, r *http.Request) (any, error) {
	name := bone.GetValue(r, nameKey)

	class, format, err := parseFileName(name)
	if err != nil {
		return nil, err
	}

	byteRange, err := parseByteRange(r.Header.Get(rangeHeader))
	if err != nil {
		return nil, err
	}

	req := groupFileByKeyReq{
		key:       apiutil.ExtractThingKey(r),
		byteRange: byteRange,
		info: info{
			name:   name,
			format: format,
			class:  class,
		},
	}

	return req, nil
}

func encodeResponse(_ context.Context, w http.ResponseWriter, response any) error {
	w.Header().Set(contentTypeHeader, apiutil.ContentTypeJSON)

	if ar, ok := response.(apiutil.Response); ok {
		for k, v := range ar.Headers() {
			w.Header().Set(k, v)
		}

		w.WriteHeader(ar.Code())

		if ar.Empty() {
			return nil
		}
	}

	return json.NewEncoder(w).Encode(response)
}

func encodeViewFileResponse(logger logger.Logger) kithttp.EncodeResponseFunc {
	return func(_ context.Context, w http.ResponseWriter, response any) error {
		w.Header().Set(contentTypeHeader, apiutil.ContentTypeOctetStream)

		fr, ok := response.(streamFileRes)
		if !ok {
			return fmt.Errorf("unsupported view response type: %T", response)
		}

		for k, v := range fr.Headers() {
			w.Header().Set(k, v)
		}
		w.WriteHeader(fr.Code())
		defer fr.file.Close()

		if _, err := io.Copy(w, fr.file); err != nil {
			// The 200 status and headers are already on the wire, so the
			// response cannot be switched to an error code. Log the failure
			// (e.g. a checksum mismatch surfaced by the store at EOF) and
			// abort the connection so the client observes a truncated
			// transfer rather than a clean, falsely-successful download.
			logger.Error(fmt.Sprintf("streaming file %q failed mid-transfer: %s", fr.name, err))
			panic(http.ErrAbortHandler)
		}

		return nil
	}
}

func encodeError(_ context.Context, err error, w http.ResponseWriter) {
	switch {
	case errors.Contains(err, filestore.ErrRangeNotSatisfiable):
		w.Header().Set(contentTypeHeader, apiutil.ContentTypeJSON)
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
	default:
		apiutil.EncodeError(err, w)
	}

	apiutil.WriteErrorResponse(err, w)
}

// parseByteRange parses a single-range Range header (RFC 9110). Headers it does
// not support, such as multiple ranges, are ignored so the whole file is sent.
func parseByteRange(header string) (*filestore.ByteRange, error) {
	spec, ok := strings.CutPrefix(header, "bytes=")
	if !ok || strings.Contains(spec, ",") {
		return nil, nil
	}

	first, last, ok := strings.Cut(strings.TrimSpace(spec), "-")
	if !ok {
		return nil, nil
	}

	if first == "" {
		n, err := strconv.ParseInt(last, 10, 64)
		switch {
		case err != nil:
			return nil, nil
		case n <= 0:
			return nil, filestore.ErrRangeNotSatisfiable
		}
		return &filestore.ByteRange{Start: -n, End: -1}, nil
	}

	start, err := strconv.ParseInt(first, 10, 64)
	if err != nil || start < 0 {
		return nil, nil
	}

	if last == "" {
		return &filestore.ByteRange{Start: start, End: -1}, nil
	}

	end, err := strconv.ParseInt(last, 10, 64)
	if err != nil || end < start {
		return nil, nil
	}

	return &filestore.ByteRange{Start: start, End: end}, nil
}

// mapUploadErr converts an http.MaxBytesReader overflow into ErrLimitSize.
// MaxBytesReader fires when a chunked or otherwise unknown-length body exceeds
// the upload limit and so slips past the early Content-Length check; without
// this mapping the *http.MaxBytesError falls through EncodeError to a 500
// instead of a client-side size error.
func mapUploadErr(err error) error {
	var maxErr *http.MaxBytesError
	if stderrors.As(err, &maxErr) {
		return apiutil.ErrLimitSize
	}
	return err
}

// uploadFile streams the file part of a multipart upload. Parts that follow the
// file part are drained when the file ends, and a late metadata or time part
// fails the read so the service rolls the upload back. The first failure is
// kept so the endpoint can report it whatever the store wrapped it into.
type uploadFile struct {
	reader *bufio.Reader
	mr     *multipart.Reader
	err    error
}

func (u *uploadFile) Read(p []byte) (int, error) {
	if u.err != nil {
		return 0, u.err
	}

	n, err := u.reader.Read(p)
	if err == io.EOF {
		err = u.drain()
		if err == nil {
			return n, io.EOF
		}
	}

	if err != nil {
		err = mapUploadErr(err)
		u.err = err
	}

	return n, err
}

func (u *uploadFile) Close() error {
	return nil
}

func (u *uploadFile) drain() error {
	for {
		part, err := u.mr.NextPart()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}

		switch part.FormName() {
		case metadataKey, timeKey:
			return errors.Wrap(dbutil.ErrMalformedEntity, fmt.Errorf("%s must precede %s", part.FormName(), fileKey))
		}
	}
}

func getFileInfoParams(r *http.Request) (fileInfoParams, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return fileInfoParams{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
	}

	var metadata map[string]any
	timeStamp := float64(time.Now().UnixNano()) / float64(1e9)
	var hasMetadata, hasTime bool

	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			return fileInfoParams{}, errors.Wrap(dbutil.ErrMalformedEntity, http.ErrMissingFile)
		}
		if err != nil {
			return fileInfoParams{}, mapUploadErr(err)
		}

		switch name := part.FormName(); {
		case name == metadataKey && !hasMetadata:
			hasMetadata = true
			data, err := io.ReadAll(io.LimitReader(part, maxMemory))
			if err != nil {
				return fileInfoParams{}, mapUploadErr(err)
			}
			if len(data) > 0 {
				if err := json.Unmarshal(data, &metadata); err != nil {
					return fileInfoParams{}, err
				}
			}
		case name == timeKey && !hasTime:
			hasTime = true
			data, err := io.ReadAll(io.LimitReader(part, maxMemory))
			if err != nil {
				return fileInfoParams{}, mapUploadErr(err)
			}
			if len(data) > 0 {
				if timeStamp, err = strconv.ParseFloat(string(data), 64); err != nil {
					return fileInfoParams{}, err
				}
			}
		case name == fileKey && part.FileName() != "":
			fileName := part.FileName()
			class, format, err := parseFileName(fileName)
			if err != nil {
				return fileInfoParams{}, err
			}

			br := bufio.NewReaderSize(part, 512)
			buf, err := br.Peek(512)
			if err != nil && err != io.EOF {
				return fileInfoParams{}, mapUploadErr(err)
			}

			if err := verifyMagicBytes(buf, class, format); err != nil {
				return fileInfoParams{}, err
			}

			return fileInfoParams{
				fileInfo: filestore.FileInfo{
					Name:     fileName,
					Format:   format,
					Class:    class,
					Time:     timeStamp,
					Metadata: metadata,
				},
				file: &uploadFile{reader: br, mr: mr},
			}, nil
		}
	}
}

func getListFilesParams(r *http.Request) (listFilesParams, error) {
	l, err := apiutil.ReadUintQuery(r, limitKey, defLimit)
	if err != nil {
		return listFilesParams{}, apiutil.ErrInvalidQueryParams
	}

	o, err := apiutil.ReadUintQuery(r, offsetKey, defOffset)
	if err != nil {
		return listFilesParams{}, apiutil.ErrInvalidQueryParams
	}

	or, err := apiutil.ReadStringQuery(r, orderKey, defOrder)
	if err != nil {
		return listFilesParams{}, apiutil.ErrInvalidQueryParams
	}

	d, err := apiutil.ReadStringQuery(r, directionKey, defDirection)
	if err != nil {
		return listFilesParams{}, apiutil.ErrInvalidQueryParams
	}

	n, err := apiutil.ReadStringQuery(r, nameKey, "")
	if err != nil {
		return listFilesParams{}, apiutil.ErrInvalidQueryParams
	}

	f, err := apiutil.ReadStringQuery(r, formatKey, "")
	if err != nil {
		return listFilesParams{}, apiutil.ErrInvalidQueryParams
	}

	c, err := apiutil.ReadStringQuery(r, classKey, "")
	if err != nil {
		return listFilesParams{}, apiutil.ErrInvalidQueryParams
	}

	m, err := apiutil.ReadMetadataQuery(r, apiutil.MetadataKey, nil)
	if err != nil {
		return listFilesParams{}, err
	}

	res := listFilesParams{
		info: info{
			name:   n,
			format: f,
			class:  c,
		},
		pageMetadata: filestore.PageMetadata{
			Limit:    l,
			Offset:   o,
			Order:    or,
			Dir:      d,
			Metadata: m,
		},
	}

	return res, nil
}

// verifyMagicBytes sniffs the first 512 bytes of f and ensures the detected
// MIME type is plausible for the declared class/format. Binaries (except Intel
// HEX), point clouds and BIM files get no magic-byte enforcement (arbitrary payloads).
func verifyMagicBytes(buf []byte, class, format string) error {
	if len(buf) == 0 {
		return nil
	}

	mime := http.DetectContentType(buf)
	if !mimeMatches(class, format, mime) {
		return apiutil.ErrUnsupportedContentType
	}
	return nil
}

func mimeMatches(class, format, mime string) bool {
	switch class {
	case binariesClass:
		// Intel HEX encodes a binary image as text; other binaries are arbitrary payloads.
		if format == hexFormat {
			return strings.HasPrefix(mime, textPrefix)
		}
		return true
	case archivesClass:
		return mime == applicationZIP
	case pointcloudsClass, bimClass:
		return true
	case imagesClass:
		// SVG is an XML document, not a binary image format, so
		// http.DetectContentType never reports image/* for it: an XML prolog
		// sniffs as text/xml and a bare <svg> root as text/plain.
		if format == svgFormat {
			return strings.HasPrefix(mime, textPrefix) || strings.HasPrefix(mime, imagePrefix)
		}
		return strings.HasPrefix(mime, imagePrefix)
	case documentsClass:
		switch format {
		case pdfFormat:
			return strings.HasPrefix(mime, applicationPDFPrefix)
		case csvFormat, txtFormat:
			return strings.HasPrefix(mime, textPrefix)
		}
		return strings.HasPrefix(mime, applicationPrefix) || strings.HasPrefix(mime, textPrefix)
	}
	return true
}

// ParseFileName returns file class and format based on file name.
// Rejects names with path separators, traversal sequences, control
// characters, invalid UTF-8, or lengths beyond maxFileNameLen so that
// downstream URL building, header emission, and DB writes are safe.
func parseFileName(name string) (string, string, error) {
	if name == "" || len(name) > maxFileNameLen {
		return "", "", apiutil.ErrInvalidQueryParams
	}
	if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") || strings.HasPrefix(name, ".") {
		return "", "", apiutil.ErrInvalidQueryParams
	}
	if !utf8.ValidString(name) {
		return "", "", apiutil.ErrInvalidQueryParams
	}

	if strings.ContainsFunc(name, unicode.IsControl) {
		return "", "", apiutil.ErrInvalidQueryParams
	}

	lastDotIndex := strings.LastIndex(name, ".")
	if lastDotIndex == -1 || lastDotIndex == len(name)-1 {
		return "", "", apiutil.ErrInvalidQueryParams
	}

	format := name[lastDotIndex+1:]

	var class string
	switch format {
	case jpgFormat, pngFormat, svgFormat, jpegFormat:
		class = imagesClass
	case pdfFormat, csvFormat, txtFormat, docFormat,
		docxFormat, odtFormat, odfFormat, odpFormat,
		odsFormat, xlsFormat, xlsxFormat, pptFormat,
		pptxFormat, xpsFormat:
		class = documentsClass
	case ifcFormat:
		class = bimClass
	case e57Format:
		class = pointcloudsClass
	case binFormat, hexFormat:
		class = binariesClass
	case zipFormat:
		class = archivesClass
	default:
		return "", "", apiutil.ErrUnsupportedContentType
	}
	return class, format, nil
}
