package backupui

import (
	"context"
	"errors"
	"fmt"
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
// From 34068 images total (12.2 TB), 2848 have been downloaded so far (1.1 TB).
// Remaining 31220 images will be downloaded (11.1 TB).
//
// [  997] /deutschland/dresden/chemnitz                                           920  |  12 GB  |  23m52s
// [  998] /LU/luxemburg/aspelt                12% [===>         ]    87 / 1230 |  7.5 / 20.3 GB  |  00m06s
// --------------------------------------------------------------------------------------------------------
// [12319] Total                                1% [=>           ]  87 / 231230 |  0.1 / 11.1 TB  |  01m32s
//
// - Print a small summary at the start.
// - If the last cache update is more than a month (?) old, print a warning
//   that the cache should be updated first.
// - Only show those parishes that do not have all images downloaded yet.
// - Each row is a parish where images are still missing.
// - No concurrency (for parishesm, maybe multiple images)

// RenderSync renders the progress of [backup.SyncEvent]s in the terminal.
//
//nolint:dupl // TODO: refactor before becoming non-experimental
func RenderSync(
	ctx context.Context,
	cancel context.CancelFunc,
	eventStream <-chan backup.SyncEvent,
	target backup.SyncTarget,
	o RenderOptions,
) error {
	if eventStream == nil {
		return nil
	}
	if !o.Interactive {
		// TODO: implement
		return fmt.Errorf("static rendering: not implemented")
	}

	model := newSyncModel(cancel, target)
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

// syncModelState is the state of the download process for a single parish.
type syncModelState struct {
	url matricula.URL

	startedAt  time.Time // time when the download process started
	finishedAt time.Time // time when the download process finished (successfully or with error)

	total   int // total number of images to download
	current int // number of images downloaded so far

	bytesTotal      int64 // total size of images to download in bytes
	bytesDownloaded int64 // cumulative size of downloaded images in bytes

	// Only non-nil if the download is currently in progress
	progress progress.Model

	err  error // any error that occurred during the download process
	done bool
}

type syncModel struct {
	progress progress.Model // progress bar of the summary row
	spinner  spinner.Model  // shared spinner component

	target backup.SyncTarget

	// the internal model is built up incrementally as [backup.SyncEvent]s
	// are received, and the view is re-rendered on each update
	index int
	order map[string]int
	state []syncModelState
	// any errors that can not be associated with a specific parish are kept in
	// this map where the key is the current `index`; these are then just rendered
	// below the current parish being processed, so they are still visible
	errors map[int]error

	started time.Time // time when the sync process started
	done    bool

	// outer cancel function to cancel the context manually because
	// bubbletea eats the os signal (Ctrl+C)
	cancel context.CancelFunc
}

func newSyncModel(cancel context.CancelFunc, target backup.SyncTarget) *syncModel {
	return &syncModel{
		progress: defaultSyncProgressBar(),
		spinner:  defaultSpinner(),
		target:   target,
		index:    -1,
		order:    make(map[string]int),
		state:    make([]syncModelState, 0),
		errors:   make(map[int]error),
		started:  time.Now(),
		cancel:   cancel,
	}
}

func (m syncModel) updateState(ev backup.SyncEvent) syncModel {
	switch e := ev.(type) {
	case backup.SyncEventStartDownload:
		url, _ := matricula.NewURL(e.ParishURL)
		m.index++
		m.order[e.ParishURL] = m.index
		m.state = append(m.state, syncModelState{
			url:        url,
			startedAt:  time.Now(),
			total:      e.NumImages,
			bytesTotal: e.Size,
			progress:   defaultSyncProgressBar(),
		})

	case backup.SyncEventProgress:
		i, _ := m.order[e.ParishURL]
		m.state[i].current = e.NumDone
		m.state[i].bytesDownloaded = e.SizeDownloaded
		percent := float64(m.state[i].current) / float64(m.state[i].total)
		m.state[i].progress.SetPercent(percent)

	case backup.SyncEventFinishDownload:
		i, _ := m.order[e.ParishURL]
		m.state[i].finishedAt = time.Now()
		m.state[i].done = true
		m.state[i].err = e.Error
		m.state[i].progress.SetPercent(100.0)
		if e.Error != nil {
			m.state[i].err = e.Error
		}

	case backup.SyncEventError:
		if e.ParishURL != "" {
			i, _ := m.order[e.ParishURL]
			m.state[i].err = e.Error
		} else {
			// TODO: is it guaranteed that only one error per index will be sent?
			m.errors[m.index] = e.Error
		}
	}

	return m
}

func (m syncModel) Init() tea.Cmd { return m.spinner.Tick }

//nolint:dupl // TODO: refactor before becoming non-experimental
func (m syncModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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

	case backup.SyncEvent:
		m = m.updateState(msg)
	default:
	}

	return m, nil
}

func (m syncModel) View() tea.View {
	if len(m.state) == 0 {
		return tea.NewView(m.spinner.View() + " Reading database...")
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
		tabula.NewColumn("Status",
			tabula.WithRightBorder(),
		),
		tabula.NewColumn("⬇︎", tabula.WithPadding(tabula.DefaultCellPadding, 0)),
		tabula.NewColumn("Total", tabula.WithPadding(1, tabula.DefaultCellPadding)),
		tabula.NewColumn("Time",
			tabula.WithAlignment(lipgloss.Right),
			tabula.WithLeftBorder(),
		),
	})

	imagesDownloaded, bytesDownloaded := generateSyncRows(&m, t)

	percent := float64(imagesDownloaded) / float64(m.target.ImagesToDownload)

	t.AddSummary(
		fmtIndex(m.target.NumParishes, m.target.NumParishes),
		"Total",
		fmt.Sprintf(
			"%.1f%% %s %d/%d",
			percent*100,
			m.progress.ViewAs(percent),
			imagesDownloaded,
			m.target.ImagesToDownload,
		),
		ui.HumanBytes(bytesDownloaded)+" /",
		ui.HumanBytes(m.target.ImagesToDownloadSize),
		fmtDuration(time.Since(m.started)),
	)

	return tea.NewView(t.String())
}

