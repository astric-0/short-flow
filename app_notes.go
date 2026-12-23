package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"short-flow/internal/notes"
	"short-flow/internal/studio"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) currentNotesConfig() notes.Config {
	cfg := a.settings.Get()
	return notes.Config{
		LocalDir:        cfg.NotesLocalDir,
		DriveFolderID:   cfg.NotesDriveFolderID,
		DriveFolderName: cfg.NotesDriveFolderName,
	}
}

func (a *App) emitNotes(state notes.ScanState) {
	a.emit("shortflow:notes", state)
}

// GetNotesScanState scans local Notes folders and merges the latest cached Google Drive state.
func (a *App) GetNotesScanState() notes.ScanState {
	if a.notesMgr == nil {
		return notes.ScanState{Sections: []notes.NoteSection{}, Notes: []notes.NoteCard{}}
	}
	return a.notesMgr.ScanWithCachedDrive(a.currentNotesConfig())
}

// ScanNotesWithDrive queries Google Drive Notes folders and merges state cleanly with local notes.
func (a *App) ScanNotesWithDrive() notes.ScanState {
	if a.notesMgr == nil {
		return notes.ScanState{Sections: []notes.NoteSection{}, Notes: []notes.NoteCard{}}
	}
	cfg := a.currentNotesConfig()
	cli, err := a.driveClient(a.baseCtx())
	var state notes.ScanState
	if err != nil || cli == nil {
		state = a.notesMgr.ScanLocal(cfg)
		if err != nil && cfg.DriveFolderID != "" {
			state.Error = err.Error()
		}
	} else {
		state = a.notesMgr.ScanWithDrive(a.baseCtx(), cli, cfg)
	}
	a.emitNotes(state)
	return state
}

// PickNotesLocalDir lets the user choose a custom local folder for Notes.
func (a *App) PickNotesLocalDir() (notes.ScanState, error) {
	if a.pickDir == nil {
		return notes.ScanState{}, errors.New("directory picker unavailable")
	}
	chosen, err := a.pickDir("Select Local Notes Folder", a.settings.Get().NotesLocalDir)
	if err != nil {
		return notes.ScanState{}, err
	}
	if chosen == "" {
		return a.GetNotesScanState(), nil
	}
	cfg := a.settings.Get()
	cfg.NotesLocalDir = chosen
	if _, err := a.settings.Save(cfg); err != nil {
		return notes.ScanState{}, err
	}
	_ = a.notesMgr.EnsureDefaultSections(chosen)
	return a.ScanNotesWithDrive(), nil
}

// SaveNotesConfig updates the local <-> Google Drive Notes folder mapping.
func (a *App) SaveNotesConfig(localDir, driveFolderID, driveFolderName string) (notes.ScanState, error) {
	cfg := a.settings.Get()
	if strings.TrimSpace(localDir) != "" {
		cfg.NotesLocalDir = localDir
	}
	cfg.NotesDriveFolderID = strings.TrimSpace(driveFolderID)
	if strings.TrimSpace(driveFolderName) != "" {
		cfg.NotesDriveFolderName = strings.TrimSpace(driveFolderName)
	}
	if _, err := a.settings.Save(cfg); err != nil {
		return notes.ScanState{}, err
	}
	if a.notesMgr != nil {
		_ = a.notesMgr.EnsureDefaultSections(cfg.NotesLocalDir)
	}
	return a.ScanNotesWithDrive(), nil
}

