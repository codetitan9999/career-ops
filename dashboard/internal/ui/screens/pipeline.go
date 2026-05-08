package screens

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/santifer/career-ops/dashboard/internal/data"
	"github.com/santifer/career-ops/dashboard/internal/model"
	"github.com/santifer/career-ops/dashboard/internal/theme"
)

// PipelineClosedMsg is emitted when the pipeline screen is dismissed.
type PipelineClosedMsg struct{}

// PipelineOpenReportMsg is emitted when a report should be opened in FileViewer.
type PipelineOpenReportMsg struct {
	Path   string
	Title  string
	JobURL string
}

// PipelineOpenURLMsg is emitted when a job URL should be opened in browser.
type PipelineOpenURLMsg struct {
	URL string
}

// PipelineLoadReportMsg requests lazy loading of a report summary.
type PipelineLoadReportMsg struct {
	CareerOpsPath string
	ReportPath    string
}

// PipelineUpdateStatusMsg requests a status update for an application.
type PipelineUpdateStatusMsg struct {
	CareerOpsPath string
	App           model.CareerApplication
	NewStatus     string
}

type reportSummary struct {
	archetype string
	tldr      string
	remote    string
	comp      string
}

const (
	sortScore   = "score"
	sortDate    = "date"
	sortCompany = "company"
)

const (
	filterAll    = "all"
	filterReview = "review"
	filterActive = "active"
	filterClosed = "closed"
)

type pipelineTab struct {
	filter string
	label  string
}

var pipelineTabs = []pipelineTab{
	{filterAll, "All"},
	{filterReview, "Review"},
	{filterActive, "Active"},
	{filterClosed, "Closed"},
}

var sortCycle = []string{sortScore, sortDate, sortCompany}

var statusOptions = []string{"Evaluated", "Applied", "Responded", "Interview", "Offer", "Rejected", "Discarded", "SKIP"}

// PipelineModel implements the career pipeline dashboard screen.
type PipelineModel struct {
	apps          []model.CareerApplication
	filtered      []model.CareerApplication
	metrics       model.PipelineMetrics
	cursor        int
	scrollOffset  int
	sortMode      string
	activeTab     int
	width, height int
	theme         theme.Theme
	careerOpsPath string
	reportCache   map[string]reportSummary
	statusPicker  bool
	statusCursor  int
}

// NewPipelineModel creates a new pipeline screen.
func NewPipelineModel(t theme.Theme, apps []model.CareerApplication, metrics model.PipelineMetrics, careerOpsPath string, width, height int) PipelineModel {
	m := PipelineModel{
		apps:          apps,
		metrics:       metrics,
		sortMode:      sortScore,
		activeTab:     0,
		width:         width,
		height:        height,
		theme:         t,
		careerOpsPath: careerOpsPath,
		reportCache:   make(map[string]reportSummary),
	}
	m.applyFilterAndSort()
	return m
}

// Init implements tea.Model.
func (m PipelineModel) Init() tea.Cmd {
	return nil
}

// Resize updates dimensions.
func (m *PipelineModel) Resize(width, height int) {
	m.width = width
	m.height = height
}

// Width returns the current width.
func (m PipelineModel) Width() int { return m.width }

// Height returns the current height.
func (m PipelineModel) Height() int { return m.height }

// CopyReportCache copies the report cache from another pipeline model.
func (m *PipelineModel) CopyReportCache(other *PipelineModel) {
	for k, v := range other.reportCache {
		m.reportCache[k] = v
	}
}

// EnrichReport caches report summary data for preview.
func (m *PipelineModel) EnrichReport(reportPath, archetype, tldr, remote, comp string) {
	m.reportCache[reportPath] = reportSummary{
		archetype: archetype,
		tldr:      tldr,
		remote:    remote,
		comp:      comp,
	}
}

// CurrentApp returns the currently selected application, if any.
func (m PipelineModel) CurrentApp() (model.CareerApplication, bool) {
	if m.cursor < 0 || m.cursor >= len(m.filtered) {
		return model.CareerApplication{}, false
	}
	return m.filtered[m.cursor], true
}

// Update handles input for the pipeline screen.
func (m PipelineModel) Update(msg tea.Msg) (PipelineModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.statusPicker {
			return m.handleStatusPicker(msg)
		}
		return m.handleKey(msg)
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	}
	return m, nil
}

