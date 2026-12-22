package editor

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/kloudkit/ws-cli/internals/net"
)

type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

type Severity struct {
	Code  int    `json:"code"`
	Label string `json:"label"`
}

type Diagnostic struct {
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
	Source   string   `json:"source"`
	Code     string   `json:"code"`
	Range    Range    `json:"range"`
}

type DiagnosticFile struct {
	URI   string       `json:"uri"`
	Items []Diagnostic `json:"items"`
}

type Tab struct {
	Path       string  `json:"path"`
	LanguageID *string `json:"languageId"`
	Active     bool    `json:"active"`
	Dirty      bool    `json:"dirty"`
}

type Selection struct {
	Path  string `json:"path"`
	Text  string `json:"text"`
	Range Range  `json:"range"`
}

type OpenRequest struct {
	Path      string `json:"path"`
	NewWindow bool   `json:"newWindow"`
	Preview   bool   `json:"preview"`
	Modal     bool   `json:"modal,omitempty"`
	Selection *Range `json:"selection,omitempty"`
}

type TerminalRequest struct {
	Cwd     string `json:"cwd"`
	Name    string `json:"name,omitempty"`
	Command string `json:"command,omitempty"`
}

type DownloadResult struct {
	Downloaded bool `json:"downloaded"`
}

type NotifyRequest struct {
	Message  string `json:"message"`
	Detail   string `json:"detail,omitempty"`
	Actions  any    `json:"actions,omitempty"`
	Modal    bool   `json:"modal,omitempty"`
	Timeout  *int   `json:"timeout,omitempty"`
	Severity string `json:"severity,omitempty"`
}

func NormalizePath(path string) string {
	if strings.HasPrefix(path, `\`) {
		return strings.ReplaceAll(path, `\`, "/")
	}

	return path
}

func Tabs() ([]Tab, error) {
	tabs, err := net.Call[[]Tab]("", "editorList", nil, net.AnswerWait, "the open tabs")
	for i := range tabs {
		tabs[i].Path = NormalizePath(tabs[i].Path)
	}

	return tabs, err
}

func Selected() (*Selection, error) {
	selection, err := net.Call[*Selection]("", "editorSelection", nil, net.AnswerWait, "the selection")
	if selection != nil {
		selection.Path = NormalizePath(selection.Path)
	}

	return selection, err
}

func Diagnostics(uri string) ([]DiagnosticFile, error) {
	request := map[string]string{}
	if uri != "" {
		request["uri"] = uri
	}

	return net.Call[[]DiagnosticFile]("", "diagnostics", request, net.AnswerWait, "the diagnostics")
}

func Open(req OpenRequest, wait time.Duration) error {
	return net.Send(req.Path, "editorOpen", req, wait)
}

func Reveal(path string, wait time.Duration) error {
	return net.Send(path, "editorReveal", map[string]string{"path": path}, wait)
}

func OpenTerminal(req TerminalRequest, wait time.Duration) error {
	return net.Send(req.Cwd, "editorTerminal", req, wait)
}

var DownloadWait = 310 * time.Second

func Download(window, path string) (DownloadResult, error) {
	return net.Call[DownloadResult](window, "editorDownload", map[string]string{"path": path}, DownloadWait, "the download answer")
}

func Notify(req NotifyRequest) (json.RawMessage, error) {
	wait := time.Duration(0)
	if req.Timeout == nil {
		wait = 35 * time.Second
	} else if *req.Timeout > 0 {
		wait = time.Duration(*req.Timeout+5) * time.Second
	}

	return net.Call[json.RawMessage]("", "notify", req, wait, "the notification answer")
}