// ConnectNotesDriveFolder automatically creates/finds "<DriveRoot>/<folderName>" on Google Drive.
func (a *App) ConnectNotesDriveFolder(folderName string) (notes.ScanState, error) {
	cfg := a.settings.Get()
	if strings.TrimSpace(cfg.DriveRootFolderID) == "" {
		return notes.ScanState{}, errors.New("connect your ShortFlow Drive root in Setup & Drive first")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil || cli == nil {
		return notes.ScanState{}, fmt.Errorf("connect Google Drive: %w", err)
	}
	name := strings.TrimSpace(folderName)
	if name == "" {
		name = "notes"
	}
	item, err := cli.EnsureFolder(a.baseCtx(), cfg.DriveRootFolderID, name)
	if err != nil {
		return notes.ScanState{}, err
	}
	return a.SaveNotesConfig(cfg.NotesLocalDir, item.ID, item.Name)
}

// CreateNotesSection creates a custom Notes section folder locally.
func (a *App) CreateNotesSection(name string) (notes.ScanState, error) {
	if a.notesMgr == nil {
		return notes.ScanState{}, errors.New("Notes manager is not initialized")
	}
	st, err := a.notesMgr.CreateSection(a.currentNotesConfig(), name)
	if err != nil {
		return st, err
	}
	a.emitNotes(st)
	return st, nil
}

// SetNotesSectionPin toggles a section's sync mode ("", "2way", "drive_only", "local_only").
func (a *App) SetNotesSectionPin(section string, pin notes.SectionPin) (notes.ScanState, error) {
	if a.notesMgr == nil {
		return notes.ScanState{}, errors.New("Notes manager is not initialized")
	}
	if err := a.notesMgr.SetSectionPin(a.currentNotesConfig(), section, pin); err != nil {
		return notes.ScanState{}, err
	}
	return a.ScanNotesWithDrive(), nil
}

// SetNotePin sets a per-note 3-way sync mode ("", "2way", "drive_only", "local_only") and optionally cleans up the unused side.
func (a *App) SetNotePin(noteID string, pin notes.SectionPin, cleanupOppositeSide bool) (notes.ActionResult, error) {
	if a.notesMgr == nil {
		return notes.ActionResult{}, errors.New("Notes manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil && (cleanupOppositeSide || pin != "") {
		return notes.ActionResult{}, err
	}
	res, err := a.notesMgr.SetNotePin(a.baseCtx(), cli, a.currentNotesConfig(), noteID, pin, cleanupOppositeSide)
	if err != nil {
		return res, err
	}
	a.emitNotes(res.State)
	return res, nil
}

// CreateNote creates a new folder-backed note and refreshes UI state.
func (a *App) CreateNote(req notes.CreateNoteRequest) (notes.NoteCard, error) {
	if a.notesMgr == nil {
		return notes.NoteCard{}, errors.New("Notes manager is not initialized")
	}
	card, err := a.notesMgr.CreateNote(a.currentNotesConfig(), req)
	if err != nil {
		return card, err
	}
	a.emitNotes(a.GetNotesScanState())
	return card, nil
}

// SaveNote saves edits to title, status, context, cover, and Markdown content.
func (a *App) SaveNote(req notes.SaveNoteRequest) (notes.NoteCard, error) {
	if a.notesMgr == nil {
		return notes.NoteCard{}, errors.New("Notes manager is not initialized")
	}
	card, err := a.notesMgr.SaveNote(a.currentNotesConfig(), req)
	if err != nil {
		return card, err
	}
	a.emitNotes(a.GetNotesScanState())
	return card, nil
}

// SetNoteStatus quickly toggles a note card status ("draft" | "ready" | "used") locally or directly on Drive.
func (a *App) SetNoteStatus(noteID string, status notes.NoteStatus) (notes.NoteCard, error) {
	if a.notesMgr == nil {
		return notes.NoteCard{}, errors.New("Notes manager is not initialized")
	}
	cli, _ := a.driveClient(a.baseCtx())
	card, err := a.notesMgr.SetNoteStatus(a.baseCtx(), cli, a.currentNotesConfig(), noteID, status)
	if err != nil {
		return card, err
	}
	a.emitNotes(a.GetNotesScanState())
	return card, nil
}

// PickAndAttachNoteImages opens an image file picker and copies chosen images into the note folder.
func (a *App) PickAndAttachNoteImages(noteID string) (notes.NoteCard, error) {
	if a.notesMgr == nil {
		return notes.NoteCard{}, errors.New("Notes manager is not initialized")
	}
	if a.ctx == nil {
		return notes.NoteCard{}, errors.New("window context unavailable")
	}
	paths, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Attach Images to Note",
		Filters: []runtime.FileFilter{
			{DisplayName: "Images (*.png, *.jpg, *.webp, *.gif)", Pattern: "*.png;*.jpg;*.jpeg;*.webp;*.gif;*.bmp"},
		},
	})
	if err != nil {
		return notes.NoteCard{}, err
	}
	if len(paths) == 0 {
		return notes.NoteCard{}, nil
	}
	card, err := a.notesMgr.AttachImages(a.currentNotesConfig(), noteID, paths)
	if err != nil {
		return card, err
	}
	a.emitNotes(a.GetNotesScanState())
	return card, nil
}