func (m PipelineModel) handleKey(msg tea.KeyMsg) (PipelineModel, tea.Cmd) {
	switch msg.String() {
	case "q", "esc":
		return m, func() tea.Msg { return PipelineClosedMsg{} }

	case "down":
		if len(m.filtered) > 0 {
			m.cursor++
			if m.cursor >= len(m.filtered) {
				m.cursor = len(m.filtered) - 1
			}
			m.adjustScroll()
			return m, m.loadCurrentReport()
		}

	case "up":
		if len(m.filtered) > 0 {
			m.cursor--
			if m.cursor < 0 {
				m.cursor = 0
			}
			m.adjustScroll()
			return m, m.loadCurrentReport()
		}

	case "s":
		for i, mode := range sortCycle {
			if mode == m.sortMode {
				m.sortMode = sortCycle[(i+1)%len(sortCycle)]
				break
			}
		}
		m.applyFilterAndSort()
		m.cursor = 0
		m.scrollOffset = 0
		return m, m.loadCurrentReport()

	case "f", "right", "tab":
		m.activeTab++
		if m.activeTab >= len(pipelineTabs) {
			m.activeTab = 0
		}
		m.applyFilterAndSort()
		m.cursor = 0
		m.scrollOffset = 0
		return m, m.loadCurrentReport()

	case "left", "shift+tab":
		m.activeTab--
		if m.activeTab < 0 {
			m.activeTab = len(pipelineTabs) - 1
		}
		m.applyFilterAndSort()
		m.cursor = 0
		m.scrollOffset = 0
		return m, m.loadCurrentReport()

	case "enter":
		if app, ok := m.CurrentApp(); ok && app.ReportPath != "" {
			fullPath := filepath.Join(m.careerOpsPath, app.ReportPath)
			title := fmt.Sprintf("%s - %s", app.Company, app.Role)
			jobURL := app.JobURL
			return m, func() tea.Msg {
				return PipelineOpenReportMsg{Path: fullPath, Title: title, JobURL: jobURL}
			}
		}

	case "o":
		if app, ok := m.CurrentApp(); ok && app.JobURL != "" {
			return m, func() tea.Msg {
				return PipelineOpenURLMsg{URL: app.JobURL}
			}
		}

	case "c":
		if len(m.filtered) > 0 {
			m.statusPicker = true
			m.statusCursor = 0
		}

	case "home":
		m.cursor = 0
		m.scrollOffset = 0
		return m, m.loadCurrentReport()

	case "end":
		if len(m.filtered) > 0 {
			m.cursor = len(m.filtered) - 1
			m.adjustScroll()
			return m, m.loadCurrentReport()
		}

	case "pgdown", "ctrl+d":
		m.scrollOffset += max(1, m.visibleBodyHeight()/2)
		return m, nil

	case "pgup", "ctrl+u":
		m.scrollOffset -= max(1, m.visibleBodyHeight()/2)
		if m.scrollOffset < 0 {
			m.scrollOffset = 0
		}
		return m, nil
	}

	return m, nil
}

func (m PipelineModel) handleStatusPicker(msg tea.KeyMsg) (PipelineModel, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.statusPicker = false
		return m, nil

	case "down":
		m.statusCursor++
		if m.statusCursor >= len(statusOptions) {
			m.statusCursor = len(statusOptions) - 1
		}

	case "up":
		m.statusCursor--
		if m.statusCursor < 0 {
			m.statusCursor = 0
		}

	case "enter":
		m.statusPicker = false
		if app, ok := m.CurrentApp(); ok {
			newStatus := statusOptions[m.statusCursor]
			return m, func() tea.Msg {
				return PipelineUpdateStatusMsg{
					CareerOpsPath: m.careerOpsPath,
					App:           app,
					NewStatus:     newStatus,
				}
			}
		}
	}
	return m, nil
}

func (m PipelineModel) loadCurrentReport() tea.Cmd {
	app, ok := m.CurrentApp()
	if !ok || app.ReportPath == "" {
		return nil
	}
	if _, cached := m.reportCache[app.ReportPath]; cached {
		return nil
	}
	path := m.careerOpsPath
	report := app.ReportPath
	return func() tea.Msg {
		return PipelineLoadReportMsg{CareerOpsPath: path, ReportPath: report}
	}
}

