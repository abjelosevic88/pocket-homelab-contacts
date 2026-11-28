package server

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-contacts/internal/vcard"
)

// Smart contact capture: parse free-form text (email signatures, WhatsApp messages,
// business cards) and optional local Tesseract OCR on uploaded business-card images.

func (s *Server) handleParseText(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(in.Text) == "" {
		writeErr(w, http.StatusBadRequest, "paste some text first")
		return
	}
	st, _ := s.store.GetSettings(r.Context(), me(r))
	ct := vcard.ParseFreeText(in.Text, st.PhoneRegion)
	writeJSON(w, http.StatusOK, map[string]any{"card": cardJSON(ct)})
}

func (s *Server) handleScanCard(w http.ResponseWriter, r *http.Request) {
	tess, err := exec.LookPath("tesseract")
	if err != nil {
		writeErr(w, http.StatusNotImplemented, "OCR is not installed on this server (install tesseract-ocr, or paste the card text instead)")
		return
	}
	var img []byte
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/") {
		if err := r.ParseMultipartForm(12 << 20); err != nil {
			writeErr(w, http.StatusBadRequest, "image is too large (12 MB max)")
			return
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			writeErr(w, http.StatusBadRequest, "upload an image in the 'file' field")
			return
		}
		defer f.Close()
		img, err = io.ReadAll(io.LimitReader(f, 12<<20))
		if err != nil {
			s.fail(w, err, "read image")
			return
		}
	} else {
		img, err = io.ReadAll(http.MaxBytesReader(w, r.Body, 12<<20))
		if err != nil {
			writeErr(w, http.StatusBadRequest, "image is too large (12 MB max)")
			return
		}
	}
	if len(img) == 0 {
		writeErr(w, http.StatusBadRequest, "empty image")
		return
	}
	ocrCtx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ocrCtx, tess, "stdin", "stdout", "--psm", "6")
	cmd.Stdin = bytes.NewReader(img)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		writeErr(w, http.StatusBadRequest, "could not read text from this image")
		return
	}
	text := strings.TrimSpace(out.String())
	st, _ := s.store.GetSettings(r.Context(), me(r))
	parsed := vcard.ParseFreeText(text, st.PhoneRegion)
	writeJSON(w, http.StatusOK, map[string]any{"text": text, "card": cardJSON(parsed)})
}