// AttachNoteImages copies specified local image paths directly into the note folder.
func (a *App) AttachNoteImages(noteID string, paths []string) (notes.NoteCard, error) {
	if a.notesMgr == nil {
		return notes.NoteCard{}, errors.New("Notes manager is not initialized")
	}
	card, err := a.notesMgr.AttachImages(a.currentNotesConfig(), noteID, paths)
	if err != nil {
		return card, err
	}
	a.emitNotes(a.GetNotesScanState())
	return card, nil
}

// SaveNotePastedImage saves a clipboard-pasted base64 image inside the note folder.
func (a *App) SaveNotePastedImage(noteID, fileName, base64Data string) (notes.NoteCard, error) {
	if a.notesMgr == nil {
		return notes.NoteCard{}, errors.New("Notes manager is not initialized")
	}
	card, err := a.notesMgr.SavePastedImage(a.currentNotesConfig(), noteID, fileName, base64Data)
	if err != nil {
		return card, err
	}
	a.emitNotes(a.GetNotesScanState())
	return card, nil
}

// RemoveNoteImage sends one attached image from the note folder to Recycle Bin.
func (a *App) RemoveNoteImage(noteID, fileName string) (notes.NoteCard, error) {
	if a.notesMgr == nil {
		return notes.NoteCard{}, errors.New("Notes manager is not initialized")
	}
	card, err := a.notesMgr.RemoveImage(a.currentNotesConfig(), noteID, fileName)
	if err != nil {
		return card, err
	}
	a.emitNotes(a.GetNotesScanState())
	return card, nil
}

// SetNoteCoverImage picks which attached image is displayed on the note card cover.
func (a *App) SetNoteCoverImage(noteID, fileName string) (notes.NoteCard, error) {
	if a.notesMgr == nil {
		return notes.NoteCard{}, errors.New("Notes manager is not initialized")
	}
	card, err := a.notesMgr.SetCoverImage(a.currentNotesConfig(), noteID, fileName)
	if err != nil {
		return card, err
	}
	a.emitNotes(a.GetNotesScanState())
	return card, nil
}

// DeleteNote removes the entire note folder (note.md + attached images) cleanly.
func (a *App) DeleteNote(noteID string, target notes.TrashTarget) (notes.ActionResult, error) {
	if a.notesMgr == nil {
		return notes.ActionResult{}, errors.New("Notes manager is not initialized")
	}
	var cliErr error
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		cliErr = err
		if target == notes.TrashDrive || target == notes.TrashBoth {
			return notes.ActionResult{}, cliErr
		}
	}
	res := a.notesMgr.DeleteNote(a.baseCtx(), cli, a.currentNotesConfig(), noteID, target)
	a.emitNotes(res.State)
	return res, nil
}