// applyFilterAndSort rebuilds the filtered list from apps.
func (m *PipelineModel) applyFilterAndSort() {
	filter := pipelineTabs[m.activeTab].filter
	filtered := make([]model.CareerApplication, 0, len(m.apps))

	for _, app := range m.apps {
		if matchesFilter(app, filter) {
			filtered = append(filtered, app)
		}
	}

	switch m.sortMode {
	case sortDate:
		sort.SliceStable(filtered, func(i, j int) bool {
			return filtered[i].Date > filtered[j].Date
		})
	case sortCompany:
		sort.SliceStable(filtered, func(i, j int) bool {
			return strings.ToLower(filtered[i].Company) < strings.ToLower(filtered[j].Company)
		})
	default:
		sort.SliceStable(filtered, func(i, j int) bool {
			if filtered[i].Score == filtered[j].Score {
				return filtered[i].Date > filtered[j].Date
			}
			return filtered[i].Score > filtered[j].Score
		})
	}

	m.filtered = filtered
	if m.cursor >= len(m.filtered) {
		m.cursor = max(0, len(m.filtered)-1)
	}
}

// adjustScroll updates scrollOffset so the cursor stays visible.
func (m *PipelineModel) adjustScroll() {
	availHeight := m.visibleBodyHeight()
	margin := 2

	if m.cursor >= m.scrollOffset+availHeight-margin {
		m.scrollOffset = m.cursor - availHeight + margin + 1
	}
	if m.cursor < m.scrollOffset+margin {
		m.scrollOffset = m.cursor - margin
	}
	if m.scrollOffset < 0 {
		m.scrollOffset = 0
	}
}

func (m PipelineModel) visibleBodyHeight() int {
	header := blockHeight(m.renderHeader())
	filters := blockHeight(m.renderTabs())
	summary := blockHeight(m.renderSummary())
	details := blockHeight(m.renderDetails())
	help := blockHeight(m.renderHelp())

	availHeight := m.height - header - filters - summary - details - help
	if availHeight < 4 {
		availHeight = 4
	}
	return availHeight
}

// View renders the pipeline screen.
func (m PipelineModel) View() string {
	header := m.renderHeader()
	filters := m.renderTabs()
	summary := m.renderSummary()
	body := m.renderBody()
	details := m.renderDetails()
	help := m.renderHelp()

	bodyLines := strings.Split(body, "\n")
	if m.scrollOffset > 0 && m.scrollOffset < len(bodyLines) {
		bodyLines = bodyLines[m.scrollOffset:]
	}

	availHeight := m.visibleBodyHeight()
	if len(bodyLines) > availHeight {
		bodyLines = bodyLines[:availHeight]
	}
	body = strings.Join(bodyLines, "\n")

	if m.statusPicker {
		body = m.overlayStatusPicker(body)
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		header,
		filters,
		summary,
		body,
		details,
		help,
	)
}

func (m PipelineModel) renderHeader() string {
	style := lipgloss.NewStyle().
		Bold(true).
		Foreground(m.theme.Text).
		Background(m.theme.Surface).
		Width(m.width).
		Padding(0, 2)

	title := lipgloss.NewStyle().Bold(true).Foreground(m.theme.Blue).Render("Career Pipeline")
	info := lipgloss.NewStyle().Foreground(m.theme.Subtext).Render(fmt.Sprintf("%d jobs", m.metrics.Total))
	gap := m.width - lipgloss.Width(title) - lipgloss.Width(info) - 4
	if gap < 1 {
		gap = 1
	}

	return style.Render(title + strings.Repeat(" ", gap) + info)
}

func (m PipelineModel) renderTabs() string {
	var tabs []string

	for i, tab := range pipelineTabs {
		label := fmt.Sprintf("%s %d", tab.label, m.countForFilter(tab.filter))
		style := lipgloss.NewStyle().
			Foreground(m.theme.Subtext).
			Padding(0, 1)

		if i == m.activeTab {
			style = style.
				Bold(true).
				Foreground(m.theme.Base).
				Background(m.theme.Blue)
		}

		tabs = append(tabs, style.Render(label))
	}

	row := lipgloss.JoinHorizontal(lipgloss.Top, tabs...)
	return lipgloss.NewStyle().Padding(0, 2).Render(row)
}