// generateSyncRows generates the [tabula.Row]s for the sync update table based
// on the [syncModel]'s state and adds them to given [tabula.Table].
// It also returns the cumulative number of images downloaded and the size of
// downloaded images in bytes.
func generateSyncRows(m *syncModel, t *tabula.Table) (imagesDownloaded int64, bytesDownloaded int64) {
	for i, parish := range m.state {
		imagesDownloaded += int64(parish.current)
		bytesDownloaded += parish.bytesDownloaded

		var (
			idx                = m.order[parish.url.String()]
			indexCol           = fmtIndex(idx+1, m.target.NumParishes)
			parishCol          = ui.FormatParishURL(parish.url)
			bytesDownloadedCol = ui.HumanBytes(parish.bytesDownloaded) + " /"
			totalBytesCol      = ui.HumanBytes(parish.bytesTotal)
			durationCol        = fmtDuration(parish.finishedAt.Sub(parish.startedAt))
			statusCol          string
		)

		if parish.done && parish.err == nil {
			// --- successfully finished ---
			// TODO: does this need any success indicator at all?
			statusCol = lipgloss.NewStyle().
				Foreground(ui.SuccessColor).
				Render("100%")
		} else if parish.done && parish.err != nil {
			// --- error and done ---
			statusCol = lipgloss.NewStyle().
				Faint(true).
				Foreground(ui.ErrorColor).
				Render("failed")
		} else {
			// --- in progress ---
			indexCol = lipgloss.NewStyle().
				Width(lipgloss.Width(indexCol)).
				Align(lipgloss.Center).
				Render(m.spinner.View())
			percent := 0.0
			if parish.total > 0 {
				percent = float64(parish.current) / float64(parish.total)
			}
			statusCol = fmt.Sprintf(
				"%.1f%% %s %d/%d",
				percent*100,
				parish.progress.ViewAs(percent),
				parish.current,
				parish.total,
			)
			durationCol = fmtDuration(time.Since(parish.startedAt))
		}

		t.AddRow(
			indexCol,
			parishCol,
			statusCol,
			bytesDownloadedCol,
			totalBytesCol,
			durationCol,
		)
		if parish.done && parish.err != nil {
			// add parish-related errors
			t.AddRow(
				"", // empty index
				"└─ error: "+lipgloss.NewStyle().
					Foreground(ui.ErrorColor).
					Render(parish.err.Error()),
				"", // empty status
				"", // empty bytes downloaded
				"", // empty total bytes
				"", // empty time
			)
		}
		if err, ok := m.errors[i]; ok {
			t.AddRow(
				"", // empty index
				"error: "+lipgloss.NewStyle().
					Foreground(ui.ErrorColor).
					Render(err.Error()),
				"", // empty status
				"", // empty bytes downloaded
				"", // empty total bytes
				"", // empty time
			)
		}
	}
	return imagesDownloaded, bytesDownloaded
}
