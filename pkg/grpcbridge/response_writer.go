package grpcbridge

import (
	"bytes"
	"net/http"
)

type responseWriter struct {
	header      http.Header
	sent        http.Header
	body        bytes.Buffer
	statusCode  int
	wroteHeader bool
}

func newResponseWriter() *responseWriter {
	return &responseWriter{
		header: make(http.Header),
	}
}

func (w *responseWriter) Header() http.Header {
	return w.header
}

func (w *responseWriter) WriteHeader(statusCode int) {
	if w.wroteHeader {
		return
	}

	w.wroteHeader = true
	w.statusCode = statusCode
	w.sent = w.header.Clone()
}

func (w *responseWriter) Write(data []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}

	return w.body.Write(data)
}

func (w *responseWriter) result() (int, http.Header) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}

	return w.statusCode, w.sent
}