func (m PipelineModel) renderSummary() string {
	style := lipgloss.NewStyle().
		Foreground(m.theme.Subtext).
		Width(m.width).
		Padding(0, 2)

	parts := []string{
		fmt.Sprintf("Showing %d", len(m.filtered)),
		fmt.Sprintf("Sort: %s", sortLabel(m.sortMode)),
		fmt.Sprintf("Review %d", m.countForFilter(filterReview)),
		fmt.Sprintf("Active %d", m.countForFilter(filterActive)),
		fmt.Sprintf("Closed %d", m.countForFilter(filterClosed)),
	}

	return style.Render(strings.Join(parts, "   "))
}

func (m PipelineModel) renderBody() string {
	if len(m.filtered) == 0 {
		return lipgloss.NewStyle().
			Foreground(m.theme.Subtext).
			Padding(1, 2).
			Render("No jobs in this section yet.")
	}

	lines := make([]string, 0, len(m.filtered))
	for i, app := range m.filtered {
		lines = append(lines, m.renderAppLine(app, i == m.cursor))
	}
	return strings.Join(lines, "\n")
}

func (m PipelineModel) renderAppLine(app model.CareerApplication, selected bool) string {
	padStyle := lipgloss.NewStyle().Padding(0, 2)
	status := statusLabel(data.NormalizeStatus(app.Status))
	score := m.scoreStyle(app.Score).Render(fmt.Sprintf("%.1f", app.Score))
	right := lipgloss.NewStyle().Foreground(m.theme.Subtext).Render(fmt.Sprintf("%s  %s", status, score))

	leftWidth := m.width - lipgloss.Width(right) - 9
	if leftWidth < 20 {
		leftWidth = 20
	}

	left := fmt.Sprintf("%s - %s", strings.TrimSpace(app.Company), strings.TrimSpace(app.Role))
	leftStyle := lipgloss.NewStyle().Foreground(m.theme.Text).Width(leftWidth)
	row := fmt.Sprintf("%s %s", leftStyle.Render(truncateRunes(left, leftWidth)), right)

	if selected {
		row = lipgloss.NewStyle().
			Background(m.theme.Overlay).
			Bold(true).
			Width(m.width - 4).
			Render("> " + row)
		return padStyle.Render(row)
	}

	row = lipgloss.NewStyle().
		Foreground(m.theme.Subtext).
		Width(m.width - 4).
		Render("  " + row)
	return padStyle.Render(row)
}

func (m PipelineModel) renderDetails() string {
	app, ok := m.CurrentApp()
	if !ok {
		return ""
	}

	width := max(20, m.width-4)
	padStyle := lipgloss.NewStyle().Padding(0, 2)
	divider := lipgloss.NewStyle().Foreground(m.theme.Overlay).Render(strings.Repeat("-", width))
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(m.theme.Blue)
	labelStyle := lipgloss.NewStyle().Bold(true).Foreground(m.theme.Text)
	valueStyle := lipgloss.NewStyle().Foreground(m.theme.Subtext)

	lines := []string{
		padStyle.Render(divider),
		padStyle.Render(titleStyle.Render(truncateRunes(fmt.Sprintf("%s - %s", app.Company, app.Role), width))),
	}

	metaParts := []string{
		fmt.Sprintf("Status: %s", statusLabel(data.NormalizeStatus(app.Status))),
		fmt.Sprintf("Score: %.1f/5", app.Score),
	}
	if app.Date != "" {
		metaParts = append(metaParts, fmt.Sprintf("Date: %s", app.Date))
	}
	lines = append(lines, padStyle.Render(valueStyle.Render(truncateRunes(strings.Join(metaParts, "   "), width))))

	if summary, ok := m.reportCache[app.ReportPath]; ok {
		if summary.archetype != "" {
			lines = append(lines, padStyle.Render(labelStyle.Render("Role fit: ")+valueStyle.Render(truncateRunes(summary.archetype, width-10))))
		}
		if summary.tldr != "" {
			lines = append(lines, padStyle.Render(labelStyle.Render("Why it fits: ")+valueStyle.Render(truncateRunes(summary.tldr, width-13))))
		}
		infoParts := make([]string, 0, 2)
		if summary.comp != "" {
			infoParts = append(infoParts, fmt.Sprintf("Comp: %s", summary.comp))
		}
		if summary.remote != "" {
			infoParts = append(infoParts, fmt.Sprintf("Remote: %s", summary.remote))
		}
		if len(infoParts) > 0 {
			lines = append(lines, padStyle.Render(valueStyle.Render(truncateRunes(strings.Join(infoParts, "   "), width))))
		}
	} else if app.Notes != "" {
		lines = append(lines, padStyle.Render(valueStyle.Render(truncateRunes(app.Notes, width))))
	} else {
		lines = append(lines, padStyle.Render(valueStyle.Render("Open the report for the full evaluation.")))
	}

	return strings.Join(lines, "\n")
}

