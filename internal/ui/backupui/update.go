package backupui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/internal/backup"
	"github.com/lsg551/matricula-online/internal/ui"

	"github.com/lsg551/tabula"
)

// Example:
//
// [  997] /deutschland/dresden/chemnitz                                          already cached  |  00m02s
// [  998] /LU/luxemburg/aspelt                                          12 reg  1 plc  1230 img  |  00m06s
// [  999] /deutschland/dresden/xyz                                               reference-only  |  00m01s
// [ /|\ ] /deutschland/muenster/0-status-anima                           5 reg  1 plc   102 img  |  00m03s
// [ /|\ ] /italien/IT-RC/IT-B_S-Caterina/                                1 reg  0 plc    24 img  |  00m01s
// --------------------------------------------------------------------------------------------------------
// [12319] Total                                       9% [=>           ]  |  5 reg  |  2323 img  |  01m32s
//
// Note the "/|\" in the last two lines are loading spinners that indicate

// Bubbletea Signal Handling (v2)
// ==============================
//
// There's been this issue where the bubbletea program would not return although
// 1. the context would be cancelled (e.g. via Ctrl+C) by a [signal.NotifyContext]
// 2. the context is propagated to the tea.Program via the `WithContext` option
//
// It seems like bubbletea is preventing the context from beeing cancelled by
// the OS signal. After a quick search, it might be that:
// - because bubbletea raw mode, the Ctrl+C is not received as [os.Interrupt],
//   but [tea.KeyPressMsg], so the context is never cancelled because no signal
//   is ever received by the notify handler
//
// It seems like the Update method has a few
// - [tea.KeyPressMsg]
// - [tea.InterruptMsg]

// TODO: logs and other fmt.Printf must NOT be printed or integrated into the
// tea program (otherwise the re-rendering would break); maybe logs can be
// redirected to program.Printf – and for fmt.Printf use a wrapper?
// IDEA: if logger is set, maybe just force static rendering?

type RenderCacheUpdateOptions struct {
	HideAlreadyCached bool // hide parishes that have already been cached
}

// RenderCacheUpdate renders the progress of [backup.CacheUpdateEvent]s in the
// terminal.
//
//nolint:dupl // TODO: refactor before becoming non-experimental
func RenderCacheUpdate(
	ctx context.Context,
	cancel context.CancelFunc,
	eventStream <-chan backup.CacheUpdateEvent,
	o RenderOptions,
	uiopts RenderCacheUpdateOptions,
) error {
	if eventStream == nil {
		return nil
	}
	if !o.Interactive {
		// TODO: implement
		return fmt.Errorf("static rendering: not implemented")
	}

	model := newCacheUpdateModel(cancel, uiopts)
	program := tea.NewProgram(model,
		tea.WithContext(ctx),
		tea.WithOutput(o.Writer),
		tea.WithColorProfile(o.Colorprofile),
	)

	go func() {
		for ev := range eventStream {
			program.Send(ev)
		}
		// after the channel is closed, quit bubbletea gracefully
		program.Quit()
	}()

	if _, err := program.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err() // bubble up cancellation
		}
		if errors.Is(err, tea.ErrProgramKilled) ||
			errors.Is(err, tea.ErrInterrupted) {
			return context.Canceled
		}
		return err
	}

	return ctx.Err()
}

type cacheUpdateState struct {
	url matricula.URL

	startedAt  time.Time // time when the download process started
	finishedAt time.Time // time when the download process finished (successfully or with error)

	referenceOnly bool
	alreadyCached bool

	numRegisters    int
	numPlaceholders int
	numSources      int
	bytesTotal      int64

	err  error
	done bool
}

type cacheUpdateModel struct {
	progress progress.Model
	spinner  spinner.Model

	total int

	// the internal model is built up incrementally as [backup.CacheUpdateEvent]s
	// are received, and the view is re-rendered on each update
	index int
	order map[string]int
	state []cacheUpdateState
	// any errors that can not be associated with a specific parish are kept in
	// this map where the key is the current `index`; these are then just rendered
	// below the current parish being processed, so they are still visible
	errors map[int]error

	started time.Time
	done    bool

	// outer cancel function to cancel the context manually because
	// bubbletea eats the os signal (Ctrl+C)
	cancel context.CancelFunc

	options RenderCacheUpdateOptions
}

func newCacheUpdateModel(cancel context.CancelFunc, o RenderCacheUpdateOptions) *cacheUpdateModel {
	return &cacheUpdateModel{
		progress: defaultUpdateProgressBar(),
		spinner:  defaultSpinner(),
		index:    -1,
		order:    make(map[string]int),
		state:    make([]cacheUpdateState, 0),
		errors:   make(map[int]error),
		started:  time.Now(),
		cancel:   cancel,
		options:  o,
	}
}

