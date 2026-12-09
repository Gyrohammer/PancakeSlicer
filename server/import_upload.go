package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/OrcaSlicer/OrcaSlicer/server/resolve"
)

// importUpload accepts a model file and the printer/print/filament selection in
// one multipart request, stores the file in the blob cache, and hands the job to
// the normal createJob pipeline. It is the headless-friendly equivalent of the
// web UI's blob upload + POST /api/jobs sequence.
//
// Form fields:
//
//	file         one or more model files (.stl, .obj, .3mf, .step, .stp)
//	printer      printer profile ID or name (required)
//	print        process profile ID or name (required)
//	filament     filament profile ID or name (required; repeat for multi-material)
//	output       gcode (default), gcode.3mf, or 3mf
//	filename     output base name (optional)
//	layerHeight  layer height override in mm (optional)
//	operation    orient | arrange | ... (optional)
//	plate        plate JSON (optional)
//	plate_index  plate index for a 3MF (optional)
//
// The response is the same 202 + Location as POST /api/jobs.
func (s *Server) importUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUploadSize)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			fail(w, http.StatusRequestEntityTooLarge, "upload_larger_than_servers")
			return
		}
		fail(w, 400, "invalid_file_upload", err.Error())
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	lib, err := s.libraryDocument()
	if err != nil {
		libraryFailure(w, 503, "library_unavailable", "Oops! Couldn't read profiles.", "retry_storage", 0)
		return
	}
	printerID, err := resolvePrinterKey(lib, r.FormValue("printer"))
	if err != nil {
		fail(w, 422, "unknown_printer", err.Error())
		return
	}
	printID, err := resolvePrintKey(lib, r.FormValue("print"))
	if err != nil {
		fail(w, 422, "unknown_print", err.Error())
		return
	}
	filamentIDs, err := resolveFilamentKeys(lib, r.MultipartForm.Value["filament"])
	if err != nil {
		fail(w, 422, "unknown_filament", err.Error())
		return
	}

	files := make([]SpecFile, 0, len(r.MultipartForm.File["file"]))
	seen := map[string]bool{}
	for _, fh := range r.MultipartForm.File["file"] {
		name := fh.Filename
		if name == "" {
			fail(w, 400, "each_uploaded_stl_obj")
			return
		}
		if seen[name] {
			fail(w, 400, "each_uploaded_stl_obj")
			return
		}
		seen[name] = true
		in, err := fh.Open()
		if err != nil {
			fail(w, 400, "invalid_file_upload", err.Error())
			return
		}
		sum, err := s.blobs.saveStream(in, s.cfg.MaxUploadSize)
		in.Close()
		if err != nil {
			if errors.Is(err, errBlobTooLarge) {
				fail(w, http.StatusRequestEntityTooLarge, "upload_larger_than_servers")
				return
			}
			fail(w, 500, "http_internal", err.Error())
			return
		}
		files = append(files, SpecFile{Name: name, SHA256: sum})
	}
	if len(files) == 0 {
		fail(w, 400, "files_required")
		return
	}

	// createJob expects one slot id per filament. Use the printer's own slot
	// order unless the caller names slots explicitly.
	slots := resolveSlotKeys(lib, printerID, filamentIDs, r.MultipartForm.Value["slots"])

	output := r.FormValue("output")
	if output == "" {
		output = "gcode"
	}
	library := &resolve.Request{Printer: printerID, Print: printID, Filaments: filamentIDs, Slots: slots}
	if raw := strings.TrimSpace(r.FormValue("layerHeight")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
			library.LayerHeight = v
		}
	}

	// createJob reads a JSON SliceSpec from the request body — the same document
	// the web client posts to POST /api/jobs — so build that document from the
	// multipart fields and hand it over as the request body.
	spec := SliceSpec{
		Output:    output,
		Filename:  strings.TrimSpace(r.FormValue("filename")),
		Operation: strings.TrimSpace(r.FormValue("operation")),
		Files:     files,
		Library:   library,
	}
	if raw := strings.TrimSpace(r.FormValue("plate")); raw != "" {
		spec.Plate = json.RawMessage(raw)
	}
	if raw := strings.TrimSpace(r.FormValue("plate_index")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			spec.PlateIndex = &n
		}
	}
	body, err := json.Marshal(spec)
	if err != nil {
		fail(w, 500, "http_internal", err.Error())
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	s.createJob(w, r)
}

// resolvePrinterKey maps a printer profile ID or name to its ID. Names are
// matched case-insensitively and must be unique; IDs always win.
func resolvePrinterKey(lib *resolve.Library, key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", errors.New("printer is required")
	}
	if p := lib.Printers[key]; p != nil {
		return p.ID, nil
	}
	ids := make([]string, 0, 1)
	for _, p := range lib.Printers {
		if strings.EqualFold(p.Name, key) {
			ids = append(ids, p.ID)
		}
	}
	switch len(ids) {
	case 0:
		return "", fmt.Errorf("no printer named %q", key)
	case 1:
		return ids[0], nil
	default:
		return "", fmt.Errorf("printer name %q is ambiguous; use its ID", key)
	}
}

// resolvePrintKey maps a process profile ID or name to its ID.
func resolvePrintKey(lib *resolve.Library, key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", errors.New("print is required")
	}
	if p := lib.Processes[key]; p != nil {
		return p.ID, nil
	}
	ids := make([]string, 0, 1)
	for _, p := range lib.Processes {
		if strings.EqualFold(p.Name, key) {
			ids = append(ids, p.ID)
		}
	}
	switch len(ids) {
	case 0:
		return "", fmt.Errorf("no print profile named %q", key)
	case 1:
		return ids[0], nil
	default:
		return "", fmt.Errorf("print profile name %q is ambiguous; use its ID", key)
	}
}

// resolveSlotKeys picks the printer slot for each filament. Explicit slot IDs
// win; otherwise the printer's slots are used in order.
func resolveSlotKeys(lib *resolve.Library, printerID string, filaments []string, explicit []string) []string {
	if len(explicit) > 0 {
		out := make([]string, 0, len(explicit))
		for _, s := range explicit {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	if len(filaments) == 0 {
		return nil
	}
	p := lib.Printers[printerID]
	if p == nil {
		return nil
	}
	out := make([]string, 0, len(filaments))
	for i := 0; i < len(filaments) && i < len(p.Slots); i++ {
		out = append(out, p.Slots[i].ID)
	}
	return out
}

// resolveFilamentKeys maps each filament ID or name to its ID. An empty list
// means the printer's default slot is used.
func resolveFilamentKeys(lib *resolve.Library, keys []string) ([]string, error) {
	ids := make([]string, 0, len(keys))
	for _, key := range keys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if f := lib.Filament(key); f != nil {
			ids = append(ids, f.ID)
			continue
		}
		matches := make([]string, 0, 1)
		for _, f := range lib.Filaments {
			if strings.EqualFold(f.Name, key) {
				matches = append(matches, f.ID)
			}
		}
		switch len(matches) {
		case 0:
			return nil, fmt.Errorf("no filament named %q", key)
		case 1:
			ids = append(ids, matches[0])
		default:
			return nil, fmt.Errorf("filament name %q is ambiguous; use its ID", key)
		}
	}
	return ids, nil
}
