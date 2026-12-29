package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"sprintline/internal/store"
)

const (
	maxImport  = 100 // tugas per permintaan, pasangan dari BATCH di web/src/project/Import.svelte
	exportPage = 200
)

func (s *Server) importIssues(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct{ Issues []store.NewIssue }
	if err := decode(r, &in); err != nil {
		return err
	}
	if len(in.Issues) == 0 || len(in.Issues) > maxImport {
		return bad("Satu kiriman impor berisi 1-100 tugas.")
	}
	for i := range in.Issues {
		v := &in.Issues[i]
		if !store.ValidID(v.ID) {
			return bad("ID tidak valid.")
		}
		if v.Title.Value == nil {
			return bad("Judul wajib diisi.")
		}
		if err := checkFields(&v.IssueFields); err != nil {
			return err
		}
	}
	if !s.limit.allow("import|"+u.ID, 200, 10*time.Minute) {
		return errLimited
	}
	return s.issuesChanged(w, r, s.store.ImportIssues(r.Context(), u.ID, r.PathValue("p"), in.Issues))
}

type exportComment struct {
	Author    string `json:"author"`
	Body      string `json:"body_html"`
	CreatedAt string `json:"created_at"`
}

// exportIssue memakai nama, bukan ID, agar berkasnya berguna di luar Sprintline.
type exportIssue struct {
	Key         string          `json:"key"`
	Title       string          `json:"title"`
	Description string          `json:"description_html"`
	State       string          `json:"state"`
	StateGroup  string          `json:"state_group"`
	Priority    string          `json:"priority"`
	Assignees   []string        `json:"assignees"`
	Labels      []string        `json:"labels"`
	StartDate   *string         `json:"start_date"`
	DueDate     *string         `json:"due_date"`
	Estimate    *int            `json:"estimate"`
	Cycle       string          `json:"cycle"`
	Module      string          `json:"module"`
	Parent      string          `json:"parent"`
	Creator     string          `json:"creator"`
	CreatedAt   string          `json:"created_at"`
	CompletedAt string          `json:"completed_at"`
	Comments    []exportComment `json:"comments"`
}

var (
	csvHeader   = []string{"Kode", "Judul", "Deskripsi", "Status", "Prioritas", "Penanggung jawab", "Label", "Mulai", "Tenggat", "Poin", "Sprint", "Modul", "Induk", "Pembuat", "Dibuat (UTC)", "Selesai (UTC)"}
	csvEnglish  = []string{"Key", "Title", "Description", "Status", "Priority", "Assignee", "Labels", "Start date", "Due date", "Points", "Sprint", "Module", "Parent", "Creator", "Created (UTC)", "Completed (UTC)"}
	csvPriority = map[string][2]string{"urgent": {"Mendesak", "Urgent"}, "high": {"Tinggi", "High"}, "medium": {"Sedang", "Medium"}, "low": {"Rendah", "Low"}, "none": {"", ""}}
	lineEnds    = regexp.MustCompile(`<br/?>|</(?:p|li|h2|h3|pre|blockquote|tr)>`)
)

func (s *Server) export(w http.ResponseWriter, r *http.Request, u store.User) error {
	format, p := r.URL.Query().Get("format"), r.PathValue("p")
	if format != "csv" && format != "json" {
		return bad("Format ekspor tidak dikenal.")
	}
	d, err := s.store.ProjectDetail(r.Context(), u.ID, p)
	if err != nil {
		return err
	}
	if !s.limit.allow("export|"+u.ID, 30, 10*time.Minute) {
		return errLimited
	}
	list, comments, err := s.store.ExportIssues(r.Context(), u.ID, p, 0, exportPage)
	if err != nil {
		return err
	}
	kind := map[string]string{"csv": "text/csv; charset=utf-8", "json": "application/json"}[format]
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.%s"`, d.Project.Identifier, time.Now().Format(time.DateOnly), format))
	out := newExporter(w, format, english(r), d)
	for len(list) > 0 && err == nil {
		for _, v := range list {
			out.add(v, comments[v.ID])
		}
		if len(list) < exportPage {
			break
		}
		list, comments, err = s.store.ExportIssues(r.Context(), u.ID, p, list[len(list)-1].Number, exportPage)
	}
	if err != nil {
		// Jawaban sudah mulai terkirim. Sambungan diputus agar berkas yang terpotong tidak dikira lengkap.
		slog.Error("export", "error", err)
		http.NewResponseController(w).SetWriteDeadline(time.Now())
	}
	out.close()
	return nil
}

type exporter struct {
	w       io.Writer
	csv     *csv.Writer // nil untuk JSON
	english bool
	code    string
	states  map[string]store.State
	names   map[string]string // nama orang, label, sprint, dan modul menurut ID
	first   bool
}