// countUpdateTotal iterates through the model's state and counts the total
// number of registers, placeholders, sources and bytes across all parishes.
func countUpdateTotal(m *cacheUpdateModel) (registers, placeholders, sources int, bytes int64) {
	for i, s := range m.state {
		if i > m.index {
			break
		}
		registers += s.numRegisters
		placeholders += s.numPlaceholders
		sources += s.numSources
		bytes += s.bytesTotal
	}
	return registers, placeholders, sources, bytes
}

func (m cacheUpdateModel) updateState(ev backup.CacheUpdateEvent) cacheUpdateModel {
	switch e := ev.(type) {
	case backup.CacheUpdateEventTotalKnown:
		m.total = e.Total
	case backup.CacheUpdateEventNewParish:
		url, _ := matricula.NewURL(e.ParishURL)
		m.index++
		m.order[e.ParishURL] = m.index
		m.state = append(m.state, cacheUpdateState{
			url:       url,
			startedAt: time.Now(),
		})
	case backup.CacheUpdateEventRediscovered:
		url, _ := matricula.NewURL(e.ParishURL)
		m.index++
		m.order[e.ParishURL] = m.index
		m.state = append(m.state, cacheUpdateState{
			url:           url,
			alreadyCached: true,
			startedAt:     time.Now(),
			finishedAt:    time.Now(),
			done:          true,
		})
	case backup.CacheUpdateEventProgress:
		if idx, ok := m.order[e.ParishURL]; ok {
			state := m.state[idx]
			// NOTE: [CacheUpdateEventProgress] events are partial, meaning
			// they are cumulative and only *sometimes* carry updated counts;
			// some fields may be zero – because no new total is a available;
			// merge monotonically to avoid clobbering already known counts...
			// TODO: maybe change this in the future to an additive delta
			state.referenceOnly = state.referenceOnly || e.ReferenceOnly
			if e.NumRegisters > state.numRegisters {
				state.numRegisters = e.NumRegisters
			}
			if e.NumPlaceholders > state.numPlaceholders {
				state.numPlaceholders = e.NumPlaceholders
			}
			if e.NumSources > state.numSources {
				state.numSources = e.NumSources
			}
			if e.BytesCumulative > state.bytesTotal {
				state.bytesTotal = e.BytesCumulative
			}
			m.state[idx] = state
			percent := float64(idx) / float64(m.total)
			m.progress.SetPercent(percent)
		}
	case backup.CacheUpdateEventFinished:
		if idx, ok := m.order[e.ParishURL]; ok {
			state := m.state[idx]
			if e.Error != nil {
				state.err = e.Error
			}
			state.finishedAt = time.Now()
			state.done = true
			m.state[idx] = state
		}
	case backup.CacheUpdateEventError:
		// TODO: is it guaranteed that only one error per index will be sent?
		m.errors[m.index] = e.Error
	}
	return m
}

func (m cacheUpdateModel) Init() tea.Cmd { return m.spinner.Tick }

//nolint:dupl // TODO: refactor before becoming non-experimental
func (m cacheUpdateModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			m.cancel()
			return m, tea.Quit
		}
	case tea.InterruptMsg:
		// NOTE: I checked whether this event or [tea.KeyPressMsg] is triggered
		// when Ctrl+C is pressed and apparently it's the latter – so // TODO: ?
		m.cancel()
		return m, tea.Quit

	case tea.QuitMsg:
		m.done = true
		return m, tea.Quit // TODO: does this cause issues?

	case backup.CacheUpdateEvent:
		m = m.updateState(msg)
	default:
	}

	return m, nil
}

// TODO: add a way to re-render the header when the terminal's height is full
// TODO: add methods to tabula to render peu a peu for static UI

// FIXME: the faint colors are really dark in dark terminals … use lipgloss's
// functions for this use case

