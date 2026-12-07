package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/fernandocpaz/dynar/internal/config"
	"github.com/fernandocpaz/dynar/internal/credentials"
	"github.com/fernandocpaz/dynar/internal/dynatrace"
	"github.com/fernandocpaz/tailg/pkg/logui"
)

var bookmarkID = regexp.MustCompile("^[a-f0-9]{12}$")
var bookmarkTrace = regexp.MustCompile("^[a-fA-F0-9]{32}$")

// The on-disk format explicitly allows only the incident anchor. If the
// shared viewer gains more request fields they will not be persisted.
type incidentBookmark struct {
	Source    string    `json:"source"`
	Cluster   string    `json:"cluster"`
	Namespace string    `json:"namespace"`
	Workload  string    `json:"workload,omitempty"`
	Service   string    `json:"service,omitempty"`
	From      time.Time `json:"from"`
	To        time.Time `json:"to"`
	TraceID   string    `json:"trace_id,omitempty"`
	TraceAt   time.Time `json:"trace_at,omitzero"`
}

func (b incidentBookmark) request() logui.InvestigationRequest {
	return logui.InvestigationRequest{
		Source: b.Source, Cluster: b.Cluster, Namespace: b.Namespace,
		Workload: b.Workload, Service: b.Service, From: b.From, To: b.To,
		TraceID: b.TraceID, TraceAt: b.TraceAt,
	}
}

func (b incidentBookmark) validate() error {
	if config.ValidateName(b.Source) != nil {
		return errors.New("bookmark requires a valid source alias")
	}
	valid := func(s string) bool {
		return len(s) <= 512 && strings.TrimSpace(s) == s && !strings.ContainsFunc(s, func(r rune) bool {
			return unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
		})
	}
	for _, s := range []string{b.Cluster, b.Namespace, b.Workload, b.Service} {
		if !valid(s) {
			return errors.New("bookmark has invalid scope metadata")
		}
	}
	if b.Cluster == "" || b.Namespace == "" || b.Service == "" && (b.Workload == "" || b.Workload == "unknown") {
		return errors.New("select an exact cluster, namespace, and workload or service")
	}
	if b.From.IsZero() || !b.To.After(b.From) || b.To.Sub(b.From) > 2*time.Hour {
		return errors.New("bookmarks require an incident window of two hours or less")
	}
	if b.TraceID == "" && !b.TraceAt.IsZero() ||
		b.TraceID != "" && (!bookmarkTrace.MatchString(b.TraceID) || b.TraceAt.IsZero()) {
		return errors.New("bookmark has an invalid trace anchor")
	}
	return nil
}

type bookmarkStore string

func (s bookmarkStore) save(r logui.InvestigationRequest) (string, error) {
	b := incidentBookmark{
		Source: r.Source, Cluster: r.Cluster, Namespace: r.Namespace, Workload: r.Workload, Service: r.Service,
		From: r.From.UTC(), To: r.To.UTC(),
	}
	if bookmarkTrace.MatchString(r.TraceID) && !r.TraceAt.IsZero() {
		b.TraceID, b.TraceAt = strings.ToLower(r.TraceID), r.TraceAt.UTC()
	}
	if err := b.validate(); err != nil {
		return "", err
	}
	dir := string(s)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	var token [6]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", err
	}
	id := hex.EncodeToString(token[:])
	tmp, err := os.CreateTemp(dir, ".bookmark-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	encErr := json.NewEncoder(tmp).Encode(b)
	closeErr := tmp.Close()
	if err := errors.Join(encErr, closeErr); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, id+".json")); err != nil {
		return "", err
	}
	return id, nil
}

func (s bookmarkStore) path(id string) (string, error) {
	if !bookmarkID.MatchString(id) {
		return "", errors.New("invalid bookmark ID; use 'dynar bookmark list'")
	}
	return filepath.Join(string(s), id+".json"), nil
}
func (s bookmarkStore) load(id string) (incidentBookmark, error) {
	var b incidentBookmark
	path, err := s.path(id)
	if err != nil {
		return b, err
	}
	f, err := os.Open(path)
	if err != nil {
		return b, err
	}
	defer f.Close()
	dec := json.NewDecoder(io.LimitReader(f, 8192))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&b); err != nil {
		return b, errors.New("invalid bookmark file")
	}
	if dec.Decode(new(any)) != io.EOF {
		return b, errors.New("invalid bookmark file")
	}
	return b, b.validate()
}
func (s bookmarkStore) list(out, stderr io.Writer) error {
	entries, err := os.ReadDir(string(s))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	type row struct {
		id string
		incidentBookmark
	}
	var rows []row
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !e.Type().IsRegular() || !bookmarkID.MatchString(id) {
			continue
		}
		b, err := s.load(id)
		if err != nil {
			fmt.Fprintln(stderr, "Skipping unreadable bookmark", id)
			continue
		}
		rows = append(rows, row{id, b})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].From.Equal(rows[j].From) {
			return rows[i].id < rows[j].id
		}
		return rows[i].From.After(rows[j].From)
	})
	if len(rows) == 0 {
		fmt.Fprintln(out, "No saved incidents. Press B in Alt+I to bookmark one.")
	}
	for _, row := range rows {
		target := row.Service
		if target == "" {
			target = row.Workload
		}
		fmt.Fprintf(out, "%s  %s to %s  %s / %s / %s / %s\n", row.id,
			row.From.UTC().Format(time.RFC3339), row.To.UTC().Format(time.RFC3339),
			row.Source, row.Cluster, row.Namespace, target)
	}
	return nil
}

func bookmarkCommand(ctx context.Context, args []string, out, stderr io.Writer) int {
	const usage = "Usage: dynar bookmark [list | open ID | delete ID]"
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprintln(out, usage)
		return 0
	}
	isList := len(args) == 0 || len(args) == 1 && args[0] == "list"
	if !isList && (len(args) != 2 || args[0] != "open" && args[0] != "delete") {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	path, err := config.Path()
	if err != nil {
		fmt.Fprintln(stderr, "Bookmarks:", err)
		return 1
	}
	store := bookmarkStore(path + ".bookmarks")
	switch {
	case isList:
		err = store.list(out, stderr)
	case args[0] == "delete":
		var file string
		file, err = store.path(args[1])
		if err == nil {
			err = os.Remove(file)
		}
		if err == nil {
			fmt.Fprintln(out, "Deleted bookmark", args[1])
		}
	default:
		var b incidentBookmark
		b, err = store.load(args[1])
		if err == nil {
			if !interactiveSetup(out) {
				fmt.Fprintln(stderr, "Opening a bookmark requires an interactive terminal.")
				return 2
			}
			err = openBookmark(ctx, b, out)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "Bookmarks:", err)
		return 1
	}
	return 0
}

func openBookmark(ctx context.Context, b incidentBookmark, out io.Writer) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	base := cfg.Sources[b.Source].URL
	if base == "" {
		base = config.Env(b.Source, "URL")
	}
	if base == "" {
		return fmt.Errorf("source %q is not configured; restore its Dynatrace URL before reopening", b.Source)
	}
	auth := credentials.Resolve(b.Source, credentials.NativeStore{})
	client, err := dynatrace.NewSpansClient(base, dynatrace.Credentials{Token: auth.Token, ClientID: auth.ClientID, ClientSecret: auth.ClientSecret})
	if err != nil {
		return err
	}
	return logui.RunInvestigation(ctx, logui.Config{
		Investigate:            investigationCallback(client),
		InvestigateDeployments: investigationDeploymentsCallback(client),
		Spans:                  spanCallback(client),
	}, b.request(), out)
}
