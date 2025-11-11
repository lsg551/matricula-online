package ui

import (
	"errors"
	"fmt"
	"matricula-online/pkg/matricula"
	"matricula-online/pkg/matricula/scraper"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// -------------------- signals / types --------------------

type DoneSignal struct{}

type churchRegisterDownload struct {
	// firstSeen     time.Time // timestamp for sorting to preserve UI order
	Total         int
	Downloaded    int
	Failed        int
	BytesReceived int64
	// true if [scraper.ErrNoSourceURLs] was encountered, then Failed == Total
	Unrecoverable bool
}

func (c churchRegisterDownload) Completed() bool {
	return c.Unrecoverable || (c.Downloaded+c.Failed >= c.Total)
}

type downloadState struct {
	total         int   // total images to download
	downloaded    int   // successfully downloaded images
	failed        int   // failed downloads (including unrecoverable ones)
	bytesReceived int64 // total bytes received in total
	// more detailed churchRegister for individual image tracking
	churchRegister map[matricula.URL]churchRegisterDownload
}

func (s *downloadState) Upate(img scraper.ImageResult) {
	state, ok := s.churchRegister[img.RequestURL]
	if !ok {
		state = churchRegisterDownload{
			// firstSeen: time.Now(),
			Total: img.Max,
		}
		s.total += img.Max
	}
	if img.Err != nil {
		// NOTE: it's not possible that [scraper.ImageResult] ran into
		// [scraper.ErrNoSourceURLs] but also has already scraped something;
		// a mismatch is therefore not possible...
		if errors.Is(img.Err, scraper.ErrNoSourceURLs) {
			state.Unrecoverable = true
			state.Failed = state.Total
		} else {
			state.Failed++
			s.failed++
		}
	} else {
		state.Downloaded++
		s.downloaded++
		b := int64(len(img.Data))
		state.BytesReceived += b
		s.bytesReceived += b
	}
	s.churchRegister[img.RequestURL] = state
}

// -------------------- helpers --------------------

func row() string { return " " }

// -------------------- ELM model UI --------------------

// ChurchRegisterModel is a UI component that displays the progress of downloading
// one or more church registers.
type ChurchRegisterModel struct {
	consumer  func() tea.Msg
	startURLs []matricula.URL
	state     downloadState

	progress progress.Model
	spinner  spinner.Model
	width    int
	height   int
	done     bool
}

func NewChurchRegisterModel(urls []matricula.URL, consumer func() tea.Msg) *ChurchRegisterModel {
	s := spinner.New()
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("63"))
	return &ChurchRegisterModel{
		consumer:  consumer,
		startURLs: urls,
		state:     downloadState{churchRegister: make(map[matricula.URL]churchRegisterDownload)},
		progress:  progress.New(progress.WithDefaultGradient(), progress.WithWidth(40)),
		spinner:   s,
	}
}

func (m *ChurchRegisterModel) Init() tea.Cmd {
	return tea.Batch(
		m.consumer,
		m.spinner.Tick,
	)
}

func (m *ChurchRegisterModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc", "q":
			return m, tea.Quit
		}
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case progress.FrameMsg:
		newModel, cmd := m.progress.Update(msg)
		if newModel, ok := newModel.(progress.Model); ok {
			m.progress = newModel
		}
		return m, cmd
	case DoneSignal:
		m.done = true
		return m, tea.Sequence(
			tea.Printf("queue stopped"),
			tea.Quit,
		)
	case scraper.ImageResult:
		m.state.Upate(msg)
		state, _ := m.state.churchRegister[msg.RequestURL]
		hasCompleted := state.Downloaded+state.Failed == state.Total // has finished with this update?
		if !hasCompleted {
			tea.Printf("%s %s", checkMark, msg.RequestURL.PrettyName(matricula.ChurchRegisterLevel))
		}
		progressCmd := m.progress.SetPercent(float64(m.state.downloaded+m.state.failed) / float64(m.state.total))
		return m, tea.Batch(
			progressCmd,
			m.consumer,
		)
	}

	return m, m.consumer
}

func (m *ChurchRegisterModel) View() (ui string) {
	n := m.state.total
	w := lipgloss.Width(fmt.Sprintf("%d", n))

	if m.done {
		expected := len(m.startURLs)
		actual := m.state.total

		if expected != actual {
			ui += fmt.Sprintf("Warning: Expected to download %d church registers, but only found %d to download.\n", expected, actual)
		}

		// processed := m.state.downloaded + m.state.failed

		return doneStyle.Render(fmt.Sprintf("Done! Downloaded %d church registers.\n", len(m.startURLs)))
	}

	spin := m.spinner.View() + " "
	prog := m.progress.View()

	// re-render all items that are not yet finished
	for url, stats := range m.state.churchRegister {
		if stats.Completed() {
			continue
		}
		name := url.PrettyName(matricula.ChurchRegisterLevel)
		target := stats.Total
		current := stats.Downloaded + stats.Failed
		count := fmt.Sprintf(" %*d/%*d", w, current, w, target)
		progress := lipgloss.NewStyle().Foreground(textMuted).Render(count)
		bytesReceived := lipgloss.NewStyle().Foreground(textMuted).Render(PrettyBytes(stats.BytesReceived, Decimal))
		row := spin + name + " " + progress + " " + bytesReceived
		ui += "\n" + row
	}

	target := len(m.startURLs)
	current := m.state.downloaded + m.state.failed
	count := fmt.Sprintf(" %*d/%*d", w, current, w, target)

	ui += "\n" + prog + count
	return
}