func (m cacheUpdateModel) View() tea.View {
	if len(m.state) == 0 {
		return tea.NewView(m.spinner.View() + " Retrieving search results...")
	}
	// countUpdateTotal is actually only used to print the summary row, but can
	// be re-used here as a condition:
	// total registers, placeholders, sources and bytes across all parishes
	tr, tp, ts, tb := countUpdateTotal(&m)
	if m.options.HideAlreadyCached && tr == 0 {
		// If we skip rendering already cached parishes, it renders an empty
		// table as soon as one parish (although already cached) is added;
		// print this instead
		return tea.NewView(m.spinner.View() + " Skipping already cached parishes...")
	}

	tabula.RowBorderCharacter = lipgloss.NewStyle().Faint(true).Render(tabula.RowBorderCharacter)

	t := tabula.New([]tabula.Column{
		tabula.NewColumn("#",
			tabula.WithPadding(tabula.DefaultCellPadding, 1),
		),
		tabula.NewColumn("Parish",
			tabula.WithPadding(0, tabula.DefaultCellPadding),
			tabula.WithMaxWidth(),
		),
		tabula.NewColumn("Regs."),
		tabula.NewColumn("Images"),
		tabula.NewColumn("Size"),
		tabula.NewColumn("Time",
			tabula.WithAlignment(lipgloss.Right),
			tabula.WithLeftBorder(),
		),
	})

	generateCacheUpdateRows(&m, t)

	percent := 0.0
	if m.total > 0 {
		percent = float64(m.index) / float64(m.total)
	}

	totalRegsCol := fmt.Sprintf("%d", tr)
	if tp > 0 {
		totalRegsCol += fmt.Sprintf(" (%d)", tp)
	}

	t.AddSummary(
		fmtIndex(m.total, m.total),
		fmt.Sprintf("Total   [%s] %.1f%%", m.progress.ViewAs(percent), percent*100),
		totalRegsCol,      // registers column
		strconv.Itoa(ts),  // images column
		ui.HumanBytes(tb), // size column
		fmtDuration(time.Since(m.started)),
	)

	return tea.NewView(t.String())
}

// generateCacheUpdateRows generates the [tabula.Row]s for the cache update
// table based on the [syncModel]'s state and adds them to given [tabula.Table].
func generateCacheUpdateRows(m *cacheUpdateModel, t *tabula.Table) {
	for i, parish := range m.state {
		if m.options.HideAlreadyCached && parish.alreadyCached {
			// the user specified a flag and wishes not to clutter the UI with
			// already cached parishes, so skip these early
			continue
		}

		var (
			idx          = m.order[parish.url.String()]
			indexCol     = fmtIndex(idx+1, m.total)
			parishCol    = ui.FormatParishURL(parish.url)
			registersCol = strconv.Itoa(parish.numRegisters)
			imagesCol    = strconv.Itoa(parish.numSources)
			sizeCol      = ui.HumanBytes(parish.bytesTotal)
			durationCol  = fmtDuration(parish.finishedAt.Sub(parish.startedAt))
		)
		if parish.numPlaceholders > 0 {
			// only show placeholders if there are any,
			// to avoid cluttering the UI with "(0)"
			registersCol += fmt.Sprintf(" (%d)", parish.numPlaceholders)
		}

		if !m.options.HideAlreadyCached && parish.alreadyCached {
			parishCol = lipgloss.NewStyle().
				Faint(true).
				Render(parishCol)
			parishCol += " (" + lipgloss.NewStyle().
				Faint(true).
				Foreground(ui.SuccessColor).
				Render("already cached") + ")"
			registersCol = ""
			imagesCol = ""
			sizeCol = ""
		}
		if parish.referenceOnly {
			parishCol = lipgloss.NewStyle().
				Faint(true).
				Render(parishCol)
			parishCol += " (" + lipgloss.NewStyle().
				Faint(true).
				Foreground(ui.WarnColor).
				Render("reference-only") + ")"
			registersCol = ""
			imagesCol = ""
			sizeCol = ""
		}

		if parish.done && parish.err == nil {
			// --- successfully finished ---
			// TODO: does this need any success indicator at all?
		} else if parish.done && parish.err != nil {
			// --- error and done ---
			parishCol += " (" + lipgloss.NewStyle().
				Faint(true).
				Foreground(ui.ErrorColor).
				Render("failed") + ")"
		} else {
			// --- in progress ---
			// replaces the index with a spinner and the duration is corrected
			// for in-progress time instead of total time
			indexCol = lipgloss.NewStyle().
				Width(lipgloss.Width(indexCol)).
				Align(lipgloss.Center).
				Render(m.spinner.View())
			durationCol = fmtDuration(time.Since(parish.startedAt))
		}

		t.AddRow(
			indexCol,
			parishCol,
			registersCol,
			imagesCol,
			sizeCol,
			durationCol,
		)
		if parish.done && parish.err != nil {
			// add parish-related errors
			t.AddRow(
				"", // empty index
				"└─ error: "+lipgloss.NewStyle().
					Foreground(ui.ErrorColor).
					Render(parish.err.Error()),
				"", // empty registers
				"", // empty images
				"", // empty size
				"", // empty time
			)
		}

		if err, ok := m.errors[i]; ok {
			// add NON-parish-related errors
			t.AddRow(
				"", // empty index
				"error: "+lipgloss.NewStyle().
					Foreground(ui.ErrorColor).
					Render(err.Error()),
				"", // empty registers
				"", // empty images
				"", // empty size
				"", // empty time
			)
		}
	}
}