func (m PipelineModel) renderHelp() string {
	style := lipgloss.NewStyle().
		Foreground(m.theme.Subtext).
		Background(m.theme.Surface).
		Width(m.width).
		Padding(0, 2)

	if m.statusPicker {
		return style.Render("Up/Down move   Enter save   Esc cancel")
	}

	return style.Render("Up/Down move   Left/Right filters   S sort   Enter report   O job link   C status   Q quit")
}

func (m PipelineModel) overlayStatusPicker(body string) string {
	bodyLines := strings.Split(body, "\n")

	pickerWidth := min(32, max(20, m.width-8))
	padStyle := lipgloss.NewStyle().Padding(0, 2)
	titleStyle := lipgloss.NewStyle().Foreground(m.theme.Blue).Bold(true)

	picker := []string{padStyle.Render(titleStyle.Render("Change status"))}
	for i, opt := range statusOptions {
		style := lipgloss.NewStyle().Foreground(m.theme.Text).Width(pickerWidth)
		prefix := "  "
		if i == m.statusCursor {
			style = style.Background(m.theme.Overlay).Bold(true)
			prefix = "> "
		}
		picker = append(picker, padStyle.Render(style.Render(prefix+opt)))
	}

	bodyLines = append(bodyLines, picker...)
	return strings.Join(bodyLines, "\n")
}

func (m PipelineModel) countForFilter(filter string) int {
	count := 0
	for _, app := range m.apps {
		if matchesFilter(app, filter) {
			count++
		}
	}
	return count
}

func (m PipelineModel) scoreStyle(score float64) lipgloss.Style {
	switch {
	case score >= 4.2:
		return lipgloss.NewStyle().Foreground(m.theme.Green).Bold(true)
	case score >= 3.8:
		return lipgloss.NewStyle().Foreground(m.theme.Yellow)
	case score >= 3.0:
		return lipgloss.NewStyle().Foreground(m.theme.Text)
	default:
		return lipgloss.NewStyle().Foreground(m.theme.Red)
	}
}

func matchesFilter(app model.CareerApplication, filter string) bool {
	norm := data.NormalizeStatus(app.Status)

	switch filter {
	case filterReview:
		return norm == "evaluated"
	case filterActive:
		return norm == "applied" || norm == "responded" || norm == "interview" || norm == "offer"
	case filterClosed:
		return norm == "skip" || norm == "rejected" || norm == "discarded"
	default:
		return true
	}
}

func sortLabel(mode string) string {
	switch mode {
	case sortDate:
		return "Recent"
	case sortCompany:
		return "Company"
	default:
		return "Best fit"
	}
}

func statusLabel(norm string) string {
	switch norm {
	case "interview":
		return "Interview"
	case "offer":
		return "Offer"
	case "responded":
		return "Responded"
	case "applied":
		return "Applied"
	case "evaluated":
		return "Review"
	case "skip":
		return "Skip"
	case "rejected":
		return "Rejected"
	case "discarded":
		return "Discarded"
	default:
		return norm
	}
}

func truncateRunes(s string, width int) string {
	if width <= 0 {
		return ""
	}

	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= width {
		return string(runes)
	}
	if width <= 3 {
		return string(runes[:width])
	}
	return string(runes[:width-3]) + "..."
}

func blockHeight(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