// PushNotes uploads pending local notes ({note.md + images}) to Google Drive.
func (a *App) PushNotes(noteIDs []string) (notes.ActionResult, error) {
	if a.notesMgr == nil {
		return notes.ActionResult{}, errors.New("Notes manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return notes.ActionResult{}, err
	}
	res := a.notesMgr.PushNotes(a.baseCtx(), cli, a.currentNotesConfig(), noteIDs)
	a.emitNotes(res.State)
	return res, nil
}

// PullNotes downloads Drive notes ({note.md + images}) into the local Notes folder.
func (a *App) PullNotes(noteIDs []string, confirmOverwrite bool) (notes.ActionResult, error) {
	if a.notesMgr == nil {
		return notes.ActionResult{}, errors.New("Notes manager is not initialized")
	}
	cli, err := a.driveClient(a.baseCtx())
	if err != nil {
		return notes.ActionResult{}, err
	}
	res := a.notesMgr.PullNotes(a.baseCtx(), cli, a.currentNotesConfig(), noteIDs, confirmOverwrite)
	a.emitNotes(res.State)
	return res, nil
}

// SaveStudioSessionToNote exports an AI Studio session's Right Pane outputs and image assets into a standardized Note folder.
func (a *App) SaveStudioSessionToNote(sessionID, section string) (notes.NoteCard, error) {
	if a.studio == nil || a.notesMgr == nil {
		return notes.NoteCard{}, errors.New("Studio or Notes manager is not initialized")
	}
	sess, err := a.studio.GetSession(sessionID)
	if err != nil {
		return notes.NoteCard{}, err
	}
	sec := strings.TrimSpace(section)
	if sec == "" {
		sec = "streams"
	}
	body, title, ctxLabel, imgPaths := buildMarkdownFromStudioSession(sess)
	card, err := a.notesMgr.CreateNote(a.currentNotesConfig(), notes.CreateNoteRequest{
		Section:          sec,
		Title:            title,
		Context:          ctxLabel,
		Status:           notes.StatusReady,
		BodyMarkdown:     body,
		SessionID:        sess.ID,
		AttachImagePaths: imgPaths,
	})
	if err != nil {
		return card, err
	}
	a.emitNotes(a.GetNotesScanState())
	return card, nil
}

func buildMarkdownFromStudioSession(sess studio.Session) (body, title, ctxLabel string, imagePaths []string) {
	title = strings.TrimSpace(sess.Title)
	if idx := strings.Index(title, " — "); idx >= 0 && idx+4 < len(title) {
		title = strings.TrimSpace(title[idx+4:])
	}
	if game, ok := sess.Context["game"].(string); ok && strings.TrimSpace(game) != "" {
		ctxLabel = strings.TrimSpace(game)
	} else if fmtStr, ok := sess.Context["format"].(string); ok && strings.TrimSpace(fmtStr) != "" {
		ctxLabel = strings.TrimSpace(fmtStr)
	}
	if ft, ok := sess.Context["finalTitle"].(string); ok && strings.TrimSpace(ft) != "" {
		title = strings.TrimSpace(ft)
	}

	var b strings.Builder
	seenImages := map[string]bool{}
	addImg := func(p string) {
		clean := strings.TrimSpace(p)
		if clean == "" {
			return
		}
		switch strings.ToLower(filepath.Ext(clean)) {
		case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp":
			if _, stErr := os.Stat(clean); stErr == nil && !seenImages[strings.ToLower(clean)] {
				seenImages[strings.ToLower(clean)] = true
				imagePaths = append(imagePaths, clean)
			}
		}
	}

	for _, out := range sess.RightPane.Outputs {
		if out.Kind == "image" && out.LocalPath != "" {
			addImg(out.LocalPath)
			continue
		}
		content := strings.TrimSpace(out.Content)
		if content == "" {
			continue
		}
		heading := strings.TrimSpace(out.Title)
		if heading == "" {
			heading = "Output"
		}
		b.WriteString("## ")
		b.WriteString(heading)
		b.WriteString("\n\n")
		if out.Kind == "copy" && !strings.Contains(content, "```") {
			b.WriteString("```text\n")
			b.WriteString(content)
			b.WriteString("\n```\n\n")
		} else {
			b.WriteString(content)
			b.WriteString("\n\n")
		}
	}

	if len(imagePaths) == 0 {
		for _, a := range sess.RightPane.SelectedAssets {
			if a.Role == "hero" || a.Role == "background" || a.Role == "reference" {
				addImg(a.LocalPath)
			}
		}
	}
	if strings.TrimSpace(b.String()) == "" && strings.TrimSpace(sess.TurnSummary) != "" {
		b.WriteString("## Summary\n\n")
		b.WriteString(strings.TrimSpace(sess.TurnSummary))
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String()) + "\n", title, ctxLabel, imagePaths
}