func newExporter(w io.Writer, format string, english bool, d store.ProjectDetail) *exporter {
	x := &exporter{w: w, english: english, code: d.Project.Identifier, states: map[string]store.State{}, names: map[string]string{}, first: true}
	for _, v := range d.States {
		x.states[v.ID] = v
	}
	for _, v := range d.People {
		x.names[v.UserID] = v.Name
	}
	for _, v := range d.Labels {
		x.names[v.ID] = v.Name
	}
	for _, v := range d.Cycles {
		x.names[v.ID] = v.Name
	}
	for _, v := range d.Modules {
		x.names[v.ID] = v.Name
	}
	if format == "csv" {
		io.WriteString(w, "\ufeff") // tanpa ini Excel salah membaca huruf beraksen
		x.csv = csv.NewWriter(w)
		x.csv.UseCRLF = true
		if english {
			x.csv.Write(csvEnglish)
		} else {
			x.csv.Comma = ';' // pemisah Excel dengan setelan Indonesia
			x.csv.Write(csvHeader)
		}
		return x
	}
	type named struct {
		Name       string  `json:"name"`
		Group      string  `json:"group,omitempty"`
		Color      string  `json:"color,omitempty"`
		StartDate  string  `json:"start_date,omitempty"`
		EndDate    string  `json:"end_date,omitempty"`
		TargetDate *string `json:"target_date,omitempty"`
		Lead       string  `json:"lead,omitempty"`
	}
	head := map[string][]named{"states": {}, "labels": {}, "cycles": {}, "modules": {}}
	for _, v := range d.States {
		head["states"] = append(head["states"], named{Name: v.Name, Group: v.Group, Color: v.Color})
	}
	for _, v := range d.Labels {
		head["labels"] = append(head["labels"], named{Name: v.Name, Color: v.Color})
	}
	for _, v := range d.Cycles {
		head["cycles"] = append(head["cycles"], named{Name: v.Name, StartDate: v.StartDate, EndDate: v.EndDate})
	}
	for _, v := range d.Modules {
		head["modules"] = append(head["modules"], named{Name: v.Name, TargetDate: v.TargetDate, Lead: x.name(v.LeadID)})
	}
	project, _ := json.Marshal(map[string]string{"name": d.Project.Name, "identifier": d.Project.Identifier, "description": d.Project.Description})
	fmt.Fprintf(w, `{"format":"sprintline","version":1,"exported_at":%q,"project":%s`, stamp(time.Now().UnixMilli()), project)
	for _, k := range []string{"states", "labels", "cycles", "modules"} {
		b, _ := json.Marshal(head[k])
		fmt.Fprintf(w, `,%q:%s`, k, b)
	}
	io.WriteString(w, `,"issues":[`)
	return x
}

func stamp(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.RFC3339) }

func (x *exporter) name(id *string) string {
	if id == nil {
		return ""
	}
	return x.names[*id]
}

func (x *exporter) list(ids []string) []string {
	out := []string{}
	for _, id := range ids {
		if n := x.names[id]; n != "" {
			out = append(out, n)
		}
	}
	return out
}

func (x *exporter) add(v store.IssueDetail, comments []store.Comment) {
	out := exportIssue{
		Key: x.code + "-" + strconv.Itoa(v.Number), Title: v.Title, Description: v.Description, State: x.states[v.StateID].Name, StateGroup: x.states[v.StateID].Group,
		Priority: v.Priority, Assignees: x.list(v.Assignees), Labels: x.list(v.Labels), StartDate: v.StartDate, DueDate: v.DueDate, Estimate: v.Estimate,
		Cycle: x.name(v.CycleID), Module: x.name(v.ModuleID), Creator: x.name(v.CreatedBy), CreatedAt: stamp(v.CreatedAt), Comments: []exportComment{},
	}
	if v.DoneAt != nil {
		out.CompletedAt = stamp(*v.DoneAt)
	}
	if v.Parent != nil {
		out.Parent = x.code + "-" + strconv.Itoa(*v.Parent)
	}
	if x.csv != nil {
		x.row(out)
		return
	}
	for _, c := range comments {
		out.Comments = append(out.Comments, exportComment{c.Author, c.Body, stamp(c.CreatedAt)})
	}
	b, _ := json.Marshal(out)
	if !x.first {
		io.WriteString(x.w, ",")
	}
	x.first = false
	x.w.Write(append([]byte("\n"), b...))
}

func (x *exporter) row(v exportIssue) {
	text := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	time := func(s string) string { return strings.TrimSuffix(strings.Replace(s, "T", " ", 1), "Z") }
	lang, points := 0, ""
	if x.english {
		lang = 1
	}
	if v.Estimate != nil {
		points = strconv.Itoa(*v.Estimate)
	}
	body := strings.TrimSpace(html.UnescapeString(textOnly.Sanitize(lineEnds.ReplaceAllString(v.Description, "$0\n"))))
	cells := []string{v.Key, v.Title, body, v.State, csvPriority[v.Priority][lang], strings.Join(v.Assignees, ", "), strings.Join(v.Labels, ", "),
		text(v.StartDate), text(v.DueDate), points, v.Cycle, v.Module, v.Parent, v.Creator, time(v.CreatedAt), time(v.CompletedAt)}
	for i := range cells {
		cells[i] = plain(cells[i])
	}
	x.csv.Write(cells)
}

// formula juga mengenali awal rumus setelah pemisah, karena spreadsheet dengan setelan negara
// lain bisa memecah satu sel di sana. Pasangannya ada di web/src/lib/csv.ts.
var formula = regexp.MustCompile(`(^|[,;\t\r\n])([=+\-@＝＋－＠])`)

// plain mencegah aplikasi spreadsheet menjalankan isi tugas sebagai rumus.
func plain(s string) string { return formula.ReplaceAllString(s, "$1'$2") }

func (x *exporter) close() {
	if x.csv != nil {
		x.csv.Flush()
		return
	}
	io.WriteString(x.w, "\n]}\n")
}
